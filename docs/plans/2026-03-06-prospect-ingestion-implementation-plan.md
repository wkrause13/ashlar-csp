# Prospect Ingestion Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Extend Gmail, Google Calendar, and Gong ingestion so allowed prospect-domain records are stored safely without entering the current customer interaction, embedding, sentiment, or churn pipelines until the linked Salesforce account becomes a customer.

**Architecture:** Keep `companies` as the single account registry and `company_domains` as the sole allowlist. Reuse the existing raw Gmail, calendar, and Gong tables, but gate normalized interaction job creation on the linked company’s Salesforce `Type`. When a company transitions to customer, enqueue interaction jobs for its historical raw rows rather than migrating raw data.

**Tech Stack:** Go 1.25, PostgreSQL, sqlc, existing Gmail/Calendar/Gong syncers, interaction jobs, AI interaction job processor, Salesforce account sync.

---

### Task 1: Shared Allowed-Domain Lookup

**Files:**
- Create: `internal/companydomains/lookup.go`
- Create: `internal/companydomains/lookup_test.go`
- Modify: `db/queries/companies.sql`
- Regenerate: `internal/db/companies.sql.go`
- Regenerate: `internal/db/querier.go`
- Regenerate: `internal/db/models.go`

**Step 1: Write the failing tests**

Create tests in `internal/companydomains/lookup_test.go` that cover:

- one company with multiple domains
- one domain mapped to multiple companies, choosing the first deterministic candidate
- no match
- customer classification from Salesforce raw `Type`
- no website fallback behavior

Include table-driven cases around a pure constructor plus a `ResolveDomains([]string)` method.

**Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/companydomains -run 'TestLookup|TestResolveDomains|TestIsCustomer' -v
```

Expected:

- package or symbols missing

**Step 3: Add the sqlc query for lookup input**

In `db/queries/companies.sql`, add a new query such as `ListCompaniesForAllowedDomainLookup` that returns only the fields needed for the shared lookup:

- `id`
- `name`
- `company_domains`
- `raw`

Filter it to active Salesforce-backed companies only and do not include website fallback behavior in SQL or Go.

Run:

```bash
make sqlc
```

Expected:

- generated `internal/db/*.sql.go` updates with the new query

**Step 4: Implement the shared lookup**

Create `internal/companydomains/lookup.go` with:

- a deterministic input sort
- parsing of comma-separated `company_domains`
- `domain -> []company candidate`
- a result type that includes:
  - chosen company id
  - chosen company name
  - whether the company is currently a customer
  - duplicate candidate metadata when a domain maps to multiple companies

Add a helper that derives customer status from the company’s Salesforce raw `Type` using the same semantic rule current customer surfaces use.

**Step 5: Run test to verify it passes**

Run:

```bash
go test ./internal/companydomains -run 'TestLookup|TestResolveDomains|TestIsCustomer' -v
```

Expected:

- PASS

**Step 6: Do not commit**

Do not commit in this repo unless the user explicitly asks for it.

### Task 2: Gmail Prospect-Safe Gating

**Files:**
- Modify: `internal/google/sync_gmail.go`
- Create: `internal/google/sync_gmail_test.go`

**Step 1: Write the failing tests**

Create focused tests in `internal/google/sync_gmail_test.go` around the new decision points:

- no allowed-domain match means the message is ignored
- allowed-domain match on a non-customer company saves raw data but does not create an interaction job
- allowed-domain match on a customer company saves raw data and creates an interaction job
- duplicate-domain match logs an error and still chooses the deterministic company

Prefer extracting a small helper or narrow sync-store interface so the test does not need a full `db.Querier` fake.

**Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/google -run 'TestGmailSyncer' -v
```

Expected:

- FAIL on missing helper behavior or missing interaction-job gating

**Step 3: Replace the local Gmail domain lookup**

Update `internal/google/sync_gmail.go` to:

- remove website fallback use
- stop using the local one-company-per-domain map
- use `internal/companydomains`
- log duplicate-domain matches with candidate metadata

Keep the raw save path intact.

**Step 4: Gate interaction job creation**

After the raw email row is saved and linked:

- if the matched company is a customer, preserve the current behavior:
  - create interaction job
  - attempt inline interaction creation
- if the matched company is not a customer:
  - skip interaction job creation
  - skip inline interaction creation
  - still save participants

**Step 5: Run test to verify it passes**

Run:

```bash
go test ./internal/google -run 'TestGmailSyncer' -v
```

Expected:

- PASS

**Step 6: Do not commit**

Do not commit unless explicitly requested.

### Task 3: Calendar Prospect-Safe Gating

**Files:**
- Modify: `internal/google/sync_calendar.go`
- Create: `internal/google/sync_calendar_test.go`

**Step 1: Write the failing tests**

Create focused tests in `internal/google/sync_calendar_test.go` for:

- no external attendee domain match means no event is persisted
- prospect-company match persists raw event and attendees but does not create an interaction job
- customer-company match persists raw event and attendees and creates an interaction job
- duplicate-domain match is logged and resolved deterministically

**Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/google -run 'TestCalendarSyncer' -v
```

Expected:

- FAIL on missing gating behavior

**Step 3: Replace the local Calendar lookup**

Update `internal/google/sync_calendar.go` to use the shared allowed-domain lookup from `internal/companydomains`.

Do not introduce any matching fallback beyond `company_domains`.

**Step 4: Gate interaction creation by customer status**

Preserve:

- raw event persistence
- attendee persistence

But only run:

- `CreateInteractionJob`
- inline interaction creation
- interaction-job completion/failure bookkeeping

when the matched company is classified as a customer.

**Step 5: Run test to verify it passes**

Run:

```bash
go test ./internal/google -run 'TestCalendarSyncer' -v
```

Expected:

- PASS

**Step 6: Do not commit**

Do not commit unless explicitly requested.

### Task 4: Gong Prospect-Safe Gating

**Files:**
- Modify: `internal/gong/sync.go`
- Modify: `internal/gong/sync_test.go`

**Step 1: Write the failing tests**

Extend `internal/gong/sync_test.go` to cover:

- multi-domain company support
- duplicate domain choosing the deterministic company and logging an error
- prospect-company match saves the raw call and participants but creates no interaction job
- customer-company match preserves the current interaction job path

**Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/gong -run 'TestDomainLookup|TestSyncer|TestSelectCompany' -v
```

Expected:

- FAIL on one-company-per-domain assumptions or missing customer gating

**Step 3: Replace the Gong lookup**

Update `internal/gong/sync.go` to use the shared `internal/companydomains` lookup rather than its local `domainToCompany` map.

Keep deterministic duplicate handling and high-signal logging.

**Step 4: Gate interaction job creation**

In `saveCallTx`:

- always save matched raw call rows and participants
- only create interaction jobs and inline interactions when the matched company is a customer
- leave unlinked-call reconciliation behavior intact for the matched-company case, but make sure it also respects customer gating when creating interactions later

**Step 5: Run test to verify it passes**

Run:

```bash
go test ./internal/gong -run 'TestDomainLookup|TestSyncer|TestSelectCompany' -v
```

Expected:

- PASS

**Step 6: Do not commit**

Do not commit unless explicitly requested.

### Task 5: Promotion Enqueue On Salesforce Type Change

**Files:**
- Modify: `db/queries/gmail_emails.sql`
- Modify: `db/queries/google_calendar_events.sql`
- Modify: `db/queries/gong_calls.sql`
- Regenerate: `internal/db/gmail_emails.sql.go`
- Regenerate: `internal/db/google_calendar_events.sql.go`
- Regenerate: `internal/db/gong_calls.sql.go`
- Create: `internal/interactions/promotion_jobs.go`
- Create: `internal/interactions/promotion_jobs_test.go`
- Modify: `internal/sync/account.go`
- Create: `internal/sync/account_promotion_test.go`

**Step 1: Write the failing tests**

Add tests for two layers:

- `internal/interactions/promotion_jobs_test.go`
  - enqueue Gmail/calendar/Gong interaction jobs for raw rows missing interactions
  - do not enqueue duplicates if the interaction job or interaction already exists
- `internal/sync/account_promotion_test.go`
  - when a company transitions from non-customer to customer by Salesforce `Type`, enqueue promotion jobs
  - when the company stays prospect or stays customer, enqueue nothing

**Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/interactions -run 'TestPromotion' -v
go test ./internal/sync -run 'TestAccount.*Promotion' -v
```

Expected:

- FAIL because the enqueue helper and transition logic do not exist yet

**Step 3: Add sqlc queries for raw rows missing interactions**

In each raw source query file, add a query that lists source row ids for one `company_id` where no normalized interaction exists yet:

- Gmail: rows in `gmail_emails`
- Calendar: rows in `google_calendar_events`
- Gong: rows in `gong_calls`

Use `source_type` plus `source_record_id` to detect existing normalized interactions.

Run:

```bash
make sqlc
```

Expected:

- generated query code for the new list operations

**Step 4: Implement promotion job enqueuing**

Create `internal/interactions/promotion_jobs.go` with a helper that:

- accepts `company_id`
- lists raw Gmail/calendar/Gong rows missing interactions
- creates `interaction_jobs` for each source row
- relies on existing unique constraints or duplicate-safe behavior for idempotency

This should enqueue work only. Do not create interactions inline here.

**Step 5: Detect Salesforce type transition**

Update `internal/sync/account.go` so the account syncer:

- reads the previous company record if it exists
- computes old customer status from the old raw `Type`
- upserts the new company row
- computes new customer status from the incoming Salesforce record
- if the transition is non-customer -> customer:
  - call the promotion enqueue helper for that `company_id`

Keep this narrow. Do not introduce a second promotion flag or manual toggle.

**Step 6: Run test to verify it passes**

Run:

```bash
go test ./internal/interactions -run 'TestPromotion' -v
go test ./internal/sync -run 'TestAccount.*Promotion' -v
```

Expected:

- PASS

**Step 7: Do not commit**

Do not commit unless explicitly requested.

### Task 6: Full Verification And Regression Pass

**Files:**
- Modify: `docs/plans/2026-03-06-prospect-ingestion-design.md` only if implementation details diverge materially

**Step 1: Run focused package tests**

Run:

```bash
go test ./internal/companydomains ./internal/google ./internal/gong ./internal/interactions ./internal/sync -v
```

Expected:

- PASS

**Step 2: Run full Go test suite**

Run:

```bash
go test ./...
```

Expected:

- PASS

**Step 3: Run Go lint**

Run:

```bash
golangci-lint run
```

Expected:

- no lint errors

**Step 4: Run build**

Run:

```bash
make build
```

Expected:

- successful build of all binaries

**Step 5: Sanity-check promotion workflow manually**

Use a small fixture or staging data path to verify:

- prospect-company raw Gmail/calendar/Gong rows persist
- no interactions are created while the company is still non-customer
- after Salesforce `Type` changes to customer and the account sync runs, interaction jobs are enqueued for historical raw rows

**Step 6: Do not commit**

Do not commit unless explicitly requested.

## Notes

- This plan intentionally keeps current customer semantic search queries unchanged.
- Frontend work is out of scope for this plan.
- If implementation reveals that the current customer predicate is inconsistent across packages, normalize it in one helper and update callers in the touched backend code only.
