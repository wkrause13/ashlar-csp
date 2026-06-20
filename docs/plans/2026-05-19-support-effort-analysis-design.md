# Support Effort by Product — Analysis Design

**Date:** 2026-05-19
**Status:** Design validated, ready for execution
**Author:** Will Krause (with Claude)

## Goal

Quantify how much support-team effort goes to each product family — in
particular Istio Support (which folds in Gloo Mesh Core) — relative to
the rest of the portfolio, over the last 18 months.

The headline KPI: **% of total portfolio support effort spent on
Istio Support**.

## Scope & data

### Effort metric

For each resolved ticket:

```
effort = COUNT(*) of zendesk_ticket_comments
```

All comments count: end-user, agent, admin; public and private.

**No Thena adjustment.** Empirical calibration showed Thena
(Slack-synced) tickets average **19.23 comments** vs **23.77** for
native Zendesk tickets — i.e. raw comment count already under-weights
Thena tickets. The original spec's premise (Slack inflates comment
count) was empirically inverted: Thena comments are shorter (~424 chars
vs 1,128) but not more numerous. We accept that Thena tickets will
appear slightly *less* effort-intensive than they are; this is a noted
caveat in the report.

### Working set

```sql
SELECT t.*
FROM zendesk_tickets t
JOIN companies c ON c.id = t.company_id
WHERE t.status IN ('solved','closed')
  AND t.zendesk_updated_at > now() - interval '18 months'
  AND EXISTS (
    SELECT 1 FROM assets a
    WHERE a.company_id = t.company_id
      AND a.deleted_at IS NULL
      AND a.family_name IN (
        'Gloo Gateway','Gloo Mesh Gateway','Gloo Mesh Core',
        'Istio','Support - Istio','Support','kgateway',
        'Support - kgateway','agentgateway','kagent',
        'GraphQL','Gloo Network'
      )
  );
```

**Expected size:** ~5,844 tickets total; **~3,288 after the 18-month
resolved-in-window cut** (~1,200 single-product + ~2,486 multi-product).

### Exclusions and why

- **2,093 tickets from accounts with no asset linkage** — dropped at the
  `assets` join. Mostly internal/test/partner orgs (`Solo` 854,
  `(no org)` 652, `Soloio` 48, `Tai [Partner]` 45, `Dummy Org` 26), plus
  ~600 real customers whose Zendesk org isn't wired to a Salesforce
  account. Addressing the latter is out of scope for this analysis.
- **Tickets older than 18 months by `zendesk_updated_at`** — out of
  window.
- **`status = 'solved'` only** would have given just 24 tickets;
  including `closed` captures the ~7,913 auto-closed solved tickets.

## Classification pipeline

Each ticket in the working set is assigned exactly one `family_name`,
later folded into the reporting taxonomy.

### Path A — Single-product attribution (deterministic)

A company is "single-product" if its non-deleted assets cover *exactly
one* distinct `family_name` from the allowed list (excluding generic
`Support` and `Consulting`). All tickets from that company get that
family directly from Salesforce.

```sql
WITH company_products AS (
  SELECT company_id,
         ARRAY_AGG(DISTINCT family_name ORDER BY family_name) AS families
  FROM assets
  WHERE deleted_at IS NULL
    AND family_name IN (<allowed list, excl. Support/Consulting>)
  GROUP BY company_id
)
SELECT t.id, cp.families[1] AS family_name
FROM base_tickets t
JOIN company_products cp ON cp.company_id = t.company_id
WHERE array_length(cp.families, 1) = 1;
```

**Expected:** ~1,200 tickets attributed by this path.

### Path B — Haiku subagent classification (multi-product accounts)

For the remaining ~2,486 tickets, dispatch parallel Claude Code `Agent`
calls with `model: "haiku"`. **Batch size: 25 tickets per agent →
~100 parallel agent runs.**

Each subagent receives:
- The list of product families that account owns (constrained choice)
- For each ticket: subject, description, tags, and **all comments** in
  chronological order

Output schema (per ticket):
```json
{"ticket_id": "...", "family_name": "Gloo Mesh Core", "confidence": 0.88}
```

The classifier is **constrained to the customer's owned families** so it
cannot hallucinate products the account doesn't have.

