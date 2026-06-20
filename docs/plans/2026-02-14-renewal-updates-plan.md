# Renewal Updates Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Replace `companies.csm_renewal_notes` as the editable source of truth with an editable, audit-proven series of renewal updates that appear in the account Activity Timeline without re-ordering when edited.

**Architecture:** Store renewal updates as `activity_logs` rows flagged via `custom_field_values.system_type = "renewal_update"`. Maintain `companies.csm_renewal_notes` as a derived cache of the latest renewal update content. In the activities feed, treat renewal updates as having a fixed sort timestamp (their locked created time) while still surfacing edit metadata for display.

**Tech Stack:** Go (net/http), sqlc, PostgreSQL, React + TypeScript, TanStack Query, Vitest.

---

## Conventions / Constants

- Renewal update identification: `activity_logs.custom_field_values->>'system_type' = 'renewal_update'`
- Locked created time: `activity_logs.activity_date` (set on create; immutable for renewal updates)
- Derived cache: `companies.csm_renewal_notes` = latest renewal update content ordered by `activity_date DESC`

## Task 1: Add sqlc Queries For Renewal Updates + Cache Updates

**Files:**
- Modify: `db/queries/activity_logs.sql`
- Modify: `db/queries/companies.sql`

**Step 1: Write the failing Go compile check (optional)**

Rationale: sqlc-generated interfaces will be referenced by new handlers; compilation will fail until `make sqlc` is run.

Run: `go test ./...`
Expected: FAIL later (after handler changes) until sqlc is regenerated and code is updated.

**Step 2: Add renewal-update list + latest queries**

In `db/queries/activity_logs.sql`, add:
- `-- name: ListRenewalUpdatesByCompany :many`
  - Filter `al.company_id = $1`
  - Filter `al.custom_field_values->>'system_type' = 'renewal_update'`
  - `ORDER BY al.activity_date DESC, al.id DESC`
  - `LIMIT $2 OFFSET $3`
- `-- name: CountRenewalUpdatesByCompany :one`
  - Same filters, `SELECT COUNT(*)`
- `-- name: GetLatestRenewalUpdateContentByCompany :one`
  - Same filters
  - `ORDER BY al.activity_date DESC, al.id DESC`
  - `LIMIT 1`
  - Return at least: `content`, `activity_date`, `updated_at` (and optionally `id`)

In `db/queries/companies.sql`, add:
- `-- name: SetCompanyCSMRenewalNotesCache :exec`
  - `UPDATE companies SET csm_renewal_notes = $2, updated_at = NOW() WHERE id = $1;`

**Step 3: Regenerate sqlc**

Run: `make sqlc`
Expected: Success (new methods generated in `internal/db/*.go`).

**Step 4: Build backend**

Run: `make build`
Expected: PASS (may still fail until tasks below are implemented).

## Task 2: Add Backend Helper To Detect Renewal Updates

**Files:**
- Create: `internal/api/renewal_updates.go`
- Modify: `internal/api/activity_log_handlers.go`

**Step 1: Write failing unit test for detection helper**

Create `internal/api/renewal_updates_test.go`:
- Table-test JSON payloads for:
  - `{ "system_type": "renewal_update" }` => true
  - `{}` / `null` / other values => false

Run: `go test ./internal/api -run TestIsRenewalUpdate -v`
Expected: FAIL (helper not implemented).

**Step 2: Implement helper**

In `internal/api/renewal_updates.go`, add:
- `const renewalUpdateSystemType = "renewal_update"`
- `func isRenewalUpdateCustomFieldValues(raw json.RawMessage) bool` that safely parses JSON and checks `system_type`.

Run: `go test ./internal/api -run TestIsRenewalUpdate -v`
Expected: PASS.

## Task 3: Support Listing Renewal Updates (Filtered) Via Existing Activity Logs Endpoint

**Files:**
- Modify: `internal/api/activity_log_handlers.go`
- Modify: `db/queries/activity_logs.sql` (only if you prefer to reuse existing list query; otherwise already done in Task 1)
- Modify: `internal/api/server.go` (only if you add a new route; preferred is reusing existing route)

**Step 1: Add a failing handler test**

Add a test (or extend existing tests) verifying:
- `GET /api/companies/{id}/activity-logs?systemType=renewal_update` returns only renewal updates.

Run: `go test ./internal/api -run TestListActivityLogs_SystemTypeRenewalUpdate -v`
Expected: FAIL.

**Step 2: Implement query param + filtering**

In the list activity logs handler:
- Accept query param: `systemType` (string)
- If `systemType == "renewal_update"`:
  - Use `ListRenewalUpdatesByCompany`
  - Use `CountRenewalUpdatesByCompany`
