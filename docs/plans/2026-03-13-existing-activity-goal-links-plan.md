# Existing Activity Goal Links Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Let CSMs link existing synced account activity such as Gong calls, meetings, email threads, and tickets to account goals from inside each activity detail modal, while keeping those items in the main timeline and also rendering them under each linked goal in the overview.

**Architecture:** Replace the current manual-activity-only goal linkage with a generic goal activity link model keyed by `goal_id`, `company_id`, `source_type`, and either `source_record_id` or `conversation_key`. Expose canonical source identity on activity responses, wire modal-level goal linking against those source identities, and render linked activity under goal cards using a shared summary shape instead of the current manual-log-only goal activity payload.

**Tech Stack:** PostgreSQL migrations, sqlc, Go HTTP handlers, React 19, TypeScript, TanStack Query, Vitest, Testing Library.

---

### Task 1: Add the generic goal-activity link schema

**Files:**
- Create: `db/migrations/056_create_goal_activity_links.up.sql`
- Create: `db/migrations/056_create_goal_activity_links.down.sql`
- Modify: `db/queries/account_goals.sql`
- Modify: `db/queries/activity_logs.sql`

**Step 1: Write the failing backend tests**

Add or extend tests that require:
- linking a Gong call to a goal by source record id
- linking an email thread to a goal by `thread_id`
- listing goal-linked activity as a generic cross-source summary
- preserving existing manual activity-log links via migration-compatible query behavior

**Step 2: Run the targeted tests to verify they fail**

Run:
- `go test ./internal/api/... -run 'Test(Goal.*LinkedActivity|Handle(Link|Update).*Goal.*Activity|.*EmailThread.*Goal)' -v`

Expected: FAIL because the shared schema and query surface do not exist yet.

**Step 3: Add the migration and query definitions**

Create a new generic table with:
- `goal_id uuid not null`
- `company_id uuid not null`
- `source_type text not null`
- nullable `source_record_id uuid`
- nullable `conversation_key text`
- check constraint requiring exactly one target mechanism
- uniqueness across `(goal_id, source_type, source_record_id, conversation_key)`
- cascade deletes from goals

Add sqlc queries to:
- upsert or replace goal links for a source target
- list goal links by activity-log ids for backward-compatible activity-log responses
- list goal links by source target for modal loading
- list linked goal activity summaries by company for goal-card rendering

**Step 4: Regenerate sqlc code**

Run:
- `make sqlc`

Expected: generated `internal/db` files include the new generic goal activity link methods.

### Task 2: Add canonical source identity to activity responses

**Files:**
- Modify: `internal/api/company_activities_handlers.go`
- Modify: `internal/api/activity_queries.go`
- Modify: `web/src/api/types.ts`
- Test: `internal/api/company_activities_handlers_test.go`

**Step 1: Write the failing tests**

Cover:
- account activity responses exposing `sourceType`
- source-backed activities exposing `sourceRecordId`
- Gmail thread activity exposing `conversationKey`
- activity-log responses continuing to expose their source record id cleanly

**Step 2: Run the targeted tests to verify they fail**

Run:
- `go test ./internal/api/... -run 'Test(ActivityResponse|HandleGetActivity).*Source' -v`

Expected: FAIL because the response shape does not currently expose canonical source identity.

**Step 3: Implement the response shape**

Extend `ActivityResponse` and all builders so callers can reliably distinguish:
- interaction id used for modal deep linking and pinning
- source type
- source record id
- conversation key for thread-like items

**Step 4: Verify the targeted tests pass**

Run:
- `go test ./internal/api/... -run 'Test(ActivityResponse|HandleGetActivity).*Source' -v`

Expected: PASS.

### Task 3: Implement backend link/unlink behavior for synced activity surfaces

**Files:**
- Modify: `internal/api/goal_handlers.go`
- Modify: `internal/api/server.go`
- Create: `internal/api/goal_activity_link_handlers.go`
- Test: `internal/api/goal_activity_link_handlers_test.go`
- Modify: `internal/api/activity_log_goal_response_test.go`
- Modify: `internal/api/goal_activity_response_test.go`

**Step 1: Write the failing backend tests**

Cover:
- linking and clearing a Gong call from a goal
- linking and clearing a calendar event from a goal
- linking and clearing an email thread from a goal
- linking a Zendesk ticket-level surface from a goal modal
- rejecting cross-company goal links
- goal list responses returning linked activity from multiple source types

