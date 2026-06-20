# Triggers Remediation Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Fix the highest-risk issues in the triggers system so contracts align, triggers fire only on transitions, and all action executors are wired correctly.

**Architecture:** Keep SQL-first evaluation and existing trigger scheduler, but fix state tracking logic, align frontend contracts to backend responses/routes, and ensure action executors implement the interface and are registered.

**Tech Stack:** Go (pgx/sqlc, net/http), PostgreSQL, React/TypeScript, TanStack Query, Vitest.

---

### Task 1: Align frontend contracts to backend

**Files:**
- Modify: `web/src/api/client.ts`
- Modify: `web/src/api/types.ts`
- Modify: `web/src/pages/TriggerDetailPage.tsx`
- Modify: `web/src/pages/TriggersPage.tsx`
- Create: `web/src/pages/TriggerDetailPage.test.tsx`

**Step 1: Write the failing test**

Create `web/src/pages/TriggerDetailPage.test.tsx`:

```tsx
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { TriggerDetailPage } from "./TriggerDetailPage";
import { vi } from "vitest";
import "@testing-library/jest-dom";
import { api } from "@/api";

beforeAll(() => {
  Element.prototype.hasPointerCapture = vi.fn(() => false);
  Element.prototype.setPointerCapture = vi.fn();
  Element.prototype.releasePointerCapture = vi.fn();
  Element.prototype.scrollIntoView = vi.fn();
});

vi.mock("@/api", () => ({
  api: {
    getTrigger: vi.fn(),
    listTriggerExecutions: vi.fn(),
    enableTrigger: vi.fn(),
    disableTrigger: vi.fn(),
    deleteTrigger: vi.fn(),
    testTrigger: vi.fn(),
  },
}));

function createQueryClient() {
  return new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: 0 } },
  });
}

function renderPage() {
  const queryClient = createQueryClient();
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={["/triggers/trigger-1"]}>
        <Routes>
          <Route path="/triggers/:id" element={<TriggerDetailPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>
  );
}

test("shows wouldFire result from test endpoint", async () => {
  vi.mocked(api.getTrigger).mockResolvedValue({
    id: "trigger-1",
    name: "Test Trigger",
    description: "",
    entityType: "company",
    scope: "personal",
    status: "disabled",
    cooldownHours: 1,
    scheduleIntervalMinutes: 5,
    maxFiresPerHour: 100,
    conditions: { type: "field_equals", config: { field: "account_rating", value: "At Risk" }, order: 0 },
    actions: [{ type: "slack_message", config: { message_template: "" }, order: 0 }],
    createdAt: "2024-01-01T00:00:00Z",
    updatedAt: "2024-01-01T00:00:00Z",
  });

  vi.mocked(api.listTriggerExecutions).mockResolvedValue({
    executions: [],
    total: 0,
    limit: 10,
    offset: 0,
  });

  vi.mocked(api.testTrigger).mockResolvedValue({
    wouldFire: true,
    matchingEntities: 3,
  });

  renderPage();

  await waitFor(() => {
    expect(screen.getByText("Test Trigger")).toBeInTheDocument();
  });

  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "Test" }));

  expect(await screen.findByText("Trigger would fire for 3 entities")).toBeInTheDocument();
});
```

**Step 2: Run test to verify it fails**

Run: `cd web && npm run test:run -- TriggerDetailPage.test.tsx`

Expected: FAIL because UI reads `matches`/`matchedEntities` instead of `wouldFire`/`matchingEntities`.

**Step 3: Write minimal implementation**

Update contracts to match backend:

```ts
// web/src/api/types.ts
export interface TestTriggerResult {
  wouldFire: boolean
  matchingEntities: number
  sampleEntity?: Record<string, unknown>
  conditionResults?: Record<string, unknown>
}
```

```ts
// web/src/api/client.ts
listAllExecutions: (limit = 50, offset = 0) => {
  const params = new URLSearchParams({ limit: String(limit), offset: String(offset) });
  return fetchJson<import("./types").TriggerExecutionListResponse>(
    `${API_BASE}/triggers/executions?${params}`
  );
},

analyzeTriggerLoop: (_triggerId?: string) =>
  fetchJson<import("./types").LoopAnalysisResult>(
    `${API_BASE}/triggers/analyze-loop`,
    { method: "POST" }
  ),
```

