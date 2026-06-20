# Developer Contribution Experience: Seed Data & Staging Automation

**Date:** 2026-02-09
**Status:** Approved

## Problem

Two barriers prevent easy contribution to Customer360:

1. **Setup friction** — New developers get an empty database after `make setup`. The app is useless without data, and there's no way to seed realistic data without production access.
2. **No staging validation** — Changes go from local dev directly to production. The staging environment exists (separate GKE cluster, Cloud SQL instance, ArgoCD, `staging.customer360.cs.solo.io`) but has an empty database and stale image tags (v0.2.61 vs production v0.3.9), so nobody uses it.

## Solution

Four pieces that work together:

### 1. Seed Data Export Tool

A CLI command that connects to production, selects ~20 representative accounts with all related data, anonymizes person-level fields, and outputs a SQL file checked into the repo.

**Command:** `./bin/c360 seed export`

**Account selection strategy:**
- Picks accounts covering variety: mix of health statuses (at_risk, needs_attention, healthy), ARR ranges, and data density (interactions, tickets, contacts)
- Override with `--accounts=UUID1,UUID2,...` for specific accounts

**Data exported per account:**

| Table | Kept as-is | Anonymized |
|-------|-----------|------------|
| `companies` | name, ARR, status, health, renewal_date | — |
| `contacts` | — | names → fake names, emails → fake emails (deterministic hash for referential consistency) |
| `interactions` + `interaction_chunks` | timestamps, source_type, sentiment_score | content → lorem-style text |
| `zendesk_tickets` | status, priority, created_at | subject, body |
| `opportunities` + `opportunity_line_items` | amounts, stage, dates | contact references updated to match anonymized contacts |
| `gong_calls` | duration, date | transcript |
| `tasks` | status, due_date | description |
| `sentiment_scores` | score, trend values | — |
| `embeddings` | vectors | — (vectors are computed from content, but keeping them means staging search/similarity works without AI workers) |

**Output:**
- `db/seed/seed.sql` — INSERT statements with `ON CONFLICT DO NOTHING` (safe to run repeatedly)
- `db/seed/manifest.json` — metadata: export date, account IDs, row counts per table

**Refresh cadence:** Quarterly or when schema changes significantly. Someone with production access runs `make seed-export`, reviews the diff, and commits.

### 2. Local Developer Experience Improvements

**Updated setup flow:**

```
make setup → check-deps → deps → db-up → migrate-up → seed-load → sqlc → build
```

New targets:

| Target | What it does |
|--------|-------------|
| `make check-deps` | Validates Go version, Node version, Docker running, sqlc installed. Clear error messages for anything missing. |
| `make seed-load` | Runs `psql -f db/seed/seed.sql` against local database |
| `make seed-export` | Connects to production via cloud-sql-proxy, exports + anonymizes (requires production access) |
| `make seed-diff` | Shows what changed vs current seed.sql |
| `make setup-minimal` | Skips sync/AI worker builds. Gives you API + frontend + seeded DB for frontend or API work. |

**Result:** `git clone` → `make setup` → 20 real-shaped accounts in local DB → start developing immediately.

### 3. CI Staging Deployment

**Trigger:** Every merge to `main`.

**Pipeline:**

```
PR merged to main
  → GitHub Actions builds all images tagged `latest` (existing)
  → Action checks out customer-success-shared-infrastructure
  → Updates gitops/apps/customer360-staging/kustomization.yaml
    with newTag: latest
  → Commits and pushes to GitOps repo
  → ArgoCD detects change, syncs staging cluster
```

**Staging seed data:** A Kubernetes Job in `gitops/apps/customer360-staging/seed-job.yaml` runs after the migration job (higher sync wave). The CLI image embeds `db/seed/seed.sql`, so the job runs `./bin/c360 seed load` against the staging Cloud SQL instance.

**Production promotion unchanged:** Manual tag push (`git tag v1.2.3 && git push origin v1.2.3`) triggers existing workflow for production.

**What this enables:** Every merge to main is live at `staging.customer360.cs.solo.io` within minutes. Contributors can validate against real-shaped data before tagging for production.

### 4. Staging Config Drift Check

A CI step (runs on PRs touching deployment configs) that compares environment variable keys between:
- `gitops/apps/customer360/configmap.yaml` (production)
- `gitops/apps/customer360-staging/configmap.yaml` (staging)

Warns when production has keys that staging doesn't, preventing silent staging failures.

## Staging Environment State After Implementation

**Enabled:**
- API + Web (auto-deployed on every main merge)
- Migration Job (runs schema migrations)
- Seed Data Job (loads realistic anonymized data)

**Disabled (intentionally):**
- Sync CronJobs — seed data is sufficient, avoids API rate limit issues with production integrations
- AI Worker + Embedding Jobs — expensive, need Vertex AI credentials. Seed data includes pre-computed sentiment scores and embedding vectors so the UI works without them.
- Sentiment Worker — same as above, pre-computed in seed data.

## Files to Create/Modify

**New files:**
- `cmd/cli/seed.go` — CLI subcommands: `seed export`, `seed load`
- `internal/seed/exporter.go` — production data export logic
- `internal/seed/anonymizer.go` — field anonymization (deterministic fake names/emails)
- `internal/seed/loader.go` — seed SQL loading
- `db/seed/seed.sql` — checked-in seed data
- `db/seed/manifest.json` — export metadata
- `gitops/apps/customer360-staging/seed-job.yaml` — Kubernetes Job

**Modified files:**
- `Makefile` — new targets
- `cmd/cli/main.go` — register seed subcommand
- `.github/workflows/docker-build.yml` — add staging kustomization update on main merge
- `gitops/apps/customer360-staging/kustomization.yaml` — reference seed job, use `latest` tag

## Out of Scope

- Changes to the production deployment workflow
- New sync integrations for staging
- AI/embedding infrastructure in staging
- Automated production promotion
- CONTRIBUTING.md or PR templates (separate effort)
