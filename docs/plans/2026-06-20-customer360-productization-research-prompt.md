# Research-Agent Prompt: Productizing "Customer360" into an Independent Commercial Product

> **What this is.** A briefing + task specification for a deep-dive research agent. It packages the findings of a first-pass codebase analysis and directs the agent to produce a two-part plan — (1) a **technical productization plan** and (2) a **market & competitive analysis** — for forking the internal "Customer360" platform into an independent, marketable product. Hand this to a research agent (e.g. the `deep-research` skill) verbatim, or as its `args`.

---

## 0. Your role and mission

You are a **staff-level product engineer + product strategist** producing a rigorous feasibility study and build plan. Your output will inform a **go / no-go decision** and, if go, a **build roadmap**. Two co-equal deliverables:

1. **Technical productization plan** — how to fork the existing architecture into a multi-tenant SaaS core with an open-source UI, what to decouple/rebuild, the multi-tenancy and plugin architecture, and a phased roadmap with effort estimates.
2. **Market & competitive analysis** — category sizing, incumbents/challengers, the AI-native wedge, ICP/beachhead, pricing norms, and a differentiation thesis with risks.

Be specific and evidence-based. Cite files (`path:line`) for technical claims and cite sources for market claims. Give numbers with stated assumptions. Surface uncertainty honestly — this is a decision document, not a pitch. Adversarially pressure-test your own conclusions before presenting them.

---

## 1. Hard constraints and framing (read carefully — these are decisions, not open questions)

**1.1 Independent venture, founder-owned codebase — reuse freely.** This product is an independent venture, **not affiliated with the Solo.io company/brand**. The founder **owns the "Customer360" codebase outright** and will use it directly as the starting point — there is **no clean-room or no-copy constraint**. Lift and refactor the existing code wherever it makes sense. What must be **removed or abstracted out** is not removed for IP reasons but because it (a) is Solo *branding / customer data*, (b) depends on Solo's *internal systems* (so it can't run elsewhere), or (c) is *non-generalizable product-domain code* that wouldn't serve other customers. Treat everything Solo-specific as an *example of one vertical*. Items in this bucket: the Istio/Gloo `bugreport` + `snapshot` parsers, Kubernetes "environments"/cluster-capacity tracking, the "Hermes" escalation loop, the "Hivemind"/"Account360"/"Meridian" GTM layer (a proxy over Solo's BigQuery), Solo Salesforce custom-field assumptions, and Solo config defaults (`solo.io` domain, Gloo product/competitor lists, the `customer-success-386314` GCP project).

**1.2 Reuse posture: maximal reuse, rewrite only on technical merit.** IP ownership is settled — there is no legal reason to rebuild anything from scratch. Default to **refactoring and extending the existing code**. Recommend a **rewrite of a given subsystem only when there is a technical case for it** — e.g. it is too Solo-coupled to cleanly abstract, it is fundamentally unfit for multi-tenancy, or a fresh implementation is genuinely cheaper/better than retrofitting. (A brief sanity-check that no employment/assignment terms complicate ownership is prudent, but do **not** architect around an IP constraint — the founder owns it.)

**1.3 The target architecture is already chosen — your job is to validate and detail it, not relitigate the basics.**
- **The core data platform is a multi-tenant SaaS.** The hosted, commercial, defensible core: ingestion/sync, the unified data model, the AI pipeline, automation, and the API — all with true tenant isolation.
- **The UI/frontend is open source.** Work out exactly where the OSS / commercial line falls, the license choice and its strategic consequences, and how an open-source UI authenticates against and talks to the hosted multi-tenant API (and whether it can also run against a self-hosted core).

**1.4 Start fresh on strategy.** A prior internal design doc (`docs/plans/2026-03-28-modular-cs-framework-design.md`) proposed a *single-tenant licensed Go framework* — a **different** direction from the multi-tenant-SaaS-core + OSS-UI target. You may read it as one historical input, but **do not anchor on it**; derive the strategy independently.

**1.5 Reuse the plugin-architecture philosophy from the `ashlarlabs` reference project** (`/Users/wkrause/development/personal/ashlarlabs`, esp. `docs/plans/2026-05-22-ashlar-mvp-design.md` and `docs/plans/2026-05-24-phase4-slack-connector-implementation.md`). Key patterns to carry over and adapt:
- **Out-of-process HTTP connectors** (separate binaries/containers, "the API is the trust boundary," connectors hold no DB credentials).
- **Shared-secret → OAuth client-credentials** auth upgrade path for connector→core.
- **Capture (automatic, non-discretionary) vs. promotion (human/agent-gated)** separation.
- **Two-sided contract tests** to catch silent wire-format drift between core and out-of-tree connectors.
- **Signed outbound webhooks + a published `noun.verb` event catalog** for extensibility.
- **Schema-as-data**: built-in types + tenant-defined catalog types + plugin-declared **namespaced properties** (`plugin.<id>.<key>`) + tenant vocabulary overrides.
- **Identity-resolver / late-binding** pattern (ingest hot, resolve identity later, corrections re-paint history non-destructively).

