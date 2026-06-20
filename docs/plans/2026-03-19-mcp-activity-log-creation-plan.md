# MCP Activity Log Creation Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Add `list_activity_types` and `create_activity_log` MCP tools, and attribute created activity logs to the authenticated user by preferring the MCP bearer token identity and falling back to the existing session user email when needed.

**Architecture:** Extend the MCP server with one new read tool and one new write tool, both backed by existing sqlc queries. Add a small identity-resolution layer in the MCP HTTP path that captures the inbound bearer token, validates it against the configured OIDC issuer, resolves the user by email, and uses that resolved DB user for `created_by_user_id`. Update the account-details agent instructions and tool list to enforce the discovery-then-create flow.

**Tech Stack:** Go, `github.com/modelcontextprotocol/go-sdk/mcp`, existing sqlc `db.Querier`, OIDC/JWKS token validation, kagent agent manifests, existing Go test tooling.

**Constraint:** Do not commit unless the user explicitly asks. Ignore the commit examples in this plan if the user has not asked for a commit.

---

### Task 1: Add identity-resolution coverage before writing production code

**Files:**
- Create: `internal/mcp/auth_identity_test.go`
- Modify: `internal/mcp/server.go`
- Modify: `cmd/mcp-server/main.go`
- Test: `internal/mcp/auth_identity_test.go`

**Step 1: Write the failing test**

Add tests that pin the desired identity behavior:

- bearer token with a valid email claim resolves that email
- missing bearer token falls back to the session user email
- invalid token falls back to the session user email
- no token and no session email returns no attribution

Use a fake verifier in the test so the code is forced to separate token verification from handler logic.

**Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/mcp -run 'TestResolveAuthorIdentity' -v
```

Expected: FAIL because the resolver and its dependencies do not exist yet.

**Step 3: Write minimal implementation**

Add a small identity-resolution layer under `internal/mcp/` that:

- stores the inbound `Authorization` header in request context in `newHTTPMux()`
- introduces a resolver that:
  - verifies the bearer token when present
  - extracts `email` and `name`
  - falls back to `s.userID` if it looks like an email
- returns a normalized author identity object for MCP write tools

Also add the minimum configuration plumbing in `cmd/mcp-server/main.go` for issuer/audience settings.

**Step 4: Run test to verify it passes**

Run:

```bash
go test ./internal/mcp -run 'TestResolveAuthorIdentity' -v
```

Expected: PASS

**Step 5: Skip commit**

Do not commit unless the user explicitly asks.

### Task 2: Add a read-only MCP tool for activity types

**Files:**
- Create: `internal/mcp/tools/activity_types.go`
- Create: `internal/mcp/tools/activity_types_test.go`
- Modify: `internal/mcp/server.go`
- Test: `internal/mcp/tools/activity_types_test.go`

**Step 1: Write the failing test**

Add tests that assert:

- `list_activity_types` returns all active activity types from `ListActivityTypes`
- the output includes `id`, `name`, `description`, `defaultContent`, `customFields`, `icon`, and `color`
- empty `customFields` is normalized to an empty array, not null

**Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/mcp/tools -run 'TestListActivityTypes' -v
```

Expected: FAIL because the handler does not exist.

**Step 3: Write minimal implementation**

Implement a new MCP handler that:

- depends only on `ListActivityTypes`
- maps DB rows to a clean MCP output shape
- uses the same default icon/color behavior as the HTTP API where needed

Register the tool in `internal/mcp/server.go` as read-only and idempotent.

**Step 4: Run test to verify it passes**

Run:

```bash
go test ./internal/mcp/tools -run 'TestListActivityTypes' -v
```

Expected: PASS

**Step 5: Skip commit**

Do not commit unless the user explicitly asks.

### Task 3: Add a write MCP tool for activity log creation

