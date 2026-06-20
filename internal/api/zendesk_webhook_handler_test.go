package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/test"
	"github.com/solo-io/customer360/internal/zendesk"
)

// signZendeskRequest computes the base64 HMAC-SHA256 of (timestamp + body)
// using the shared secret — matching VerifyWebhookSignature's expectations.
func signZendeskRequest(t *testing.T, secret []byte, ts string, body []byte) string {
	t.Helper()
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(ts))
	mac.Write(body)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// zendeskWebhookFakeQueries embeds db.Querier so it satisfies the full
// interface but only implements the methods the handler + downstream
// processor invoke. Unimplemented calls panic via the embedded nil
// Querier, making drift loud and obvious.
//
// All capture fields are guarded by mu — the async goroutine kicked off by
// handleZendeskWebhook calls these from a different goroutine than the
// test's main goroutine, so unsynchronized reads/writes would race.
type zendeskWebhookFakeQueries struct {
	db.Querier

	mu sync.Mutex

	// InsertZendeskWebhookEvent behavior.
	insertCalls   []db.InsertZendeskWebhookEventParams
	insertRow     db.ZendeskWebhookEvent
	insertErr     error
	insertReturns int32 // atomic counter for test synchronization

	// Marker calls (counters, updated from the async goroutine).
	processedIDs []pgtype.UUID
	failedCalls  []db.MarkZendeskWebhookEventFailedParams
	ignoredIDs   []pgtype.UUID

	// Downstream processor query stubs.
	getTicketRow db.GetTicketByZendeskIDRow
	getTicketErr error

	upsertTicketRow    db.UpsertZendeskTicketRow
	upsertTicketParams []db.UpsertZendeskTicketParams

	upsertCommentRow    db.UpsertZendeskCommentRow
	upsertCommentParams []db.UpsertZendeskCommentParams
}

func (q *zendeskWebhookFakeQueries) InsertZendeskWebhookEvent(_ context.Context, arg db.InsertZendeskWebhookEventParams) (db.ZendeskWebhookEvent, error) {
	q.mu.Lock()
	q.insertCalls = append(q.insertCalls, arg)
	q.mu.Unlock()
	atomic.AddInt32(&q.insertReturns, 1)
	if q.insertErr != nil {
		return db.ZendeskWebhookEvent{}, q.insertErr
	}
	row := q.insertRow
	if !row.ID.Valid {
		// Default: synthesize a valid UUID so the handler treats this as a
		// freshly-inserted row (not a duplicate).
		row.ID = pgtype.UUID{Bytes: [16]byte{0xab, 0xcd, 0xef, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}, Valid: true}
	}
	row.EventID = arg.EventID
	row.EventType = arg.EventType
	row.ZendeskTicketID = arg.ZendeskTicketID
	row.Payload = arg.Payload
	row.Signature = arg.Signature
	return row, nil
}

func (q *zendeskWebhookFakeQueries) MarkZendeskWebhookEventProcessed(_ context.Context, id pgtype.UUID) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.processedIDs = append(q.processedIDs, id)
	return nil
}

func (q *zendeskWebhookFakeQueries) MarkZendeskWebhookEventFailed(_ context.Context, arg db.MarkZendeskWebhookEventFailedParams) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.failedCalls = append(q.failedCalls, arg)
	return nil
}

func (q *zendeskWebhookFakeQueries) MarkZendeskWebhookEventIgnored(_ context.Context, id pgtype.UUID) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.ignoredIDs = append(q.ignoredIDs, id)
	return nil
}

// Downstream processor stubs — keep things simple: parent-ticket lookup
// returns a row (or the configured error) and the upserts capture params.

func (q *zendeskWebhookFakeQueries) GetTicketByZendeskID(_ context.Context, _ string) (db.GetTicketByZendeskIDRow, error) {
	if q.getTicketErr != nil {
		return db.GetTicketByZendeskIDRow{}, q.getTicketErr
	}
	return q.getTicketRow, nil
}

func (q *zendeskWebhookFakeQueries) UpsertZendeskTicket(_ context.Context, arg db.UpsertZendeskTicketParams) (db.UpsertZendeskTicketRow, error) {
	q.mu.Lock()
	q.upsertTicketParams = append(q.upsertTicketParams, arg)
	q.mu.Unlock()
	row := q.upsertTicketRow
	row.CompanyID = arg.CompanyID
	return row, nil
}

