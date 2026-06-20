# Async Bulk Email Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Make bulk-email sending asynchronous (non-blocking 202 + background goroutine), concurrent (bounded worker pool + rate limiter), resilient to pod restarts (startup + periodic reconciler with atomic stale-claim), and observable (live progress bar via polling), plus a server-side dedupe safety net.

**Architecture:** `POST /campaigns` dedupes recipients, creates the campaign (`status=sending`) + recipient rows, spawns `go runCampaign(context.Background(), ...)`, and returns `202`. `runCampaign` sends via a 4-worker pool gated by a 5/sec token-bucket limiter, flushing progress (counts recomputed from recipient rows; `updated_at` doubles as a heartbeat) every 2s. A reconciler ticks every 2 min, atomically claiming campaigns stuck in `sending` with a stale heartbeat and resuming them. The frontend polls `GET /campaigns/{id}` for a progress bar.

**Tech Stack:** Go 1.25 (`sync`, `sync/atomic`, `golang.org/x/time/rate`), sqlc + pgx/v5, React 19 + TanStack Query v5.

**Design doc:** `docs/plans/2026-06-06-async-bulk-email-design.md`

**Key facts (verified):**
- `Server.queries` is the `db.Querier` interface (`internal/api/server.go:86`) → unit-testable with a mock; `NewServer(nil, slog.Default())` works.
- Existing mock pattern: `mockBulkEmailAccessQuerier` embeds `db.Querier` + `XxxFn` fields (`internal/api/bulk_email_handlers_test.go:19`).
- `*google.GmailClient.SendMessage(ctx, raw string) (*google.SentMessage, error)` (`internal/google/gmail.go:284`).
- `golang.org/x/time v0.14.0` already in `go.mod`; `GetUserByID` exists (`db/queries/users.sql:61`).
- Reconciler wiring point: `Server.StartBackgroundJobs(ctx)` (`internal/api/server.go:420`).
- `UpdateBulkEmailCampaignCounts` already sets `updated_at = NOW()` (`db/queries/bulk_email_campaigns.sql:20`).

**Run all backend commands from the worktree root:** `/Users/wkrause/development/customer360/.worktrees/async-bulk-email`

---

## Phase A — Sender seam + concurrency

### Task 1: Introduce `emailSender` interface (refactor, stay green)

**Files:**
- Modify: `internal/api/bulk_email_sender.go`
- Modify: `internal/api/bulk_email_handlers.go:445,733` (call sites)

**Step 1: Add the interface and switch the signature.** In `bulk_email_sender.go`, add near the top (after imports):

```go
// emailSender is the subset of *google.GmailClient used to send one message.
// Tests inject a fake.
type emailSender interface {
	SendMessage(ctx context.Context, raw string) (*google.SentMessage, error)
}
```

Change `func (s *Server) sendCampaignEmails(ctx context.Context, campaign db.BulkEmailCampaign, gmailClient *google.GmailClient, senderEmail string) (int, int)` to take `sender emailSender` instead of `gmailClient *google.GmailClient`, and replace the `gmailClient.SendMessage(...)` call with `sender.SendMessage(...)`.

**Step 2: Update call sites.** At `bulk_email_handlers.go:445` and `:733`, the existing `gmailClient` variable (a `*google.GmailClient`) already satisfies `emailSender`; no change needed beyond confirming it compiles.

**Step 3: Build + existing tests.**
Run: `go build ./... && go test ./internal/api/ -run BulkEmail -count=1`
Expected: PASS (pure refactor).

**Step 4: Commit.**
```bash
git add internal/api/bulk_email_sender.go
git commit -m "refactor(bulk-email): introduce emailSender interface seam"
```

---

### Task 2: Concurrent send with worker pool + rate limiter (TDD)

**Files:**
- Modify: `internal/api/bulk_email_sender.go`
- Test: `internal/api/bulk_email_sender_test.go` (create)

**Step 1: Write the failing test.** Create `internal/api/bulk_email_sender_test.go`:

```go
package api

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/google"
)

// fakeSender records calls and can simulate latency/failures.
type fakeSender struct {
	mu       sync.Mutex
	calls    int
	inflight int32
	maxSeen  int32
	failOn   map[string]bool // raw substring -> fail (unused here; see failEmails)
	delay    time.Duration
}

func (f *fakeSender) SendMessage(ctx context.Context, raw string) (*google.SentMessage, error) {
	n := atomic.AddInt32(&f.inflight, 1)
	for {
		old := atomic.LoadInt32(&f.maxSeen)
		if n <= old || atomic.CompareAndSwapInt32(&f.maxSeen, old, n) {
			break
		}
	}
	if f.delay > 0 {
		time.Sleep(f.delay)
	}
	atomic.AddInt32(&f.inflight, -1)
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	return &google.SentMessage{ID: "msg"}, nil
}

// senderTestQuerier returns pending recipients and swallows status writes.
type senderTestQuerier struct {
	db.Querier
	pending []db.ListPendingBulkEmailRecipientsRow
	mu      sync.Mutex
	updates int
}

func (q *senderTestQuerier) ListPendingBulkEmailRecipients(ctx context.Context, id pgtype.UUID) ([]db.ListPendingBulkEmailRecipientsRow, error) {
	return q.pending, nil
}
func (q *senderTestQuerier) UpdateBulkEmailRecipientStatus(ctx context.Context, arg db.UpdateBulkEmailRecipientStatusParams) error {
	q.mu.Lock()
	q.updates++
	q.mu.Unlock()
	return nil
}

func mkPending(n int) []db.ListPendingBulkEmailRecipientsRow {
	out := make([]db.ListPendingBulkEmailRecipientsRow, n)
	for i := range out {
		out[i].ID = pgtype.UUID{Bytes: [16]byte{byte(i)}, Valid: true}
		out[i].EmailAddress = "user@example.com"
	}
	return out
}

func TestSendCampaignEmails_SendsAllConcurrently(t *testing.T) {
	q := &senderTestQuerier{pending: mkPending(20)}
	s := &Server{queries: q, logger: slog.Default()}
	sender := &fakeSender{delay: 20 * time.Millisecond}

	success, failure := s.sendCampaignEmails(context.Background(), db.BulkEmailCampaign{}, sender, "from@solo.io")

	if success != 20 || failure != 0 {
		t.Fatalf("got success=%d failure=%d, want 20/0", success, failure)
	}
	if sender.calls != 20 {
		t.Fatalf("sender.calls = %d, want 20", sender.calls)
	}
	if sender.maxSeen < 2 {
		t.Fatalf("expected concurrent sends (maxSeen>=2), got %d", sender.maxSeen)
	}
	if int(sender.maxSeen) > bulkEmailWorkers {
		t.Fatalf("concurrency %d exceeded cap %d", sender.maxSeen, bulkEmailWorkers)
	}
}
```

**Step 2: Run it — verify it fails.**
Run: `go test ./internal/api/ -run TestSendCampaignEmails_SendsAllConcurrently -count=1`
Expected: FAIL (serial impl → `maxSeen` == 1, and `bulkEmailWorkers` undefined → compile error first).

**Step 3: Implement the worker pool.** In `bulk_email_sender.go`, add imports `"sync"`, `"sync/atomic"`, `"golang.org/x/time/rate"`. Add constants:

```go
const (
	bulkEmailWorkers   = 4
	bulkEmailRateLimit = 5 // sends per second
)
```

Extract the per-recipient body of the current loop into `sendOne` (returns `true` on success) and rewrite `sendCampaignEmails` to dispatch across workers:

