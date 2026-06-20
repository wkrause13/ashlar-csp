# Transcript Activity Log Design

## Goal

Add a dedicated `Transcript` activity log type that behaves like Gong calls for AI processing, chunking, indexing, and presentation while still living inside the existing `activity_logs` domain.

The feature must support:

- raw transcript entry as plain text
- flexible transcript parsing that can handle inconsistent speaker-turn formatting
- derived transcript artifacts:
  - short summary
  - detailed summary
  - highlights
  - action items
  - call outline
  - parsed transcript segments
- Gong-equivalent chunking and indexing for long transcripts
- a transcript-specific modal that reuses the same conversation surfaces as Gong, minus the Gong recording link

## Current State

### Activity logs today

`activity_logs` are currently generic note-like records:

- source table: `activity_logs`
- write path: `internal/api/activity_log_handlers.go`
- inline interaction creation: `internal/api/activity_interactions.go`
- queued interaction creation fallback: `internal/ai/interaction_job_processor.go`
- backfill processor: `internal/interactions/processors/activity_log.go`

All activity logs currently use the generic `TextChunker`, which is not acceptable for long transcripts.

### Existing system-backed activity log pattern

The codebase already recognizes reserved activity log behavior through `custom_field_values.system_type`, specifically for renewal updates:

- `internal/api/renewal_updates.go`
- `internal/api/activity_log_handlers.go`
- `internal/api/activity_queries.go`

This is the right pattern to reuse for Transcript logs.

### Gong today

Gong calls already have the behavior Transcript logs should mirror:

- transcript-aware summary generation in `internal/ai/summarizers/`
- transcript-aware interaction creation in `internal/gong/interactions.go`
- transcript-aware backfill processing in `internal/interactions/processors/gong_call.go`
- transcript-aware modal presentation in `web/src/components/account/GongCallModal.tsx`
- exact speaker-turn chunking via `internal/interactions/chunker.go`

The important constraint is that Transcript logs must use the same transcript chunking path as Gong after normalization. They should not use an approximation or a text chunker fallback.

## Requirements

### Functional

- Transcript must be a dedicated system-backed activity type, not a name-based convention.
- Users create Transcript logs through the normal activity log UI and API by selecting the reserved Transcript activity type.
- The server, not the client, stamps `custom_field_values.system_type = "transcript"`.
- Transcript logs store the raw transcript text in `activity_logs.content`.
- Derived transcript artifacts are stored separately from `activity_logs.custom_field_values`.
- Transcript logs surface:
  - short summary
  - detailed summary
  - highlights
  - action items
  - call outline
  - parsed transcript
- Transcript logs use Gong-equivalent summary-first chunking and transcript chunking for embeddings and search.
- Transcript logs show a dedicated detail modal that looks and behaves like Gong where possible.

### Non-functional

- Do not edit `internal/db/*.go` manually.
- Use `make sqlc` after changing SQL query files.
- Long transcripts must keep full indexing coverage. Truncation is acceptable for summary generation prompts only, not for chunk creation.
- Transcript logs should still be viewable if AI processing fails. Raw transcript content remains the source of truth.
- Transcript action items are display-only in v1. They are not automatically turned into tasks.

## Approaches Considered

### Approach 1: Store all derived transcript data in `activity_logs.custom_field_values`

#### Pros

- Smallest schema change
- Fits the existing activity log table

#### Cons

- System-generated transcript artifacts would live in the same mutable JSON bag as user-entered custom fields
- Weak typing for large structured fields like parsed transcript and outline
- Harder to reason about processing status, errors, and prompt/parser versioning
- Easier for user edits or admin config changes to damage reserved behavior

#### Decision

Rejected.

### Approach 2: Add a companion transcript table keyed by `activity_logs.id`

#### Pros

- Keeps `activity_logs` as the source of truth for authorship, subject, date, and raw transcript text
- Gives transcript artifacts first-class storage and status fields
- Lets Transcript logs stay within the `activity_log` source model while still behaving like Gong
- Clean API enrichment without inventing a second top-level object

#### Cons

- Requires a migration and new query surface
- Adds one more background processing path

#### Decision

