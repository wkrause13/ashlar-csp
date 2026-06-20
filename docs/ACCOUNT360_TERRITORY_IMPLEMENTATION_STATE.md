# Account360 Territory — Implementation State (Handoff)

**Last updated:** 2026-02-21. Use this when continuing with a new agent/session.

---

## Behavior contract (do not regress)

Before changing Territory UI or data flow, read this. Preserve all of the following.

1. **Exclude customers checkbox**
   - **Checked:** (a) Left-panel account list = prospects only (API called with `excludeCustomers: true`). (b) Active Pipeline by Account list = only accounts that appear in that left-panel list (filter endpoint-2 rows by `territoryIdSet` / `territoryNameNormalizedSet`). So customers (e.g. PayPal) do not appear in either the finder or the pipeline list.
   - **Unchecked:** (a) Left-panel account list = prospects + customers. (b) Active Pipeline by Account list = all rows from endpoint 2 (no filter). So pipeline list matches rep totals and includes customers. Do not filter by left-panel list when unchecked.
   - Changing pipeline list logic must keep both behaviors; do not make the checkbox affect only one of (a) or (b).

2. **Top panels**
   - Exactly 5 cards: Active Pipeline, MQLs & Signals, Avg Engagement, Needs Activity, Actions Due. No 6th “Pipeline Forecast” card in the top row.
   - Pipeline Forecast by Stage (bar + 8 stage tiles) is always visible in one card directly below the 5 cards. It is not collapsible and not behind a click.

3. **Detail popdowns**
   - Clicking a top card opens that card’s detail; clicking it again closes it. Only one detail open at a time. All details start closed on load (`activeDetail` initial `null`).
   - The block that contains the detail panels is hidden when no card is selected (`activeDetail ? "" : "hidden"` on the wrapper).

4. **Empty-state fallback**
   - If the accounts API is called with `excludeCustomers: false` and returns 0 records, the frontend retries with `excludeCustomers: true` so the left panel does not go empty.

5. **Pipeline list source**
   - When endpoint-2 data exists, use it for Active Pipeline by Account. When filtering by exclude-customers (checked), filter those rows by the current left-panel account set. When not filtering (unchecked), use all endpoint-2 rows. Fallbacks (opportunities / account rollup) only when endpoint-2 has no rows.

---

## Future revisit: panel calculation design

**Intent:** After all Territory data and visuals are in place, revisit each panel’s **calculation logic and design** for alignment with product/stakeholders. Do not block current implementation on this.

- **Shelf Life (Contract 3):** Current implementation uses stage-based fixed limits (e.g. Meeting Booked 30d, Discovery 90d). Revisit: e.g. measure against **median time all deals are parked** (or similar distribution-based rule) and confirm how we want “stale” / “at risk” defined.
- **Other panels:** Apply same “revisit calculations/design” pass once data and UI are complete (MQLs/Signals, Suggested Actions, Upcoming Meetings, Activity Gaps, KPIs).

---

## Layout (Territory dashboard)

- **Route:** `/account360` (Customer360 web); first view after clicking Account360 in nav.
- **Structure:**
  1. **Left panel (fixed):** Account list by FIRE groups (Hot, Warm, Cool, Cold). Collapsible groups; search; "Exclude customers" checkbox; filters: Q Trend, Q Condition, Engagement. Accounts show chips for Qualified Condition, Qualified Trend, Engagement. Panel has overflow scroll; no cutoff.
  2. **Main area:**
     - **Header:** Territory title, subtitle, "Your territory: …", "Testing as: …" when `as_user` in URL.
     - **Top row — 5 KPI cards only:** Active Pipeline, MQLs & Signals, Avg Engagement, Needs Activity, Actions Due. Click toggles a single open detail panel (click again to close). None open by default.
     - **Always visible directly below top row:** **Pipeline Forecast by Stage** — one card with horizontal stacked bar + 8 stage tiles (Meeting Booked … Closed). Not a 6th top card; not collapsible.
     - **Detail popdowns (only when a top card is open):** Active Pipeline (account list + source messages), MQLs & Signals, Avg Engagement, Needs Activity, Actions Due. Only one open at a time; closed by default.

---

## Backend / endpoints

### Implemented and wired

- **Endpoint 1 — Pipeline forecast (stage-level):**
  - **Paths:** `GET /api/account360/territory-kpis` and `GET /api/account360/territory-pipeline-forecast` (alias).
  - **Source:** `hivemind_web` → BigQuery `sfdc_key_opportunity_append_fields`. Funnel stage order; `cachedAt` always; `owner_email` + `as_user` via Customer360 proxy.
  - **Files:** `hivemind_web/src/app/api/account360/territory-kpis/route.js`, `territory-pipeline-forecast/route.js` (re-exports), `customer360/internal/api/server.go` (proxy + `as_user` → `owner_email`), `customer360/web/src/api/client.ts` (`getAccount360TerritoryKpis` → territory-pipeline-forecast).