```go
func (s *Server) sendCampaignEmails(ctx context.Context, campaign db.BulkEmailCampaign, sender emailSender, senderEmail string) (int, int) {
	recipients, err := s.queries.ListPendingBulkEmailRecipients(ctx, campaign.ID)
	if err != nil {
		s.logger.Error("failed to list pending recipients", "campaign_id", uuidToString(campaign.ID), "error", err)
		return 0, 0
	}
	if len(recipients) == 0 {
		s.logger.Info("no pending recipients for campaign", "campaign_id", uuidToString(campaign.ID))
		return 0, 0
	}

	companyNames := s.prefetchCompanyNames(ctx, recipients)
	limiter := rate.NewLimiter(rate.Limit(bulkEmailRateLimit), bulkEmailRateLimit)

	var success, failure atomic.Int64
	jobs := make(chan db.ListPendingBulkEmailRecipientsRow)
	var wg sync.WaitGroup
	for i := 0; i < bulkEmailWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := range jobs {
				if err := limiter.Wait(ctx); err != nil {
					return // ctx cancelled
				}
				s.sendOneRecipient(ctx, campaign, sender, senderEmail, r, companyNames, &success, &failure)
			}
		}()
	}
	for _, r := range recipients {
		select {
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return int(success.Load()), int(failure.Load())
		case jobs <- r:
		}
	}
	close(jobs)
	wg.Wait()
	return int(success.Load()), int(failure.Load())
}

// sendOneRecipient builds, sends, and records one email. A recover guard ensures
// a panic in one send cannot crash the API process.
func (s *Server) sendOneRecipient(ctx context.Context, campaign db.BulkEmailCampaign, sender emailSender, senderEmail string, recipient db.ListPendingBulkEmailRecipientsRow, companyNames map[string]string, success, failure *atomic.Int64) {
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("bulk email send panic", "recipient_id", uuidToString(recipient.ID), "panic", r)
			failure.Add(1)
		}
	}()

	fields := resolveRecipientFields(recipient, companyNames)
	subject := renderTemplate(campaign.SubjectTemplate, fields)
	htmlBody := renderTemplate(campaign.BodyTemplate, fields)
	plainBody := stripHTMLTags(htmlBody)

	raw, err := buildRawEmail(senderEmail, recipient.EmailAddress, subject, plainBody, htmlBody)
	if err != nil {
		s.logger.Error("failed to build raw email", "recipient_id", uuidToString(recipient.ID), "error", err)
		s.recordSendFailure(ctx, recipient.ID, fmt.Sprintf("MIME construction: %v", err))
		failure.Add(1)
		return
	}
	sent, err := sender.SendMessage(ctx, raw)
	if err != nil {
		s.logger.Error("failed to send email", "recipient_id", uuidToString(recipient.ID), "email", recipient.EmailAddress, "error", err)
		s.recordSendFailure(ctx, recipient.ID, s.formatGmailSendError(err))
		failure.Add(1)
		return
	}
	now := time.Now()
	if err := s.queries.UpdateBulkEmailRecipientStatus(ctx, db.UpdateBulkEmailRecipientStatusParams{
		ID: recipient.ID, Status: "sent", ErrorMessage: pgtype.Text{},
		GmailMessageID: pgtype.Text{String: sent.ID, Valid: true},
		SentAt:         pgtype.Timestamptz{Time: now, Valid: true},
	}); err != nil {
		s.logger.Error("failed to record send success", "recipient_id", uuidToString(recipient.ID), "error", err)
	}
	s.logger.Info("email sent successfully", "recipient_id", uuidToString(recipient.ID), "email", recipient.EmailAddress, "gmail_message_id", sent.ID)
	success.Add(1)
}
```

**Step 4: Run the test — verify it passes.**
Run: `go test ./internal/api/ -run TestSendCampaignEmails -count=1 -race`
Expected: PASS, no race.

**Step 5: Commit.**
```bash
git add internal/api/bulk_email_sender.go internal/api/bulk_email_sender_test.go
git commit -m "feat(bulk-email): concurrent send via worker pool + rate limiter"
```

---

### Task 3: Recipient dedupe in the create handler (TDD)

**Files:**
- Modify: `internal/api/bulk_email_handlers.go` (helper + call in `handleCreateBulkEmailCampaign`)
- Test: `internal/api/bulk_email_sender_test.go` (add)

**Step 1: Write the failing test.**

```go
func TestDedupeRecipients(t *testing.T) {
	in := []BulkEmailRecipientInput{
		{Email: "A@x.com"}, {Email: "a@x.com"}, {Email: " a@x.com "},
		{Email: "b@x.com"}, {Email: ""},
	}
	out := dedupeRecipients(in)
	if len(out) != 2 {
		t.Fatalf("got %d unique, want 2: %+v", len(out), out)
	}
}
```

