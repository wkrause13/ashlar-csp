# Transcript Activity Log Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Add a dedicated Transcript activity log type that stores raw transcripts in `activity_logs`, persists derived transcript artifacts in a companion table, and uses the exact Gong transcript chunking path for indexing and presentation.

**Architecture:** Extend `activity_types` with a reserved `system_type`, add an `activity_log_transcripts` companion table, and process Transcript logs in a dedicated `ai-worker` pipeline that normalizes plain text into Gong-compatible transcript segments and generates structured artifacts. Reuse a shared transcript chunk builder so Gong calls and Transcript logs both produce the same summary-first and speaker-turn chunk layout. Enrich the activity log and timeline APIs with transcript data, then route Transcript logs to a dedicated frontend modal that reuses Gong conversation sections.

**Tech Stack:** PostgreSQL migrations, sqlc, Go, existing AI worker and Gemini/Claude client setup, existing transcript chunker in `internal/interactions/chunker.go`, React, TypeScript, TanStack Query, Vitest.

**Constraints:**

- Do not edit `internal/db/*.go` manually.
- Run `make sqlc` after SQL query changes.
- Do not commit unless the user explicitly asks.
- Transcript logs must use the same `TranscriptChunker` path Gong uses; no `TextChunker` fallback.

---

### Task 1: Add database support for reserved Transcript activity types and transcript artifacts

**Files:**

- Create: `db/migrations/052_transcript_activity_logs.up.sql`
- Create: `db/migrations/052_transcript_activity_logs.down.sql`
- Create: `db/queries/activity_log_transcripts.sql`
- Modify: `db/queries/activity_types.sql`
- Modify: `db/queries/activity_logs.sql`
- Modify: `db/queries/interactions.sql`
- Test: `internal/api/activity_type_handlers_test.go`
- Test: `internal/api/activity_log_handlers_transcript_test.go`

**Step 1: Write the failing tests**

Add backend tests that pin the new contract:

- activity type responses include `systemType`
- Transcript create stamps `custom_field_values.system_type = "transcript"` on the server
- Transcript create or update produces a pending transcript-artifact row
- system-backed activity types cannot be updated or deleted

**Step 2: Run the tests to verify they fail**

Run:

```bash
go test ./internal/api -run 'Test(ActivityType|CreateActivityLog_Transcript|UpdateActivityLog_Transcript)' -v
```

Expected: FAIL because the schema, query surface, and handler behavior do not exist yet.

**Step 3: Write the minimal schema and query implementation**

Implement the migration and query surface:

- add `activity_types.system_type text`
- add a unique index for non-null `system_type`
- seed a built-in `Transcript` activity type row
- add `activity_log_transcripts`
- add sqlc queries to:
  - fetch activity types including `system_type`
  - get a transcript artifact row by `activity_log_id`
  - upsert a transcript artifact row
  - list pending transcript logs for processing
  - mark transcript processing status and errors
  - clear and replace transcript artifacts on updates
  - delete interaction chunks by interaction id for transcript reindexing

Then run:

```bash
make sqlc
```

**Step 4: Run the tests to verify they pass**

Run:

```bash
go test ./internal/api -run 'Test(ActivityType|CreateActivityLog_Transcript|UpdateActivityLog_Transcript)' -v
```

Expected: PASS

**Step 5: Skip commit**

Do not commit unless the user explicitly asks.

### Task 2: Extract a shared Gong transcript chunk builder

**Files:**

- Create: `internal/interactions/transcript_chunks_builder.go`
- Create: `internal/interactions/transcript_chunks_builder_test.go`
- Modify: `internal/gong/interactions.go`
- Modify: `internal/interactions/processors/gong_call.go`

**Step 1: Write the failing test**

Add tests for a shared helper that accepts:

- summary inputs
- transcript segments
- optional speaker affiliations

and returns:

- one summary chunk first
- the same `SpeakerTurn` chunks the existing `TranscriptChunker` would produce

Also pin the rule that the helper never falls back to `TextChunker`.

**Step 2: Run the test to verify it fails**

Run:

```bash
go test ./internal/interactions -run 'TestBuildTranscriptChunks' -v
```

Expected: FAIL because the shared helper does not exist.

**Step 3: Write the minimal implementation**

Create a helper that centralizes:

- summary chunk assembly
- transcript segment conversion
- `TranscriptChunker` invocation

Refactor both Gong code paths to call this helper:

- sync-time creation in `internal/gong/interactions.go`
- backfill-time processing in `internal/interactions/processors/gong_call.go`

Do not change Gong behavior beyond moving the logic behind the shared helper.

**Step 4: Run the test to verify it passes**

Run:

```bash
go test ./internal/interactions -run 'TestBuildTranscriptChunks' -v
```

Expected: PASS

**Step 5: Skip commit**

Do not commit unless the user explicitly asks.

### Task 3: Add transcript parsing and structured artifact generation for activity log transcripts

**Files:**