- Else:
  - Keep current behavior

Run: `go test ./internal/api -run TestListActivityLogs_SystemTypeRenewalUpdate -v`
Expected: PASS.

## Task 4: Maintain Derived Cache (`companies.csm_renewal_notes`) On Create/Update/Delete

**Files:**
- Modify: `internal/api/activity_log_handlers.go`
- Modify: `internal/api/company_handlers.go` (only if needed)

**Step 1: Add failing tests**

Add handler-level tests:
1. Creating a renewal update sets the cache to the created content.
2. Creating a second (newer) renewal update updates cache to new content.
3. Editing an older (non-latest) renewal update does not change cache.
4. Editing the latest renewal update updates cache content.
5. Deleting the latest renewal update recomputes cache to the next-latest (or null if none).

Run: `go test ./internal/api -run TestRenewalUpdateCache -v`
Expected: FAIL.

**Step 2: Implement recompute function**

Add a function (same file or `internal/api/renewal_updates.go`) like:
- `func (s *Server) recomputeCompanyRenewalNotesCache(ctx context.Context, companyID pgtype.UUID) error`
  - calls `GetLatestRenewalUpdateContentByCompany`
  - if no row: set cache to null (use `SetCompanyCSMRenewalNotesCache(companyID, nil)` pattern or add a second query that accepts NULL)
  - else set cache to latest content

Call it from:
- `handleCreateActivityLog` after create if the created log is a renewal update
- `handleUpdateActivityLog` after update if the updated log is a renewal update
- `handleDeleteActivityLog` after delete if the deleted log is a renewal update

Run: `go test ./internal/api -run TestRenewalUpdateCache -v`
Expected: PASS.

## Task 5: Lock Created Time For Renewal Updates (Ignore/Reject `activityDate` Changes)

**Files:**
- Modify: `internal/api/activity_log_handlers.go`

**Step 1: Add failing test**

Test:
- Create renewal update with `activityDate = T1`
- Update it with `activityDate = T2`
- Verify stored `activityDate` remains `T1`

Run: `go test ./internal/api -run TestRenewalUpdate_ActivityDateLocked -v`
Expected: FAIL.

**Step 2: Implement lock**

In `handleUpdateActivityLog`:
- Detect renewal update from `existingLog.CustomFieldValues`
- If renewal update:
  - ignore `req.ActivityDate` (keep `activityDate = existingLog.ActivityDate`)
  - optionally also ignore attempts to remove the system marker in `customFieldValues`

Run: `go test ./internal/api -run TestRenewalUpdate_ActivityDateLocked -v`
Expected: PASS.

## Task 6: Audit-Proven Edits For Renewal Updates

**Files:**
- Modify: `internal/api/activity_log_handlers.go`
- Modify: `internal/audit/logger.go` (only if you need helper for hashing/truncation; otherwise do locally)

**Step 1: Add failing test**

Test that an update to a renewal update produces an audit log entry with `details` containing:
- `companyId`
- `activityLogId`
- `systemType: "renewal_update"`
- `changedFields`
- `before` / `after` (or at minimum hashes)
- `beforeHash` / `afterHash` (sha256 hex)

Run: `go test ./internal/api -run TestRenewalUpdateAuditDetails -v`
Expected: FAIL.

**Step 2: Implement details payload**

In `handleUpdateActivityLog`, before writing audit entry:
- Compare existing vs requested:
  - subject
  - content
  - custom_field_values (if relevant)
- Compute hashes (sha256) for full subject/content.
- Truncate long text in `details` (keep full proof via hashes).

Run: `go test ./internal/api -run TestRenewalUpdateAuditDetails -v`
Expected: PASS.

## Task 7: Prevent “Jump On Edit” In Account Activity Timeline

**Files:**
- Modify: `internal/api/activity_queries.go`
- Modify: `web/src/components/account/activity/TimelineItem.tsx`

**Step 1: Add failing backend test**

Add a test covering `queryActivitiesWithSearch(... sortBy=updated ...)`:
- Create 2 renewal updates at T1 < T2
- Update the older update later (so `updated_at` changes)
- Verify activities order remains T2 then T1 (older does not jump)

Run: `go test ./internal/api -run TestActivities_RenewalUpdateNoJumpOnEdit -v`
Expected: FAIL.

**Step 2: Implement feed semantics**

In `internal/api/activity_queries.go`, in the `activity_log` UNION SELECT:
- Set `occurred_at = a.activity_date`
- Set `last_activity_at = CASE WHEN a.custom_field_values->>'system_type'='renewal_update' THEN a.activity_date ELSE a.updated_at END`
- Add metadata:
  - `system_type`
  - `edited_at` (always `a.updated_at`)

