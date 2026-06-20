# Account Goal Durable Model Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Add durable structured goal metadata and per-activity attribution rationale while preserving existing goal and activity-link behavior.

**Architecture:** Extend the existing `account_goals` and `goal_activity_links` schema, sqlc queries, Go API handlers, and frontend API types. Keep the current endpoints and `goalIds` request shape backward-compatible, while adding richer attribution payloads for future agent workflows.

**Tech Stack:** PostgreSQL migrations, sqlc, Go HTTP handlers/tests, React TypeScript API types.

---

### Task 1: Add Failing Goal Metadata API Tests

**Files:**
- Modify: `internal/api/goal_handlers_test.go`
- Modify: `internal/api/ai_goal_tools_test.go`

**Step 1: Write failing tests**

Add tests that require:
- `POST /api/companies/{id}/goals` accepts `goalStatement`, `whyThisMatters`, `evidenceSummary`, `successIndicators`, and `evidenceStrength`.
- `PATCH /api/goals/{id}` can update and clear the nullable structured text fields.
- `GET /api/companies/{id}/goals` includes the new fields in response payloads.
- AI `create_account_goal` accepts snake_case equivalents: `goal_statement`, `why_this_matters`, `evidence_summary`, `success_indicators`, `evidence_strength`.

**Step 2: Run tests to verify failure**

Run:

```bash
go test ./internal/api -run 'TestGoal(Create|Update|List).*Structured|TestExecuteGeminiFunction_CreateAccountGoal.*Structured' -v
```

Expected: FAIL because request structs, DB params, and response structs do not expose the new fields.

### Task 2: Add Goal Metadata Schema And Queries

**Files:**
- Create: `db/migrations/058_account_goal_structured_fields.up.sql`
- Create: `db/migrations/058_account_goal_structured_fields.down.sql`
- Modify: `db/queries/account_goals.sql`

**Step 1: Add migration**

Add columns to `account_goals`:

```sql
ALTER TABLE account_goals
    ADD COLUMN IF NOT EXISTS goal_statement text,
    ADD COLUMN IF NOT EXISTS why_this_matters text,
    ADD COLUMN IF NOT EXISTS evidence_summary text,
    ADD COLUMN IF NOT EXISTS success_indicators jsonb NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS evidence_strength text NOT NULL DEFAULT 'medium'
        CHECK (evidence_strength IN ('low', 'medium', 'high'));
```

The down migration drops those columns.

**Step 2: Update queries**

Update `CreateAccountGoal` to insert the new fields.

Update `UpdateAccountGoal` to support set/clear semantics for:
- `goal_statement`
- `why_this_matters`
- `evidence_summary`
- `success_indicators`
- `evidence_strength`

**Step 3: Regenerate sqlc**

Run:

```bash
make sqlc
```

Expected: generated `internal/db/account_goals.sql.go`, `internal/db/models.go`, and `internal/db/querier.go` include the new fields and params. Do not manually edit generated files.

### Task 3: Implement Goal Metadata API Behavior

**Files:**
- Modify: `internal/api/goal_handlers.go`
- Modify: `internal/api/ai_handlers.go`
- Modify: `internal/ai/tools.go`

**Step 1: Implement validation helpers**

Add:
- `validEvidenceStrengths`
- `isValidEvidenceStrength`
- `parseSuccessIndicators`
- nullable patch handling for each structured text field.

**Step 2: Wire HTTP create/update/list/get**

Map API fields:
- `goalStatement` -> `account_goals.goal_statement`
- `whyThisMatters` -> `account_goals.why_this_matters`
- `evidenceSummary` -> `account_goals.evidence_summary`
- `successIndicators` -> `account_goals.success_indicators`
- `evidenceStrength` -> `account_goals.evidence_strength`

Default `evidenceStrength` to `medium`.

**Step 3: Wire AI tool create**

Extend `create_account_goal` schema and execution to accept the snake_case versions.

**Step 4: Run target tests**

Run:

```bash
go test ./internal/api -run 'TestGoal(Create|Update|List).*Structured|TestExecuteGeminiFunction_CreateAccountGoal.*Structured' -v
```

Expected: PASS.

### Task 4: Add Failing Attribution Rationale Tests

**Files:**
- Modify: `internal/api/goal_activity_link_handlers_test.go`
- Modify: `internal/api/goal_activity_response_test.go`
- Modify: `internal/api/activity_log_goal_response_test.go`

**Step 1: Write failing tests**

Add tests that require:
- `PUT /api/companies/{id}/goal-activity-links` accepts `goalAttributions`.
- The link write persists `rationale` and `evidenceStrength`.
- The existing `goalIds` payload still works.
- Goal responses include rationale/evidence strength in linked activity summaries.
- Activity log responses include lightweight goal summaries without requiring rationale.

