# Async Bulk Email: background send, concurrency, and live progress

**Date:** 2026-06-06
**Status:** Design approved, pending implementation

## Problem

Sending a bulk-email campaign (~480 recipients) takes ~20 minutes and blocks the
HTTP request the entire time. The send loop in `sendCampaignEmails`
(`internal/api/bulk_email_sender.go`) is fully serial — one synchronous Gmail API
round-trip per recipient, no concurrency, no throttle — and it runs **inline inside
the request handler** `handleCreateBulkEmailCampaign`
(`internal/api/bulk_email_handlers.go:445`) using the request context
(`ctx := r.Context()`).

Two consequences:

1. **Fragility.** A closed browser tab, a proxy/ingress idle timeout, or an API pod
   restart (e.g. a rollout) cancels `r.Context()` mid-send. The campaign stops
   partway, leaving recipients stuck `pending` with no automatic resume.
2. **No progress feedback.** The create request returns only after the whole campaign
   finishes, so the UI cannot show incremental progress.

A separately observed issue: 3 recipients received the email twice in the last run
(480 sends across 477 unique addresses), consistent with duplicate recipients in the
select-all set.

## Goals

- Make campaign sending asynchronous and resilient to client disconnects and pod
  restarts.
- Provide a live progress bar in the UI.
- Speed the send up materially while staying under Gmail's per-user limits.
- Add a server-side safety net against duplicate recipients.

## Non-goals

- A dedicated bulk-email worker deployment (rejected: over-provisioned for an
  infrequent job; the in-process goroutine + startup reconciler is sufficient).
- New configurable settings columns for pool size / rate (use constants; no migration).
- Fixing the frontend select-all dedup logic itself (covered by the server-side
  safety net here; frontend fix tracked separately).

## Architecture

### 1. Async create handler

`POST /api/bulk-email/campaigns` becomes fire-and-forget:

1. Keep all current up-front work: validation, daily-quota check, resolve user,
   resolve Gmail client, create campaign (`status=sending`), create recipient rows.
2. **Dedupe recipients by lowercased email** before insert — server-side safety net
   against double-sends.
3. Spawn `go s.runCampaign(context.Background(), campaign.ID, sender)` and return
   **`202 Accepted`** with the campaign ID and initial counts immediately. The
   goroutine uses `context.Background()` (with a ~30 min timeout), not `r.Context()`,
   so client disconnects cannot abort it.

### 2. Concurrency + rate limiting

`sendCampaignEmails` is refactored:

- Prefetch company names once (unchanged).
- Fan recipients across a **worker pool of N=4** goroutines.
- Gate every send through a **shared token-bucket rate limiter (~5/sec)**.
- Track success/failure with atomic counters.
- Per-recipient status rows still update on each send (unchanged).
- A `recover()` guard wraps each worker so one bad send cannot crash the API.
- `N` and the rate are constants (no new settings columns, no migration).

Expected effect: ~480 emails drop from ~20 min to ~4–5 min, bounded so as not to
trip Gmail rate limits or spam heuristics.

### 3. Startup reconciler

On API startup, a background `reconcileInFlightCampaigns(context.Background())`:

- Finds campaigns still `status=sending` (new query `ListSendingCampaigns`).
- Rebuilds the sender request-independently:
  - service-account campaigns via `campaign.ServiceAccountID`,
  - otherwise user-integration campaigns via `campaign.UserID` → user email.
  Both token sources are refreshable from the DB.
- Resumes via `runCampaign`. `ListPendingBulkEmailRecipients` already filters to
  `pending`, so resume only sends what is left.
- If a sender cannot be rebuilt (token revoked), log and leave the campaign for
  manual `/retry` rather than spinning.

This requires extracting the token-resolution core out of `getGmailClientForUser`
and `getGmailClientForServiceAccount`; the existing helpers keep their HTTP-error
wrappers and call the extracted core.

### 4. Live progress

- The `runCampaign` goroutine flushes progress to the campaign row every ~2s (and on
  completion) by recomputing `success_count`/`failure_count` from the recipient status
  rows (new query `CountBulkEmailRecipientsByStatus`). This is authoritative, avoids
  concurrent-counter contention, and makes resume correct (counts reflect actual
  `sent` rows, not a reset).
- `GET /api/bulk-email/campaigns/{id}` response is unchanged.

### 5. Frontend

- `BulkEmailDialog` create flow stops awaiting the full send. On `202`, it hands the
  returned campaign ID to `BulkEmailStatusDialog`.
- `BulkEmailStatusDialog` polls `getBulkEmailCampaign(id)` via TanStack Query
  `refetchInterval: 2000`, renders a progress bar `(success+failure)/total` with a
  sent/failed/pending breakdown, and stops polling once
  `status ∈ {completed, partial, failed}`.
- Failures reuse the existing `/retry` button.

## Error handling

- Goroutine: `context.Background()` + ~30 min timeout + per-worker `recover()`.
- Per-recipient errors recorded as today (`status=failed` + message); the batch
  continues.
- Terminal status semantics unchanged: `completed` (0 failures) / `partial` (some).
- Reconciler logs and defers to manual retry when a sender cannot be rebuilt.

## Testing (TDD — tests written first)

- **Worker pool:** all recipients sent, counts correct, concurrency capped at N,
  failures do not abort the batch.
- **Handler:** returns `202` quickly without waiting for sends (slow fake Gmail
  client → assert fast return + campaign/recipient rows created).
- **Reconciler:** campaign in `sending` with pending recipients → resumes to
  completion; no pending → marked terminal.
- **Dedupe:** duplicate emails in the request collapse to one recipient.
- **Progress flush:** counts derived from recipient status rows match actual sends.

## Affected code

- `internal/api/bulk_email_handlers.go` — async handler, dedupe, extracted client
  resolvers.
- `internal/api/bulk_email_sender.go` — worker pool, rate limiter, progress flush,
  `runCampaign`.
- `internal/api/server.go` / serve startup — reconciler invocation.
- `db/queries/bulk_email.sql` — `ListSendingCampaigns`, `CountBulkEmailRecipientsByStatus`
  (+ `make sqlc`).
- `web/src/components/bulk-email/BulkEmailDialog.tsx`,
  `web/src/components/bulk-email/BulkEmailStatusDialog.tsx` — polling + progress bar.