- **Endpoint 2 — Active pipeline by account:**
  - **Path:** `GET /api/account360/territory-accounts-pipeline?owner_email=...`
  - **Response:** `ownerId`, `ownerEmail`, `totalAccountsWithPipeline`, `rows[]` (accountId, accountName, openOpportunityCount, totalPipelineValue, topStage, lastOpportunityCloseDate), `cachedAt`.
  - **Source:** Same BQ table; Firestore TTL cache in `hivemind_web`.
  - **Files:** `hivemind_web/src/app/api/account360/territory-accounts-pipeline/route.js`, `hivemind_web/src/app/utils/firebase.js` (cache helpers), `customer360/internal/api/server.go`, `customer360/web/src/api/client.ts` (`getAccount360TerritoryAccountsPipeline`).
- **Endpoint 3 — Opportunity Shelf Life (Contract 3):**
  - **Path:** `GET /api/account360/territory-opportunity-shelf-life?owner_email=...`
  - **Response:** `thresholdDaysByStage`, `rows[]` (opportunityId, opportunityName, accountId, accountName, stage, amount, daysInCurrentStage, stageLimitDays, status, currentStageLastReached, lastOpportunityCloseDate; optional lastInNeedsActivity, daysPastNeedsActivity, needsActivityComplianceBad), `cachedAt`.
  - **Source:** BQ `sfdc_key_opportunity_append_fields`; join to `sfdc_key_prospect_append_fields` by AccountId + owner for needs-activity (max ProspectLastInNeedsActivity where ProspectStatus = “Needs Activity”; needsActivityComplianceBad when daysPastNeedsActivity ≥ 14). Firestore TTL cache `territory_shelf_life_cache`.
  - **Files:** `hivemind_web/src/app/api/account360/territory-opportunity-shelf-life/route.js`, `hivemind_web/src/app/utils/firebase.js` (get/setTerritoryShelfLifeCache), `customer360/internal/api/server.go`, `customer360/web/src/api/client.ts` (`getAccount360TerritoryOpportunityShelfLife`). Territory page uses endpoint when available; when row has `needsActivityComplianceBad` true, shelf-life status is Stale. Fallback to entities-based shelf life when endpoint empty.
- **Endpoint 4 — Inbound MQLs & Signals (Contract 4):**
  - **Path:** `GET /api/account360/territory-mqls-signals?owner_email=...&window_days=30`
  - **Response:** `windowDays`, `mqlCount`, `signalCount`, `rows[]` (prospectId, accountId, accountName, contactOrLeadName, role, signalDate, signalType, signalSummary, productTags, source, score; optional prospectStatus, prospectLastInNeedsActivity, prospectLastOutOfNeedsActivity, daysPastNeedsActivity), `missingFields[]`.
  - **Source:** BQ **sfdc_key_prospect_append_fields** (person-level), scoped by ProspectOwnedById. Optional **Slack signals**: when `HIVEMIND_BQ_SLACK_SIGNALS_TABLE` (or `SLACK_SIGNALS_TABLE`) is set to a BQ table/view (e.g. gtmo_transforms Slack context), owner-scoped Slack rows are merged; a light LLM (`gpt-4o-mini`, same as Activity) summarizes Slack rows via `summarizeSlackRows()`. Slack rows have `signalType: 'slack'`, `source: 'slack'`, `actionTypeLabel: 'Slack'`. Territory UI shows Slack with a distinct badge.
  - **Alignment doc:** `customer360/docs/ACCOUNT360_TERRITORY_MQL_SIGNALS_DATA_AND_DESIGN.md` — what we use vs what design expects; Slack treated like Gong/email as first-class signal with LLM summarization (§10).
  - **Files:** `hivemind_web/src/app/api/account360/territory-mqls-signals/route.js`, `customer360/internal/api/server.go`, `customer360/web/src/api/client.ts` (`getAccount360TerritoryMqlsSignals`). Territory page uses endpoint for card counts and detail list when available.
- **Endpoint 6 — Upcoming Meetings (Contract 6):**
  - **Path:** `GET /api/account360/territory-upcoming-meetings?owner_email=...&days=7` (or `as_user`, default `days=7`).
  - **Response:** `windowDays`, `rows[]` (meetingId, subject, activityDate, accountId, accountName, meetingType, prepNotes).
  - **Source:** **Customer360** (tasks DB) via `ListTasksFiltered`; not proxied to hivemind_web. Filters: open tasks, due in [now, now+days], meeting-like titles; maps to Contract 6 shape.
  - **Files:** `customer360/internal/api/territory_handlers.go` (`handleTerritoryUpcomingMeetings`), `customer360/internal/api/server.go` (route registration), `customer360/web/src/api/client.ts` (`getAccount360TerritoryUpcomingMeetings`). Territory page uses endpoint when `asUser`/user email is set; fallback to client-side task filtering when endpoint unused or returns empty.
