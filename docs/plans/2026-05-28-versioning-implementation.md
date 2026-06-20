# Versioning for Environments & Architecture Docs — Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Add version history with revert capability to `architecture_docs` and `account_environments` (including nested `environment_products` and `environment_clusters`).

**Architecture:** Two new tables (`architecture_doc_versions`, `account_environment_versions`) store immutable per-entity snapshots. Every mutation handler wraps its work in a transaction and calls a snapshot helper. Revert is a snapshot-restore that produces a new version (linear history). Frontend adds a History panel (Radix Sheet) to each editor.

**Tech Stack:** Go 1.25, pgx/v5, sqlc, PostgreSQL 17, React 19, TanStack Query v5, Radix UI.

**Design doc:** `docs/plans/2026-05-28-versioning-environments-architecture-design.md` (in main repo)

**Worktree:** `/Users/wkrause/development/customer360/.worktrees/versioning` on branch `feature/versioning`

---

## Key Conventions Discovered

- **Migration numbering:** Next number is `072` (latest is `071_create_hermes_escalations`).
- **Testing pattern:** `internal/api` uses `mockEnvironmentQuerier` style mocks satisfying `db.Querier`. Tests pass `nil` for the pool and use `WithQueries(mock)`. Handlers that call `s.pool.Begin(ctx)` cannot be unit-tested today (see comment at `internal/api/suggestion_handlers_test.go:94-95`).
- **Strategy for new transactional handlers:** Add a `TxBeginner` interface + `WithTxBeginner` server option so handler tests can supply a mock transaction. This is a one-time investment shared across new code.
- **sqlc:** Queries go in `db/queries/*.sql`, generated code goes in `internal/db/`. Always run `make sqlc` after editing queries.

---

## Phase 1 — Schema & sqlc queries

### Task 1: Migration for architecture_doc_versions

**Files:**
- Create: `db/migrations/072_create_architecture_doc_versions.up.sql`
- Create: `db/migrations/072_create_architecture_doc_versions.down.sql`

**Step 1: Write the up migration**

```sql
-- 072_create_architecture_doc_versions.up.sql
CREATE TABLE architecture_doc_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    architecture_doc_id UUID NOT NULL REFERENCES architecture_docs(id) ON DELETE CASCADE,
    version_number INT NOT NULL,
    content TEXT NOT NULL,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by_user_id UUID REFERENCES users(id),
    UNIQUE (architecture_doc_id, version_number)
);

CREATE INDEX idx_arch_doc_versions_doc
    ON architecture_doc_versions(architecture_doc_id, version_number DESC);

COMMENT ON TABLE architecture_doc_versions IS 'Immutable per-save snapshots of architecture_docs.content for history and revert.';
COMMENT ON COLUMN architecture_doc_versions.description IS 'Optional note. Auto-set to "Reverted to v{n}" when produced by a revert.';
```

**Step 2: Write the down migration**

```sql
-- 072_create_architecture_doc_versions.down.sql
DROP TABLE IF EXISTS architecture_doc_versions;
```

**Step 3: Apply and verify**

Run: `make migrate-up`
Expected: migration 072 applies cleanly. Confirm with `psql $DATABASE_URL -c "\d architecture_doc_versions"`.

**Step 4: Commit**

```bash
git add db/migrations/072_create_architecture_doc_versions.*.sql
git commit -m "feat(versioning): add architecture_doc_versions table"
```

---

### Task 2: Migration for account_environment_versions

**Files:**
- Create: `db/migrations/073_create_account_environment_versions.up.sql`
- Create: `db/migrations/073_create_account_environment_versions.down.sql`

**Step 1: Write the up migration**

```sql
-- 073_create_account_environment_versions.up.sql
CREATE TABLE account_environment_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id UUID NOT NULL REFERENCES account_environments(id) ON DELETE CASCADE,
    version_number INT NOT NULL,
    snapshot JSONB NOT NULL,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by_user_id UUID REFERENCES users(id),
    UNIQUE (environment_id, version_number)
);

CREATE INDEX idx_env_versions_env
    ON account_environment_versions(environment_id, version_number DESC);

COMMENT ON TABLE account_environment_versions IS 'Per-save JSONB snapshots of an environment plus its products and clusters.';
COMMENT ON COLUMN account_environment_versions.snapshot IS 'Shape: {"environment": {...}, "products": [...], "clusters": [...]}';
```

**Step 2: Write the down migration**

```sql
-- 073_create_account_environment_versions.down.sql
DROP TABLE IF EXISTS account_environment_versions;
```

**Step 3: Apply and verify**

Run: `make migrate-up`
Expected: migration 073 applies. Confirm with `psql $DATABASE_URL -c "\d account_environment_versions"`.

**Step 4: Commit**

```bash
git add db/migrations/073_create_account_environment_versions.*.sql
git commit -m "feat(versioning): add account_environment_versions table"
```

---

### Task 3: sqlc queries for both version tables

**Files:**
- Create: `db/queries/architecture_doc_versions.sql`
- Create: `db/queries/account_environment_versions.sql`
- Generated: `internal/db/architecture_doc_versions.sql.go`, `internal/db/account_environment_versions.sql.go`

**Step 1: Write architecture_doc_versions queries**

`db/queries/architecture_doc_versions.sql`:

```sql
-- name: CreateArchitectureDocVersion :one
INSERT INTO architecture_doc_versions (
    architecture_doc_id, version_number, content, description, created_by_user_id
) VALUES (
    $1,
    COALESCE((SELECT MAX(version_number) FROM architecture_doc_versions WHERE architecture_doc_id = $1), 0) + 1,
    $2, $3, $4
)
RETURNING *;

-- name: ListArchitectureDocVersions :many
SELECT
    v.id,
    v.architecture_doc_id,
    v.version_number,
    v.description,
    v.created_at,
    v.created_by_user_id,
    u.name AS created_by_name
FROM architecture_doc_versions v
LEFT JOIN users u ON v.created_by_user_id = u.id
WHERE v.architecture_doc_id = $1
ORDER BY v.version_number DESC
LIMIT 200;

-- name: GetArchitectureDocVersion :one
SELECT
    v.*,
    u.name AS created_by_name
FROM architecture_doc_versions v
LEFT JOIN users u ON v.created_by_user_id = u.id
WHERE v.architecture_doc_id = $1 AND v.version_number = $2;

-- name: GetArchitectureDocIDByCompany :one
SELECT id FROM architecture_docs WHERE company_id = $1;
```

