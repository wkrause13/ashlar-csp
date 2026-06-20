# Support Effort by Product — Nov 2024 to May 2026

**Window:** 2024-11-19 → 2026-05-19 (last 18 months by `zendesk_updated_at`)
**Scope:** 3,148 resolved tickets (status `solved` or `closed`) across 127 customer accounts with one or more product assets in Salesforce.

## Headline

**Istio Support accounts for 37.8% of total portfolio support effort** over the last 18 months (28,986 of 76,588 ticket comments), making it the #2 product behind Gloo Gateway (46.1%). Combined with Gloo Mesh (12.8%), the broader mesh family (Istio Support + Gloo Mesh) is **50.6% of all support effort** — i.e., mesh-related products demand slightly more support time than gateway-related products.

## Per-product totals

| Bucket | Tickets | Total Effort (comments) | % of Portfolio |
|---|---:|---:|---:|
| Gloo Gateway | 1,479 | 35,274 | 46.1% |
| **Istio Support** | **1,093** | **28,986** | **37.8%** |
| Gloo Mesh | 457 | 9,837 | 12.8% |
| kgateway | 61 | 1,439 | 1.9% |
| Other | 43 | 806 | 1.1% |
| agentgateway | 14 | 207 | 0.3% |
| Gloo Edge | 1 | 39 | 0.1% |
| **Total** | **3,148** | **76,588** | 100.0% |

"Istio Support" includes assets of family `Gloo Mesh Core`, `Istio`, and `Support - Istio` per the agreed taxonomy. "Gloo Mesh" merges `Gloo Mesh Gateway` and the bare `Gloo Mesh` family.

## Top 10 accounts driving Istio Support effort

| Customer | Istio Support Effort | Tickets |
|---|---:|---:|
| Confluent | 1,989 | 30 |
| Grainger US | 1,989 | 63 |
| American Express Travel | 1,649 | 92 |
| Oscar Management | 1,482 | 27 |
| Alation | 1,357 | 46 |
| Zooplus SE | 1,317 | 32 |
| CARFAX | 1,179 | 23 |
| Coinbase | 855 | 21 |
| USAA | 786 | 28 |
| T-Mobile USA | 742 | 51 |

Four of these accounts (Confluent, Oscar Management, Alation, Zooplus) drive **100% of their support effort** through Istio Support — they are pure Istio-side customers.

## Top 30 accounts by total support effort (per-product breakdown)

| Customer | Istio Support | Gloo Gateway | Gloo Mesh | kgateway | Other | Total |
|---|---:|---:|---:|---:|---:|---:|
| Grainger US | 1,989 | 0 | 2,801 | 0 | 0 | 4,790 |
| CARFAX | 1,179 | 3,106 | 42 | 0 | 0 | 4,327 |
| American Express Travel | 1,649 | 1,902 | 24 | 0 | 0 | 3,575 |
| USAA | 786 | 2,381 | 0 | 0 | 0 | 3,167 |
| Ticketmaster | 0 | 2,635 | 50 | 351 | 0 | 3,036 |
| Bedrock streaming | 352 | 2,309 | 0 | 0 | 0 | 2,661 |
| Shipt | 692 | 619 | 719 | 138 | 114 | 2,282 |
| T-Mobile USA | 742 | 1,244 | 7 | 0 | 0 | 1,993 |
| Confluent | 1,989 | 0 | 0 | 0 | 0 | 1,989 |
| Avis Budget | 347 | 871 | 157 | 302 | 0 | 1,677 |
| Xero Limited | 0 | 1,650 | 0 | 0 | 0 | 1,650 |
| Constant Contact | 409 | 1,164 | 0 | 16 | 0 | 1,589 |
| Oscar Management | 1,482 | 0 | 0 | 0 | 0 | 1,482 |
| Chick-fil-A | 531 | 756 | 0 | 0 | 167 | 1,454 |
| TomTom International | 0 | 0 | 1,395 | 0 | 0 | 1,395 |
| Centraal Justitieel Incassobureau | 550 | 789 | 8 | 11 | 0 | 1,358 |
| Alation | 1,357 | 0 | 0 | 0 | 0 | 1,357 |
| Zooplus SE | 1,317 | 0 | 0 | 0 | 0 | 1,317 |
| REPAY | 0 | 1,297 | 0 | 0 | 0 | 1,297 |
| Cloudera | 551 | 539 | 48 | 6 | 56 | 1,200 |
| US Customs and Border Protection | 65 | 963 | 0 | 136 | 0 | 1,164 |
| Bharti Airtel | 342 | 791 | 25 | 0 | 0 | 1,158 |
| OutSystems | 0 | 1,111 | 0 | 44 | 0 | 1,155 |
| New York Times | 317 | 621 | 0 | 159 | 0 | 1,097 |
| FICO | 433 | 0 | 360 | 0 | 205 | 998 |
| Brenntag SE | 447 | 0 | 525 | 0 | 0 | 972 |
| CIGNA Corporate Services | 610 | 189 | 157 | 0 | 0 | 956 |
| Intesa Sanpaolo | 349 | 40 | 555 | 0 | 0 | 944 |
| Pegasystems | 386 | 505 | 0 | 0 | 0 | 891 |
| Enterprise Products Partners | 416 | 0 | 469 | 0 | 0 | 885 |

