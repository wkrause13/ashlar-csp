# Account Goals — Design Document

**Date:** 2026-03-13

## Overview

Add goal setting and tracking to Customer360 account detail pages. Customer success managers and other account stakeholders can define strategic goals for a single account, link concrete tasks to those goals, and track qualitative progress from the account overview experience and account-scoped AI chat.

This is an account-page feature first. The design intentionally stays within the existing API server, task model, and React account surfaces instead of introducing a new standalone goal service or reworking the separate MCP server.

## Key Decisions

- Goals are a parent layer above tasks. Tasks may optionally belong to one goal; standalone tasks continue to work as they do today.
- Goal status is manually managed by the goal owner. We do not auto-derive goal status from task completion.
- Each goal has a single owner, represented by an internal `users.id`.
- Goals are scoped to a single account (`company_id`).
- Goals are displayed in the Overview tab's Planned / Next card in this order: Upcoming Meetings -> Goals -> Upcoming Tasks.
- Goal creation uses a modal. Goal status can be changed inline from the overview card.
- Account-scoped AI chat integration extends the existing `/api/ai/chat` tool loop in `internal/api/ai_handlers.go`. Updating the standalone MCP server in `internal/mcp` is out of scope for this feature.

## V1 Constraints

- Goal linkage is stored on `tasks.goal_id`.
- A task can only be linked to a goal when it has exactly one effective account association, and that account matches the goal's `company_id`.
- "Effective account association" means:
  - the set of rows in `task_accounts` when any exist, or
  - the legacy `tasks.company_id` when no `task_accounts` rows exist.
- Multi-account tasks remain supported in the product, but they are not goal-eligible in v1. The API should reject attempts to link them to a goal with a `400`.
- Drag-and-drop reordering is out of scope for v1. `sort_order` exists for stable ordering and future UI improvements.

## Data Model

### `account_goals` table

| Column | Type | Constraints |
|--------|------|-------------|
| `id` | UUID | PRIMARY KEY, DEFAULT `gen_random_uuid()` |
| `company_id` | UUID | NOT NULL, FK -> `companies(id)` ON DELETE CASCADE |
| `title` | text | NOT NULL |
| `description` | text | nullable |
| `status` | text | NOT NULL, DEFAULT `'on_track'`, CHECK IN (`on_track`, `at_risk`, `off_track`, `complete`) |
| `owner_user_id` | UUID | NOT NULL, FK -> `users(id)` ON DELETE RESTRICT |
| `start_date` | date | nullable |
| `target_date` | date | nullable |
| `sort_order` | integer | NOT NULL, DEFAULT `0` |
| `created_at` | timestamptz | NOT NULL, DEFAULT `now()` |
| `updated_at` | timestamptz | NOT NULL, DEFAULT `now()` |

**Indexes**
- `idx_account_goals_company_id` on `company_id`

**Trigger**
- Reuse the existing `update_updated_at_column()` function so `updated_at` stays consistent with the rest of the schema.

### Task linkage

Add a nullable `goal_id` column to `tasks`:

- `goal_id UUID REFERENCES account_goals(id) ON DELETE SET NULL`
- `idx_tasks_goal_id` on `goal_id`

This keeps the common case simple while preserving the existing task model. The API layer enforces the single-account goal-eligibility rule described above.

### Migration files

- `055_create_account_goals.up.sql`
- `055_create_account_goals.down.sql`

## Backend Architecture

### Goal CRUD

- Implement goal CRUD in a new `internal/api/goal_handlers.go`.
- Register routes directly in `internal/api/server.go`; do not introduce a `withAuth` wrapper because auth is already applied globally by the server middleware.
- Add an `audit.ResourceGoal` constant so goal create/update/delete actions can be logged consistently.
- Default goal ownership on the backend by resolving the authenticated user's email to `users.id` via `GetUserIDByEmail`.

### Task integration

- Extend existing task create/update handlers to accept an optional `goalId`.
- Extend task responses so account surfaces and task modals can see the current goal association.
- Update account-scoped task retrieval so it includes tasks associated through `task_accounts`, not only rows where `tasks.company_id = $1`. This is a prerequisite for accurate account overview and AI responses.

### Goal list assembly

For `GET /api/companies/:id/goals`, avoid one query per goal:

1. Fetch all goals for the company.
2. Fetch all company tasks once with the updated account-scoped task query.
3. Group tasks by `goal_id` in Go.
4. Return goals with nested tasks.

This avoids an N+1 query pattern and keeps the API response aligned with the overview UI.

## API Endpoints

### Goal CRUD

| Method | Path | Handler | Description |
|--------|------|---------|-------------|
| `GET` | `/api/companies/:id/goals` | `handleListCompanyGoals` | List all goals for an account, including linked tasks. |
| `POST` | `/api/companies/:id/goals` | `handleCreateGoal` | Create a goal for an account. |
| `GET` | `/api/goals/:id` | `handleGetGoal` | Fetch a single goal with linked tasks. |
| `PATCH` | `/api/goals/:id` | `handleUpdateGoal` | Partially update title, description, status, owner, dates, or sort order. |
| `DELETE` | `/api/goals/:id` | `handleDeleteGoal` | Delete a goal. Linked tasks fall back to standalone tasks via `ON DELETE SET NULL`. |

### Task endpoint changes

- `POST /api/tasks`
  - Add optional `goalId`.
  - Reject goal linkage when the task would be multi-account or when the selected goal belongs to a different company.
- `PATCH /api/tasks/:id`
  - Add optional `goalId`.
  - Support set, change, and clear semantics.
