# Customer360 → Multi-Tenant SaaS Core + Open-Source UI: Technical Productization Plan

*Synthesis of 7 codebase-analysis workstreams + verified market findings, hardened against three adversarial review passes (effort-realism, multi-tenancy-correctness, reuse-vs-sequencing). All counts re-verified against the working tree at `/Users/wkrause/development/customer360` (HEAD `97dc5cb`). Where a critique corrected the draft, the correction is adopted and noted inline.*

---

## Executive Summary

**Bottom line: ~15–22 calendar months to a multi-tenant SaaS MVP + OSS-UI launch, totaling ~140–205 engineer-weeks** for a team of **3–4 senior engineers running 2–3 parallel workstreams**. *This reflects the inclusion of bidirectional Salesforce write-back in v1 scope (Decision 1, 2026-06-20). The RLS-only baseline is 125–185 ew (~14–20 mo), but a SaaS RevOps product requires write-back.* The adversarial review demonstrated the draft was optimistic by ~1.3–1.6x for three structural reasons, all of which were re-verified and accepted:

1. **The connection-scoping retrofit is not one site — it is 41.** The draft framed the blocker as the single shared `db.New(pool)` at `internal/api/server.go:361`. Re-verification: there are **41 `db.New(...)` construction sites** (14 in `cmd/cli`, 6 in `cmd/ai-worker`, 5 in `internal/ai`, 3 each in `internal/sync` and `internal/api`, plus `internal/mcp`, `internal/gong`, `internal/docs`, `internal/interactions`, `cmd/sync`, `cmd/api`) and **32 `WithinTx`/`Begin` tx sites**, each of which must set or re-apply the tenant session variable or it becomes a **fail-open** hole. The API server is the *easiest* of these — the workers, CLI, and MCP have ad-hoc construction with no factory to hook.

2. **The leak-test "suite" is actually a test *platform* that does not exist.** Re-verification: only **1 test file in the entire tree touches a real database** (`internal/agent/integration_test.go`); **31 test files construct mock `Querier`s**, out of **182 total test files**. Mock-based tests are *structurally blind to RLS* — RLS exists only in live Postgres, so every mock test passes whether or not isolation works. The program must first build DB-backed integration infrastructure (ephemeral Postgres+pgvector, the owner/app role split, two-tenant fixtures, CI service container) before a single leak test is meaningful. This is "build a test platform," not "write tests."

3. **Connector scope and the control plane are larger than the read-only/greenfield framing implied,** and the plan now carries explicit contingency.

**The codebase remains fundamentally fit for this fork — the verdict is retrofit, not rewrite.** The founder owns the IP and the bones are good: `companies` is a clean tenant-owning root (13 tables carry `company_id` directly, ~22 more FK-chain to it), the JWT already carries a `tenant_id` claim (`internal/auth/jwt.go:31`), the binary topology already maps to the desired 5 services, two of three de-clouding seams are already clean interfaces (`zendesk.AttachmentUploader`, `ai.LLMClient`), and a strong extensibility substrate (`custom_fields jsonb` + GIN + `build_custom_fields()`) exists. Row-Level Security is decisively the right call: hand-filtering **793 generated sqlc funcs + 193 raw-SQL paths** (re-verified — the analysts' 193 was correct; the draft's "175" was wrong and is retracted) is infeasible, and RLS makes tenant filtering implicit so the query layer is overwhelmingly reused as-is *for correctness*. **But "reuse-as-is" is true for code and false for verification:** proving ~970 paths leak-free on a from-scratch test harness is the buried iceberg, and the estimate now reflects it.

**Three things dominate the cost:**

1. **The RLS retrofit + the 41-site connection-scoping change + the leak-test platform** (~28–43 ew on the critical path, including contingency). The app today connects as the table-*owning* `customer360` role (`internal/config/config.go:122`), which **silently bypasses RLS** — the #1 operational risk. The fix is non-negotiable: a dedicated non-owner / non-`BYPASSRLS` / non-superuser app role + `FORCE ROW LEVEL SECURITY` + a cross-tenant-leak suite that *proves* the owner role would leak while the app role does not.