func (q *zendeskWebhookFakeQueries) UpsertZendeskComment(_ context.Context, arg db.UpsertZendeskCommentParams) (db.UpsertZendeskCommentRow, error) {
	q.mu.Lock()
	q.upsertCommentParams = append(q.upsertCommentParams, arg)
	q.mu.Unlock()
	row := q.upsertCommentRow
	row.CommentID = arg.CommentID
	row.TicketID = arg.TicketID
	row.AuthorID = arg.AuthorID
	row.AuthorName = arg.AuthorName
	row.AuthorEmail = arg.AuthorEmail
	row.Body = arg.Body
	row.HtmlBody = arg.HtmlBody
	row.IsPublic = arg.IsPublic
	row.ZendeskCreatedAt = arg.ZendeskCreatedAt
	row.AuthorRole = arg.AuthorRole
	row.CommentIndex = arg.CommentIndex
	return row, nil
}

func (q *zendeskWebhookFakeQueries) CreateInteractionJob(_ context.Context, _ db.CreateInteractionJobParams) (db.InteractionJob, error) {
	return db.InteractionJob{}, nil
}

// ListCompanyDomains is consumed by zendesk.NewDomainLookup. Returning an
// empty slice produces an empty DomainLookup — tests don't exercise
// company-link resolution, only the upsert+inbox bookkeeping plumbing.
func (q *zendeskWebhookFakeQueries) ListCompanyDomains(_ context.Context) ([]db.ListCompanyDomainsRow, error) {
	return nil, nil
}

func (q *zendeskWebhookFakeQueries) snapshotProcessed() []pgtype.UUID {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]pgtype.UUID, len(q.processedIDs))
	copy(out, q.processedIDs)
	return out
}

func (q *zendeskWebhookFakeQueries) snapshotFailed() []db.MarkZendeskWebhookEventFailedParams {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]db.MarkZendeskWebhookEventFailedParams, len(q.failedCalls))
	copy(out, q.failedCalls)
	return out
}

func (q *zendeskWebhookFakeQueries) snapshotIgnored() []pgtype.UUID {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]pgtype.UUID, len(q.ignoredIDs))
	copy(out, q.ignoredIDs)
	return out
}

func (q *zendeskWebhookFakeQueries) snapshotInsertCalls() []db.InsertZendeskWebhookEventParams {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]db.InsertZendeskWebhookEventParams, len(q.insertCalls))
	copy(out, q.insertCalls)
	return out
}

// zendeskWebhookFakeClient is a tiny ZendeskClient stub. The handler tests
// only need GetUser to satisfy the processor's enrichment path; everything
// else returns a fixed zero value (the test scenarios that exercise the
// real processor only need a couple of behaviors).
//
// When panicOnGetUser is true, GetUser panics — used by the panic-recovery
// test to exercise the goroutine's recover() path without contriving any
// other unusual error.
type zendeskWebhookFakeClient struct {
	users           map[int64]*zendesk.User
	tickets         map[int64]*zendesk.Ticket
	panicOnGetUser  bool
	panicGetUserMsg string
}

func newZendeskWebhookFakeClient() *zendeskWebhookFakeClient {
	return &zendeskWebhookFakeClient{
		users:   map[int64]*zendesk.User{},
		tickets: map[int64]*zendesk.Ticket{},
	}
}

