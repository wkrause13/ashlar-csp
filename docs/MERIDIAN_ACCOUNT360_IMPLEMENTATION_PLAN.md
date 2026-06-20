# Meridian (Account360) Integration — Implementation Plan

**Version:** 1.0  
**Date:** February 16, 2026  
**Status:** Phase 1.1 implemented; Phase 1 runbook and 1.2/1.3 documented; Phase 3 and Phase 4 (deep-dive views) implemented. Proceed to Phase 1 checks then Phase 2 as needed.  
**Scope:** Integrate the Meridian application concept into the existing customer360 web app as a new navigation entry "Account360" with a dashboard backed by existing and net-new data/API, avoiding duplication of source of truth between pgvector/BigQuery.

---

## 1. Goal and Scope

- **Goal:** Add a left-hand navigation item (with icon) titled **Account360** in the customer360 web app. Clicking it opens a dashboard that realizes the Meridian concept described in `tmpy/MERIDIAN-DESIGN-RECORD.md` and prototyped in `tmpy/meridian-app (2).jsx`.
- **Constraints:**
  - **Source of truth:** BigQuery (data lake) is the source of truth. pgvector (customer360 PostgreSQL) may be used only as a **cache** or **operational index** for search/UX, not as a replica of analytical truth.
  - **Account360 data sourcing:** Hivemind is the source of truth for Account360 account/territory and GTM data. Account360 gets that data **only from the Hivemind Web API**; customer360 does not read BQ for Account360.
  - **Net-new tables pipeline:** Any net-new tables required for this implementation must go through **gtmo_transforms** (dbt → BQ) and then a **hivemind_web integration step** (read from BQ, expose via API or cache) before customer360 Account360 can consume them. **Prefer placing net-new models in** `gtmo_transforms/models/hivemind_web_support/` (or a subfolder). Do not assume new APIs in hivemind_web without ensuring the underlying BQ objects exist and hivemind_web has integrated them.
  - **User scoping and browser load:** Account360 must show only accounts scoped to the **logged-in user** (using email as identifier; see Section 8.5). Never load 12K+ account details into the browser; use server-side scoping, pagination, list-only payloads, and lazy load of detail. See Section 8.5 for integration points and panel design.
  - **customer360 ↔ hivemind_web:** customer360 communicates with hivemind_web **via API** only. A **customer360-scoped API key** (e.g. header `x-api-key`) will be used to allow customer360 access to Account360-relevant endpoints. Caching (if needed) can be in pgvector (customer360) or another store; BQ remains source of truth.
  - **Reuse:** Prefer existing utilities, APIs, and models in customer360, hivemind_web, and gtmo_transforms.
  - **Gaps:** Identify what must be added in gtmo_transforms, customer360 API, or elsewhere.

This document is a **reference implementation plan** only — no code is produced here.

---

## 2. Meridian Concept Summary (from tmpy/)

### 2.1 Purpose

Meridian is a **territory-level account intelligence** experience: portfolio overview (territory) and single-account command center (account dashboard), with KPIs, pipeline, opportunity shelf life, MQLs/signals, AI-suggested actions, meetings, activity gaps, and deep-dive views (company overview, tech stack, PPoV, account plan, contacts/influence map, sources, **Hivemind Signals**, opportunity & sentiment).

### 2.2 Key Views (from design record)

| View | Description |
|------|-------------|
| **Territory Dashboard** | KPI cards (pipeline, avg engagement, MQLs & signals, needs activity, actions due), pipeline forecast by stage, opportunity shelf life, MQLs & AI suggested actions, upcoming meetings, activity gaps |
| **Account Dashboard** | KPI strip, timeline, actions, contacts snapshot, hypotheses, intelligence feed, contact engagement, account activity, MQLs & needs activity, opportunities |
| **Company Overview** | Profile, financials, objectives, obstacles, product fit (value pyramid) |
| **Tech Stack** | Categories, AI-enriched entries, confidence, verification |
| **Solo PPoV** | Competitive positioning, hypotheses with evidence |
| **Account Plan** | Deal stages, opportunity management, SFDC sync, pricing |
| **Plan on a Page** | Executive summary builder with AI-suggested sections |
| **Contacts / Influence Map** | Org chart canvas, relationship edges, notes, persistence (prototype used browser storage) |
| **Sources** | Research document library |
| **Hivemind Signals** | **ICP scoring, web visitors, content engagement, campaign activity, signal timeline** |
| **Opportunity & Sentiment** | Product-level opportunity scoring, sentiment, deal momentum |

### 2.3 Data Shapes (prototype mock)

- **TERRITORY_ACCOUNTS:** 12 accounts with name, domain, pipeline, engagement score, etc.
- **TERRITORY_OPPS:** 14 opportunities with stage, amount, days in stage, thresholds (shelf life).
- **TERRITORY_AI_ACTIONS:** 20 actions across 10 accounts (priority, product).
- **MOCK_CONTACTS:** Contacts with priority, engagement (warm/cold/connected), engagementSignals, SFDC linkage.
- **MOCK_ACCOUNT:** Company profile, tech_stack (with category, confidence, origin, verified).
- **MOCK_HYPOTHESES:** Product-linked hypotheses with confidence and pyramid_ids.
- **Hivemind Signals (in prototype):** ICP scoring, web visitors, content engagement, campaign activity, signal timeline — conceptually aligned with “engagement history” and “signals” in hivemind/gtmo.

---

## 3. Customer360 Current State

### 3.1 Data Model (PostgreSQL + pgvector)

- **Schema:** `db/migrations/` — baseline and many incremental migrations.
- **Core tables:** `companies`, `interactions`, `interaction_chunks`, `opportunities`, `opportunity_line_items`, `end_users` (contacts), `activity_logs`, `tasks`, `renewals`, `gong_calls`, `gmail_emails`, `google_calendar_events`, `zendesk_tickets`/`zendesk_comments`, `slack_messages`, `sentiment_reporting`-related, `account_health_status` (materialized view), `environments`, `teams`, `investigations`, `docs`, etc.
- **Companies:** Rich company record with `name`, `website`, `icp_fire_label`, `icp_intent_label`, `icp_recency`, `icp_engagement_label`, `propensity_type`, `territory_name`, `owner_name`, `csm_owner`, lifecycle, custom_fields, etc. Synced from Salesforce and other sources.
- **Interactions:** Unified activity (Gong, Gmail, calendar, activity_log, Zendesk, etc.) with `company_id`, `source_type`, `source_record_id`, `occurred_at`, sentiment fields. Chunks have `embedding vector(1536)`, `search_vector` (tsvector), sentiment/urgency/topics.
- **pgvector:** Used for **embeddings** on `interaction_chunks` (and similar search_vector/vector columns elsewhere). Used for semantic search and AI features **within** customer360 — not the system of record for territory/engagement analytics that lives in the data lake.

### 3.2 Customer360 API (Go, internal/api)

- **Companies:** `GET /api/companies`, `GET /api/companies/{id}`, `PATCH`, `GET .../activities`, `.../contacts`, `.../renewals`, `.../sentiment-trends`, `.../tasks`, `.../github-issues`, `.../environments`, `.../teams`, `.../investigations`, etc.
- **Opportunities:** `GET/PATCH /api/opportunities/{id}`, line items.
- **Dashboard:** `GET /api/dashboard/csm` (CSM dashboard), filter-options for CSM/CSE/CSA/account owners.
- **Activities:** Activity logs, activity types; company activities are aggregated from interactions + activity_logs.
- **AI:** `POST /api/ai/search`, `POST /api/ai/chat`, `POST /api/ai/insights/stream`.
- **Sentiment:** Portfolio and account-level sentiment, negative/churn-risk interactions, false-positive flags.
- **Entities/Views:** Generic entity list/query/metadata for data table (companies, contacts, opportunities, assets, tasks).
- **No dedicated “territory” or “Account360” aggregate endpoints** today; no “MQLs & signals” or “opportunity shelf life” or “activity gaps” API shaped like Meridian.

### 3.3 Customer360 Web App (React, Vite, layout)

- **Layout:** `web/src/components/layout.tsx` — sidebar with `navigation` array (Home, Insights, Tasks, Renewals, Triggers, Data Explorer, Sentiment Reporting, Admin, Settings). Collapsible sidebar with icons (lucide-react).
- **Routing:** React Router; account detail under `accounts/:id/*` (Overview, People, Products, Support, Github, Opportunities, Sentiment, Details, Architecture, Environments).
- **Home:** Portfolio health, at-risk accounts, renewals pipeline, action required, etc. (CSM-focused).
- **No Account360/Meridian route or view** yet; no territory-level Meridian dashboard.

---

## 4. Hivemind_web Capabilities

### 4.1 Architecture

- **Stack:** Next.js, Firebase (Auth, Firestore), BigQuery for analytics data.
- **Data flow (from docs):** gtmo_transforms (dbt) builds tables in BQ (e.g. `hivemind_dev`). hivemind_web reads BQ for journey/cache builds and can write Firebase (e.g. `source_journey_cache`, `message_performance_trend_history`). **BQ is the data lake / source of truth** for analytical datasets.

### 4.2 API Surface