---

## 2. Background: what Customer360 is today (grounding facts — don't rediscover these, build on them)

**Stack & scale.** Go 1.25 backend (~189K LOC, ~540 files, 28 `internal/` packages), React 19 + TypeScript + Vite frontend (~79K LOC, ~290 files), PostgreSQL 17 + pgvector, sqlc + pgx/v5, golang-migrate (73 migrations). Five deployable binaries: `api`, `sync`, `ai-worker`, `mcp-server`, `insights-agent`. Currently GKE + ArgoCD + GCP (Vertex AI, Cloud SQL, GCS), heavily GCP-coupled.

**It aggregates CRM/CS data** from Salesforce, Zendesk, Gong, Google (Gmail+Calendar), Asana, and Slack into a unified Postgres model, runs an AI pipeline over it, and serves a CSM/RevOps web app.

**The generalizable core (~80%, horizontal to any B2B CS/RevOps team):**
- **Data model** — `companies`/accounts, `end_users`/contacts, `opportunities` + line items, a source-agnostic `interactions` wrapper (`source_type` ∈ gong_call/gmail_email/zendesk_comment/calendar_event/activity_log) with `interaction_chunks` (per-chunk sentiment + 1536-d pgvector embeddings), `account_goals` (+ `goal_activity_links` with evidence strength), `account_teams`, `tasks`, `activity_logs` (+ configurable `activity_types` with custom fields), renewals fields, `triggers`. Extension via `custom_fields` JSONB throughout. See `db/migrations/001_baseline.up.sql`, `db/migrations/055_create_account_goals.up.sql`, `db/migrations/035_create_account_teams.up.sql`, and `db/queries/*.sql`.
- **Sync engine** — cursor-based incremental sync with a **field-mappings abstraction** (`db/queries/field_mappings.sql`, `field_mappings.customer_id` already exists, default `'solo-io'`), transactional cursor advance, distributed locking. `internal/sync/engine.go`. Per-source syncers are currently *in-process* and each follows its own pattern (no shared `Connector` interface) — a key refactor target.
- **AI pipeline** — chunking → embeddings (Vertex) → sentiment (Claude) → aggregated **account health/churn scoring** via a materialized view with recency-weighted, source-weighted sentiment and a linear-regression trend slope. `internal/ai/`, `db/queries/sentiment_reporting.sql`. Model-provider abstraction is incomplete (Vertex/Anthropic semi-hardcoded).
- **Automation** — SQL-fragment-based trigger engine with state tracking, rate limiting, and an async retry queue for actions (Slack post / field mutation / agent call). `internal/triggers/engine.go`.
- **MCP server** — ~59 tools exposing the platform to AI agents (account query, health/risk, goals, teams, tasks, activity logs, portfolio segmentation). `internal/mcp/`. This is a strong **AI-native / agent-ready** differentiator.
- **Other horizontal features** — bulk email campaigns (view-targeted, quota-limited), an insights agent, a digest homepage.

**The Solo-specific coupling (~15-20%, to excise or abstract):** see §1.1. Mostly contained in identifiable packages/config; the `bugreport`/`snapshot`/`environments` cluster and the Hivemind/Account360 GTM layer are the deepest.

**The single biggest technical gap: multi-tenancy is essentially absent.** `users.tenant_id` exists (migration 022, default `'solo-io'`) and rides in JWT claims, but there is **zero row-level tenant scoping** — a grep for `WHERE ... tenant_id` across all queries returns nothing. Core tables scope by `company_id` only; all users in a deployment see all accounts. Integration credentials are **deployment-global**, not per-tenant. There is no org provisioning / self-serve onboarding (admin is hardcoded via migration 042). Today this is a single-org internal tool. **Self-hostable single-tenant is weeks away; true multi-tenant SaaS is a months-long re-architecture** — and that re-architecture is the heart of this plan.

---

## 3. Deliverable Part 1 — Technical Productization Plan

Answer each of the following with concrete, sequenced, estimated recommendations. Ground every claim in the codebase (cite files) and in the ashlarlabs reference where relevant.