func (c *zendeskWebhookFakeClient) ListRecentTickets(_ context.Context, _ time.Time, _ int64) (*zendesk.TicketsResponse, error) {
	return nil, nil
}
func (c *zendeskWebhookFakeClient) SearchTickets(_ context.Context, _ string) ([]zendesk.Ticket, error) {
	return nil, nil
}
func (c *zendeskWebhookFakeClient) GetUser(_ context.Context, id int64) (*zendesk.User, error) {
	if c.panicOnGetUser {
		msg := c.panicGetUserMsg
		if msg == "" {
			msg = "test panic"
		}
		panic(msg)
	}
	if u, ok := c.users[id]; ok {
		return u, nil
	}
	return &zendesk.User{ID: id}, nil
}
func (c *zendeskWebhookFakeClient) GetUsers(_ context.Context, _ []int64) ([]zendesk.User, error) {
	return nil, nil
}
func (c *zendeskWebhookFakeClient) GetOrganization(_ context.Context, _ int64) (*zendesk.Organization, error) {
	return nil, nil
}
func (c *zendeskWebhookFakeClient) GetOrganizations(_ context.Context, _ []int64) ([]zendesk.Organization, error) {
	return nil, nil
}
func (c *zendeskWebhookFakeClient) ListOrganizations(_ context.Context, _ int) (*zendesk.OrganizationsResponse, error) {
	return nil, nil
}
func (c *zendeskWebhookFakeClient) GetTicketComments(_ context.Context, _ int64) ([]zendesk.Comment, error) {
	return nil, nil
}
func (c *zendeskWebhookFakeClient) GetTicketCommentCount(_ context.Context, _ int64) (int, error) {
	return 0, nil
}
func (c *zendeskWebhookFakeClient) GetTicket(_ context.Context, id int64) (*zendesk.Ticket, error) {
	if t, ok := c.tickets[id]; ok {
		return t, nil
	}
	// Return a minimal stub so tests that don't care about specific ticket
	// fields (e.g. the panic-recovery test) still get a non-nil ticket the
	// processor can hand to UpsertTicketFromPayload.
	return &zendesk.Ticket{ID: id, Subject: "stub", Status: "new", RequesterID: 111}, nil
}
func (c *zendeskWebhookFakeClient) GetSubdomain() string { return "examplecorp" }
func (c *zendeskWebhookFakeClient) DownloadAttachment(_ context.Context, _ string) ([]byte, error) {
	return nil, nil
}

// newZendeskTestServer wires the Server with a fake querier, a real
// WebhookProcessor backed by the fake querier + fake client, and the
// ZendeskConfig under test.
func newZendeskTestServer(t *testing.T, fake *zendeskWebhookFakeQueries, client *zendeskWebhookFakeClient, secret string) *Server {
	t.Helper()
	if client == nil {
		client = newZendeskWebhookFakeClient()
	}
	syncer := zendesk.NewSyncer(client, fake, test.TestLogger(t))
	// UpsertTicketFromPayload derefs Syncer.domainLookup unconditionally,
	// so install an empty one. Production wiring (cmd/api) will install a
	// real one built from ListCompanyDomains.
	lookup, err := zendesk.NewDomainLookup(context.Background(), fake, test.TestLogger(t))
	if err != nil {
		t.Fatalf("NewDomainLookup: %v", err)
	}
	syncer.SetDomainLookup(lookup)
	processor := zendesk.NewWebhookProcessor(syncer)
	return NewServer(
		nil,
		test.TestLogger(t),
		WithQueries(fake),
		WithZendeskConfig(ZendeskConfig{WebhookSecret: secret}),
		WithZendeskProcessor(processor),
	)
}