- **`/api/accounts`:** List/search accounts with FIRE score, segments, prospect summaries, bucket labels. Uses **Firebase** (`getAccounts`, `getProspectSummaries`, etc.) and can use **BigQuery** (e.g. `searchAccountsByFireScore`, `getAccountsBySegment`). Returns normalized account with `name`, `domain`, `bucket_label`, `icp_fire_label`, `qualified_trend`, etc.
- **`/api/accounts/summary`:** Prospect summaries (e.g. per-account summary).
- **`/api/accounts/scatter`:** Scatter data (e.g. for visualizations).
- **`/api/accounts/sync`:** Sync-related.
- **`/api/customer360`:** **Placeholder only** — returns stub account list/detail and `pushInsights` placeholder. Not wired to customer360 backend or BQ; kept for compatibility.
- **Admin/source-journey-cache:** Builds cache from BQ (intent conversion, pipeline, etc.) and writes Firebase.
- **Marketing / message-performance-trend:** CWM, efficiency, influenced % (from BQ + Firebase history).

So: **hivemind_web already exposes account list + FIRE/segment/summary data** from BQ/Firebase. It does **not** currently expose a formal “engagement history” or “Hivemind Signals” API in the Meridian sense; that data exists in BQ via gtmo_transforms (see below).

### 4.3 Engagement / Signals in Hivemind

- **Conceptually:** “Hivemind Signals” in Meridian = ICP scoring, web visitors, content engagement, campaign activity, signal timeline. In hivemind/gtmo, these are reflected in **qualified traffic**, **formatted_leads**, **intent/FIRE**, **browsing_context**, **solo_account_*_context** models — see Section 5.

---

## 5. Gtmo_transforms Models (BigQuery — Source of Truth)

### 5.1 Semantic Layer (account-centric context for AI/analytics)

- **`solo_account_context`:** Combines **activities** (from SFDC-style activities + next steps) with **icp_fire_aggregate_tp_wr** (fit_label, intent_label, engagement_sentiment_label, engagement_magnitude, recency, fire_label, is_customer, products). One row per account/day/context; used for “activity” + “next_step” context.
- **`solo_account_activity_context`:** Activity-type context from `solo_account_context` (last 6 months).
- **`solo_account_engagement_context`:** Next-step type from `solo_account_context` (for “next steps”).
- **`solo_account_context`** (and thus activity/engagement) is built from:
  - **activities** (SFDC + internal)
  - **real_sf_ops** + Next_Step_History__c
  - **icp_fire_aggregate_tp_wr** (FIRE, fit, intent, engagement labels, magnitude, recency)
  - **Account** (e.g. active AARR, products)

So: **Engagement/sentiment labels, magnitude, recency, and “next steps”** are already in the data lake (BQ) at account level.

### 5.2 Browsing / Traffic / Leads

- **`browsing_context`:** Aggregates **qualified_traffic** (page paths, 30-day) and **formatted_leads** (campaign history, product interest, job roles, lead sources, etc.) per account. Ideal for “web visitors, content engagement, campaign activity” in Meridian’s Hivemind Signals.
- **`qualified_traffic`** (and qualified_traffic_today, etc.): Page visits, last visit — used in **account_engagement_ds** and elsewhere.

### 5.3 Growth Engineering / FIRE / Engagement

- **`account_engagement_ds`:** Account-level engagement dataset joining **icp_fire_aggregate_tp_wr** (pipe_fire, land_fire, growth), **sfdc_key_account_append_fields**, **account_navs_from_prospects** (prospect product interest, campaign history, navigation history), **qualified_traffic** (thirty_day_page_paths). Provides **contact_navigation_history**, **thirty_day_page_paths**, **prospect_campaign_history**, **prospect_product_interest** — very close to “engagement history” and “signals” for Account360.

### 5.4 Engagement / Sentiment (gtmo)

- **`models/engagement/`:** account_content_groups, account_sentiment, sentiment_scores (and schema). More sentiment/engagement aggregates in BQ.

### 5.5 SFDC Augment / Opportunities

- **sf_augment:** real_sf_ops, opportunity sources, stage changes, pipeline, MQLs with campaign influence, etc. **Opportunity and pipeline data** for territory/account exist in BQ; stage and “shelf life” logic can be implemented in BQ or in an API that queries BQ (or a cache).

### 5.6 Fit / ICP

- **fit:** icp_fit, fit_base, fit_base_embedded. **ICP scoring** for accounts.

So: **Territory-level KPIs, account engagement, MQLs/signals, pipeline, opportunity shelf life, and “Hivemind Signals” (web visitors, content, campaign, recency/engagement)** can be sourced from **gtmo_transforms in BigQuery** without duplicating source of truth into PostgreSQL. customer360’s pgvector is used for **operational** search (e.g. semantic search over interactions) and optional **caching** of BQ-derived aggregates if needed for latency.

---

## 6. Overlap and Source-of-Truth Strategy

### 6.1 Where Data Lives

| Meridian concept | Customer360 (PostgreSQL) | Hivemind_web (BQ / Firebase) | Gtmo_transforms (BQ) |
|------------------|--------------------------|------------------------------|----------------------|
| Territory accounts list | companies (SFDC sync) | accounts API (BQ/Firebase) | sfdc_key_account_append_fields, icp_fire, etc. |
| Account profile / company overview | companies (rich) | Account metadata in BQ/Firebase | Account, account_profile_context |
| Contacts | end_users, SFDC sync | — | SFDC Contact, account_contact_skills |
| Opportunities / pipeline | opportunities, opportunity_line_items | — | real_sf_ops, sfdc_opportunities, pipeline models |
| Engagement / FIRE / ICP | companies.icp_* fields (can be synced from SF/BQ) | FIRE, segments, bucket in accounts API | icp_fire_aggregate_tp_wr, fit, account_engagement_ds |
| “Hivemind Signals” (web, content, campaign) | — | Not yet exposed as API | browsing_context, qualified_traffic, formatted_leads, solo_account_* |
| Activity timeline (calls, email, etc.) | interactions + chunks (pgvector for search) | — | activities, solo_account_activity_context (aggregates) |
| Sentiment | sentiment in interactions/chunks, sentiment_reporting | — | account_sentiment, engagement (sentiment labels) |
| MQLs / needs activity | — | — | sfdc_mqls_with_campaign_influence, leads, formatted_leads |

### 6.2 pgvector vs BigQuery

- **BigQuery:** Source of truth for **territory/portfolio analytics**, **engagement metrics**, **FIRE/ICP**, **MQLs**, **campaign/content signals**, **opportunity pipeline and shelf life**. All net-new Meridian aggregates should be defined in dbt (gtmo_transforms) or read from existing BQ models.
- **pgvector (customer360):** Keep for **semantic search** over interactions (e.g. activity search, AI chat over activity). Optional: **cache** BQ-derived KPIs or signals in PostgreSQL for low-latency dashboard if BQ latency is an issue (e.g. materialized summary table or key-value cache). Cache must be **explicitly derived from BQ** (or from customer360’s own companies/interactions where that is the source of truth), not a second source of truth.
- **Recommendation:** Do **not** replicate BQ territory/engagement/MQL tables into PostgreSQL as a second source of truth. Use BQ (and hivemind_web or customer360 API that calls BQ) for Account360 dashboard data; use pgvector only for search and optional caching of precomputed dashboard payloads if needed.

### 6.3 Account360 data sourcing (design decision)

- **Source of truth for Account360 account/territory data:** **Hivemind.** Account360 in customer360 gets all account list, territory, and GTM data (FIRE, segment, KPIs, pipeline, signals, MQLs) **from the Hivemind Web API only**. Customer360 does not connect to BQ for Account360; it consumes hivemind_web, which is already connected to BQ and a cache.
- **Linking strategy:** **AccountId in hivemind = SFDC id (source_id) in customer360.** The same logical account is identified by the same Salesforce Account Id in both systems, so linking for “one account” (GTM from hivemind + operational detail from customer360) is straightforward.
- **Net-new data pipeline:** Any **net-new tables** needed for this implementation follow this sequence:
  1. **gtmo_transforms:** Define and build new (or updated) dbt models → tables/views in BQ.
  2. **hivemind_web integration:** Integrate with those BQ objects (read, optionally cache), and expose via API (or existing cache) for consumption.
  3. **customer360 Account360:** Consume only hivemind_web API; no direct BQ access or new tables in customer360 for this data.
  When adding territory KPIs, signals, MQLs, shelf life, or other new datasets, plan for both the gtmo_transforms step and the hivemind_web integration step; do not add only an API in hivemind_web without the BQ layer and integration.

### 6.4 Account360 views: Hivemind vs Customer360 (Meridian UX, implemented)

Account360 uses **both** sources in the respective views, per Meridian architecture:

- **Territory dashboard** (`/account360`): Data from **hivemind_web** only (proxy): territory KPIs, owner, account list. Fallback to Customer360 `GET /api/companies` if proxy is unavailable.
- **Account dashboard** (`/account360/accounts/:id`):
  - **Hivemind (BQ via proxy):** Profile (name, domain, owner), **Hivemind Signals** (FIRE scores, web paths, content/campaign/product interest, BQ engagement timeline). Source: hivemind_web `GET /api/accounts/:id` and `GET /api/accounts/:id/signals`.
  - **Customer360 (operational):** When the account id (SFDC) matches a company in Customer360 (`source_id`), the dashboard also shows **Account activity (Customer360)** (Gong, email, tickets, etc. from `GET /api/companies/:id/activities`) and **Contacts snapshot** (from `GET /api/companies/:id/contacts`), with a link to the full account (`/accounts/:companyId`). Linking is done via `GET /api/companies/by-source-id?source=salesforce&source_id=:id`.

