# Prospect Ingestion Design

## Overview

Extend Gmail, Google Calendar, and Gong ingestion so Customer360 can safely ingest prospect communications without degrading the current customer-focused AI and search systems.

The core constraint is privacy: only records matching an explicit Salesforce-backed domain allowlist may be ingested. The core product constraint is isolation: prospect-origin data must not enter the current `interactions` and `interaction_chunks` pipeline in phase 1.

## Goals

- Ingest Gmail, calendar, and Gong records for prospect accounts as well as customer accounts.
- Use `companies.company_domains` as the only allowed-domain source for Gmail, calendar, and Gong matching.
- Preserve the current customer-only AI path for embeddings, sentiment, churn, and semantic search.
- Make promotion from prospect to customer automatic based on Salesforce account `Type`.
- Reuse existing raw source tables where possible instead of building a parallel copy of all source schemas.

## Non-Goals

- Add prospect data to the current semantic search corpus in phase 1.
- Run sentiment analysis or churn-risk analysis for prospect-origin records in phase 1.
- Introduce a manual promotion control outside Salesforce.
- Add secondary privacy matchers such as website fallback, name matching, or inferred domains.

## Current Constraints In The Codebase

- The current normalized interaction model is keyed to `company_id` and feeds `interaction_chunks`, embeddings, and sentiment.
- New chunk embeddings automatically chain into sentiment jobs.
- Customer-facing semantic search queries operate over the shared `interaction_chunks` corpus.
- The Salesforce account sync already pulls all account types into `companies`, while many current customer-facing surfaces explicitly filter to customer accounts.

Because of that coupling, reusing the current interaction pipeline for prospect data would expand the retrieval corpus and force customer/prospect filtering into systems that are currently customer-oriented by design.

## Architecture

Keep `companies` as the single account registry for both customers and prospects, and treat `company_domains` as the only privacy allowlist.

Prospect-origin Gmail, calendar, and Gong data should use a separate processing path, not a separate identity model:

- Raw source data continues to land in the existing raw source tables.
- Current customer AI flow remains unchanged:
  - source table
  - interaction creation
  - chunking
  - embeddings
  - sentiment and churn
- Prospect flow stops at raw persistence and participant persistence.

Domain mapping rules:

- One company can own many domains.
- One domain should map to one company.
- If the same domain is present on multiple companies, sync still accepts the record, resolves to the first deterministically selected company, and logs a data-quality error.
- If no allowed domain matches, the record is ignored and not persisted.

This preserves the current customer retrieval quality while letting Customer360 accumulate prospect raw data safely.

## Components

### Domain Resolver

Build a shared domain resolver from `companies.company_domains`.

Instead of the current `domain -> company_id` assumption, use:

- `domain -> []company_id`

The candidate list must be ordered deterministically so the same duplicate-domain record always resolves to the same company until Salesforce data is fixed.

Responsibilities:

- Parse comma-separated `company_domains`.
- Normalize domains to lowercase trimmed values.
- Return:
  - no match
  - single deterministic match
  - duplicate deterministic match plus candidate metadata for logging

### Raw Source Storage

Reuse the existing raw tables:

- `gmail_emails`
- `google_calendar_events`
- `gong_calls`

And their participant tables:

- `gmail_email_participants`
- `calendar_event_attendees`
- `gong_call_participants`

These tables are already the raw operational record. The contamination risk is not in these tables; it is in the later interaction and AI pipeline.

### Customer Eligibility Gate

After raw persistence, determine whether the linked `company_id` is eligible for the current normalized interaction path.

The initial classification rule is the same rule current customer surfaces already use:

- Salesforce account `Type` indicates whether the company is a customer.

If customer:

- create interaction job
- create interaction inline if possible
- continue with chunks, embeddings, and downstream sentiment as today

If not customer:

- stop after raw row and participant save
- do not create `interaction_jobs`
- do not create `interaction_chunk_jobs`
- do not create interactions or chunks

### Promotion Backfill

Promotion is a processing transition, not a raw-data migration.