**Step 2: Run — verify fail.** `go test ./internal/api/ -run TestDedupeRecipients -count=1` → FAIL (undefined `dedupeRecipients`).

**Step 3: Implement** in `bulk_email_handlers.go`:

```go
// dedupeRecipients collapses recipients by case-insensitive, trimmed email,
// dropping blanks. Server-side safety net against double-sends.
func dedupeRecipients(in []BulkEmailRecipientInput) []BulkEmailRecipientInput {
	seen := make(map[string]bool, len(in))
	out := make([]BulkEmailRecipientInput, 0, len(in))
	for _, ri := range in {
		key := strings.ToLower(strings.TrimSpace(ri.Email))
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, ri)
	}
	return out
}
```

Call it in `handleCreateBulkEmailCampaign` immediately after the `len(req.Recipients) == 0` check (line ~347), **before** the quota check so quota reflects unique sends:
```go
req.Recipients = dedupeRecipients(req.Recipients)
```

**Step 4: Run — pass.** `go test ./internal/api/ -run TestDedupeRecipients -count=1` → PASS.

**Step 5: Commit.**
```bash
git add internal/api/bulk_email_handlers.go internal/api/bulk_email_sender_test.go
git commit -m "feat(bulk-email): dedupe recipients by email before send"
```

---

## Phase B — Queries

### Task 4: Add progress + reconciler queries, regenerate sqlc

**Files:**
- Modify: `db/queries/bulk_email_recipients.sql`, `db/queries/bulk_email_campaigns.sql`
- Generated: `internal/db/*` via `make sqlc` (DO NOT hand-edit)

**Step 1: Add queries.** Append to `bulk_email_recipients.sql`:
```sql
-- name: CountBulkEmailRecipientStatuses :one
SELECT
    COUNT(*) FILTER (WHERE status = 'sent')    AS sent,
    COUNT(*) FILTER (WHERE status = 'failed')  AS failed,
    COUNT(*) FILTER (WHERE status = 'pending') AS pending
FROM bulk_email_recipients
WHERE campaign_id = $1;
```
Append to `bulk_email_campaigns.sql`:
```sql
-- name: ListStaleSendingCampaigns :many
SELECT * FROM bulk_email_campaigns
WHERE status = 'sending' AND updated_at < $1
ORDER BY created_at;

-- name: ClaimStaleSendingCampaign :one
-- Atomically claim a stale 'sending' campaign by bumping its heartbeat.
-- Only one replica's UPDATE will match; others get no row.
UPDATE bulk_email_campaigns
SET updated_at = NOW()
WHERE id = $1 AND status = 'sending' AND updated_at < $2
RETURNING *;
```

**Step 2: Regenerate + build.**
Run: `make sqlc && go build ./...`
Expected: new methods `CountBulkEmailRecipientStatuses`, `ListStaleSendingCampaigns`, `ClaimStaleSendingCampaign` on `db.Querier`; build OK. Note the generated row type for the count (likely `CountBulkEmailRecipientStatusesRow` with `Sent/Failed/Pending int64`).

**Step 3: Commit.**
```bash
git add db/queries/bulk_email_recipients.sql db/queries/bulk_email_campaigns.sql internal/db/
git commit -m "feat(bulk-email): add progress-count and stale-campaign queries"
```

---

## Phase C — runCampaign + progress flush

### Task 5: `runCampaign` with periodic flush/heartbeat + finalize (TDD)

**Files:**
- Modify: `internal/api/bulk_email_sender.go`
- Test: `internal/api/bulk_email_sender_test.go`

**Step 1: Write failing test.** Extend `senderTestQuerier` with count + count-update capture, then:

```go
func (q *senderTestQuerier) CountBulkEmailRecipientStatuses(ctx context.Context, id pgtype.UUID) (db.CountBulkEmailRecipientStatusesRow, error) {
	q.mu.Lock(); defer q.mu.Unlock()
	return db.CountBulkEmailRecipientStatusesRow{Sent: int64(q.updates)}, nil
}
func (q *senderTestQuerier) UpdateBulkEmailCampaignCounts(ctx context.Context, arg db.UpdateBulkEmailCampaignCountsParams) error {
	q.mu.Lock(); defer q.mu.Unlock()
	q.lastStatus = arg.Status
	q.lastSuccess = arg.SuccessCount
	return nil
}
func (q *senderTestQuerier) IncrementBulkEmailDailySendCount(ctx context.Context, n int32) error { return nil }

func TestRunCampaign_FinalizesCompleted(t *testing.T) {
	q := &senderTestQuerier{pending: mkPending(5)}
	s := &Server{queries: q, logger: slog.Default()}
	s.runCampaign(context.Background(), db.BulkEmailCampaign{}, &fakeSender{}, "from@solo.io")
	if q.lastStatus != "completed" {
		t.Fatalf("final status = %q, want completed", q.lastStatus)
	}
	if q.lastSuccess != 5 {
		t.Fatalf("final success = %d, want 5", q.lastSuccess)
	}
}
```
(Add `lastStatus string`, `lastSuccess int32` fields to `senderTestQuerier`.)

**Step 2: Run — fail** (`runCampaign` undefined).

**Step 3: Implement** in `bulk_email_sender.go`:

```go
const bulkEmailFlushInterval = 2 * time.Second

// runCampaign sends a campaign's pending recipients to completion, flushing
// progress to the campaign row (which also serves as a liveness heartbeat),
// then writes the terminal status. Safe to call from a background goroutine.
func (s *Server) runCampaign(ctx context.Context, campaign db.BulkEmailCampaign, sender emailSender, senderEmail string) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()

	stop := make(chan struct{})
	go func() {
		t := time.NewTicker(bulkEmailFlushInterval)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				s.flushCampaignProgress(ctx, campaign.ID, "sending")
			}
		}
	}()

	success, failure := s.sendCampaignEmails(ctx, campaign, sender, senderEmail)
	close(stop)

	status := "completed"
	if failure > 0 {
		status = "partial"
	}
	s.flushCampaignProgress(ctx, campaign.ID, status)
	if success > 0 {
		if err := s.queries.IncrementBulkEmailDailySendCount(ctx, int32(success)); err != nil {
			s.logger.Error("failed to increment daily send count", "error", err)
		}
	}
	s.logger.Info("bulk email campaign finished", "campaign_id", uuidToString(campaign.ID), "success", success, "failure", failure, "status", status)
}

// flushCampaignProgress recomputes counts from recipient rows and writes them to
// the campaign (updated_at = NOW() is the heartbeat). Authoritative + resume-safe.
func (s *Server) flushCampaignProgress(ctx context.Context, campaignID pgtype.UUID, status string) {
	counts, err := s.queries.CountBulkEmailRecipientStatuses(ctx, campaignID)
	if err != nil {
		s.logger.Error("failed to count recipient statuses", "campaign_id", uuidToString(campaignID), "error", err)
		return
	}
	if err := s.queries.UpdateBulkEmailCampaignCounts(ctx, db.UpdateBulkEmailCampaignCountsParams{
		ID: campaignID, SuccessCount: int32(counts.Sent), FailureCount: int32(counts.Failed), Status: status,
	}); err != nil {
		s.logger.Error("failed to flush campaign progress", "campaign_id", uuidToString(campaignID), "error", err)
	}
}
```

**Step 4: Run — pass.** `go test ./internal/api/ -run TestRunCampaign -count=1 -race` → PASS.

**Step 5: Commit.**
```bash
git add internal/api/bulk_email_sender.go internal/api/bulk_email_sender_test.go
git commit -m "feat(bulk-email): runCampaign with progress flush + heartbeat"
```

---

## Phase D — Async handler

### Task 6: Return 202 + spawn background send

**Files:**
- Modify: `internal/api/bulk_email_handlers.go` (`handleCreateBulkEmailCampaign`, ~lines 444-466 and the response/audit block ~468-500)
- Modify: `internal/api/bulk_email_handlers_test.go` (adjust any create-flow assertions)