**Step 2: Run the targeted tests to verify they fail**

Run:
- `go test ./internal/api/... -run 'TestHandle(Set|Clear).*Goal.*Activity|TestGoalListResponseIncludes.*LinkedActivity' -v`

Expected: FAIL because the handlers and response shaping do not exist yet.

**Step 3: Implement the minimal handlers**

Add endpoints to:
- list linked goals for a source target
- replace linked goals for a source target

Validation rules:
- all linked goals must belong to the same company
- email surfaces use `conversation_key`
- non-email surfaces use `source_record_id`
- ticket modal links the parent ticket target, not a specific comment

**Step 4: Update goal response shaping**

Return a generic linked activity summary including:
- `sourceType`
- `sourceRecordId` or `conversationKey`
- display title/preview/date
- enough metadata for the overview to open the correct modal

**Step 5: Verify the targeted tests pass**

Run:
- `go test ./internal/api/... -run 'TestHandle(Set|Clear).*Goal.*Activity|TestGoalListResponseIncludes.*LinkedActivity|TestCreateActivityLogResponseIncludesGoalsField|TestUpdateActivityLogWithoutGoalIDsPreservesExistingLinks' -v`

Expected: PASS.

### Task 4: Add failing frontend tests for modal-level goal linking

**Files:**
- Create: `web/src/components/account/GoalLinkControl.tsx`
- Create: `web/src/components/account/GoalLinkControl.test.tsx`
- Modify: `web/src/components/account/EmailModal.tsx`
- Modify: `web/src/components/account/CalendarEventModal.tsx`
- Modify: `web/src/components/account/GongCallModal.tsx`
- Modify: `web/src/components/account/TicketModal.tsx`
- Modify: `web/src/components/account/tabs/OverviewTab.test.tsx`

**Step 1: Write the failing frontend tests**

Cover:
- email modal linking the whole thread to multiple goals
- Gong call modal linking a call surface to goals
- meeting modal linking a calendar event to goals
- ticket modal loading and editing goal links for the ticket surface
- overview goal cards rendering linked synced activity items and still opening the right modal

**Step 2: Run the targeted tests to verify they fail**

Run:
- `cd web && npm run test:run -- GoalLinkControl EmailModal CalendarEventModal GongCallModal TicketModal OverviewTab`

Expected: FAIL because the modal controls and API models do not support synced goal-linked activity.

### Task 5: Implement frontend modal controls and overview rendering

**Files:**
- Modify: `web/src/api/types.ts`
- Modify: `web/src/api/client.ts`
- Create: `web/src/components/account/GoalLinkControl.tsx`
- Modify: `web/src/components/account/EmailModal.tsx`
- Modify: `web/src/components/account/CalendarEventModal.tsx`
- Modify: `web/src/components/account/GongCallModal.tsx`
- Modify: `web/src/components/account/TicketModal.tsx`
- Modify: `web/src/components/account/tabs/OverviewTab.tsx`
- Modify: `web/src/mocks/account-data.ts`

**Step 1: Extend the client models**

Add API types and client methods for:
- generic goal-linked activity summaries
- modal goal-link loading and replacement
- canonical source identity on `Activity`

**Step 2: Implement the shared modal control**

Create one reusable goal-link control that:
- loads company goals
- loads current links for the source target
- supports multi-select add/remove/clear
- writes the full desired set back through the API

**Step 3: Wire the control into each modal**

Insert it into the header action row of:
- `EmailModal`
- `CalendarEventModal`
- `GongCallModal`
- `TicketModal`

Use thread-level linking for email and parent-ticket linking for Zendesk.

**Step 4: Update goal-card rendering**

Render generic linked activity under each goal with:
- source-aware labels/icons
- click handling that opens the correct modal
- continued support for manual activity logs and existing tasks

**Step 5: Verify the targeted frontend tests pass**

Run:
- `cd web && npm run test:run -- GoalLinkControl EmailModal CalendarEventModal GongCallModal TicketModal OverviewTab`
- `cd web && npx tsc --noEmit`

Expected: PASS.

### Task 6: Full verification

**Files:**
- No additional code changes expected

**Step 1: Backend verification**

Run:
- `make build`
- `go test ./...`
- `golangci-lint run`

**Step 2: Frontend verification**

Run:
- `cd web && npm run test:run`
- `cd web && npm run lint`
- `cd web && npm run build`

**Step 3: Do not commit**

Per repo rules, stop after verification and report results without creating a commit.
