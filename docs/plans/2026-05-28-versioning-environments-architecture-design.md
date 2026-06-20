# Versioning for Environments & Architecture Docs — Design

**Date:** 2026-05-28
**Status:** Design approved, ready for implementation planning
**Author:** William Krause (with Claude)

## Goal

Add version history with revert capability to two entities:

1. **`architecture_docs`** — one markdown document per company.
2. **`account_environments`** — structured environment records, including nested `environment_products` and `environment_clusters`.

CSMs should be able to browse prior versions, preview them, and restore the entity to a previous state.

## Decisions

| Decision | Choice | Why |
| --- | --- | --- |
| Versioning trigger | **Auto-snapshot on every save** | Simplest model; never loses intermediate state. Volume is low (CSMs aren't editing all day). |
| Environment scope | **Whole-environment snapshot** (env + products + clusters as one bundle) | Matches user mental model — "this environment as it was on May 1." |
| Revert semantics | **New version copying old content** (linear history) | Matches git/Google Docs/Confluence. Revert is itself a save, so the data model has one operation. Easy to undo a mistaken revert. |
| Retention | **Keep forever** | Storage is cheap; pruning adds complexity for a problem that doesn't exist yet. |
| Diff view | **Preview-on-click only** (no field-by-field diff) | Cheap to build, sufficient for "show me what it looked like then." |
| Permissions | **Same as edit permissions** | Whoever can edit can revert. Matches existing CSM-edits-everything model. |

## Data Model

Two new tables. The snapshot lives as JSONB for environments so we don't need shadow tables for every column change.

```sql
-- Architecture doc versions
CREATE TABLE architecture_doc_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    architecture_doc_id UUID NOT NULL REFERENCES architecture_docs(id) ON DELETE CASCADE,
    version_number INT NOT NULL,
    content TEXT NOT NULL,
    description TEXT,                       -- optional note, used for revert annotations
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by_user_id UUID REFERENCES users(id),
    UNIQUE (architecture_doc_id, version_number)
);
CREATE INDEX idx_arch_doc_versions_doc
    ON architecture_doc_versions(architecture_doc_id, version_number DESC);

-- Environment versions (whole bundle as JSONB)
CREATE TABLE account_environment_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id UUID NOT NULL REFERENCES account_environments(id) ON DELETE CASCADE,
    version_number INT NOT NULL,
    snapshot JSONB NOT NULL,                -- { environment: {...}, products: [...], clusters: [...] }
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by_user_id UUID REFERENCES users(id),
    UNIQUE (environment_id, version_number)
);
CREATE INDEX idx_env_versions_env
    ON account_environment_versions(environment_id, version_number DESC);
```

Key choices:

- **`version_number` is per-entity** (1, 2, 3… per doc or per env), not global. More natural for display.
- **JSONB snapshot for environments** — captures env row + products + clusters as one immutable blob. Schema evolution doesn't break old versions.
- **`ON DELETE CASCADE`** — if the parent entity is deleted, its versions go with it.
- **No `is_current` flag** — the live row in the original table *is* the current state. Versions are pure history.

## Write Path

Application-layer snapshotting (not Postgres triggers). A small helper per entity, called inside the same transaction as the mutation.

```go
// internal/versioning/environment.go
func SnapshotEnvironment(ctx context.Context, tx pgx.Tx, envID, userID uuid.UUID, description string) error {
    // 1. Load env + products + clusters with SELECT ... FOR UPDATE on the env row
    // 2. Build snapshot JSON
    // 3. Next version_number = COALESCE(MAX(version_number), 0) + 1
    // 4. INSERT INTO account_environment_versions ...
}

// internal/versioning/architecture.go — same shape, content as TEXT
```

Every handler that mutates the entity calls the helper **after** the mutation, inside the same transaction. Forgetting a call shows up as a missing version row in the integration test for that handler.

Triggers were considered but rejected: hard to attribute the user without session vars, and any bulk sync touching rows would spam the version table.

**Concurrency.** `version_number` calculation has a race if two writers commit simultaneously. The helper takes `SELECT ... FOR UPDATE` on the parent row to serialize snapshots for the same entity. The `UNIQUE (entity_id, version_number)` constraint is the backstop.

## Read & Revert API

Four endpoints per entity, same shape for both:

```
GET    /api/companies/:id/architecture/versions           # list (metadata only)
GET    /api/companies/:id/architecture/versions/:v        # preview one version
POST   /api/companies/:id/architecture/versions/:v/revert # revert, returns new version

GET    /api/environments/:id/versions
GET    /api/environments/:id/versions/:v
POST   /api/environments/:id/versions/:v/revert
```

**List** — returns `version_number`, `created_at`, `created_by_user_id`, joined user name, and `description`. No content payloads. Ordered DESC by `version_number`. Cap at 200 per response; revisit if any entity ever exceeds that.

**Preview** — full snapshot. For environments, the JSONB blob is returned as-is — the frontend renders it the same way it renders live state.

**Revert** — in one transaction:

1. Load snapshot for the target version.
2. Architecture docs: `UPDATE architecture_docs SET content = $snapshot.content, updated_by_user_id = $userID`.
3. Environments: replace child rows (`DELETE products WHERE env_id = ...; INSERT ...`; same for clusters), update parent fields from snapshot.
4. Call the snapshot helper — this becomes the next `version_number`, attributed to the reverting user, with `description = "Reverted to v{n}"`.
5. Return the new version.

## Frontend UX

Same pattern for both entities: a **History** button on the editor opens a side panel (Radix Sheet). No new routes.

- **List view in panel** — `v12 — Alice — May 28, 2:14 PM`, optional description shown italic.
- **Click a row** → preview the content read-only in the same panel.
- **Buttons** — "Back to list" and "Revert to this version".
- **Revert confirms via AlertDialog** — "This will create a new version matching v7. Continue?" → calls revert endpoint → invalidates live + versions queries → closes sheet.

**TanStack Query keys:**

```
["architecture", companyId, "versions"]
["architecture", companyId, "versions", versionNumber]
["environment", envId, "versions"]
["environment", envId, "versions", versionNumber]
```

After revert, invalidate the entity's live query *and* its versions list.

**Empty state** — entity with only v1: "No prior versions" (current state == v1, nothing to revert to).

For environments, extract a read-only `<EnvironmentView>` if the existing editor doesn't already separate view from edit.

## Testing

Per project convention (`feedback_testing.md`): integration tests against a real Postgres, no mocks.

**Go tests:**

1. **Snapshot helper** — table-driven:
   - Snapshotting an environment captures env + products + clusters.
   - `version_number` increments correctly.
   - Concurrent writes produce distinct, sequential version numbers.
2. **Handler integration tests** — per mutation endpoint, assert a version row appears with the right user and incremented `version_number`. Missing snapshot calls fail their handler's test.
3. **Revert endpoint:**
   - Revert v3 of a doc with v1..v7 → assert v8 exists matching v3, live row matches v3.
   - Reverting an environment restores products and clusters exactly, including ones deleted between v3 and v7.
   - Reverting twice in a row produces two more versions.
4. **Cascade** — deleting an environment removes its version rows.

**Frontend tests** — one Vitest test per new component (history panel rendering, revert confirmation). Manual browser verification for the rest per CLAUDE.md.

**Manual verification checklist:**

- Edit a doc, refresh, open history → two versions.
- Revert → new version appears, live content matches old.
- Same for environment, including adding/removing a product between versions.

## Files to Add / Modify

**New:**

- `db/migrations/###_create_architecture_doc_versions.{up,down}.sql`
- `db/migrations/###_create_account_environment_versions.{up,down}.sql`
- `db/queries/architecture_doc_versions.sql`
- `db/queries/account_environment_versions.sql`
- `internal/versioning/architecture.go`
- `internal/versioning/environment.go`
- `internal/versioning/*_test.go`
- `internal/api/architecture_versions_handlers.go`
- `internal/api/environment_versions_handlers.go`
- `web/src/components/account/VersionHistoryPanel.tsx` (shared, generic over entity)
- `web/src/api/types.ts` (add version types)
- `web/src/api/client.ts` (add version endpoints)

**Modify:**

- Existing architecture doc handlers — call `SnapshotArchitectureDoc` inside the update transaction.
- Existing environment / product / cluster handlers — call `SnapshotEnvironment` inside each mutation transaction.
- `internal/api/server.go` — register version routes.
- Architecture doc and environment editor components — add the History button.

## Out of Scope

- Field-by-field diff view (preview-on-click only).
- Pruning / retention policies (keep forever).
- Branching or named tags on versions.
- Cross-entity diffing.
- Restoring a deleted environment from its version rows (CASCADE deletes them).