**Step 2: Write account_environment_versions queries**

`db/queries/account_environment_versions.sql`:

```sql
-- name: CreateEnvironmentVersion :one
INSERT INTO account_environment_versions (
    environment_id, version_number, snapshot, description, created_by_user_id
) VALUES (
    $1,
    COALESCE((SELECT MAX(version_number) FROM account_environment_versions WHERE environment_id = $1), 0) + 1,
    $2, $3, $4
)
RETURNING *;

-- name: ListEnvironmentVersions :many
SELECT
    v.id,
    v.environment_id,
    v.version_number,
    v.description,
    v.created_at,
    v.created_by_user_id,
    u.name AS created_by_name
FROM account_environment_versions v
LEFT JOIN users u ON v.created_by_user_id = u.id
WHERE v.environment_id = $1
ORDER BY v.version_number DESC
LIMIT 200;

-- name: GetEnvironmentVersion :one
SELECT
    v.*,
    u.name AS created_by_name
FROM account_environment_versions v
LEFT JOIN users u ON v.created_by_user_id = u.id
WHERE v.environment_id = $1 AND v.version_number = $2;

-- name: LockEnvironmentForSnapshot :exec
SELECT id FROM account_environments WHERE id = $1 FOR UPDATE;

-- name: LockArchitectureDocForSnapshot :exec
SELECT id FROM architecture_docs WHERE id = $1 FOR UPDATE;
```

**Step 3: Regenerate Go code**

Run: `make sqlc`
Expected: new files `internal/db/architecture_doc_versions.sql.go` and `internal/db/account_environment_versions.sql.go` appear. `go build ./...` succeeds.

**Step 4: Verify generated code**

Run: `go build ./...`
Expected: clean build.

**Step 5: Commit**

```bash
git add db/queries/architecture_doc_versions.sql db/queries/account_environment_versions.sql internal/db/
git commit -m "feat(versioning): add sqlc queries for version tables"
```

---

## Phase 2 — Versioning helper package

### Task 4: SnapshotArchitectureDoc helper + unit tests

**Files:**
- Create: `internal/versioning/architecture.go`
- Create: `internal/versioning/architecture_test.go`

**Step 1: Write the failing test**

`internal/versioning/architecture_test.go`:

```go
package versioning

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type mockArchQuerier struct {
	db.Querier
	createVersionFn func(ctx context.Context, arg db.CreateArchitectureDocVersionParams) (db.ArchitectureDocVersion, error)
	lockFn          func(ctx context.Context, id pgtype.UUID) error
}

func (m *mockArchQuerier) CreateArchitectureDocVersion(ctx context.Context, arg db.CreateArchitectureDocVersionParams) (db.ArchitectureDocVersion, error) {
	return m.createVersionFn(ctx, arg)
}

func (m *mockArchQuerier) LockArchitectureDocForSnapshot(ctx context.Context, id pgtype.UUID) error {
	if m.lockFn != nil {
		return m.lockFn(ctx, id)
	}
	return nil
}

func TestSnapshotArchitectureDoc(t *testing.T) {
	docID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	userID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}

	var captured db.CreateArchitectureDocVersionParams
	mock := &mockArchQuerier{
		createVersionFn: func(ctx context.Context, arg db.CreateArchitectureDocVersionParams) (db.ArchitectureDocVersion, error) {
			captured = arg
			return db.ArchitectureDocVersion{ID: pgtype.UUID{Bytes: [16]byte{99}, Valid: true}, VersionNumber: 3}, nil
		},
	}

	_, err := SnapshotArchitectureDoc(context.Background(), mock, docID, "new content", userID, "Reverted to v2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if captured.ArchitectureDocID != docID {
		t.Errorf("docID not passed through")
	}
	if captured.Content != "new content" {
		t.Errorf("content mismatch: got %q", captured.Content)
	}
	if captured.CreatedByUserID != userID {
		t.Errorf("userID not passed through")
	}
	if !captured.Description.Valid || captured.Description.String != "Reverted to v2" {
		t.Errorf("description mismatch: %+v", captured.Description)
	}
}

func TestSnapshotArchitectureDoc_EmptyDescription(t *testing.T) {
	docID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	userID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}

	var captured db.CreateArchitectureDocVersionParams
	mock := &mockArchQuerier{
		createVersionFn: func(ctx context.Context, arg db.CreateArchitectureDocVersionParams) (db.ArchitectureDocVersion, error) {
			captured = arg
			return db.ArchitectureDocVersion{}, nil
		},
	}

	_, err := SnapshotArchitectureDoc(context.Background(), mock, docID, "content", userID, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if captured.Description.Valid {
		t.Errorf("expected NULL description, got valid: %q", captured.Description.String)
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/versioning/...`
Expected: FAIL — `SnapshotArchitectureDoc` undefined.

**Step 3: Write minimal implementation**

`internal/versioning/architecture.go`:

```go
// Package versioning provides per-entity snapshotting and revert support
// for architecture documents and account environments.
package versioning

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// ArchQuerier is the subset of db.Querier needed for architecture doc snapshots.
type ArchQuerier interface {
	LockArchitectureDocForSnapshot(ctx context.Context, id pgtype.UUID) error
	CreateArchitectureDocVersion(ctx context.Context, arg db.CreateArchitectureDocVersionParams) (db.ArchitectureDocVersion, error)
}

// SnapshotArchitectureDoc inserts a new version row for the given doc with the
// supplied content. The caller is responsible for running this inside the same
// transaction as the corresponding UPDATE of architecture_docs.content so that
// the live state and version history stay consistent.
func SnapshotArchitectureDoc(
	ctx context.Context,
	q ArchQuerier,
	docID pgtype.UUID,
	content string,
	userID pgtype.UUID,
	description string,
) (db.ArchitectureDocVersion, error) {
	if err := q.LockArchitectureDocForSnapshot(ctx, docID); err != nil {
		return db.ArchitectureDocVersion{}, err
	}

	desc := pgtype.Text{}
	if description != "" {
		desc = pgtype.Text{String: description, Valid: true}
	}

	return q.CreateArchitectureDocVersion(ctx, db.CreateArchitectureDocVersionParams{
		ArchitectureDocID: docID,
		Content:           content,
		Description:       desc,
		CreatedByUserID:   userID,
	})
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./internal/versioning/... -v`
Expected: PASS (both subtests).