Selected.

### Approach 3: Create a separate top-level transcript source table

#### Pros

- Mirrors Gong most closely at the database layer

#### Cons

- Splits a single user-authored activity into two source models
- Adds unnecessary routing complexity to activity APIs and the frontend
- Larger refactor for limited product benefit

#### Decision

Rejected.

## Chosen Design

### Data Model

#### `activity_types`

Add a nullable `system_type` column to `activity_types`.

Reserved value for this feature:

- `transcript`

Also seed a built-in `Transcript` activity type row. The row should remain visible in the admin UI but should not be renameable or deletable.

#### `activity_logs`

`activity_logs` continue to store:

- `subject`: user-facing title
- `content`: raw plain-text transcript
- `activity_date`: logical transcript date
- `created_by_user_id`: author attribution
- `custom_field_values.system_type = "transcript"`: reserved source marker written by the server

#### `activity_log_transcripts`

Add a new companion table keyed by `activity_log_id` with the following fields:

- `activity_log_id uuid primary key references activity_logs(id) on delete cascade`
- `processing_status text not null`
- `last_error text`
- `short_summary text`
- `detailed_summary text`
- `highlights text[]`
- `action_items jsonb`
- `call_outline jsonb`
- `parsed_transcript jsonb`
- `generated_at timestamptz`
- `prompt_version text`
- `parser_version text`
- `created_at timestamptz`
- `updated_at timestamptz`

`parsed_transcript` should use a Gong-compatible JSON shape:

```json
[
  {
    "speakerId": "speaker-1",
    "topic": "",
    "sentences": [
      {
        "start": 0,
        "end": 15200,
        "text": "..."
      }
    ]
  }
]
```

`start` and `end` are optional in practice. When the source transcript has no timing data, the stored sentence objects may omit timing or set them to null in the processor's in-memory representation before chunk creation.

### Write Path

On create or update of an activity log:

1. Resolve the selected activity type.
2. If its `system_type` is `transcript`, stamp `custom_field_values.system_type = "transcript"` on the server.
3. Upsert the companion transcript row with:
   - `processing_status = 'pending'`
   - cleared derived artifact fields
   - cleared `last_error`
4. Do not finalize transcript interaction chunks inline using the generic activity log path.
5. Queue transcript processing.

Non-transcript activity logs keep the existing behavior.

### Transcript Processing

Add a dedicated transcript-log processor under the existing `ai-worker` binary.

Inputs:

- `activity_logs.subject`
- `activity_logs.content`
- transcript metadata from the parent log

Outputs:

- `short_summary`
- `detailed_summary`
- `highlights`
- `action_items`
- `call_outline`
- `parsed_transcript`

#### Parsing behavior

The input transcript is plain text and may be inconsistent. The parser and prompt must tolerate:

- `Speaker: text`
- `Name (Company): text`
- timestamps before speaker names
- timestamps embedded inline
- paragraph-based turns
- missing timestamps entirely
- partially structured transcripts

The parser should normalize the raw transcript into Gong-compatible segments. If the input is imperfect, it should still synthesize conservative speaker-turn segments so the downstream chunking path remains identical to Gong.

#### Summary generation behavior

Summary generation should reuse the existing AI client setup used for Gong summarization, but the prompt must produce a structured transcript payload rather than a single markdown string.

Long transcripts may be truncated for the summarization prompt only. Chunking must still index the full normalized transcript.

### Gong-Equivalent Chunking and Indexing

Transcript logs must use the same transcript chunking implementation Gong uses today.

The flow is:

1. Normalize raw transcript text into Gong-compatible transcript segments.
2. Build one summary chunk first from:
   - short summary
   - highlights
   - action items
   - call outline
   - detailed summary
3. Chunk the normalized transcript with the existing `TranscriptChunker`.
4. Persist chunks with the same chunk kinds Gong uses:
   - `Summary`
   - `SpeakerTurn`

Important rules:

- No `TextChunker` fallback for Transcript logs.
- No truncation before chunk creation.
- Preserve timestamps into `StartMs` and `EndMs` when available.
- Preserve speaker metadata even when timestamps are absent.

