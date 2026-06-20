# Account Goals Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Add account goals to account detail pages, including task linkage, account-scoped AI chat support, and goal-aware task editing on account surfaces.

**Architecture:** Introduce an `account_goals` table plus `tasks.goal_id`, but keep goal logic inside the existing API server and task system. In v1, goal-linked tasks must have exactly one effective account association matching the goal's company; multi-account tasks remain unsupported for goal linkage. Account chat support extends `/api/ai/chat` in `internal/api/ai_handlers.go`, not the standalone MCP server in `internal/mcp`.

**Tech Stack:** Go 1.25+, PostgreSQL 17, sqlc, pgx/v5, React 19, TypeScript, TanStack Query v5, Radix UI, Tailwind CSS v4

**Execution Notes:** Use the existing global auth middleware; do not introduce `withAuth`. Do not commit unless explicitly asked. Run the full verification checklist before claiming completion.

**Worktree:** `/Users/wkrause/development/customer360/.worktrees/account-goals`

**Design Doc:** `docs/plans/2026-03-13-account-goals-design.md`

---

### Task 1: Database Migration

**Files:**
- Create: `db/migrations/055_create_account_goals.up.sql`
- Create: `db/migrations/055_create_account_goals.down.sql`

**Step 1: Create the up migration**

Add:

- `account_goals` table
- `idx_account_goals_company_id`
- `tasks.goal_id`
- `idx_tasks_goal_id`
- an `account_goals` trigger using `update_updated_at_column()`

Use this shape:

```sql
CREATE TABLE account_goals (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    title text NOT NULL,
    description text,
    status text NOT NULL DEFAULT 'on_track'
        CHECK (status IN ('on_track', 'at_risk', 'off_track', 'complete')),
    owner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    start_date date,
    target_date date,
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_account_goals_company_id ON account_goals(company_id);

CREATE TRIGGER update_account_goals_updated_at
    BEFORE UPDATE ON account_goals
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

ALTER TABLE tasks
    ADD COLUMN goal_id uuid REFERENCES account_goals(id) ON DELETE SET NULL;

CREATE INDEX idx_tasks_goal_id ON tasks(goal_id);
```

**Step 2: Create the down migration**

Reverse the trigger, index, column, and table in the safe order:

```sql
DROP TRIGGER IF EXISTS update_account_goals_updated_at ON account_goals;
DROP INDEX IF EXISTS idx_tasks_goal_id;
ALTER TABLE tasks DROP COLUMN IF EXISTS goal_id;
DROP INDEX IF EXISTS idx_account_goals_company_id;
DROP TABLE IF EXISTS account_goals;
```

**Step 3: Run the migration**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals && make migrate-up
```

Expected: migration `055_create_account_goals` applies cleanly.

---

### Task 2: sqlc Queries And Generated Types

**Files:**
- Create: `db/queries/account_goals.sql`
- Modify: `db/queries/tasks.sql`
- Modify: `db/queries/tasks_list.sql`

**Step 1: Add goal CRUD queries**

Create `db/queries/account_goals.sql` with:

- `CreateAccountGoal`
- `GetAccountGoal`
- `ListCompanyGoals`
- `UpdateAccountGoal`
- `DeleteAccountGoal`

Requirements:

- `GetAccountGoal` and `ListCompanyGoals` should join `users` for `owner_name`
- `ListCompanyGoals` should order incomplete goals first, then `sort_order`, then `created_at`
- `UpdateAccountGoal` should support omitted fields and explicit clearing of nullable fields using boolean flags, matching the existing sqlc patch style used elsewhere

**Step 2: Add goal support to task mutation queries**

Update `db/queries/tasks.sql`:

- `CreateTaskWithAssignee`
  - add `goal_id` to the insert column list and values
- `UpdateTaskFields`
  - add a `goal_id` argument
  - support:
    - `''` = no change
    - `'__clear__'` = set `goal_id` to NULL
    - UUID string = set `goal_id`

**Step 3: Fix account-scoped task retrieval**

Update `ListTasksByCompanyWithDetails` in `db/queries/tasks.sql`:

- include `goal_id` in the selected columns
- stop filtering only on `tasks.company_id = $1`
- use the effective account rule:

```sql
WHERE t.archived = false
  AND (
      t.company_id = $1
      OR EXISTS (
          SELECT 1
          FROM task_accounts ta
          WHERE ta.task_id = t.id
            AND ta.company_id = $1
      )
  )
