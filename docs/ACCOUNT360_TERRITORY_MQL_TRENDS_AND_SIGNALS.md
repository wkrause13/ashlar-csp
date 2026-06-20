# Account360 Territory: MQL Trends View & Granular Signals Panel

## 1. MQL Panel → Trends View (when you click "MQLs & Signals" at the top)

**Current behavior:** The panel shows a flat list of individual MQL/signal rows (Inbound MQLs & Signals Across Territory).

**Desired behavior:** When you click the MQLs & Signals card, the view should **prioritize territory trends**:

- **Stacked bar chart** of MQLs over time:
  - **Time buckets:** Weekly, quarterly, or yearly (user-selectable).
  - **Stack segments:** By **MQL type** (Explicit MQL, Implicit MQL) and by **interest** (e.g. Agentic, Cloud Connectivity — from `ProspectInferedInterest` / product tags).
- Data source: Same BQ table as today (`sfdc_key_prospect_append_fields`), with an **aggregation** query (or frontend aggregation from existing rows) to produce counts per bucket × type × interest.

**Implementation approach:**

- **Option A (recommended):** New API endpoint, e.g. `GET /api/account360/territory-mqls-trends?owner_email=...&bucket=week|quarter|year`, that runs a BQ query grouping by date bucket, `ProspectMQLDesignation` (explicit/implicit), and `ProspectInferedInterest` (normalized to "Agentic" vs "Cloud Connectivity" or similar). Returns `{ buckets: [ { period, explicitMql, implicitMql, agentic, cloudConnectivity, ... } ] }` for the stacked chart.
- **Option B:** Frontend aggregates the existing `territory-mqls-signals` rows by week/quarter/year and by `actionTypeLabel` / productTags; works for smaller windows but may miss data if the list is capped (e.g. 200 rows).
- **Interest mapping:** Map BQ `ProspectInferedInterest` (e.g. "Gloo Mesh", "kagent agentgateway") to categories "Agentic" vs "Cloud Connectivity" in the API or UI.

The **list** of recent MQLs/signals can remain below the chart or in a tab so users still see granular rows.

---

## 2. Granular Signals Panel: Slack + Email

**Goal:** A panel (or sub-view) that surfaces **more granular signals**: Slack messages/threads and **email responses**, restricted to **non–solo.io** participants (external only).

### 2.1 Slack

- **Data in BQ (hivemind_dev):** Tables/views exist in gtmo_transforms: e.g. `solo_cse_slack_context`, `all_slack_messages`, `all_slack_threads`, `cse_slack_support`. The territory-mqls-signals route already supports merging Slack via **HIVEMIND_BQ_SLACK_SIGNALS_TABLE** (e.g. `dataset.solo_cse_slack_context`).
- **Filter:** Only include Slack threads/messages where the **author/participant is not @solo.io** (external). The `solo_cse_slack_context` view joins CSE Slack support data; we need to ensure the query (or view) filters to external authors, or add a filter in the API.
- **Limitation:** The Slack signals table must expose `owner_id` (or equivalent) for territory scoping and a way to exclude solo.io authors; schema may need a column or the view may need to expose "external only" or author domain.

### 2.2 Email

- **Current state:** In this workspace there are **no** BigQuery tables in **hivemind_dev** for Gmail or generic "email responses". Email data lives in:
  - **Customer360 (Postgres):** Gmail sync, activity logs (customer360).
  - **Outreach (BQ):** e.g. `outreach_dev.mailings` (Outreach mailings), not raw inbox responses.
- **Implication:** To show "email responses" in a BQ-backed territory panel we would need either:
  - A **new BQ table/view in hivemind_dev** that receives email response data (e.g. from a sync job from Customer360 or from an email ingestion pipeline), or
  - The granular signals panel to **call Customer360** for email data (if an API is added that returns external-only email responses by account/owner).
- **Limitation:** "Emails in BigQuery (hivemind_dev)" are not present today for this use case; the data exists in the database (Customer360 Postgres) but not in hivemind_dev BQ. So we can:
  - **Document** that Slack can be wired once the Slack table/view exposes owner and external-only filter; email would require either a BQ load of email responses into hivemind_dev or a separate API from Customer360.
  - **Implement** the Slack part when the BQ schema/env is confirmed; **stub or hide** the email section until one of the above is in place.

---

## 3. Implementation status

- **MQL trends:** Implemented. Customer360 registers `GET /api/account360/territory-mqls-trends` and proxies to hivemind_web with `owner_email` (and optional `bucket`, `window_days`). Territory page shows a stacked bar chart at the top of the MQLs & Signals panel with bucket selector (week / month / quarter / year) and segments by type (Explicit / Implicit) and interest (Agentic / Cloud Connectivity / Other). Data from hivemind_web BQ aggregation (`sfdc_key_prospect_append_fields`).
- **Granular Slack/email:** Documented above. Slack can be merged into territory-mqls-signals when `HIVEMIND_BQ_SLACK_SIGNALS_TABLE` is set; filter to non–solo.io participants where schema supports it. Email responses are not in hivemind_dev BQ; require BQ load or Customer360 API for this panel.

---

## 4. Summary

| Item | Data source | Status / limitation |
|------|-------------|---------------------|
| MQL trends (stacked bar by week/quarter/year, by type and interest) | BQ `sfdc_key_prospect_append_fields` (aggregation) | Implemented: territory-mqls-trends API + stacked bar chart and bucket selector in MQL panel. |
| Slack in granular panel | BQ (e.g. `solo_cse_slack_context`) via `HIVEMIND_BQ_SLACK_SIGNALS_TABLE` | Implementable if table has owner + external-only filter; filter to non–solo.io participants. |
| Email in granular panel | No BQ table in hivemind_dev for email responses today | Not in BQ; data in Customer360 Postgres. Either load email into BQ (hivemind_dev) or add a Customer360 API for external email responses. |