To guarantee identical behavior, Transcript logs should share a helper with Gong for transcript summary chunk construction and transcript chunk creation instead of duplicating slightly different logic.

### Interaction Reindexing

Transcript reprocessing must replace old chunks, not append over them.

When transcript artifacts are regenerated:

1. Resolve the `activity_log` interaction row by source.
2. Delete existing `interaction_chunks` for that interaction.
3. Rebuild the interaction preview using `short_summary` first, then `subject`.
4. Recreate the summary chunk and transcript chunks.
5. Queue embed jobs for the new chunk set.

This replacement behavior is necessary because transcript edits can change the total number of chunks.

### API Changes

#### Activity type API

Extend activity type responses with:

- `systemType`

The backend must reject updates or deletes for system-backed activity types such as Transcript.

#### Activity log API

Extend `ActivityLogResponse` with:

- `systemType`
- `transcript`

`transcript` contains:

- `processingState`
- `lastError`
- `lastProcessedAt`
- `shortSummary`
- `detailedSummary`
- `highlights`
- `actionItems`
- `callOutline`
- `parsedTranscript`

`GET /api/companies/{id}/activity-logs/{logId}` should join transcript artifacts when the log is a Transcript log.

`GET /api/companies/{id}/activity-logs` should support filtering by `systemType=transcript` in the same style that renewal updates use today.

#### Company activities timeline

Transcript activity timeline cards should use `short_summary` as their description when available. The timeline metadata for activity-log rows should include `system_type` so the frontend can route Transcript logs to the transcript modal.

### Frontend Changes

#### Admin activity type management

The admin activity types table should:

- show system-backed types with a badge
- disable edit and delete controls for system-backed types
- keep Transcript visible so admins understand it exists

#### Create activity log modal

The existing create modal should continue to work. Transcript appears as another selectable activity type.

Small UX adjustments are acceptable:

- label the main textarea as `Transcript` when the selected type is Transcript
- show helper text that speaker turns and timestamps are optional

#### Transcript modal

Add a dedicated transcript activity modal for `systemType === "transcript"`.

The transcript modal should reuse the same conversation surfaces Gong already exposes:

- short summary card
- detailed summary section
- highlights
- action items
- call outline
- transcript viewer

It should not show Gong-only fields such as:

- recording URL
- direction
- scope
- host metadata unless the log explicitly has equivalent data

#### Shared rendering

Extract the reusable conversation sections from `GongCallModal.tsx` into shared components so Gong calls and Transcript logs render the same surfaces with minimal duplication.

### Error Handling and Retry Behavior

Transcript processing status values:

- `pending`
- `processing`
- `completed`
- `failed`

Failure behavior:

- the raw log remains readable
- the UI shows the raw transcript content
- the UI indicates that derived transcript artifacts are unavailable
- the worker stores `last_error` for debugging and retry visibility

Update behavior:

- editing the transcript content or subject resets transcript processing to `pending`
- prior derived artifacts are cleared to avoid showing stale summaries

### Out of Scope for v1

- automatic task creation from Transcript action items
- audio or video links
- transcript speaker affiliation detection like Gong participants
- call analytics not derivable from plain text alone

## Testing Strategy

### Backend

- migration and sqlc query coverage for transcript system type and companion table access
- activity log create/update handler tests for:
  - server-side system type stamping
  - pending transcript processing row creation
  - transcript reprocessing on update
- transcript parser tests for flexible raw transcript formats
- transcript processing engine tests for structured artifact persistence
- interaction creation tests proving Transcript logs use summary-first plus `TranscriptChunker`
- activity timeline query tests proving Transcript logs show short summary in descriptions
- activity type handler tests proving system-backed types cannot be mutated or deleted

### Frontend

- modal routing tests proving Transcript logs open the dedicated transcript modal
- transcript modal rendering tests for:
  - detailed summary
  - highlights
  - action items
  - call outline
  - parsed transcript
  - processing and failure states
- activity types admin tests proving system-backed types are visible but locked

### Verification

Required commands before completion:

```bash
make build
go test ./...
golangci-lint run
cd web && npm run test:run
cd web && npm run lint
cd web && npm run build
```