- Create: `internal/ai/transcriptlogs/types.go`
- Create: `internal/ai/transcriptlogs/parser.go`
- Create: `internal/ai/transcriptlogs/parser_test.go`
- Create: `internal/ai/transcriptlogs/prompt.go`
- Create: `internal/ai/transcriptlogs/prompt_test.go`
- Create: `internal/ai/transcriptlogs/response.go`

**Step 1: Write the failing tests**

Add focused tests that pin the parser and response contract:

- `Speaker: text` input becomes Gong-compatible segments
- timestamped lines preserve timing when present
- speaker turns without timestamps still produce segments with speaker labels
- unstructured paragraphs fall back to conservative turns
- prompt response parsing yields:
  - `shortSummary`
  - `detailedSummary`
  - `highlights`
  - `actionItems`
  - `callOutline`
  - `parsedTranscript`

**Step 2: Run the tests to verify they fail**

Run:

```bash
go test ./internal/ai/transcriptlogs -run 'Test(Parser|Prompt|Response)' -v
```

Expected: FAIL because the transcript-log package does not exist.

**Step 3: Write the minimal implementation**

Create a transcript-log package that:

- normalizes raw plain-text transcripts into Gong-compatible segment structs
- accepts missing timestamps
- emits a structured AI prompt that asks for JSON only
- parses the structured AI response into strongly typed Go structs

Use a response shape like:

```json
{
  "shortSummary": "string",
  "detailedSummary": "markdown string",
  "highlights": ["..."],
  "actionItems": [{"label": "...", "owner": "..."}],
  "callOutline": [{"section": "...", "startTime": 0, "duration": 0}],
  "parsedTranscript": []
}
```

**Step 4: Run the tests to verify they pass**

Run:

```bash
go test ./internal/ai/transcriptlogs -run 'Test(Parser|Prompt|Response)' -v
```

Expected: PASS

**Step 5: Skip commit**

Do not commit unless the user explicitly asks.

### Task 4: Add the transcript-log worker and persistence flow

**Files:**

- Create: `internal/ai/transcriptlogs/engine.go`
- Create: `internal/ai/transcriptlogs/engine_test.go`
- Modify: `cmd/ai-worker/main.go`
- Modify: `internal/ai/summarizers/gemini_summarizer.go`
- Modify: `internal/ai/summarizers/claude_summarizer.go`

**Step 1: Write the failing test**

Add engine tests that pin the worker behavior:

- pending Transcript logs are loaded from `activity_log_transcripts`
- raw transcript text is parsed and summarized
- derived artifacts are persisted to the companion table
- failures update `processing_status = 'failed'` and `last_error`
- success sets `processing_status = 'completed'` and queues interaction reindexing

**Step 2: Run the test to verify it fails**

Run:

```bash
go test ./internal/ai/transcriptlogs -run 'TestTranscriptLogEngine' -v
```

Expected: FAIL because the worker does not exist.

**Step 3: Write the minimal implementation**

Implement a transcript worker that:

- reads pending Transcript logs
- parses the raw transcript content
- generates structured artifacts with the existing AI client setup
- persists all derived fields into `activity_log_transcripts`
- marks the transcript row completed or failed
- requeues the `activity_log` interaction job after successful artifact generation

Add an `ai-worker` command such as:

```bash
./bin/ai-worker transcript-logs --batch-size 50
```

Do not add automatic task creation from transcript action items in this task.

**Step 4: Run the test to verify it passes**

Run:

```bash
go test ./internal/ai/transcriptlogs -run 'TestTranscriptLogEngine' -v
```

Expected: PASS

**Step 5: Skip commit**

Do not commit unless the user explicitly asks.

### Task 5: Teach activity-log indexing paths to branch to Gong-equivalent transcript chunking

**Files:**

- Modify: `internal/api/activity_interactions.go`
- Modify: `internal/ai/interaction_job_processor.go`
- Modify: `internal/interactions/processors/activity_log.go`
- Create: `internal/api/activity_interactions_transcript_test.go`
- Create: `internal/ai/interaction_job_processor_transcript_test.go`
- Modify: `internal/interactions/processors/process_batch_test.go`

**Step 1: Write the failing tests**

Add tests that pin Transcript activity-log indexing behavior:

- Transcript logs build one summary chunk plus transcript `SpeakerTurn` chunks
- Transcript logs use `short_summary` as preview when present
- Transcript logs do not call the generic `TextChunker`
- reindexing replaces old chunks instead of leaving stale chunks behind
- non-transcript activity logs keep the existing generic path

**Step 2: Run the tests to verify they fail**

Run:

```bash
go test ./internal/api ./internal/ai ./internal/interactions/processors -run 'Test.*Transcript.*ActivityLog' -v
```

Expected: FAIL because activity-log indexing does not branch on transcript system type yet.

**Step 3: Write the minimal implementation**

Update all activity-log indexing entry points to branch on `system_type`:

- inline creation in `internal/api/activity_interactions.go`
- queued creation in `internal/ai/interaction_job_processor.go`
- backfill path in `internal/interactions/processors/activity_log.go`

Transcript path:

- load the companion transcript artifacts
- build chunks with the shared transcript chunk helper from Task 2
- delete existing chunks before recreating them
- queue embed jobs for the new chunk set

Generic path:

- keep the existing subject-plus-content `TextChunker` behavior

**Step 4: Run the tests to verify they pass**

Run:

```bash
go test ./internal/api ./internal/ai ./internal/interactions/processors -run 'Test.*Transcript.*ActivityLog' -v
```

Expected: PASS

**Step 5: Skip commit**

Do not commit unless the user explicitly asks.

### Task 6: Extend the activity APIs and timeline reads for transcript-aware presentation

**Files:**

- Modify: `internal/api/activity_type_handlers.go`
- Modify: `internal/api/activity_log_handlers.go`
- Modify: `internal/api/company_activities_handlers.go`
- Modify: `internal/api/activity_queries.go`
- Create: `internal/api/activity_queries_transcript_test.go`
- Create: `internal/api/activity_log_handlers_transcript_read_test.go`

**Step 1: Write the failing tests**

Add tests that pin the read contract:

- `ActivityTypeResponse` includes `systemType`
- `ActivityLogResponse` includes `systemType` and `transcript`
- Transcript log detail returns transcript artifacts from the companion table
- activity timeline rows for Transcript logs use `shortSummary` as description
- `systemType=transcript` filtering works in activity log list endpoints

**Step 2: Run the tests to verify they fail**

Run:

```bash
go test ./internal/api -run 'Test(ActivityLog.*Transcript|BuildActivityLogUnionSQL_Transcript|ListActivityLogs_SystemTypeTranscript)' -v
```

Expected: FAIL because the read APIs and timeline query do not expose transcript data yet.

**Step 3: Write the minimal implementation**

Update the API layer to:

- expose `systemType` on activity types and activity logs
- join `activity_log_transcripts` in transcript detail reads
- extend `buildActivityLogUnionSQL()` so Transcript timeline descriptions prefer `short_summary`
- include transcript metadata needed for modal routing
- reject update and delete operations for system-backed activity types

**Step 4: Run the tests to verify they pass**

Run:

```bash
go test ./internal/api -run 'Test(ActivityLog.*Transcript|BuildActivityLogUnionSQL_Transcript|ListActivityLogs_SystemTypeTranscript)' -v
```

Expected: PASS

**Step 5: Skip commit**

Do not commit unless the user explicitly asks.

### Task 7: Add transcript-aware frontend types, routing, and modal presentation

**Files:**

- Modify: `web/src/api/types.ts`
- Modify: `web/src/api/client.ts`
- Create: `web/src/components/account/TranscriptActivityModal.tsx`
- Create: `web/src/components/account/TranscriptActivityModal.test.tsx`
- Create: `web/src/components/account/conversation/ConversationSummarySections.tsx`
- Modify: `web/src/components/account/GongCallModal.tsx`
- Modify: `web/src/components/account/LoggedActivityModal.tsx`
- Modify: `web/src/components/account/LogActivityModal.tsx`
- Modify: `web/src/components/account/tabs/OverviewTab.tsx`
- Modify: `web/src/components/settings/ActivityTypesSection.tsx`

**Step 1: Write the failing tests**

Add frontend tests that pin the UX:

- Transcript logs route to `TranscriptActivityModal`
- transcript modal renders:
  - short summary
  - detailed summary
  - highlights
  - action items
  - call outline
  - parsed transcript
- transcript modal shows processing and failed states
- system-backed activity types show a badge and locked controls in admin settings

**Step 2: Run the tests to verify they fail**

Run:

```bash
cd web && npm run test:run -- TranscriptActivityModal ActivityTypesSection
```

Expected: FAIL because the transcript modal and system-type UI do not exist.

**Step 3: Write the minimal implementation**

Update frontend types and components to:

- model `systemType` and transcript artifact fields
- add a dedicated `TranscriptActivityModal`
- extract reusable conversation sections from `GongCallModal.tsx`
- route Transcript logs from `OverviewTab.tsx` to the new modal
- keep `LoggedActivityModal` for non-transcript activity logs
- lock Transcript edit/delete controls in `ActivityTypesSection.tsx`
- optionally relabel the create modal textarea to `Transcript` when the Transcript type is selected

**Step 4: Run the tests to verify they pass**

Run:

```bash
cd web && npm run test:run -- TranscriptActivityModal ActivityTypesSection
```

Expected: PASS

**Step 5: Skip commit**

Do not commit unless the user explicitly asks.

### Task 8: Run focused regressions, then full project verification

**Files:**

- Verify only; no new files required unless a test exposes small cleanup work

**Step 1: Run focused backend tests**

Run:

```bash
go test ./internal/api ./internal/ai/transcriptlogs ./internal/interactions ./internal/interactions/processors -v
```

Expected: PASS

**Step 2: Run focused frontend tests**

Run:

```bash
cd web && npm run test:run
```

Expected: PASS

**Step 3: Run Go build and tests**

Run:

```bash
make build
go test ./...
```

Expected: PASS

**Step 4: Run lint and frontend build**

Run:

```bash
golangci-lint run
cd web && npm run lint
cd web && npm run build
```

Expected: PASS

**Step 5: Skip commit**

Do not commit unless the user explicitly asks.