// waitFor polls fn every 5ms up to 200ms. Returns true once fn returns true,
// false on timeout. Used instead of time.Sleep to make async-processing
// assertions deterministic.
func waitFor(t *testing.T, fn func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(200 * time.Millisecond)
	for time.Now().Before(deadline) {
		if fn() {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return fn()
}

// makeTicketCreatedBody returns a canonical ticket.created webhook envelope
// in the real shape Zendesk emits (subject="zen:ticket:<id>" carrying the
// ticket id; `detail` block with the ticket fields — though the processor
// re-fetches via client.GetTicket so its contents are advisory only).
func makeTicketCreatedBody(t *testing.T, eventID string, ticketID int64) []byte {
	t.Helper()
	idStr := intToStr(ticketID)
	return []byte(`{
		"id":"` + eventID + `",
		"type":"zen:event-type:ticket.created",
		"time":"2026-05-14T14:30:00Z",
		"subject":"zen:ticket:` + idStr + `",
		"event":{"meta":{"sequence":{"id":"seq-1","position":1,"total":1}}},
		"detail":{"id":"` + idStr + `","status":"NEW","subject":"hi","priority":"LOW","requester_id":"111","is_public":true,"created_at":"2026-05-14T14:30:00Z","updated_at":"2026-05-14T14:30:00Z"},
		"account_id":9479917,
		"zendesk_event_version":"2022-11-06"
	}`)
}

// makeCommentAddedBody returns a ticket.comment_added webhook envelope in
// the real Zendesk shape: comment block is NESTED inside `event`, with a
// nested `author` object (id/name/is_staff) and `is_public` (not `public`).
// Numeric IDs arrive as strings.
func makeCommentAddedBody(t *testing.T, eventID string, ticketID int64) []byte {
	t.Helper()
	idStr := intToStr(ticketID)
	return []byte(`{
		"id":"` + eventID + `",
		"type":"zen:event-type:ticket.comment_added",
		"time":"2026-05-14T14:30:00Z",
		"subject":"zen:ticket:` + idStr + `",
		"event":{"meta":{"sequence":{"id":"seq-1","position":1,"total":1}},"comment":{"id":"99","body":"hi","is_public":true,"author":{"id":"42","name":"Alice","is_staff":true}}},
		"detail":{"id":"` + idStr + `","status":"OPEN","subject":"parent","priority":"NORMAL","requester_id":"111","is_public":true,"created_at":"2026-05-14T14:30:00Z","updated_at":"2026-05-14T14:30:00Z"},
		"account_id":9479917,
		"zendesk_event_version":"2022-11-06"
	}`)
}

func makeUnknownTypeBody(t *testing.T, eventID string) []byte {
	t.Helper()
	return []byte(`{
		"id":"` + eventID + `",
		"type":"zen:event-type:user.created",
		"time":"2026-05-14T14:30:00Z",
		"event":{}
	}`)
}

func intToStr(n int64) string {
	// Avoid pulling strconv just to format ints in fixture JSON.
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// postSigned builds a signed httptest request for the webhook endpoint and
// records the response. tsOverride, if non-empty, replaces the timestamp used
// for both the header and the signature (used by the invalid-signature test
// to send a header with no signature at all — pass empty body manipulation
// via the sig parameter instead).
func postSigned(t *testing.T, s *Server, secret []byte, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	ts := time.Now().UTC().Format(time.RFC3339)
	sig := signZendeskRequest(t, secret, ts, body)
	req := httptest.NewRequest(http.MethodPost, "/api/zendesk/webhooks", bytes.NewReader(body))
	req.Header.Set("X-Zendesk-Webhook-Signature", sig)
	req.Header.Set("X-Zendesk-Webhook-Signature-Timestamp", ts)
	rr := httptest.NewRecorder()
	s.handleZendeskWebhook(rr, req)
	return rr
}

// -----------------------------------------------------------------------------
// Tests
// -----------------------------------------------------------------------------

func TestHandleZendeskWebhook_ValidSignatureAcceptsAndPersists(t *testing.T) {
	secret := []byte("test-secret")
	fake := &zendeskWebhookFakeQueries{}
	s := newZendeskTestServer(t, fake, nil, string(secret))

	body := makeTicketCreatedBody(t, "01HJF-evt1", 42)
	rr := postSigned(t, s, secret, body)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}

	calls := fake.snapshotInsertCalls()
	if len(calls) != 1 {
		t.Fatalf("InsertZendeskWebhookEvent calls = %d, want 1", len(calls))
	}
	got := calls[0]
	if got.EventID != "01HJF-evt1" {
		t.Errorf("EventID = %q, want %q", got.EventID, "01HJF-evt1")
	}
	if got.EventType != zendesk.EventTypeTicketCreated {
		t.Errorf("EventType = %q, want %q", got.EventType, zendesk.EventTypeTicketCreated)
	}
	if !got.ZendeskTicketID.Valid || got.ZendeskTicketID.String != "42" {
		t.Errorf("ZendeskTicketID = %+v, want valid \"42\"", got.ZendeskTicketID)
	}
	if !bytes.Equal(got.Payload, body) {
		t.Errorf("Payload mismatch:\n got=%s\nwant=%s", got.Payload, body)
	}
	if got.Signature == "" {
		t.Errorf("Signature was empty")
	}
}

func TestHandleZendeskWebhook_InvalidSignature_401(t *testing.T) {
	secret := []byte("test-secret")
	fake := &zendeskWebhookFakeQueries{}
	s := newZendeskTestServer(t, fake, nil, string(secret))

	body := makeTicketCreatedBody(t, "01HJF-evtBadSig", 1)
	ts := time.Now().UTC().Format(time.RFC3339)
	// Sign with the WRONG secret to force a mismatch.
	badSig := signZendeskRequest(t, []byte("WRONG-SECRET"), ts, body)
	req := httptest.NewRequest(http.MethodPost, "/api/zendesk/webhooks", bytes.NewReader(body))
	req.Header.Set("X-Zendesk-Webhook-Signature", badSig)
	req.Header.Set("X-Zendesk-Webhook-Signature-Timestamp", ts)
	rr := httptest.NewRecorder()
	s.handleZendeskWebhook(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body=%s", rr.Code, rr.Body.String())
	}
	if len(fake.snapshotInsertCalls()) != 0 {
		t.Errorf("InsertZendeskWebhookEvent should not have been called on signature failure")
	}
}

func TestHandleZendeskWebhook_DuplicateEventID_Returns200NoProcessing(t *testing.T) {
	secret := []byte("test-secret")
	fake := &zendeskWebhookFakeQueries{
		// ON CONFLICT DO NOTHING returns zero rows; pgx surfaces this as
		// pgx.ErrNoRows. The handler must treat that as a no-op success.
		insertErr: pgx.ErrNoRows,
	}
	s := newZendeskTestServer(t, fake, nil, string(secret))

	body := makeTicketCreatedBody(t, "01HJF-duplicate", 99)
	rr := postSigned(t, s, secret, body)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}

	// No Mark* call should be made for a duplicate.
	// Give any rogue goroutine a chance to misbehave; bounded poll.
	_ = waitFor(t, func() bool {
		return len(fake.snapshotProcessed())+len(fake.snapshotFailed())+len(fake.snapshotIgnored()) > 0
	})
	if n := len(fake.snapshotProcessed()); n != 0 {
		t.Errorf("MarkZendeskWebhookEventProcessed calls = %d, want 0", n)
	}
	if n := len(fake.snapshotFailed()); n != 0 {
		t.Errorf("MarkZendeskWebhookEventFailed calls = %d, want 0", n)
	}
	if n := len(fake.snapshotIgnored()); n != 0 {
		t.Errorf("MarkZendeskWebhookEventIgnored calls = %d, want 0", n)
	}
}

func TestHandleZendeskWebhook_NoConfigReturns503(t *testing.T) {
	fake := &zendeskWebhookFakeQueries{}
	// Build Server WITHOUT WithZendeskConfig — handler should refuse with 503.
	s := NewServer(nil, test.TestLogger(t), WithQueries(fake))

	body := []byte(`{}`)
	req := httptest.NewRequest(http.MethodPost, "/api/zendesk/webhooks", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	s.handleZendeskWebhook(rr, req)

	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503; body=%s", rr.Code, rr.Body.String())
	}
	if len(fake.snapshotInsertCalls()) != 0 {
		t.Errorf("InsertZendeskWebhookEvent should not have been called when config is missing")
	}
}

func TestHandleZendeskWebhook_MalformedJSON_PersistsForInspection(t *testing.T) {
	// Insert-first contract: even unparseable bodies that pass HMAC verification
	// must land in the inbox so operators can debug payload-shape drift. The
	// event_id falls back to a sha256:* synthetic when the envelope is garbage,
	// preserving the unique-constraint dedup for duplicate-garbage retries.
	secret := []byte("test-secret")
	fake := &zendeskWebhookFakeQueries{}
	s := newZendeskTestServer(t, fake, nil, string(secret))

	body := []byte(`{not valid json`)
	rr := postSigned(t, s, secret, body)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (insert-first: body persisted, parse fails async); body=%s", rr.Code, rr.Body.String())
	}

	inserts := fake.snapshotInsertCalls()
	if len(inserts) != 1 {
		t.Fatalf("InsertZendeskWebhookEvent call count = %d, want 1", len(inserts))
	}
	got := inserts[0]
	if !strings.HasPrefix(got.EventID, "sha256:") {
		t.Errorf("EventID = %q, want sha256:* synthetic id", got.EventID)
	}
	if got.EventType != "" {
		t.Errorf("EventType = %q, want empty (envelope unparseable)", got.EventType)
	}
	if string(got.Payload) != string(body) {
		t.Errorf("Payload not preserved verbatim")
	}

	// Async path should mark this failed once the parser runs.
	waitFor(t, func() bool { return len(fake.snapshotFailed()) >= 1 })
	failed := fake.snapshotFailed()
	if len(failed) != 1 {
		t.Fatalf("MarkZendeskWebhookEventFailed call count = %d, want 1", len(failed))
	}
	if !strings.HasPrefix(failed[0].Error.String, "parse failed:") {
		t.Errorf("Mark-failed error = %q, want 'parse failed: ...'", failed[0].Error.String)
	}
}

