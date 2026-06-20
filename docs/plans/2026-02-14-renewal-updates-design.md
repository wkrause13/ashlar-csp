# Renewal Updates (Timeline + Audit-Proven Edits) Design

## Problem

Today "CSM Renewal Notes" is a single overwriteable field (`companies.csm_renewal_notes`). The user wants it to behave like status updates:

- Most recent update displayed at the top, older entries below (timeline).
- These updates should appear as activities in the Account Details Activity Timeline.
- Updates must be editable, but edits must be provable and clearly interpretable in the audit log.
- Editing an older update must not cause it to jump to the top of the activity timeline, even when the timeline is sorted by "updated".

## Goals

- Represent renewal updates as an ordered series of entries (newest-first in the renewal UI, historically ordered in the account timeline).
- Ensure each update is visible in the account activity timeline feed.
- Preserve "proof" of edits:
  - who edited
  - when
  - what changed (before/after or at least changed-fields + hashes)
- Keep table/list views working efficiently by continuing to expose a "latest renewal update" value on the company record.

## Non-Goals

- Building a full immutable edit-history system for activity logs (version table, diff viewer).
- Changing the global semantics of the activity timeline sorting for other activity types.
- Replacing the existing Audit Logs UI (we will rely on richer `details` JSON for interpretability).

## Current State (as discovered)

- "CSM Renewal Notes" is stored in `companies.csm_renewal_notes` and edited via `api.updateCompany(...)`.
- The account activity timeline already includes manual `activity_logs` as `type="activity_log"` items via `internal/api/activity_queries.go`.
- Audit logs for `activity_log` create/update/delete exist, but update entries currently only include `{"companyId": ...}` in `details`.

## Proposed Solution

### 1. Source Of Truth: `activity_logs` Renewal Updates

Model renewal updates as `activity_logs` rows with a dedicated `activity_types` entry, e.g.:

- `activity_types.name = "Renewal Update"`
- `activity_types.icon/color` set to a recognizable style

Each renewal update is:

- `activity_logs.company_id = <company>`
- `activity_logs.activity_type_id = <renewal_update_type_id>`
- `activity_logs.content = <markdown text>`
- `activity_logs.subject = optional` (can default to "Renewal Update" or be derived)

This ensures renewal updates show up as activities automatically, because the activities feed already unions in `activity_logs` as `type="activity_log"`.

### 2. Created Time Locked (Timeline Position)

Define the timeline position timestamp for renewal updates as `activity_logs.activity_date` set on create.

Policy: the "created time" (timeline position) is locked forever.

Implementation constraint:

- On update of a renewal update, reject/ignore incoming `activityDate` changes.
- The server is responsible for ensuring `activity_date` remains unchanged for renewal updates.

### 3. No Jump On Edit (Even When Sorted By "Updated")

The activity feed currently sorts by `last_activity_at` when `sortBy=updated`.

For renewal updates only:

- Use the fixed created timestamp (locked `activity_date`) for both:
  - `occurred_at` (created)
  - `last_activity_at` (sorting key for "updated")

This prevents edited older renewal updates from moving to the top when a user edits them.

To preserve edit visibility without affecting sorting:

- Add metadata for renewal updates in the activity feed selection:
  - `edited_at`: the real `activity_logs.updated_at`
  - optionally `edited_by_user_id` / `edited_by_name` (if available cheaply)

UI can render "Edited ..." based on this metadata while keeping chronological position stable.

### 4. Editable Renewal Updates UI

Replace the current "single field editor" UX with a "Renewal Updates" widget:

- Displays newest-first within that widget.
- Supports:
  - add new update (creates `activity_log` renewal update)
  - edit an existing update (updates that `activity_log`)
  - optional delete (existing activity log delete behavior)

Account Details Activity Timeline already shows `activity_log`; renewal updates appear there automatically.

### 5. Audit-Proven Edits (Interpretability + Proof)

For renewal update edits, audit entries must be self-explanatory in Audit Logs.

On update:

- Capture "before" values by fetching the existing activity log first (already done).
- Compute:
  - `changedFields`: list of fields changed (content/subject/custom fields, etc.)
  - `before`: prior values (possibly truncated)
  - `after`: new values (possibly truncated)
  - `beforeHash`/`afterHash`: SHA-256 hashes of full strings for proof if truncation occurs

Store these in `audit_logs.details` for `resource_type=activity_log`, `action=update`.

Audit Logs UI already displays `details` JSON in a tooltip; richer details make it interpretable without UI changes.

### 6. Keep `companies.csm_renewal_notes` As A Derived Cache

We keep `companies.csm_renewal_notes` as a derived "latest renewal update content" cache to support:

- renewals tables
- list views that expect a single `csmRenewalNotes` field

Maintenance strategy (application-layer, no DB triggers):

- After create/update/delete of a renewal update, recalculate the latest renewal update for that company and write it into `companies.csm_renewal_notes`.
- "Latest" is defined by the locked created time (`activity_date`), not by last edit time.

This preserves existing performance characteristics and minimizes changes across list UIs.

## API Impact (High-Level)

- New concept: renewal updates are just `activity_logs` with a specific `activity_type_id`.
- `PUT /companies/{id}/activity-logs/{logId}`:
  - disallow changing `activity_date` for renewal updates
  - write rich audit details for edits
- Activities feed (`GET /companies/{id}/activities`):
  - renewal updates should use fixed `activity_date` as both occurred and sort timestamp
  - include edit metadata (edited_at) to show "Edited" indicators

## Backfill / Migration

Optional (recommended):

- For companies with existing non-empty `companies.csm_renewal_notes`, create one initial renewal update:
  - `metadata.imported = true`
  - `activity_date = now()` (or a best-available timestamp if exists)
  - `content = companies.csm_renewal_notes`

Then continue using derived cache logic thereafter.

## Testing Strategy (High-Level)

- Backend:
  - Unit tests for activity feed ordering to ensure editing an older renewal update does not change ordering under `sortBy=updated`.
  - Handler tests for:
    - update ignores/rejects `activityDate` changes for renewal updates
    - audit details include before/after + hashes for renewal update edits
    - derived field recalculation after create/update/delete
- Frontend:
  - Component tests for renewal updates widget ordering (newest-first in widget).
  - Verify activity timeline item renders "Edited" indicator for renewal updates when edited metadata present.

## Open Questions (Resolved)

- Should created time be lockable? Yes: locked forever.
- Should editing older renewal updates jump them to top? No.

