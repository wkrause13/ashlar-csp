package zendesk

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// processorFakeQueries embeds db.Querier so it satisfies the interface but
// only implements the small set of methods the WebhookProcessor (and its
// downstream Upsert* calls) actually invoke. Any other query call panics,
// which makes drift loud and obvious.
type processorFakeQueries struct {
	db.Querier

	// Lookup behavior for the parent ticket.
	getTicketRow db.GetTicketByZendeskIDRow
	getTicketErr error
	getTicketIDs []string

	// Capture of ticket upserts.
	upsertTicketParams []db.UpsertZendeskTicketParams
	upsertTicketRow    db.UpsertZendeskTicketRow
	upsertTicketErr    error

	// Capture of comment upserts.
	upsertCommentParams []db.UpsertZendeskCommentParams
	upsertCommentRow    db.UpsertZendeskCommentRow
	upsertCommentErr    error

	// Interaction-job bookkeeping (best-effort, may or may not be called).
	createJobParams []db.CreateInteractionJobParams
}

func (q *processorFakeQueries) GetTicketByZendeskID(_ context.Context, ticketID string) (db.GetTicketByZendeskIDRow, error) {
	q.getTicketIDs = append(q.getTicketIDs, ticketID)
	if q.getTicketErr != nil {
		return db.GetTicketByZendeskIDRow{}, q.getTicketErr
	}
	return q.getTicketRow, nil
}

func (q *processorFakeQueries) UpsertZendeskTicket(_ context.Context, arg db.UpsertZendeskTicketParams) (db.UpsertZendeskTicketRow, error) {
	q.upsertTicketParams = append(q.upsertTicketParams, arg)
	if q.upsertTicketErr != nil {
		return db.UpsertZendeskTicketRow{}, q.upsertTicketErr
	}
	row := q.upsertTicketRow
	row.CompanyID = arg.CompanyID
	return row, nil
}