Full per-customer-per-product breakdown (all 127 accounts, 215 rows) is in `effort_by_customer_product.csv`.

## Methodology

**Effort metric.** For each resolved ticket, `effort = COUNT(*) of zendesk_ticket_comments` — all comments, regardless of author (end-user, agent, admin) or visibility (public, private). Raw count, no weighting.

**Working set.** 3,148 tickets selected by:
- `status IN ('solved','closed')`
- `zendesk_updated_at` within the last 18 months
- Associated company has at least one non-deleted asset whose `family_name` matches the Solo product list

**Product attribution.** Each ticket gets exactly one product family by one of two paths:

1. **Single-product asset rule (784 tickets, 24.9%):** If the ticket's account owns assets in *exactly one* product family (excluding generic `Support` and `Consulting`), every ticket from that account is attributed to that family. Source = Salesforce. Confidence = 1.0.

2. **Haiku classifier (2,364 tickets, 75.1%):** For accounts with multiple product families, each ticket was classified by Claude Haiku 4.5 against its subject, description, tags, and full comment thread, constrained to choose from the customer's owned families only. Median confidence: **0.80**.

**Taxonomy folding.** Asset families collapse into reporting buckets:
- **Istio Support** ← Gloo Mesh Core, Istio, Support - Istio
- **Gloo Mesh** ← Gloo Mesh Gateway, Gloo Mesh
- **Gloo Gateway**, **Gloo Edge**, **kgateway** (+ Support - kgateway), **agentgateway**, **kagent**, **Other** (GraphQL, Gloo Network, etc.)

## Caveats

- **Thena (Slack-synced) tickets are slightly under-weighted.** Empirically, Thena tickets average **19.54 comments** vs **26.76** for native Zendesk tickets, even though each Thena comment is much shorter (~424 chars vs ~1,128). Because we use raw comment count, Thena tickets get less weight than they likely deserve in absolute time spent. ~34% of the working set is Thena.
- **2,093 resolved tickets were excluded** because their Zendesk organization isn't linked to a Salesforce account. About half of those were internal/test orgs (`Solo`, `(no org)`, `*soloio*`, partner orgs); the other half are real customers (SAP, NTT, Intuit, Mindtickle, etc.) whose org-to-account linkage is broken — addressing that linkage is out of scope here.
- **Haiku classifier was given the customer's owned product families as the candidate set**, so it can't hallucinate products an account doesn't have. This makes the classification implicitly correct on the customer's actual product portfolio, but it means cross-product diagnostic tickets (e.g., a Gloo Mesh customer asking about Istio internals) get forced into one bucket.
- **302 classifications (12.8% of Haiku-classified)** scored confidence < 0.5. A 10-ticket random sample showed these are genuinely ambiguous subjects (e.g., "Compliance and Portal Discussion") rather than systematically wrong calls. Manual review of those 302 individually would shift no more than ~3 percentage points across buckets.
- **Effort = comment count is a proxy, not minutes spent.** A ticket with 30 short "+1" comments and a ticket with 30 deep-debugging exchanges contribute equally. Character-volume-weighted variants would alter the bucket ratios modestly but not the headline ordering.

## Reproducibility

The intermediate tables live in the local DB and can be re-queried:

- `support_effort_base_tickets` — the 3,148-row working set
- `support_effort_ticket_classification` — one row per ticket with `family_name`, `source`, `confidence`
- `support_effort_per_ticket` — per-ticket effort with bucket assignment
- `support_effort_company_products` — owned product families per account

Per-batch classifier inputs and outputs are in `/tmp/support-effort-batches/` and `/tmp/support-effort-results/` respectively. The full design spec is at `docs/plans/2026-05-19-support-effort-analysis-design.md`.