This keeps GTM/analytics from BQ (hivemind) and operational detail from Customer360 in one place, per Meridian’s “account activity, contacts snapshot, Hivemind Signals” UX.

### 6.5 Caching hivemind proxy responses (future)

Hivemind proxy responses (signals, territory KPIs, account list) can be **cached in PostgreSQL** to improve latency if BQ or hivemind_web is slow. Cache would be keyed (e.g. by account id, owner email, endpoint) and TTL’d; source of truth remains BQ/hivemind_web. Not implemented yet; consider when optimizing dashboard load.

---

## 7. Reuse of Existing Utilities

### 7.1 Customer360

- **Layout and nav:** Add one new nav item “Account360” with icon in `layout.tsx`; reuse existing theme, auth, and routing.
- **Companies API:** Use `GET /api/companies`, `GET /api/companies/{id}` and related (contacts, opportunities, activities, sentiment) for **account-level** detail in Account360. No need to duplicate company/contact/opportunity CRUD.
- **Dashboard CSM:** Reuse patterns from `handleCSMDashboard` and filter-options (owners) for **territory** filters (e.g. by owner or segment).
- **Interactions / activity:** Use existing company activities and interaction endpoints for **account activity timeline** and sentiment in Account360.
- **AI:** Reuse `POST /api/ai/chat` or insights stream for “AI suggested actions” or research assistant in Meridian-style views if desired.

### 7.2 Hivemind_web

- **Accounts API:** Use **GET /api/accounts** (and summary/scatter as needed) to get **territory list** with FIRE, segment, bucket for Account360 when the user’s “territory” is the hivemind account set. This avoids re-implementing account list + FIRE in customer360.
- **BQ access:** hivemind_web already reads BQ for journey cache and marketing. New **engagement/signals** endpoints can be added in hivemind_web that query gtmo_transforms models (e.g. `account_engagement_ds`, `browsing_context`, `solo_account_activity_context`) and return JSON for the dashboard.
- **Firebase:** If Account360 needs user-specific or session-specific state (e.g. influence map layout), Firebase can be used; Meridian prototype used browser storage.

### 7.3 Gtmo_transforms

- **Existing models:** Use **solo_account_context**, **solo_account_activity_context**, **solo_account_engagement_context**, **browsing_context**, **account_engagement_ds**, **icp_fire_aggregate_tp_wr**, **real_sf_ops**, **sfdc_mqls_with_campaign_influence**, **formatted_leads**, **qualified_traffic** as the **source of truth** for:
  - Territory/account KPIs (engagement, recency, FIRE)
  - “Hivemind Signals” (web visitors, content engagement, campaign, MQLs)
  - Next steps and activity context
  - Pipeline and opportunity data for shelf life
- **New dbt models (optional):** Add thin views or marts that shape exactly what the API needs (e.g. `account360_territory_kpis`, `account360_signals_timeline`) to avoid heavy logic in the app. Prefer BQ as single place for these aggregates.

---

## 8. Gaps to Fill

### 8.1 Data / gtmo_transforms

**Reminder:** Net-new tables for Account360 follow the pipeline: **gtmo_transforms (BQ) → hivemind_web integration (expose API/cache) → customer360 Account360 (consume hivemind_web only).** Plan both the dbt/BQ step and the hivemind_web integration step when adding new data.

- **Opportunity shelf life:** Meridian uses stage-specific thresholds (e.g. 30/90/180 days). Either add a dbt model that computes “days in stage” and “at risk / stale” from **real_sf_ops** (or equivalent) or compute in API from existing opportunity/stage tables. If new BQ objects are added, hivemind_web must integrate and expose them.
- **Territory-level aggregates:** If “territory” = owner or segment, aggregate **account_engagement_ds** / **icp_fire** / pipeline by territory in dbt or in API. No existing “territory dashboard” table in gtmo; can be a view or API aggregation. New BQ views → then hivemind_web integration step.
- **AI suggested actions:** Prototype used static list. In production, either (a) rules based on BQ + customer360 data (e.g. “accounts with high FIRE and no activity in 14 days”) or (b) AI-generated from existing AI endpoints. No new BQ table required for (a); (b) uses existing AI API.

### 8.2 API

- **Customer360:**
  - **Territory summary and account/territory data:** Account360 gets this **from Hivemind Web API only** (no customer360 BQ client). So territory list, KPIs, pipeline, shelf life, MQLs, signals come from hivemind_web. customer360 may proxy or call hivemind_web; it does not read BQ directly for Account360.
  - **Account360 dashboard for one account:** Operational detail (company profile, activities, contacts, opportunities, sentiment) from existing customer360 APIs (e.g. `GET /api/companies/{id}` and sub-resources), linked by SFDC id (= hivemind AccountId). GTM/signals data from hivemind_web (e.g. signals/engagement endpoint once built).
- **Hivemind_web:**
  - **Existing:** `GET /api/accounts` (list with FIRE, segment). Use for territory list; ensure AccountId (or equivalent) is exposed for linking to customer360 companies by SFDC id.
  - **Engagement / signals API (net-new):** New route(s) e.g. `GET /api/accounts/{id}/engagement` or `GET /api/accounts/{id}/signals` that query **account_engagement_ds**, **browsing_context**, **solo_account_activity_context** in BQ and return timeline, web visitors, content engagement, campaign activity. Requires BQ models to exist (gtmo_transforms) and **hivemind_web integration step** to read and expose them.
  - **Territory KPIs (net-new):** e.g. `GET /api/accounts/territory-kpis` from BQ. Same pipeline: gtmo_transforms (BQ tables/views) → hivemind_web integration → customer360 consumes.

### 8.3 UI (Customer360 Web)

- **Nav:** Add “Account360” to sidebar in `layout.tsx` (icon + label), linking to e.g. `/account360` (territory) and `/account360/accounts/:id` (account dashboard).
- **Territory dashboard page:** New route and page component implementing Meridian territory view (KPI cards, pipeline forecast, opportunity shelf life, MQLs & AI actions, upcoming meetings, activity gaps). Data from new Customer360 or hivemind_web API.
- **Account dashboard page (Account360):** New route under Account360 for single account: KPI strip, timeline (reuse activity from customer360), contacts snapshot, Hivemind Signals panel (data from hivemind_web or customer360 BQ proxy), opportunities, sentiment. Can reuse existing account tabs where applicable (e.g. People, Opportunities) and add new panels (Signals, Plan on a Page, etc.).
- **Deep-dive views:** Company Overview, Tech Stack, PPoV, Account Plan, Plan on a Page, Contacts/Influence Map, Sources, Opportunity & Sentiment — implement incrementally; many can reuse or extend existing customer360 account tabs (Overview, Details, People, Opportunities, Sentiment) and add new ones (Tech Stack from BQ or customer360 custom fields, Influence Map with persistence in Firebase or customer360).

### 8.4 Identity and Territory

- **Territory definition:** “Territory” for Account360 = **current user’s accounts only** (scoped by logged-in user). customer360 can scope by user today (e.g. dashboard viewId resolving to companies filtered by owner); Account360 should piggy-back on this by passing the logged-in user’s identity to hivemind_web so only that user’s accounts are returned. See **Section 8.5** for integration points and data strategies so the browser is never overloaded (e.g. 12K+ accounts).

---

### 8.5 User scoping and browser load management

Account360 must **never** load 12K+ account details into the browser. Data strategies and panel design should keep payloads small and scope data to the logged-in user.

#### 8.5.1 User-scoping integration points

- **customer360 (frontend):**
  - **AuthContext** exposes the logged-in user: `user.email` (and optionally `user.name`). Use **email as the unique identifier** for “my accounts” (consistent with existing customer360 patterns where owner/CSM scoping is used).
  - **Integration point:** When calling hivemind_web for the Account360 territory list (or any account list), pass the current user’s email (e.g. `ownerEmail` or `userId`) so the API returns only accounts owned by or assigned to that user. Do not request an unfiltered list.
  - If customer360 uses a **proxy** to hivemind_web (e.g. customer360 backend calls hivemind_web with the authenticated user’s email), the backend must read the user identity from the session/JWT and forward it to hivemind_web so list responses are pre-scoped.

- **customer360 (backend), if it proxies hivemind_web:**
  - Session/JWT already identifies the user (email or user id). When proxying `GET /api/accounts` (or equivalent) to hivemind_web, add the requesting user’s email (or mapped owner id) as a query parameter so hivemind_web can filter server-side. Do not return an unfiltered list to the frontend.