func (q *processorFakeQueries) UpsertZendeskComment(_ context.Context, arg db.UpsertZendeskCommentParams) (db.UpsertZendeskCommentRow, error) {
	q.upsertCommentParams = append(q.upsertCommentParams, arg)
	if q.upsertCommentErr != nil {
		return db.UpsertZendeskCommentRow{}, q.upsertCommentErr
	}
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

func (q *processorFakeQueries) CreateInteractionJob(_ context.Context, arg db.CreateInteractionJobParams) (db.InteractionJob, error) {
	q.createJobParams = append(q.createJobParams, arg)
	return db.InteractionJob{}, nil
}

// processorFakeClient extends mockDownloadClient with controllable responses
// for the API calls the webhook processor invokes (GetUser, GetOrganization,
// GetTicket). Subdomain is fixed so URL construction in upserts is stable.
type processorFakeClient struct {
	mockDownloadClient

	users   map[int64]*User
	userErr map[int64]error
	userIDs []int64

	orgs   map[int64]*Organization
	orgErr map[int64]error
	orgIDs []int64

	tickets   map[int64]*Ticket
	ticketErr map[int64]error
	ticketIDs []int64
}

func newProcessorFakeClient() *processorFakeClient {
	return &processorFakeClient{
		users:     make(map[int64]*User),
		userErr:   make(map[int64]error),
		orgs:      make(map[int64]*Organization),
		orgErr:    make(map[int64]error),
		tickets:   make(map[int64]*Ticket),
		ticketErr: make(map[int64]error),
	}
}

func (c *processorFakeClient) GetUser(_ context.Context, id int64) (*User, error) {
	c.userIDs = append(c.userIDs, id)
	if err, ok := c.userErr[id]; ok {
		return nil, err
	}
	if u, ok := c.users[id]; ok {
		return u, nil
	}
	return nil, fmt.Errorf("processorFakeClient: user %d not configured", id)
}

func (c *processorFakeClient) GetOrganization(_ context.Context, id int64) (*Organization, error) {
	c.orgIDs = append(c.orgIDs, id)
	if err, ok := c.orgErr[id]; ok {
		return nil, err
	}
	if o, ok := c.orgs[id]; ok {
		return o, nil
	}
	return nil, fmt.Errorf("processorFakeClient: org %d not configured", id)
}

func (c *processorFakeClient) GetTicket(_ context.Context, id int64) (*Ticket, error) {
	c.ticketIDs = append(c.ticketIDs, id)
	if err, ok := c.ticketErr[id]; ok {
		return nil, err
	}
	if t, ok := c.tickets[id]; ok {
		return t, nil
	}
	return nil, fmt.Errorf("processorFakeClient: ticket %d not configured", id)
}

func (c *processorFakeClient) GetSubdomain() string { return "examplecorp" }

// newProcessorTestSyncer builds a Syncer wired with the given queries fake
// and a fresh fake client. The DomainLookup is empty so company linkage is
// out of scope here (covered by UpsertTicketFromPayload tests).
func newProcessorTestSyncer(queries db.Querier, client *processorFakeClient) *Syncer {
	s := &Syncer{
		client:  client,
		queries: queries,
		logger:  quietLogger(),
	}
	s.SetDomainLookup(&DomainLookup{
		domainToCompany: map[string]pgtype.UUID{},
		companyNames:    map[string]string{},
		companyTypes:    map[string]string{},
	})
	return s
}

// TestWebhookProcessor_TicketCreated_FetchesCanonicalTicketAndUpserts verifies
// the option-(a) design: ticket events ignore the webhook payload contents and
// always call client.GetTicket to get the canonical Ticket (including
// custom_fields). This keeps the database path consistent with the polling
// reconcile and avoids the webhook's diverging string-id / UPPERCASE-status
// shape from leaking into UpsertTicketFromPayload.
func TestWebhookProcessor_TicketCreated_FetchesCanonicalTicketAndUpserts(t *testing.T) {
	queries := &processorFakeQueries{}
	client := newProcessorFakeClient()
	client.tickets[8758] = &Ticket{
		ID:          8758,
		Subject:     "Help with ambient mode setup",
		Status:      "new",
		Priority:    "low",
		RequesterID: 111,
	}
	client.users[111] = &User{ID: 111, Email: "alice@example.com", Name: "Alice"}

	syncer := newProcessorTestSyncer(queries, client)
	proc := NewWebhookProcessor(syncer)

	event := &WebhookEvent{
		ID:       "01HJF-evt",
		Type:     EventTypeTicketCreated,
		TicketID: 8758, // populated from the webhook envelope's subject
	}

	if err := proc.Process(context.Background(), event); err != nil {
		t.Fatalf("Process returned error: %v", err)
	}

	// Must have fetched the canonical ticket.
	if len(client.ticketIDs) != 1 || client.ticketIDs[0] != 8758 {
		t.Errorf("client.GetTicket calls = %v, want [8758]", client.ticketIDs)
	}

	if len(queries.upsertTicketParams) != 1 {
		t.Fatalf("UpsertZendeskTicket calls = %d, want 1", len(queries.upsertTicketParams))
	}
	got := queries.upsertTicketParams[0]
	if got.TicketID != "8758" {
		t.Errorf("TicketID = %q, want %q", got.TicketID, "8758")
	}
	if !got.RequesterEmail.Valid || got.RequesterEmail.String != "alice@example.com" {
		t.Errorf("RequesterEmail = %+v, want alice@example.com (enriched from GetUser)", got.RequesterEmail)
	}
	if !got.RequesterName.Valid || got.RequesterName.String != "Alice" {
		t.Errorf("RequesterName = %+v, want Alice", got.RequesterName)
	}
}

func TestWebhookProcessor_TicketUpdated_FetchesAndUpserts(t *testing.T) {
	queries := &processorFakeQueries{}
	client := newProcessorFakeClient()
	client.tickets[77] = &Ticket{
		ID:          77,
		Subject:     "updated",
		Status:      "open",
		RequesterID: 222,
	}
	client.users[222] = &User{ID: 222, Email: "bob@example.com", Name: "Bob"}

	syncer := newProcessorTestSyncer(queries, client)
	proc := NewWebhookProcessor(syncer)

	event := &WebhookEvent{
		ID:       "01HJF-upd",
		Type:     EventTypeTicketUpdated,
		TicketID: 77,
	}

	if err := proc.Process(context.Background(), event); err != nil {
		t.Fatalf("Process returned error: %v", err)
	}

	if len(client.ticketIDs) != 1 || client.ticketIDs[0] != 77 {
		t.Errorf("client.GetTicket calls = %v, want [77]", client.ticketIDs)
	}
	if len(queries.upsertTicketParams) != 1 {
		t.Fatalf("UpsertZendeskTicket calls = %d, want 1 (ticket.updated dispatches like ticket.created)", len(queries.upsertTicketParams))
	}
	if queries.upsertTicketParams[0].TicketID != "77" {
		t.Errorf("TicketID = %q, want %q", queries.upsertTicketParams[0].TicketID, "77")
	}
}

func TestWebhookProcessor_TicketEvent_NoTicketID_ReturnsError(t *testing.T) {
	queries := &processorFakeQueries{}
	client := newProcessorFakeClient()

	syncer := newProcessorTestSyncer(queries, client)
	proc := NewWebhookProcessor(syncer)

	event := &WebhookEvent{
		ID:       "01HJF-bad",
		Type:     EventTypeTicketCreated,
		TicketID: 0,
	}

	err := proc.Process(context.Background(), event)
	if err == nil {
		t.Fatal("Process returned nil, want error for TicketID == 0")
	}
	if len(queries.upsertTicketParams) != 0 {
		t.Errorf("UpsertZendeskTicket calls = %d, want 0 on missing-ticket-id error", len(queries.upsertTicketParams))
	}
	if len(client.ticketIDs) != 0 {
		t.Errorf("client.GetTicket calls = %v, want none (must not call API without a ticket id)", client.ticketIDs)
	}
}

// TestWebhookProcessor_CommentAdded_ExistingParent_UsesWebhookPayloadDirectly
// is the core option-(a) test for the comment path: a comment_added event
// with an existing parent ticket must NOT call client.GetTicket or
// client.GetUser. It builds the comment row entirely from the webhook
// payload, reconstructing html_body and deriving role from is_staff.
func TestWebhookProcessor_CommentAdded_ExistingParent_UsesWebhookPayloadDirectly(t *testing.T) {
	ticketUUIDBytes := [16]byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	ticketUUID := pgtype.UUID{Bytes: ticketUUIDBytes, Valid: true}
	companyUUIDBytes := [16]byte{5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5}
	companyUUID := pgtype.UUID{Bytes: companyUUIDBytes, Valid: true}

	queries := &processorFakeQueries{
		getTicketRow: db.GetTicketByZendeskIDRow{
			ID:        ticketUUID,
			TicketID:  "8761",
			Subject:   pgtype.Text{String: "Parent ticket", Valid: true},
			Status:    "open",
			Priority:  pgtype.Text{String: "high", Valid: true},
			CompanyID: companyUUID,
			Tags:      []string{"foo"},
		},
		upsertCommentRow: db.UpsertZendeskCommentRow{
			ID: pgtype.UUID{Bytes: [16]byte{1, 2, 3}, Valid: true},
		},
	}
	client := newProcessorFakeClient()

	syncer := newProcessorTestSyncer(queries, client)
	proc := NewWebhookProcessor(syncer)

	eventTime := time.Date(2026, 5, 15, 14, 32, 3, 0, time.UTC)
	event := &WebhookEvent{
		ID:       "01HJF-cmt",
		Type:     EventTypeTicketCommentAdded,
		Time:     eventTime,
		TicketID: 8761,
		Comment: &WebhookComment{
			ID:       49281992711060,
			Body:     "Thanks for the report",
			IsPublic: true,
			Author: WebhookCommentAuthor{
				ID:      23725071870484,
				Name:    "Will Krause",
				IsStaff: true,
			},
		},
	}

	if err := proc.Process(context.Background(), event); err != nil {
		t.Fatalf("Process returned error: %v", err)
	}

	if len(queries.upsertCommentParams) != 1 {
		t.Fatalf("UpsertZendeskComment calls = %d, want 1", len(queries.upsertCommentParams))
	}
	got := queries.upsertCommentParams[0]
	if got.TicketID != ticketUUID {
		t.Errorf("comment.TicketID = %+v, want %+v (parent UUID from GetTicketByZendeskID)", got.TicketID, ticketUUID)
	}
	if got.CommentID != "49281992711060" {
		t.Errorf("CommentID = %q, want %q", got.CommentID, "49281992711060")
	}
	if !got.AuthorID.Valid || got.AuthorID.String != "23725071870484" {
		t.Errorf("AuthorID = %+v, want valid 23725071870484", got.AuthorID)
	}
	if !got.AuthorName.Valid || got.AuthorName.String != "Will Krause" {
		t.Errorf("AuthorName = %+v, want Will Krause (from webhook payload, no GetUser)", got.AuthorName)
	}
	if !got.AuthorRole.Valid || got.AuthorRole.String != "agent" {
		t.Errorf("AuthorRole = %+v, want agent (derived from is_staff=true)", got.AuthorRole)
	}
	if got.AuthorEmail.Valid && got.AuthorEmail.String != "" {
		t.Errorf("AuthorEmail = %+v, want invalid/empty (webhook carries no email; backfill fills lazily)", got.AuthorEmail)
	}
	if !got.Body.Valid || got.Body.String != "Thanks for the report" {
		t.Errorf("Body = %+v, want 'Thanks for the report'", got.Body)
	}
	wantHTML := `<div class="zd-comment" dir="auto"><p dir="auto">Thanks for the report</p></div>`
	if !got.HtmlBody.Valid || got.HtmlBody.String != wantHTML {
		t.Errorf("HtmlBody = %+v, want reconstructed %q", got.HtmlBody, wantHTML)
	}
	if !got.IsPublic {
		t.Errorf("IsPublic = false, want true")
	}
	if !got.ZendeskCreatedAt.Valid || !got.ZendeskCreatedAt.Time.Equal(eventTime) {
		t.Errorf("ZendeskCreatedAt = %+v, want event-level time %v", got.ZendeskCreatedAt, eventTime)
	}
	if got.CommentIndex.Valid {
		t.Errorf("CommentIndex = %+v, want invalid (webhook doesn't know the thread position)", got.CommentIndex)
	}

	// Crucially: no GetTicket / GetUser calls. The webhook carried everything
	// we needed for the comment row.
	if len(client.ticketIDs) != 0 {
		t.Errorf("client.GetTicket should not have been called; got %v", client.ticketIDs)
	}
	if len(client.userIDs) != 0 {
		t.Errorf("client.GetUser should not have been called; got %v", client.userIDs)
	}
	if len(queries.upsertTicketParams) != 0 {
		t.Errorf("UpsertZendeskTicket should not have been called (parent existed); got %d calls",
			len(queries.upsertTicketParams))
	}
}

// TestWebhookProcessor_CommentAdded_RoleEndUserWhenNotStaff covers the other
// half of the is_staff -> role mapping.
func TestWebhookProcessor_CommentAdded_RoleEndUserWhenNotStaff(t *testing.T) {
	ticketUUID := pgtype.UUID{Bytes: [16]byte{1, 2, 3}, Valid: true}
	queries := &processorFakeQueries{
		getTicketRow: db.GetTicketByZendeskIDRow{
			ID:       ticketUUID,
			TicketID: "10",
			Status:   "open",
		},
	}
	client := newProcessorFakeClient()
	syncer := newProcessorTestSyncer(queries, client)
	proc := NewWebhookProcessor(syncer)

	event := &WebhookEvent{
		ID:       "evt",
		Type:     EventTypeTicketCommentAdded,
		Time:     time.Now(),
		TicketID: 10,
		Comment: &WebhookComment{
			ID:       1,
			Body:     "customer reply",
			IsPublic: true,
			Author: WebhookCommentAuthor{
				ID:      2,
				Name:    "Customer",
				IsStaff: false,
			},
		},
	}
	if err := proc.Process(context.Background(), event); err != nil {
		t.Fatalf("Process: %v", err)
	}
	if len(queries.upsertCommentParams) != 1 {
		t.Fatalf("upsertCommentParams len = %d, want 1", len(queries.upsertCommentParams))
	}
	got := queries.upsertCommentParams[0]
	if !got.AuthorRole.Valid || got.AuthorRole.String != "end-user" {
		t.Errorf("AuthorRole = %+v, want end-user (is_staff=false)", got.AuthorRole)
	}
}

func TestWebhookProcessor_CommentAdded_MissingParent_BootstrapsViaGetTicket(t *testing.T) {
	bootstrappedUUIDBytes := [16]byte{9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9}
	bootstrappedUUID := pgtype.UUID{Bytes: bootstrappedUUIDBytes, Valid: true}

	queries := &processorFakeQueries{
		getTicketErr: pgx.ErrNoRows,
		upsertTicketRow: db.UpsertZendeskTicketRow{
			ID: bootstrappedUUID,
		},
		upsertCommentRow: db.UpsertZendeskCommentRow{
			ID: pgtype.UUID{Bytes: [16]byte{7, 7, 7}, Valid: true},
		},
	}
	client := newProcessorFakeClient()
	client.tickets[555] = &Ticket{
		ID:          555,
		Subject:     "bootstrapped",
		Status:      "open",
		RequesterID: 333,
	}
	client.users[333] = &User{ID: 333, Email: "req@example.com", Name: "Requester"}

	syncer := newProcessorTestSyncer(queries, client)
	proc := NewWebhookProcessor(syncer)

	event := &WebhookEvent{
		ID:       "01HJF-cmt-orphan",
		Type:     EventTypeTicketCommentAdded,
		Time:     time.Now(),
		TicketID: 555,
		Comment: &WebhookComment{
			ID:       8888,
			Body:     "before parent landed",
			IsPublic: true,
			Author: WebhookCommentAuthor{
				ID:      42,
				Name:    "Alice",
				IsStaff: true,
			},
		},
	}

	if err := proc.Process(context.Background(), event); err != nil {
		t.Fatalf("Process returned error: %v", err)
	}

	// Parent ticket lookup should have happened first.
	if len(queries.getTicketIDs) != 1 || queries.getTicketIDs[0] != "555" {
		t.Errorf("GetTicketByZendeskID called with %v, want [\"555\"]", queries.getTicketIDs)
	}
	// Bootstrap: GetTicket must have been called for ticket 555.
	if len(client.ticketIDs) != 1 || client.ticketIDs[0] != 555 {
		t.Errorf("client.GetTicket called with %v, want [555]", client.ticketIDs)
	}
	// Ticket upsert (bootstrap) THEN comment upsert.
	if len(queries.upsertTicketParams) != 1 {
		t.Fatalf("UpsertZendeskTicket calls = %d, want 1 (bootstrap)", len(queries.upsertTicketParams))
	}
	if queries.upsertTicketParams[0].TicketID != "555" {
		t.Errorf("bootstrapped ticket TicketID = %q, want %q",
			queries.upsertTicketParams[0].TicketID, "555")
	}
	if len(queries.upsertCommentParams) != 1 {
		t.Fatalf("UpsertZendeskComment calls = %d, want 1", len(queries.upsertCommentParams))
	}
	if queries.upsertCommentParams[0].TicketID != bootstrappedUUID {
		t.Errorf("comment.TicketID = %+v, want bootstrapped UUID %+v",
			queries.upsertCommentParams[0].TicketID, bootstrappedUUID)
	}
}

func TestWebhookProcessor_CommentAdded_NoTicketID_ReturnsError(t *testing.T) {
	queries := &processorFakeQueries{}
	client := newProcessorFakeClient()
	syncer := newProcessorTestSyncer(queries, client)
	proc := NewWebhookProcessor(syncer)

	event := &WebhookEvent{
		ID:       "01HJF-cmt-noid",
		Type:     EventTypeTicketCommentAdded,
		TicketID: 0,
		Comment:  &WebhookComment{ID: 1, Author: WebhookCommentAuthor{ID: 1}},
	}

	err := proc.Process(context.Background(), event)
	if err == nil {
		t.Fatal("Process returned nil, want error for TicketID == 0")
	}
	if len(queries.upsertCommentParams) != 0 {
		t.Errorf("UpsertZendeskComment called %d times, want 0", len(queries.upsertCommentParams))
	}
	if len(queries.getTicketIDs) != 0 {
		t.Errorf("GetTicketByZendeskID called %d times, want 0", len(queries.getTicketIDs))
	}
}

func TestWebhookProcessor_CommentAdded_NilComment_ReturnsError(t *testing.T) {
	queries := &processorFakeQueries{}
	client := newProcessorFakeClient()
	syncer := newProcessorTestSyncer(queries, client)
	proc := NewWebhookProcessor(syncer)

	event := &WebhookEvent{
		ID:       "01HJF-cmt-nilbody",
		Type:     EventTypeTicketCommentAdded,
		TicketID: 1,
		Comment:  nil,
	}

	err := proc.Process(context.Background(), event)
	if err == nil {
		t.Fatal("Process returned nil, want error for nil Comment")
	}
	if len(queries.upsertCommentParams) != 0 {
		t.Errorf("UpsertZendeskComment called %d times, want 0", len(queries.upsertCommentParams))
	}
}

func TestWebhookProcessor_UnknownEventType_ReturnsNilNoSideEffects(t *testing.T) {
	queries := &processorFakeQueries{}
	client := newProcessorFakeClient()
	syncer := newProcessorTestSyncer(queries, client)
	proc := NewWebhookProcessor(syncer)

	event := &WebhookEvent{
		ID:   "01HJF-unknown",
		Type: "zen:event-type:user.created",
	}

	if err := proc.Process(context.Background(), event); err != nil {
		t.Fatalf("Process returned error for unknown type: %v", err)
	}
	if len(queries.upsertTicketParams) != 0 || len(queries.upsertCommentParams) != 0 || len(queries.getTicketIDs) != 0 {
		t.Errorf("expected no DB side effects for unknown type, got %+v", queries)
	}
	if len(client.userIDs) != 0 || len(client.ticketIDs) != 0 || len(client.orgIDs) != 0 {
		t.Errorf("expected no client side effects for unknown type, got userIDs=%v ticketIDs=%v orgIDs=%v",
			client.userIDs, client.ticketIDs, client.orgIDs)
	}
}

// TestWebhookProcessor_TicketEvent_UsesCachedUserOnSecondCall verifies the
// LRU enrichment cache short-circuits the second GetUser when two ticket
// events arrive in succession for the same requester id.
func TestWebhookProcessor_TicketEvent_UsesCachedUserOnSecondCall(t *testing.T) {
	queries := &processorFakeQueries{}
	client := newProcessorFakeClient()
	client.tickets[1] = &Ticket{ID: 1, Subject: "first", Status: "new", RequesterID: 111}
	client.tickets[2] = &Ticket{ID: 2, Subject: "second", Status: "new", RequesterID: 111}
	client.users[111] = &User{ID: 111, Email: "alice@example.com", Name: "Alice"}

	syncer := newProcessorTestSyncer(queries, client)
	proc := NewWebhookProcessor(syncer)

	mkEvent := func(eventID string, ticketID int64) *WebhookEvent {
		return &WebhookEvent{
			ID:       eventID,
			Type:     EventTypeTicketCreated,
			TicketID: ticketID,
		}
	}

	if err := proc.Process(context.Background(), mkEvent("01HJF-evt1", 1)); err != nil {
		t.Fatalf("Process #1 returned error: %v", err)
	}
	if err := proc.Process(context.Background(), mkEvent("01HJF-evt2", 2)); err != nil {
		t.Fatalf("Process #2 returned error: %v", err)
	}

	if len(client.userIDs) != 1 || client.userIDs[0] != 111 {
		t.Errorf("client.userIDs = %v, want [111] (second event should hit the cache, not the API)", client.userIDs)
	}

	if len(queries.upsertTicketParams) != 2 {
		t.Fatalf("UpsertZendeskTicket calls = %d, want 2", len(queries.upsertTicketParams))
	}
	for i, params := range queries.upsertTicketParams {
		if !params.RequesterEmail.Valid || params.RequesterEmail.String != "alice@example.com" {
			t.Errorf("upsert #%d RequesterEmail = %+v, want alice@example.com (cached user must be passed through)", i, params.RequesterEmail)
		}
		if !params.RequesterName.Valid || params.RequesterName.String != "Alice" {
			t.Errorf("upsert #%d RequesterName = %+v, want Alice", i, params.RequesterName)
		}
	}
}

// TestWebhookProcessor_TicketEvent_EnrichmentErrorPropagates verifies the
// post-fix contract: when GetUser/GetOrganization fail, Process returns an
// error and the ticket upsert is NOT called. This prevents partial-payload
// upserts from clobbering existing identity columns via EXCLUDED.*.
func TestWebhookProcessor_TicketEvent_EnrichmentErrorPropagates(t *testing.T) {
	queries := &processorFakeQueries{}
	client := newProcessorFakeClient()
	client.tickets[1234] = &Ticket{ID: 1234, Subject: "enrich fails", Status: "new", RequesterID: 111}
	// GetUser configured to fail for requester id 111.
	client.userErr[111] = fmt.Errorf("API down")

	syncer := newProcessorTestSyncer(queries, client)
	proc := NewWebhookProcessor(syncer)

	event := &WebhookEvent{
		ID:       "01HJF-enrichfail",
		Type:     EventTypeTicketCreated,
		TicketID: 1234,
	}

	err := proc.Process(context.Background(), event)
	if err == nil {
		t.Fatal("Process returned nil, want error when enrichment fails")
	}

	if len(queries.upsertTicketParams) != 0 {
		t.Errorf("UpsertZendeskTicket calls = %d, want 0 (must not upsert with incomplete data — EXCLUDED.* would clobber existing requester/assignee/org columns)",
			len(queries.upsertTicketParams))
	}
}

// TestWebhookProcessor_TicketEvent_GetTicketError_Propagates verifies that
// when client.GetTicket fails (network blip, 5xx, etc.), Process returns
// the error so the inbox marks the event failed for retry.
func TestWebhookProcessor_TicketEvent_GetTicketError_Propagates(t *testing.T) {
	queries := &processorFakeQueries{}
	client := newProcessorFakeClient()
	client.ticketErr[999] = fmt.Errorf("zendesk 502")
	syncer := newProcessorTestSyncer(queries, client)
	proc := NewWebhookProcessor(syncer)

	event := &WebhookEvent{
		ID:       "01HJF-fetchfail",
		Type:     EventTypeTicketCreated,
		TicketID: 999,
	}

	err := proc.Process(context.Background(), event)
	if err == nil {
		t.Fatal("Process returned nil, want error when GetTicket fails")
	}
	if len(queries.upsertTicketParams) != 0 {
		t.Errorf("UpsertZendeskTicket calls = %d, want 0", len(queries.upsertTicketParams))
	}
}