**Step 1: Replace synchronous send.** Remove the synchronous call + `UpdateBulkEmailCampaignCounts` + `IncrementBulkEmailDailySendCount` block at lines ~444-466. In its place:
```go
// Kick off sending in the background (detached from the request context so a
// client disconnect or proxy timeout cannot abort the campaign).
go s.runCampaign(context.Background(), campaign, gmailClient, senderEmail)
```
Keep the audit log but base it on `len(req.Recipients)` (queued totals), dropping `successCount`/`failureCount` (unknown now) — e.g. set `auditDetails["status"] = "queued"`.

**Step 2: Return 202.** Change the final success response to `http.StatusAccepted`, returning the campaign (status `sending`, counts 0). Mirror the existing response builder (`BulkEmailCampaignResponse`) already used at the end of the handler — only the status code changes from `201`/`200` to `202`.

**Step 3: Fix existing tests.** Run `go test ./internal/api/ -run BulkEmail -count=1`. If a create-flow test asserts a final success count or 201, update it to assert 202 + `status: "sending"` and that the campaign/recipient rows were created. (Sends now happen in a goroutine and are covered by Task 2/5 unit tests.)

**Step 4: Build + tests.**
Run: `go build ./... && go test ./internal/api/ -run BulkEmail -count=1`
Expected: PASS.

**Step 5: Commit.**
```bash
git add internal/api/bulk_email_handlers.go internal/api/bulk_email_handlers_test.go
git commit -m "feat(bulk-email): send async, return 202 Accepted"
```

---

## Phase E — Client resolvers + reconciler

### Task 7: Extract request-independent Gmail client resolvers

**Files:**
- Modify: `internal/api/bulk_email_handlers.go` (`getGmailClientForUser:206`, `getGmailClientForServiceAccount:250`)

**Step 1: Extract cores.** Add `resolveUserGmailClient(ctx, userEmail string) (*google.GmailClient, error)` and `resolveServiceAccountGmailClient(ctx, serviceAccountID, userID pgtype.UUID) (*google.GmailClient, string, error)` containing the existing DB-lookup + token-refresh logic (returning wrapped errors instead of writing HTTP responses).

**Step 2: Rewrite HTTP wrappers** to call the resolver and translate errors to the existing HTTP responses (preserve the user-facing messages: "Google account not connected…", "Service account token expired…", etc. — switch on the wrapped error).

**Step 3: Build + tests.**
Run: `go build ./... && go test ./internal/api/ -run BulkEmail -count=1`
Expected: PASS (behavior preserved). Update message assertions only if a test breaks.

**Step 4: Commit.**
```bash
git add internal/api/bulk_email_handlers.go
git commit -m "refactor(bulk-email): extract request-independent gmail resolvers"
```

---

### Task 8: Reconciler with atomic stale-claim + ticker (TDD)

**Files:**
- Create: `internal/api/bulk_email_reconciler.go`
- Modify: `internal/api/server.go:421` (`StartBackgroundJobs`)
- Test: `internal/api/bulk_email_reconciler_test.go`

**Step 1: Write failing test** (claim-race: only campaigns the claim returns get resumed; sender-rebuild failure is skipped, not fatal):

```go
package api

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/solo-io/customer360/internal/db"
)

type reconcilerQuerier struct {
	db.Querier
	stale   []db.BulkEmailCampaign
	claimOK map[[16]byte]bool // which IDs the claim "wins"
	claimed [][16]byte
	pending []db.ListPendingBulkEmailRecipientsRow
}

func (q *reconcilerQuerier) ListStaleSendingCampaigns(ctx context.Context, t pgtype.Timestamptz) ([]db.BulkEmailCampaign, error) {
	return q.stale, nil
}
func (q *reconcilerQuerier) ClaimStaleSendingCampaign(ctx context.Context, arg db.ClaimStaleSendingCampaignParams) (db.BulkEmailCampaign, error) {
	if q.claimOK[arg.ID.Bytes] {
		q.claimed = append(q.claimed, arg.ID.Bytes)
		for _, c := range q.stale {
			if c.ID.Bytes == arg.ID.Bytes {
				return c, nil
			}
		}
	}
	return db.BulkEmailCampaign{}, pgx.ErrNoRows // import jackc/pgx/v5 -> pgx.ErrNoRows
}
func (q *reconcilerQuerier) ListPendingBulkEmailRecipients(ctx context.Context, id pgtype.UUID) ([]db.ListPendingBulkEmailRecipientsRow, error) {
	return q.pending, nil
}

func TestReconcile_OnlyResumesClaimed(t *testing.T) {
	idA := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	idB := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	q := &reconcilerQuerier{
		stale:   []db.BulkEmailCampaign{{ID: idA}, {ID: idB}},
		claimOK: map[[16]byte]bool{idA.Bytes: true}, // lose B's race
	}
	s := &Server{queries: q, logger: slog.Default()}
	// rebuildCampaignSender will fail (no integration) -> resume skipped after claim;
	// we only assert that the claim was attempted for both and won for A.
	s.reconcileBulkEmailCampaigns(context.Background())
	if len(q.claimed) != 1 || q.claimed[0] != idA.Bytes {
		t.Fatalf("claimed = %v, want [A only]", q.claimed)
	}
}
```

