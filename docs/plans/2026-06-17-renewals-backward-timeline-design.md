# Renewals Timeline — Backward (Retrospective) Support

**Date:** 2026-06-17
**Status:** Design approved, pending implementation

## Problem

The Renewals page lets a user pick a renewal-date range whose start is *before today*, but
neither the timeline chart nor the table respects a backward-looking selection:

- **Chart (`RenewalTimeline.tsx`)** is structurally forward-only: markers are hard-filtered to
  `daysUntilRenewal >= 0`, "Today" is pinned to the left edge, the X-axis and month/day markers
  run only forward, and panning is clamped to `panOffset <= 0` (future). It cannot render the past.
- **Table** mostly honors the date window for *current* customers (the backend applies
  `term_end_date >= date_from`), but every renewals query hard-filters
  `c.raw->>'Type' = 'customer'`, so accounts that **churned** (now `Ex-Customer`) never appear.
- **ARR** is computed as *currently-active* ARR (`term_end_date >= CURRENT_DATE`), so a churned
  account computes to **$0** — a zero-height dot and a `$0` row, which defeats a retrospective view.

## Goal

A **retrospective review** mode: when the user looks back in time, the chart and table show past
renewals *and* churned accounts (with the ARR that was actually up for renewal / lost), so a CSM
can review "what happened" — renewed vs. lost — over any chosen historical window.

## Decisions (locked)

1. **Use case:** Retrospective review including churn (lost ARR).
2. **Churn inclusion:** Always load `customer` + `ex-customer` together. A churned account
   essentially never has a live future renewal, so it won't pollute the forward view. No new
   toggle — it's a query change.
3. **ARR:** Preserve active ARR for live accounts (existing numbers unchanged); for churned /
   past-only accounts (currently `$0`), fall back to the ARR of the term that ended (lost ARR).
4. **Chart window:** The visible window follows the selected date range. Picking a past range makes
   the chart span that range; the "Today" line and risk zones render only if today falls inside.
   No range = current forward default (today → +120d). Zoom/pan remain for fine-tuning.

## Design

### 1. Data layer — `db/queries/renewals.sql` (+ `make sqlc`)

Applies to `ListRenewals`, `CountRenewals`, `ListRenewalsFiltered`, `CountRenewalsFiltered`,
`GetRenewalsFilterOptions`.

**a. Include churned accounts** — change the type predicate everywhere:
```sql
LOWER(TRIM(COALESCE(c.raw->>'Type',''))) IN ('customer','ex-customer')
```

**b. ARR fallback** — split the single ARR LATERAL into two and choose:
```sql
LEFT JOIN LATERAL (
    -- active ARR (existing behavior)
    SELECT COALESCE(SUM(arr),0) AS total_arr
    FROM opportunities
    WHERE company_id = c.id AND stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date  >= CURRENT_DATE
) active_arr ON true
LEFT JOIN LATERAL (
    -- ARR of the term up for renewal (co-terminous lines summed) — used as fallback
    SELECT COALESCE(SUM(arr),0) AS term_arr
    FROM opportunities
    WHERE company_id = c.id AND stage_name = 'Closed Won'
      AND term_end_date = o.term_end_date
) renewal_arr ON true
...
CASE WHEN active_arr.total_arr > 0
     THEN active_arr.total_arr
     ELSE renewal_arr.term_arr END AS closed_won_arr
```
Live accounts are numerically unchanged; churned/past-only accounts now show the ended term's ARR.

**c. Churned flag** for the UI — add to the SELECT:
```sql
(LOWER(TRIM(COALESCE(c.raw->>'Type',''))) = 'ex-customer') AS is_ex_customer
```