**3.1 Multi-tenancy architecture (the central question).**
- Choose and justify an isolation model: **row-level (shared schema + `tenant_id` + Postgres RLS)** vs. **schema-per-tenant** vs. **database-per-tenant** — and whether a hybrid (pooled by default, dedicated for enterprise) is right. Weigh blast radius, noisy-neighbor, per-tenant backup/restore, cost-per-tenant, and operational complexity.
- **pgvector implications** of each model (index sizing, recall, per-tenant ANN performance, shared vs. partitioned indexes).
- Tenant context propagation end-to-end: request → auth → query layer (sqlc + pgx), background workers, sync cursors, AI job queues. How is a missing tenant filter made *impossible* (RLS as a backstop vs. app-layer discipline)? Specify the **cross-tenant-leak test strategy**.
- **Per-tenant integration credentials & secrets**: how each tenant connects *their* Salesforce/Zendesk/Gong/Google/Slack; encrypted-at-rest credential storage; secret-manager design; OAuth-app-per-tenant vs. shared-app-with-per-tenant-tokens.
- Tenant lifecycle: provisioning, suspension, export, hard-delete (GDPR), data residency/region pinning.
- Estimate the effort to retrofit tenancy onto the existing 70+ tables and all query paths.

**3.2 Open-source UI ↔ commercial SaaS core (the second central question).**
- Draw the exact **OSS / commercial boundary**. What ships open (frontend? connector SDK? schema? a "community" single-tenant core?) and what stays closed/hosted (multi-tenant control plane, billing, the managed AI pipeline)? Beware giving away the moat or, conversely, an "open" UI that's useless without the closed core.
- **License analysis**: MIT/Apache (max adoption) vs. AGPL vs. source-available (BSL/SSPL/Elastic/FSL). Tie the choice to the threat model (a competitor or hyperscaler hosting your UI) and to contributor/adoption goals. Recommend one, with reasoning and precedent.
- How does an OSS UI **authenticate to and talk to** the hosted multi-tenant API (token model, tenant selection, CORS, versioned public API)? Can the same UI run against a self-hosted core, and do you want it to?
- Theming / white-label, extension points in the UI, the contribution model, and how you keep a published API stable enough for an external UI without freezing the core.
- Survey precedents for "open-source UI / commercial backend" and open-source CRMs (e.g. Twenty, EspoCRM, others you find) — what worked, what didn't.

**3.3 Plugin / connector architecture.**
- Specify a connector model adapting ashlarlabs: out-of-process HTTP connectors, a typed connector↔core contract, capture-vs-promotion, contract tests, signed webhooks + event catalog. Define the **connector SDK** and authoring DX.
- Provide a concrete plan to **refactor the existing in-process syncers** (`internal/salesforce`, `zendesk`, `gong`, `google`, `asana`, `slack`) into this model behind a shared interface, preserving incremental-cursor and field-mapping behavior. What's the migration order and the risk?
- How `field_mappings` (already per-`customer_id`) generalizes to per-tenant connector configuration. Marketplace/third-party connectors as a later phase — what foundations to lay now.

**3.4 Decoupling the Solo specifics.** Produce an itemized inventory (build on §1.1 and §2) with a verdict per item — **delete / abstract-into-plugin / keep-and-generalize** — plus sequencing. Cover `internal/bugreport`, `internal/snapshot`, environments/cluster-capacity, Hermes escalations, Hivemind/Account360/Meridian, Salesforce custom-field assumptions, and all hardcoded config defaults. Where a subsystem is kept, default to **refactoring in place**; call out the few cases (if any) where a *rewrite* is the better technical call per §1.2.

**3.5 AI pipeline as a product.** Generalize chunking/embeddings/sentiment/health-scoring; introduce a **model-provider abstraction** (Vertex/OpenAI/Anthropic/local) with per-tenant config and BYO-key; define the per-tenant **cost model** and guardrails. Make the case for the **MCP/agent-ready surface** as a first-class, differentiating product feature. Note the Jan-2026 knowledge cutoff: verify the current state of MCP/agent tooling adoption rather than assuming.

**3.6 Data-model generalization.** How custom fields (JSONB), **tenant-defined catalog types** (schema-as-data, per ashlarlabs Tier-2), and **namespaced plugin properties** let tenants and plugins extend the model without forks or per-tenant migrations. Generalize the Solo-flavored `assets`/product/renewal concepts.

**3.7 Packaging, deployment, and de-clouding.** De-couple from GCP (Vertex → provider abstraction, Cloud SQL → any Postgres+pgvector, GCS → S3-compatible). Container/Helm strategy for the five services; what the **hosted control plane** needs (provisioning, billing, metering, observability) vs. the **self-hostable community edition**. CI/CD.

**3.8 Refactor roadmap.** A phased plan with **effort/time estimates and team-size assumptions**: define the thinnest "walking skeleton" (single connector + multi-tenant core + OSS UI shell + one AI capability), then the SaaS MVP, then expansion. For each subsystem give a **build-vs-rewrite** call. Identify the critical path and the top execution risks.