func TestHandleZendeskWebhook_NonPOST_405(t *testing.T) {
	secret := []byte("test-secret")
	fake := &zendeskWebhookFakeQueries{}
	s := newZendeskTestServer(t, fake, nil, string(secret))

	// Exercise the registered mux so the method-based pattern fires.
	req := httptest.NewRequest(http.MethodGet, "/api/zendesk/webhooks", nil)
	rr := httptest.NewRecorder()
	s.mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405 (Go's mux rejects non-POST for POST-only patterns); body=%s",
			rr.Code, rr.Body.String())
	}
}

func TestHandleZendeskWebhook_AsyncProcessingMarksProcessed(t *testing.T) {
	secret := []byte("test-secret")
	fake := &zendeskWebhookFakeQueries{
		// Make UpsertZendeskTicket return a valid row so the processor's
		// happy path completes cleanly.
		upsertTicketRow: db.UpsertZendeskTicketRow{
			ID: pgtype.UUID{Bytes: [16]byte{0x11, 0x22, 0x33}, Valid: true},
		},
	}
	client := newZendeskWebhookFakeClient()
	client.users[111] = &zendesk.User{ID: 111, Email: "alice@example.com", Name: "Alice"}
	s := newZendeskTestServer(t, fake, client, string(secret))

	body := makeTicketCreatedBody(t, "01HJF-asyncOK", 42)
	rr := postSigned(t, s, secret, body)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}

	if !waitFor(t, func() bool { return len(fake.snapshotProcessed()) == 1 }) {
		t.Fatalf("MarkZendeskWebhookEventProcessed never called; processed=%d failed=%d ignored=%d",
			len(fake.snapshotProcessed()), len(fake.snapshotFailed()), len(fake.snapshotIgnored()))
	}

	insertCalls := fake.snapshotInsertCalls()
	if len(insertCalls) != 1 {
		t.Fatalf("InsertZendeskWebhookEvent calls = %d, want 1", len(insertCalls))
	}
	// The processed id should match the inserted row's id (the fake's default
	// UUID, since insertRow.ID wasn't preset).
	processed := fake.snapshotProcessed()
	if !processed[0].Valid {
		t.Errorf("processed id was not Valid")
	}
}