When Salesforce account `Type` changes so the company is now treated as a customer:

- run a targeted backfill for that `company_id`
- build `interactions` from historical Gmail, calendar, and Gong raw rows
- let the normal chunking, embedding, and later sentiment path proceed from there

The raw rows remain in place. Only processing eligibility changes.

## Data Flow

### 1. Build domain allowlist

- Load Salesforce-backed `companies` with non-empty `company_domains`.
- Expand each company’s comma-separated domains.
- Build `domain -> []company_id`.
- Sort candidate companies deterministically.
- If duplicates exist for a domain, retain them for logging but choose the first deterministic company for runtime matching.

### 2. Evaluate inbound records

- Gmail: inspect sender and recipient domains.
- Calendar: inspect external attendee domains.
- Gong: inspect external participant domains.

If no allowed domain matches:

- do not persist the record

### 3. Persist raw records

If an allowed domain matches:

- save the record into the existing source table
- set `company_id`
- save participants or attendees as today

### 4. Classify for normalized processing

Read the linked company’s Salesforce account `Type`.

If customer:

- follow the current interaction job and interaction creation path

If not customer:

- stop after raw persistence

### 5. Promote by Salesforce type change

When Salesforce `Type` changes so the company is now treated as a customer:

- run a targeted backfill by `company_id` over stored Gmail, calendar, and Gong raw rows
- create `interactions`
- let downstream chunk, embed, and analysis pipelines operate as usual

### 6. Continue post-promotion

Once the company is treated as a customer, all future Gmail, calendar, and Gong records for that company automatically use the current customer interaction pipeline.

## Error Handling

### Privacy failures

- If no `company_domains` match exists, skip the record entirely.
- Do not use website fallback, inferred end-user domains, account names, or other secondary matchers.
- `company_domains` is the only allowlist.

### Data-quality failures

- If a domain resolves to multiple companies, still ingest the record.
- Pick the first deterministic company for runtime matching.
- Emit a high-signal error log containing:
  - `source_type`
  - `source_record_id`
  - `domain`
  - `candidate_company_ids`
  - `candidate_company_names`
  - `chosen_company_id`

### Processing failures

- Raw save and participant save should remain transactional for the source record.
- Customer-only interaction creation is a second stage.
- If raw save succeeds but interaction creation fails, keep the raw record and mark the interaction stage failed for retry.
- Prospect records must never produce partial interaction or AI state.

### Promotion failures

- Promotion backfill must be idempotent and retryable by `company_id`.
- A failure in one source should not block later retries for the same or other sources.

## Observability

Add metrics or counters for:

- `raw_saved_customer`
- `raw_saved_prospect`
- `filtered_no_domain_match`
- `duplicate_domain_match`
- `promotion_backfill_processed`

Duplicate-domain matches should be visible enough to drive Salesforce cleanup.

## Testing Strategy

### Domain resolution tests

- one company with multiple domains
- no domain match
- duplicate domain on multiple companies resolves deterministically and logs an error

### Gmail, calendar, and Gong sync tests

- no allowed-domain match means no raw row persisted
- allowed-domain match on non-customer account persists raw row but creates no interaction job
- allowed-domain match on customer account persists raw row and creates interaction job

### Promotion/backfill tests

- company raw `Type` changes to customer
- historical raw Gmail, calendar, and Gong rows for that `company_id` are converted into interactions
- rerunning promotion backfill is idempotent

## Rollout

### Phase 1

- replace one-to-one domain lookup with deterministic one-domain-to-many-candidates lookup
- add duplicate-domain error logging
- gate interaction job creation on customer classification

### Phase 2

- add targeted promotion backfill by `company_id`

### Phase 3

- evaluate separate prospect AI processing only after raw prospect ingestion is stable and useful

## Notes

- Customer-facing semantic search queries should remain unchanged in phase 1.
- Current interaction chunk and sentiment behavior for existing customer records should remain unchanged.
- Do not commit as part of this design work unless explicitly requested.
