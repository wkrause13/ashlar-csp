# Ex-Customer Visibility Design

**Date:** 2026-05-14
**Author:** Will Krause (with Claude)
**Status:** Approved, ready for implementation

## Goal

Make accounts of type `Ex-Customer` discoverable in the UI alongside `Customer`
accounts in the **accounts list** and **global search**, with a clear visual
marker, while keeping them excluded from analytical/operational surfaces
(Data Explorer, Renewals) and from the global AI portfolio insights.

## Scope (Option C)

| Surface | Today | After |
|---|---|---|
| Global search (`/api/search`) | Customer only | Customer + Ex-Customer, customers sorted first |
| Accounts list (`/api/companies`) | Customer only | Customer + Ex-Customer, customers sorted first |
| Account detail page | Already accessible by URL | Unchanged (badge already exists) |
| Data Explorer | Customer only | Customer only |
| Renewals page | Customer only | Customer only |
| Dashboard | Customer only | Customer only |
| Sentiment reporting | Customer only | Customer only |
| AI insights agent (`filter_accounts`, `search_portfolio_interactions`, etc.) | Customer only | Customer only |

The AI insights agent is already gated by `LOWER(raw->>'Type') = 'customer'` in
`db/queries/ai_tools.sql` and `db/queries/ai_insights.sql`. No change there —
but a regression test will be added to lock the behavior in.

## Section 1 — Backend SQL & handlers

### 1.1 `db/queries/companies.sql`

Widen `SearchCompanies` and `CountCompaniesSearch` to include Ex-Customer and
sort customers first:

```sql
-- name: SearchCompanies :many
SELECT * FROM companies
WHERE LOWER(TRIM(COALESCE(raw->>'Type', ''))) IN ('customer', 'ex-customer')
  AND (name ILIKE '%' || $1 || '%' OR source_id ILIKE '%' || $1 || '%')
ORDER BY
  CASE WHEN LOWER(TRIM(COALESCE(raw->>'Type', ''))) = 'customer' THEN 0 ELSE 1 END,
  name
LIMIT $2 OFFSET $3;

-- name: CountCompaniesSearch :one
SELECT COUNT(*) FROM companies
WHERE LOWER(TRIM(COALESCE(raw->>'Type', ''))) IN ('customer', 'ex-customer')
  AND (name ILIKE '%' || $1 || '%' OR source_id ILIKE '%' || $1 || '%');
```

Then run `make sqlc` to regenerate `internal/db/companies.sql.go`.

### 1.2 `internal/api/company_handlers.go`

- Rename `listCustomerCompanies` → `listCustomerAndExCustomerCompanies`.
- Widen the inline SQL (`countBase`, `listBase`) to `IN ('customer', 'ex-customer')`.
- Add the same `ORDER BY CASE WHEN ... = 'customer' THEN 0 ELSE 1 END, name` sort.
- Extend `customerListRow` and `CompanyListItem` with `SfAccountType *string`.
- Update the SELECT list to return `raw->>'Type' AS account_type`.
- Update `toAPICompanyListItem` (or the inline mapping) to populate `SfAccountType`.

### 1.3 `internal/api/search_handlers.go`

- Add `SfAccountType *string` to the `SearchResult` struct (or to a
  company-specific subtype if cleaner).
- In `handleGlobalSearch`, derive `SfAccountType` from `c.Raw` (JSON
  `Type` field) when building company results. No sqlc reshape needed —
  `Raw` is `[]byte` and we can `json.Unmarshal` minimally or use
  `gjson`-style read.

### 1.4 Untouched (confirms AI exclusion)

All of the following keep their `LOWER(raw->>'Type') = 'customer'` predicate
and require **no** changes:

- `db/queries/ai_tools.sql` (filter_accounts, search_portfolio_interactions, etc.)
- `db/queries/ai_insights.sql`
- `db/queries/dashboard.sql`
- `db/queries/sentiment_reporting.sql`
- `db/queries/interactions.sql`
- `db/queries/end_users.sql`
- `db/queries/opportunities.sql`
- `db/queries/teams.sql`
- `internal/api/entity_handlers.go::customerAccountTypeClause()` (Data Explorer + Renewals)

## Section 2 — Frontend types & components

### 2.1 `web/src/api/types.ts`

```ts
export interface CompanyListItem {
  // ...existing fields
  sfAccountType?: string | null;
}

export interface SearchResult {
  // ...existing fields
  sfAccountType?: string | null;
}
```