```tsx
// web/src/pages/TriggerDetailPage.tsx
const [testResult, setTestResult] = useState<{ wouldFire: boolean; matchingEntities: number } | null>(null);
...
{testResult.wouldFire ? (
  <span>Trigger would fire for {testResult.matchingEntities} entities</span>
) : (
  <span>No matching entities found</span>
)}
```

```tsx
// web/src/pages/TriggersPage.tsx
const activeTriggers = triggers?.filter((t) => t.status === "active") || [];
const disabledTriggers = triggers?.filter((t) => t.status === "disabled") || [];
```

**Step 4: Run test to verify it passes**

Run: `cd web && npm run test:run -- TriggerDetailPage.test.tsx`

Expected: PASS.

**Step 5: Commit (only if requested)**

```bash
git add web/src/api/client.ts web/src/api/types.ts web/src/pages/TriggerDetailPage.tsx web/src/pages/TriggersPage.tsx web/src/pages/TriggerDetailPage.test.tsx
git commit -m "fix: align trigger frontend contracts"
```

---

### Task 2: Fix trigger state tracking to prevent re-fires

**Files:**
- Modify: `internal/triggers/query_builder.go`
- Modify: `internal/triggers/query_builder_test.go`

**Step 1: Write the failing test**

Add to `internal/triggers/query_builder_test.go`:

```go
func TestBuildQuery_DoesNotExcludePreviouslyMatchedEntities(t *testing.T) {
  qb := NewQueryBuilder(EntityTypeCompany)
  cond := Condition{
    Type:   ConditionTypeFieldEquals,
    Config: json.RawMessage(`{"field":"account_rating","value":"At Risk"}`),
  }

  query, _, err := qb.BuildQuery(&cond, "trigger-1")
  if err != nil {
    t.Fatalf("unexpected error: %v", err)
  }

  if strings.Contains(query, "trigger_entity_state") {
    t.Fatalf("expected query to omit state exclusion, got: %s", query)
  }
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/triggers -run TestBuildQuery_DoesNotExcludePreviouslyMatchedEntities -v`

Expected: FAIL because query still includes state exclusion.

**Step 3: Write minimal implementation**

Remove state exclusion from SQL and rely on state tracker to prevent refires:

```go
// internal/triggers/query_builder.go (remove NOT EXISTS exclusion)
// ... omit trigger_entity_state filter so query returns all current matches
```

`ResetUnmatched` will now receive the full match list because the query includes all matches.

**Step 4: Run test to verify it passes**

Run: `go test ./internal/triggers -run TestBuildQuery_DoesNotExcludePreviouslyMatchedEntities -v`

Expected: PASS.

**Step 5: Commit (only if requested)**

```bash
git add internal/triggers/query_builder.go internal/triggers/query_builder_test.go
git commit -m "fix: prevent triggers from refiring on steady state"
```

---

### Task 3: Fix action executors and register them

**Files:**
- Modify: `internal/triggers/actions/field_mutation.go`
- Modify: `internal/triggers/actions/agent.go`
- Modify: `internal/api/server.go`
- Create: `internal/triggers/actions/executors_test.go`

**Step 1: Write the failing test**

Create `internal/triggers/actions/executors_test.go`:

```go
package actions

import (
  "testing"

  "github.com/solo-io/customer360/internal/triggers"
)

func TestExecutorsImplementInterface(t *testing.T) {
  _ = t
  var _ triggers.ActionExecutor = (*FieldMutationExecutor)(nil)
  var _ triggers.ActionExecutor = (*AgentExecutor)(nil)
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/triggers/actions -run TestExecutorsImplementInterface -v`

Expected: FAIL to compile because executors do not implement `ActionExecutor`.

**Step 3: Write minimal implementation**

Update executor signatures to match the interface and read config from `action.Config`:

```go
func (e *FieldMutationExecutor) Execute(ctx context.Context, trigger *triggers.Trigger, entity triggers.Entity, action triggers.Action) (*triggers.ActionResult, error) {
  config := action.Config
  // existing logic...
}
```

```go
func (e *AgentExecutor) Execute(ctx context.Context, trigger *triggers.Trigger, entity triggers.Entity, action triggers.Action) (*triggers.ActionResult, error) {
  config := action.Config
  // existing logic...
}
```

Register executors:

```go
// internal/api/server.go initTriggerSystem
execRegistry.Register(actions.NewSlackExecutor(s.queries, s.logger))
execRegistry.Register(actions.NewFieldMutationExecutor(pool, s.queries, s.logger))

agentRegistry := actions.NewAgentRegistry(s.logger)
actions.RegisterDefaultAgents(agentRegistry)
execRegistry.Register(actions.NewAgentExecutor(s.queries, agentRegistry, s.logger))
```

**Step 4: Run test to verify it passes**

Run: `go test ./internal/triggers/actions -run TestExecutorsImplementInterface -v`

Expected: PASS.

**Step 5: Commit (only if requested)**

```bash
git add internal/triggers/actions/field_mutation.go internal/triggers/actions/agent.go internal/api/server.go internal/triggers/actions/executors_test.go
git commit -m "fix: register and align trigger action executors"
```

---

### Task 4: Align loop analysis to current schema

**Files:**
- Modify: `internal/api/trigger_handlers.go`

**Step 1: Write the failing test**

Add a unit test in `internal/api/trigger_handlers_test.go` that builds a simple trigger with `field_mutation` actions and ensures the loop analyzer only considers current condition/action types.

**Step 2: Run test to verify it fails**

Run: `go test ./internal/api -run TestAnalyzeLoop_UsesCurrentSchema -v`

Expected: FAIL because handler still parses old condition types.

**Step 3: Write minimal implementation**

Update `handleAnalyzeLoop` to use `field_equals`, `field_not_equals`, `field_comparison`, and `field_mutation` only; ignore legacy types.

**Step 4: Run test to verify it passes**

Run: `go test ./internal/api -run TestAnalyzeLoop_UsesCurrentSchema -v`

Expected: PASS.

**Step 5: Commit (only if requested)**

```bash
git add internal/api/trigger_handlers.go internal/api/trigger_handlers_test.go
git commit -m "fix: align trigger loop analysis with current schema"
```

---

### Task 5: Optional UI polish for condition display

**Files:**
- Modify: `web/src/pages/TriggerDetailPage.tsx`

**Step 1: Write the failing test**

Extend `web/src/pages/TriggerDetailPage.test.tsx` to assert condition descriptions for `field_equals` and `time_before_date`.

**Step 2: Run test to verify it fails**

Run: `cd web && npm run test:run -- TriggerDetailPage.test.tsx`

Expected: FAIL due to legacy condition labels in `ConditionDisplay`.

**Step 3: Write minimal implementation**

Update `ConditionDisplay` switch cases to cover `field_equals`, `field_not_equals`, `field_comparison`, `time_before_date`, `time_after_date`, `time_in_stage`, `sentiment_threshold`, `severity_threshold`, `affect_threshold`.

**Step 4: Run test to verify it passes**

Run: `cd web && npm run test:run -- TriggerDetailPage.test.tsx`

Expected: PASS.

**Step 5: Commit (only if requested)**

```bash
git add web/src/pages/TriggerDetailPage.tsx web/src/pages/TriggerDetailPage.test.tsx
git commit -m "chore: align trigger condition display labels"
```

---

### Task 6: Full verification (required before completion)

**Commands:**
- `make build`
- `go test ./...` (note: baseline failure on migrations path may persist)
- `golangci-lint run`
- `cd web && npm run test:run`
- `cd web && npm run lint`
- `cd web && npm run build`

Record any failures and confirm whether they pre-existed.

---

**Baseline note:** `go test ./...` currently fails before changes due to missing `migrations/*.sql` in `internal/migrate`. Proceed with targeted tests and call out the baseline failure in the final report.
