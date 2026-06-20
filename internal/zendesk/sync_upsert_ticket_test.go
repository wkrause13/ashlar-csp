package zendesk

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// upsertTicketFakeQueries embeds db.Querier so it satisfies the interface but
// only implements the single method used by UpsertTicketFromPayload. Any other
// query call panics, which surfaces drift.
type upsertTicketFakeQueries struct {
	db.Querier

	gotParams db.UpsertZendeskTicketParams
	row       db.UpsertZendeskTicketRow
	upsertErr error
	calls     int
}

func (q *upsertTicketFakeQueries) UpsertZendeskTicket(_ context.Context, arg db.UpsertZendeskTicketParams) (db.UpsertZendeskTicketRow, error) {
	q.calls++
	q.gotParams = arg
	if q.upsertErr != nil {
		return db.UpsertZendeskTicketRow{}, q.upsertErr
	}
	row := q.row
	// Echo through the company id so the returned row reflects what would
	// have been written (helps assert end-to-end linkage).
	row.CompanyID = arg.CompanyID
	return row, nil
}

// upsertTicketFakeClient is a ZendeskClient stub that only supplies the
// subdomain (used to build the ticket URL). All other API calls panic via the
// embedded mockDownloadClient defaults.
type upsertTicketFakeClient struct {
	mockDownloadClient
}

func (c *upsertTicketFakeClient) GetSubdomain() string { return "examplecorp" }

func boolJSON(b bool) json.RawMessage {
	if b {
		return json.RawMessage("true")
	}
	return json.RawMessage("false")
}