**Step 5: Commit**

```bash
git add internal/versioning/architecture.go internal/versioning/architecture_test.go
git commit -m "feat(versioning): add SnapshotArchitectureDoc helper"
```

---

### Task 5: Snapshot JSON shape types + serializer

**Files:**
- Create: `internal/versioning/snapshot.go`
- Create: `internal/versioning/snapshot_test.go`

**Step 1: Write the failing test**

`internal/versioning/snapshot_test.go`:

```go
package versioning

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

func TestBuildEnvironmentSnapshot(t *testing.T) {
	envID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	ts := pgtype.Timestamptz{Time: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), Valid: true}

	env := db.AccountEnvironment{
		ID:        envID,
		Name:      "prod-us",
		CreatedAt: ts,
		UpdatedAt: ts,
	}
	products := []db.EnvironmentProduct{
		{ID: pgtype.UUID{Bytes: [16]byte{10}, Valid: true}, EnvironmentID: envID, ProductName: "gloo-mesh"},
	}
	clusters := []db.EnvironmentCluster{
		{ID: pgtype.UUID{Bytes: [16]byte{20}, Valid: true}, EnvironmentID: envID, Name: "cluster-1"},
	}

	snap, err := BuildEnvironmentSnapshot(env, products, clusters)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed EnvironmentSnapshot
	if err := json.Unmarshal(snap, &parsed); err != nil {
		t.Fatalf("snapshot not valid JSON: %v", err)
	}

	if parsed.Environment.Name != "prod-us" {
		t.Errorf("env name not captured: %q", parsed.Environment.Name)
	}
	if len(parsed.Products) != 1 || parsed.Products[0].ProductName != "gloo-mesh" {
		t.Errorf("products not captured: %+v", parsed.Products)
	}
	if len(parsed.Clusters) != 1 || parsed.Clusters[0].Name != "cluster-1" {
		t.Errorf("clusters not captured: %+v", parsed.Clusters)
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/versioning/...`
Expected: FAIL — `BuildEnvironmentSnapshot` and `EnvironmentSnapshot` undefined.

**Step 3: Write minimal implementation**

`internal/versioning/snapshot.go`:

```go
package versioning

import (
	"encoding/json"

	"github.com/solo-io/customer360/internal/db"
)

// EnvironmentSnapshot is the JSON shape stored in
// account_environment_versions.snapshot.
//
// We use the db row types directly to keep the snapshot lossless across schema
// changes. Reading old snapshots will tolerate extra fields; if columns are
// dropped, older snapshots simply carry data the live schema no longer knows
// how to use, which is fine because we only revert by writing back through
// the live tables.
type EnvironmentSnapshot struct {
	Environment db.AccountEnvironment   `json:"environment"`
	Products    []db.EnvironmentProduct `json:"products"`
	Clusters    []db.EnvironmentCluster `json:"clusters"`
}

// BuildEnvironmentSnapshot serializes the live state of an environment plus its
// products and clusters to JSONB-storable bytes.
func BuildEnvironmentSnapshot(
	env db.AccountEnvironment,
	products []db.EnvironmentProduct,
	clusters []db.EnvironmentCluster,
) ([]byte, error) {
	return json.Marshal(EnvironmentSnapshot{
		Environment: env,
		Products:    products,
		Clusters:    clusters,
	})
}

// ParseEnvironmentSnapshot deserializes a snapshot stored in the DB.
func ParseEnvironmentSnapshot(raw []byte) (EnvironmentSnapshot, error) {
	var s EnvironmentSnapshot
	if err := json.Unmarshal(raw, &s); err != nil {
		return EnvironmentSnapshot{}, err
	}
	return s, nil
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./internal/versioning/... -v`
Expected: PASS.

**Step 5: Commit**

```bash
git add internal/versioning/snapshot.go internal/versioning/snapshot_test.go
git commit -m "feat(versioning): add environment snapshot serializer"
```

---

### Task 6: SnapshotEnvironment helper + unit tests

**Files:**
- Create: `internal/versioning/environment.go`
- Create: `internal/versioning/environment_test.go`

**Step 1: Write the failing test**

`internal/versioning/environment_test.go`:

```go
package versioning

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type mockEnvQuerier struct {
	db.Querier
	getEnvFn         func(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error)
	listProductsFn   func(ctx context.Context, envID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error)
	listClustersFn   func(ctx context.Context, envID pgtype.UUID) ([]db.EnvironmentCluster, error)
	createVersionFn  func(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error)
	lockFn           func(ctx context.Context, id pgtype.UUID) error
}

func (m *mockEnvQuerier) GetEnvironment(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error) {
	return m.getEnvFn(ctx, id)
}
func (m *mockEnvQuerier) ListProductsByEnvironment(ctx context.Context, envID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error) {
	return m.listProductsFn(ctx, envID)
}
func (m *mockEnvQuerier) ListClustersByEnvironment(ctx context.Context, envID pgtype.UUID) ([]db.EnvironmentCluster, error) {
	return m.listClustersFn(ctx, envID)
}
func (m *mockEnvQuerier) CreateEnvironmentVersion(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error) {
	return m.createVersionFn(ctx, arg)
}
func (m *mockEnvQuerier) LockEnvironmentForSnapshot(ctx context.Context, id pgtype.UUID) error {
	if m.lockFn != nil {
		return m.lockFn(ctx, id)
	}
	return nil
}

func TestSnapshotEnvironment(t *testing.T) {
	envID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	userID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}

	var captured db.CreateEnvironmentVersionParams
	mock := &mockEnvQuerier{
		getEnvFn: func(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error) {
			return db.GetEnvironmentRow{ID: envID, Name: "prod-us"}, nil
		},
		listProductsFn: func(ctx context.Context, envID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error) {
			return []db.ListProductsByEnvironmentRow{
				{ID: pgtype.UUID{Bytes: [16]byte{10}, Valid: true}, EnvironmentID: envID, ProductName: "gloo-mesh"},
			}, nil
		},
		listClustersFn: func(ctx context.Context, envID pgtype.UUID) ([]db.EnvironmentCluster, error) {
			return []db.EnvironmentCluster{
				{ID: pgtype.UUID{Bytes: [16]byte{20}, Valid: true}, EnvironmentID: envID, Name: "cluster-1"},
			}, nil
		},
		createVersionFn: func(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error) {
			captured = arg
			return db.AccountEnvironmentVersion{VersionNumber: 1}, nil
		},
	}

	_, err := SnapshotEnvironment(context.Background(), mock, envID, userID, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var snap EnvironmentSnapshot
	if err := json.Unmarshal(captured.Snapshot, &snap); err != nil {
		t.Fatalf("snapshot not valid JSON: %v", err)
	}
	if snap.Environment.Name != "prod-us" {
		t.Errorf("env name not captured")
	}
	if len(snap.Products) != 1 || snap.Products[0].ProductName != "gloo-mesh" {
		t.Errorf("products not captured")
	}
	if len(snap.Clusters) != 1 || snap.Clusters[0].Name != "cluster-1" {
		t.Errorf("clusters not captured")
	}
	if captured.EnvironmentID != envID {
		t.Errorf("envID not passed through")
	}
	if captured.CreatedByUserID != userID {
		t.Errorf("userID not passed through")
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/versioning/...`
Expected: FAIL — `SnapshotEnvironment` undefined.

**Step 3: Write minimal implementation**

`internal/versioning/environment.go`:

```go
package versioning

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// EnvQuerier is the subset of db.Querier needed for environment snapshots.
type EnvQuerier interface {
	LockEnvironmentForSnapshot(ctx context.Context, id pgtype.UUID) error
	GetEnvironment(ctx context.Context, id pgtype.UUID) (db.GetEnvironmentRow, error)
	ListProductsByEnvironment(ctx context.Context, envID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error)
	ListClustersByEnvironment(ctx context.Context, envID pgtype.UUID) ([]db.EnvironmentCluster, error)
	CreateEnvironmentVersion(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error)
}

// SnapshotEnvironment reads the current state of an environment (plus its
// products and clusters) and inserts a new version row. Must be called inside
// the same transaction as the mutation that produced the new state.
func SnapshotEnvironment(
	ctx context.Context,
	q EnvQuerier,
	envID pgtype.UUID,
	userID pgtype.UUID,
	description string,
) (db.AccountEnvironmentVersion, error) {
	if err := q.LockEnvironmentForSnapshot(ctx, envID); err != nil {
		return db.AccountEnvironmentVersion{}, fmt.Errorf("lock environment: %w", err)
	}

	envRow, err := q.GetEnvironment(ctx, envID)
	if err != nil {
		return db.AccountEnvironmentVersion{}, fmt.Errorf("get environment: %w", err)
	}

	productRows, err := q.ListProductsByEnvironment(ctx, envID)
	if err != nil {
		return db.AccountEnvironmentVersion{}, fmt.Errorf("list products: %w", err)
	}

	clusters, err := q.ListClustersByEnvironment(ctx, envID)
	if err != nil {
		return db.AccountEnvironmentVersion{}, fmt.Errorf("list clusters: %w", err)
	}

	// Flatten GetEnvironmentRow / ListProductsByEnvironmentRow back to the bare
	// table types — the snapshot is the table state, not the joined view.
	env := envRowToTable(envRow)
	products := make([]db.EnvironmentProduct, len(productRows))
	for i, p := range productRows {
		products[i] = productRowToTable(p)
	}

	snapBytes, err := BuildEnvironmentSnapshot(env, products, clusters)
	if err != nil {
		return db.AccountEnvironmentVersion{}, fmt.Errorf("build snapshot: %w", err)
	}

	desc := pgtype.Text{}
	if description != "" {
		desc = pgtype.Text{String: description, Valid: true}
	}

	return q.CreateEnvironmentVersion(ctx, db.CreateEnvironmentVersionParams{
		EnvironmentID:   envID,
		Snapshot:        snapBytes,
		Description:     desc,
		CreatedByUserID: userID,
	})
}

// envRowToTable strips the joined `updated_by_name` column off
// db.GetEnvironmentRow to produce a bare db.AccountEnvironment.
func envRowToTable(r db.GetEnvironmentRow) db.AccountEnvironment {
	return db.AccountEnvironment{
		ID:                 r.ID,
		CompanyID:          r.CompanyID,
		Name:               r.Name,
		CloudProvider:      r.CloudProvider,
		Platform:           r.Platform,
		KubernetesVersion:  r.KubernetesVersion,
		NodeCount:          r.NodeCount,
		MeshSize:           r.MeshSize,
		CallVolumeEstimate: r.CallVolumeEstimate,
		Notes:              r.Notes,
		CreatedAt:          r.CreatedAt,
		UpdatedAt:          r.UpdatedAt,
		UpdatedByUserID:    r.UpdatedByUserID,
		IsProduction:       r.IsProduction,
		OpenshiftVersion:   r.OpenshiftVersion,
	}
}

func productRowToTable(r db.ListProductsByEnvironmentRow) db.EnvironmentProduct {
	return db.EnvironmentProduct{
		ID:              r.ID,
		EnvironmentID:   r.EnvironmentID,
		ProductName:     r.ProductName,
		ProductVersion:  r.ProductVersion,
		Distribution:    r.Distribution,
		IsSoloProduct:   r.IsSoloProduct,
		Features:        r.Features,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
		UpdatedByUserID: r.UpdatedByUserID,
	}
}
```