**3.9 Security & compliance for multi-tenant SaaS.** Tenant-isolation testing, secret management, audit logging (the repo has `internal/audit`), and the realistic path to SOC 2 / the controls a first enterprise buyer will demand.

---

## 4. Deliverable Part 2 — Market & Competitive Analysis

**4.1 Category & TAM.** Define the category (customer-success platform / CS-ops / RevOps data layer) and size it (TAM/SAM/SOM) with sources and assumptions. Note category headwinds/tailwinds (consolidation, AI disruption, CS budget trends).

**4.2 Competitive landscape.** Profile incumbents and challengers — at minimum **Gainsight, Totango (Totango+Catalyst), ChurnZero, Vitally, Planhat**, plus newer/AI-native entrants (e.g. Velaris, Staircase/Stairway, Churnkey, and any current ones you find). For each: target buyer, positioning, pricing model if discoverable, AI capabilities, and key strengths/weaknesses. Verify pricing/claims; flag recency given the Jan-2026 cutoff.

**4.3 The open-source / dev-tool adjacency.** Examine open-source CRMs and CS tools (Twenty, EspoCRM, others) and "open-source UI + commercial backend" plays in adjacent categories. What does open-source actually buy in *this* category (distribution, trust, bottoms-up adoption) and what are the failure modes?

**4.4 The AI-native wedge.** Where do incumbents genuinely fall short on AI (vs. marketing claims)? Is "**AI-native CS data platform, agent/MCP-ready, with quantitative relationship health from real interaction data**" a durable wedge or fast-becoming table stakes? Be skeptical and current.

**4.5 ICP & beachhead.** The original tool was built **by technical CSMs, for a technical/infra/dev-tools company**, integrating engineering-flavored sources (Gong calls, support tickets, even product telemetry). Evaluate the hypothesis that the **beachhead is technical-product / infra / dev-tools / PLG B2B companies with technical CSMs** — underserved by Gainsight-style suites. Define the beachhead ICP, the expansion path, and why they'd adopt and switch.

**4.6 Pricing & packaging.** Norms in the category (per-seat, per-managed-account, ARR-based, usage/AI-metered). What the **OSS-UI + SaaS-core hybrid** implies for monetization, the free→paid boundary, and the open-core conversion motion.

**4.7 Differentiation thesis & risks.** State the sharp one-paragraph thesis for why this wins. Then attack it: build-vs-buy pressure, incumbents bolting on AI, the "spreadsheet/CRM-is-good-enough" alternative, GTM cost of a crowded category, and the cold-start/data-network problem. Light-touch GTM implications (channel, design-partner motion) only insofar as they bear on viability.

---

## 5. Method, sources, and output

**5.1 Read first (technical grounding):** `CLAUDE.md`, `README.md`, `AGENTS.md`, `docs/architecture.md`, `docs/data-model.md`, `docs/data-sources-overview.md`; `db/migrations/001_baseline.up.sql` and the migration list; `db/queries/` (esp. `field_mappings.sql`, `sentiment_reporting.sql`, `renewals.sql`); `internal/sync/engine.go`, `internal/config/config.go`, `internal/auth/`, `internal/mcp/`, `internal/ai/`, `internal/triggers/engine.go`; `web/src/pages/` + `web/src/api/`. For the prior (set-aside) strategy: `docs/plans/2026-03-28-modular-cs-framework-design.md`. For plugin patterns: `/Users/wkrause/development/personal/ashlarlabs/docs/plans/2026-05-22-ashlar-mvp-design.md` and `.../2026-05-24-phase4-slack-connector-implementation.md`.

**5.2 Market research:** use web search/fetch; cite every external claim; prefer primary sources (vendor pricing pages, G2/analyst data, funding/news); timestamp findings and flag anything that may have changed since the Jan-2026 cutoff.

**5.3 Rigor:** adversarially verify your top conclusions (especially the multi-tenancy effort estimate, the reuse-vs-rewrite calls, the AI-wedge durability, and the beachhead hypothesis) before presenting. Where you're uncertain, say so and state what evidence would resolve it.

**5.4 Output structure:**
1. **Executive summary** with an explicit go / no-go framing and the 3-5 decisions that matter most.
2. **Part 1 — Technical productization plan** (§3), ending in the phased roadmap with effort estimates.
3. **Part 2 — Market & competitive analysis** (§4), ending in the differentiation thesis.
4. **Consolidated risk register** — technical + market (plus a brief IP/employment sanity-check line; ownership is settled, so this is a check, not a top risk), each with likelihood, impact, and mitigation.
5. **Open questions / decisions needed** before committing.

**5.5 Tone:** specific, quantified, sourced, and honest. No hype. A skeptical reader should finish convinced the analysis is real.