Run: `go test ./internal/api -run TestActivities_RenewalUpdateNoJumpOnEdit -v`
Expected: PASS.

**Step 3: Show “Edited …” in UI without affecting sorting**

In `web/src/components/account/activity/TimelineItem.tsx`:
- For `activity.type === "activity_log"` and `metadata.system_type === "renewal_update"`:
  - If `metadata.edited_at` exists and is meaningfully > `occurredAt`, render a small "Edited ..." indicator.
- Do not use `activity.lastActivityAt` for renewal updates display if backend forces it to `occurredAt`.

Run: `cd web && npm run test:run`
Expected: PASS (after adding/updating tests in tasks below).

## Task 8: Frontend API: Add Renewal Updates Fetch Helpers

**Files:**
- Modify: `web/src/api/client.ts`
- Modify: `web/src/api/types.ts` (only if new request/response shapes are added)

**Step 1: Add failing unit test (optional)**

If you have API client tests, add one ensuring querystring includes `systemType=renewal_update`.

**Step 2: Implement API call**

Add:
- `api.listRenewalUpdates(companyId, limit, offset)` calling:
  - existing `GET /companies/{id}/activity-logs?systemType=renewal_update`

## Task 9: Replace `RenewalNotesEditor` With A Renewal Updates Modal/Widget

**Files:**
- Create: `web/src/components/renewals/RenewalUpdatesModal.tsx`
- Create: `web/src/components/renewals/RenewalUpdatesList.tsx`
- Modify: `web/src/pages/renewals.tsx`
- Delete or deprecate: `web/src/components/renewals/RenewalNotesEditor.tsx`
- Modify tests: `web/src/components/renewals/RenewalNotesEditor.test.tsx` (replace with tests for new UI)

**Step 1: Write failing component tests**

Add tests that:
- The modal lists renewal updates newest-first by created time.
- Creating a new update adds it to the top.
- Editing an older update preserves list order.

Run: `cd web && npm run test:run`
Expected: FAIL.

**Step 2: Implement modal + list**

Implement:
- List query via `api.listRenewalUpdates(...)`
- Create mutation via `api.createActivityLog(companyId, ...)` with:
  - `customFieldValues: { "system_type": "renewal_update" }`
  - `activityDate: new Date().toISOString()` (set once)
- Update mutation via `api.updateActivityLog(companyId, logId, ...)`:
  - do not send `activityDate`
  - keep `customFieldValues` including system marker
- Display:
  - Created time
  - Edited time (if different)
  - Editor: reuse `MarkdownTextarea`

**Step 3: Wire renewals table cell**

In `web/src/pages/renewals.tsx`:
- Keep showing the derived `renewal.csmRenewalNotes` as the preview text in the table.
- Add a "View updates" / click-to-open behavior that opens the modal for that company.

Run: `cd web && npm run test:run`
Expected: PASS.

## Task 10: Make Account Details “CSM Renewal Notes” Non-Editable (Use Timeline UI)

**Files:**
- Modify: `web/src/components/account/tabs/DetailsTab.tsx`

**Step 1: Update the field configuration**

Change `csmRenewalNotes` from editable textarea to:
- read-only display of derived cache, plus a button to open `RenewalUpdatesModal`

**Step 2: Add/adjust tests**

Run: `cd web && npm run test:run`
Expected: PASS.

## Task 11: Optional Backfill Of Existing `companies.csm_renewal_notes`

**Files:**
- Create: `cmd/c360/backfill_renewal_updates.go` (or similar CLI subcommand)
- Modify: `cmd/c360/main.go`

**Step 1: Implement a one-shot backfill**

For each company where `csm_renewal_notes` is non-empty:
- Create a renewal update activity log with:
  - content = existing notes
  - activity_date = NOW()
  - custom_field_values.system_type = "renewal_update"
  - custom_field_values.imported = true
- Recompute cache after insertion (or set it to same value)

Run: `go test ./...`
Expected: PASS.

## Verification (Required Before Completion)

Backend:
- Run: `make build`
- Run: `go test ./...`
- Run: `golangci-lint run`

Frontend:
- Run: `cd web && npm run build`
- Run: `cd web && npm run test:run`
- Run: `cd web && npm run lint`

## Notes About Commits

This plan includes “Commit” steps only as guidance; do not commit unless explicitly requested.

## Execution Options

Plan complete and saved to `docs/plans/2026-02-14-renewal-updates-plan.md`. Two execution options:

1. Subagent-Driven (this session): dispatch a fresh subagent per task and review between tasks.
2. Parallel Session (separate): open a new session in a dedicated worktree and execute with checkpoints.

Which approach?