**Note for the executing engineer:** the exact fields on `db.GetEnvironmentRow`, `db.ListProductsByEnvironmentRow`, and `db.AccountEnvironment` come from generated code. Open `internal/db/environments.sql.go` after `make sqlc` to confirm field names before writing the row-to-table helpers — copy from there.

**Step 4: Run test to verify it passes**

Run: `go test ./internal/versioning/... -v`
Expected: PASS.

**Step 5: Commit**

```bash
git add internal/versioning/environment.go internal/versioning/environment_test.go
git commit -m "feat(versioning): add SnapshotEnvironment helper"
```

---

## Phase 3 — Wire snapshots into existing handlers

### Task 7: Add TxBeginner abstraction to Server for testability

**Files:**
- Modify: `internal/api/server.go` (around lines 60–80, 327–360)

**Why:** Existing handlers that call `s.pool.Begin(ctx)` are not unit-testable (see `internal/api/suggestion_handlers_test.go:94-95`). The new version-aware handlers will all need transactions. Introduce a `TxBeginner` interface so tests can supply a mock.

**Step 1: Define interface and helper method**

In `internal/api/server.go`, add near the top:

```go
// TxBeginner is the minimal subset of *pgxpool.Pool needed for handlers that
// run a transaction. *pgxpool.Pool already satisfies this. Tests can pass a
// mock to exercise transactional code paths without a real database.
type TxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}
```

Add a `txBeginner TxBeginner` field on `Server` alongside `pool`. Default it from the pool in `NewServer`:

```go
s := &Server{
    pool: pool,
    ...
}
if pool != nil {
    s.txBeginner = pool
}
```

Add a `WithTxBeginner` option:

```go
func WithTxBeginner(tb TxBeginner) ServerOption {
    return func(s *Server) { s.txBeginner = tb }
}
```

Replace `s.pool.Begin(ctx)` with `s.txBeginner.Begin(ctx)` at the existing call site in `architecture_handlers.go:122` (and any others found via `grep -rn "s.pool.Begin" internal/api/`).

**Step 2: Verify build**

Run: `go build ./...`
Expected: clean build.

**Step 3: Run existing tests**

