# Account360 Engagement Panel — Implementation Plan

This document captures the finalized plan for the Engagement panel and related Account360 data, based on product decisions (Feb 2026).

---

## 1. Days Since Last Activity

- **Source:** Customer360 app-wide definition (standardized).
- **Definition:** Most recent activity date across: Gmail emails, Google Calendar events, Gong calls, Activity logs (with external attendees). Then **days since** that date.
- **Exposure:** Expose to Account360 **wherever it’s needed** (territory account list, Engagement panel, etc.). Users connect emails/calendar in the app, so reusing this definition is preferred over a separate BQ calculation.
- **Limitation:** Customer360 only has `companies` (and thus last_touch) for accounts that exist in Customer360 (e.g. customers, or accounts linked via opportunities/tasks/activities). Territory accounts that are prospects or not synced into Customer360 will show “—” for days since last activity. The UI explains this (“— (account not in Customer360)”).
- **Implementation:**
  - **Customer360:** Add a query that returns `last_touch` for a set of Salesforce Account IDs (`companies.source_id`).
  - **API:** Enrich the Account360 accounts response (when proxied through Customer360 Go backend) with `days_since_last_activity` by looking up each account’s company in Customer360 and attaching the app-computed value.
  - **UI:** Show “Days since last activity” in the Engagement panel; when null, show “— (account not in Customer360)”.

---

## 2. Marketing Activity Ratio (ICP_Recency)

- **Source:** Existing field; already in Firestore as `icp_recency` (from `AccountICPRecency` / SFDC `ICP_Recency__c`). Ratio of marketing activity in last 30 days over last 365 days; baked into FIRE; strong correlation to opportunity creation.
- **Label:** In the UI, show this as **“Marketing activity ratio”** (not “ICP Recency” or “Recency score”) so it’s clear it’s the 30d/365d ratio.
- **Implementation:** No new data pipeline. Use existing sync; add/update UI labels in the Engagement panel (and any other Account360 surfaces that show this metric) to “Marketing activity ratio”.

---

## 3. Engagement Score (BQ → Firestore)

- **Source:** BigQuery `icp_fire_aggregate_tp_wr`: **engagement_magnitude** (volume) and **engagement_sentiment**.
- **Sync:** Sync these (and a single composite **engagement score**) from BQ into Firestore so Account360 can read them from the same account docs as today. Same information exists in both `icp_fire_aggregate_tp_wr` and `fire_aggregate_tp_wr_daily_change_ts`; use the main table for the current snapshot; use the _ts table for trend (below).
- **Engagement score formula:** A simple combination of volume and sentiment (no PCA or heavy ML). Options:
  - **Weighted average (recommended):**  
    `engagement_score = w1 * norm(magnitude) + w2 * norm(sentiment)`  
    e.g. `0.5 * magnitude_norm + 0.5 * sentiment_norm` (or 0.6/0.4 if volume should weigh more). Normalize each to 0–1 (e.g. percentile or min-max) across the account set.
  - **Geometric mean:**  
    `engagement_score = sqrt(magnitude_norm * sentiment_norm)` so both must be non-low.
  - **Conservative (min):**  
    `engagement_score = min(magnitude_norm, sentiment_norm)` so the score reflects the weaker signal.
- **Implementation:** Extend the hivemind_web account sync (or add a dedicated BQ → Firestore step) to read from `icp_fire_aggregate_tp_wr` (latest `audit_date` per account), compute `engagement_score` with the chosen formula, and write `engagement_magnitude`, `engagement_sentiment`, and `engagement_score` into the Firestore account document (and optionally back to SFDC if desired later).

---

## 4. Trend (Time-Series Table)

- **Source:** `fire_aggregate_tp_wr_daily_change_ts` (engagement and FIRE over time).
- **Use:** “Engagement trend” in the Engagement panel = direction or change from this time-series (e.g. 7-day change in engagement_magnitude or FIRE).
- **Delivery:** Sync a **trend** indicator (e.g. `engagement_trend`: "up" | "down" | "flat", or a 7-day change value) from BQ into Firestore so the Engagement panel can show it without querying BQ at read time. Use the latest row per account from `fire_aggregate_tp_wr_daily_change_ts` (e.g. `engagement_magnitude_7_day_change` or similar) and map to a simple trend label.
- **Implementation:** In the same BQ → Firestore sync that writes engagement snapshot, read the latest trend metric from `fire_aggregate_tp_wr_daily_change_ts` and write `engagement_trend` (and optionally a numeric 7d change) to the account doc.

---

## 5. Engagement Panel UI (Summary)

| Column / metric        | Source |
|------------------------|--------|
| Account                | Existing (name / link). |
| Days since last activity | Customer360 (enriched on account list). |
| Marketing activity ratio | Firestore `icp_recency` (label only change). |
| Engagement score      | Firestore (BQ sync: magnitude + sentiment → composite score). |
| Trend                 | Firestore (BQ sync from _ts table). |

Panel title: **“Engagement”** (not “Avg Engagement”). Scope: one row per account.

---

## 6. Implementation Order

1. **Days since last activity:** ✅ Customer360 query (`GetLastTouchBySourceIDs` in `db/queries/dashboard.sql`) + enrich Account360 accounts response in Go proxy (`enrichAccountsWithDaysSinceLastActivity`). Run `sqlc generate` to add the query to the codebase; until then the server uses an inlined SQL constant.
2. **UI: “Marketing activity ratio”:** ✅ Rename label wherever ICP_Recency is shown in Account360 (Engagement panel uses “Marketing activity ratio”).
3. **BQ → Firestore engagement sync:** Add engagement_magnitude, engagement_sentiment, engagement_score (formula TBD: start with 0.5/0.5 weighted).
4. **Trend from _ts:** Add engagement_trend (and optional 7d change) to the same sync from `fire_aggregate_tp_wr_daily_change_ts`.
5. **Engagement panel:** ✅ Wire panel to days_since_last_activity and marketing_activity_ratio; engagement_score and trend when Firestore sync is in place.

---

## 7. Open / Deferred

- **Days since last activity (BQ):** Future implementation could compute and store days since last activity in BigQuery (by account_id from Gong, MQL, activity dates) so it is available for all territory accounts; would require a BQ model and sync or API.
- **SFDC write-back:** Optionally write engagement_score / trend back to SFDC (e.g. for reporting); not required for the panel.
- **Normalization bounds:** For engagement_score, whether to normalize magnitude/sentiment per run (e.g. percentile within batch) or use fixed bounds; start with a simple 0–1 clamp or percentile within the synced set.