2. **The out-of-process connector rewrite** (~26–48 ew depending on whether bidirectional Salesforce write-back is in v1 scope — a decision forced below, not deferred). All six sources run in-process, hold DB credentials, and resolve `company_id` themselves across **157 company-resolution references** (re-verified, larger than the draft's "46+") — a cross-tenant write-leak waiting to happen. The ashlarlabs `connector-slack` app is a complete working reference, which materially de-risks the *first* port but does not shrink the total.

3. **The greenfield control plane** (~15–22 ew with contingency). Provisioning, per-tenant credential vault, metering, and billing **do not exist** — `TENANT_ID` is one static ConfigMap value today.

**Strategic reconciliation — the MCP moat is gone; do not spend the budget defending it.** Gainsight shipped MCP across Gainsight CS + Staircase AI on Apr 2 2026 with query *and* write actions; protocol exposure is now table-stakes. The 59 MCP tools remain valuable *plumbing* but are not the wedge. The durable wedge is the intersection incumbents structurally cannot copy: **(a) quantitative interaction-data health scoring** that is genuinely raw-data-derived rather than a gut-feel field (lives in `internal/ai` + the sentiment reporting layer); **(b) the technical-CSM / dev-tools beachhead** the existing connector mix (Gong, Zendesk, GitHub-issues, Slack) already serves; **(c) openness/self-hostability**, delivered by the AGPL OSS UI + de-clouded core. The roadmap ships the **health-quality wedge on a multi-tenant-safe spine first**, treats MCP per-tenant scoping as a **hard gate before second-tenant onboarding** (corrected from the draft's "fast-follow" — see §3.5/R8), and uses the OSS UI as the openness flywheel rather than the product itself.

**The single most important sequencing constraint:** the RLS retrofit + cross-tenant-leak platform is a **hard predecessor** to exposing any public/versioned API to an external OSS UI and to onboarding any second tenant. Shipping a generated client or a second connector before row-filtering exists is a direct data-leak vector.

**Recommended license: AGPL-3.0 + enterprise carve-out** (Twenty precedent), with the OSS core shipped as a **real single-tenant backend running RLS-as-default-tenant** (not a separate build — see §3.2), so the Phase-2 RLS work directly benefits the OSS core and the data layer never forks.

---

## Consolidated effort range (reconciled, with contingency)

The draft summed seven workstreams to a 98–148 "raw sum," then *subtracted* an 8–13 ew RLS overlap to present ~90–135 as if dedup tightened the estimate. The effort-realism critique is correct that this is backwards: a never-done-before structural retrofit with a silent-failure footgun, on a 158K-LOC Go base with zero prior multi-tenant work and no DB test harness, carries high variance. **The headline now applies +35% contingency to the critical path (the RLS/runtime/test-harness work where the silent-bypass footgun makes rework likely) and +15% to the rest.** The deduplicated 90–135 is retained only as the *optimistic floor* — achievable only if the week-1 connection-scoping spike succeeds first try (it touches 41 sites) and a test harness can be reused (none exists).

| Workstream | Base (ew) | With contingency | Notes |
|---|---|---|---|
| **Phase -1** Week-0 hygiene gate (module rename, seed delete, CI grep gate) | 1–2 | 1–2 | New; pulled out of Phase 1 (see §3.8) |
| **Phase 0a** DB-backed integration test platform + role-split provisioning + CI | 3–5 | 4–7 | **Net-new; critical path.** Was hidden inside the draft's 4–6 ew Phase 0 |
| **Phase 0b** Walking-skeleton leak proof (companies + 1 leaf entity) | 3–5 | 4–7 | Critical path |
| 3.1a Data-model: schema, RLS DDL/policies, backfill, **25-table ungated-policy design pass**, index re-fronting | 8–13 | 10–17 | +policy-design pass (critique) |
| 3.1b Runtime: **41 db.New sites + 32 tx sites**, context propagation, api-key TenantID fix, per-tenant secrets | 17–25 | 23–34 | Up from draft's 12–18 (×~1.4, critique-justified) |
| 3.1c Multi-tenant background processing (job/cursor re-key, fair-claim, 4 goroutines, trigger scheduler) | 4–6 | 5–8 | Carved out of 3.1b (critique) |
| 3.3 Connectors out-of-process: read-only ingest, at-least-once, **SF write-back dropped from v1** | 22–32 | 26–38 | Low scope-of-record |
| 3.3-alt Connectors **with** transactional ingest + bidirectional SF push | 34–48 | 41–58 | Only if SF write-back is in v1 |
| 3.4 Solo-decoupling (incl. **synthetic seed generator as net-new build**) | 8–13 | 9–15 | +2–4 ew for generator (critique) |
| 3.5 AI pipeline productization (provider factory, per-tenant config, embedding strategy, **MCP per-tenant scoping as hard gate**) | 14–22 | 16–25 | |
| 3.2/3.6 OSS-UI ↔ core boundary (versioned facade, generated client, cross-origin auth) + **245-handler regression under app-role** | 14–22 | 16–25 | +3–5 ew regression line (critique) |
| 3.7 Packaging/de-clouding (data plane) | 9–13 | 10–15 | |
| 3.7 Control plane (greenfield) | 13–19 | 15–22 | |

**Reconciled total to MVP (SF write-back INCLUDED in v1, per §3.10 decisions): ~140–205 engineer-weeks → ~15–22 calendar months** for 3–4 engineers running 2–3 parallel streams. **Note: This includes the 3.3-alt connector scope (bidirectional SF push) at +12–20 ew over the read-only baseline.** The 90–135 ew optimistic floor stands only under the stated best-case assumptions (SF write-back dropped, which is NO LONGER the plan).

---

## 3.1 Multi-Tenancy Architecture

### 3.1.1 Isolation model (decided: shared-schema RLS on a session variable)

The decided architecture — shared-schema Postgres RLS keyed on `current_setting('app.current_tenant')`, set per pooled-connection checkout from the JWT tenant claim, enforced via a dedicated non-owner app role — is **sound and directly supported by the existing data model**, and matches verified market precedent (RLS session-var, not role-per-tenant; single-node Postgres+RLS as the MVP path; Citus only at scale-out).

**Why RLS over app-layer filtering, grounded in the code:** 793 generated sqlc query funcs + **193 raw `.Query/.QueryRow/.Exec` call sites** outside generated code (re-verified). App-layer filtering would require editing every one of ~970 paths and would silently leak on the first one missed. RLS is the safety net precisely *because* the raw-SQL paths cannot be protected by `make sqlc`.

**Tenant boundary (close in week 1):** one tenant manages a *portfolio* of accounts, so **`tenant` sits ABOVE `companies`** and `companies` gets its own `tenant_id`. Most leaf tables inherit isolation through the existing `company_id → companies` FK chain.

**Tenant identity-type mismatch — resolve in week 1 (critique-added, verified).** Migration 022 added `users.tenant_id` as **TEXT NOT NULL DEFAULT 'solo-io'** ("Matches customer_id in field_mappings"), and the JWT `TenantID` claim is a **string** (`jwt.go:31`). The draft proposed a `uuid`-PK `tenants` table and a uuid session var without reconciling: (a) string tenant key vs uuid PK, (b) what `current_setting('app.current_tenant')` is cast to in every policy, (c) the `field_mappings.customer_id` linkage that *also* encodes tenant. A type mismatch means policies comparing `tenant_id` (text) to a uuid session var either error or silently never match (fail-closed-but-everything-broken). **Decision: pick ONE canonical key type and thread it through JWT claim, session var, `tenants` PK, and every `tenant_id` column.** Recommend `uuid` PK with a `slug` for human use; migrate the existing TEXT `tenant_id` + `field_mappings.customer_id` onto it in the same backfill migration. Specify the exact policy cast — `current_setting('app.current_tenant', true)::uuid` (the `missing_ok=true` form) — and test that empty/unset returns **no rows** rather than erroring the whole request.

### 3.1.2 The table-owner / BYPASSRLS / superuser footgun + the trigger second instance (THE critical risk)

**Verified:** the app connects as `customer360` (`internal/config/config.go:122` default DSN), the table-owning role. Table owners, `BYPASSRLS` roles, and superusers **bypass RLS unconditionally**, and `FORCE ROW LEVEL SECURITY` does *not* exempt a superuser. RLS policies will compile, smoke tests will pass, and **nothing will be enforced.**

**Second instance of the same footgun — trigger functions (critique-added, verified).** The baseline defines **47 triggers**; five of them fire `public.update_interactions_company_id()` (`db/migrations/001_baseline.up.sql:223`, attached at `:2477-2497` to `activity_logs`, `google_calendar_events`, `gmail_emails`, `gong_calls`, `zendesk_tickets`). Its body does **cross-row UPDATEs on `interactions` AND `interaction_chunks`** matched only by `source_record_id` — **no tenant predicate** (verified at lines 228–240). PL/pgSQL trigger bodies run with no `SECURITY INVOKER`/`DEFINER` qualifier (verified: 0 occurrences in baseline), so they execute in the invoking role's context — but the *risk* is that a connector-driven `UPDATE` causes a trigger to rewrite rows it matches across tenants, and `FORCE RLS` interaction with trigger DML is a known sharp edge. This belongs in R1's mitigation set and in the Phase 0 acceptance criteria, not as a fast-follow.

**Mandatory mitigations, all shipping together:**
- Dedicated login role that is **NOT** the table owner, **NOT** `BYPASSRLS`, **NOT** superuser; `GRANT` DML only.
- `ALTER TABLE … ENABLE ROW LEVEL SECURITY` **and** `… FORCE ROW LEVEL SECURITY` on every tenant-scoped table (~55 tables).
- **Audit every trigger that does DML on tenant-scoped tables** (the 5 `update_interactions_company_id` triggers especially); add a negative leak test proving a trigger-driven UPDATE cannot escape the tenant boundary.
- Migrations run as the **owner** role; app pods connect as the **app** role — a new role/grant split that does not exist today.
- **CI assertion** that the app role has `rolbypassrls = false` AND no *inherited* role transitively grants bypass/ownership (role inheritance can silently re-grant bypass).
- The seed loader (`internal/seed/loader.go`, runs in replica mode) and CI must NOT run as a bypass role for the leak tests, or tests falsely pass.

### 3.1.3 RLS rollout plan

1. Add a `tenants` table (canonical-type PK + slug) above `companies`; add `tenant_id` to `companies` + the **25 query-file-backed tables that have NO `company_id`** (re-verified count: `account_environment_versions, activity_types, api_keys, audit_logs, bulk_email_campaigns/settings, docs (doc_articles/doc_chunks), field_change_history, field_mappings, github_issue_comments, gmail_attachments, google_integrations, hermes_escalations, investigations, refresh_tokens, service_accounts, signal_acknowledgments, slack_webhooks, sync_cursors, task_comments, triggers, users, views, zendesk_attachments, zendesk_webhook_events`). **Each of these 25 needs an individual isolation-policy decision** (direct `tenant_id` column? FK-join through which parent? deliberately-shared global?) — this is per-table *design*, not mechanical regen, and is budgeted as the 3.1a policy-design pass.
2. Backfill **all** existing rows to a single `'solo-io'` tenant **in the same migration**, `NOT NULL` after backfill, with a **0-row-NULL CI assertion** on all 77 tables. **Sequence `FORCE RLS` to be enabled AFTER backfill** (or set `app.current_tenant` during the owner-run backfill), because `FORCE RLS` subjects the owner to its own policies and would otherwise block the cross-tenant backfill write (critique-added).
3. **INSERT isolation must not rely on a column default (critique-corrected).** A column `DEFAULT current_setting(...)` only applies when the column is *omitted*; an INSERT that supplies `tenant_id` explicitly (buggy/compromised connector, copied query, malicious caller) bypasses the default. **Use a `BEFORE INSERT` trigger that force-overwrites `tenant_id := current_setting('app.current_tenant')::<type>` unconditionally**, PLUS `WITH CHECK (tenant_id = current_setting('app.current_tenant')::<type>)` as defense in depth. Leak test: insert a *foreign* `tenant_id` under tenant-A's session var, assert the row lands as A (trigger overwrite) or is rejected — never persisted as the foreign value.
4. **Fail closed:** empty/unset `app.current_tenant` must match no rows (never wildcard), so the api-key path bug (below) and any missed background path fail safe.

### 3.1.4 The connection-scoping structural change (highest hidden cost — 41 sites, not 1)

**Verified:** `internal/api/server.go:361` builds one `db.New(pool)` consumed by **510 `s.queries.*` call sites** — but that is only the API server. There are **41 `db.New(...)` construction sites total** and **32 `WithinTx`/`Begin` tx sites**, each an independent un-scoped `Querier` that becomes a **fail-open** hole if not routed through a tenant-aware acquire path. The API server is the *best-instrumented* (it has a `queriesFor` factory near `server.go:365`); the workers, CLI, and MCP have ad-hoc `db.New(pool)` with no abstraction to hook. The draft's "make `s.queries` unreachable" mitigation covers only the API field and does nothing for the other 40.

Two candidate patterns — **week-1 spike on 5 representative handlers across at least the API + one worker + MCP** before committing:

- **(A) per-request `BEGIN; SET LOCAL app.current_tenant=…`** transaction-scoped Querier — leak-proof (`SET LOCAL` auto-clears on commit/rollback *and survives panics/cancellation*), adds a round-trip, must mirror the hand-written 1346-line / 325-method `internal/db/transaction.go` wrapper. **Preferred for the request path** precisely because it is leak-proof under panic/cancel.
- **(B) pgxpool `BeforeAcquire`** hook reading tenant off `ctx` — less invasive, but the SET (or a RESET-to-no-tenant) **must run in `BeforeAcquire`, never solely in `AfterRelease`** (critique-corrected): a connection that errors mid-query, is context-cancelled, or panics between acquire and SET can leave a stale `app.current_tenant` that the next acquirer inherits. Setting in `BeforeAcquire` guarantees every checkout starts from a known value regardless of how the prior holder exited.

**Mandatory:** adopt a single tenant-aware acquisition helper, make the shared `s.queries` unreachable, **and add a lint/CI rule forbidding raw `db.New(pool)` / `pgxpool.New` outside the helper.** Convert the **non-`WithConfig` pgxpool sites** (`cmd/api/main.go:64`, `cmd/ai-worker/main.go:46`, and 5 in `cmd/cli`) to `NewWithConfig` so the hook is installable (`internal/mcp/db.go:62` and `cmd/sync/main.go:90` already use the hookable path). Test: acquire → set A → simulate panic/cancel → re-acquire → assert tenant is empty/fails closed, not "A".

### 3.1.5 System actors (no JWT tenant) — the second-biggest gap, including ACTION execution

Non-request binaries (sync, ai-worker, cli, mcp) and background goroutines have **no JWT tenant** and must `SET app.current_tenant` per-account inside their loops (or run one-process-per-tenant). Specific landmines:

- **The trigger scheduler is a cross-tenant ACTION-execution leak, not a read leak (critique-added — the worst single vector, missed by the draft).** `ENABLE_TRIGGER_SCHEDULER` (single-replica, `server.go:436`) evaluates conditions **and fires actions (email sends, task creation, webhooks)** across the entire pool with no JWT and no tenant var. `internal/triggers/query_builder.go` builds raw `fmt`-interpolated SQL joining `companies c`/`interactions i` with no tenant predicate. A trigger owned by tenant A could match tenant B's companies and **dispatch automated emails against B's data.** Mitigation: run one evaluation loop per tenant (set `app.current_tenant` per tenant inside the loop) so both the `query_builder` SELECTs AND the action dispatch are RLS-scoped; audit every action type for tenant scoping of its *output*; until per-tenant scoping lands, the scheduler must **refuse to run in multi-tenant mode** (fail closed). Leak test: a tenant-A trigger never matches tenant-B companies and never dispatches an action against B.
- **Global job/cursor tables are a UNIQUE-constraint collision, not just a missing filter (critique-corrected, verified).** `sync_cursors` has `UNIQUE (object_name)` (`001_baseline.up.sql:1550`). Two tenants syncing `salesforce_account` don't just read each other's cursor — the second tenant's upsert **collides on the unique key** and errors or clobbers tenant A's high-water mark (silent data loss / re-sync storms). **RLS alone does NOT fix this — the constraint itself must become `UNIQUE(tenant_id, object_name)`** (same for `zendesk_sync_cursors`). Similarly the **AI worker claims ALL jobs globally** (`worker.go:141 GetPendingChunkJobs`; `interaction_job_processor.go:65`) via `FOR UPDATE SKIP LOCKED` with no tenant filter — it will lease another tenant's jobs to a worker running under no tenant context. `interaction_chunk_jobs`/`interaction_jobs` need a tenant column + a **fair per-tenant claim** (a GA requirement per R11 — converting a global SKIP-LOCKED queue to fair claim is a queueing redesign, not a column add).
- **4 API background goroutines** (indexer `server.go:423`, token refresher `:426`, bulk-email reconciler `:429`, trigger scheduler `:436`) iterate pool-wide; each needs per-tenant looping with the session var set.
- **MCP `ToolContext`** shares one `Querier` across all tools (`tools/types.go:23`); its `tokenVerifier` resolves *authorship*, not tenant — see §3.5/R8.

### 3.1.6 pgvector / ANN per-tenant strategy — and the SECOND global HNSW index

`interaction_chunks` carries `company_id` (good). **The draft addressed only this index and missed `doc_chunks` (critique-added, verified):** migration 002 `doc_chunks` has **neither `company_id` nor tenant**, has its **own `vector(1536)` + HNSW index** (`002_add_docs_tables.up.sql:43,52`), and feeds MCP/insights semantic search. It has *no FK chain to inherit isolation from* — it needs a `tenant_id` column AND a standalone RLS policy directly on it (the "inherit via `company_id` FK" strategy does not apply). **Decision (2026-06-20): `doc_chunks` is per-tenant, NOT a shared global KB.** Add `tenant_id` + RLS policy; MCP doc-search tool labels results as tenant-scoped; recall invariant applies to both `interaction_chunks` AND `doc_chunks`.

The ANN hazard for **both** indexes: a **single global HNSW index** means a query walks the whole graph and RLS *post-filters*. HNSW returns a fixed `ef_search` candidate set *before* RLS filters, so a tenant that is a small fraction of the corpus can get a post-filter result with **fewer than k (or zero) of its own rows** — a **recall correctness defect, not merely latency** (critique-sharpened), present even at modest tenant counts if one tenant dominates. **MVP path:** state the invariant (post-filter count ≥ requested k, or exhaustive) and either over-fetch with a tenant-aware re-query loop until k tenant rows are found, or use partial/partitioned per-tenant HNSW for any tenant above a size threshold. Test: a dominant tenant + a tiny tenant, assert the tiny tenant still gets full-recall top-k, on **both** `interaction_chunks` and `doc_chunks`. (The draft's "invisible at low tenant counts, defer entirely" framing is downgraded — recall can break with two uneven tenants.)

### 3.1.7 Per-tenant secrets

All ~16 integration credentials are deployment-global env vars (`config.go:48-91`); the two OAuth-token tables (`google_integrations`, `email_service_accounts`) store tokens in **plaintext with no tenant column** (`db/migrations/001:921`, `031:7-8`). Build an **encrypted, tenant-scoped credential store** (`tenant_integrations`). **Reuse** the existing AES-GCM `EncryptAPIKey/DecryptAPIKey` (`internal/auth/apikey.go:52`) as the data-encryption layer, backed by a **secret-manager KEK** (envelope encryption — the SHA-256-derived key is insufficient for SOC 2). **The credential-vending read path must run under the requesting connector's verified tenant session var and `tenant_integrations` must be `FORCE RLS` (critique-added)** — otherwise a connector authenticated as tenant A could fetch tenant B's bot token. Key the KEK/decryption on tenant so a decrypt cannot cross tenants even if a row is mis-fetched. Leak test: connector authed as A can never retrieve B's credential.

### 3.1.8 Tenant lifecycle

Greenfield (see §3.7 control plane): tenant CRUD, RLS bootstrap on create, suspend (RLS-gated read-only), hard-delete (cascade through the FK graph). **The api-key auth path hardcodes `TenantID: "local-dev"` (`server.go:491`, verified) and the second branch drops it entirely (`server.go:594`).** Under the fail-closed design this is sharper than the draft stated: with empty tenant matching no rows, all API-key + MCP traffic silently returns **empty result sets** — a "data disappeared" outage that teams under pressure "fix" by relaxing the empty-tenant rule to wildcard, reintroducing the leak. **`api_keys` must gain `tenant_id`, and the api-key branch must populate `User.TenantID` from the key row BEFORE fail-closed empty-tenant is enabled in production** — a strict Phase-0 predecessor ordering, not a Phase-3 cleanup.

### Build-vs-rewrite (3.1)

| Component | Verdict | Why |
|---|---|---|
| `companies` root + `company_id` FK graph | keep-and-generalize | Backbone RLS needs; add `tenants` above it |
| 793 sqlc funcs / 60 query files | reuse-CODE, **net-new isolation-DESIGN** | RLS makes filtering implicit, but 25 ungated tables need per-table policy design + index re-fronting — not pure reuse |
| 41 `db.New` sites + 32 tx sites | **rewrite** | Incompatible with per-request session vars; the highest-coupling change |
| `tenant_id` (mig 022, TEXT) + `field_mappings.customer_id` | keep-and-migrate-type | Reconcile to one canonical key type |
| Global + doc_chunks HNSW indexes | reuse-refactor | Data isolation needs `tenant_id` on doc_chunks; recall invariant per-tenant |
| 5 `update_interactions_company_id` triggers | **audit + harden** | Cross-row DML with no tenant predicate; second owner-bypass instance |
| Global env-var + plaintext OAuth credentials | **rewrite** | Build encrypted `tenant_integrations`, reuse AES-GCM helper, RLS the vend path |
| RLS enforcement (app role + FORCE) | **rewrite (net-new)** | Zero today; non-negotiable backstop |
| DB-backed leak-test platform | **rewrite (net-new)** | Only 1 of 182 test files touches a real DB; 31 use mocks (RLS-blind) |

---

## 3.2 OSS-UI ↔ Commercial-Core Boundary + License

### 3.2.1 Current coupling (high, but centralized)

The web app funnels **all** traffic through one 2,346-LOC `web/src/api/client.ts` (single `export const api`); a large majority of non-test TS files import `@/api`. There is **no versioned API** (0 `/api/v1` routes; all routes are bare `/api/...`). The auto-generated `docs/swagger.json` documents *internal handler shapes*, not a curated public contract. Auth is **same-origin cookie JWT** (HttpOnly, SameSite Lax/Strict) — SameSite cookies do **not** cross origins, so a separately-hosted OSS UI breaks auth outright. The frontend `User` model has no tenant field.

### 3.2.2 Recommended boundary

- **Open-source:** the React UI shell + a connector SDK + a **real single-tenant community core** (sync + storage + basic UI + BYO-model-key AI). A UI-only release is a useless demo shell; a real self-hostable core drives the *openness wedge*.
- **Closed (commercial):** the multi-tenant control plane, billing/metering, managed/hosted AI pipeline, and enterprise auth (SSO/SCIM/RLS-enforced row perms).
- **The OSS core runs RLS-as-default-tenant, NOT a separate build (critique-added — resolves a real data-layer fork risk).** RLS policies are always present; single-tenant runs as one default tenant (one row-filter value, RLS effectively inert). This keeps **one** query layer, makes the OSS core a true subset, and means the Phase-2 RLS work directly benefits the OSS core. **Sequencing constraint: the OSS core cannot be cut until RLS-as-default-tenant is proven**, or the split forks the 793-func + 193-raw-path data layer into two maintained configurations.
- **Seam:** a **curated `/api/v1` facade** over existing handlers with a **hand-authored OpenAPI 3.0 spec** as the single source of truth; generate the TS client from it, behind a thin facade so existing `api.*` method names/shapes stay stable. **Do NOT re-expose all routes as `/api/v1`** — that renames the freeze problem. CI contract tests against the OpenAPI spec are mandatory (none exist today).
- **Full-surface regression under app-role + session var (critique-added).** Once every query runs as a non-owner role through a per-request session var, the **245 handler funcs (42 files) + 59 MCP tools** must be regression-tested for (a) queries that worked as owner now failing on a missing `GRANT`, (b) handlers touching global/system tables now fail-closed-blocked by RLS, (c) the api-key `TenantID` fix. Budget 3–5 ew; make it a release gate before second-tenant onboarding. This runs on the new DB-backed harness, not the mock harness.
- **Cross-origin auth:** add a Bearer-token + refresh-endpoint mode (surface `tenant_id` into the UI `User` + a `useTenant()` switcher), keep cookie mode for self-host, fix the api-key TenantID gap.

### 3.2.3 License recommendation: **AGPL-3.0 + enterprise carve-out** (Twenty model)

AGPL's network-copyleft deters a hyperscaler hosting your work (EspoCRM relicensed GPL→AGPL Dec 2023 for this; Twenty pairs AGPL core with feature-gated enterprise modules). **Source-available (BSL/SSPL/FSL) is NOT OSI open-source** and forfeits the "open" branding — do not use it. **Honest caveat:** Twenty open-sources *both* UI and backend and gates *features*; the exact "open UI + closed backend" split has weaker precedent. Mitigated by making the open community core a genuine single-tenant backend (RLS-as-default-tenant), not a shell.

---

## 3.3 Connector / Plugin Architecture & Syncer Migration

### 3.3.1 Current state

Two connector shapes, all **in-process** in one `sync` binary, all holding `db.Querier`/`*pgxpool.Pool`:
- **Salesforce** = a real engine (`internal/sync/engine.go`): `objectSyncer` interface, cursor-committed-in-transaction (`engine.go:157-172`), bidirectional push (`push.go`, 12.8KB), field_mappings-driven SOQL.
- **The other 5** (Zendesk, Gong, Google, Asana, Slack) = standalone `Syncer` structs with bespoke cursor/upsert logic.

All converge on one canonical normalized write surface — `UpsertInteraction` (called from **8 packages**: `internal/ai`, `internal/api`, `internal/gong`, `internal/google`, `internal/interactions/processors`, `internal/mcp/tools`, `internal/slack`, `internal/zendesk`), `UpsertInteractionChunk`, `CreateChunkJob` — the natural first core ingest API (the analog of ashlar `AddMessage`/`CreateConversation`). **Company/tenant resolution happens inside connectors** across **157 company-resolution references** (re-verified, larger than the draft's "46+"): `GetCompanyBySourceID`, `GetCompanyByDomain`, `resolveCompany`, etc. across `internal/sync` + `internal/zendesk` + `internal/gong` + `internal/google` — the #1 multi-tenant write-leak risk.

### 3.3.2 Target (ashlarlabs pattern, directly portable)

`/Users/wkrause/development/personal/ashlarlabs/apps/connector-slack` is a complete reference: a standalone binary holding **no DB credentials**, talking to the core over an HTTP `ashlar.Client` with a shared-secret header (Phase-2 OAuth client-credentials documented), fetching its integration token *from* the core at boot (`GetSlackBotToken`), shipping a **consumer-side contract test** (`contract_test.go`, key-subset check vs API-generated fixtures). Lift this wholesale as the C360 connector SDK.

### 3.3.3 Migration plan

1. Build the core **connector-ingest HTTP API** (the trust boundary): `/connector/interactions`, `/connector/chunks`, per-source raw upsert endpoints. **Tenant is derived from connector auth and set as the session var server-side; the core re-resolves external refs (domain/source_id/channel_id) under RLS** — connectors never supply a trusted `company_id`. Same tenant-derivation applies to the **credential-vending endpoint** (§3.1.7).
2. Per-tenant credential vending API (move the 16 env vars + plaintext OAuth into encrypted `tenant_integrations`).
3. Connector SDK (Go module: ashlar-style client, retry/backoff, contract-fixture harness, cursor-checkpoint API).
4. **Port Slack FIRST as the trust-boundary proof** (critique-corrected ordering): it is a 1:1 lift of the ashlarlabs reference, collapsing the first port's risk to near-zero and proving the contract end-to-end. **Then Zendesk** (reuse the proven SDK while unwinding its existing in-process `webhook_processor.go` coupling — which is *more* coupling to undo, not less, so "cheapest by LOC" was the wrong heuristic). **Salesforce last** (engine + bidirectional push is the hardest).

### 3.3.4 Hard design decisions — now folded into the estimate, not deferred (critique-corrected)

The draft deferred these to a sub-section without costing them. They are decided here:

- **Transactional batch ingest vs at-least-once.** Preserving the SF engine's atomic records+cursor commit (`engine.go:157-172`, `WithinTx`) over HTTP requires a new core-side protocol (idempotency keys, replay, dedup) not in the read-only number. **Decision for v1: accept at-least-once with idempotent upserts + connector replay** (cheaper; the existing upserts are idempotent). Revisit if a connector exhibits cursor-skip bugs.
- **Core-owned tenant-scoped cursors** (keyed `tenant+connector+object`, with `sync_cursors` re-keyed to `UNIQUE(tenant_id, object_name)`) vs connector-local. **Decision: core-owned**, with a low-latency read endpoint for Google's `gmail_history_id` incremental model.
- **Is bidirectional SF push in v1 scope?** A SaaS RevOps product likely needs write-back eventually, but it is the single hardest connector workstream (push.go + pending-changes + tenant-scoped send mappings). **Decision for plan-of-record: DROP SF write-back from v1** (connectors = 26–38 ew). If the founder requires it in v1, switch to 3.3-alt (41–58 ew) — stated explicitly so the low number is never presented as covering write-back.

### Build-vs-rewrite (3.3)

| Component | Verdict |
|---|---|
| Connector business logic (clients/parsers/chunking, ~13K LOC) | reuse-refactor (swap held `Querier` for injected HTTP core-client) |
| SF engine (cursor-in-tx, mapping-driven resync) | keep-and-generalize (engine stays, stops owning the DB tx) |
| Shared normalized write path (interactions/chunks/jobs) | **abstract-into-plugin** (promote to THE core ingest endpoint) |
| In-connector company/tenant resolution (157 refs) | **rewrite** (move server-side behind ingest API) |
| Global creds + plaintext OAuth | **rewrite** (encrypted per-tenant store vended by core, RLS'd) |
| ashlarlabs `connector-slack` reference | reuse-refactor (lift as SDK template; port first) |
| `cmd/sync` cobra binary (1,063 LOC) | **extract-and-refactor** (critique-corrected from "rewrite"): cobra wiring + `sync_*.go` orchestration lift-and-relocate into N connector mains; only DB-credential ownership + tenant re-resolution are net-new |

---

## 3.4 Solo-Decoupling Inventory

~11,000–12,000 LOC of differentiated feature code is removable-or-pluginnable; the CRM core generalizes cleanly. Three tiers:

**Tier 1 — pure mesh domain (delete/plugin, ~4,500 LOC):**

| Item | Action |
|---|---|
| `internal/bugreport` (1,112 LOC, Istio/Gloo parser) | abstract-into-plugin |
| `internal/snapshot` (733 LOC, Gloo Mesh parser) | abstract-into-plugin |
| `cmd/ai-worker` `ingest-bugreports`/`ingest-snapshots` (~470 LOC) | travels with the mesh plugin |
| 8 mesh-shaped env migrations (sidecar/ztunnel/ambient/mtls cols) | split mesh cols from generic capacity cols |
| `EnvironmentsTab.tsx` (2,202 LOC, 28 mesh refs) | keep-and-generalize (mesh fields conditional) |

**Tier 2 — generic-but-Solo-named (keep, light rename):**
- `hermes_escalations` (mig 071) + 6 escalation MCP tools = a domain-agnostic signal→verdict learning log; rename "Hermes" → "escalations", **keep** (differentiated AI-feedback IP).
- `field_mappings` `__c` auto-detection — keep the engine; move the 84 hardcoded `__c` mappings in `internal/sync/account.go` into seedable per-tenant config rows (**rewrite** the hardcoded map; add a parity test — load-bearing for SF sync).

**Tier 3 — GTM proxy layer (abstract-into-plugin / delete, ~7,300 LOC):**
- Hivemind/Account360/Meridian: 1,712 LOC Go proxy + 5,552 LOC web — an out-of-process proxy to Solo-internal BigQuery/Pinecone. Gate behind a feature flag / remove from OSS core. **Trace shared-component entanglement with the generic account page before removal.**

**Pervasive low-effort:**
- Module path `github.com/solo-io/customer360` → new path (mechanical sed across **294 files; 0 are generated sqlc files**, so codegen cannot break — **run in the week-0 hygiene gate**; clean `.worktrees/` first).
- Config Solo defaults (`config.go`: `solo.io`, `customer-success-386314`, Asana IDs, churn lists) → required/empty + per-tenant.
- Hardcoded admin (mig 042 + `auth_bootstrap.go` `william.krause@solo.io`), `dev_token.go`, gmail `support@solo.io` exclude, `salesforce-link.tsx` org URL, `login.tsx` branding, teamminer prompt → env/tenant-driven.
- **Synthetic seed generator is a net-new build, not a delete (critique-corrected).** `db/seed/` is **2.2GB on disk**: `seed.sql` is **1.15GB** (the analysts' figure was correct) PLUS 14 per-table component dumps (`interaction_chunks.sql` 707MB, `interactions.sql` 316MB, `zendesk_ticket_comments.sql` 115MB, …) summing to ~another 1.1GB. *The draft's "2.2G, analysts lowballed" framing was wrong — both numbers were right, describing different things; the reconciliation is corrected.* Delete all of it (legal/competitive non-starter for an OSS fork), and **build a synthetic generator** (~2–4 ew) producing realistic multi-tenant companies/interactions/chunks (with deterministic fake or cheap-path 1536-dim embeddings), gong/zendesk/opportunity rows. **This generator is on the critical path, not parallel** — the Phase-0 leak harness needs multi-tenant fixtures from it.
- **CI grep gate** for residual `solo`/`gloo`/`istio`/`hermes`/`hivemind`/`meridian` strings (including LLM prompts and fixtures).

---

## 3.5 AI Pipeline as Product

The quantitative health/sentiment model **is the wedge** and is genuinely raw-data-derived — keep-and-generalize. The pipeline is keyed on `company_id` so it slots into RLS, but five things need multi-tenancy work.

| Component | Verdict | Action |
|---|---|---|
| Health & sentiment scoring (sentiment reporting ~901 LOC, 8 weight queries) | keep-and-generalize | Move hardcoded source weights/thresholds/churn lists to per-tenant config; add tenant scoping. **Consolidate the unrefreshed materialized health view + the on-demand queries that duplicate the same weights into ONE source of truth** (drift risk). |
| LLM/embedding clients + `LLMClient` interface (`claude.go:30`) | reuse-refactor | Widen to a **provider-neutral factory** (Vertex/Anthropic-direct/OpenAI/Bedrock) with **BYO keys per tenant**. Constructors hardcode `BackendVertexAI` (`gemini.go:35`) / `google.DefaultClient` (`claude.go:54`); embeddings (`embedding.go`) have **no provider interface at all** — add `EmbeddingProvider`. |
| Queue + workers (SKIP LOCKED, embed→sentiment chaining) | reuse-refactor | Tenant column + **fair-claim query** + **per-tenant token metering** (noisy-neighbor guard before GA). See §3.1.5 — this is a queueing redesign. |
| Fixed-width vector column + global indexes (dim 1536 in 3 places, **two HNSW indexes**) | **rewrite** | Can't support differing provider dimensions; couples recall/cost across tenants. Normalize dimension or per-provider storage; **re-embed on switch** (vectors from different models aren't comparable — enforce model+dim invariants). Applies to `interaction_chunks` AND `doc_chunks`. |
| MCP `ToolContext` construction/lifecycle (singleton shared `Querier`) | **rewrite (narrowed)** | The draft said "rewrite the transport"; corrected: the **transport, the 59 tool handlers, and the OIDC verifier are reusable** — what must be rewritten is the `ToolContext` *construction/lifecycle* to a per-request RLS-scoped `Querier` from the verified bearer tenant claim. **Reuse the API's chosen connection-scoping pattern (§3.1.4 spike)** rather than inventing a separate MCP mechanism. |
| MCP OIDC verifier | reuse-refactor | Already verifies tokens; extend to extract+enforce a tenant claim feeding the session var. |

**MCP per-tenant scoping is a HARD GATE before second-tenant onboarding, NOT a fast-follow (critique-corrected, verified).** `ToolContext` (`tools/types.go:23`) holds one shared `Querier`; `WithUser` sets authorship (UserID/UserName for "my accounts"), not tenant. While MCP is wired to the global `Querier` and any second tenant exists, every tool is a cross-tenant read — **and several are WRITES** (`create_task`, `record_escalation`, `create_account_goal`, `add_account_team_member`). A write tool leaking is worse than a read tool. Add `WithTenant(tenantID)`, require it before any tool executes, disable MCP in multi-tenant mode until it lands, and leak-test the write tools specifically. *(Note: the draft was internally inconsistent — §3.5/R8 said "don't expose until scoped" while the roadmap put it in Phase 4. Resolved: it gates second-tenant onboarding.)*

---

## 3.6 Data-Model Generalization

The extensibility substrate is strong: 66 jsonb columns; `custom_fields jsonb DEFAULT '{}'` on ~10 core tables, each GIN-indexed; a SQL `build_custom_fields(object_name, raw_data)` projection (`001_baseline:57`) driven by `field_mappings`. `activity_types` is a working schema-as-data precedent — it just needs a tenant key.

**Recommendation:** for v1, generalize `customer_id`→tenant FK consistently and tenant-scope `activity_types`/`field_mappings`. For the deeper tenant-defined catalog, **port the ashlarlabs `catalog_types` design** (keyed `(root_customer_org_id, name, active_schema_ver, source)`; JSONB attributes; source ∈ builtin/tenant/plugin; 3-tier visibility ladder; namespaced plugin properties `Custom::Foo`; schema-drift gating) — it drops onto Postgres+RLS and reuses the existing custom_fields/GIN machinery. **Do not block the UI split on the full catalog port** — large and off the critical path.

**Index re-fronting (critique-confirmed):** prepend `tenant_id` to the **43 `company_id` indexes** (re-verified). Subtlety: many hot queries filter a *specific* `company_id` (per-account pages, ~224 `company_id` refs in `dashboard_time.sql`), not `tenant_id`. A leading `(tenant_id, company_id)` index serves both the implicit RLS predicate and the company filter *because `tenant_id` is fixed per session* — but `EXPLAIN ANALYZE` the top per-account queries under RLS to confirm the planner keeps `company_id` selectivity before dropping any standalone index.

---

## 3.7 Packaging / Deployment / De-Clouding + Control Plane

### 3.7.1 De-cloud the data plane (contained, 10–15 ew with contingency)
- **AI:** extend `LLMClient` to a provider factory + new `EmbeddingProvider`; replace ADC with explicit credential config across the 7 ADC/Vertex entry points (~1,647 LOC). (Shared with §3.5.)
- **Object storage (cheapest):** `zendesk.AttachmentUploader` (`attachment_uploader.go:17`) is already provider-neutral; add an S3-compatible impl + fix the one leaked read path (`zendesk_handlers.go:76` string-builds the GCS URL via `google.DefaultClient`).
- **Database:** code is cloud-agnostic; coupling is purely the `cloud-sql-proxy` sidecar — **delete it**, point `DATABASE_URL` at any Postgres+pgvector. Convert the non-`WithConfig` pgxpool sites to `NewWithConfig` for the RLS hook.
- **Helm chart (net-new):** 5-service umbrella chart, values for storage/AI/DB backends, bundled-Postgres self-host option, **migrate-job as a Helm hook running as the owner role while app pods use the app role** (the role split is a packaging concern too). No chart exists today — raw kustomize in a separate solo-io repo + sed/ArgoCD GitOps.
- **Portable CI:** GHCR default + multi-arch (add arm64); strip the cross-repo GitOps push; add chart publish + semantic release. Keep the keyless WIF pattern as one hosting option.
- **kagent/insights-agent:** `INSIGHTS_BACKEND`/`CHAT_BACKEND` already default to `builtin` — pull the Vertex-coupled kagent manifests out of the community core; offer the agent path as an enterprise plugin chart.

### 3.7.2 Control plane (greenfield, 15–22 ew with contingency)
Does not exist (`TENANT_ID` is one static ConfigMap value). Build: tenant CRUD + RLS bootstrap + per-tenant encrypted credential vault (6–8 ew); metering (per-tenant API/sync/AI-token/storage events) + billing hook + quota enforcement (4–6 ew); per-tenant observability (tenant-tagged OTel attributes — partially present — + dashboards + isolation-failure alerting) (3–5 ew).

---

## 3.8 Phased Roadmap

### Phase -1 — Week-0 hygiene gate (new; hard predecessor to all branching, 1–2 ew)
Critique-added: pull the cheapest zero-risk de-risking out of the old Phase 1 so no one builds on the old module path or commits prod data.
- Module rename across 294 files (0 generated sqlc — clean sed), `.worktrees/` cleanup, **delete the 2.2GB seed**, synthetic-generator stub, CI residual-string grep gate.

### Phase 0a — Build the DB-backed test platform (new, critical path, 4–7 ew)
Critique-added: the leak suite is meaningless until this exists.
- Ephemeral Postgres+pgvector (testcontainers or CI service container), **owner/app role-split provisioning in the fixture**, two-tenant seed fixtures (from the §3.4 generator), parallel-test tenant isolation, CI wiring. Begin converting the 31 mock-based API tests that exercise tenant-scoped data to DB-backed.

### Phase 0b — Walking skeleton: prove isolation end-to-end (critical path, 4–7 ew)
**Entity choice corrected (critique):** the draft picked `companies` + `interactions`, but `interactions` is the **worst** minimal slice — a denormalized fan-in written by 5 cross-row triggers and `UpsertInteraction` from 8 packages. **Use `companies` + ONE leaf entity with a single writer and no denorm triggers (`account_goals` or `tasks` — both verified to have a direct `company_id` FK and a single CRUD path).** Defer `interactions` + its trigger fan-in to Phase 2.
- Provision the non-owner/non-BYPASSRLS app role + owner/app split; `FORCE RLS` on the two skeleton tables; **audit/harden any trigger touching them.**
- Week-1 **spike** of both connection-scoping patterns (A tx-scoped vs B BeforeAcquire) on 5 handlers spanning API + one worker + MCP; lock the pattern.
- Add `tenants` table + `tenant_id` on the two tables; backfill `solo-io` (sequence `FORCE RLS` after backfill).
- **Fix the api-key `TenantID` path (`server.go:491/594`) as a Phase-0 prerequisite** to enabling fail-closed empty-tenant.
- Build the cross-tenant-leak harness: two-tenant fixtures; assert app-role isolation AND a **negative test proving the owner role WOULD leak** (guards role regression); fail-closed on empty tenant; the BEFORE-INSERT-overwrite test; the panic/cancel recycle test.

### Phase 1 — Solo-decoupling (remainder) + de-cloud data plane (parallelizable)
Strip Solo defaults/branding/admin, mesh+GTM behind flags/plugins, **synthetic seed generator (net-new build, feeds Phase 0)**, S3 storage, plain-PG, AI provider factory, Helm chart, portable CI.
- **Effort: 19–37 ew across 2 engineers** (the broad range reflects whether the GTM proxy is retired or replatformed), mostly parallel to Phase 0/2.

### Phase 2 — Full RLS retrofit + runtime context propagation (critical path)
Extend RLS to all ~55 tables; the **25-table ungated-policy-design pass**; backfill all 77; BEFORE-INSERT overwrite triggers; make `s.queries` unreachable + lint-forbid raw `db.New`; thread tenant through **all 41 db.New sites + 32 tx sites** + the 510 API call sites; **multi-tenant background processing** (re-key `sync_cursors` to `UNIQUE(tenant_id,object_name)`, tenant-key the job tables, fair-claim, 4 goroutines, **the trigger scheduler's action dispatch**); encrypted per-tenant credential store; `doc_chunks` isolation; full leak suite; **245-handler + 59-tool regression under app-role.**
- **Effort: ~28–43 ew (with contingency). Critical path.**

### Phase 3 — SaaS MVP: connectors out-of-process + control plane + OSS UI seam
Core ingest API (trust boundary) + connector SDK + port connectors **Slack→Zendesk→…→Salesforce**; control-plane MVP (provisioning, credential vault, metering, billing); `/api/v1` facade + generated client + cross-origin auth; OSS UI repo split + AGPL (cut only after RLS-as-default-tenant is proven).
- **Effort: ~57–85 ew** (connectors 26–38 + control plane 15–22 + UI boundary 16–25), heavily parallelizable across 3 streams. **+12–20 ew if SF write-back is in v1.**

### Phase 4 — Expansion (post-MVP)
Per-tenant pgvector partitioning (both indexes); full ashlarlabs `catalog_types` port; bidirectional SF push (if deferred); local/self-host AI models; SOC 2 observation window (start early — 6–12 month calendar independent of engineering). *(MCP per-tenant scoping is NOT here — it moved to a Phase-3 hard gate.)*

### Sequencing / critical path
**Phase -1 → Phase 0a → Phase 0b → Phase 2 → Phase 3 (control plane + connectors)** is the critical path. Phase 1 (decoupling/de-cloud) and the Phase 3 UI seam run in parallel, but **the v1 public API, any second connector, any second tenant, and multi-tenant MCP are hard-gated behind Phase 0+2** (leak risk). The OSS UI can ship as an *earlier visible milestone* once the v1 facade + RLS-as-default-tenant land, ahead of full control-plane GA.

### Build-vs-rewrite matrix (consolidated)

| Subsystem | Verdict | Driver |
|---|---|---|
| `companies`/FK graph, sqlc *code*, JWT auth, custom_fields substrate, AttachmentUploader, LLMClient seam, SF engine, health model, escalations, activity_types, MCP transport+handlers+OIDC | **keep / reuse-refactor** | Sound, generalizes cleanly |
| 41 db.New sites, vector column+two indexes, global creds, in-connector resolution (157 refs), hardcoded `__c` map, GitOps/kustomize, MCP ToolContext lifecycle | **rewrite** | Structurally incompatible with multi-tenancy/de-clouding |
| `cmd/sync` binary | **extract-and-refactor** | Lift cobra wiring into N mains; only trust-boundary is net-new |
| RLS enforcement, **DB-backed leak/test platform**, control plane, Helm chart, synthetic seed generator | **net-new** | Don't exist today |
| 5 `update_interactions_company_id` triggers | **audit + harden** | Second owner-bypass instance |
| bugreport/snapshot, GTM proxy layer | **abstract-into-plugin** | Solo-domain, valuable to founder, not to generic CRM |
| 2.2GB seed, kagent manifests | **delete** | Legal/IP / GCP-coupled |

---

## 3.9 Security & Compliance

- **Tenant isolation** rests entirely on RLS + the leak suite — empty tenant fails closed, the shared Querier is unreachable, raw `db.New` is lint-forbidden, the owner role is proven to leak in CI, and the app role is proven to carry no inherited bypass.
- **Trigger DML** on tenant-scoped tables is audited; cross-tenant trigger UPDATE is leak-tested.
- **Pooled-connection state leak:** prefer `SET LOCAL` in a tx (self-clearing under panic/cancel); if pattern B, SET/RESET in `BeforeAcquire`, never solely `AfterRelease`; test acquire→set A→panic→re-acquire→assert empty.
- **Cross-tenant action execution:** the trigger scheduler runs per-tenant or refuses multi-tenant mode; action *outputs* (email/task/webhook) are tenant-scoped.
- **Credential encryption:** envelope encryption with a secret-manager KEK; the vend path is RLS-scoped and tenant-keyed; rotation + disconnect flows.
- **Cross-origin SPA auth:** short-lived access token in memory + refresh cookie; handle XSS and CSRF; CORS allowlist already exists (`server.go:459-476`).
- **SOC 2 Type II:** 6–12 month observation window — start the calendar before any enterprise close.
- **No production data in any fork** (the 2.2GB seed is the acute risk).

---

## Technical Risk Register

| # | Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|---|
| R1 | **Silent RLS bypass** via owner/BYPASSRLS/superuser role **AND via trigger-function DML** | High (default DSN is owner; 5 triggers do un-scoped cross-row DML) | Critical (total isolation failure, undetected) | Non-owner app role + FORCE RLS + CI negative test proving owner leaks + inherited-bypass assertion; **audit/harden the 5 `update_interactions_company_id` triggers**; owner/app role split for migrate vs app |
| R2 | Connection-scoping refactor far deeper than one site | High (**41 db.New + 32 tx sites**, not 1) | High | Week-1 spike of both patterns across API+worker+MCP; lint-forbid raw db.New; make shared Querier unreachable; fail-closed RLS backstop |
| R3 | Cross-tenant **write** leak via in-connector resolution (**157 refs**) | High (if core trusts connector input) | Critical | Re-resolve external refs server-side under session var; leak-test every ingest endpoint |
| R4 | Pooled-connection session-var leak (stale tenant on recycled/panicked conn) | Medium | Critical | `SET LOCAL`/tx scope or SET-in-BeforeAcquire; explicit panic/cancel recycle test |
| R5 | Global infra tables: **`sync_cursors` UNIQUE(object_name) collision** + global job claim | High (hard error/clobber on 2nd tenant, not just a read) | High | Re-key to `UNIQUE(tenant_id,object_name)`; tenant-key + fair-claim the job tables |
| R6 | pgvector recall defect under global HNSW + RLS post-filter, on **both** indexes | Medium (with two uneven tenants) | High (silently degraded/zero recall) | State recall invariant (post-filter ≥ k); over-fetch loop or per-tenant partial index; test dominant+tiny tenant on interaction_chunks AND doc_chunks |
| R7 | Cross-provider embedding incompatibility (fixed-width col mixes dims) | Medium | High | Enforce model+dim invariants; re-embed on switch; per-provider storage |
| R8 | MCP singleton session = silent cross-tenant leak, **incl. write tools** | High (if exposed pre-scoping) | Critical | **Hard gate before second-tenant onboarding** (not Phase 4): WithTenant required; disable MCP in multi-tenant until scoped; leak-test write tools |
| R9 | OSS/commercial line wrong, OR the OSS core forks the data layer | Medium | High (business-fatal) | Open = real single-tenant core running **RLS-as-default-tenant (one build)** + SDK + BYO-AI; closed = control plane + managed AI + enterprise auth |
| R10 | api-key path drops/hardcodes TenantID → silent empty results → "fix" by wildcarding | High (TenantID:"local-dev" today) | Critical (reintroduces leak) | Add `api_keys.tenant_id`; populate before enabling fail-closed empty-tenant — **Phase-0 prerequisite ordering** |
| R11 | `/api/v1` facade under-scoped + 245-handler regression under app-role | Medium | High | Curated facade + hand-authored OpenAPI + CI contract tests; 245-handler+59-tool DB-backed regression as release gate |
| R12 | Cost runaway / noisy neighbor (shared key, global queue) | Medium | High | Per-tenant BYO keys + token caps + metering before GA |
| R13 | Residual Solo strings/data in OSS (legal/credibility) | Medium | High | Week-0 CI grep gate; delete 2.2GB seed; audit prompts/fixtures |
| R14 | Backfill mis-assigns/NULLs `tenant_id`; FORCE RLS blocks the backfill itself | Low–Medium | High | NOT NULL + verified backfill same migration; 0-row-NULL CI assertion across 77 tables; enable FORCE RLS after backfill |
| R15 | Tenant identity type mismatch (TEXT 'solo-io' vs uuid) → policies error/never-match | Medium | High | Pick one canonical key type week 1; migrate field_mappings.customer_id; specify exact policy cast; test empty case |
| R16 | SF bidirectional push port breaks data integrity | Medium | High | **Dropped from v1 plan-of-record**; if in scope, +12–20 ew + new pending-changes endpoint + tenant-scoped send mappings |
| R17 | Control-plane greenfield underestimated | Medium | High | Sequence after Phase 0/2; dedicated stream; contingency applied |
| R18 | **Test-platform build itself underestimated** (only 1 DB-backed test today) | Medium–High | High | Phase 0a is a discrete net-new line; convert mock tests incrementally; reuse generator fixtures |
| R19 | SOC 2 observation window blocks enterprise deals on calendar | High (if not started early) | High | Start observation 6–12 months pre-close |

---

### Key reconciliations / corrections (where the draft was wrong, the critique wins)
- **Raw-SQL paths: 193** (re-verified). The draft's "175, analysts high" was wrong; the analysts' 193 was correct — retracted.
- **db.New sites: 41** (re-verified), not "one shared site." The runtime estimate is raised ~1.4x accordingly.
- **Company-resolution refs: 157** (re-verified), not "46+." Connector trust-boundary work sized up.
- **Seed: `seed.sql` = 1.15GB (analysts correct); `db/seed/` total on disk = 2.2GB** because it retains per-table component dumps. The draft's "analysts lowballed" framing was wrong — corrected.
- **Test infrastructure: 1 DB-backed test file vs 31 mock-Querier files of 182** (re-verified). Mocks are RLS-blind; Phase 0 split into 0a (build the platform) + 0b (prove isolation). This is the single largest under-scope the review caught.
- **`sync_cursors` is `UNIQUE(object_name)`** (verified `001:1550`) — a collision/clobber, not a read leak; the constraint must become tenant-composite.
- **`doc_chunks` has no company_id/tenant + its own HNSW index** (verified mig 002) — a second, previously-unaddressed isolation + recall surface.
- **5 `update_interactions_company_id` triggers do un-scoped cross-row DML** (verified `001:223`) — a second instance of the R1 owner-bypass footgun.
- **Trigger scheduler executes cross-tenant actions** (email/task/webhook), the worst single vector — added to R1-class handling.
- **Walking-skeleton entity changed** from `interactions` (widest trigger fan-in) to a single-writer leaf (`account_goals`/`tasks`).
- **MCP per-tenant scoping moved** from Phase-4 fast-follow to a Phase-3 hard gate (the draft was internally inconsistent).
- **`cmd/sync` downgraded** from "rewrite" to "extract-and-refactor"; **MCP "transport rewrite" narrowed** to "ToolContext lifecycle rewrite" — both per founder-owns-IP and verified reuse of handlers/transport/OIDC.
- **Headline revised UP:** 90–135 ew / 11–16 mo → **125–185 ew / 14–20 mo** (35% critical-path / 15% remainder contingency); 90–135 retained as the optimistic floor only if the connection-scoping spike succeeds first try and no test platform must be built (it must).

---

## 3.10 Decision: RLS (Schema-Per-Tenant Rejected)

**Post-plan analysis (2026-06-20)** compared Twenty's schema-per-workspace against RLS for Customer360's specific architecture. **Decision: Use RLS.** Schema-per-tenant is rejected.

**Why RLS wins for Customer360 (codebase-grounded):**

| Dimension | RLS | Schema-Per-Tenant | Winner |
|-----------|-----|-------------------|--------|
| **Connection pooling** | Single `pgxpool.Pool`, `SET LOCAL` per tx | Complex search_path or connection-per-tenant | RLS |
| **sqlc queries** | 60 files, 279 company_id joins — zero changes needed | Would require sqlc overrides or dynamic search_path | RLS |
| **Tenant model** | `companies` table is 1:1 tenant root — natural RLS fit | Would restructure this relationship | RLS |
| **Cross-tenant ops** | Background jobs/admin queries via role switching | Requires UNION across N schemas or dynamic SQL | RLS |
| **Migrations** | 73 migrations applied once | N×73 (100× more ops at 100 tenants) | RLS |
| **Shared tables** | `users`, `activity_types`, `field_mappings` stay in public | Need special handling | RLS |

**Twenty's schema approach doesn't generalize because:**
- Twenty uses TypeORM with dynamic `EntitySchema` injection
- Customer360 uses sqlc with static generated code
- Twenty's workspace metadata is separate from workspace data; Customer360's `companies` is both

**Effort (codebase-grounded):**
- **RLS: 28–43 ew** (per §3.1, retained)
- **Schema-per-tenant: 34–51 ew** (~6–8 ew higher due to sqlc refactoring + migration framework)
- **RLS is simpler for Customer360**

**RLS mitigations (re-affirmed from §3.1.2):**
- Non-owner app role (NOT table-owner, NOT BYPASSRLS, NOT superuser)
- `FORCE ROW LEVEL SECURITY` on all 55+ tenant-scoped tables
- Leak-test suite proving owner role leaks while app role does not
- CI assertion that app role has `rolbypassrls = false`

---

## Locked Decisions Post-Plan (2026-06-20)

**Decision 1: Bidirectional Salesforce write-back IS in v1**
- Changed from "dropped from v1" to **included in v1 scope**
- Effort: add **~12–20 ew** to connector workstream
- Total connectors: 41–58 ew (vs 26–38 ew read-only)
- Includes: pending-changes endpoint, tenant-scoped send mappings, conflict resolution

**Decision 2: `doc_chunks` is per-tenant (not shared global KB)**
- `doc_chunks` gets its own RLS policy (or schema under schema-per-tenant model)
- Recall invariant applies: post-filter ≥ k for tiny tenants under global HNSW
- MCP doc-search tool labels results as tenant-scoped

**Locked total effort with all decisions:**
- Baseline (RLS, no SF write-back): 125–185 ew
- + SF write-back (Decision 1): +12–20 ew
- + Go extensibility bridge (Decision 4): +12–18 ew
- **Final range: ~152–223 ew / ~16–24 calendar months** for 3–4 engineers
- Schema-per-tenant rejected (Decision 3) — would be 34–51 ew vs RLS's 28–43 ew
- TypeScript rewrite rejected (Decision 4) — 6–9 month rewrite doesn't justify benefit

---

**Twenty CRM Source Analysis (2026-06-20)**
- Codebase: `/Users/wkrause/development/twenty`
- Key files: `workspace-datasource.service.ts`, `entity-schema.factory.ts`, `workspace-schema-table-manager.service.ts`
- Analysis output captured in agent task `wn52q46k4`

---

## 3.11 Technology Decision: Go (Not TypeScript)

**Post-plan extensibility analysis (2026-06-20)** compared Go vs TypeScript for the backend. **Decision: Stay with Go.** TypeScript rewrite rejected.

**Why Go wins for Customer360:**

| Dimension | Go (current) | TypeScript (rewrite) | Winner |
|-----------|--------------|----------------------|--------|
| **Rewrite effort** | 0 (retrofit only) | 6–9 months, 60–80 ew | Go |
| **Multi-tenancy** | RLS (28-43 ew) | Prisma/TypeORM easier | TS |
| **Extensibility** | JSONB + DDL layer (12-18 ew) | TypeORM runtime entities | TS |
| **Performance** | Goroutines (10K+ concurrent) | Event loop limits | Go |
| **Deployment** | Single 50MB binary | Node runtime, 100MB+ bundle | Go |
| **Memory** | 250-500MB (5 services) | 500MB-1GB (5 services) | Go |
| **Team familiarity** | Current stack | New stack | Go |
| **Frontend alignment** | TS already (frontend) | Same either way | Tie |

**TypeScript ORM ecosystem (for context):**

| ORM | Multi-tenancy | Schema-per-tenant | Runtime entities | Verdict |
|-----|--------------|-------------------|------------------|---------|
| Prisma | Good (RLS via extensions) | Poor (requires regen) | No | Not for vibe-coding |
| Drizzle | Excellent (explicit session vars) | Good (raw SQL with safety) | Limited | Viable |
| TypeORM | Manual | **Excellent** (Twenty pattern) | **Yes** | Best for extensibility |

**Twenty's TypeORM approach** is the gold standard for extensibility — but it's TypeScript-specific and would require a full rewrite.

**Go extensibility bridge (hybrid approach):**

Instead of a full rewrite, add a **DDL execution layer** to Go that delivers 80% of TS extensibility at 30% of the cost:

```go
// Custom object registry (metadata-driven)
type CustomObject struct {
    ID          uuid.UUID
    TenantID    uuid.UUID
    Name        string  // "custom_deals"
    Fields      []FieldDefinition
    TableName   string  // "company_aaa_ext.custom_deals"
}

// AI-generated DDL, validated, sandboxed
func CreateCustomTable(obj CustomObject) error {
    ddl := GenerateDDL(obj)  // From AI
    ValidateDDL(ddl)          // Injection checks
    return pool.Exec(ctx, ddl) // Execute in ext schema
}
```

**What this gives you:**
- Per-tenant extension schemas: `company_<uuid>_ext.*`
- AI-generated custom objects (real tables, not JSONB)
- DDL validation/sandboxing (SQL injection protection)
- Core stays sqlc + RLS (type safety for core platform)

**Effort comparison:**

| Approach | Timeline | Effort | Extensibility |
|----------|----------|--------|---------------|
| **Go + extensibility bridge** | 3–4 months | 12–18 ew | High (80% of TS) |
| Full TS rewrite | 6–9 months | 60–80 ew | Highest |
| Go-only (JSONB, no DDL) | 2–3 months | Baseline only | Medium (JSONB only) |

**Operational reality:**

- **Go deployment:** `./bin/api serve` (single 50MB binary, <100ms startup)
- **Node deployment:** `npm run build && node dist/api.js` (requires runtime, 500ms-2s startup)
- **5-service topology** (api, sync, ai-worker, mcp-server, insights-agent) becomes 5× more complex in Node

**Final verdict:** Stay with Go. The rewrite cost (6–9 months) doesn't justify the extensibility benefit, which we can bridge at 3–4 months while maintaining Go's operational advantages.

---

## 3.12 Extensibility Architecture (Hybrid Approach)

**Decision: RLS for core + per-tenant extension schemas for custom objects.**

This hybrid approach delivers full extensibility without sacrificing Go's benefits or requiring a TypeScript rewrite.

### Architecture

```
public.companies              -- RLS-scoped core tables
public.interactions           -- RLS-scoped core tables
public.opportunities          -- RLS-scoped core tables
company_aaa_ext.custom_deals  -- Per-tenant extension sandbox
company_bbb_ext.custom_leads  -- Isolated, no collision
```

### Components

**1. Extension schema provisioning** (3-5 ew)
- `CREATE SCHEMA company_<uuid>_ext` on tenant creation
- `DROP SCHEMA ... CASCADE` on tenant deletion
- Schema lifecycle management

**2. DDL execution service** (4-6 ew)
- API endpoint: `POST /api/v1/tenant/{id}/custom-objects`
- AI-generated DDL validation (SQL injection protection)
- Sandboxed execution (extension-schema-only permissions)
- Rollback on failure

**3. Custom object registry** (2-3 ew)
```sql
CREATE TABLE custom_objects (
    id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    name text NOT NULL,
    fields jsonb NOT NULL,  -- Field definitions
    table_name text NOT NULL,
    created_at timestamptz DEFAULT now()
);
-- RLS-scoped
ALTER TABLE custom_objects ENABLE ROW LEVEL SECURITY;
```

**4. Dynamic query layer** (3-4 ew)
- Runtime query builder for custom objects
- Type-safe access via reflection
- JOIN support between core and extension schemas

### Security Model

- **Core tables:** RLS-scoped, non-owner app role
- **Extension schemas:** Same tenant session var
- **DDL permissions:** Extension-schema-only, NO core schema access
- **Validation:** SQL injection checks, identifier whitelisting

### Migration Path

1. **Phase 2 (RLS retrofit):** Add RLS to core tables
2. **Phase 3 (Extensibility):** Build extension schema framework
3. **Phase 4 (GA):** AI-generated DDL generally available

### Total Effort

- RLS baseline: 28–43 ew
- Extensibility bridge: 12–18 ew
- **Total multi-tenancy + extensibility: 40–61 ew**

This is **substantially less** than a TypeScript rewrite (60–80 ew) while delivering comparable extensibility.
