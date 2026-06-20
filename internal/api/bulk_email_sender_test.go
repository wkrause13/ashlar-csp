package api

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	db "github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/google"
)

func TestRenderTemplate(t *testing.T) {
	tests := []struct {
		name     string
		tmpl     string
		fields   MergeFields
		expected string
	}{
		{
			name: "all fields",
			tmpl: "Hello {{first_name}} {{last_name}} at {{company_name}}",
			fields: MergeFields{
				FirstName:   "Jane",
				LastName:    "Doe",
				CompanyName: "Acme Inc",
			},
			expected: "Hello Jane Doe at Acme Inc",
		},
		{
			name:     "empty fields resolve to empty string",
			tmpl:     "Hello {{first_name}}, welcome to {{company_name}}",
			fields:   MergeFields{},
			expected: "Hello , welcome to ",
		},
		{
			name:     "no placeholders",
			tmpl:     "Hello everyone!",
			fields:   MergeFields{FirstName: "Jane"},
			expected: "Hello everyone!",
		},
		{
			name: "full name",
			tmpl: "Dear {{full_name}}",
			fields: MergeFields{
				FullName: "Jane Doe",
			},
			expected: "Dear Jane Doe",
		},
		{
			name: "email and title",
			tmpl: "{{email}} - {{title}}",
			fields: MergeFields{
				Email: "jane@example.com",
				Title: "VP Engineering",
			},
			expected: "jane@example.com - VP Engineering",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := renderTemplate(tt.tmpl, tt.fields)
			if result != tt.expected {
				t.Errorf("renderTemplate() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestStripHTMLTags(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "removes bold tags",
			input:    "<p>Hello <strong>world</strong></p>",
			expected: "Hello world",
		},
		{
			name:     "removes link tags",
			input:    `<p><a href="https://example.com">click here</a></p>`,
			expected: "click here",
		},
		{
			name:     "plain text unchanged",
			input:    "Simple text",
			expected: "Simple text",
		},
		{
			name:     "collapses multiple newlines",
			input:    "<p>Hello</p>\n\n\n\n<p>World</p>",
			expected: "Hello\n\nWorld",
		},
		{
			name:     "trims whitespace",
			input:    "  <p>Hello</p>  ",
			expected: "Hello",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := stripHTMLTags(tt.input)
			if result != tt.expected {
				t.Errorf("stripHTMLTags() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestBuildRawEmail(t *testing.T) {
	raw, err := buildRawEmail("sender@example.com", "recipient@example.com", "Test Subject", "Hello plain", "<p>Hello html</p>")
	if err != nil {
		t.Fatalf("buildRawEmail() error = %v", err)
	}
	if raw == "" {
		t.Error("buildRawEmail() returned empty string")
	}
	// The result should be base64url encoded (no + or / characters)
	if strings.ContainsAny(raw, "+/") {
		t.Error("buildRawEmail() should use base64url encoding (no + or /)")
	}
}

// fakeSender records calls and tracks max concurrency seen.
type fakeSender struct {
	mu       sync.Mutex
	calls    int
	inflight int32
	maxSeen  int32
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

// senderTestQuerier tracks per-recipient statuses faithfully (pending →
// sending → sent/failed) so counts, claims, and finalization mirror the
// real queries.
type senderTestQuerier struct {
	db.Querier
	mu        sync.Mutex
	rows      []db.ListPendingBulkEmailRecipientsRow
	statuses  map[[16]byte]string // recipient id -> current status
	listStale bool                // simulate a stale pending-list read (claim-race window)

	campaignStatus string // starts "sending"
	lastSuccess    int32
	lastFailure    int32
	flushes        int // full progress flushes (UpdateBulkEmailCampaignCounts)
	touches        int // heartbeat-only bumps (TouchBulkEmailCampaign)
	finalized      bool

	refunded       int
	refundCalled   bool
	refundAttempts int
	refundFailures int // first N refund calls return an error
}

func newSenderTestQuerier(n int) *senderTestQuerier {
	q := &senderTestQuerier{rows: mkPending(n), statuses: make(map[[16]byte]string), campaignStatus: "sending"}
	for _, r := range q.rows {
		q.statuses[r.ID.Bytes] = "pending"
	}
	return q
}

func (q *senderTestQuerier) ListPendingBulkEmailRecipients(ctx context.Context, id pgtype.UUID) ([]db.ListPendingBulkEmailRecipientsRow, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.listStale {
		return q.rows, nil
	}
	out := make([]db.ListPendingBulkEmailRecipientsRow, 0, len(q.rows))
	for _, r := range q.rows {
		if q.statuses[r.ID.Bytes] == "pending" {
			out = append(out, r)
		}
	}
	return out, nil
}
func (q *senderTestQuerier) ClaimBulkEmailRecipient(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.statuses[id.Bytes] == "pending" {
		q.statuses[id.Bytes] = "sending"
		return id, nil
	}
	return pgtype.UUID{}, pgx.ErrNoRows
}
func (q *senderTestQuerier) UpdateBulkEmailRecipientStatus(ctx context.Context, arg db.UpdateBulkEmailRecipientStatusParams) error {
	q.mu.Lock()
	q.statuses[arg.ID.Bytes] = arg.Status
	q.mu.Unlock()
	return nil
}
func (q *senderTestQuerier) CountBulkEmailRecipientStatuses(ctx context.Context, id pgtype.UUID) (db.CountBulkEmailRecipientStatusesRow, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var row db.CountBulkEmailRecipientStatusesRow
	for _, st := range q.statuses {
		switch st {
		case "sent":
			row.Sent++
		case "failed":
			row.Failed++
		case "pending":
			row.Pending++
		case "sending":
			row.Sending++
		}
	}
	return row, nil
}
func (q *senderTestQuerier) UpdateBulkEmailCampaignCounts(ctx context.Context, arg db.UpdateBulkEmailCampaignCountsParams) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.flushes++
	q.campaignStatus = arg.Status
	q.lastSuccess = arg.SuccessCount
	q.lastFailure = arg.FailureCount
	return nil
}
func (q *senderTestQuerier) FinalizeBulkEmailCampaign(ctx context.Context, arg db.FinalizeBulkEmailCampaignParams) (pgtype.UUID, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.campaignStatus != "sending" {
		return pgtype.UUID{}, pgx.ErrNoRows
	}
	q.campaignStatus = arg.Status
	q.lastSuccess = arg.SuccessCount
	q.lastFailure = arg.FailureCount
	q.finalized = true
	return arg.ID, nil
}
func (q *senderTestQuerier) TouchBulkEmailCampaign(ctx context.Context, id pgtype.UUID) error {
	q.mu.Lock()
	q.touches++
	q.mu.Unlock()
	return nil
}
func (q *senderTestQuerier) RefundBulkEmailQuota(ctx context.Context, n int32) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.refundAttempts++
	if q.refundAttempts <= q.refundFailures {
		return fmt.Errorf("simulated refund failure %d", q.refundAttempts)
	}
	q.refunded = int(n)
	q.refundCalled = true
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
	q := newSenderTestQuerier(20)
	s := &Server{queries: q, logger: slog.Default()}
	sender := &fakeSender{delay: 20 * time.Millisecond}

	var successCtr, failureCtr atomic.Int64
	success, failure := s.sendCampaignEmails(context.Background(), db.BulkEmailCampaign{}, sender, "from@solo.io", &successCtr, &failureCtr)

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

func TestRunCampaign_FinalizesCompleted(t *testing.T) {
	q := newSenderTestQuerier(5)
	s := &Server{queries: q, logger: slog.Default()}
	s.runCampaign(context.Background(), db.BulkEmailCampaign{}, &fakeSender{}, "from@solo.io")
	if q.campaignStatus != "completed" {
		t.Fatalf("final status = %q, want completed", q.campaignStatus)
	}
	if q.lastSuccess != 5 {
		t.Fatalf("final success = %d, want 5", q.lastSuccess)
	}
	// The terminal transition must go through the status-guarded finalize so a
	// racing run cannot double-finalize (and double-refund).
	if !q.finalized {
		t.Fatal("expected terminal status to be written via FinalizeBulkEmailCampaign")
	}
	// No failures, so quota should not be refunded.
	if q.refundCalled || q.refunded != 0 {
		t.Fatalf("RefundBulkEmailQuota called=%v refunded=%d, want not called / 0", q.refundCalled, q.refunded)
	}
}

type failingSender struct{}

func (failingSender) SendMessage(ctx context.Context, raw string) (*google.SentMessage, error) {
	return nil, fmt.Errorf("simulated send failure")
}

func TestRunCampaign_FinalizesPartialOnFailures(t *testing.T) {
	q := newSenderTestQuerier(3)
	s := &Server{queries: q, logger: slog.Default()}
	s.runCampaign(context.Background(), db.BulkEmailCampaign{}, failingSender{}, "from@solo.io")
	if q.campaignStatus != "partial" {
		t.Fatalf("final status = %q, want partial", q.campaignStatus)
	}
	if q.lastFailure != 3 {
		t.Fatalf("final failure count = %d, want 3", q.lastFailure)
	}
	if !q.finalized {
		t.Fatal("expected terminal status to be written via FinalizeBulkEmailCampaign")
	}
	// All 3 sends failed, so the reserved quota for them must be refunded.
	if !q.refundCalled || q.refunded != 3 {
		t.Fatalf("RefundBulkEmailQuota called=%v refunded=%d, want called with 3", q.refundCalled, q.refunded)
	}
}

// A campaign whose send budget expires mid-run must stay in 'sending' so the
// reconciler can resume it — never a terminal status that strands recipients
// still 'pending' (the reconciler only claims 'sending' campaigns, and retry
// only resets 'failed' recipients).
func TestRunCampaign_LeavesSendingWhenPendingRemain(t *testing.T) {
	q := newSenderTestQuerier(5)
	s := &Server{queries: q, logger: slog.Default()}

	expired, cancel := context.WithCancel(context.Background())
	cancel() // send budget already exhausted: no recipient gets sent

	s.runCampaign(expired, db.BulkEmailCampaign{}, &fakeSender{}, "from@solo.io")

	if q.campaignStatus != "sending" {
		t.Fatalf("campaign status = %q, want still 'sending' (pending recipients remain)", q.campaignStatus)
	}
	if q.finalized {
		t.Fatal("campaign must not be finalized while recipients are still pending")
	}
	if q.refundCalled {
		t.Fatal("quota must not be refunded while the campaign is still resumable")
	}
}

// A recipient that appears in a (possibly stale) pending list but has already
// been claimed by another run must NOT be sent again: the worker claims each
// recipient atomically (pending → sending) before calling the Gmail API, so
// concurrent runs — e.g. the reconciler resuming a campaign whose original
// goroutine is still alive — cannot double-send.
func TestSendCampaignEmails_SkipsRecipientsClaimedByAnotherRun(t *testing.T) {
	q := newSenderTestQuerier(5)
	q.listStale = true                         // pending list is a stale snapshot
	q.statuses[q.rows[2].ID.Bytes] = "sending" // recipient 2 already claimed elsewhere
	s := &Server{queries: q, logger: slog.Default()}
	sender := &fakeSender{}

	var successCtr, failureCtr atomic.Int64
	success, _ := s.sendCampaignEmails(context.Background(), db.BulkEmailCampaign{}, sender, "from@solo.io", &successCtr, &failureCtr)

	if sender.calls != 4 || success != 4 {
		t.Fatalf("sender.calls=%d success=%d, want 4/4 (claimed recipient must be skipped)", sender.calls, success)
	}
	if st := q.statuses[q.rows[2].ID.Bytes]; st != "sending" {
		t.Fatalf("claimed recipient status = %q, want left as 'sending' (owned by the other run)", st)
	}
}

// While sends are in progress but no recipient has finished since the last
// flush, the heartbeat must use the cheap updated_at touch instead of
// recounting every recipient row each tick.
func TestRunCampaign_HeartbeatTouchesWithoutRecount(t *testing.T) {
	oldInterval := bulkEmailFlushInterval
	bulkEmailFlushInterval = 5 * time.Millisecond
	defer func() { bulkEmailFlushInterval = oldInterval }()

	q := newSenderTestQuerier(2)
	s := &Server{queries: q, logger: slog.Default()}

	// Each send takes ~80ms, so many 5ms ticks fire with no progress change.
	s.runCampaign(context.Background(), db.BulkEmailCampaign{}, &fakeSender{delay: 80 * time.Millisecond}, "from@solo.io")

	if q.touches == 0 {
		t.Fatalf("touches=%d flushes=%d, want heartbeat-only touches between progress flushes", q.touches, q.flushes)
	}
	if q.campaignStatus != "completed" {
		t.Fatalf("final status = %q, want completed", q.campaignStatus)
	}
}

// Quota refunds must be retried on transient failures, not just logged.
func TestRunCampaign_RetriesFailedRefund(t *testing.T) {
	q := newSenderTestQuerier(2)
	q.refundFailures = 2 // first two refund attempts fail
	s := &Server{queries: q, logger: slog.Default()}

	s.runCampaign(context.Background(), db.BulkEmailCampaign{}, failingSender{}, "from@solo.io")

	if !q.refundCalled || q.refunded != 2 {
		t.Fatalf("refund called=%v refunded=%d attempts=%d, want refund retried until success with 2", q.refundCalled, q.refunded, q.refundAttempts)
	}
}

func TestDedupeRecipients(t *testing.T) {
	id1, id2 := "first", "second"
	in := []BulkEmailRecipientInput{
		{Email: "A@x.com", EndUserID: &id1},
		{Email: "a@x.com", EndUserID: &id2},   // dup of #1, must be dropped
		{Email: " a@x.com ", EndUserID: &id2}, // dup (trimmed), dropped
		{Email: "b@x.com"},
		{Email: ""}, // blank, dropped
	}
	out := dedupeRecipients(in)
	if len(out) != 2 {
		t.Fatalf("got %d unique, want 2: %+v", len(out), out)
	}
	if out[0].Email != "A@x.com" || out[1].Email != "b@x.com" {
		t.Fatalf("order/identity wrong: %+v", out)
	}
	if out[0].EndUserID == nil || *out[0].EndUserID != id1 {
		t.Fatalf("first-seen EndUserID not preserved: %+v", out[0].EndUserID)
	}
}