- **hivemind_web:**
  - **Integration point:** Support a **user-scoping parameter** on the accounts (territory) list API, e.g. `ownerEmail` or `ownerId` or `userId`, so that only accounts belonging to that owner are returned. This may require:
    - BQ/Firebase: accounts (or the view used for the list) must have an **owner** field (e.g. owner_email, OwnerId) that can be filtered. gtmo_transforms / BQ models may already have owner; confirm and expose in the API.
    - hivemind_web `GET /api/accounts` (or a dedicated Account360 territory endpoint): accept `ownerEmail` (or equivalent), validate it against the authenticated user if needed, and filter results server-side before applying pagination. Never return the full 12K+ set in one response.
  - If hivemind_web does not yet support owner filtering, add it as part of the Account360 work (and ensure BQ/Firebase data includes owner so the filter is meaningful).

- **Linking:** AccountId (hivemind) = SFDC id (customer360). Scoping by owner in hivemind still returns account ids that can be used to link to customer360 companies (by source_id) for operational detail.

#### 8.5.2 Data strategies (do not overload the browser)

- **Server-side scoping:** Always scope the territory/account list to the **logged-in user** (see 8.5.1). This reduces the result set before any pagination.
- **Pagination:** Territory/account list must be **paginated** (e.g. `page` + `rows` or `limit` + `offset` or cursor). hivemind_web already supports `page` and `rows` (e.g. default 25). customer360 Account360 should:
  - Request a **bounded page size** (e.g. 25–50 per page) and never request “all” accounts in a single call.
  - Use **infinite scroll** or **“Load more”** or **page navigation** in the territory list so only one page is in the DOM at a time (or a small window with virtualization).
- **List vs. detail:** Territory list should return **list-shaped payloads only** (id, name, domain, FIRE, segment, etc.) — not full account detail. Full account detail (signals, activities, opportunities, etc.) is loaded only when the user opens **one** account (account dashboard). Never fetch full detail for every row.
- **Territory dashboard KPIs:** Territory-level KPIs (totals, pipeline, counts) should be returned by a **separate** endpoint (e.g. territory summary or territory KPIs) that returns aggregates only, not 12K rows. The Account360 territory view should call (1) territory summary/KPIs and (2) paginated account list for the current user.
- **Lazy load panels:** On the account dashboard, load **one account at a time**. Panels (Signals, activity, opportunities) can be lazy-loaded or tab-based so only the visible panel’s data is fetched when the user switches to it, instead of loading everything for that account up front if the payload is large.

#### 8.5.3 Proposed Account360 panel/view changes (avoid crawling the browser)

- **Territory view (Account360 home):**
  - **Summary first:** Show territory **KPI cards / summary** (from territory KPIs API) at the top — counts, pipeline total, “needs activity,” etc. No per-account rows in this block.
  - **Account list: paginated or virtualized:** Show the user’s accounts in a **table or card list** that is **paginated** (e.g. 25–50 per page with Next/Previous or “Load more”) or **virtualized** (only render visible rows; fetch next page when the user scrolls). Do not render 12K rows in the DOM.
  - **Search/filter:** Provide search or filter (e.g. by name, FIRE band) that is applied **server-side** (query params to hivemind_web) so the result set stays small. Avoid client-side filtering over a 12K array.
  - **No bulk detail fetch:** Do not request full account detail for every account in the list. List endpoint returns list fields only; detail is on demand when the user clicks an account.

- **Account dashboard (single account):**
  - **One account at a time:** When the user navigates to `/account360/accounts/:id`, load only that account’s data (profile from customer360 or hivemind_web, signals from hivemind_web, activities from customer360). No batch loading of “all accounts’ details.”
  - **Tab or panel lazy load (optional):** If the account dashboard has heavy panels (e.g. Signals, full activity timeline), consider loading panel data when the user opens that tab/panel rather than on initial page load, to keep initial response and DOM smaller.

- **Cross-cutting:**
  - **Max page size: 50.** Enforce a **maximum page size of 50** in the frontend and/or in hivemind_web. Any account **listing** is row-level and paginated through the hivemind_web API; **aggregations** over the whole account set (e.g. territory KPIs, counts, pipeline total) are exposed as separate API call(s), not as a large row list.
  - **No “Export all” of 12K rows in one go:** If an export or “see all” is needed, do it server-side (e.g. async job, download link) rather than streaming 12K rows into the browser at once.

---

## 9. Phases (quick reference)

Use these phase IDs when tracking progress (e.g. “Phase 2 done,” “starting Phase 3.2”).

| Phase | Name | Summary |
|-------|------|---------|
| **Phase 1** | Foundation | Nav + routes + territory source decision + confirm BQ access. No new BQ replication. |
| **Phase 2** | Territory dashboard | Territory KPIs/pipeline/shelf life API, MQLs & activity gaps API, territory dashboard UI. |
| **Phase 3** | Account dashboard & signals | Account-level signals API (BQ), Account360 account dashboard UI, optional pgvector cache. |
| **Phase 4** | Deep-dive views & polish | Company Overview / Tech Stack / PPoV, Influence Map, Plan on a Page, Sources, Opportunity & Sentiment. |

---

## 10. Implementation Plan (by phase)

### Phase 1 — Foundation

**Goal:** Shell in place, territory defined, BQ confirmed as source of truth. No new replication into PostgreSQL.

| # | Task | Details |
|---|------|---------|
| **1.1** | Navigation and shell | Add “Account360” nav item with icon to customer360 `layout.tsx`. Add routes: `/account360` (territory), `/account360/accounts/:id` (account dashboard). Placeholder pages that load without errors; optional: territory page calls existing `GET /api/companies` or hivemind_web `GET /api/accounts` to show a simple list. |
| **1.2** | Territory data source decision | Decide: territory list from customer360 companies (filtered by owner) or from hivemind_web accounts API. Document and implement one path so “territory” is well-defined. |
| **1.3** | BQ as source of truth | Confirm gtmo_transforms models (solo_account_*, account_engagement_ds, browsing_context, real_sf_ops, etc.) are available in the BQ dataset that the app(s) can read. No new replication of these into PostgreSQL. |

#### Phase 1 — Implementation status and runbook

**Implemented (Phase 1.1):**

- **Nav:** “Account360” added to `web/src/components/layout.tsx` with `LayoutDashboard` icon, linking to `/account360`.
- **Routes:** In `web/src/App.tsx`: `/account360` → `Account360TerritoryPage`, `/account360/accounts/:id` → `Account360AccountPage`.
- **Pages:**
  - `web/src/pages/account360-territory.tsx`: Territory placeholder; calls `api.listCompanies(20, 0)` to show a simple account list; each item links to `/account360/accounts/:id`.
  - `web/src/pages/account360-account.tsx`: Account dashboard placeholder; loads company via `api.getCompany(id)`, shows name/website/id and back link to `/account360`.

**Territory data source decision (Phase 1.2):**

- **Current implementation (Phase 1):** Territory list is **customer360** `GET /api/companies` (placeholder). For Phase 2+, territory and account/GTM data come from **hivemind_web** only (see Section 6.3).
- **Design decision:** **Hivemind is source of truth** for Account360 account/territory data. Territory list and all GTM data (FIRE, segment, KPIs, pipeline, signals, MQLs) from **Hivemind Web API**. customer360 provides operational detail (company, contacts, activities, opportunities, sentiment) linked by **AccountId (hivemind) = SFDC id (customer360)**.
- **Net-new tables:** Any new tables for this implementation go through **gtmo_transforms → BQ → hivemind_web integration** before customer360 Account360 uses them.

**BQ as source of truth — confirmation checklist (Phase 1.3):**

- [ ] gtmo_transforms target dataset (e.g. `hivemind_dev` or prod equivalent) is identified and accessible to the app(s) that will consume it.
- [ ] Models confirmed present (run dbt or check BQ): `solo_account_context`, `solo_account_activity_context`, `solo_account_engagement_context`, `account_engagement_ds`, `browsing_context`, `real_sf_ops`, `sfdc_mqls_with_campaign_influence`, `formatted_leads` (or equivalents).
- [ ] No new replication of these BQ tables into customer360 PostgreSQL; pgvector remains for search/cache only.
- [ ] customer360 AI (search, chat, insights) continues to use only Postgres/pgvector; no BQ reads required for AI.

**Phase 1 — Checks before moving to Phase 2:**

| Check | How to verify | Pass criteria |
|-------|----------------|----------------|
| Nav and routes | Open app, click “Account360” in sidebar | Navigate to `/account360`; no console errors. |
| Territory list | On `/account360`, confirm list loads | Companies (or empty state) from `GET /api/companies`; no crash. |
| Account dashboard | Click an account or go to `/account360/accounts/<id>` | Company name/website shown; back link works. |
| 404 / missing id | Go to `/account360/accounts/missing-id` | Graceful error or “Missing account ID” message; no white screen. |

**Phase 1 — Failure modes and resolutions:**

| Failure | Likely cause | Resolution |
|---------|--------------|------------|
| “Account360” not visible in nav | Layout not rebuilt or nav filter (e.g. admin-only) | Ensure `Account360` is in `navigation` array and not behind `isAdmin`; run build. |
| Blank page at `/account360` | Route not registered or component throw | Confirm routes in `App.tsx`; check browser console and network (e.g. 401 on `/api/companies`). |
| 401 on `/api/companies` | Not authenticated | Use protected route; ensure user is logged in. |
| Territory list empty | No companies in DB or API error | Expected in fresh env; optional: seed companies or show “No accounts” message (already in placeholder). |
| Account page “Failed to load account” | Invalid id or API error | Check `id` is valid UUID; confirm `GET /api/companies/:id` returns 200. |
| BQ checklist unchecked | dbt not run or dataset not shared | Run gtmo_transforms against target dataset; confirm dataset access for hivemind_web (and any customer360 BQ client in Phase 2). |
| Build error: `Property 'website' does not exist on type 'CompanyListItem'` | Territory list uses `CompanyListResponse.companies` (typed as `CompanyListItem[]`); `CompanyListItem` has no `website`. | Use only list fields: `id`, `name`, `productionStatus`, `lifecyclePhase`, etc. Full `Company` (with `website`) is from `getCompany(id)` on the account page. |