- **Endpoint 7 — Activity Gaps & Stale Accounts (Contract 7):**
  - **Path:** `GET /api/account360/territory-activity-gaps?owner_email=...` (or `as_user`).
  - **Response:** `rows[]` (accountId, accountName, daysSinceLastActivity, pipelineValue, fireScore, qualifiedRecency, stale), `thresholds` (staleActivityDays: 14, highRiskDays: 30). Stale = days_since_last_activity >= 14 (simple threshold). The composite/median staleness model applies to **Opportunity Shelf Life** (Contract 3), not here.
  - **Source:** **Customer360** handler fetches owner-scoped accounts from hivemind `/api/accounts` and optional pipeline; derives days and sets stale by threshold. Not proxied.
  - **Files:** `customer360/internal/api/territory_handlers.go` (`handleTerritoryActivityGaps`), `customer360/internal/api/server.go` (route registration), `customer360/web/src/api/client.ts` (`getAccount360TerritoryActivityGaps`). Territory page uses endpoint when owner is set; fallback to client-side derivation from account records when endpoint unused or returns empty.

### Proxy behavior (Customer360 → hivemind_web)

- For territory/owner routes, `as_user` query param is mapped to `owner_email` (or `ownerEmail`/`user_email` where applicable). Session user email used when param missing.
- Registered proxy paths: `/api/account360/accounts`, `/api/account360/territory-kpis`, `/api/account360/territory-pipeline-forecast`, `/api/account360/territory-accounts-pipeline`, `/api/account360/territory-opportunity-shelf-life`, `/api/account360/territory-mqls-signals`, `/api/account360/owner`.

---

## Frontend (Territory page)

- **File:** `customer360/web/src/pages/account360-territory.tsx`
- **Data:** `getAccount360TerritoryKpis(asUser)` → KPI + `pipelineByStage` (for Pipeline Forecast panel). `getAccount360TerritoryAccountsPipeline(asUser)` → pipeline-by-account rows. Account list from `getAccount360Accounts(..., { excludeCustomers, ownerEmail/unscoped })`. Fallback when pipeline endpoint empty: account rollup or opportunities-based list; pipeline rows filtered to left-panel territory (ID/name match).
- **Behavior:** See “Behavior contract (do not regress)” above. Exclude-customers empty-state fallback: if include-customers fetch returns 0 records, retry with `excludeCustomers: true` so list doesn’t disappear.

---

## Contracts and next work

- **Needs Activity panel (Meridian-style):** Account-level view: one row per account with ≥1 prospect in "Needs Activity". Columns: Account (name + status line), Recency, Addressable (TBD), Signals, Score (FIRE or TBD), Trend (TBD). To calculate later: Addressable TAM/whitespace, composite priority Score, Trend momentum.
- **Signed off:** Endpoint 1 (Pipeline forecast). Endpoint 2 (Active pipeline by account). Endpoint 3 (Opportunity Shelf Life). Endpoint 4 (MQLs & Signals). Contract 6 (Upcoming Meetings). Contract 7 (Activity Gaps) implemented and in use.
- **Docs:** `customer360/docs/ACCOUNT360_TERRITORY_ENDPOINT_CONTRACTS.md` — Contract 5 (Suggested Actions) not yet implemented (AI work deferred); build order and field maps are in that file.
- **gtmo_transforms:** Stage normalization and funnel order (Meeting Booked → Closed) and BQ model `sfdc_key_opportunity_append_fields` are the source of truth; no new dbt models were added for E1/E2.

---

## Key file list

| Purpose | Path |
|--------|------|
| Territory page UI | `customer360/web/src/pages/account360-territory.tsx` |
| API client (KPI + pipeline-by-account) | `customer360/web/src/api/client.ts` |
| Account360 proxy + routes | `customer360/internal/api/server.go` |
| Territory KPIs + forecast (BQ) | `hivemind_web/src/app/api/account360/territory-kpis/route.js` |
| Forecast route alias | `hivemind_web/src/app/api/account360/territory-pipeline-forecast/route.js` |
| Pipeline by account (BQ + cache) | `hivemind_web/src/app/api/account360/territory-accounts-pipeline/route.js` |
| Opportunity shelf life (BQ + cache) | `hivemind_web/src/app/api/account360/territory-opportunity-shelf-life/route.js` |
| MQLs & signals (BQ) | `hivemind_web/src/app/api/account360/territory-mqls-signals/route.js` |
| Territory upcoming meetings + activity gaps (Customer360) | `customer360/internal/api/territory_handlers.go` |
| Territory + pipeline + shelf life cache | `hivemind_web/src/app/utils/firebase.js` |
| Full-bleed layout for /account360 | `customer360/web/src/components/layout.tsx` |
| Endpoint contracts | `customer360/docs/ACCOUNT360_TERRITORY_ENDPOINT_CONTRACTS.md` |
| Stale model (shelf life) | `customer360/docs/ACCOUNT360_TERRITORY_STALE_MODEL.md` |

- **UI → data map:** `customer360/docs/ACCOUNT360_TERRITORY_UI_DATA_MAP.md` — maps Meridian Territory screenshot elements to data sources and marks what we have vs data holes (Contracts 3–7).

Use this doc plus the endpoint contracts, the UI data map, and the territory page component to continue work (e.g. Contract 3–7 backend + UI) in a new session.