**d. Default ordering** — today's `ORDER BY o.term_end_date ASC` would float the oldest churned
dates to the *top* of the default table. Change to upcoming-first, then most-recent-past (mirrors
the LATERAL's own preference), in `ListRenewals` and `ListRenewalsFiltered`:
```sql
ORDER BY (CASE WHEN o.term_end_date >= CURRENT_DATE THEN 0 ELSE 1 END),
         CASE WHEN o.term_end_date >= CURRENT_DATE THEN o.term_end_date END ASC,
         CASE WHEN o.term_end_date <  CURRENT_DATE THEN o.term_end_date END DESC
```
Upcoming renewals stay on top by proximity; past/churned sit below; a purely-past window naturally
shows most-recent-first.

Run `make sqlc` to regenerate `internal/db/renewals.sql.go`.

### 2. API & front-end plumbing

- **`internal/api/renewals_handlers.go`**: no new query params. Map the new `is_ex_customer`
  column into the response item (`IsExCustomer bool`, json `isExCustomer`); `closedWonArr` already
  exists and now carries the fallback value. Update the stale "excludes Ex-Customer" comments.
- **`web/src/api/types.ts`**: add `isExCustomer: boolean` to `RenewalListItem`; add a `past` level
  to `UrgencyLevel` / `getUrgencyLevel` (returns `past` when `daysUntilRenewal < 0`).
- **`web/src/api/client.ts`**: `listRenewals` params unchanged.

### 3. Chart redesign — `RenewalTimeline.tsx`

New X-axis model: a **day-offset domain `[viewStart, viewEnd]`** where offsets may be negative,
derived from the selected range. New props: `dateFrom?`, `dateTo?`.

- `viewStart = dateFrom ? daysDiff(dateFrom, today) : 0`
- `viewEnd   = dateTo ? daysDiff(dateTo, today) : max(defaultZoom, furthest loaded renewal)`
- zoom/pan operate on this domain and **reset when the date range changes**.

Changes:
- Remove the `daysUntilRenewal >= 0` filters (current lines ~135, ~150). Position markers as
  `(dayOffset - viewStart) / (viewEnd - viewStart) * 100`; render those within the panned view.
- **Today line** + **urgent (0–30)** / **approaching (30–90)** zones render only when
  `viewStart <= 0 <= viewEnd`, positioned relative to today's spot (not the left edge). Add a subtle
  slate "past" shading to the left of today.
- **Axis markers** span negatives too (e.g. `−90d · −30d · Today · 30d · 90d` + month labels both
  directions).
- **ARR Y-axis** range calc uses the new domain (includes negatives) instead of `visibleDayRange`.
- **Pan clamp** allows both directions within the data extent (drop `panOffset <= 0`-only logic).
- **Churned markers**: keep the health-score color but render `isExCustomer` dots as a **hollow dot
  with a dashed slate ring + a small ✕**, and add "· Churned" to the tooltip/label.

### 4. Table & remaining UX — `renewals.tsx`

- Pass `dateFrom`/`dateTo` into `<RenewalTimeline>`.
- **Churned badge**: when `isExCustomer`, show a slate "Churned" badge next to the account name and
  mute the row slightly, so a lost-ARR row reads as a loss.
- **Urgency for the past**: with the new `past` level, a past renewal renders a neutral slate badge
  labelled **"Churned"** (if `isExCustomer`) else **"Lapsed"**, instead of the red "Urgent" it would
  show today.
- **Days column**: render negative offsets as `"120d ago"` (past styling) instead of `"-120d"`.
- **Empty state**: range-aware copy ("No renewals in the selected window") when a date filter is
  active.
- Existing client-side column filters and pagination already work with past dates — no change.

## Affected files

- `db/queries/renewals.sql` (+ generated `internal/db/renewals.sql.go` via `make sqlc`)
- `internal/api/renewals_handlers.go`
- `web/src/api/types.ts`
- `web/src/api/client.ts`
- `web/src/pages/renewals.tsx`
- `web/src/components/renewals/RenewalTimeline.tsx`

## Out of scope / non-goals

- No churn-inclusion toggle (always loaded).
- No change to upcoming-renewal ARR semantics for accounts with active contracts.
- No new preset/time-range buttons separate from the filter-bar date range.