func TestUpsertTicketFromPayload_PopulatesAllFields(t *testing.T) {
	companyBytes := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	companyID := pgtype.UUID{Bytes: companyBytes, Valid: true}

	rowBytes := [16]byte{0xaa, 0xbb, 0xcc, 0xdd, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	rowID := pgtype.UUID{Bytes: rowBytes, Valid: true}

	queries := &upsertTicketFakeQueries{
		row: db.UpsertZendeskTicketRow{ID: rowID},
	}
	client := &upsertTicketFakeClient{}

	syncer := &Syncer{
		client:  client,
		queries: queries,
		logger:  quietLogger(),
	}
	syncer.SetDomainLookup(&DomainLookup{
		domainToCompany: map[string]pgtype.UUID{"example.com": companyID},
		companyNames:    map[string]string{formatUUIDBytes(companyBytes): "Example Corp"},
		companyTypes:    map[string]string{},
	})

	assigneeID := int64(987)
	orgID := int64(555)
	createdAt := time.Date(2026, 5, 14, 12, 0, 0, 0, time.UTC)
	updatedAt := createdAt.Add(time.Hour)

	ticket := Ticket{
		ID:             12345,
		Subject:        "Help me!",
		Description:    "Things are broken.",
		Status:         "open",
		Priority:       "high",
		RequesterID:    111,
		AssigneeID:     &assigneeID,
		OrganizationID: &orgID,
		Tags:           []string{"urgent", "production"},
		CustomFields: []CustomField{
			{ID: MigrationRelatedFieldID, Value: boolJSON(true)},
		},
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}
	requester := &User{ID: 111, Email: "alice@example.com", Name: "Alice"}
	assignee := &User{ID: 987, Email: "bob@solo.io", Name: "Bob"}
	org := &Organization{ID: 555, Name: "Example Corp", DomainNames: []string{"example.com"}}

	row, ticketCtx, err := syncer.UpsertTicketFromPayload(context.Background(), ticket, requester, assignee, org)
	if err != nil {
		t.Fatalf("UpsertTicketFromPayload returned error: %v", err)
	}

	if queries.calls != 1 {
		t.Fatalf("UpsertZendeskTicket calls = %d, want 1", queries.calls)
	}

	got := queries.gotParams

	if got.TicketID != "12345" {
		t.Errorf("TicketID = %q, want %q", got.TicketID, "12345")
	}
	if !got.IsMigrationRelated.Valid || !got.IsMigrationRelated.Bool {
		t.Errorf("IsMigrationRelated = %+v, want {Bool:true Valid:true}", got.IsMigrationRelated)
	}
	if got.RequesterEmail.String != "alice@example.com" || !got.RequesterEmail.Valid {
		t.Errorf("RequesterEmail = %+v, want alice@example.com (valid)", got.RequesterEmail)
	}
	if got.RequesterName.String != "Alice" || !got.RequesterName.Valid {
		t.Errorf("RequesterName = %+v, want Alice (valid)", got.RequesterName)
	}
	if got.AssigneeName.String != "Bob" || !got.AssigneeName.Valid {
		t.Errorf("AssigneeName = %+v, want Bob (valid)", got.AssigneeName)
	}
	if got.OrganizationID.String != "555" || !got.OrganizationID.Valid {
		t.Errorf("OrganizationID = %+v, want 555 (valid)", got.OrganizationID)
	}
	if got.OrganizationName.String != "Example Corp" || !got.OrganizationName.Valid {
		t.Errorf("OrganizationName = %+v, want Example Corp (valid)", got.OrganizationName)
	}
	if got.CompanyID != companyID {
		t.Errorf("CompanyID = %+v, want %+v (from org domain match)", got.CompanyID, companyID)
	}
	if got.Url.String != "https://examplecorp.zendesk.com/agent/tickets/12345" {
		t.Errorf("Url = %q, want zendesk agent URL", got.Url.String)
	}

	if ticketCtx.TicketID != rowID {
		t.Errorf("ticketCtx.TicketID = %+v, want %+v (from upsert row)", ticketCtx.TicketID, rowID)
	}
	if !ticketCtx.CompanyID.Valid || ticketCtx.CompanyID != companyID {
		t.Errorf("ticketCtx.CompanyID = %+v, want %+v", ticketCtx.CompanyID, companyID)
	}
	if ticketCtx.TicketSubject != "Help me!" {
		t.Errorf("ticketCtx.TicketSubject = %q, want %q", ticketCtx.TicketSubject, "Help me!")
	}

	if row.ID != rowID {
		t.Errorf("returned row ID = %+v, want %+v", row.ID, rowID)
	}
}

func TestUpsertTicketFromPayload_FallsBackToEmailDomain(t *testing.T) {
	companyBytes := [16]byte{9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9}
	companyID := pgtype.UUID{Bytes: companyBytes, Valid: true}

	queries := &upsertTicketFakeQueries{}
	client := &upsertTicketFakeClient{}

	syncer := &Syncer{
		client:  client,
		queries: queries,
		logger:  quietLogger(),
	}
	syncer.SetDomainLookup(&DomainLookup{
		// Only customer.com is registered — org domain "other.com" won't match.
		domainToCompany: map[string]pgtype.UUID{"customer.com": companyID},
		companyNames:    map[string]string{},
		companyTypes:    map[string]string{},
	})

	orgID := int64(42)
	ticket := Ticket{
		ID:             7777,
		Status:         "new",
		RequesterID:    111,
		OrganizationID: &orgID,
	}
	requester := &User{ID: 111, Email: "user@customer.com", Name: "Charlie"}
	org := &Organization{ID: 42, Name: "Other Org", DomainNames: []string{"other.com"}}

	_, ticketCtx, err := syncer.UpsertTicketFromPayload(context.Background(), ticket, requester, nil, org)
	if err != nil {
		t.Fatalf("UpsertTicketFromPayload returned error: %v", err)
	}

	if !ticketCtx.CompanyID.Valid || ticketCtx.CompanyID != companyID {
		t.Errorf("ticketCtx.CompanyID = %+v, want %+v (email-domain fallback)", ticketCtx.CompanyID, companyID)
	}
	if queries.gotParams.CompanyID != companyID {
		t.Errorf("upsert params CompanyID = %+v, want %+v", queries.gotParams.CompanyID, companyID)
	}
}

func TestUpsertTicketFromPayload_NilLookupsLeaveFieldsBlank(t *testing.T) {
	queries := &upsertTicketFakeQueries{}
	client := &upsertTicketFakeClient{}

	syncer := &Syncer{
		client:  client,
		queries: queries,
		logger:  quietLogger(),
	}
	syncer.SetDomainLookup(&DomainLookup{
		domainToCompany: map[string]pgtype.UUID{},
		companyNames:    map[string]string{},
		companyTypes:    map[string]string{},
	})

	ticket := Ticket{
		ID:          1,
		Status:      "new",
		RequesterID: 1,
	}

	_, ticketCtx, err := syncer.UpsertTicketFromPayload(context.Background(), ticket, nil, nil, nil)
	if err != nil {
		t.Fatalf("UpsertTicketFromPayload returned error: %v", err)
	}

	got := queries.gotParams
	if got.RequesterEmail.Valid || got.RequesterName.Valid {
		t.Errorf("expected requester fields invalid when User is nil, got %+v / %+v",
			got.RequesterEmail, got.RequesterName)
	}
	if got.AssigneeName.Valid {
		t.Errorf("expected AssigneeName invalid when assignee nil, got %+v", got.AssigneeName)
	}
	if got.OrganizationID.Valid || got.OrganizationName.Valid {
		t.Errorf("expected org fields invalid when org nil, got %+v / %+v",
			got.OrganizationID, got.OrganizationName)
	}
	if got.IsMigrationRelated.Valid {
		t.Errorf("expected IsMigrationRelated invalid when custom field absent, got %+v",
			got.IsMigrationRelated)
	}
	if ticketCtx.CompanyID.Valid {
		t.Errorf("expected ticketCtx.CompanyID invalid with no match, got %+v", ticketCtx.CompanyID)
	}
}