**Step 2: Run — fail** (functions undefined).

**Step 3: Implement** `internal/api/bulk_email_reconciler.go`:

```go
package api

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/solo-io/customer360/internal/db"
)

const bulkEmailStaleAfter = 2 * time.Minute

// StartBulkEmailReconciler resumes campaigns orphaned by a crash/restart. It runs
// once at startup and then on a ticker. Safe across replicas: ClaimStaleSendingCampaign
// is an atomic guard so only one replica resumes a given campaign.
func (s *Server) StartBulkEmailReconciler(ctx context.Context) {
	s.reconcileBulkEmailCampaigns(ctx)
	t := time.NewTicker(bulkEmailStaleAfter)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.reconcileBulkEmailCampaigns(ctx)
		}
	}
}

func (s *Server) reconcileBulkEmailCampaigns(ctx context.Context) {
	threshold := pgtype.Timestamptz{Time: time.Now().Add(-bulkEmailStaleAfter), Valid: true}
	stale, err := s.queries.ListStaleSendingCampaigns(ctx, threshold)
	if err != nil {
		s.logger.Error("reconcile: list stale campaigns failed", "error", err)
		return
	}
	for _, c := range stale {
		claimed, err := s.queries.ClaimStaleSendingCampaign(ctx, db.ClaimStaleSendingCampaignParams{ID: c.ID, UpdatedAt: threshold})
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				s.logger.Error("reconcile: claim failed", "campaign_id", uuidToString(c.ID), "error", err)
			}
			continue // lost the race or no longer stale
		}
		sender, senderEmail, err := s.rebuildCampaignSender(ctx, claimed)
		if err != nil {
			s.logger.Warn("reconcile: cannot rebuild sender, leaving for manual retry", "campaign_id", uuidToString(claimed.ID), "error", err)
			continue
		}
		s.logger.Info("reconcile: resuming campaign", "campaign_id", uuidToString(claimed.ID))
		go s.runCampaign(context.Background(), claimed, sender, senderEmail)
	}
}

func (s *Server) rebuildCampaignSender(ctx context.Context, campaign db.BulkEmailCampaign) (emailSender, string, error) {
	if campaign.ServiceAccountID.Valid {
		return s.resolveServiceAccountGmailClient(ctx, campaign.ServiceAccountID, campaign.UserID)
	}
	user, err := s.queries.GetUserByID(ctx, campaign.UserID)
	if err != nil {
		return nil, "", err
	}
	client, err := s.resolveUserGmailClient(ctx, user.Email)
	return client, user.Email, err
}
```
(Confirm the generated param struct field name for `$2` — likely `UpdatedAt`; adjust if sqlc names it differently, e.g. `Column2`.)

Wire it in `server.go` `StartBackgroundJobs` (after the token refresher, ~line 426):
```go
// Resume any bulk-email campaigns orphaned by a restart/crash.
go s.StartBulkEmailReconciler(ctx)
```

**Step 4: Run — pass + build.**
Run: `go test ./internal/api/ -run 'TestReconcile' -count=1 -race && go build ./...`
Expected: PASS, build OK.

**Step 5: Commit.**
```bash
git add internal/api/bulk_email_reconciler.go internal/api/bulk_email_reconciler_test.go internal/api/server.go
git commit -m "feat(bulk-email): startup+periodic reconciler with atomic stale-claim"
```

