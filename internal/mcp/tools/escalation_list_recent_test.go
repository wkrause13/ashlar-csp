package tools

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type mockListRecentEscalationsQuerier struct {
	listErr error
	rows    []db.HermesEscalation
	lastArg db.ListRecentHermesEscalationsParams
	calls   int
}

func (m *mockListRecentEscalationsQuerier) ListRecentHermesEscalations(ctx context.Context, arg db.ListRecentHermesEscalationsParams) ([]db.HermesEscalation, error) {
	m.calls++
	m.lastArg = arg
	if m.listErr != nil {
		return nil, m.listErr
	}
	return m.rows, nil
}

func TestListRecentEscalations_Defaults(t *testing.T) {
	mock := &mockListRecentEscalationsQuerier{rows: nil}
	handler := NewListRecentEscalationsHandler(mock, nil)
	result, err := handler.Execute(context.Background(), nil)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result == nil || result.IsError {
		t.Fatalf("Execute() = %+v, want success", result)
	}
	if mock.lastArg.Days != 60 {
		t.Fatalf("days = %d, want 60", mock.lastArg.Days)
	}
	if mock.lastArg.Lim != 50 {
		t.Fatalf("lim = %d, want 50", mock.lastArg.Lim)
	}
	if mock.lastArg.WithVerdictOnly {
		t.Fatalf("withVerdictOnly = true, want false")
	}
	out := result.Data.(*ListRecentEscalationsOutput)
	if out.TotalCount != 0 {
		t.Fatalf("totalCount = %d", out.TotalCount)
	}
	if out.Escalations == nil {
		t.Fatalf("escalations slice is nil, want empty slice")
	}
}

func TestListRecentEscalations_ClampsBounds(t *testing.T) {
	mock := &mockListRecentEscalationsQuerier{}
	handler := NewListRecentEscalationsHandler(mock, nil)
	days := 9999
	limit := 9999
	_, err := handler.Execute(context.Background(), &ListRecentEscalationsInput{
		Days:            &days,
		Limit:           &limit,
		WithVerdictOnly: true,
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if mock.lastArg.Days != 365 {
		t.Fatalf("days clamp = %d, want 365", mock.lastArg.Days)
	}
	if mock.lastArg.Lim != 200 {
		t.Fatalf("limit clamp = %d, want 200", mock.lastArg.Lim)
	}
	if !mock.lastArg.WithVerdictOnly {
		t.Fatalf("withVerdictOnly = false, want true")
	}
}

func TestListRecentEscalations_ClampsLowBounds(t *testing.T) {
	mock := &mockListRecentEscalationsQuerier{}
	handler := NewListRecentEscalationsHandler(mock, nil)
	days := 0
	limit := -5
	_, err := handler.Execute(context.Background(), &ListRecentEscalationsInput{
		Days:  &days,
		Limit: &limit,
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if mock.lastArg.Days != 1 {
		t.Fatalf("days lower bound = %d, want 1", mock.lastArg.Days)
	}
	if mock.lastArg.Lim != 1 {
		t.Fatalf("limit lower bound = %d, want 1", mock.lastArg.Lim)
	}
}

func TestListRecentEscalations_ReturnsRows(t *testing.T) {
	when := time.Date(2026, 5, 18, 14, 0, 0, 0, time.UTC)
	accountID := mustScanUUID(t, "11111111-1111-1111-1111-111111111111")
	mock := &mockListRecentEscalationsQuerier{
		rows: []db.HermesEscalation{
			{
				ID:            "250518a",
				BriefingType:  "daily-ticket-triage",
				BriefingDate:  pgtype.Date{Time: when, Valid: true},
				SignalType:    "churn_risk",
				SignalPayload: []byte(`{"tickets":["Z-1"]}`),
				AccountID:     accountID,
				AccountName:   "Acme Corp",
				Tier1Model:    "claude-haiku-4-5",
				EscalatedAt:   pgtype.Timestamptz{Time: when, Valid: true},
				Verdict:       pgtype.Text{String: "valid", Valid: true},
				VerdictAt:     pgtype.Timestamptz{Time: when.Add(24 * time.Hour), Valid: true},
			},
			{
				ID:            "250517a",
				BriefingType:  "weekly-cadence-brief",
				BriefingDate:  pgtype.Date{Time: when.Add(-24 * time.Hour), Valid: true},
				SignalType:    "renewal_at_risk",
				SignalPayload: []byte(`{}`),
				AccountName:   "Other Co",
				Tier1Model:    "claude-haiku-4-5",
				EscalatedAt:   pgtype.Timestamptz{Time: when.Add(-24 * time.Hour), Valid: true},
			},
		},
	}
	handler := NewListRecentEscalationsHandler(mock, nil)
	result, err := handler.Execute(context.Background(), &ListRecentEscalationsInput{})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	out := result.Data.(*ListRecentEscalationsOutput)
	if out.TotalCount != 2 {
		t.Fatalf("totalCount = %d, want 2", out.TotalCount)
	}
	if out.Escalations[0].Verdict != "valid" {
		t.Fatalf("first verdict = %q", out.Escalations[0].Verdict)
	}
	if out.Escalations[0].AccountID != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("first accountId = %q", out.Escalations[0].AccountID)
	}
	if out.Escalations[1].AccountID != "" {
		t.Fatalf("second accountId = %q, want empty", out.Escalations[1].AccountID)
	}
}

func TestListRecentEscalations_DBError(t *testing.T) {
	mock := &mockListRecentEscalationsQuerier{listErr: errors.New("boom")}
	handler := NewListRecentEscalationsHandler(mock, nil)
	result, err := handler.Execute(context.Background(), nil)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("Execute() = %+v, want error", result)
	}
	if result.Error != "Failed to list recent escalations" {
		t.Fatalf("error = %q", result.Error)
	}
}
