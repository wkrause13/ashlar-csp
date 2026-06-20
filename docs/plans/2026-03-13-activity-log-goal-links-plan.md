# Activity Log Goal Links Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Let manual account activity logs link to one or more account goals, keep those activities in the main timeline, and also render them under each linked goal in the account overview.

**Architecture:** Use the generic `goal_activity_links` table with `source_type = 'activity_log'`, extend activity-log and goal queries so handlers can read and write goal links transactionally, then wire multi-goal selection into the activity-log modals and render linked activity summaries under goal cards in the overview.

**Tech Stack:** PostgreSQL migrations, sqlc, Go HTTP handlers, React 19, TypeScript, TanStack Query, Vitest, Testing Library.

---

### Task 1: Add the goal-link query surface

**Files:**
- Create: `db/migrations/056_create_goal_activity_links.up.sql`
- Create: `db/migrations/056_create_goal_activity_links.down.sql`
- Modify: `db/queries/account_goals.sql`
- Modify: `db/queries/activity_logs.sql`

**Step 1: Write the failing backend tests**

Add or extend handler-level tests that require:
- creating a manual activity log with multiple goal ids
- rejecting a goal from a different company
- returning linked activity entries from the goal detail payload

**Step 2: Run the targeted tests to verify they fail**

Run:
- `go test ./internal/api/... -run 'TestHandle(Create|Update).*Activity.*Goal|TestHandleGetGoal.*Activity' -v`

Expected: FAIL because the schema, queries, and response shaping do not exist yet.

**Step 3: Add the migration and query definitions**

Create the generic link table with:
- foreign keys to `account_goals` and `companies`
- `source_type = 'activity_log'` rows targeting `activity_logs.id`
- uniqueness for each goal/source target
- cascade deletes through the owning goal/company

Add sqlc queries to:
- replace goal links for an activity log
- list goal links for one or more activity logs
- list linked activity summaries for one or more goals

**Step 4: Regenerate sqlc code**

Run:
- `make sqlc`

Expected: generated `internal/db` files include the new activity-log goal query methods.

### Task 2: Implement backend activity-log linking behavior

**Files:**
- Modify: `internal/api/activity_log_handlers.go`
- Modify: `internal/api/goal_handlers.go`
- Modify: `internal/api/company_related_handlers.go`
- Test: `internal/api/activity_log_handlers_test.go`
- Test: `internal/api/goal_handlers_test.go`

**Step 1: Implement create/update linkage transactionally**

Update the manual activity-log create and update flows to:
- accept submitted `goalIds`
- validate all goal ids belong to the same company as the activity log
- write the full desired link set inside the existing transaction
- clear links when `goalIds` is empty

**Step 2: Extend response payloads**

Expose linked goals on activity-log responses and linked activity summaries on goal responses used by the account overview.

**Step 3: Run targeted backend tests**

Run:
- `go test ./internal/api/... -run 'TestHandle(Create|Update).*Activity.*Goal|TestHandleGetGoal.*Activity|TestHandleList.*Activity.*Goal' -v`

Expected: PASS.

### Task 3: Add failing frontend tests for multi-goal activity linking

**Files:**
- Modify: `web/src/components/account/LogActivityModal.test.tsx`
- Modify: `web/src/components/account/LoggedActivityModal.test.tsx`
- Modify: `web/src/components/account/tabs/OverviewTab.test.tsx`
- Modify: `web/src/api/types.ts`

**Step 1: Write failing modal tests**

Cover:
- selecting multiple goals when logging activity
- editing linked goals on an existing manual activity
- clearing all linked goals
- disabling or hiding the goal control when the activity is not tied to a single account

**Step 2: Write a failing overview test**

Cover:
- a goal card rendering linked manual activity separately from linked tasks
- the same activity still rendering in the main timeline section

**Step 3: Run the targeted tests to verify they fail**

Run:
- `cd web && npm run test:run -- LogActivityModal LoggedActivityModal OverviewTab`

Expected: FAIL because the API types and UI controls do not support goal-linked activity yet.

### Task 4: Implement frontend goal-linking UI and overview rendering

**Files:**
- Modify: `web/src/api/types.ts`
- Modify: `web/src/api/client.ts`
- Modify: `web/src/components/account/LogActivityModal.tsx`
- Modify: `web/src/components/account/LoggedActivityModal.tsx`
- Modify: `web/src/components/account/tabs/OverviewTab.tsx`
- Modify: `web/src/mocks/account-data.ts`

**Step 1: Extend the client models**

Add the linked-goal fields needed by:
- activity-log create/update payloads
- activity-log responses
- goal overview responses with linked activity summaries

**Step 2: Implement the modal controls**

Use the account’s available goals to power a multi-select control in both activity modals, including edit and clear flows.

**Step 3: Render linked activity under goals**

Update the goal cards in `OverviewTab` to render linked activity in its own subsection while leaving the main timeline unchanged.

**Step 4: Run the targeted frontend tests**

Run:
- `cd web && npm run test:run -- LogActivityModal LoggedActivityModal OverviewTab`
- `cd web && npx tsc --noEmit`

Expected: PASS.

### Task 5: Full verification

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

Per repo rules, stop after verification and report the results without creating a commit.