---

## Phase F — Frontend (progress polling)

> Read the actual files first; props/state below are representative. Run all `npm` commands from `web/`.

### Task 9: API client/types tolerate 202 + campaign id

**Files:**
- Modify: `web/src/api/client.ts:1836` (`createBulkEmailCampaign`), `web/src/api/types.ts`

**Step 1:** Confirm `fetchJson` treats `202` as success (most do via `res.ok`). Ensure `createBulkEmailCampaign` returns the campaign with `id` + `status`. Confirm `BulkEmailCampaignDetail`/`BulkEmailCampaign` types include `id`, `status`, `totalRecipients`, `successCount`, `failureCount`.

**Step 2:** Typecheck. Run: `npm run build` (or `tsc -b`). Expected: OK.

**Step 3: Commit.**
```bash
git add web/src/api/client.ts web/src/api/types.ts
git commit -m "feat(bulk-email): client returns campaign id for polling"
```

### Task 10: Poll for progress + progress bar

**Files:**
- Modify: `web/src/components/bulk-email/BulkEmailDialog.tsx`, `web/src/components/bulk-email/BulkEmailStatusDialog.tsx`

**Step 1:** In `BulkEmailDialog`, on the create mutation `onSuccess(campaign)`, stop showing a terminal result; hand `campaign.id` to `BulkEmailStatusDialog` (open it / set `activeCampaignId`).

**Step 2:** In `BulkEmailStatusDialog`, poll:
```tsx
const { data: campaign } = useQuery({
  queryKey: ["bulkEmailCampaign", id],
  queryFn: () => api.getBulkEmailCampaign(id),
  enabled: !!id,
  refetchInterval: (q) => {
    const s = q.state.data?.status;
    return s && ["completed", "partial", "failed"].includes(s) ? false : 2000;
  },
});
const total = campaign?.totalRecipients ?? 0;
const done = (campaign?.successCount ?? 0) + (campaign?.failureCount ?? 0);
const pct = total ? Math.round((done / total) * 100) : 0;
```
Render a progress bar (`done/total`, `pct%`) with sent/failed/pending breakdown; keep the existing Retry button for failures (`api.retryBulkEmailCampaign`).

**Step 3:** Manual verify (see Task 11). **Step 4: Commit.**
```bash
git add web/src/components/bulk-email/BulkEmailDialog.tsx web/src/components/bulk-email/BulkEmailStatusDialog.tsx
git commit -m "feat(bulk-email): live progress polling + progress bar"
```

---

## Phase G — Verify

### Task 11: Full verification

**Backend:**
Run: `go build ./... && go vet ./internal/api/... && go test ./internal/api/ -count=1 -race`
Expected: build OK, vet clean, tests PASS. (If integration tests need a DB: `make db-up && make migrate-up` first.)

**Lint** (matches CI; see `.golangci.yml` with goimports `local-prefixes: github.com/solo-io/customer360`):
Run: `golangci-lint run ./internal/api/... 2>&1 | tail` (or `gofmt -l` + `goimports -local github.com/solo-io/customer360 -l internal/api`). Expected: no issues.

**Frontend:**
Run: `cd web && npm run build`
Expected: typecheck + build OK.

**Manual smoke (per CLAUDE.md — test UI in browser):**
1. `make db-up && make migrate-up`, run `./bin/api serve`, `cd web && npm run dev`.
2. Trigger a bulk email to a few seeded contacts (use a service account or a connected Google account, or a fake/sandbox if available — avoid sending real mail).
3. Confirm: dialog returns immediately, progress bar advances, counts match, terminal status reached, duplicates collapsed.
4. Restart the API mid-send; confirm the reconciler resumes remaining `pending` recipients within ~2-4 min.

If real Gmail can't be exercised safely, say so explicitly and rely on unit tests for the send path.

---

## Execution notes
- DRY/YAGNI/TDD; commit after each green task.
- Never hand-edit `internal/db/` — only via `make sqlc`.
- No auto-commit beyond the per-task commits above; do **not** push or open a PR without explicit approval.
- After all tasks: use superpowers:finishing-a-development-branch to decide merge/PR.
```
