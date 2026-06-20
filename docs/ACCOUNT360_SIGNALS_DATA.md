# Account360 Signals — Dataset Choices and Gap vs Meridian

This doc explains **why we chose the current BQ datasets for Hivemind Signals** and how that compares to the more involved Meridian prototype (graphs, charts, richer account view).

---

## 1. What “Hivemind Signals” Means (from Meridian)

In the Meridian design, **Hivemind Signals** on the account dashboard is:

| Concept | Description |
|--------|-------------|
| **ICP scoring** | Fit/intent/FIRE scores for the account (how strong a fit, engagement level). |
| **Web visitors** | Which pages/content the account (or contacts) visited, recency. |
| **Content engagement** | What content they engaged with (navigation history, downloads, etc.). |
| **Campaign activity** | Campaigns they responded to, MQL-style touches. |
| **Signal timeline** | Time-ordered view of signals (visits, engagement, activities) so you see “what happened when.” |

The **source of truth** for this in our architecture is **BigQuery (gtmo_transforms)**. Customer360 does not read BQ; it gets signals **only via hivemind_web** `GET /api/accounts/{id}/signals`.

---

## 2. Our Choice of Datasets (and why)

We use **three** BQ models, all already in the data lake and documented in the implementation plan as the right sources for “engagement history” and “signals.”

### 2.1 `account_engagement_ds` (growth_engineering)

- **What it is:** One row per account (latest snapshot) joining:
  - **icp_fire_aggregate_tp_wr** → `pipe_fire`, `land_fire` (FIRE scores)
  - **sfdc_key_account_append_fields** → account metadata
  - **Prospects (Lead/Contact)** → product interest, campaign history, navigation history (aggregated per account)
  - **qualified_traffic** → 30‑day page paths per account

- **What we use it for:**
  - **ICP scoring** → `pipe_fire`, `land_fire`
  - **Web visitors** → `thirty_day_page_paths` (concatenated page paths, 30d)
  - **Content engagement** → `contact_navigation_history` (from Contact/Lead nav history)
  - **Campaign activity** → `prospect_campaign_history`, `prospect_product_interest`

- **Why this one:** The plan explicitly calls it “very close to ‘engagement history’ and ‘signals’ for Account360.” It’s the single account-level view that already joins FIRE, traffic, and prospect/campaign data. No new dbt model required.

### 2.2 `browsing_context` (semantic_layer)

- **What it is:** One row per account: aggregated **qualified_traffic** (pages visited) + **formatted_leads** (lead sources, job roles, campaign histories, product interests) turned into one text `context` blob.

- **What we use it for:**
  - **Richer “browsing + leads” context** → the full `context` string (pages, lead sources, campaign histories, product interests) for display or future AI use.

- **Why this one:** The plan says it’s “ideal for ‘web visitors, content engagement, campaign activity’ in Meridian’s Hivemind Signals.” It adds lead/campaign nuance on top of what `account_engagement_ds` already gives.

### 2.3 `solo_account_activity_context` (semantic_layer)

- **What it is:** Rows from **solo_account_context** where `type = 'activity'` — one row per account/day/activity. Includes `day`, `type`, `context` (activity text), and labels from **icp_fire_aggregate_tp_wr** (fit_label, intent_label, engagement_sentiment_label, fire_label, recency). Last 6 months, partitioned by day.

- **What we use it for:**
  - **Signal timeline** → time-ordered list of “what happened when” (day, type, context, fit/intent/FIRE labels). This is the closest we have to a **signal timeline** in BQ without building a new model.

- **Why this one:** The plan lists “solo_account_activity_context” for “recency/engagement timeline.” It’s account-centric, has a time dimension, and carries engagement/FIRE context — so it powers the “recent engagement” list on the account dashboard.

---

## 3. Summary: One Table Per “Signal Type”

