package zendesk

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// upsertCommentFakeQueries embeds db.Querier so it satisfies the interface
// while only implementing the handful of methods UpsertCommentFromPayload
// actually calls. Any other query call panics, surfacing drift loudly.
type upsertCommentFakeQueries struct {
	db.Querier

	upsertParams []db.UpsertZendeskCommentParams
	upsertRow    db.UpsertZendeskCommentRow
	upsertErr    error

	createJobParams []db.CreateInteractionJobParams
	createJobErr    error

	failJobParams     []db.FailInteractionJobParams
	completeJobParams []db.CompleteInteractionJobParams
}

func (q *upsertCommentFakeQueries) UpsertZendeskComment(_ context.Context, arg db.UpsertZendeskCommentParams) (db.UpsertZendeskCommentRow, error) {
	q.upsertParams = append(q.upsertParams, arg)
	if q.upsertErr != nil {
		return db.UpsertZendeskCommentRow{}, q.upsertErr
	}
	// Echo the params into the returned row so callers can use them as if
	// the upsert had landed.
	row := q.upsertRow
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

func (q *upsertCommentFakeQueries) CreateInteractionJob(_ context.Context, arg db.CreateInteractionJobParams) (db.InteractionJob, error) {
	q.createJobParams = append(q.createJobParams, arg)
	if q.createJobErr != nil {
		return db.InteractionJob{}, q.createJobErr
	}
	return db.InteractionJob{}, nil
}

func (q *upsertCommentFakeQueries) FailInteractionJob(_ context.Context, arg db.FailInteractionJobParams) error {
	q.failJobParams = append(q.failJobParams, arg)
	return nil
}

func (q *upsertCommentFakeQueries) CompleteInteractionJob(_ context.Context, arg db.CompleteInteractionJobParams) error {
	q.completeJobParams = append(q.completeJobParams, arg)
	return nil
}

// upsertCommentFakeClient is a minimal ZendeskClient. UpsertCommentFromPayload
// doesn't call the client directly (the webhook path will pre-fetch the
// author), but Syncer holds one and a few helpers reference GetSubdomain.
type upsertCommentFakeClient struct {
	mockDownloadClient
}

func (c *upsertCommentFakeClient) GetSubdomain() string { return "examplecorp" }

// newCommentTestSyncer builds a Syncer wired for UpsertCommentFromPayload tests.
// Interaction creator is intentionally nil — UpsertCommentFromPayload guards
// for that so tests can verify the CreateInteractionJob call without bringing
// up the full sentiment pipeline.
func newCommentTestSyncer(queries db.Querier) *Syncer {
	return &Syncer{
		client:  &upsertCommentFakeClient{},
		queries: queries,
		logger:  quietLogger(),
	}
}

func TestUpsertCommentFromPayload_PopulatesParamsAndCallsUpsert(t *testing.T) {
	ticketBytes := [16]byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	ticketID := pgtype.UUID{Bytes: ticketBytes, Valid: true}

	savedBytes := [16]byte{1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2}
	savedID := pgtype.UUID{Bytes: savedBytes, Valid: true}

	queries := &upsertCommentFakeQueries{
		upsertRow: db.UpsertZendeskCommentRow{ID: savedID},
	}
	syncer := newCommentTestSyncer(queries)

	createdAt := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	comment := Comment{
		ID:        9999,
		AuthorID:  42,
		Body:      "Hello world",
		HTMLBody:  "<p>Hello world</p>",
		Public:    true,
		CreatedAt: createdAt,
	}
	author := &User{ID: 42, Email: "alice@example.com", Name: "Alice", Role: "agent"}

	ticketCtx := TicketContext{TicketID: ticketID}

	res, err := syncer.UpsertCommentFromPayload(context.Background(), ticketCtx, comment, author, 3)
	if err != nil {
		t.Fatalf("UpsertCommentFromPayload returned error: %v", err)
	}
	if res.AttachmentsSaved != 0 {
		t.Errorf("AttachmentsSaved = %d, want 0 (no attachments)", res.AttachmentsSaved)
	}
	if res.AttachmentErrs != 0 {
		t.Errorf("AttachmentErrs = %d, want 0", res.AttachmentErrs)
	}

	if len(queries.upsertParams) != 1 {
		t.Fatalf("UpsertZendeskComment calls = %d, want 1", len(queries.upsertParams))
	}
	got := queries.upsertParams[0]

	if got.CommentID != "9999" {
		t.Errorf("CommentID = %q, want %q", got.CommentID, "9999")
	}
	if got.TicketID != ticketID {
		t.Errorf("TicketID = %+v, want %+v", got.TicketID, ticketID)
	}
	if !got.AuthorID.Valid || got.AuthorID.String != "42" {
		t.Errorf("AuthorID = %+v, want {String:\"42\" Valid:true}", got.AuthorID)
	}
	if !got.AuthorName.Valid || got.AuthorName.String != "Alice" {
		t.Errorf("AuthorName = %+v, want {String:\"Alice\" Valid:true}", got.AuthorName)
	}
	if !got.AuthorEmail.Valid || got.AuthorEmail.String != "alice@example.com" {
		t.Errorf("AuthorEmail = %+v, want {String:\"alice@example.com\" Valid:true}", got.AuthorEmail)
	}
	if !got.AuthorRole.Valid || got.AuthorRole.String != "agent" {
		t.Errorf("AuthorRole = %+v, want {String:\"agent\" Valid:true}", got.AuthorRole)
	}
	if !got.Body.Valid || got.Body.String != "Hello world" {
		t.Errorf("Body = %+v, want valid 'Hello world'", got.Body)
	}
	if !got.HtmlBody.Valid || got.HtmlBody.String != "<p>Hello world</p>" {
		t.Errorf("HtmlBody = %+v, want valid html", got.HtmlBody)
	}
	if !got.IsPublic {
		t.Errorf("IsPublic = %v, want true", got.IsPublic)
	}
	if !got.ZendeskCreatedAt.Valid || !got.ZendeskCreatedAt.Time.Equal(createdAt) {
		t.Errorf("ZendeskCreatedAt = %+v, want %v", got.ZendeskCreatedAt, createdAt)
	}
	if !got.CommentIndex.Valid || got.CommentIndex.Int32 != 3 {
		t.Errorf("CommentIndex = %+v, want {Int32:3 Valid:true}", got.CommentIndex)
	}

	if res.Row.ID != savedID {
		t.Errorf("res.Row.ID = %+v, want %+v", res.Row.ID, savedID)
	}
}

func TestUpsertCommentFromPayload_CreatesInteractionJobWhenCompanyLinkedAndRecent(t *testing.T) {
	ticketBytes := [16]byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	ticketID := pgtype.UUID{Bytes: ticketBytes, Valid: true}
	companyBytes := [16]byte{5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5}
	companyID := pgtype.UUID{Bytes: companyBytes, Valid: true}
	savedBytes := [16]byte{1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2}
	savedID := pgtype.UUID{Bytes: savedBytes, Valid: true}

	queries := &upsertCommentFakeQueries{
		upsertRow: db.UpsertZendeskCommentRow{ID: savedID},
	}
	syncer := newCommentTestSyncer(queries)

	comment := Comment{
		ID:        9999,
		AuthorID:  42,
		Body:      "Recent comment",
		Public:    true,
		CreatedAt: time.Now().Add(-24 * time.Hour),
	}
	author := &User{ID: 42, Email: "alice@example.com", Name: "Alice", Role: "agent"}

	ticketCtx := TicketContext{TicketID: ticketID, CompanyID: companyID}

	_, err := syncer.UpsertCommentFromPayload(context.Background(), ticketCtx, comment, author, 0)
	if err != nil {
		t.Fatalf("UpsertCommentFromPayload returned error: %v", err)
	}

	if len(queries.createJobParams) != 1 {
		t.Fatalf("CreateInteractionJob calls = %d, want 1", len(queries.createJobParams))
	}
	got := queries.createJobParams[0]
	if got.SourceType != "zendesk_comment" {
		t.Errorf("SourceType = %q, want %q", got.SourceType, "zendesk_comment")
	}
	if got.SourceRecordID != savedID {
		t.Errorf("SourceRecordID = %+v, want %+v", got.SourceRecordID, savedID)
	}
	if got.CompanyID != companyID {
		t.Errorf("CompanyID = %+v, want %+v", got.CompanyID, companyID)
	}
}

func TestUpsertCommentFromPayload_SkipsInteractionForOldComment(t *testing.T) {
	ticketBytes := [16]byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	ticketID := pgtype.UUID{Bytes: ticketBytes, Valid: true}
	companyBytes := [16]byte{5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5}
	companyID := pgtype.UUID{Bytes: companyBytes, Valid: true}
	savedBytes := [16]byte{1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2}
	savedID := pgtype.UUID{Bytes: savedBytes, Valid: true}

	queries := &upsertCommentFakeQueries{
		upsertRow: db.UpsertZendeskCommentRow{ID: savedID},
	}
	syncer := newCommentTestSyncer(queries)

	comment := Comment{
		ID:        9999,
		AuthorID:  42,
		Body:      "Old comment",
		Public:    true,
		CreatedAt: time.Now().Add(-400 * 24 * time.Hour),
	}
	author := &User{ID: 42, Email: "alice@example.com", Name: "Alice", Role: "agent"}

	ticketCtx := TicketContext{TicketID: ticketID, CompanyID: companyID}

	_, err := syncer.UpsertCommentFromPayload(context.Background(), ticketCtx, comment, author, 0)
	if err != nil {
		t.Fatalf("UpsertCommentFromPayload returned error: %v", err)
	}

	if len(queries.createJobParams) != 0 {
		t.Errorf("CreateInteractionJob calls = %d, want 0 (comment too old)", len(queries.createJobParams))
	}
}

func TestUpsertCommentFromPayload_SkipsInteractionWhenNoCompany(t *testing.T) {
	ticketBytes := [16]byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	ticketID := pgtype.UUID{Bytes: ticketBytes, Valid: true}
	savedBytes := [16]byte{1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2}
	savedID := pgtype.UUID{Bytes: savedBytes, Valid: true}

	queries := &upsertCommentFakeQueries{
		upsertRow: db.UpsertZendeskCommentRow{ID: savedID},
	}
	syncer := newCommentTestSyncer(queries)

	comment := Comment{
		ID:        9999,
		AuthorID:  42,
		Body:      "No company link",
		Public:    true,
		CreatedAt: time.Now(),
	}
	author := &User{ID: 42, Email: "alice@example.com", Name: "Alice", Role: "agent"}

	// CompanyID intentionally left invalid.
	ticketCtx := TicketContext{TicketID: ticketID}

	_, err := syncer.UpsertCommentFromPayload(context.Background(), ticketCtx, comment, author, 0)
	if err != nil {
		t.Fatalf("UpsertCommentFromPayload returned error: %v", err)
	}

	if len(queries.createJobParams) != 0 {
		t.Errorf("CreateInteractionJob calls = %d, want 0 (no company)", len(queries.createJobParams))
	}
}

// TestUpsertCommentFromPayload_NegativeIndexLeavesColumnNull verifies that
// passing -1 for commentIdx writes pgtype.Int4{Valid: false}, so the
// upsert's COALESCE(EXCLUDED.comment_index, existing) preserves any prior
// index. Webhook callers don't know a comment's position in the thread,
// and a literal 0 would clobber real indices stored by the polling path.
func TestUpsertCommentFromPayload_NegativeIndexLeavesColumnNull(t *testing.T) {
	ticketBytes := [16]byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	ticketID := pgtype.UUID{Bytes: ticketBytes, Valid: true}
	savedBytes := [16]byte{1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2}
	savedID := pgtype.UUID{Bytes: savedBytes, Valid: true}

	queries := &upsertCommentFakeQueries{
		upsertRow: db.UpsertZendeskCommentRow{ID: savedID},
	}
	syncer := newCommentTestSyncer(queries)

	comment := Comment{
		ID:        9999,
		AuthorID:  42,
		Body:      "webhook caller — no index known",
		Public:    true,
		CreatedAt: time.Now(),
	}
	author := &User{ID: 42, Email: "alice@example.com", Name: "Alice", Role: "agent"}

	ticketCtx := TicketContext{TicketID: ticketID}

	_, err := syncer.UpsertCommentFromPayload(context.Background(), ticketCtx, comment, author, -1)
	if err != nil {
		t.Fatalf("UpsertCommentFromPayload returned error: %v", err)
	}

	if len(queries.upsertParams) != 1 {
		t.Fatalf("UpsertZendeskComment calls = %d, want 1", len(queries.upsertParams))
	}
	got := queries.upsertParams[0]
	if got.CommentIndex.Valid {
		t.Errorf("CommentIndex = %+v, want Valid:false so COALESCE preserves existing index", got.CommentIndex)
	}
}

func TestUpsertCommentFromPayload_NilAuthorLeavesFieldsBlank(t *testing.T) {
	ticketBytes := [16]byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	ticketID := pgtype.UUID{Bytes: ticketBytes, Valid: true}
	savedBytes := [16]byte{1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2}
	savedID := pgtype.UUID{Bytes: savedBytes, Valid: true}

	queries := &upsertCommentFakeQueries{
		upsertRow: db.UpsertZendeskCommentRow{ID: savedID},
	}
	syncer := newCommentTestSyncer(queries)

	comment := Comment{
		ID:        9999,
		AuthorID:  42,
		Body:      "no enrichment",
		Public:    false,
		CreatedAt: time.Now(),
	}

	ticketCtx := TicketContext{TicketID: ticketID}

	_, err := syncer.UpsertCommentFromPayload(context.Background(), ticketCtx, comment, nil, 0)
	if err != nil {
		t.Fatalf("UpsertCommentFromPayload returned error: %v", err)
	}

	if len(queries.upsertParams) != 1 {
		t.Fatalf("UpsertZendeskComment calls = %d, want 1", len(queries.upsertParams))
	}
	got := queries.upsertParams[0]

	// AuthorID still comes from the comment payload, even with no enrichment.
	if !got.AuthorID.Valid || got.AuthorID.String != "42" {
		t.Errorf("AuthorID = %+v, want valid 42 (taken from Comment.AuthorID)", got.AuthorID)
	}
	if got.AuthorName.Valid {
		t.Errorf("AuthorName = %+v, want invalid (nil author)", got.AuthorName)
	}
	if got.AuthorEmail.Valid {
		t.Errorf("AuthorEmail = %+v, want invalid (nil author)", got.AuthorEmail)
	}
	if got.AuthorRole.Valid {
		t.Errorf("AuthorRole = %+v, want invalid (nil author)", got.AuthorRole)
	}
}
