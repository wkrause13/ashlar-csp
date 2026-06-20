package tools

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type mockQuerierForAcctConversation struct {
	db.Querier
	activityLog    db.GetActivityLogByIDRow
	activityLogErr error
}

func (m *mockQuerierForAcctConversation) GetGmailEmailByID(ctx context.Context, id pgtype.UUID) (db.GetGmailEmailByIDRow, error) {
	return db.GetGmailEmailByIDRow{}, nil
}

func (m *mockQuerierForAcctConversation) GetGongCallByID(ctx context.Context, id pgtype.UUID) (db.GetGongCallByIDRow, error) {
	return db.GetGongCallByIDRow{}, nil
}

func (m *mockQuerierForAcctConversation) GetTicketByID(ctx context.Context, id pgtype.UUID) (db.GetTicketByIDRow, error) {
	return db.GetTicketByIDRow{}, nil
}

func (m *mockQuerierForAcctConversation) GetTicketByZendeskID(ctx context.Context, ticketID string) (db.GetTicketByZendeskIDRow, error) {
	return db.GetTicketByZendeskIDRow{}, nil
}

func (m *mockQuerierForAcctConversation) GetCalendarEventByID(ctx context.Context, id pgtype.UUID) (db.GetCalendarEventByIDRow, error) {
	return db.GetCalendarEventByIDRow{}, nil
}

func (m *mockQuerierForAcctConversation) GetActivityLogByID(ctx context.Context, id pgtype.UUID) (db.GetActivityLogByIDRow, error) {
	if m.activityLogErr != nil {
		return db.GetActivityLogByIDRow{}, m.activityLogErr
	}
	return m.activityLog, nil
}

func TestGetConversationDetails_ActivityLog(t *testing.T) {
	recordID := "550e8400-e29b-41d4-a716-446655440000"

	handler := NewAcctConversationHandler(&mockQuerierForAcctConversation{
		activityLog: db.GetActivityLogByIDRow{
			Subject:          pgtype.Text{String: "Follow-up with platform team", Valid: true},
			Content:          pgtype.Text{String: "Captured action items and deployment blockers.", Valid: true},
			ActivityTypeName: pgtype.Text{String: "Customer Note", Valid: true},
			CreatedByEmail:   pgtype.Text{String: "csm@example.com", Valid: true},
			ActivityDate:     pgtype.Timestamptz{Time: mustParseTime(t, "2026-03-10T15:04:05Z"), Valid: true},
		},
	}, discardLogger())

	result, err := handler.Execute(context.Background(), &AcctConversationInput{
		CompanyID:  "00000000-0000-0000-0000-000000000001",
		SourceType: "activity_log",
		RecordID:   recordID,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil || result.IsError {
		t.Fatalf("expected successful result, got %+v", result)
	}

	data, ok := result.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("expected map result, got %T", result.Data)
	}

	if got := data["type"]; got != "activity_log" {
		t.Fatalf("type = %v, want activity_log", got)
	}
	subject, ok := data["subject"].(*string)
	if !ok || subject == nil || *subject != "Follow-up with platform team" {
		t.Fatalf("subject = %#v, want %q", data["subject"], "Follow-up with platform team")
	}
	if got := data["createdBy"]; got != "csm@example.com" {
		t.Fatalf("createdBy = %v, want %q", got, "csm@example.com")
	}
}

func mustParseTime(t *testing.T, value string) time.Time {
	t.Helper()

	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("parse time %q: %v", value, err)
	}
	return parsed
}