### Phase 2 — Territory dashboard

**Goal:** Territory-level data from BQ via hivemind_web API; Meridian-style territory dashboard UI in customer360.

**Pipeline reminder:** Net-new BQ tables/views → build in gtmo_transforms; then add hivemind_web integration (read BQ, expose API); customer360 Account360 consumes hivemind_web only.

| # | Task | Details |
|---|------|---------|
| **2.1** | Territory KPIs and pipeline | In **gtmo_transforms:** Add or reuse models for territory-level KPIs (e.g. pipeline by stage, opportunity counts, “shelf life” flags) if not already available. Prefer dbt views. **Hivemind_web:** Integrate (read BQ, expose API) and expose e.g. territory KPIs, pipeline forecast, opportunity shelf life. customer360 Account360 calls hivemind_web only. |
| **2.2** | MQLs & signals and activity gaps | Use **sfdc_mqls_with_campaign_influence**, **formatted_leads**, and engagement/activity context from BQ. In **hivemind_web:** Expose via territory-level API (after gtmo_transforms models exist and hivemind_web integration is done) so dashboard can show “MQLs & Signals” and “Needs Activity”. |
| **2.3** | Territory UI | Implement Meridian-style territory dashboard in customer360 web using hivemind_web API(s). Reuse existing design system (theme, cards, tables). **User-scoped and paginated:** Pass logged-in user email so list is scoped to “my accounts”; use paginated or virtualized account list (Section 8.5); no bulk load of 12K+ rows. |

### Phase 3 — Account dashboard and Hivemind Signals

**Goal:** Account-level signals from BQ via hivemind_web; Account360 account dashboard with signals panel; optional cache.

**Pipeline reminder:** New BQ models if needed → gtmo_transforms; then hivemind_web integration; customer360 consumes hivemind_web. Link account by AccountId (hivemind) = SFDC id (customer360).

| # | Task | Details |
|---|------|---------|
| **3.1** | Account-level signals API | **Hivemind_web:** Implement `GET /api/accounts/{id}/signals` (or equivalent) reading from **account_engagement_ds**, **browsing_context**, **solo_account_activity_context** in BQ (gtmo_transforms models). Return web visitors, content engagement, campaign activity, recency/engagement timeline. Ensure BQ models exist and hivemind_web integration step is done. |
| **3.2** | Account360 account dashboard | Build account dashboard: KPI strip and signals from hivemind_web (by AccountId); activity timeline, contacts, opportunities, sentiment from customer360 (by company id, linked via SFDC id). Reuse existing account components where possible. |
| **3.3** | Optional pgvector cache | If BQ latency is high, optional **cache** in hivemind_web (or customer360 populated from hivemind_web API) on a schedule or on-demand. Document that cache is not source of truth; BQ remains source of truth. |

### Phase 4 — Deep-dive views and polish

**Goal:** Company Overview, Tech Stack, PPoV, Influence Map, Plan on a Page, Sources, Opportunity & Sentiment.

| # | Task | Details |
|---|------|---------|
| **4.1** | Company Overview / Tech Stack / PPoV | Company Overview: Reuse and extend customer360 company/account detail (e.g. Details tab). Tech Stack: Map from customer360 custom fields or from BQ if a tech stack model exists. PPoV/hypotheses: Can be driven from BQ or from customer360 AI/insights later. |
| **4.2** | Contacts / Influence Map | Implement influence map (canvas, relationships). Persist to Firebase or customer360 (e.g. new table or JSON in company metadata). Do not replicate BQ account/contact source of truth; only store user-specific layout and notes. |
| **4.3** | Plan on a Page, Sources, Opportunity & Sentiment | Plan on a Page: AI-suggested sections using existing AI endpoint. Sources: Link to existing docs or BQ-sourced research. Opportunity & Sentiment: Reuse customer360 opportunities and sentiment APIs and tabs. |

---

## 11. Dual integration: hivemind_web API + customer360 operational AI

This section maps, by phase and task, **where to integrate hivemind_web’s API** (especially what isn’t in customer360/Meridian today) and **where to use customer360’s operational AI**, and **where both together** deliver the most value. Use it as the integration checklist as you execute each phase.

### Design principles

- **Hivemind_web** = territory/account list with FIRE/segment, GTM signals (engagement, content, campaign, browsing), and full-context account research (Pinecone + Tavily). Use for data and for “full GTM picture” AI.
- **Customer360** = operational account/portfolio data (companies, interactions, opportunities, tasks, renewals, sentiment) and operational AI (search interactions, chat over our activity, insights agent). Use for CRM data and “our status & actions” AI.
- **Dual value** = same view or flow that calls both: e.g. territory list from hivemind + “AI suggested actions” from customer360 insights; account dashboard with Signals from hivemind + activity timeline and “Ask AI (our status)” from customer360.

---

### Phase 1 — Foundation

| Task | Hivemind_web API integration | Customer360 AI integration | Combined value |
|------|------------------------------|----------------------------|----------------|
| **1.1** Navigation and shell | **Optional:** On territory placeholder, call `GET /api/accounts` (with segment/owner if supported) to show account list with FIRE, bucket_label, so the shell isn’t empty. Establishes hivemind as a data source from day one. | None yet (no AI in shell). | Territory page can show hivemind-backed account list immediately; no customer360 AI needed for placeholders. |
| **1.2** Territory data source decision | **Decision point:** If territory = “accounts in hivemind with segment/FIRE,” then **hivemind_web `GET /api/accounts`** is the primary source for the territory list. Customer360 can still be used for deep account detail (company, contacts, activities) by company_id/domain after resolving account from hivemind. Document: “Territory list = hivemind_web accounts API; account detail = customer360 companies API.” | None. | Single definition: territory from hivemind (FIRE/segment); ops detail from customer360. |
| **1.3** BQ as source of truth | **Confirm:** hivemind_web (and any new hivemind_web routes for territory KPIs or signals) will read from the same BQ dataset where gtmo_transforms writes. No customer360 replication of BQ. | **Confirm:** customer360 AI (search, chat, insights) keeps using only Postgres/pgvector; no BQ reads required for AI. | Clear split: BQ → hivemind_web (and optional customer360 proxy); pgvector → customer360 AI only. |

**Phase 1 summary:** Lock territory source (prefer hivemind_web for list + FIRE); use customer360 for account detail and later for AI. No dual AI yet.

---

### Phase 2 — Territory dashboard

| Task | Hivemind_web API integration | Customer360 AI integration | Combined value |
|------|------------------------------|----------------------------|----------------|
| **2.1** Territory KPIs and pipeline | **Primary:** Add or use hivemind_web API that reads BQ (e.g. territory-level KPIs, pipeline by stage, opportunity shelf life). Customer360 frontend calls **hivemind_web** for this data (or customer360 backend proxies to hivemind_web/BQ). Hivemind_web provides what customer360 doesn’t have: FIRE-aggregated pipeline, shelf life from real_sf_ops. | **Optional:** If “AI suggested actions” for territory is in scope for Phase 2, call **customer360 `POST /api/ai/insights/stream`** with a prompt like “Suggest top 5 actions across my territory based on at-risk accounts, renewals, and negative sentiment.” Insights agent uses filter_accounts, get_negative_interactions, etc. | Territory dashboard: **data** (KPIs, pipeline, shelf life) from hivemind_web/BQ; **AI suggested actions** from customer360 insights. User sees both GTM metrics and ops-driven recommendations. |
| **2.2** MQLs & signals and activity gaps | **Primary:** MQLs, “Needs Activity,” and activity-gap logic (e.g. engagement × idle) live in BQ (sfdc_mqls_with_campaign_influence, formatted_leads, account_engagement_ds). Expose via **hivemind_web** (new route) or customer360 proxy. Hivemind_web is the natural owner (BQ already used there for journey/cache). | **Enrichment:** “Needs Activity” list can be enriched with **customer360** data: for each account, optionally fetch last activity date or open tasks from customer360 so the card shows “last touch” or “open tasks” from CRM. Not AI; just API merge. | MQLs and activity gaps **sourced** from hivemind_web (BQ); optionally **enriched** with customer360 activity/tasks for a single row. |
| **2.3** Territory UI | **Data:** Territory dashboard UI consumes hivemind_web (or proxy) for: territory list, KPIs, pipeline, shelf life, MQLs, activity gaps. | **AI:** Add a single “Ask AI about this territory” or “Suggested actions” control that calls **customer360 `POST /api/ai/insights/stream`** (e.g. “What should I focus on this week?”). Agent returns portfolio-level suggestions from customer360 data. Optionally: “Search territory interactions” → **customer360 `POST /api/ai/search`** with no company_id to search across portfolio. | UI shows hivemind-sourced GTM metrics **and** customer360-sourced AI actions/search; one dashboard, two systems. |