| Meridian concept   | BQ dataset we use                | What we get |
|--------------------|----------------------------------|-------------|
| ICP scoring        | account_engagement_ds            | pipe_fire, land_fire |
| Web visitors       | account_engagement_ds (+ browsing_context) | thirty_day_page_paths; browsing_context adds lead/campaign context |
| Content engagement | account_engagement_ds, browsing_context | contact_navigation_history; full context blob |
| Campaign activity  | account_engagement_ds, browsing_context | prospect_campaign_history; campaign histories in context |
| Signal timeline    | solo_account_activity_context    | day, type, context, fit/intent/FIRE labels (last 90d, top 50 rows) |

We did **not** add new dbt models; we used existing ones that the implementation plan already mapped to these concepts.

---

## 4. Why the UI Feels Simpler Than the Prototype

The **Meridian prototype** (tmpy) was “WAAAAY more involved”: graphs, charts, richer account view. Our Phase 3 scope was:

- **Backend:** One signals API that returns the above (flat + timeline list).
- **Frontend:** One **Hivemind Signals** panel with:
  - FIRE score cards
  - Text blocks for web paths, content engagement, campaign activity, product interest
  - A **list** of recent timeline items (no charts yet).

So:

- **Data choice:** We’re aligned with the plan and with what Meridian meant by “Hivemind Signals” (same concepts, same BQ sources). The **dataset choice** is intentional and documented.
- **Presentation:** The prototype had **mock data** and **richer viz** (graphs, charts, timeline as a chart, etc.). We delivered **real BQ-backed data** with a **minimal, list/card-style UI**. The gap is in **UI/UX and charting**, not in “which dataset.”

To get closer to the prototype you’d add:

1. **Charts/graphs** (e.g. engagement over time, FIRE trend, visits by week)  
   - **Data:** Either aggregate the existing signals in the frontend (e.g. group `engagementTimeline` by week) or add a small BQ view/API that returns time-series (e.g. by day/week) for FIRE, visit counts, or campaign touches.  
   - **Models:** Could stay with current models and add an API that does a time-bucketed query on `solo_account_activity_context` or `icp_fire_aggregate_tp_wr`; or add a thin dbt mart like `account360_signals_by_week` if you want pre-aggregated series.

2. **Richer account dashboard** (tabs, multiple panels, “signal timeline” as a visual timeline)  
   - Same signals API; frontend would add tabs/panels and a timeline or chart component (e.g. Recharts) fed from `engagementTimeline` and any new time-series endpoint.

3. **More signal types** (e.g. MQLs, “needs activity”)  
   - Plan calls out **sfdc_mqls_with_campaign_influence**, **formatted_leads**, **account_engagement_ds**. We already use account_engagement_ds; MQLs/“needs activity” could be added via another BQ query or a small extension to the signals API.

---

## 5. hivemind_web_support and Extending It

**hivemind_web_support** in gtmo_transforms is the folder “for that app” (hivemind): journey, pipeline, intent, campaign, and signal metrics. It’s a natural place to own the **contract** for what “signals” mean when hivemind_web (and thus Account360) serves them.

### 5.1 What’s in hivemind_web_support today

- **Most models** are **by source and window** (e.g. `*_by_source_window`, `*_by_window`): they answer “how did this campaign/source perform?” or “what’s the intent mix for this source?”. They’re **aggregated across accounts**, not “one row per account” or “signals for account X.”
- **account_signal_density_by_window** is the only one with “account” in the name, but its **final output** is aggregated by `(window_label, source, fire_bucket)` — **account_id is dropped** in the last GROUP BY. So it’s “signal density by window/source/FIRE bucket” globally, not per-account.
- **journey_membership_events** and **journey_opportunity_facts** are **row-level** and have `ProspectAccountId` / `AccountId`. So we can query them **by account** in the API; they’re the right base for “per-account journey and attributed pipeline” even though the other hivemind_web_support models don’t expose that shape.

So: we’re **not** abandoning the current datasets (account_engagement_ds, browsing_context, solo_account_activity_context). The opportunity is to **add or extend in hivemind_web_support** so that (1) the “signals” contract lives in the folder built for hivemind, and (2) we can add chart-ready, per-account metrics that that app expects.

### 5.2 Option A: Add a per-account signals mart in hivemind_web_support

Add a model such as **account360_signals** (or **account_signals_summary**) that:

- Is **per-account** (one row per `account_id`, or one row per account per window if you want time buckets).
- **Pulls from the same upstream** we already use: `account_engagement_ds`, `browsing_context`, `solo_account_activity_context` (and optionally `icp_fire_aggregate_tp_wr`). That way “what counts as signals for Account360” is defined **once** in dbt, in the folder that supports hivemind.
- Can **optionally** join or reference **journey_opportunity_facts** and **journey_membership_events** (e.g. “attributed pipeline for this account,” “event count by window/source for this account”) so the mart is the single place hivemind_web reads for the signals API.

Then hivemind_web `GET /api/accounts/{id}/signals` would read primarily from this mart (with fallback to the three existing tables if the mart isn’t deployed yet). No change to the *concepts* we use — we just centralize the definition in hivemind_web_support.

### 5.3 Option B: Per-account signal density by window (extend existing idea) — *implemented*

**account_signal_density_by_window** today aggregates away account. A companion model **account_signal_density_by_account_window** (in `gtmo_transforms/models/hivemind_web_support/`) implements Option B: it

- Keeps **account_id** (and optionally account_name).
- Aggregates **by (account_id, window_label, source)** (and optionally fire_bucket): e.g. `signal_count`, `prospect_count`, `campaign_count` per account per window per source.

That gives “for this account, in 90d / 180d / 365d, here are the signal and campaign counts by source” — directly chart-ready (e.g. bar or trend by window/source) and fully in hivemind_web_support. The signals API can then expose this as something like `signalDensityByWindow` or `signalsByWindow` for the account. **Implemented:** `account_signal_density_by_account_window.sql` in `gtmo_transforms/models/hivemind_web_support/`.

### 5.4 Option C: Use journey tables in the API without new models

We can **add** to the current signals API by querying, for the requested account:

- **journey_opportunity_facts** (e.g. `WHERE AccountId = @id`) → “campaign-attributed opportunities” for this account.
- **journey_membership_events** (e.g. `WHERE ProspectAccountId = @id`) → recent journey events (optionally aggregated by window/source in the API or in a small BQ query).

That gives “hivemind_web_support–flavored” data (campaign attribution, journey events) **without** a new dbt model. We’d just extend the existing signals route to call these tables and merge the result into the response. Later, that logic could be moved into an **account360_signals** (or similar) mart so the API stays a single read.

### 5.5 Recommendation

- **Keep** using account_engagement_ds, browsing_context, and solo_account_activity_context as the **core** of “Hivemind Signals” (they match the implementation plan and Meridian concepts).
- **Add** in hivemind_web_support over time:
  - **Option B** (account_signal_density_by_account_window) — small, clear extension of an existing pattern; gives per-account, per-window signal counts for charts.
  - **Option A** (account360_signals mart) — when you want one place that defines “signals for the API” and optionally folds in journey-attributed pipeline and event counts.
- **Option C** can be done immediately in the API (query journey_opportunity_facts and journey_membership_events by account) and later folded into the mart if you add Option A.

That way the datasets we identified stay the foundation, and hivemind_web_support becomes the place where the signals contract and any extra, chart-ready metrics are defined and extended.

---

## 6. Bottom Line

- **Datasets:** We use **account_engagement_ds**, **browsing_context**, and **solo_account_activity_context** because the implementation plan and gtmo_transforms design already define them as the source of “Hivemind Signals” (ICP, web visitors, content engagement, campaign activity, signal timeline). No ad-hoc choice — it’s the documented mapping.
- **Gap:** The prototype’s “WAAAAY more involved” feel comes from **graphs, charts, and richer layout**, not from different data. To get that, we’d add charting and time-series (and optionally a small BQ mart or API for time-bucketed series) on top of the same datasets.
- **hivemind_web_support:** The signals concept comes from that app; the folder is the right place to own or extend the contract. Most models there are source/window aggregates; we can **add** a per-account signals mart (Option A) and/or **extend** with per-account signal density by window (Option B), and **use** journey_opportunity_facts / journey_membership_events by account in the API (Option C) without abandoning the three core datasets.