### 2.2 Shared helper — `web/src/lib/account-type.ts`

```ts
export function isExCustomer(sfAccountType?: string | null): boolean {
  return (sfAccountType ?? "").toLowerCase() === "ex-customer";
}
```

Refactor `web/src/components/account/AccountHeader.tsx:37` to use this helper
instead of an inline lowercase check.

### 2.3 `web/src/pages/accounts.tsx`

Render the Ex-Customer badge in each row's name cell, next to the existing
`Unsync'd` badge:

```tsx
{isExCustomer(company.sfAccountType) && (
  <Badge variant="outline" className="border-red-300 bg-red-50 text-red-700">
    Ex-Customer
  </Badge>
)}
```

Match the styling from `AccountHeader` for consistency. No row-level fade or
de-emphasis — the badge alone is sufficient.

### 2.4 `web/src/components/GlobalSearch.tsx`

In the "Accounts" command group, render the Ex-Customer badge inline after
the company name. Sort order is enforced by the backend (customers first,
ex-customers last) — no client-side sorting needed.

### 2.5 No changes

- `web/src/pages/renewals.tsx`, `data-table.tsx`, `dashboard.tsx`,
  `insights.tsx`, `sentiment-reporting.tsx` — all consume customer-only
  endpoints.

## Section 3 — Tests

### Backend

1. `internal/api/company_handlers_test.go` — extend with table-driven cases:
   - `listCustomerAndExCustomerCompanies` returns both Customer and Ex-Customer.
   - Customers sort before Ex-Customers, then alphabetical.
   - Search by name matches across both types, customers first.
   - `Prospect` / unknown types excluded.
   - Each row has `sfAccountType` populated correctly.

2. `internal/api/search_handlers_test.go` (create if absent) — assert
   `handleGlobalSearch` returns Ex-Customers after Customers and carries
   `sfAccountType` on each result.

3. `internal/api/entity_handlers_test.go` — add a regression test that
   Data Explorer queries still exclude Ex-Customers (lock in `customerAccountTypeClause`).

4. **AI-insights regression test** — add a test that exercises
   `FilterAccountsForInsights` against a fixture containing an Ex-Customer
   row and asserts the row is not returned. Cheap insurance against future
   drift in `ai_tools.sql`.

### Frontend

5. `AccountHeader.test.tsx` — refactor to use `isExCustomer` helper;
   existing test coverage carries.
6. `accounts.test.tsx` (new or extended) — mount with Customer + Ex-Customer
   fixture, assert badge renders only on the Ex-Customer row.
7. `GlobalSearch.test.tsx` — extend if it exists; skip if not.

8. No dedicated test for `isExCustomer` — a one-line wrapper, covered
   transitively.

## Section 4 — Build & verification sequence

1. Edit `db/queries/companies.sql`.
2. Run `make sqlc`.
3. Edit Go: `company_handlers.go`, `search_handlers.go`.
4. Edit frontend: `types.ts`, new `lib/account-type.ts`, `AccountHeader.tsx`,
   `accounts.tsx`, `GlobalSearch.tsx`.
5. Add tests.
6. Verify:
   - `go build ./...`
   - `go test ./internal/api/...`
   - `go test ./...`
   - `cd web && npm run lint && npm run build`
   - `cd web && npm test`
7. Manual smoke (per CLAUDE.md UI rule):
   - Global search for a known Ex-Customer → badge visible, sorted after Customers.
   - `/accounts` page search → row visible with badge, Customers first.
   - `/data/companies` (Data Explorer) → Ex-Customer **not** present.
   - `/renewals` → Ex-Customer **not** present.
   - Insights AI panel: ask "list all my accounts" → Ex-Customer **not** returned.

## Naming decision

`listCustomerCompanies` → `listCustomerAndExCustomerCompanies`. The longer
name is more descriptive and we explicitly chose accuracy over brevity here.

## Out of scope

- Filtering UI ("show only Customers" / "show only Ex-Customers" toggle) —
  not requested; if needed later, the backend already returns
  `sfAccountType` and could accept a `?account_type=` query param.
- Hybrid-search "Related Activity" results in global search — interactions
  can belong to Ex-Customer accounts but currently render without a
  company-type marker. Out of scope; could be added later by surfacing
  `sfAccountType` on `InteractionSearchResult`.
- Row-level de-emphasis (opacity/grey) for Ex-Customer rows. Badge alone
  is the chosen marker.