**Phase 2 summary:** Territory dashboard is **hivemind_web for data** (KPIs, pipeline, MQLs, activity gaps); **customer360 AI for actions and search** (insights stream, optional AI search across portfolio). Dual integration is core to Phase 2.

---

### Phase 3 — Account dashboard and Hivemind Signals

| Task | Hivemind_web API integration | Customer360 AI integration | Combined value |
|------|------------------------------|----------------------------|----------------|
| **3.1** Account-level signals API | **Primary:** Implement **hivemind_web** `GET /api/accounts/{id}/signals` (or equivalent) reading BQ (account_engagement_ds, browsing_context, solo_account_activity_context). Returns web visitors, content engagement, campaign activity, recency/engagement timeline. This is data customer360 does not have; hivemind_web is the only source. | None for this task (signals are data, not AI). | Account360 dashboard gets “Hivemind Signals” panel entirely from hivemind_web API. |
| **3.2** Account360 account dashboard | **Data:** KPI strip can use **customer360** `GET /api/companies/{id}` for profile/ARR/owners; **hivemind_web** for FIRE/engagement metrics if exposed per account. Activity timeline, contacts, opportunities, sentiment from **customer360**. Hivemind Signals panel from **hivemind_web** (3.1). | **Dual AI:** (1) **“Our status & actions”** → **customer360** `POST /api/ai/chat` (account-scoped) or insights agent: “What’s our status with this account? Tasks, renewals, open issues.” (2) **“Research this account (full GTM)”** → **hivemind_web** assistant (or future account-scoped research API): account-content, account-calls, account-browsing-history, web, competitive. Surface **two entry points** in the account dashboard: “Ask AI (our status)” → customer360; “Research account (full GTM)” → hivemind_web. | Account dashboard: **data** from both (company/activity from customer360, signals from hivemind_web); **AI** from both (ops chat vs. GTM research). Maximum value = two clear AI paths. |
| **3.3** Optional pgvector cache | **Source:** If cache is used, it is populated from **hivemind_web** API or BQ (territory KPIs, signals). Customer360 does not replicate BQ; it caches responses. | **Unchanged:** customer360 AI continues to read only Postgres/pgvector (interactions, docs); no cache for AI. | Cache is for hivemind-sourced dashboard data only; customer360 AI remains operational and real-time. |

**Phase 3 summary:** Account dashboard = **hivemind_web** for signals and (optionally) FIRE/engagement; **customer360** for profile, activity, contacts, opportunities, sentiment, and **operational AI**; **hivemind_web AI** for **full GTM account research**. Dual integration is strongest here: two AI entry points (ops vs. GTM research).

---

### Phase 4 — Deep-dive views and polish

| Task | Hivemind_web API integration | Customer360 AI integration | Combined value |
|------|------------------------------|----------------------------|----------------|
| **4.1** Company Overview / Tech Stack / PPoV | **Data:** Tech Stack and PPoV/hypotheses can be augmented from BQ (if models exist) or from **hivemind_web** (e.g. account-content, competitive-intelligence indexes) for “what we know about this account’s tech and position.” Company Overview body from **customer360** company record. | **AI:** PPoV/hypotheses “suggested by AI” can use **customer360** insights or chat (e.g. “Suggest positioning for this account given their tech stack and our products”). For narrative overview, **customer360** `POST /api/ai/chat` with company context. For **competitive/GTM narrative**, consider **hivemind_web** assistant (competitive-intelligence, account-content). | Overview = customer360 data + customer360 AI for ops narrative; Tech/PPoV = optional hivemind_web data + either AI (customer360 for ops angle, hivemind for GTM/competitive angle). |
| **4.2** Contacts / Influence Map | **Optional:** If influence map needs “contacts from BQ” or campaign touches, hivemind_web could expose contact-level engagement. Usually contact list is **customer360** `GET /api/companies/{id}/contacts`. Persist map layout/notes in Firebase (hivemind_web pattern) or customer360 (new table/JSON). | **AI:** “Who should we talk to at this account?” → **customer360** insights or chat (get_contacts, get_recent_activity) for ops recommendation. “What’s their role and intent?” could use **hivemind_web** (account-content, leads) if exposed. | Contacts list and map persistence: customer360 + Firebase/customer360. “Who to talk to” = customer360 AI; optional GTM layer from hivemind. |
| **4.3** Plan on a Page, Sources, Opportunity & Sentiment | **Data:** Sources = links to BQ-sourced or hivemind_web-sourced research; Opportunity & Sentiment **data** from **customer360** (opportunities, sentiment APIs). | **AI:** Plan on a Page = “AI-suggested sections” → **customer360** `POST /api/ai/chat` or insights with company context (e.g. “Generate Plan on a Page sections for this account”). Sentiment narrative → customer360 (already has sentiment). For “research sources” or “what’s in the market about this account,” **hivemind_web** assistant (Tavily, web-kb, account-content). | Plan on a Page and sentiment = **customer360 AI + data**. Sources / external research = **hivemind_web** (data + assistant). Opportunity data = customer360; narrative can be either. |

**Phase 4 summary:** Deep-dive views pull **data** from both (company/contacts/opportunities/sentiment from customer360; BQ/hivemind for Tech/PPoV/sources). **AI**: ops-heavy (Plan on a Page, “who to talk to,” sentiment) → customer360; GTM/research-heavy (sources, competitive, full picture) → hivemind_web.

---

### Cross-phase integration checklist

- **Hivemind_web API (what isn’t in customer360 today):** Territory list with FIRE/segment (Phase 1–2); territory KPIs, pipeline, shelf life (2.1); MQLs, activity gaps (2.2); account-level signals (3.1); optional Tech/PPoV/sources data (4.1, 4.3). **Hivemind_web AI:** Full GTM account research (Phases 3–4); optional competitive/sources narrative (4.1, 4.3).
- **Customer360 operational AI:** Insights agent for “suggested actions” (2.1, 2.3); AI search across portfolio (2.3); account-scoped chat “our status” (3.2); Plan on a Page and “who to talk to” (4.1, 4.2, 4.3). **Customer360 data:** Company, contacts, activities, opportunities, sentiment, tasks, renewals (all phases).
- **Where both add the most value:** Territory dashboard (hivemind data + customer360 AI actions) (Phase 2); Account dashboard with two AI entry points — “Our status” (customer360) and “Research account (full GTM)” (hivemind_web) (Phase 3); Deep-dive views that combine customer360 ops narrative with hivemind_web GTM/research (Phase 4).

---

## 12. Summary Table

| Item | Source of truth | Consumer | Action |
|------|-----------------|----------|--------|
| Territory account list | BQ via hivemind_web (gtmo_transforms → BQ → hivemind_web) | Account360 (customer360 web) | Territory list from **hivemind_web** API only. **User-scoped** (ownerEmail/userId from logged-in user) and **paginated**; never load 12K+ rows (Section 8.5). Link: AccountId (hivemind) = SFDC id (customer360). |
| Account profile (ops) | Customer360 companies | Account360 dashboard | Reuse companies API; link by SFDC id for account detail. |
| Engagement / FIRE / ICP / KPIs / pipeline / signals / MQLs | BQ (gtmo_transforms) | Account360 dashboard | Expose **via hivemind_web only**. Net-new tables: gtmo_transforms → BQ → hivemind_web integration step → then consume in customer360. |
| Hivemind Signals (web, content, campaign) | BQ (browsing_context, account_engagement_ds, etc.) | Account360 dashboard | hivemind_web API reading BQ; no pgvector replication. |
| Activity timeline | Customer360 interactions | Customer360 web | Reuse company activities. |
| Pipeline / opportunity shelf life | BQ (real_sf_ops, etc.) | Territory dashboard | gtmo_transforms → hivemind_web integration → territory API; optional cache. |
| MQLs / needs activity | BQ (MQLs, leads, engagement) | Territory dashboard | gtmo_transforms → hivemind_web integration → expose via hivemind_web API. |
| pgvector | Customer360 (embeddings for search) | AI search, chat | Keep; use only for search/cache, not analytics SOT. |

---

## 13. When to Use Which AI (in customer360)

When you are **building a feature inside the customer360 app** and it needs AI (search, chat, suggested actions, research), use this to decide whether to call **customer360’s own AI** (Vertex/Gemini, pgvector, insights agent) or **hivemind_web’s AI** (OpenAI, Pinecone, assistant).

### Hivemind_web’s AI is not useless — it’s better for full GTM context

**For “full context of GTM on an individual account,” hivemind_web’s AI can be the better choice.** It has:

- **account-content** — Account-specific content, notes, and account context (Pinecone).
- **account-calls** — Gong call transcripts and customer conversation insights (Pinecone; may be a different pipeline than customer360’s synced Gong).
- **account-browsing-history** — Account browsing behavior and navigation history.
- **web-kb-prod, ideation, content-strategy** — Product/marketing knowledge and content strategy.
- **competitive-intelligence-*** — Competitor-specific intel.
- **Tavily** — Live web when needed.