- `GET /api/tasks/:id`
  - Include `goalId`.
  - Include `accounts` so `TaskDetailModal` can disable goal editing for multi-account tasks.
- `GET /api/companies/:id/tasks`
  - Include `goalId`.
  - Return tasks associated via either `tasks.company_id` or `task_accounts`.
- `GET /api/tasks`
  - Include `goalId` in the list payload so the frontend can preserve the association in future list/detail flows.

### Goal response shape

```json
{
  "id": "uuid",
  "companyId": "uuid",
  "title": "Achieve production deployment",
  "description": "Get the customer to production on Gloo Gateway by end of Q2",
  "status": "on_track",
  "ownerUserId": "uuid",
  "ownerName": "Jane Smith",
  "startDate": "2026-03-01",
  "targetDate": "2026-06-30",
  "sortOrder": 1,
  "tasks": [
    {
      "id": "uuid",
      "title": "Schedule architecture review",
      "status": "in_progress",
      "priority": "high",
      "dueDate": "2026-03-15",
      "goalId": "uuid",
      "assigneeName": "John Doe"
    }
  ],
  "createdAt": "2026-03-13T00:00:00Z",
  "updatedAt": "2026-03-13T00:00:00Z"
}
```

### Task detail response additions

`TaskDetailResponse` should include:

- `goalId: string | null`
- `accounts: Array<{ id: string; name: string }>`

That is enough for the task modal to show the current goal and decide whether reassignment is allowed.

## Query Changes

### New queries

Create `db/queries/account_goals.sql` with:

- `CreateAccountGoal`
- `GetAccountGoal`
- `ListCompanyGoals`
- `UpdateAccountGoal`
- `DeleteAccountGoal`

Use patch-friendly update semantics that allow:

- "no change" for omitted fields
- clearing nullable fields like `description`, `start_date`, and `target_date`
- stable ordering by incomplete goals first, then `sort_order`, then `created_at`

### Modified task queries

Update existing task queries instead of bolting on goal-specific write paths:

- `CreateTaskWithAssignee`
  - add nullable `goal_id`
- `UpdateTaskFields`
  - add `goal_id` handling with the same sentinel pattern already used for assignee fields
- `ListTasksByCompanyWithDetails`
  - include `goal_id`
  - change the company filter to:
    - match `tasks.company_id = $1`, or
    - match an `EXISTS` row in `task_accounts`
- `ListTasksFiltered`
  - include `goal_id` in the selected columns

Existing `GetTaskByID` already uses `SELECT *`, so `goal_id` will flow through after the migration.

## Frontend Changes

### Overview tab

Update `web/src/components/account/tabs/OverviewTab.tsx`:

1. Fetch company goals.
2. Render the Goals section between Upcoming Meetings and Upcoming Tasks.
3. Show linked tasks nested under expanded goals.
4. Keep completed goals hidden by default behind a toggle.
5. Filter the standalone Upcoming Tasks sections to `task.goalId == null`.

### Create Goal modal

Add `web/src/components/account/CreateGoalModal.tsx`:

- required title
- optional description
- status select
- owner select
- start and target dates

The backend remains the source of truth for defaulting `ownerUserId` to the current user when the client omits it.

### Create task modal

Update `CreateTaskModal.tsx`:

- Add an optional Goal selector when the modal has exactly one account context.
- When multi-account selection is active, disable goal selection and clear any selected goal.
- Support launching from a goal row with a preselected `goalId`.

### Task detail modal

Update `TaskDetailModal.tsx`:

- Show the current goal association when present.
- Allow changing or clearing the goal only when the task has exactly one effective account association.
- Use `accounts` from the task detail response to disable editing for multi-account tasks.

### Global tasks page

No new goal-specific list UI is required in v1. The global tasks page only needs to preserve and safely edit goal associations where the task is eligible.

## AI Chat Integration

Extend the existing account-scoped AI chat path rather than the standalone MCP server:

### Files

- `internal/ai/tools.go`
- `internal/ai/tools_test.go`
- `internal/api/ai_handlers.go`
- `web/src/components/ai-chat/AIChat.tsx`

### Tools

- `list_account_goals`
  - Parameters: none
  - Uses the current account context from `/api/ai/chat`
  - Returns goals with nested linked tasks
- `create_account_goal`
  - Parameters: `title` required; `description`, `status`, `start_date`, `target_date`, `owner_user_id` optional
  - Uses the current account context from `/api/ai/chat`
  - Defaults owner to the authenticated user when omitted

### Notes

- The chat system prompt should mention both tools.
- `toolExecutorContext.executeGeminiFunction` needs new cases for both tools.
- Streaming summaries and frontend tool labels should be updated so status text remains readable.
- `internal/mcp` is explicitly out of scope for this feature.

## Testing And Verification

### Backend tests

- Goal handler tests for create/list/get/update/delete
- Task handler tests for goal linking validation and clear semantics
- AI tool definition and execution tests for the new goal tools
- Audit logger tests for the new `goal` resource type

### Frontend tests

- Goal modal creation flow
- Overview goal rendering and completed-goal toggle
- Create task modal goal selection behavior
- Task detail modal goal edit/disable behavior

### Required verification

Before calling the work complete:

```bash
make build
go test ./...
golangci-lint run
cd web && npm run test:run
cd web && npm run build
cd web && npm run lint
```

## Out Of Scope

- Goal support for multi-account tasks
- Drag-and-drop goal reordering
- Standalone MCP server parity in `internal/mcp`
