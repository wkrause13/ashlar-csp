# Account360 Territory Dashboard — Panel Implementation Plan

This document plans the **territory dashboard panels** from the Meridian/tmpy design that are not yet implemented. Layout (2-column + left account panel) is done; these panels will slot into the main content area.

---

## 1. Charting Library

**Recommendation: Recharts** (already in `customer360/web`: `recharts@^3.6.0`).

- Used in the tmpy Meridian prototype.
- React-friendly, composable (BarChart, XAxis, YAxis, Tooltip, ResponsiveContainer).
- Supports **stacked horizontal bar** (Pipeline Forecast), **progress-style bars** (Opportunity Shelf Life), and time-series or histograms if needed later.
- No new dependency; align with existing stack.

If we need more advanced or animated charts later, alternatives: **Tremor** (React + Tailwind) or **Visx** (low-level, more control).

---

## 2. Panel: Pipeline Forecast

**Design (tmpy):** Horizontal stacked bar showing pipeline $ by deal stage (Discovery, Tech Alignment, Meeting Booked, Prospecting). Color-coded segments with legend ($ per stage).

**Data source (current):**

- **API:** `getAccount360TerritoryKpis(ownerEmail)` (Customer360 Go proxy → hivemind).
- **Response:** `pipelineByStage: Array<{ stage, opportunityCount, pipelineAmount, avgDaysInStage }>`, `totalPipeline`, `totalOpportunities`.

**Implementation:**

- Use existing KPI fetch; no new API.
- Add a **Recharts stacked BarChart** (horizontal): one bar, one segment per stage; tooltip/label with stage name and formatted currency.
- Place in the main 2-column grid (e.g. full-width row above or beside existing “Territory pipeline” table, or replace the table with the chart + optional table below).
- Stage names may need mapping to display labels (e.g. “Disc/Tech” → “Discovery/Tech Alignment”) to match tmpy.

**Gaps:** None for basic view. If hivemind adds more stages or we want “Prospecting” etc., ensure `pipelineByStage` includes them.

---

## 3. Panel: Opportunity Shelf Life

**Design (tmpy):** List of opportunities with:

- Days in stage vs. stage-specific limit (e.g. Meeting Booked 30d, Discovery 90d, Tech Alignment 180d, Prove Solution 90d).
- Progress indicator (green → yellow → red) and status badge: Healthy / At Risk / Stale.
- Sorted by worst first (staleness).
- Fields: opportunity name, account, stage, close date, value, contact count.

**Data source (to leverage):**

- **Customer360:** 
  - Renewals/opportunities per company: `getCompanyRenewals(companyId)` (existing). 
  - May need a **territory/owner-scoped opportunities** endpoint (e.g. list opportunities for current user’s companies or by owner) if not already present.
- **Hivemind:** Opportunity data may exist in Firebase (e.g. used in account-overlay, engagement summary). If so, a **territory opportunities** or **opportunities by account IDs** endpoint could supply stage, close date, days in stage, value.

**Implementation:**

1. **Resolve data source:** Prefer one API that returns opportunities for the territory (owner-scoped) with: `id`, `name`, `stage`, `accountId`/`accountName`, `closeDate`, `amount`/`value`, `daysInStage` (or `stageEnteredAt` so we compute days). If only company-level exists (e.g. renewals), aggregate by territory account list.
2. **Stage limits:** Config or constant: Meeting Booked 30, Discovery 90, Tech Alignment 180, Prove Solution 90 (days).
3. **Compute status:** For each opp: `daysInStage / limit` → Healthy (< 0.7), At Risk (0.7–1), Stale (> 1). Sort by ratio desc (worst first).
4. **UI:** List of cards/rows: progress bar (Recharts or `<Progress>`), badge, name, account, stage, close, value. Optional “details” link to opportunity or account.

**Gaps:** Confirm whether Customer360 or hivemind exposes **territory-scoped opportunities with stage and dates**. If not, add endpoint (Customer360: e.g. GET opportunities?owner= or by company IDs; hivemind: if opps in Firebase, add a similar list by owner/accountIds).

---

## 4. Panel: Inbound MQLs & Signals

**Design (tmpy):** List of recent marketing qualified leads / signals: avatar, name, company, activity description (e.g. “Downloaded X + 3 visits”), tags (product/keyword), date.

**Data source (to leverage):**

- **Hivemind:** Strongest fit — MQLs, content engagement, scoring. Check for:
  - An existing **MQL list** or **signals feed** API (e.g. by owner/territory, time window).
  - Or reuse building blocks: content-requests, account-content, engagement timeline (we have account-level signals; need territory-level aggregation).
- **Customer360:** Activities (e.g. “downloaded asset”) if we tag them as MQL; less likely to have MQL scoring.

**Implementation:**

1. **Resolve API:** Prefer hivemind endpoint that returns “territory MQLs/signals” (list of leads or activities with score, contact, company, product tags, date). If only account-level exists, aggregate from account list (e.g. top N accounts × recent signals, merged and sorted by date).
2. **UI:** List with avatar placeholder, name, company, description, tags, date. Link to account or contact where applicable.

**Gaps:** Identify or add hivemind API: **territory MQLs** or **aggregated signals feed** (by owner_email / account_ids, limit, since).

---

## 5. Panel: AI Suggested Actions