So in one assistant flow it can combine: what this account consumed (content, browsing), what was said (calls), plus product/kb and competitive context. That is a **wider GTM lens** than customer360’s Postgres alone (which is optimized for operational CRM: SFDC-synced companies, synced interactions, sentiment). For questions like “What’s the full GTM picture for Acme — intent, content engagement, calls, and competitive context?” **use hivemind_web’s AI** (or a hybrid that calls it when that’s the question).

### Data model comparison (you’re not missing something)

| Dimension | Customer360 | Hivemind_web + gtmo_transforms + hivemind_slack_bot |
|-----------|-------------|-----------------------------------------------------|
| **Purpose** | Operational CRM: single tenant, sync from SFDC/Gong/Gmail/Zendesk/calendar, real-time ops (tasks, renewals, sentiment). | GTM analytics, content/campaign/behavior, journey, many knowledge bases. |
| **Data** | Companies, interactions (chunks in pgvector), opportunities, contacts, activity_logs, sentiment, tasks, renewals, ingested docs. | BQ: FIRE, intent, campaign attribution, pipeline influence, browsing_context, account_engagement_ds, semantic_layer. Pinecone: account-content, account-calls, account-browsing-history, web-kb, ideation, content-strategy, competitive-intelligence-*, zendesk-tickets, github-issues, etc. |
| **Strength** | Authoritative for “what we have in our CRM and what we synced” (our emails, our calls, our tickets, our tasks). | Richer for “what’s the full GTM story” (intent, FIRE, content engagement, campaigns, web visits, competitive). |

So: **customer360’s data model is not “better” for GTM-wide context.** It’s better for **operational** account/portfolio data that lives in that app. The ecosystem you built (hivemind_web, gtmo_transforms, hivemind_slack_bot) has the **richer GTM data model** (BQ + many Pinecone indexes) for analytics and full account context. Use each where it’s strong.

### Use customer360 AI when

| Situation | Why |
|-----------|-----|
| **Operational portfolio questions** (“my accounts”, “at-risk”, “renewing soon”, “no activity in 30 days”) | Insights agent and filter/stats tools are wired to customer360 Postgres. |
| **Search over *our* synced interactions** (emails, calls, tickets, meetings, activity logs) | AI Search uses pgvector over interaction chunks synced into customer360. |
| **Chat over *our* activity and profile for one account** (what we did with them, sentiment we computed) | AI Chat RAG is over customer360 company + activities. |
| **Negative interactions, churn risk, sentiment we store** | Stored and computed in customer360; use insights agent / sentiment APIs. |
| **Docs chat over customer360’s ingested docs** | Docs are in customer360 pgvector. |

**Rule of thumb:** Answer comes from **operational CRM data that lives in customer360** (synced companies, synced interactions, sentiment, tasks, renewals, ingested docs) → **customer360 AI**.

### Use hivemind_web AI when

| Situation | Why |
|-----------|-----|
| **Full GTM context on an account** (intent, content engagement, browsing, campaigns, calls + product/kb + competitive) | account-content, account-calls, account-browsing-history + web-kb + competitive-intelligence in one assistant flow. |
| **Product/docs knowledge, “How does X work?”, competitive intel** | Pinecone (web-kb-prod, competitive-intelligence-*) and Tavily. |
| **Content strategy, ideation, Truthiness** | content-strategy, ideation indexes; Truthiness agent (when implemented). |
| **Slack or in-app assistant that needs web + multiple knowledge bases** | Purple assistant (Tavily + multiple Pinecone indexes). |

**Rule of thumb:** Answer comes from **GTM-wide context (content, intent, campaigns, browsing, competitive)** or **web/kb/copy verification** → **hivemind_web AI**.

### Quick decision

- **Operational only** (our CRM data, our interactions, our sentiment/tasks/renewals) → **customer360 AI**.
- **Full GTM context on an account** (content, intent, campaigns, browsing, competitive, or “everything we know about this account”) → **hivemind_web AI** (or a hybrid that calls it).
- **Web, product docs, content strategy, Truthiness** → **hivemind_web AI**.

For **Account360/Meridian**: use **customer360 AI** for operational panels (portfolio filters, search our interactions, our sentiment). Use **hivemind_web AI** (or a hybrid) when the user wants **full GTM context** on an account (content engagement, intent, campaigns, browsing, competitive). Both are useful; they serve different questions.

### Account research: objective comparison

| Dimension | Customer360 | Hivemind_web |
|-----------|-------------|--------------|
| **What “account research” uses** | Company context (frontend) + **agentic tools** over Postgres: get_account_info, get_recent_activity, search_interactions, get_contacts, get_open_issues, get_opportunities, get_tasks, get_sentiment_trends, get_conversation_details, get_architecture_doc. | **Single retrieval** in parallel: Tavily (web) + Pinecone indexes **web-kb-prod**, **ideation**, **account-content**, **account-calls**. Optional: query optimization (LLM) before search. |
| **Account-scoping** | Native: every tool is keyed by company_id. | Supported: Pinecone metadata has `account_id` / `likely_account_id`; filters exist in code. Main assistant QA path may not pass account_id today; can be added. |
| **Breadth of sources** | One corpus: interaction chunks (Gong, Gmail, Zendesk, calendar, activity_log) + company/contacts/opportunities/tasks/sentiment/docs from Postgres. No web, no BQ intent/FIRE, no content engagement, no competitive. | Multiple: account-content, account-calls, account-browsing-history, web-kb, ideation, Tavily, and can add competitive-intelligence-*, zendesk-tickets, github-issues. |
| **Query enhancement** | None: user query → embed → search. | LLM query optimization before Pinecone retrieval (better semantic match for natural-language research questions). |
| **Strength for “research this account”** | **Operational depth:** “What’s our status with this account?” — activity, sentiment, tasks, renewals, open issues, opportunities, architecture doc. Best when the question is what we have in CRM and what we should do next. | **GTM/market breadth:** “What’s the full picture on this account?” — what they’ve consumed (content, browsing), what was said (calls), plus web/kb/competitive in one flow. Best when the question is full GTM context, intent, and external signal. |

**Verdict:** For **account research** in the sense of “everything we know about this account” (GTM, content engagement, calls, browsing, web, competitive), **hivemind_web already offers a better way**: more source types, query optimization, and one-shot multi-source fusion. For account research in the sense of “what’s our operational status and what should we do next” (tasks, renewals, sentiment, open issues, opportunities), **customer360 is better**. So neither is universally “better”; use hivemind for GTM-full research, customer360 for ops-heavy research. For Account360/Meridian, consider **surfacing both**: e.g. “Research this account (full GTM)” → hivemind_web AI; “Our status & actions” → customer360 AI.

---

## 14. References

- **Meridian design:** `customer360/tmpy/MERIDIAN-DESIGN-RECORD.md`
- **Meridian prototype:** `customer360/tmpy/meridian-app (2).jsx`
- **Customer360:** `customer360/db/migrations/`, `customer360/internal/api/server.go`, `customer360/web/src/components/layout.tsx`, `customer360/web/src/App.tsx`
- **Hivemind_web:** `hivemind_web/src/app/api/accounts/route.js`, `hivemind_web/src/app/api/customer360/route.js`, `hivemind_web/src/middleware.js`, `hivemind_web/docs/MESSAGE_PERFORMANCE_TREND_IMPLEMENTATION_SUMMARY.md`
- **Gtmo_transforms:** `gtmo_transforms/models/semantic_layer/`, `gtmo_transforms/models/growth_engineering/account_engagement_ds.sql`, `gtmo_transforms/models/hivemind_web_support/`, `gtmo_transforms/models/territory_planning/`, `gtmo_transforms/models/sf_augment/sfdc_key_account_append_fields.sql`

---

## 15. Account360 integration review (gtmo_transforms + hivemind_web)

*Review completed per implementation prep. Use this section to see what exists and what may be needed.*

### 15.1 Gtmo_transforms — what exists

- **hivemind_web_support** (`gtmo_transforms/models/hivemind_web_support/`): ~30 models focused on journey, pipeline, intent, conversion, campaign, and nav metrics **by source and time window**. Includes:
  - **account_signal_density_by_window** — account-level signal density by window; joins `sfdc_key_account_append_fields` (AccountId, FIRE) and `journey_membership_events`.
  - **pipeline_conversion_by_source_window**, **pipeline_impact_by_source_window**, **intent_health_by_source_window**, **journey_membership_events**, **journey_opportunity_facts**, and many other *by_source_window / by_window* tables.
  - **No** territory-level KPI aggregate (e.g. “territory KPIs for one user”) or “accounts by owner” list view in this folder. **Net-new tables for Account360** (e.g. territory KPIs aggregate, account list by owner for API consumption) should go here or in a dedicated subfolder under **hivemind_web_support**.
- **territory_planning** (`gtmo_transforms/models/territory_planning/`): Many models for **territory assignment and planning** (geo, region, named accounts, reassignment, ML-based territory_plan). Includes:
  - **territory_base_ds**, **territory_base_emea_ds**, **territory_reassignment**, **territory_*_values**, **territory_northam_named_***, etc. These are “which territory/region an account belongs to,” not “list of accounts for a given owner.” Territory **macros** (e.g. `gen_territory_planning_feature_weights`, `gen_territory_*`) exist and can be sharpened for Account360 if territory-level logic is needed.