**Persistence:** Results land in a temp table
`tmp_ticket_product_classification` keyed by `ticket_id`. Failed batches
are retried individually. Low-confidence (<0.5) results are logged for
spot-check but still count toward the rollups.

## Effort score & rollups

### Per-ticket effort

```sql
SELECT t.id, t.company_id, c.name AS customer_name,
       cls.family_name,
       COUNT(cm.id) AS effort
FROM base_tickets t
JOIN companies c ON c.id = t.company_id
JOIN tmp_ticket_product_classification cls ON cls.ticket_id = t.id
LEFT JOIN zendesk_ticket_comments cm ON cm.ticket_id = t.id
GROUP BY t.id, t.company_id, c.name, cls.family_name;
```

### Taxonomy folding

```sql
CASE
  WHEN family_name IN ('Gloo Mesh Core','Istio','Support - Istio')
       THEN 'Istio Support'
  WHEN family_name IN ('Gloo Mesh Gateway','Gloo Mesh')
       THEN 'Gloo Mesh'
  WHEN family_name = 'Gloo Gateway'         THEN 'Gloo Gateway'
  WHEN family_name = 'Gloo Edge'            THEN 'Gloo Edge'
  WHEN family_name IN ('kgateway','Support - kgateway')
       THEN 'kgateway'
  WHEN family_name = 'agentgateway'         THEN 'agentgateway'
  WHEN family_name = 'kagent'               THEN 'kagent'
  ELSE 'Other'
END AS bucket
```

### Two rollups

1. **Per-product (portfolio):** `bucket | tickets | total_effort | pct_of_portfolio_effort`. The headline KPI is the `Istio Support` row.
2. **Per-customer × product matrix:** `customer_name | bucket | tickets | total_effort`. Top 30 in the report, full set in CSV.

### Sanity checks

- `SUM(effort)` across both rollups must match.
- Every `base_tickets` row must have exactly one classification (assert
  join cardinality = 1).
- Print Haiku confidence distribution; if median <0.6, surface a
  methodology caveat.

## Deliverables

**Location:** `docs/analyses/2026-05-19-support-effort-by-product/`

**Files:**

1. **`report.md`** — narrative report with:
   - Headline KPI (Istio Support % of portfolio)
   - Methodology section
   - Caveats (Thena under-weighting, 2,093 excluded tickets, classifier confidence)
   - Per-product totals table
   - Top 30 customers by effort with per-product breakdown

2. **`effort_by_product.csv`** — `bucket, tickets, total_effort, pct_of_portfolio`

3. **`effort_by_customer_product.csv`** — `customer_name, bucket, tickets, total_effort` (full set for spreadsheet pivoting)

**Out of scope (explicitly):** time-series trends, sentiment, ticket-level drill-downs, SLA analysis.

## Execution plan

1. **Build working set** (SQL, ~2 min) — materialize `base_tickets` temp table, run sanity counts.
2. **Single-product attribution** (SQL, ~1 min) — insert direct asset-based classifications.
3. **Multi-product classification** (Haiku subagents, ~10–20 min wall time):
   - Pull multi-product tickets with full comment threads into JSON batches of 25 at `/tmp/support-effort-batches/batch-NNN.json`.
   - Dispatch parallel `Agent` calls (model: haiku) — one per batch.
   - Each agent writes result JSON to `/tmp/support-effort-results/batch-NNN.json`.
   - Load results into `tmp_ticket_product_classification`.
   - Spot-check 10 random low-confidence (<0.5) results by hand.
4. **Rollups** (SQL, ~1 min) — per-product and per-customer×product temp tables; sanity-check totals.
5. **Generate deliverables** (~5 min) — export CSVs via `\copy`; hand-author `report.md`.
6. **Commit** — only when explicitly requested.

## Failure modes & mitigations

| Failure | Mitigation |
| --- | --- |
| Haiku batch returns malformed JSON | Retry batch with stricter prompt; on second failure, log and skip those tickets (cap acceptable loss at 1%) |
| Classifier picks a family the account doesn't own | Reject result, default to the account's most-prevalent family by asset count, log for review |
| Batch agent times out | Split batch in half and retry |
| Median classifier confidence <0.6 | Surface in report's caveats section |

## Cost estimate

- ~2,486 tickets × avg ~20KB context ≈ 12M input tokens
- Haiku 4.5: ~$1/M input tokens → **~$12 in API costs**
- Output is small (classification JSON) — negligible