**Step 2: Run tests to verify failure**

Run:

```bash
go test ./internal/api -run 'TestHandleReplaceGoalActivityLinks.*Attribution|TestGoalListResponseIncludes.*Rationale|TestCreateActivityLogResponseIncludesGoalsField' -v
```

Expected: FAIL because the schema and handlers do not support attribution rationale yet.

### Task 5: Add Attribution Rationale Schema And Queries

**Files:**
- Create: `db/migrations/059_goal_activity_link_rationale.up.sql`
- Create: `db/migrations/059_goal_activity_link_rationale.down.sql`
- Modify: `db/queries/goal_activity_links.sql`

**Step 1: Add migration**

Add columns to `goal_activity_links`:

```sql
ALTER TABLE goal_activity_links
    ADD COLUMN IF NOT EXISTS rationale text,
    ADD COLUMN IF NOT EXISTS evidence_strength text NOT NULL DEFAULT 'medium'
        CHECK (evidence_strength IN ('low', 'medium', 'high')),
    ADD COLUMN IF NOT EXISTS created_by_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();
```

Add a trigger for `updated_at` using `update_updated_at_column()`.

**Step 2: Update queries**

Update `AddGoalActivityLink` to accept:
- `rationale`
- `evidence_strength`
- `created_by_user_id`

Update `ListGoalLinkedActivitiesByCompany` to select:
- `gal.rationale`
- `gal.evidence_strength`
- `gal.created_by_user_id`

**Step 3: Regenerate sqlc**

Run:

```bash
make sqlc
```

Expected: generated query structs include attribution fields.

### Task 6: Implement Attribution Rationale API Behavior

**Files:**
- Modify: `internal/api/goal_activity_link_handlers.go`
- Modify: `internal/api/goal_handlers.go`
- Modify: `internal/api/activity_log_handlers.go`

**Step 1: Add request/response types**

Add:

```go
type GoalAttributionRequest struct {
    GoalID           string  `json:"goalId"`
    Rationale        *string `json:"rationale,omitempty"`
    EvidenceStrength *string `json:"evidenceStrength,omitempty"`
}
```

Extend `ReplaceGoalActivityLinksRequest` with:

```go
GoalAttributions []GoalAttributionRequest `json:"goalAttributions,omitempty"`
```

Extend `GoalActivityResponse` with:

```go
Rationale        *string `json:"rationale,omitempty"`
EvidenceStrength string  `json:"evidenceStrength"`
```

**Step 2: Preserve backward compatibility**

If `goalAttributions` is non-empty, derive goal IDs and metadata from it. Otherwise, use existing `goalIds` with empty rationale and default `medium`.

**Step 3: Persist attribution metadata**

Update `replaceGoalLinksForTarget` to accept attribution objects and pass rationale/evidence/user into `AddGoalActivityLink`.

**Step 4: Run target tests**

Run:

```bash
go test ./internal/api -run 'TestHandleReplaceGoalActivityLinks.*Attribution|TestGoalListResponseIncludes.*Rationale|TestCreateActivityLogResponseIncludesGoalsField' -v
```

Expected: PASS.

### Task 7: Update Frontend API Types

**Files:**
- Modify: `web/src/api/types.ts`
- Modify: `web/src/api/client.ts`
- Modify: `web/src/components/account/GoalLinkControl.tsx` only if TypeScript requires it.

**Step 1: Update types**

Add fields to `Goal` and `GoalActivity`.

Add:

```ts
export interface GoalAttributionRequest {
  goalId: string
  rationale?: string | null
  evidenceStrength?: "low" | "medium" | "high"
}
```

Extend `ReplaceGoalActivityLinksRequest` with:

```ts
goalAttributions?: GoalAttributionRequest[]
```

**Step 2: Run frontend type/build check**

Run:

```bash
cd web && npm run build
```

Expected: PASS.

### Task 8: Final Verification

**Files:**
- No new files.

**Step 1: Run backend targeted tests**

Run:

```bash
go test ./internal/api -run 'TestGoal|TestHandleReplaceGoalActivityLinks|TestGoalListResponseIncludes|TestCreateActivityLogResponseIncludesGoalsField|TestExecuteGeminiFunction_CreateAccountGoal' -v
```

Expected: PASS.

**Step 2: Run required backend verification**

Run:

```bash
make build
go test ./...
golangci-lint run
```

Expected: PASS.

**Step 3: Run frontend verification**

Run:

```bash
cd web && npm run test:run
cd web && npm run lint
cd web && npm run build
```

Expected: PASS.

**Step 4: Review diff**

Run:

```bash
git diff --stat
git diff -- db/migrations db/queries internal/api internal/ai web/src/api web/src/components/account
```

Expected: only durable goal-model changes are present. Do not commit unless explicitly asked.