- **sf_augment/sfdc_key_account_append_fields**: Exposes **AccountOwnerId**, **AccountOwnerName** (from `User` join on `Account.OwnerId`). So **owner is available in BQ at account level**; any “accounts by owner” or “territory list for this user” filter can be implemented using this (or a view built on it) once hivemind_web or BQ layer supports filtering by owner/email.
- **Semantic / growth / sf_augment** (as in plan): `solo_account_*`, `account_engagement_ds`, `browsing_context`, `real_sf_ops`, `sfdc_mqls_with_campaign_influence`, `formatted_leads` remain the source for signals, pipeline, and MQLs. Territory-level **aggregations** can be built in **hivemind_web_support** (e.g. views that aggregate these by owner or territory and expose via API).

### 15.2 Hivemind_web — what is implemented

- **CORS:** **Verified.** `hivemind_web/src/middleware.js` applies CORS headers to all `/api` requests (`Access-Control-Allow-Origin: *`, Allow-Methods, Allow-Headers, etc.) and handles OPTIONS. customer360 can call hivemind_web APIs from the browser from a different origin.
- **Accounts API** (`GET /api/accounts`): Implemented with **pagination** (`page`, `rows`; default `rows=25`). Supports `query`, `segments` (fireQuartile, qualifiedTrend, qualifiedCondition), `accountIds` filter, `excludeCustomers`, `includeSummaries`. **Does not yet** accept an **owner** or **ownerEmail** (or userId) parameter to restrict to “my accounts.” Auth today is **Firebase** `requireRole(request, 'read')`. Adding a **customer360-scoped API key** (e.g. header `x-api-key`) for server-to-server or browser calls from customer360 is a planned adjustment; that key would allow access to Account360-relevant endpoints without Firebase session.
- **Customer360 route** (`/api/customer360`): **Placeholder only** (stub account list/detail and pushInsights). Intended integration: customer360 calls the **main hivemind_web APIs** (e.g. `/api/accounts` for list, and future territory KPIs / signals endpoints) **via API**, using a **specific key scoped to customer360** — not this stub route for real data.
- **Pagination:** Already in place for accounts (page/rows). **Max page size** for Account360 is set to **50** in this plan; hivemind_web can enforce the same cap on the accounts (and any Account360 list) endpoint.
- **Aggregations vs listing:** **Aggregations** over the full account set (e.g. territory KPIs, pipeline total, “needs activity” count) should be exposed as **separate API call(s)** (e.g. `GET /api/account360/territory-kpis` or similar). **Listing** of accounts is **row-level and paginated** through the existing (or extended) accounts API; no single response should return 12K+ rows.

### 15.3 Caching and auth

- **Caching:** Caching for Account360 can happen in **pgvector** (customer360) or **another source** (e.g. Redis, in-memory in hivemind_web) as needed. BQ remains source of truth; cache is populated from BQ or from hivemind_web API responses. No requirement to duplicate BQ into customer360 Postgres for analytics.
- **customer360 → hivemind_web auth:** customer360 will communicate with hivemind_web **via API** using a **customer360-scoped API key** (e.g. env `CUSTOMER360_API_KEY` or similar in hivemind_web; key passed in header). This key allows access only to the endpoints needed for Account360 (accounts list, territory KPIs, signals, etc.). Implementation of key validation and scoping is in hivemind_web; customer360 stores the key in config and sends it on each request.

### 15.4 Summary: what may be needed

| Area | What exists | What may be needed |
|------|-------------|---------------------|
| **gtmo_transforms** | hivemind_web_support (journey/pipeline/intent by window); territory_planning (geo/assignment); sfdc_key_account_append_fields (OwnerId, OwnerName) | Net-new models in **hivemind_web_support**: e.g. territory KPIs aggregate (by owner or territory), optional “accounts by owner” view for API; sharpen territory macros if needed. |
| **hivemind_web API** | GET /api/accounts (paginated, segment/query/accountIds); CORS; Firebase auth | **Owner filter** (e.g. ownerEmail/ownerId) on accounts (or dedicated Account360 list) endpoint; **customer360 API key** auth for Account360 endpoints; **territory KPIs / aggregations** endpoint(s) reading from BQ (hivemind_web_support or existing models); **max page size 50** enforced. |
| **hivemind_web /api/customer360** | Placeholder (stub) | Can remain stub; real data flows through main APIs (accounts, new territory/signals endpoints) with customer360 key. |
| **Caching** | — | Optional: pgvector or other cache for BQ-derived payloads; document that cache is not SOT. |

### 15.5 Where to look (index for implementers)

Use this to avoid re-scanning; all paths are under the respective repo roots.

| Need | Location |
|------|----------|
| **Owner at account level (BQ)** | `gtmo_transforms/models/sf_augment/sfdc_key_account_append_fields.sql` — AccountOwnerId, AccountOwnerName (from Account JOIN User on OwnerId). |
| **User email → SFDC User** | `gtmo_transforms/models/sf_augment/sfdc_key_user_append_fields.sql` — UserId, **UserEmail**, UserFullName. Use for resolving logged-in user email → OwnerId in hivemind_web. |
| **Firebase accounts already have owner** | `hivemind_web/src/app/api/accounts/sync/route.js` — sync maps `owner_id` and `owner_name` from BQ into each Firestore account doc. Filtering by owner in `getAccounts` is not yet implemented (no `owner_id` in query). |
| **Pipeline / opportunity shelf life** | `gtmo_transforms/models/sf_augment/real_sf_ops.sql`, `real_sf_ops_ts.sql` — opportunity stage, dates, last_stage_change; `sfdc_stage_changes_with_op_info.sql` for stage history. |
| **Territory assignment (geo/region)** | `gtmo_transforms/models/territory_planning/` — territory_base_ds, territory_northam_named_account_base, etc.; macros `gen_territory_*`, territory feature weights. |
| **MQLs / campaign influence** | `gtmo_transforms/models/.../sfdc_mqls_with_campaign_influence.sql`, `formatted_leads.sql`. |
| **Signals / engagement** | `gtmo_transforms/models/growth_engineering/account_engagement_ds.sql`, `semantic_layer/account_profile_context.sql`, `solo_account_context.sql`; hivemind_web_support journey/signal models. |
| **Accounts list (Firebase)** | `hivemind_web/src/app/utils/firebase.js` — getAccounts, getAccountsBySegment (segment = fireQuartile, qualifiedCondition, qualifiedTrend), getAccountsByAccountIds; no owner filter yet. |

---

## 16. Outstanding questions (before Phase 2)

Answers derived from **reviewing gtmo_transforms and hivemind_web** (every model and macro in gtmo_transforms; accounts API, sync, and firebase utils in hivemind_web). Remaining open items are below.

### 16.1 Answered from codebase

1. **Owner field for user scoping:** **Yes — owner is available and filterable.** **BQ:** `sfdc_key_account_append_fields` has **AccountOwnerId** and **AccountOwnerName**. **Firebase:** The accounts collection is populated by `hivemind_web/src/app/api/accounts/sync/route.js`, which reads that BQ table and maps **owner_id** and **owner_name** into every account document. So Firestore account docs **already have** `owner_id`. The gap is that `getAccounts` in `firebase.js` does not yet filter by `owner_id` (it only supports segment and excludeCustomers). **Action:** Add an owner filter path in hivemind_web (e.g. `where('owner_id', '==', userId)`) when a scope like `ownerEmail` or `ownerId` is provided.

2. **Mapping user email to owner:** **This is implementation scope in hivemind_web API, not an open "question."** BQ has the mapping: **User** (Id, Email) and **Account** (OwnerId). `sfdc_key_user_append_fields` exposes **UserEmail** and UserId. So "filter accounts by logged-in user" = resolve **email → User Id** (via BQ or a small cache), then filter accounts by **owner_id === that User Id**. Part of this work is **updating hivemind_web** to implement that scope (e.g. `GET /api/accounts?ownerEmail=...` or a dedicated Account360 endpoint that accepts email, resolves to OwnerId, then returns only that owner's accounts). No external mapping table is required if we use SFDC User email as the identifier from customer360 AuthContext.

3. **Territory KPIs source:** **First version can use existing BQ models.** Pipeline/stage/shelf life: **real_sf_ops**, **real_sf_ops_ts** (owner_id, stage, amounts, dates). Engagement / "needs activity": **account_engagement_ds**, **account_profile_context**. Accounts by owner: **sfdc_key_account_append_fields** (already used by sync). hivemind_web can implement the territory KPIs/aggregations endpoint by querying these tables (e.g. filtered by owner_id resolved from email). A **net-new hivemind_web_support** model (e.g. territory_kpis_by_owner) is optional for performance/clarity later.

### 16.2 Still open (for product/env/process)

4. **Customer360 API key:** Where will the **customer360-scoped API key** be created and stored (e.g. hivemind_web env var, admin UI, Terraform)? Is there an existing pattern (e.g. CONTENT_REQUEST_API_KEY) to extend, or a net-new env var (e.g. CUSTOMER360_API_KEY)?
5. **BQ checklist (Phase 1.3):** Documented in this plan; **sign-off** is a process step (dataset identified, models present, hivemind_web can read, no new replication, customer360 AI stays Postgres-only). To be completed by the team before Phase 2.