```

This avoids duplicate rows while making account pages and AI tooling see multi-account task associations correctly.

**Step 4: Expose `goal_id` in task list queries**

Update `db/queries/tasks_list.sql`:

- add `t.goal_id` to `ListTasksFiltered`
- leave filtering behavior unchanged for now

**Step 5: Regenerate sqlc**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals && make sqlc
```

Expected: generated code updates cleanly in `internal/db/`.

**Step 6: Verify the generated code compiles**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals && go build ./...
```

Expected: build passes.

---

### Task 3: Goal API And Audit Support

**Files:**
- Create: `internal/api/goal_handlers.go`
- Modify: `internal/api/server.go`
- Modify: `internal/audit/logger.go`
- Modify: `internal/audit/logger_test.go`
- Create: `internal/api/goal_handlers_test.go`

**Step 1: Add a goal audit resource**

In `internal/audit/logger.go`, add:

```go
ResourceGoal = "goal"
```

Update audit logger tests so the new resource constant is covered.

**Step 2: Implement goal handler request and response types**

Create `internal/api/goal_handlers.go` with:

- `GoalResponse`
- `CreateGoalRequest`
- `UpdateGoalRequest`

Requirements:

- use `PATCH` semantics for updates
- support nullable `description`, `startDate`, and `targetDate`
- include nested `[]TaskResponse`

**Step 3: Implement goal CRUD handlers**

Add:

- `handleListCompanyGoals`
- `handleCreateGoal`
- `handleGetGoal`
- `handleUpdateGoal`
- `handleDeleteGoal`

Key requirements:

- default `owner_user_id` by resolving `getUserFromContext(ctx).Email` through `GetUserIDByEmail`
- validate status values
- validate date strings
- write audit logs for create, update, and delete
- return nested tasks grouped by `goalId`

For `handleListCompanyGoals`, do not query tasks per goal. Fetch company tasks once with `ListTasksByCompanyWithDetails`, then group by `goal_id`.

**Step 4: Register routes using current server conventions**

In `internal/api/server.go`, add:

```go
s.mux.HandleFunc("GET /api/companies/{id}/goals", s.handleListCompanyGoals)
s.mux.HandleFunc("POST /api/companies/{id}/goals", s.handleCreateGoal)
s.mux.HandleFunc("GET /api/goals/{id}", s.handleGetGoal)
s.mux.HandleFunc("PATCH /api/goals/{id}", s.handleUpdateGoal)
s.mux.HandleFunc("DELETE /api/goals/{id}", s.handleDeleteGoal)
```

Do not wrap these in `withAuth`; the server already authenticates non-public routes.

**Step 5: Add handler tests**

Cover:

- create goal
- missing title
- invalid status
- list goals with grouped tasks
- patching nullable fields
- delete goal
- default owner resolution by authenticated email

**Step 6: Run focused backend tests**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals && go test ./internal/api/... -run 'TestGoal|TestHandle.*Goal' -v
```

Expected: goal handler tests pass.

---

### Task 4: Task API Goal Linking

**Files:**
- Modify: `internal/api/task_handlers.go`
- Modify: `internal/api/company_related_handlers.go`

**Step 1: Extend task request types**

In `internal/api/task_handlers.go`:

- add `GoalID *string \`json:"goalId,omitempty"\`` to `CreateTaskRequest`
- add `GoalID *string \`json:"goalId,omitempty"\`` to `UpdateTaskRequest`

Use the same request semantics already used for optional fields:

- omitted `goalId` = no change on PATCH
- empty string or `"__clear__"` = clear goal association
- UUID string = link to goal

**Step 2: Add goal eligibility validation**

Create helper logic that:

1. loads the target goal
2. computes the effective account set:
   - on create, from `req.AccountIDs` or legacy `req.CompanyID`
   - on update, from `GetTaskAccounts`, or fallback `task.CompanyID` when there are no task-account rows
3. rejects linking when the task has more than one effective account
4. rejects linking when the effective account does not equal `goal.company_id`

Use the same validation on both create and update paths.

**Step 3: Pass `goal_id` through task mutations**

Update task create/update logic to use the new sqlc fields:

- `handleCreateTask`
  - validate goal eligibility before insert
  - populate `CreateTaskWithAssigneeParams.GoalID`
- `handleUpdateTask`
  - validate requested goal changes before update
  - pass the sentinel-aware `GoalID` value into `UpdateTaskFields`

**Step 4: Extend task responses**

Update API responses to include `goalId` where relevant:

- `TaskResponse`
- `TaskDetailResponse`
- `TaskListItem`

Also update `handleGetTask` to return `accounts` using `GetTaskAccounts` so the frontend can disable goal editing for multi-account tasks.

**Step 5: Keep company task responses goal-aware**

In `internal/api/company_related_handlers.go`, populate `goalId` in `handleGetCompanyTasks`.

This ensures OverviewTab can distinguish grouped goal tasks from standalone tasks without a second fetch.

**Step 6: Run focused backend tests**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals && go test ./internal/api/... -run 'TestTask.*Goal|TestHandleUpdateTask|TestHandleCreateTask' -v
```

Expected: task handler tests pass, including invalid goal-link cases.

---

### Task 5: Frontend Types And API Client

**Files:**
- Modify: `web/src/api/types.ts`
- Modify: `web/src/api/client.ts`

**Step 1: Add goal types**

In `web/src/api/types.ts`, add:

- `GoalStatus`
- `Goal`
- `CreateGoalRequest`
- `UpdateGoalRequest`

**Step 2: Extend task types**

Update:

- `Task` with `goalId: string | null`
- `TaskDetail` with `accounts: TaskAccountInfo[]`
- `TaskListItem` with `goalId: string | null`

**Step 3: Add goal API client methods**

In `web/src/api/client.ts`, add:

- `listCompanyGoals(companyId)`
- `createGoal(companyId, data)`
- `getGoal(goalId)`
- `updateGoal(goalId, data)` using `PATCH`
- `deleteGoal(goalId)`

**Step 4: Extend task client method signatures**

Update:

- `createTask(...)` to accept `goalId?: string`
- `updateTask(...)` to accept `goalId?: string`

**Step 5: Verify TypeScript compiles**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals/web && npx tsc --noEmit
```

Expected: no type errors.

---

### Task 6: Create Goal Modal

**Files:**
- Create: `web/src/components/account/CreateGoalModal.tsx`

**Step 1: Build the modal**

Follow the `CreateTaskModal` patterns for dialog structure and field styling.

Requirements:

- required title
- optional description
- status select
- owner select from `api.getActiveUsers()`
- start date
- target date
- submit with `api.createGoal(companyId, data)`

Keep `ownerUserId` optional in the request so the backend can default it safely.

**Step 2: Add basic component coverage if no test exists**

Create a focused test if practical, otherwise cover the flow through the overview tab test added later.

**Step 3: Verify frontend compilation**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals/web && npx tsc --noEmit
```

Expected: no type errors.

---

### Task 7: OverviewTab Goal Section

**Files:**
- Modify: `web/src/components/account/tabs/OverviewTab.tsx`
- Create: `web/src/components/account/tabs/OverviewTab.test.tsx`

**Step 1: Fetch and manage goals**

Add:

- `useQuery` for `["companyGoals", company.id]`
- local state for:
  - create-goal modal open state
  - expanded goals
  - show-completed toggle
  - optional preselected goal ID when launching the task modal from a goal row

**Step 2: Add a `GoalItem` renderer**

Render:

- status dot
- title
- target date
- inline status select
- expand/collapse affordance
- nested linked tasks
- `+ Add Task` action

Use nested `TaskItem` rows for linked tasks so the existing task UI remains recognizable.

**Step 3: Reorder Planned / Next**

Make the card sections:

1. Upcoming Meetings
2. Goals
3. Upcoming Tasks

Standalone task sections must filter to `task.goalId == null`.

**Step 4: Wire invalidation**

After goal create/update/delete or linked task create/update/delete, invalidate:

- `["companyGoals", company.id]`
- `["companyTasks", company.id]`
- any relevant task detail queries

**Step 5: Add focused UI coverage**

Test:

- goals render between meetings and standalone tasks
- completed goals hide by default
- standalone task sections exclude linked tasks

**Step 6: Run frontend tests**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals/web && npm run test:run -- OverviewTab
```

