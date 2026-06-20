# Account Environments & Suggestion System Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Add per-account environment tracking (products, versions, clusters, teams) with an AI-powered suggestion system that proposes updates from interaction analysis.

**Architecture:** Three database migrations create the environment/team/suggestion tables. Go REST handlers provide CRUD. React frontend adds an Environments tab and Teams section on the Contacts tab. An AI worker subcommand sweeps accounts periodically to generate suggestions. MCP tools expose environment data to kagent.

**Tech Stack:** Go 1.25+, PostgreSQL/pgx/sqlc, React 19/TypeScript/TanStack Query, Tailwind v4, Radix UI, Gemini (Vertex AI), Cobra CLI

**Design Doc:** `docs/plans/2026-02-09-account-environments-design.md`

**Worktree:** `.worktrees/account-environments` (branch: `feature/account-environments`)

---

## Task 1: Database Migration — Environments, Products, Clusters

**Files:**
- Create: `db/migrations/034_create_account_environments.up.sql`
- Create: `db/migrations/034_create_account_environments.down.sql`

**Step 1: Write the up migration**

```sql
-- Account environments
CREATE TABLE account_environments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    cloud_provider TEXT,
    platform TEXT,
    kubernetes_version TEXT,
    node_count INT,
    mesh_size INT,
    call_volume_estimate TEXT,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by_user_id UUID REFERENCES users(id)
);

CREATE INDEX idx_account_environments_company ON account_environments(company_id);

-- Products within environments
CREATE TABLE environment_products (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id UUID NOT NULL REFERENCES account_environments(id) ON DELETE CASCADE,
    product_name TEXT NOT NULL,
    product_version TEXT,
    distribution TEXT,
    is_solo_product BOOLEAN NOT NULL DEFAULT false,
    features TEXT[],
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by_user_id UUID REFERENCES users(id)
);

CREATE INDEX idx_environment_products_env ON environment_products(environment_id);

-- Clusters within environments
CREATE TABLE environment_clusters (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id UUID NOT NULL REFERENCES account_environments(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    region TEXT,
    kubernetes_version TEXT,
    node_count INT,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_environment_clusters_env ON environment_clusters(environment_id);
```

**Step 2: Write the down migration**

```sql
DROP TABLE IF EXISTS environment_clusters;
DROP TABLE IF EXISTS environment_products;
DROP TABLE IF EXISTS account_environments;
```

**Step 3: Run migration**

Run: `make migrate-up`
Expected: Migration 034 applied successfully.

**Step 4: Commit**

```bash
git add db/migrations/034_*
git commit -m "feat: add account_environments, environment_products, environment_clusters tables"
```

---

## Task 2: Database Migration — Teams

**Files:**
- Create: `db/migrations/035_create_account_teams.up.sql`
- Create: `db/migrations/035_create_account_teams.down.sql`

**Step 1: Write the up migration**

```sql
-- Account teams
CREATE TABLE account_teams (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    function TEXT,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by_user_id UUID REFERENCES users(id)
);

CREATE INDEX idx_account_teams_company ON account_teams(company_id);

-- Team members junction
CREATE TABLE account_team_members (
    team_id UUID NOT NULL REFERENCES account_teams(id) ON DELETE CASCADE,
    contact_id UUID NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    role TEXT,
    PRIMARY KEY (team_id, contact_id)
);

CREATE INDEX idx_account_team_members_contact ON account_team_members(contact_id);

-- Team-environment junction
CREATE TABLE account_team_environments (
    team_id UUID NOT NULL REFERENCES account_teams(id) ON DELETE CASCADE,
    environment_id UUID NOT NULL REFERENCES account_environments(id) ON DELETE CASCADE,
    relationship TEXT NOT NULL DEFAULT 'manages',
    PRIMARY KEY (team_id, environment_id)
);
```

**Step 2: Write the down migration**

```sql
DROP TABLE IF EXISTS account_team_environments;
DROP TABLE IF EXISTS account_team_members;
DROP TABLE IF EXISTS account_teams;
```

**Step 3: Run migration**

Run: `make migrate-up`
Expected: Migration 035 applied successfully.

**Step 4: Commit**

```bash
git add db/migrations/035_*
git commit -m "feat: add account_teams, team_members, team_environments tables"
```

---

## Task 3: Database Migration — Suggestions

**Files:**
- Create: `db/migrations/036_create_environment_suggestions.up.sql`
- Create: `db/migrations/036_create_environment_suggestions.down.sql`

**Step 1: Write the up migration**

```sql
CREATE TABLE environment_suggestions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    suggestion_type TEXT NOT NULL,
    target_id UUID,
    proposed_data JSONB NOT NULL,
    reasoning TEXT NOT NULL,
    source_type TEXT,
    source_id UUID,
    confidence REAL NOT NULL DEFAULT 0.5,
    status TEXT NOT NULL DEFAULT 'pending',
    dismissed_reason TEXT,
    reviewed_by_user_id UUID REFERENCES users(id),
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_env_suggestions_company_status ON environment_suggestions(company_id, status);
CREATE INDEX idx_env_suggestions_target ON environment_suggestions(target_id) WHERE target_id IS NOT NULL;

-- Sweep tracking: when was each company last swept
CREATE TABLE environment_sweep_status (
    company_id UUID PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
    last_sweep_at TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'idle',
    suggestions_generated INT NOT NULL DEFAULT 0,
    error_message TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

**Step 2: Write the down migration**

```sql
DROP TABLE IF EXISTS environment_sweep_status;
DROP TABLE IF EXISTS environment_suggestions;
```

**Step 3: Run migration**

Run: `make migrate-up`
Expected: Migration 036 applied successfully.

**Step 4: Commit**

```bash
git add db/migrations/036_*
git commit -m "feat: add environment_suggestions and sweep_status tables"
```

---

## Task 4: sqlc Queries — Environments

**Files:**
- Create: `db/queries/environments.sql`

**Step 1: Write the query file**

```sql
-- name: ListEnvironmentsByCompany :many
SELECT e.*,
    u.name as updated_by_name
