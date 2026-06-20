---
name: project_c360_productization_venture
description: Plan to fork customer360 into an independent commercial product (multi-tenant SaaS core + OSS UI); founder owns the IP
metadata: 
  node_type: memory
  type: project
  originSessionId: d5108daf-aed7-4513-877a-c3308f08dd6b
---

Will is exploring forking customer360 from a Solo.io-internal CS tool into an independent, marketable commercial product. As of 2026-06-20 this is at the "first-pass analysis → research prompt" stage.

Locked-in decisions:
- **Independent venture**, not affiliated with the Solo.io brand. **Will owns all the IP outright** — there is **no clean-room / no-copy constraint**; reuse and refactor the existing code freely. Remove Solo specifics only because they're branding, depend on Solo internal systems (Hivemind/Hermes/BigQuery), or don't generalize (Istio/Gloo bugreport+snapshot parsers, k8s "environments", Account360/Meridian GTM layer) — not for legal reasons.
- Target architecture: **multi-tenant SaaS core data platform + open-source UI**. (Biggest technical gap today: tenancy is absent — `users.tenant_id` exists but zero row-level scoping; integration creds are deployment-global.)
- **Start fresh** on strategy — do NOT anchor on the prior single-tenant-framework doc `docs/plans/2026-03-28-modular-cs-framework-design.md`.
- Reuse plugin-architecture ideas from `/Users/wkrause/development/personal/ashlarlabs` (out-of-process HTTP connectors, capture-vs-promotion, contract tests, signed-webhook event catalog, schema-as-data, identity late-binding).
- Research priorities: **technical productization plan + market/competitive analysis** (less on pricing/GTM).

Deliverables produced (all under docs/plans/, 2026-06-20):
- `…-research-prompt.md` — the research-agent briefing/spec.
- `…-research-findings.md` — verified market+precedent research (deep-research workflow). KEY: Gainsight shipped MCP Apr 2 2026 → the MCP/agent angle is no longer a moat; durable wedge = quantitative interaction-data health scoring + technical-CSM/dev-tools beachhead + openness. No defensible TAM number survived verification.
- `…-technical-productization-plan.md` — codebase-grounded Part 1 plan (7-analysis + 3-critique workflow). HEADLINE: ~125–185 engineer-weeks / ~14–20 months for 3–4 engineers to a multi-tenant SaaS MVP + OSS-UI launch. Verdict: RETROFIT not rewrite. Critical path = RLS retrofit + the 41 `db.New` connection-scoping sites + a from-scratch DB-backed leak-test platform (today only 1 of 182 test files hits a real DB). #1 risk: app connects as the table-OWNER role which silently bypasses RLS (+ 5 trigger funcs do un-scoped cross-row DML + the trigger scheduler fires cross-tenant ACTIONS). License: AGPL + enterprise carve-out (Twenty model); OSS core = single-tenant running RLS-as-default-tenant (one build, no data-layer fork).

Still open: Part 2 business/GTM was de-prioritized; market half lacks a defensible TAM; pricing/packaging not yet done.

**Locked design decisions (2026-06-20):**

**Technology:**
- **Go backend (no TS rewrite)** — locked after extensibility analysis. Rewrite cost (6-9 mo) doesn't justify benefit; Go's operational superiority (single binary, goroutines, lower memory) + extensibility bridge approach wins.

**Multi-tenancy:**
- **RLS (not schema-per-tenant)** — locked after codebase-grounded analysis. Schema-per-tenant rejected due to sqlc incompatibility and higher complexity (34-51 ew vs 28-43 ew).

**Extensibility:**
- **Hybrid approach** — RLS for core + per-tenant extension schemas (`company_<uuid>_ext`) for AI-generated custom objects. Bridges TS extensibility benefit without TS rewrite cost.

**Feature scope:**
- **Bidirectional Salesforce write-back IS in v1** — adds ~12–20 ew (total 41-58 ew vs 26-38 ew read-only)
- **`doc_chunks` is per-tenant** — NOT a shared global KB (recall correctness defect under global HNSW)