**Files:**
- Create: `internal/mcp/tools/activity_log_create.go`
- Create: `internal/mcp/tools/activity_log_create_test.go`
- Modify: `internal/mcp/server.go`
- Test: `internal/mcp/tools/activity_log_create_test.go`

**Step 1: Write the failing test**

Add tests that cover:

- successful creation with `company_id`, `activity_type_id`, `subject`, `content`
- defaulting `activity_date` to now when omitted
- persisting `custom_field_values`
- adding internal attendees
- adding external attendees
- setting `created_by_user_id` when the resolved author has a DB user
- leaving attribution empty when no author resolves
- rejecting invalid UUIDs or invalid RFC3339 timestamps

**Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/mcp/tools -run 'TestCreateActivityLog' -v
```

Expected: FAIL because the handler does not exist.

**Step 3: Write minimal implementation**

Implement the handler to:

- parse and validate IDs and optional timestamp
- call `CreateActivityLog`
- call `AddInternalAttendee` / `AddExternalAttendee`
- use the resolved author identity to set `CreatedByUserID`
- return the created record plus `createdByUserId`, `createdByEmail`, and `attributionSource`

Register `create_activity_log` in `internal/mcp/server.go` as a write tool.

**Step 4: Run test to verify it passes**

Run:

```bash
go test ./internal/mcp/tools -run 'TestCreateActivityLog' -v
```

Expected: PASS

**Step 5: Skip commit**

Do not commit unless the user explicitly asks.

### Task 4: Wire the new tools into the account-details agent contract

**Files:**
- Modify: `deploy/k8s/kagent/account-details-agent.yaml`
- Modify: `/Users/wkrause/development/customer-success-shared-infrastructure/gitops/apps/kagent/account-details-agent.yaml`
- Test: `internal/mcp/server.go` tool registration test coverage

**Step 1: Write the failing test**

Add a server-level test that asserts the tool registry includes:

- `list_activity_types`
- `create_activity_log`

If there is already a registration test file under `internal/mcp/`, extend it rather than creating a duplicate pattern.

**Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/mcp -run 'TestRegisterTools' -v
```

Expected: FAIL because the tool registration count/names do not include the new tools.

**Step 3: Write minimal implementation**

Update the account-details agent manifests so the agent can use the new tools, and update the system prompt so it explicitly says:

1. call `list_activity_types`
2. map the user request to the best matching type
3. call `create_activity_log`
4. explain the selected type if the mapping is ambiguous

Do not add the write tool to the insights agent unless a real use case appears.

**Step 4: Run test to verify it passes**

Run:

```bash
go test ./internal/mcp -run 'TestRegisterTools' -v
```

Expected: PASS

**Step 5: Skip commit**

Do not commit unless the user explicitly asks.

### Task 5: Run focused regression checks, then the required repo-wide verification

**Files:**
- Verify only; no new files required unless a test needs minor cleanup

**Step 1: Run focused MCP tests**

Run:

```bash
go test ./internal/mcp/... ./internal/mcp/tools/... -v
```

Expected: PASS

**Step 2: Run full Go test suite**

Run:

```bash
go test ./...
```

Expected: PASS

**Step 3: Run Go lint**

Run:

```bash
golangci-lint run
```

Expected: PASS

**Step 4: Run required frontend verification**

Run:

```bash
cd web && npm run test:run
cd web && npm run lint
```

Expected: PASS, or existing warnings only if the repo already tolerates them and no new errors are introduced.

**Step 5: Run build verification**

Run:

```bash
make build
```

Expected: PASS

**Step 6: Prepare deployment follow-up**

If implementation succeeds, rebuild and redeploy the MCP server image, then verify:

```bash
kubectl -n kagent rollout status deployment/portfolio-mcp --timeout=180s
kubectl -n kagent get remotemcpserver portfolio-mcp -o yaml
```

Expected: rollout completes and `RemoteMCPServer` remains accepted with the expanded tool set.

**Step 7: Skip commit**

Do not commit unless the user explicitly asks.
