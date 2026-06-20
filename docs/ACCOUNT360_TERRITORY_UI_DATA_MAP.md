# Account360 Territory — UI → Data Map (Meridian Goal)

Reference: Meridian Territory screenshots (goal UI). This map shows **what we have** vs **data holes** so we answer with existing data first, then fill gaps via Contracts 3–7.

---

## Left panel — My Accounts

| UI element | Data needed | Source today | Status |
|------------|-------------|--------------|--------|
| Account list (name, count) | Accounts for territory, FIRE group | `getAccount360Accounts` (owner/scoped, excludeCustomers) | **Have** |
| Score/number next to account (e.g. 78, 67) | FIRE/engagement score | Account `fire_score` / `icp_fire_label` from accounts API | **Have** |
| Pipeline per account (e.g. "$1.2M pipeline") | Pipeline $ per account | E2 `territory-accounts-pipeline` rows or account-level pipeline field | **Have** (E2 preferred) |
| Search, filters (Q Trend, Q Condition, Engagement) | Client-side filter over account list | From accounts + chips | **Have** |

---

## Header

| UI element | Data needed | Source today | Status |
|------------|-------------|--------------|--------|
| Territory title / subtitle (e.g. "Airlines Vertical - West Region") | Territory name/segment | `getAccount360Owner` or config; optional | **Partial** (owner/name only) |
| Account count, date | Count from account list; current date | From accounts length; client date | **Have** |

---

## Top row — 5 KPI cards

| Card | Summary line (e.g. "$2.5M", "8 accounts") | Detail panel content | Source today | Status |
|------|-------------------------------------------|----------------------|--------------|--------|
| **Active Pipeline** | Total pipeline $, account count | Account list + pipeline $, source messages | E1 `totalPipeline` + E2 `rows` / `totalAccountsWithPipeline` | **Have** |
| **MQLs & Signals** | Count (e.g. 7), "2 high-score" | List: contact, company, signal description, tags, date | `territory-mqls-signals` (mqlCount, signalCount, rows) | **Have** (Contract 4) |
| **Avg Engagement** | Score (e.g. 50), "3 hot accounts" | Score distribution / hot count | Derived from account list FIRE scores | **Have** (from accounts) |
| **Needs Activity** | Count (e.g. 4), "2 high potential" | List: days since activity, account, pipeline, tags | No territory activity-gaps list | **Hole** → Contract 7 |
| **Actions Due** | Count (e.g. 6), "3 overdue" | List: action text, priority, due date, account | No territory suggested-actions list | **Hole** → Contract 5 |

---

## Pipeline Forecast (always visible)

| UI element | Data needed | Source today | Status |
|------------|-------------|--------------|--------|
| Total (e.g. "$2.52M") | Sum of pipeline by stage | E1 `totalPipeline` | **Have** |
| Horizontal stacked bar by stage | `pipelineByStage[]` (stage, pipelineAmount) | E1 `territory-kpis` | **Have** |
| Stage breakdown (Discovery/Tech $1200K, etc.) | Same `pipelineByStage` | E1 | **Have** |
| Stage cards (label, $, account count) | Stage, pipelineAmount, opportunityCount | E1 `pipelineByStage` | **Have** |

---

## Opportunity Shelf Life

| UI element | Data needed | Source today | Status |
|------------|-------------|--------------|--------|
| Total opp count (e.g. "14 opps") | Owner-scoped open opportunities | `territory-opportunity-shelf-life` rows length | **Have** (Contract 3) |
| Status summary ("6 stale 2 at risk") | Counts by status from shelf-life rows | Derived from Contract 3 rows | **Have** (Contract 3) |
| Stage limits (30d, 90d, 180d, 90d) | Config/constant | `thresholdDaysByStage` + client | **Have** |
| Rows: days (42d of 90d), status (STALE), name, account, stage, close, value, contact count | opportunityId, accountId/Name, stage, amount, daysInCurrentStage, stageLimitDays, status, currentStageLastReached, lastOpportunityCloseDate | `territory-opportunity-shelf-life` (BQ + cache) | **Have** (Contract 3) |

---

## Inbound MQLs & Signals (detail)

| UI element | Data needed | Source today | Status |
|------------|-------------|--------------|--------|
| "7 across territory" | Count of MQLs/signals in window | `territory-mqls-signals` mqlCount/signalCount | **Have** (Contract 4) |
| Rows: avatar/score, contact, company/role, signal description, tags, date | prospectId, accountId/Name, contactOrLeadName, role, signalDate, signalType, signalSummary, productTags, source, score | `territory-mqls-signals` rows from BQ **sfdc_key_prospect_append_fields** (person-level); score null (future) | **Have** (Contract 4) |

---

## AI Suggested Actions (detail)

| UI element | Data needed | Source today | Status |
|------------|-------------|--------------|--------|
| "8 high priority" | Count by priority | — | **Hole** → Contract 5 |
| Per-account: name, tags, "X high Y med Z low", drill-down | actionId, accountId/Name, priority, actionType, actionText, reasonCodes, dueDate; counts | No suggested-actions endpoint | **Hole** → Contract 5 |

---

## Upcoming Meetings (detail)

| UI element | Data needed | Source today | Status |
|------------|-------------|--------------|--------|
| "Next 7 days \| 7" | Count of meetings in window | `territory-upcoming-meetings` windowDays, rows length | **Have** (Contract 6) |
| Rows: title, company, date/time, attendees, Prep notes, owner | meetingId, subject, activityDate, accountId/Name, meetingType, internal/external attendees, prepNotes | `territory-upcoming-meetings` (Customer360 tasks); attendees partial | **Have** (Contract 6) |

---

## Activity Gaps & Stale Accounts (detail)

| UI element | Data needed | Source today | Status |
|------------|-------------|--------------|--------|
| "3 stale" | Count of stale accounts | `territory-activity-gaps` rows with stale=true | **Have** (Contract 7) |
| Rows: score, days since activity, account, pipeline/addressable, tags | accountId/Name, daysSinceLastActivity, daysSinceLastMeeting, pipelineValue, fireScore, qualifiedRecency, stale | `territory-activity-gaps` (Customer360: accounts + pipeline merge); daysSinceLastMeeting partial | **Have** (Contract 7) |

---

## Summary: answer first, then fill holes

- **Answer with what we have:** Left panel (accounts, scores, pipeline), header (count, date), Active Pipeline card + detail, Avg Engagement card + detail, full Pipeline Forecast section. Opportunity Shelf Life and other detail panels use **fallbacks** (entities/tasks/account fields) where possible.
- **Data holes to fill (in order):** Contract 3 (Shelf Life) → Contract 6 (Upcoming Meetings) → Contract 7 (Activity Gaps) → Contract 4 (MQLs/Signals) → Contract 5 (Suggested Actions). Each new endpoint replaces or augments fallbacks so the Territory view matches the Meridian goal UI and supports get/create where applicable.