**Design (tmpy):** Per-account suggested actions with priority breakdown (e.g. “2 high 3 med 5”). Account name, product tags, link to account. “7 across territory”, “6 high priority”.

**Data source (to leverage):**

- **Rule-based (MVP):** Derive from existing data:
  - “No activity in N days” → suggest “Re-engage” (use Customer360 activities last date or hivemind engagement).
  - “Opportunity at risk / stale” → suggest “Move opportunity” (from Shelf Life data).
  - “High FIRE, no meeting” → suggest “Book meeting” (FIRE from hivemind, meetings from calendar/activities).
- **AI (later):** Optional endpoint (Customer360 or hivemind) that takes territory accounts + context and returns suggested actions with priority (high/med/low). Could call existing AI/assistant APIs with a “suggest actions for these accounts” prompt.

**Implementation:**

1. **MVP:** Define 3–5 rule types; compute from territory accounts + activities + opportunities + FIRE. Return list of { accountId, accountName, actions: [{ label, priority }] }. No new backend required if we have activities and opportunities.
2. **UI:** Cards per account: name, tags, action counts by priority, link to account. Summary line: “X across territory”, “Y high priority”.
3. **Later:** Replace or augment with AI-suggested actions when an API is available.

**Gaps:** None for MVP (rules). For AI: define prompt/contract and which service (Customer360 vs hivemind) hosts it.

---

## 6. Panel: Upcoming Meetings

**Design (tmpy):** Next 7 days meetings: title, company, date/time, attendees, “Prep” notes, organizer/contact.

**Data source (to leverage):**

- **Customer360:** 
  - `getCompanyActivities(companyId, { types: 'meeting', ... })` or similar if activities include calendar events.
  - Google integration (if used) may expose calendar events; check for a **meetings** or **calendar** API.
- **External:** If meetings live in Salesforce or another system, would need sync or API from that system.

**Implementation:**

1. **Resolve API:** Check Customer360 for “meetings” or “calendar events” (e.g. by user, date range). If only company activities exist, filter by type and date; aggregate by territory account list and sort by start time.
2. **UI:** List of meeting cards: title, account name, datetime, attendee count, prep notes, organizer. Limit to next 7 days.

**Gaps:** Confirm whether Customer360 has a **meetings/calendar** endpoint or if we derive from activities. If not, add or integrate (e.g. Google Calendar API behind Customer360).

---

## 7. Panel: Activity Gaps & Stale Accounts

**Design (tmpy):** Accounts ranked by “engagement × idle time” — high value + no recent activity first. Show: days since activity, score or pipeline, account name, product tags, snowflake for stale.

**Data source (to leverage):**

- **Customer360:** `getCompanyActivities(companyId)` — last activity date per company. Company list from territory (we have account list; need mapping accountId → companyId if different).
- **Hivemind:** Account list + FIRE/engagement score; possibly “last activity” or “last engagement” per account.
- **Combined:** For each territory account: get last activity date (Customer360 or hivemind), get pipeline/FIRE (hivemind). Sort by “days since activity” desc, then by pipeline desc. Mark “stale” (e.g. > 30d no activity).

**Implementation:**

1. **Data:** For each account in territory list: (a) resolve company if needed; (b) fetch last activity date (one call per company or batch “last activity for companies [ids]” if API exists); (c) get pipeline or value (from account record or KPIs). Compute days since activity.
2. **Sort:** e.g. `(a, b) => (b.daysSinceActivity - a.daysSinceActivity) || (b.pipeline - a.pipeline)`.
3. **UI:** List with days (e.g. “28d”), pipeline/value, account name, “stale” badge/snowflake. Link to account.

**Gaps:** Efficient “last activity for many companies” (batch) if not present; and account ↔ company mapping when Account360 uses hivemind IDs and Customer360 uses company IDs.

---

## 8. Implementation Order (Suggested)

1. **Pipeline Forecast** — data exists; add Recharts stacked bar.
2. **Activity Gaps** — data mostly exists (account list + activities); add batch or per-company last-activity and sort.
3. **Opportunity Shelf Life** — once territory opportunities API or aggregation is clear, build list + progress/status.
4. **Upcoming Meetings** — once meetings/calendar source is confirmed, build list.
5. **MQLs & Signals** — once territory MQL/signals API exists, build list.
6. **AI Suggested Actions** — MVP with rules; optionally add AI later.

---

## 9. Summary Table

| Panel                 | Primary data source     | Secondary        | Charting        | API gap / note                                      |
|-----------------------|-------------------------|------------------|-----------------|-----------------------------------------------------|
| Pipeline Forecast     | Territory KPIs (current)| —                | Recharts stacked bar | None                                                |
| Opportunity Shelf Life| C360 / hivemind opps    | —                | Progress bars   | Territory-scoped opportunities with stage + dates   |
| MQLs & Signals        | Hivemind                | —                | —               | Territory MQL/signals feed                          |
| AI Suggested Actions  | Rules (activities, opps, FIRE) | Optional AI   | —               | Optional AI endpoint                                |
| Upcoming Meetings     | C360 activities/calendar| —                | —               | Meetings/calendar endpoint or filter               |
| Activity Gaps        | C360 activities + account list | Hivemind pipeline | —            | Batch “last activity”; account↔company mapping      |

All scoping (owner, territory, as_user) and existing API integration remain as-is; new panels consume the same auth and query patterns.