FROM account_environments e
LEFT JOIN users u ON e.updated_by_user_id = u.id
WHERE e.company_id = $1
ORDER BY
    CASE e.name
        WHEN 'production' THEN 1
        WHEN 'staging' THEN 2
        WHEN 'dev' THEN 3
        ELSE 4
    END,
    e.name;

-- name: GetEnvironment :one
SELECT e.*,
    u.name as updated_by_name
FROM account_environments e
LEFT JOIN users u ON e.updated_by_user_id = u.id
WHERE e.id = $1;

-- name: CreateEnvironment :one
INSERT INTO account_environments (company_id, name, cloud_provider, platform, kubernetes_version, node_count, mesh_size, call_volume_estimate, notes, updated_by_user_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: UpdateEnvironment :one
UPDATE account_environments SET
    name = COALESCE(sqlc.narg('name'), name),
    cloud_provider = COALESCE(sqlc.narg('cloud_provider'), cloud_provider),
    platform = COALESCE(sqlc.narg('platform'), platform),
    kubernetes_version = COALESCE(sqlc.narg('kubernetes_version'), kubernetes_version),
    node_count = COALESCE(sqlc.narg('node_count'), node_count),
    mesh_size = COALESCE(sqlc.narg('mesh_size'), mesh_size),
    call_volume_estimate = COALESCE(sqlc.narg('call_volume_estimate'), call_volume_estimate),
    notes = COALESCE(sqlc.narg('notes'), notes),
    updated_by_user_id = $2,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteEnvironment :exec
DELETE FROM account_environments WHERE id = $1;

-- name: ListProductsByEnvironment :many
SELECT p.*,
    u.name as updated_by_name
FROM environment_products p
LEFT JOIN users u ON p.updated_by_user_id = u.id
WHERE p.environment_id = $1
ORDER BY p.is_solo_product DESC, p.product_name;

-- name: CreateProduct :one
INSERT INTO environment_products (environment_id, product_name, product_version, distribution, is_solo_product, features, updated_by_user_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: UpdateProduct :one
UPDATE environment_products SET
    product_name = COALESCE(sqlc.narg('product_name'), product_name),
    product_version = COALESCE(sqlc.narg('product_version'), product_version),
    distribution = COALESCE(sqlc.narg('distribution'), distribution),
    is_solo_product = COALESCE(sqlc.narg('is_solo_product'), is_solo_product),
    features = COALESCE(sqlc.narg('features'), features),
    updated_by_user_id = $2,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteProduct :exec
DELETE FROM environment_products WHERE id = $1;

-- name: ListClustersByEnvironment :many
SELECT * FROM environment_clusters
WHERE environment_id = $1
ORDER BY name;

-- name: CreateCluster :one
INSERT INTO environment_clusters (environment_id, name, region, kubernetes_version, node_count, notes)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateCluster :one
UPDATE environment_clusters SET
    name = COALESCE(sqlc.narg('name'), name),
    region = COALESCE(sqlc.narg('region'), region),
    kubernetes_version = COALESCE(sqlc.narg('kubernetes_version'), kubernetes_version),
    node_count = COALESCE(sqlc.narg('node_count'), node_count),
    notes = COALESCE(sqlc.narg('notes'), notes),
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteCluster :exec
DELETE FROM environment_clusters WHERE id = $1;
```

**Step 2: Run sqlc**

Run: `make sqlc`
Expected: Code generated in `internal/db/` with no errors.

**Step 3: Verify generated code compiles**

Run: `go build ./internal/db/...`
Expected: Compiles with no errors.

**Step 4: Commit**

```bash
git add db/queries/environments.sql internal/db/
git commit -m "feat: add sqlc queries for environments, products, clusters"
```

---

## Task 5: sqlc Queries — Teams

**Files:**
- Create: `db/queries/teams.sql`

**Step 1: Write the query file**

```sql
-- name: ListTeamsByCompany :many
SELECT t.*,
    u.name as updated_by_name
FROM account_teams t
LEFT JOIN users u ON t.updated_by_user_id = u.id
WHERE t.company_id = $1
ORDER BY t.name;

-- name: GetTeam :one
SELECT t.*,
    u.name as updated_by_name
FROM account_teams t
LEFT JOIN users u ON t.updated_by_user_id = u.id
WHERE t.id = $1;

-- name: CreateTeam :one
INSERT INTO account_teams (company_id, name, function, notes, updated_by_user_id)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateTeam :one
UPDATE account_teams SET
    name = COALESCE(sqlc.narg('name'), name),
    function = COALESCE(sqlc.narg('function'), function),
    notes = COALESCE(sqlc.narg('notes'), notes),
    updated_by_user_id = $2,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteTeam :exec
DELETE FROM account_teams WHERE id = $1;

-- name: ListTeamMembers :many
SELECT atm.role,
    c.id as contact_id,
    c.first_name,
    c.last_name,
    c.email,
    c.title
FROM account_team_members atm
JOIN contacts c ON atm.contact_id = c.id
WHERE atm.team_id = $1
ORDER BY
    CASE WHEN atm.role = 'lead' THEN 0 ELSE 1 END,
    c.first_name, c.last_name;

-- name: AddTeamMember :exec
INSERT INTO account_team_members (team_id, contact_id, role)
VALUES ($1, $2, $3)
ON CONFLICT (team_id, contact_id) DO UPDATE SET role = EXCLUDED.role;

-- name: RemoveTeamMember :exec
DELETE FROM account_team_members WHERE team_id = $1 AND contact_id = $2;

-- name: ListTeamEnvironments :many
SELECT ate.relationship,
    ae.id as environment_id,
    ae.name as environment_name
FROM account_team_environments ate
JOIN account_environments ae ON ate.environment_id = ae.id
WHERE ate.team_id = $1
ORDER BY ae.name;

-- name: LinkTeamEnvironment :exec
INSERT INTO account_team_environments (team_id, environment_id, relationship)
VALUES ($1, $2, $3)
ON CONFLICT (team_id, environment_id) DO UPDATE SET relationship = EXCLUDED.relationship;

-- name: UnlinkTeamEnvironment :exec
DELETE FROM account_team_environments WHERE team_id = $1 AND environment_id = $2;

-- name: ListTeamsByEnvironment :many
SELECT t.id, t.name, t.function, ate.relationship
FROM account_teams t
JOIN account_team_environments ate ON t.id = ate.team_id
WHERE ate.environment_id = $1
ORDER BY t.name;
```

**Step 2: Run sqlc**

Run: `make sqlc`
Expected: Code generated with no errors.

**Step 3: Verify**

Run: `go build ./internal/db/...`

**Step 4: Commit**

```bash
git add db/queries/teams.sql internal/db/
git commit -m "feat: add sqlc queries for teams, members, team-environment links"
```

---

## Task 6: sqlc Queries — Suggestions

**Files:**
- Create: `db/queries/suggestions.sql`

**Step 1: Write the query file**

```sql
-- name: ListPendingSuggestionsByCompany :many
SELECT s.*,
    u.name as reviewed_by_name
FROM environment_suggestions s
LEFT JOIN users u ON s.reviewed_by_user_id = u.id
WHERE s.company_id = $1
AND s.status = 'pending'
ORDER BY s.confidence DESC, s.created_at DESC;

-- name: CountPendingSuggestionsByCompany :one
SELECT COUNT(*) FROM environment_suggestions
WHERE company_id = $1 AND status = 'pending';

-- name: GetSuggestion :one
SELECT s.*,
    u.name as reviewed_by_name
FROM environment_suggestions s
LEFT JOIN users u ON s.reviewed_by_user_id = u.id
WHERE s.id = $1;

-- name: CreateSuggestion :one
INSERT INTO environment_suggestions (company_id, suggestion_type, target_id, proposed_data, reasoning, source_type, source_id, confidence)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ApproveSuggestion :one
UPDATE environment_suggestions SET
    status = 'approved',
    reviewed_by_user_id = $2,
    reviewed_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DismissSuggestion :one
UPDATE environment_suggestions SET
    status = 'dismissed',
    dismissed_reason = $3,
    reviewed_by_user_id = $2,
    reviewed_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DismissCompetingSuggestions :exec
UPDATE environment_suggestions SET
    status = 'dismissed',
    dismissed_reason = 'auto-dismissed: competing suggestion approved',
    reviewed_by_user_id = $3,
    reviewed_at = NOW()
WHERE target_id = $1
AND status = 'pending'
AND id != $2;

-- name: CheckDuplicateSuggestion :one
SELECT id, confidence FROM environment_suggestions
WHERE company_id = $1
AND suggestion_type = $2
AND target_id = $3
AND status = 'pending'
AND proposed_data @> $4
LIMIT 1;

-- name: GetSweepStatus :one
SELECT * FROM environment_sweep_status WHERE company_id = $1;

-- name: UpsertSweepStatus :exec
INSERT INTO environment_sweep_status (company_id, last_sweep_at, status, suggestions_generated, updated_at)
VALUES ($1, $2, $3, $4, NOW())
ON CONFLICT (company_id)
DO UPDATE SET
    last_sweep_at = EXCLUDED.last_sweep_at,
    status = EXCLUDED.status,
    suggestions_generated = EXCLUDED.suggestions_generated,
    error_message = NULL,
    updated_at = NOW();

-- name: UpsertSweepStatusError :exec
INSERT INTO environment_sweep_status (company_id, status, error_message, updated_at)
VALUES ($1, 'failed', $2, NOW())
ON CONFLICT (company_id)
DO UPDATE SET
    status = 'failed',
    error_message = EXCLUDED.error_message,
    updated_at = NOW();

-- name: ListAccountsDueForSweep :many
SELECT c.id as company_id, c.name as company_name
FROM companies c
LEFT JOIN environment_sweep_status ess ON c.id = ess.company_id
WHERE c.lifecycle_phase NOT IN ('churned', 'inactive')
AND (ess.last_sweep_at IS NULL OR ess.last_sweep_at < NOW() - ($1::int || ' days')::interval)
ORDER BY ess.last_sweep_at ASC NULLS FIRST
LIMIT $2;
```

**Step 2: Run sqlc**

Run: `make sqlc`
Expected: Code generated with no errors.

**Step 3: Verify**

Run: `go build ./internal/db/...`

**Step 4: Commit**

```bash
git add db/queries/suggestions.sql internal/db/
git commit -m "feat: add sqlc queries for suggestions and sweep status"
```

---

## Task 7: REST API — Environment Handlers

**Files:**
- Create: `internal/api/environment_handlers.go`
- Modify: `internal/api/server.go` (add routes in `registerRoutes()`)

**Step 1: Write handler file**

Create `internal/api/environment_handlers.go` with these types and handlers:

- Response types: `EnvironmentResponse`, `EnvironmentProductResponse`, `EnvironmentClusterResponse`, `EnvironmentListResponse`
- Request types: `CreateEnvironmentRequest`, `UpdateEnvironmentRequest`, `CreateProductRequest`, `UpdateProductRequest`, `CreateClusterRequest`, `UpdateClusterRequest`
- Handlers:
  - `handleListEnvironments` — GET `/api/companies/{id}/environments` — Returns environments with nested products, clusters, and linked teams
  - `handleCreateEnvironment` — POST `/api/companies/{id}/environments`
  - `handleUpdateEnvironment` — PUT `/api/environments/{id}`
  - `handleDeleteEnvironment` — DELETE `/api/environments/{id}`
  - `handleCreateProduct` — POST `/api/environments/{id}/products`
  - `handleUpdateProduct` — PUT `/api/environment-products/{id}`
  - `handleDeleteProduct` — DELETE `/api/environment-products/{id}`
  - `handleCreateCluster` — POST `/api/environments/{id}/clusters`
  - `handleUpdateCluster` — PUT `/api/environment-clusters/{id}`
  - `handleDeleteCluster` — DELETE `/api/environment-clusters/{id}`

Follow the exact patterns from `architecture_handlers.go`:
- `pgtype.UUID` for ID parsing
- `s.errorResponse(w, status, msg)` for errors
- `s.jsonResponse(w, status, data)` for success
- `s.getCurrentUserID(ctx)` for audit user
- Swagger comments on each handler

**Step 2: Register routes in `server.go`**

Add to `registerRoutes()`:
```go
// Environments
s.mux.HandleFunc("GET /api/companies/{id}/environments", s.handleListEnvironments)
s.mux.HandleFunc("POST /api/companies/{id}/environments", s.handleCreateEnvironment)
s.mux.HandleFunc("PUT /api/environments/{id}", s.handleUpdateEnvironment)
s.mux.HandleFunc("DELETE /api/environments/{id}", s.handleDeleteEnvironment)
s.mux.HandleFunc("POST /api/environments/{id}/products", s.handleCreateProduct)
s.mux.HandleFunc("PUT /api/environment-products/{id}", s.handleUpdateProduct)
s.mux.HandleFunc("DELETE /api/environment-products/{id}", s.handleDeleteProduct)
s.mux.HandleFunc("POST /api/environments/{id}/clusters", s.handleCreateCluster)
s.mux.HandleFunc("PUT /api/environment-clusters/{id}", s.handleUpdateCluster)
s.mux.HandleFunc("DELETE /api/environment-clusters/{id}", s.handleDeleteCluster)
```

**Step 3: Verify build**

Run: `go build ./internal/api/...`
Expected: Compiles with no errors.

**Step 4: Commit**

```bash
git add internal/api/environment_handlers.go internal/api/server.go
git commit -m "feat: add REST handlers for environments, products, clusters"
```

---

## Task 8: REST API — Team Handlers

**Files:**
- Create: `internal/api/team_handlers.go`
- Modify: `internal/api/server.go` (add routes)

**Step 1: Write handler file**

Create `internal/api/team_handlers.go` with:

- Response types: `TeamResponse`, `TeamMemberResponse`, `TeamEnvironmentLinkResponse`
- Request types: `CreateTeamRequest`, `UpdateTeamRequest`, `AddTeamMemberRequest`, `LinkTeamEnvironmentRequest`
- Handlers:
  - `handleListTeams` — GET `/api/companies/{id}/teams` — Returns teams with nested members and environment links
  - `handleCreateTeam` — POST `/api/companies/{id}/teams`
  - `handleUpdateTeam` — PUT `/api/teams/{id}`
  - `handleDeleteTeam` — DELETE `/api/teams/{id}`
  - `handleAddTeamMember` — POST `/api/teams/{id}/members`
  - `handleRemoveTeamMember` — DELETE `/api/teams/{id}/members/{contactId}`
  - `handleLinkTeamEnvironment` — POST `/api/teams/{id}/environments`
  - `handleUnlinkTeamEnvironment` — DELETE `/api/teams/{id}/environments/{envId}`

**Step 2: Register routes**

Add to `registerRoutes()`:
```go
// Teams
s.mux.HandleFunc("GET /api/companies/{id}/teams", s.handleListTeams)
s.mux.HandleFunc("POST /api/companies/{id}/teams", s.handleCreateTeam)
s.mux.HandleFunc("PUT /api/teams/{id}", s.handleUpdateTeam)
s.mux.HandleFunc("DELETE /api/teams/{id}", s.handleDeleteTeam)
s.mux.HandleFunc("POST /api/teams/{id}/members", s.handleAddTeamMember)
s.mux.HandleFunc("DELETE /api/teams/{id}/members/{contactId}", s.handleRemoveTeamMember)
s.mux.HandleFunc("POST /api/teams/{id}/environments", s.handleLinkTeamEnvironment)
s.mux.HandleFunc("DELETE /api/teams/{id}/environments/{envId}", s.handleUnlinkTeamEnvironment)
```

**Step 3: Verify build**

Run: `go build ./internal/api/...`

**Step 4: Commit**

```bash
git add internal/api/team_handlers.go internal/api/server.go
git commit -m "feat: add REST handlers for teams, members, environment links"
```

---

## Task 9: REST API — Suggestion Handlers

**Files:**
- Create: `internal/api/suggestion_handlers.go`
- Modify: `internal/api/server.go` (add routes)

**Step 1: Write handler file**

Create `internal/api/suggestion_handlers.go` with:

- Response types: `SuggestionResponse`, `SuggestionCountResponse`
- Request types: `DismissSuggestionRequest` (with optional `reason` field)
- Handlers:
  - `handleListSuggestions` — GET `/api/companies/{id}/suggestions` — Returns pending suggestions, filterable by `type` query param
  - `handleCountSuggestions` — GET `/api/companies/{id}/suggestions/count`
  - `handleApproveSuggestion` — PUT `/api/suggestions/{id}/approve` — Applies `proposed_data` to target record, auto-dismisses competing suggestions
  - `handleDismissSuggestion` — PUT `/api/suggestions/{id}/dismiss`

The `handleApproveSuggestion` is the most complex handler. It needs to:
1. Get the suggestion by ID
2. Parse `proposed_data` based on `suggestion_type`
3. Apply changes using the appropriate query (CreateEnvironment, UpdateEnvironment, etc.)
4. Mark the suggestion as approved
5. Auto-dismiss competing suggestions (same `target_id`, same fields)
6. Return the approved suggestion

Use a transaction for steps 3-5 to ensure atomicity.

**Step 2: Register routes**

```go
// Suggestions
s.mux.HandleFunc("GET /api/companies/{id}/suggestions", s.handleListSuggestions)
s.mux.HandleFunc("GET /api/companies/{id}/suggestions/count", s.handleCountSuggestions)
s.mux.HandleFunc("PUT /api/suggestions/{id}/approve", s.handleApproveSuggestion)
s.mux.HandleFunc("PUT /api/suggestions/{id}/dismiss", s.handleDismissSuggestion)
```

**Step 3: Verify build**

Run: `go build ./internal/api/...`

**Step 4: Commit**

```bash
git add internal/api/suggestion_handlers.go internal/api/server.go
git commit -m "feat: add REST handlers for suggestions (list, approve, dismiss)"
```

---

## Task 10: Handler Tests — Environments

**Files:**
- Create: `internal/api/environment_handlers_test.go`

**Step 1: Write tests**

Follow the mock pattern from `bulk_email_handlers_test.go`:
- Create `mockEnvironmentQuerier` embedding `db.Querier` with function fields
- Test cases:
  - `TestListEnvironments` — verifies JSON response shape with environments, products, clusters
  - `TestCreateEnvironment` — verifies required fields, successful creation
  - `TestUpdateEnvironment` — verifies partial updates work
  - `TestDeleteEnvironment` — verifies deletion
  - `TestCreateProduct` — verifies product creation under an environment
  - `TestInvalidUUID` — verifies 400 for bad IDs

**Step 2: Run tests**

Run: `go test ./internal/api/ -run TestEnvironment -v`
Expected: All tests pass.

**Step 3: Commit**

```bash
git add internal/api/environment_handlers_test.go
git commit -m "test: add handler tests for environment CRUD"
```

---

## Task 11: Handler Tests — Teams & Suggestions

**Files:**
- Create: `internal/api/team_handlers_test.go`
- Create: `internal/api/suggestion_handlers_test.go`

**Step 1: Write team handler tests**

- `TestListTeams` — verifies nested members and environment links
- `TestCreateTeam` — verifies creation
- `TestAddTeamMember` / `TestRemoveTeamMember`
- `TestLinkTeamEnvironment` / `TestUnlinkTeamEnvironment`

**Step 2: Write suggestion handler tests**

- `TestListSuggestions` — verifies filtering by type
- `TestCountSuggestions`
- `TestApproveSuggestion` — verifies proposed_data is applied, competing suggestions dismissed
- `TestDismissSuggestion` — verifies status change and optional reason

**Step 3: Run tests**

Run: `go test ./internal/api/ -run "TestTeam|TestSuggestion" -v`
Expected: All tests pass.

**Step 4: Commit**

```bash
git add internal/api/team_handlers_test.go internal/api/suggestion_handlers_test.go
git commit -m "test: add handler tests for teams and suggestions"
```

---

## Task 12: Frontend Types & API Client

**Files:**
- Modify: `web/src/api/types.ts` (add new interfaces)
- Modify: `web/src/api/client.ts` (add new API methods)

**Step 1: Add TypeScript types**

Add to `web/src/api/types.ts`:

```typescript
// Environment types
export interface AccountEnvironment {
  id: string
  companyId: string
  name: string
  cloudProvider: string | null
  platform: string | null
  kubernetesVersion: string | null
  nodeCount: number | null
  meshSize: number | null
  callVolumeEstimate: string | null
  notes: string | null
  updatedAt: string
  updatedBy?: { id: string; name: string }
  products: EnvironmentProduct[]
  clusters: EnvironmentCluster[]
  teams: EnvironmentTeamLink[]
}

export interface EnvironmentProduct {
  id: string
  environmentId: string
  productName: string
  productVersion: string | null
  distribution: string | null
  isSoloProduct: boolean
  features: string[] | null
  updatedAt: string
  updatedBy?: { id: string; name: string }
}

export interface EnvironmentCluster {
  id: string
  environmentId: string
  name: string
  region: string | null
  kubernetesVersion: string | null
  nodeCount: number | null
  notes: string | null
}

export interface EnvironmentTeamLink {
  teamId: string
  teamName: string
  teamFunction: string | null
  relationship: string
}

// Team types
export interface AccountTeam {
  id: string
  companyId: string
  name: string
  function: string | null
  notes: string | null
  updatedAt: string
  updatedBy?: { id: string; name: string }
  members: TeamMember[]
  environments: TeamEnvironmentLink[]
}

export interface TeamMember {
  contactId: string
  firstName: string | null
  lastName: string | null
  email: string | null
  title: string | null
  role: string | null
}

export interface TeamEnvironmentLink {
  environmentId: string
  environmentName: string
  relationship: string
}

// Suggestion types
export interface EnvironmentSuggestion {
  id: string
  companyId: string
  suggestionType: string
  targetId: string | null
  proposedData: Record<string, unknown>
  reasoning: string
  sourceType: string | null
  sourceId: string | null
  confidence: number
  status: string
  dismissedReason: string | null
  reviewedBy?: { id: string; name: string }
  reviewedAt: string | null
  createdAt: string
}

// Request types
export interface CreateEnvironmentRequest {
  name: string
  cloudProvider?: string
  platform?: string
  kubernetesVersion?: string
  nodeCount?: number
  meshSize?: number
  callVolumeEstimate?: string
  notes?: string
}

export interface UpdateEnvironmentRequest {
  name?: string
  cloudProvider?: string
  platform?: string
  kubernetesVersion?: string
  nodeCount?: number
  meshSize?: number
  callVolumeEstimate?: string
  notes?: string
}

export interface CreateProductRequest {
  productName: string
  productVersion?: string
  distribution?: string
  isSoloProduct?: boolean
  features?: string[]
}

export interface UpdateProductRequest {
  productName?: string
  productVersion?: string
  distribution?: string
  isSoloProduct?: boolean
  features?: string[]
}

export interface CreateClusterRequest {
  name: string
  region?: string
  kubernetesVersion?: string
  nodeCount?: number
  notes?: string
}

export interface CreateTeamRequest {
  name: string
  function?: string
  notes?: string
}

export interface UpdateTeamRequest {
  name?: string
  function?: string
  notes?: string
}
```

**Step 2: Add API client methods**

Add to the `api` object in `web/src/api/client.ts`:

```typescript
// Environments
getCompanyEnvironments: (companyId: string) =>
  fetchJson<AccountEnvironment[]>(`${API_BASE}/companies/${companyId}/environments`),

createEnvironment: (companyId: string, data: CreateEnvironmentRequest) =>
  fetchJson<AccountEnvironment>(`${API_BASE}/companies/${companyId}/environments`, {
    method: "POST",
    body: JSON.stringify(data),
  }),

updateEnvironment: (envId: string, data: UpdateEnvironmentRequest) =>
  fetchJson<AccountEnvironment>(`${API_BASE}/environments/${envId}`, {
    method: "PUT",
    body: JSON.stringify(data),
  }),

deleteEnvironment: (envId: string) =>
  fetchJson<void>(`${API_BASE}/environments/${envId}`, { method: "DELETE" }),

createProduct: (envId: string, data: CreateProductRequest) =>
  fetchJson<EnvironmentProduct>(`${API_BASE}/environments/${envId}/products`, {
    method: "POST",
    body: JSON.stringify(data),
  }),

updateProduct: (productId: string, data: UpdateProductRequest) =>
  fetchJson<EnvironmentProduct>(`${API_BASE}/environment-products/${productId}`, {
    method: "PUT",
    body: JSON.stringify(data),
  }),

deleteProduct: (productId: string) =>
  fetchJson<void>(`${API_BASE}/environment-products/${productId}`, { method: "DELETE" }),

createCluster: (envId: string, data: CreateClusterRequest) =>
  fetchJson<EnvironmentCluster>(`${API_BASE}/environments/${envId}/clusters`, {
    method: "POST",
    body: JSON.stringify(data),
  }),

updateCluster: (clusterId: string, data: Record<string, unknown>) =>
  fetchJson<EnvironmentCluster>(`${API_BASE}/environment-clusters/${clusterId}`, {
    method: "PUT",
    body: JSON.stringify(data),
  }),

deleteCluster: (clusterId: string) =>
  fetchJson<void>(`${API_BASE}/environment-clusters/${clusterId}`, { method: "DELETE" }),

// Teams
getCompanyTeams: (companyId: string) =>
  fetchJson<AccountTeam[]>(`${API_BASE}/companies/${companyId}/teams`),

createTeam: (companyId: string, data: CreateTeamRequest) =>
  fetchJson<AccountTeam>(`${API_BASE}/companies/${companyId}/teams`, {
    method: "POST",
    body: JSON.stringify(data),
  }),

updateTeam: (teamId: string, data: UpdateTeamRequest) =>
  fetchJson<AccountTeam>(`${API_BASE}/teams/${teamId}`, {
    method: "PUT",
    body: JSON.stringify(data),
  }),

deleteTeam: (teamId: string) =>
  fetchJson<void>(`${API_BASE}/teams/${teamId}`, { method: "DELETE" }),

addTeamMember: (teamId: string, contactId: string, role?: string) =>
  fetchJson<void>(`${API_BASE}/teams/${teamId}/members`, {
    method: "POST",
    body: JSON.stringify({ contactId, role }),
  }),

removeTeamMember: (teamId: string, contactId: string) =>
  fetchJson<void>(`${API_BASE}/teams/${teamId}/members/${contactId}`, { method: "DELETE" }),

linkTeamEnvironment: (teamId: string, environmentId: string, relationship: string) =>
  fetchJson<void>(`${API_BASE}/teams/${teamId}/environments`, {
    method: "POST",
    body: JSON.stringify({ environmentId, relationship }),
  }),

unlinkTeamEnvironment: (teamId: string, envId: string) =>
  fetchJson<void>(`${API_BASE}/teams/${teamId}/environments/${envId}`, { method: "DELETE" }),

// Suggestions
getCompanySuggestions: (companyId: string, type?: string) => {
  const params = type ? `?type=${type}` : "";
  return fetchJson<EnvironmentSuggestion[]>(`${API_BASE}/companies/${companyId}/suggestions${params}`);
},

getCompanySuggestionCount: (companyId: string) =>
  fetchJson<{ count: number }>(`${API_BASE}/companies/${companyId}/suggestions/count`),

approveSuggestion: (suggestionId: string) =>
  fetchJson<EnvironmentSuggestion>(`${API_BASE}/suggestions/${suggestionId}/approve`, {
    method: "PUT",
  }),

dismissSuggestion: (suggestionId: string, reason?: string) =>
  fetchJson<EnvironmentSuggestion>(`${API_BASE}/suggestions/${suggestionId}/dismiss`, {
    method: "PUT",
    body: JSON.stringify({ reason }),
  }),
```

**Step 3: Verify frontend build**

Run: `cd web && npm run build`
Expected: Build succeeds with no type errors.

**Step 4: Commit**

```bash
git add web/src/api/types.ts web/src/api/client.ts
git commit -m "feat: add frontend types and API client methods for environments, teams, suggestions"
```

---

## Task 13: Frontend — Suggestion Card Component

**Files:**
- Create: `web/src/components/account/SuggestionCard.tsx`

**Step 1: Build reusable suggestion card**

This is the shared component used on both the Environments and Contacts tabs. It displays:
- Amber left border accent (`border-l-2 border-amber-500`) on `bg-amber-50/50`
- Sparkles icon from lucide-react
- Proposed change description (from `reasoning`)
- Source type + date as clickable link (deep-link to interaction via `?type={sourceType}&id={sourceId}`)
- Confidence badge
- Action buttons: Approve (Check icon), Approve & Edit (Pencil icon), Dismiss (X icon)

Props:
```typescript
interface SuggestionCardProps {
  suggestion: EnvironmentSuggestion
  onApprove: (id: string) => void
  onApproveAndEdit?: (id: string, data: Record<string, unknown>) => void
  onDismiss: (id: string) => void
  isApproving?: boolean
}
```

Uses `useMutation` from TanStack Query for approve/dismiss actions with cache invalidation.

**Step 2: Verify build**

Run: `cd web && npm run build`

**Step 3: Commit**

```bash
git add web/src/components/account/SuggestionCard.tsx
git commit -m "feat: add reusable SuggestionCard component for inline suggestions"
```

---

## Task 14: Frontend — Environments Tab

**Files:**
- Create: `web/src/components/account/tabs/EnvironmentsTab.tsx`
- Modify: `web/src/components/account/AccountTabs.tsx` (add tab)
- Modify: `web/src/App.tsx` (add route)

**Step 1: Build EnvironmentsTab component**

Component structure:
- Header: "Environments" + pending suggestion count badge + `[+ Add Environment]` button
- Environment cards in a vertical stack (using existing Card components)
- Each card shows: name, cloud/platform/k8s badges, metrics row, products table, collapsible clusters
- Inline suggestion cards (SuggestionCard) below relevant fields
- New environment suggestions as dashed-border cards at bottom
- Edit mode for each environment (inline form)
- Create environment dialog (Dialog from Radix UI)

Uses:
- `useQuery` with `queryKey: ["company-environments", companyId]`
- `useMutation` for CRUD with `queryClient.invalidateQueries`
- `useAccountContext()` for company data
- `useQuery` with `queryKey: ["company-suggestions", companyId, "environment"]` for suggestions

**Step 2: Add tab to AccountTabs.tsx**

Add to the `tabs` array:
```typescript
{ value: "environments", label: "Environments" },
```

**Step 3: Add route to App.tsx**

Add in the account routes:
```tsx
<Route path="environments" element={<EnvironmentsTab />} />
```

**Step 4: Verify build**

Run: `cd web && npm run build`

**Step 5: Commit**

```bash
git add web/src/components/account/tabs/EnvironmentsTab.tsx web/src/components/account/AccountTabs.tsx web/src/App.tsx
git commit -m "feat: add Environments tab with environment cards, products, clusters, suggestions"
```

---

## Task 15: Frontend — Teams Section on Contacts Tab

**Files:**
- Create: `web/src/components/account/TeamCard.tsx`
- Modify: `web/src/components/account/tabs/PeopleTab.tsx` (add teams section)

**Step 1: Build TeamCard component**

Displays a single team as a Card with:
- Team name, function badge, environment link tags
- Member chips (avatar + name), role indicator for leads
- Edit/overflow menu buttons
- Inline suggestion cards for team changes

**Step 2: Add teams section to PeopleTab**

Insert above the "All Contacts" section:
- Section header: "Teams" + `[+ Add Team]` button
- Grid of TeamCard components (`grid grid-cols-1 md:grid-cols-2 gap-4`)
- Team suggestions and contact suggestions inline
- Uses `useQuery` with `queryKey: ["company-teams", companyId]`

**Step 3: Verify build**

Run: `cd web && npm run build`

**Step 4: Commit**

```bash
git add web/src/components/account/TeamCard.tsx web/src/components/account/tabs/PeopleTab.tsx
git commit -m "feat: add Teams section to Contacts tab with team cards and suggestions"
```

---

## Task 16: MCP Tools — get_account_environments & get_account_teams

**Files:**
- Create: `internal/mcp/tools/acct_environments.go`
- Create: `internal/mcp/tools/acct_teams.go`
- Modify: `internal/mcp/server.go` (register tools)

**Step 1: Write get_account_environments handler**

Follow the pattern from `acct_architecture.go`:
- `AcctEnvironmentsQuerier` interface with `ListEnvironmentsByCompany`, `ListProductsByEnvironment`, `ListClustersByEnvironment`, `ListTeamsByEnvironment`
- `AcctEnvironmentsInput` with `CompanyID string`
- `AcctEnvironmentsOutput` with nested environment/product/cluster data
- `AcctEnvironmentsHandler` struct with `Execute` method

**Step 2: Write get_account_teams handler**

Same pattern:
- `AcctTeamsQuerier` interface with `ListTeamsByCompany`, `ListTeamMembers`, `ListTeamEnvironments`
- Returns teams with members and environment links

**Step 3: Register tools in server.go**

Add two new `mcp.AddTool` calls in `RegisterTools()`:
```go
// Register get_account_environments
mcp.AddTool(s.mcpServer, &mcp.Tool{
    Name:        "get_account_environments",
    Description: "Get account environments with products, versions, clusters, and operational metrics.",
    InputSchema: map[string]any{
        "type": "object",
        "properties": map[string]any{
            "company_id": map[string]any{"type": "string", "description": "The company UUID"},
        },
        "required": []string{"company_id"},
    },
    Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
}, s.handleGetAccountEnvironments)

// Register get_account_teams
mcp.AddTool(s.mcpServer, &mcp.Tool{
    Name:        "get_account_teams",
    Description: "Get account teams with members and environment links.",
    InputSchema: map[string]any{
        "type": "object",
        "properties": map[string]any{
            "company_id": map[string]any{"type": "string", "description": "The company UUID"},
        },
        "required": []string{"company_id"},
    },
    Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
}, s.handleGetAccountTeams)
```

**Step 4: Verify build**

Run: `go build ./internal/mcp/...`

**Step 5: Write MCP tool tests**

Create `internal/mcp/tools/acct_environments_test.go` and `acct_teams_test.go` following the existing test patterns.

**Step 6: Run tests**

Run: `go test ./internal/mcp/tools/ -run "TestAcctEnvironments|TestAcctTeams" -v`

**Step 7: Commit**

```bash
git add internal/mcp/tools/acct_environments.go internal/mcp/tools/acct_teams.go internal/mcp/tools/acct_environments_test.go internal/mcp/tools/acct_teams_test.go internal/mcp/server.go
git commit -m "feat: add MCP tools for get_account_environments and get_account_teams"
```

---

## Task 17: Sweep Worker — Core

**Files:**
- Create: `internal/ai/environment_sweep_worker.go`

**Step 1: Write the sweep worker**

Follow the sentiment worker pattern:

```go
type EnvironmentSweepWorker struct {
    pool       *pgxpool.Pool
    queries    db.Querier
    client     *RetryableGeminiClient
    logger     *slog.Logger
    numWorkers int
    workerID   string
    sweepInterval int // days between sweeps
}

type EnvironmentSweepConfig struct {
    ProjectID     string
    NumWorkers    int
    SweepInterval int
}

type SweepResult struct {
    AccountsProcessed int
    SuggestionsCreated int
    Errors int
    Duration time.Duration
}
```

Key methods:
- `NewEnvironmentSweepWorker(ctx, pool, logger, cfg)` — constructor
- `ProcessAll(ctx) (*SweepResult, error)` — main entry point, queries `ListAccountsDueForSweep`, processes each
- `sweepAccount(ctx, companyID, companyName) (int, error)` — gathers context, calls LLM, stores suggestions
- `gatherAccountContext(ctx, companyID) (*AccountContext, error)` — collects environments, interactions, architecture doc, contacts
- `analyzeWithLLM(ctx, accountCtx) ([]SuggestionProposal, error)` — sends prompt to Gemini, parses JSON response
- `storeSuggestions(ctx, companyID, proposals) (int, error)` — deduplicates and inserts suggestions

The LLM prompt should:
- Include current environment state as structured JSON
- Include recent interaction excerpts (last 30 days)
- Request structured JSON output with fields: `suggestion_type`, `target_id`, `proposed_data`, `reasoning`, `source_type`, `source_id`, `confidence`
- Instruct the model to cite specific interactions as evidence

**Step 2: Verify build**

Run: `go build ./internal/ai/...`

**Step 3: Commit**

```bash
git add internal/ai/environment_sweep_worker.go
git commit -m "feat: add environment sweep worker with LLM analysis and dedup"
```

---

## Task 18: Sweep Worker — CLI Command

**Files:**
- Modify: `cmd/ai-worker/main.go` (add `environment-sweep` subcommand)

**Step 1: Add command registration**

Follow the `sentimentCmd` pattern:

```go
envSweepCmd := &cobra.Command{
    Use:   "environment-sweep",
    Short: "Sweep accounts for environment changes and generate suggestions",
    Run:   runEnvironmentSweep,
}
envSweepCmd.Flags().Int("workers", 3, "Number of concurrent account sweeps")
envSweepCmd.Flags().Int("sweep-interval", 7, "Days between sweeps per account")
envSweepCmd.Flags().Bool("watch", false, "Continuously watch for accounts to sweep")
envSweepCmd.Flags().Duration("interval", 60*time.Second, "Poll interval when watching")
rootCmd.AddCommand(envSweepCmd)
```

**Step 2: Write the `runEnvironmentSweep` function**

Follow the `runSentiment` pattern:
- Signal handling with graceful shutdown
- Database connection with retry
- Metrics initialization
- Create `EnvironmentSweepWorker`
- Batch mode (process once) or watch mode (poll on interval)

**Step 3: Verify build**

Run: `go build -o /dev/null ./cmd/ai-worker/...`

**Step 4: Commit**

```bash
git add cmd/ai-worker/main.go
git commit -m "feat: add environment-sweep subcommand to ai-worker"
```

---

## Task 19: Sweep Worker Tests

**Files:**
- Create: `internal/ai/environment_sweep_worker_test.go`

**Step 1: Write tests**

Test the core logic with mocked dependencies:
- `TestGatherAccountContext` — verifies context assembly from mock queries
- `TestStoreSuggestions` — verifies dedup logic (skip duplicates, insert new)
- `TestStoreSuggestionsDuplicate` — verifies existing pending suggestion is not duplicated
- `TestAnalyzeWithLLM` — test JSON parsing of LLM response (mock the Gemini client)

**Step 2: Run tests**

Run: `go test ./internal/ai/ -run TestEnvironmentSweep -v`
Expected: All tests pass.

**Step 3: Commit**

```bash
git add internal/ai/environment_sweep_worker_test.go
git commit -m "test: add tests for environment sweep worker"
```

---

## Task 20: Integration Verification

**Step 1: Run all Go tests**

Run: `go test ./...`
Expected: All tests pass (except the pre-existing migration embed failures in `cmd/cli` and `internal/migrate`).

**Step 2: Run frontend build**

Run: `cd web && npm run build`
Expected: Build succeeds with no errors.

**Step 3: Verify no regressions**

Run: `go build ./cmd/api/... && go build ./cmd/ai-worker/... && go build ./cmd/mcp-server/...`
Expected: All binaries compile.

**Step 4: Final commit if any loose changes**

```bash
git status
# If clean, nothing to commit
```

---

## Summary

| Task | What | Files |
|------|------|-------|
| 1 | Migration: environments, products, clusters | `db/migrations/034_*` |
| 2 | Migration: teams, members, team-environments | `db/migrations/035_*` |
| 3 | Migration: suggestions, sweep status | `db/migrations/036_*` |
| 4 | sqlc: environment queries | `db/queries/environments.sql` |
| 5 | sqlc: team queries | `db/queries/teams.sql` |
| 6 | sqlc: suggestion queries | `db/queries/suggestions.sql` |
| 7 | API: environment handlers | `internal/api/environment_handlers.go` |
| 8 | API: team handlers | `internal/api/team_handlers.go` |
| 9 | API: suggestion handlers | `internal/api/suggestion_handlers.go` |
| 10 | Tests: environment handlers | `internal/api/environment_handlers_test.go` |
| 11 | Tests: team & suggestion handlers | `internal/api/team_handlers_test.go`, `suggestion_handlers_test.go` |
| 12 | Frontend: types + API client | `web/src/api/types.ts`, `client.ts` |
| 13 | Frontend: SuggestionCard component | `web/src/components/account/SuggestionCard.tsx` |
| 14 | Frontend: Environments tab | `web/src/components/account/tabs/EnvironmentsTab.tsx` |
| 15 | Frontend: Teams on Contacts tab | `web/src/components/account/TeamCard.tsx`, `PeopleTab.tsx` |
| 16 | MCP: environment & team tools | `internal/mcp/tools/acct_environments.go`, `acct_teams.go` |
| 17 | Worker: sweep core | `internal/ai/environment_sweep_worker.go` |
| 18 | Worker: CLI command | `cmd/ai-worker/main.go` |
| 19 | Worker: tests | `internal/ai/environment_sweep_worker_test.go` |
| 20 | Integration verification | All files |