Expected: overview goal tests pass.

---

### Task 8: Goal Linking In Task Modals

**Files:**
- Modify: `web/src/components/account/CreateTaskModal.tsx`
- Modify: `web/src/components/account/TaskDetailModal.tsx`
- Modify: `web/src/pages/tasks.tsx`

**Step 1: Update CreateTaskModal**

Add an optional goal selector that:

- loads goals when exactly one account context is selected
- supports `initialGoalId` for launches from a goal row
- clears and disables goal selection when the modal is in multi-account mode

Keep the current multi-account task behavior intact for the global tasks page.

**Step 2: Update TaskDetailModal**

Add goal editing that:

- loads company goals when the task has an eligible single-account context
- shows the current linked goal
- allows change/clear when eligible
- disables editing with helper text when the task has multiple effective accounts

Use `taskDetail.accounts` to decide eligibility.

**Step 3: Update callers only as needed**

If `CreateTaskModal` gains new optional props such as `initialGoalId`, update the account overview and tasks page call sites to pass them where helpful.

**Step 4: Run focused frontend tests**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals/web && npm run test:run -- CreateTaskModal TaskDetailModal
```

Expected: modal goal-link tests pass.

---

### Task 9: Account AI Chat Goal Tools

**Files:**
- Modify: `internal/ai/tools.go`
- Modify: `internal/ai/tools_test.go`
- Modify: `internal/api/ai_handlers.go`
- Modify: `web/src/components/ai-chat/AIChat.tsx`

**Step 1: Extend tool definitions**

In `internal/ai/tools.go`, add:

- `list_account_goals`
- `create_account_goal`

Update `internal/ai/tools_test.go` for:

- tool count
- tool names
- valid JSON schema coverage

**Step 2: Extend the AI chat prompt and dispatcher**

In `internal/api/ai_handlers.go`:

- mention the new tools in `chatSystemPromptWithTools`
- add `executeListAccountGoals`
- add `executeCreateAccountGoal`
- add dispatch cases in `executeGeminiFunction`

Important:

- use the current `companyID` from chat context
- do not let the model choose arbitrary `company_id`
- default owner via the authenticated user's email if `owner_user_id` is omitted

**Step 3: Keep streaming status readable**

Update:

- `summarizeToolResult(...)` in `internal/api/ai_handlers.go`
- tool label mapping in `web/src/components/ai-chat/AIChat.tsx`

**Step 4: Run focused AI tests**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals && go test ./internal/ai ./internal/api/... -run 'TestCSMTools|Test.*AI.*' -v
```

Expected: tool definition and AI handler tests pass.

---

### Task 10: Full Verification

**Step 1: Build the backend**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals && make build
```

Expected: all binaries compile.

**Step 2: Run all Go tests**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals && go test ./...
```

Expected: all Go tests pass.

**Step 3: Run Go lint**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals && golangci-lint run
```

Expected: no lint errors.

**Step 4: Run frontend tests**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals/web && npm run test:run
```

Expected: frontend tests pass.

**Step 5: Run frontend build**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals/web && npm run build
```

Expected: frontend production build succeeds.

**Step 6: Run frontend lint**

Run:

```bash
cd /Users/wkrause/development/customer360/.worktrees/account-goals/web && npm run lint
```

Expected: no lint errors.

**Step 7: Stop without committing**

Summarize results, note any follow-up risks, and wait for explicit instruction before creating commits.