Run: `go test ./internal/api/...`
Expected: all pass (we haven't broken anything yet).

**Step 4: Commit**

```bash
git add internal/api/server.go internal/api/architecture_handlers.go internal/api/suggestion_handlers.go
git commit -m "refactor(api): add TxBeginner interface for testable transactions"
```

---

### Task 8: Wire SnapshotArchitectureDoc into handleUpdateArchitectureDoc

**Files:**
- Modify: `internal/api/architecture_handlers.go:101-200`

**Step 1: Modify the handler**

Inside the existing transaction in `handleUpdateArchitectureDoc`, after `qtx.UpsertArchitectureDoc(...)` succeeds and before the chunking work:

```go
if _, err := versioning.SnapshotArchitectureDoc(ctx, qtx, doc.ID, doc.Content, userID, ""); err != nil {
    s.logger.Error("failed to snapshot architecture doc", "error", err)
    s.errorResponse(w, http.StatusInternalServerError, "Failed to save document")
    return
}
```

Add the import: `"github.com/solo-io/customer360/internal/versioning"`.

**Step 2: Build**

Run: `go build ./...`
Expected: clean build.

**Step 3: Manual integration check**

(No automated test — existing handler isn't unit-tested. Verified end-to-end in Task 19.)

**Step 4: Commit**

```bash
git add internal/api/architecture_handlers.go
git commit -m "feat(versioning): snapshot architecture doc on every save"
```

---

### Task 9: Wrap environment mutations in transactions and snapshot them

**Files:**
- Modify: `internal/api/environment_handlers.go` — `handleCreateEnvironment`, `handleUpdateEnvironment`, `handleDeleteEnvironment`, `handleCreateProduct`, `handleUpdateProduct`, `handleDeleteProduct`, `handleCreateCluster`, `handleUpdateCluster`, `handleDeleteCluster` (10 handlers total).
- Modify: `internal/api/environment_handlers_test.go` — add `WithTxBeginner(mockBeginner)` to test setups, since the handlers now begin transactions.

**Step 1: Add a mock TxBeginner shared across api tests**

Create `internal/api/tx_mock_test.go`:

```go
package api

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// mockTx wraps a querier and treats Commit/Rollback as no-ops so handler tests
// that need transactions can use the existing mock querier pattern.
type mockTx struct {
	pgx.Tx
}

func (m *mockTx) Commit(ctx context.Context) error   { return nil }
func (m *mockTx) Rollback(ctx context.Context) error { return nil }

type mockTxBeginner struct{}

func (m *mockTxBeginner) Begin(ctx context.Context) (pgx.Tx, error) {
	return &mockTx{}, nil
}
```

**Step 2: Refactor `handleCreateEnvironment` to use a transaction**

Replace the direct `s.queries.CreateEnvironment(...)` call with:

```go
tx, err := s.txBeginner.Begin(ctx)
if err != nil {
    s.errorResponse(w, http.StatusInternalServerError, "Internal server error")
    return
}
defer tx.Rollback(ctx)
qtx := db.New(tx)

env, err := qtx.CreateEnvironment(ctx, db.CreateEnvironmentParams{...})
if err != nil { ... }

if _, err := versioning.SnapshotEnvironment(ctx, qtx, env.ID, userID, "Created"); err != nil {
    s.logger.Error("failed to snapshot environment", "error", err)
    s.errorResponse(w, http.StatusInternalServerError, "Failed to create environment")
    return
}

if err := tx.Commit(ctx); err != nil { ... }
```

**Problem to confront:** with this approach, the existing `TestEnvironmentCreateSuccess` test passes `nil` for the pool. It'll need `WithTxBeginner(&mockTxBeginner{})`. But the mock tx wraps `nil` for `pgx.Tx`, so `db.New(tx)` will get a nil interface — and the existing mock querier won't be called because `db.New(tx)` creates a NEW querier wrapping the tx.

The cleanest fix: have `mockTx` *be* a `db.DBTX` that routes calls through the existing mockQuerier. Or: refactor handlers to accept a `db.Querier` factory.

**Simpler approach:** introduce a `queriesFor(tx)` method on Server:

```go
func (s *Server) queriesFor(tx pgx.Tx) db.Querier {
    return db.New(tx)
}
```

Override in tests via a ServerOption `WithQueriesFactory(func(pgx.Tx) db.Querier)`. Default returns `db.New(tx)`. Tests return the existing `mock` regardless of tx.

Add to `internal/api/server.go`:

```go
type Server struct {
    ...
    queriesFor func(pgx.Tx) db.Querier
}

func NewServer(...) *Server {
    s := &Server{
        ...
        queriesFor: func(tx pgx.Tx) db.Querier { return db.New(tx) },
    }
    ...
}

func WithQueriesFactory(f func(pgx.Tx) db.Querier) ServerOption {
    return func(s *Server) { s.queriesFor = f }
}
```

In `handleCreateEnvironment`, use `qtx := s.queriesFor(tx)` instead of `db.New(tx)`.

In tests:

```go
server := NewServer(nil, slog.Default(),
    WithQueries(mock),
    WithTxBeginner(&mockTxBeginner{}),
    WithQueriesFactory(func(pgx.Tx) db.Querier { return mock }),
)
```

**Step 3: Apply the same pattern to all 10 handlers**

For Update / Delete handlers, the snapshot must happen *after* the mutation succeeds and inside the same transaction. For `handleDeleteEnvironment`, snapshotting *after* DELETE is impossible (env is gone). For deletes, take a final snapshot *before* the DELETE, with `description = "Deleted"`. This preserves the last state and the audit trail of "who deleted it, when." (The CASCADE on the version table means the snapshot rows are deleted along with the parent — accepted as out-of-scope per the design doc.)

For Product / Cluster CUD handlers: load the environment ID from the affected row first (using existing `GetProductCompanyID`-style query, or add `GetEnvironmentIDForProduct` / `GetEnvironmentIDForCluster` if not present), then snapshot the *whole environment* after mutation. This matches the "whole-environment scope" decision.

If those `GetEnvironmentIDFor*` queries don't exist, add them to `db/queries/environments.sql` and re-run `make sqlc` as part of this task.

**Step 4: Update existing tests**

Add `WithTxBeginner` and `WithQueriesFactory` to every `NewServer` call in `internal/api/environment_handlers_test.go`. Add the new mock methods (`LockEnvironmentForSnapshot`, `GetEnvironment`, `ListProductsByEnvironment`, `ListClustersByEnvironment`, `CreateEnvironmentVersion`, and any new `GetEnvironmentIDFor*` queries) to `mockEnvironmentQuerier` returning safe defaults so the snapshot calls succeed.

**Step 5: Build and test**

Run: `go build ./... && go test ./internal/api/... -run TestEnvironment`
Expected: all pass.

**Step 6: Add a snapshot-was-called test**

Add `TestEnvironmentCreateSnapshotsVersion`:

```go
func TestEnvironmentCreateSnapshotsVersion(t *testing.T) {
    var versionCreated bool
    mock := &mockEnvironmentQuerier{
        // ... existing fns ...
        CreateEnvironmentVersionFn: func(ctx context.Context, arg db.CreateEnvironmentVersionParams) (db.AccountEnvironmentVersion, error) {
            versionCreated = true
            return db.AccountEnvironmentVersion{VersionNumber: 1}, nil
        },
    }
    // ... run create ...
    if !versionCreated {
        t.Fatal("expected CreateEnvironmentVersion to be called")
    }
}
```

Add similar one-shot tests for one mutation in each of: Product create, Cluster create, Environment delete (verify the pre-delete snapshot fires).

**Step 7: Commit**

```bash
git add internal/api/server.go internal/api/environment_handlers.go internal/api/environment_handlers_test.go internal/api/tx_mock_test.go db/queries/environments.sql internal/db/
git commit -m "feat(versioning): snapshot environments on every mutation"
```

---

## Phase 4 — Read & Revert API

### Task 10: Architecture doc version list & preview endpoints

**Files:**
- Create: `internal/api/architecture_versions_handlers.go`
- Create: `internal/api/architecture_versions_handlers_test.go`
- Modify: `internal/api/server.go:669` (route registration)

**Step 1: Write failing tests**

Cover: list returns rows in DESC order with user names; get-by-version returns content; get-by-nonexistent-version returns 404; invalid version number returns 400.

(Use the existing `mockArchitectureQuerier`-style pattern. Mock the `ListArchitectureDocVersions`, `GetArchitectureDocVersion`, and `GetArchitectureDocIDByCompany` methods.)

**Step 2: Run tests to verify they fail**

Run: `go test ./internal/api/... -run TestArchitectureVersions`
Expected: FAIL — handlers undefined.

**Step 3: Implement handlers**

Two handlers:

- `handleListArchitectureDocVersions(w, r)` — `GET /api/companies/{id}/architecture-doc/versions`
  - Look up the doc ID via `GetArchitectureDocIDByCompany` (404 if not found)
  - Call `ListArchitectureDocVersions`
  - Return `[]ArchitectureDocVersionSummary{ VersionNumber, CreatedAt, CreatedBy{ID, Name}, Description }`

- `handleGetArchitectureDocVersion(w, r)` — `GET /api/companies/{id}/architecture-doc/versions/{v}`
  - Parse version number (400 on non-integer)
  - Call `GetArchitectureDocVersion`
  - Return `ArchitectureDocVersionDetail{ ...summary fields..., Content }`

**Step 4: Register routes**

In `server.go` around line 669 (next to existing architecture-doc routes):

```go
s.mux.HandleFunc("GET /api/companies/{id}/architecture-doc/versions", s.handleListArchitectureDocVersions)
s.mux.HandleFunc("GET /api/companies/{id}/architecture-doc/versions/{v}", s.handleGetArchitectureDocVersion)
```

**Step 5: Run tests to verify they pass**

Run: `go test ./internal/api/... -run TestArchitectureVersions -v`
Expected: PASS.

**Step 6: Commit**

```bash
git add internal/api/architecture_versions_handlers.go internal/api/architecture_versions_handlers_test.go internal/api/server.go
git commit -m "feat(versioning): add architecture doc version list & preview endpoints"
```

---

### Task 11: Architecture doc revert endpoint

**Files:**
- Modify: `internal/api/architecture_versions_handlers.go` — add `handleRevertArchitectureDocVersion`
- Modify: `internal/api/architecture_versions_handlers_test.go` — add tests
- Modify: `internal/api/server.go` — register route

**Step 1: Write failing test**

Cover: revert to v3 of a doc with v1..v7 → upserts content to v3's content, creates v8 with `description = "Reverted to v3"`, returns the new version.

**Step 2: Run test to verify it fails**

Expected: FAIL — handler undefined.

**Step 3: Implement handler**

`POST /api/companies/{id}/architecture-doc/versions/{v}/revert`:

1. Look up doc ID for company (404 if not found).
2. Load target version (`GetArchitectureDocVersion`); 404 if not found.
3. Open transaction.
4. `UpsertArchitectureDoc` with `content = target.Content`, `updated_by_user_id = currentUser`.
5. `SnapshotArchitectureDoc(ctx, qtx, docID, target.Content, userID, fmt.Sprintf("Reverted to v%d", target.VersionNumber))`.
6. Re-chunk the content (call the existing chunk path — reuse the logic from `handleUpdateArchitectureDoc`; extract a private `s.reindexArchitectureDoc(qtx, companyID, content)` helper if it isn't already).
7. Commit; return the new version.

**Step 4: Register route**

```go
s.mux.HandleFunc("POST /api/companies/{id}/architecture-doc/versions/{v}/revert", s.handleRevertArchitectureDocVersion)
```

**Step 5: Run tests to verify they pass**

Expected: PASS.

**Step 6: Commit**

```bash
git add internal/api/architecture_versions_handlers.go internal/api/architecture_versions_handlers_test.go internal/api/server.go
git commit -m "feat(versioning): add architecture doc revert endpoint"
```

---

### Task 12: Environment version list & preview endpoints

**Files:**
- Create: `internal/api/environment_versions_handlers.go`
- Create: `internal/api/environment_versions_handlers_test.go`
- Modify: `internal/api/server.go` (route registration alongside environment routes, ~line 871)

**Step 1: Write failing tests**

Same shape as Task 10 but for environments.

**Step 2 - 6: Same shape as Task 10.**

Routes:

```go
s.mux.HandleFunc("GET /api/environments/{id}/versions", s.handleListEnvironmentVersions)
s.mux.HandleFunc("GET /api/environments/{id}/versions/{v}", s.handleGetEnvironmentVersion)
```

The preview endpoint returns the JSONB snapshot deserialized into the public `EnvironmentVersionDetail{ Environment EnvironmentResponse, Products []EnvironmentProductResponse, Clusters []EnvironmentClusterResponse }` shape — match the live endpoint shapes so the frontend can reuse the same renderer.

**Step 7: Commit**

```bash
git add internal/api/environment_versions_handlers.go internal/api/environment_versions_handlers_test.go internal/api/server.go
git commit -m "feat(versioning): add environment version list & preview endpoints"
```

---

### Task 13: Environment revert endpoint

**Files:**
- Modify: `internal/api/environment_versions_handlers.go` — add `handleRevertEnvironmentVersion`
- Modify: `internal/api/environment_versions_handlers_test.go`
- Modify: `internal/api/server.go`

**Step 1: Write failing test**

Cover: revert restores env fields, replaces products list exactly, replaces clusters list exactly, creates a new version with `description = "Reverted to v{n}"`.

**Step 2: Run test, verify fail.**

**Step 3: Implement handler**

`POST /api/environments/{id}/versions/{v}/revert`:

1. Load target version.
2. Parse snapshot via `versioning.ParseEnvironmentSnapshot`.
3. Open transaction.
4. Update env fields from `snapshot.Environment` (call existing UpdateEnvironment with all fields from snapshot, passing `updated_by_user_id = currentUser`).
5. Delete all products for env, insert from snapshot.
6. Delete all clusters for env, insert from snapshot.
7. `versioning.SnapshotEnvironment(ctx, qtx, envID, userID, fmt.Sprintf("Reverted to v%d", target.VersionNumber))`.
8. Commit. Return the new version.

Add the deleting-all queries (`DeleteProductsByEnvironment :exec`, `DeleteClustersByEnvironment :exec`) to `db/queries/environments.sql` and run `make sqlc`.

**Step 4: Register route**

```go
s.mux.HandleFunc("POST /api/environments/{id}/versions/{v}/revert", s.handleRevertEnvironmentVersion)
```

**Step 5: Tests pass.**

**Step 6: Commit**

```bash
git add internal/api/environment_versions_handlers.go internal/api/environment_versions_handlers_test.go internal/api/server.go db/queries/environments.sql internal/db/
git commit -m "feat(versioning): add environment revert endpoint"
```

---

## Phase 5 — Frontend

### Task 14: TypeScript types & API client methods

**Files:**
- Modify: `web/src/api/types.ts`
- Modify: `web/src/api/client.ts`

**Step 1: Add types**

In `web/src/api/types.ts`:

```typescript
export interface VersionSummary {
  versionNumber: number;
  createdAt: string;
  createdBy?: { id: string; name: string };
  description?: string;
}

export interface ArchitectureDocVersionDetail extends VersionSummary {
  content: string;
}

export interface EnvironmentVersionDetail extends VersionSummary {
  environment: EnvironmentResponse;       // existing type
  products: EnvironmentProductResponse[]; // existing type
  clusters: EnvironmentClusterResponse[]; // existing type
}
```

**Step 2: Add client methods**

In `web/src/api/client.ts`:

```typescript
async listArchitectureDocVersions(companyId: string): Promise<VersionSummary[]> { ... }
async getArchitectureDocVersion(companyId: string, v: number): Promise<ArchitectureDocVersionDetail> { ... }
async revertArchitectureDocVersion(companyId: string, v: number): Promise<VersionSummary> { ... }

async listEnvironmentVersions(envId: string): Promise<VersionSummary[]> { ... }
async getEnvironmentVersion(envId: string, v: number): Promise<EnvironmentVersionDetail> { ... }
async revertEnvironmentVersion(envId: string, v: number): Promise<VersionSummary> { ... }
```

**Step 3: Verify build**

Run: `cd web && npm run build`
Expected: clean build.

**Step 4: Commit**

```bash
git add web/src/api/types.ts web/src/api/client.ts
git commit -m "feat(versioning): add frontend types and client methods"
```

---

### Task 15: Generic VersionHistoryPanel component

**Files:**
- Create: `web/src/components/account/VersionHistoryPanel.tsx`

A generic Radix `Sheet`-based panel that takes:
- `open: boolean`, `onOpenChange: (open: boolean) => void`
- `listQueryKey: QueryKey`, `listQueryFn: () => Promise<VersionSummary[]>`
- `previewQueryKey: (v: number) => QueryKey`, `previewQueryFn: (v: number) => Promise<T>`
- `renderPreview: (detail: T) => ReactNode`
- `onRevert: (v: number) => Promise<void>`

Modes: list (default) ↔ preview (when a row is clicked). Preview mode has "Back" and "Revert to this version" buttons. Revert opens an AlertDialog for confirmation, then awaits `onRevert`, closes the sheet, and lets the parent invalidate live queries.

**Step 1: Implement and verify it compiles in isolation.**

Run: `cd web && npm run build`
Expected: clean build.

**Step 2: Commit**

```bash
git add web/src/components/account/VersionHistoryPanel.tsx
git commit -m "feat(versioning): add generic VersionHistoryPanel component"
```

---

### Task 16: Wire VersionHistoryPanel into architecture doc editor

**Files:**
- Modify: the existing architecture doc editor component (find via `grep -rn "architecture-doc" web/src/` and `grep -rn "ArchitectureDoc" web/src/components/`)

**Step 1: Identify the editor file**

Run: `grep -rn "ArchitectureDoc\|architecture-doc" web/src/components/ web/src/pages/`

**Step 2: Add a History button**

- Add a `<Button variant="outline">` with a History icon (lucide-react) next to the Save button.
- State: `const [historyOpen, setHistoryOpen] = useState(false)`.
- Render `<VersionHistoryPanel ... />` with:
  - `listQueryKey: ["architecture", companyId, "versions"]`
  - `previewRenderer`: render the markdown content read-only with the same markdown renderer the editor uses (extract if necessary).
  - `onRevert: async (v) => { await api.revertArchitectureDocVersion(companyId, v); queryClient.invalidateQueries({ queryKey: ["architecture", companyId] }); queryClient.invalidateQueries({ queryKey: ["architecture", companyId, "versions"] }); }`

**Step 3: Manual browser verification**

Start dev environment per CLAUDE.md:
```bash
make dev &
cd web && npm run dev
```

In the browser:
1. Open an account with an architecture doc.
2. Make an edit, save.
3. Click History → see two versions.
4. Click v1 → see old content preview.
5. Click "Revert to this version" → confirm → see content reverted and a new v3 appear in history.

**Step 4: Commit**

```bash
git add web/src/components/account/<editor-file>.tsx
git commit -m "feat(versioning): wire history panel into architecture doc editor"
```

---

### Task 17: Wire VersionHistoryPanel into environment editor

**Files:**
- Modify: the existing environment card/editor component (find via `grep -rn "Environment" web/src/components/account/`)

**Step 1: Identify the editor file(s)**

Run: `grep -rln "EnvironmentResponse\|environment" web/src/components/account/`

**Step 2: Extract a read-only EnvironmentView**

If the existing environment renderer doesn't already separate view from edit, extract a `<EnvironmentView env={...} products={...} clusters={...} />` so it can be reused for preview.

**Step 3: Add a History button**

Same pattern as Task 16 but for environments. Invalidate `["environment", envId]` and `["environment", envId, "versions"]` after revert.

**Step 4: Manual browser verification**

1. Edit an environment field, save.
2. Add a product. Save.
3. Open History → three versions (create, edit, add-product).
4. Preview v1 → see original.
5. Revert to v1 → product is removed, env field reverted, v4 appears.

**Step 5: Commit**

```bash
git add web/src/components/account/<editor-file(s)>.tsx
git commit -m "feat(versioning): wire history panel into environment editor"
```

---

## Phase 6 — Final verification

### Task 18: End-to-end manual verification & cleanup

**Step 1: Run full test suite**

Run: `go test ./...`
Expected: all pass.

Run: `cd web && npm run build && npm run lint`
Expected: clean.

**Step 2: Manual scenarios**

For each entity (architecture doc, environment):

- [ ] Create entity → confirm v1 exists in history.
- [ ] Edit → confirm v2 exists with the editing user's name.
- [ ] Preview v1 → content matches original.
- [ ] Revert to v1 → confirm new v3 exists with `description = "Reverted to v1"` and live state matches v1.
- [ ] Revert again to v2 → live state == v2 content, v4 appears.

Environment-specific:

- [ ] Add a product, save → v2 contains the product.
- [ ] Delete the product, save → v3 has no product.
- [ ] Revert to v2 → product reappears.
- [ ] Modify a cluster → versioned.
- [ ] Delete the environment → no UI assertion needed (cascade deletes versions; consider whether tombstones are wanted as follow-up work).

**Step 3: Verify no regressions**

In the browser, walk through the unrelated golden paths: list accounts, open an account, edit a goal, send a Slack interaction. Confirm nothing else broke.

**Step 4: Final commit (if any cleanup)**

```bash
git status
git diff
# commit any final touch-ups
```

**Step 5: Hand off**

Use `superpowers:finishing-a-development-branch` to decide PR vs. merge.

---

## Out of scope (per design doc)

- Field-by-field diff view.
- Retention / pruning policies.
- Branching or named tags on versions.
- Restoring deleted environments from version rows (CASCADE deletes them).
- Versioning the chunked search index (only the source content is versioned; chunks are re-derived on revert).
