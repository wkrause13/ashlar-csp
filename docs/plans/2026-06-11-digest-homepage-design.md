# Digest-First Homepage Design

**Date:** 2026-06-11
**Status:** Validated, ready for implementation planning

## Problem

The homepage answers "how's the portfolio?" but the question a CSM actually has
when opening the app is **"what changed since I last looked?"** Tasks turned out
to be low-value as a homepage item, while churn-risk signals (currently buried
on the sentiment-reporting page) are high-value. The homepage should lead with
new, actionable signals and demote the static portfolio overview.

## Decisions

| Question | Decision |
|---|---|
| Homepage's primary job | "What changed overnight?" — a signal digest |
| Signals included | Churn-risk interactions; escalations & critical support activity |
| Layout strategy | Digest-first rebuild; old content compressed below |
| Newness model | Mark-as-seen per item (inbox-style), bounded by a lookback window |
| Ack scope | Team-wide with attribution ("acked by Will, 2h ago") |
| Feed organization | Grouped by account |
| Architecture | Unified `GET /api/digest` endpoint (Option A) |

### Architecture options considered

- **A. Unified digest endpoint (chosen):** server-side aggregation of the three
  signal sources into per-account groups, one shared acknowledgment table.
  Escalations need HTTP exposure anyway; grouping is cheap in SQL.
- **B. Frontend composition:** three endpoints merged client-side. Rejected:
  scattered ack logic, three loading states, fiddly client-side merge.
- **C. Materialized digest table:** workers push `digest_items` rows. Rejected
  as YAGNI; Option A's API shape allows swapping this in later.

## Data model

One new table; no changes to existing tables.

```sql
CREATE TABLE signal_acknowledgments (
    signal_type TEXT NOT NULL,      -- 'churn_interaction' | 'escalation' | 'support_ticket'
    signal_id   TEXT NOT NULL,      -- interaction UUID, escalation id, or zendesk ticket_id
    user_id     UUID NOT NULL REFERENCES users(id),
    acked_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (signal_type, signal_id)
);
```

- Team-wide semantics come from the primary key: one ack row hides the item for
  everyone; `user_id` + `acked_at` provide attribution.
- **Ack vs. false positive:** ack means "real signal, handled." The existing
  churn `churn_risk_false_positive` flag means "signal was wrong" and feeds
  model calibration. Churn items expose both actions; escalations and tickets
  get ack only (escalations keep their existing verdict flow).
- Items leave the digest by being acked **or** by aging out of the lookback
  window (default 7d, selectable) — nothing piles up after a vacation.

## API

All in `internal/api`, following existing handler patterns.

### `GET /api/digest?interval=7d&min_churn_score=0.5&viewId=...`

Runs three queries concurrently (same goroutine pattern as
`handleCSMDashboard`), each left-joined against `signal_acknowledgments` to
exclude acked items:

1. **Churn-risk interactions** — reuse the existing
   `GetPortfolioChurnRiskInteractions` CTE logic.
2. **Escalations** — recent `hermes_escalations` (first HTTP exposure; today
   MCP-only).
3. **Critical support tickets** — reuse `GetCriticalTicketsTimeFiltered`
   filter logic.

Respects the same `viewId` cohort filter as the dashboard.

```json
{
  "accounts": [{
    "companyId": "...", "companyName": "Acme",
    "worstSeverity": "critical",
    "signals": [
      { "type": "churn_interaction", "id": "...", "occurredAt": "...",
        "title": "...", "evidence": "...", "score": 0.82, "link": "..." },
      { "type": "escalation", "id": "250518a", "...": "..." },
      { "type": "support_ticket", "id": "12345", "...": "..." }
    ]
  }],
  "acknowledged": [ "...same shape, plus ackedBy/ackedAt..." ],
  "warnings": [ "optional, e.g. 'escalations unavailable'" ]
}
```

Accounts sort by worst severity, then most recent signal. Signals normalize to
a common shape (`type`, `id`, `occurredAt`, `title`, `evidence`, `severity`,
`link`) so the frontend renders one card component.

### `POST /api/digest/ack` / `DELETE /api/digest/ack`

Body: `{signalType, signalId}`. User taken from JWT. Insert uses
`ON CONFLICT DO NOTHING` (idempotent; first writer wins attribution). DELETE
un-acks for misclicks from the history view.

The existing `PATCH /api/interactions/{id}/churn-false-positive` is reused
unchanged.

## Frontend

### Page structure (`web/src/pages/home.tsx`)

1. **InlineFilterBar** — unchanged; filters apply to the digest.
2. **Digest** (new, owns the page):
   - Header: "What's new" title, interval selector (24h/48h/7d/14d), churn
     threshold selector, unacked count badge.
   - One **AccountSignalCard** per account: company name, worst-severity
     indicator, signal rows. Each row: type icon, title, evidence snippet,
     relative time; hover actions: **Acknowledge** (all types), **False
     positive** (churn only), deep link (account sentiment tab for churn,
     Zendesk URL for tickets, account overview for escalations).
   - Collapsed **"Acknowledged (N)"** section: acked items with attribution
     and undo.
3. **Compact portfolio strip** — PortfolioHealthBanner slimmed to a single
   stat row.
4. **Below the fold, condensed:** RenewalsPipeline and AtRiskAccountsTable move
   down; UpcomingSection drops its tasks list (keeps meetings + renewals
   count); AssessmentDiscrepancies stays conditional. **HighImpactAlerts is
   removed** — the digest supersedes it.

### Data flow

- `useQuery(['digest', {interval, minScore, viewId}])` with 60s refetch.
- Acks via `useMutation` with optimistic update (remove signal immediately,
  roll back on error), then invalidate `['digest']`.
- The sentiment page's `ChurnRiskInteractionsWidget` stays untouched; the
  digest renders churn data through the new normalized shape.

## Edge cases & error handling

- **Partial source failure:** if one of the three queries fails, return the
  other two plus a `warnings` entry; frontend shows a small notice.
- **Ack races:** `ON CONFLICT DO NOTHING`; second request still returns 200.
- **Signal identity:** churn acks key on the interaction UUID (covers all
  chunks); ticket acks key on `ticket_id`. A ticket with
  `zendesk_updated_at > acked_at` **re-surfaces** — new activity means new
  information.
- **Empty state:** "You're caught up," with acked history still accessible.

## Testing

- Table-driven Go tests for the digest handler: aggregation across sources,
  ack filtering, ticket re-surface rule, view-filter scoping, partial-failure
  degradation.
- sqlc query tests for the ack join logic against the test DB.
- React component test for AccountSignalCard (renders each signal type, ack
  fires mutation, optimistic removal), following the existing
  `RenameViewDialog.test.tsx` pattern.

## Rollout

One migration (the ack table); no changes to existing tables or endpoints.
Ships safely alongside current functionality.