func TestHandleZendeskWebhook_AsyncProcessingMarksIgnoredForUnknownType(t *testing.T) {
	secret := []byte("test-secret")
	fake := &zendeskWebhookFakeQueries{}
	s := newZendeskTestServer(t, fake, nil, string(secret))

	body := makeUnknownTypeBody(t, "01HJF-unknown")
	rr := postSigned(t, s, secret, body)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}

	if !waitFor(t, func() bool { return len(fake.snapshotIgnored()) == 1 }) {
		t.Fatalf("MarkZendeskWebhookEventIgnored never called; processed=%d failed=%d ignored=%d",
			len(fake.snapshotProcessed()), len(fake.snapshotFailed()), len(fake.snapshotIgnored()))
	}
	if n := len(fake.snapshotProcessed()); n != 0 {
		t.Errorf("MarkZendeskWebhookEventProcessed calls = %d, want 0 for unknown event type", n)
	}
	if n := len(fake.snapshotFailed()); n != 0 {
		t.Errorf("MarkZendeskWebhookEventFailed calls = %d, want 0 for unknown event type", n)
	}
}

func TestHandleZendeskWebhook_AsyncProcessingMarksFailedOnProcessError(t *testing.T) {
	secret := []byte("test-secret")
	// A comment_added event WITHOUT a subject (so TicketID parses to 0)
	// triggers processCommentEvent's "no ticket_id" error. The empty subject
	// is the real-shape equivalent of omitting the ticket id: in production
	// Zendesk always sends subject="zen:ticket:<id>", but defensively the
	// processor must surface a clear error when it's missing.
	fake := &zendeskWebhookFakeQueries{}
	s := newZendeskTestServer(t, fake, nil, string(secret))

	body := []byte(`{
		"id":"01HJF-failpath",
		"type":"zen:event-type:ticket.comment_added",
		"time":"2026-05-14T14:30:00Z",
		"event":{"comment":{"id":"99","body":"hi","is_public":true,"author":{"id":"42","name":"Alice","is_staff":true}}}
	}`)
	rr := postSigned(t, s, secret, body)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}

	if !waitFor(t, func() bool { return len(fake.snapshotFailed()) == 1 }) {
		t.Fatalf("MarkZendeskWebhookEventFailed never called; processed=%d failed=%d ignored=%d",
			len(fake.snapshotProcessed()), len(fake.snapshotFailed()), len(fake.snapshotIgnored()))
	}

	failed := fake.snapshotFailed()
	if !failed[0].Error.Valid || failed[0].Error.String == "" {
		t.Errorf("MarkZendeskWebhookEventFailed.Error should be populated; got %+v", failed[0].Error)
	}
	if n := len(fake.snapshotProcessed()); n != 0 {
		t.Errorf("MarkZendeskWebhookEventProcessed calls = %d, want 0 when process errored", n)
	}
}

// TestHandleZendeskWebhook_PayloadTooLarge_Returns413 confirms a body that
// exceeds maxZendeskWebhookBodyBytes is rejected with 413 BEFORE signature
// verification — so operators see the real cause in logs instead of a
// misleading 401 from HMAC checking truncated bytes.
func TestHandleZendeskWebhook_PayloadTooLarge_Returns413(t *testing.T) {
	secret := []byte("test-secret")
	fake := &zendeskWebhookFakeQueries{}
	s := newZendeskTestServer(t, fake, nil, string(secret))

	// One byte over the cap. Content is irrelevant; we never reach signature
	// verification.
	body := bytes.Repeat([]byte("a"), maxZendeskWebhookBodyBytes+1)
	// Sign normally; signature won't matter because the read fails first.
	rr := postSigned(t, s, secret, body)

	if rr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413 (Request Entity Too Large); body=%s",
			rr.Code, rr.Body.String())
	}

	// No inbox row should have been written on the oversize path.
	if n := len(fake.snapshotInsertCalls()); n != 0 {
		t.Errorf("InsertZendeskWebhookEvent calls = %d, want 0 (handler must reject before persist)", n)
	}
}

// TestHandleZendeskWebhook_PanicInProcessing_MarksFailedNotCrash confirms a
// panic in the async goroutine is recovered: the handler still returned 200
// (panic happened post-ack), the inbox row is marked failed (not stuck at
// 'received'), and the error string carries the panic message so operators
// can triage from the row alone.
func TestHandleZendeskWebhook_PanicInProcessing_MarksFailedNotCrash(t *testing.T) {
	secret := []byte("test-secret")
	fake := &zendeskWebhookFakeQueries{
		upsertTicketRow: db.UpsertZendeskTicketRow{
			ID: pgtype.UUID{Bytes: [16]byte{0x11, 0x22, 0x33}, Valid: true},
		},
	}
	client := newZendeskWebhookFakeClient()
	// Processor's enrichment will call GetUser on the requester (id 111),
	// which panics — exercising the goroutine's recover() wrapper.
	client.panicOnGetUser = true
	client.panicGetUserMsg = "synthetic test panic"
	s := newZendeskTestServer(t, fake, client, string(secret))

	body := makeTicketCreatedBody(t, "01HJF-panic", 42)
	rr := postSigned(t, s, secret, body)

	// The handler returned 200 because the panic is in the goroutine, not the
	// handler. If recover() were absent, this would still pass (the panic
	// happens after WriteHeader); the real assertion is that the inbox row is
	// marked failed below.
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (panic in goroutine, not handler); body=%s",
			rr.Code, rr.Body.String())
	}

	if !waitFor(t, func() bool { return len(fake.snapshotFailed()) == 1 }) {
		t.Fatalf("MarkZendeskWebhookEventFailed never called; processed=%d failed=%d ignored=%d",
			len(fake.snapshotProcessed()), len(fake.snapshotFailed()), len(fake.snapshotIgnored()))
	}

	failed := fake.snapshotFailed()
	if !failed[0].Error.Valid || failed[0].Error.String == "" {
		t.Fatalf("MarkZendeskWebhookEventFailed.Error should be populated; got %+v", failed[0].Error)
	}
	// The recover handler writes "panic: <msg>" so log/DB inspection of the
	// row alone tells an operator what blew up.
	if !bytes.Contains([]byte(failed[0].Error.String), []byte("panic:")) {
		t.Errorf("Error string should contain \"panic:\"; got %q", failed[0].Error.String)
	}
}
