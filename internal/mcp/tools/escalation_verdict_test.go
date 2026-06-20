package tools

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type mockSetEscalationVerdictQuerier struct {
	updateErr   error
	updateRow   db.HermesEscalation
	updateCalls []db.SetHermesEscalationVerdictParams
}

func (m *mockSetEscalationVerdictQuerier) SetHermesEscalationVerdict(ctx context.Context, arg db.SetHermesEscalationVerdictParams) (db.HermesEscalation, error) {
	m.updateCalls = append(m.updateCalls, arg)
	if m.updateErr != nil {
		return db.HermesEscalation{}, m.updateErr
	}
	row := m.updateRow
	row.ID = arg.ID
	row.Verdict = arg.Verdict
	row.VerdictComment = arg.VerdictComment
	row.VerdictAt = pgtype.Timestamptz{Time: time.Date(2026, 5, 19, 12, 0, 0, 0, time.UTC), Valid: true}
	return row, nil
}

func TestSetEscalationVerdict_HappyPath(t *testing.T) {
	mock := &mockSetEscalationVerdictQuerier{
		updateRow: db.HermesEscalation{
			BriefingType: "daily-ticket-triage",
			BriefingDate: pgtype.Date{Time: time.Date(2026, 5, 18, 0, 0, 0, 0, time.UTC), Valid: true},
			SignalType:   "churn_risk",
			AccountName:  "Acme Corp",
			Tier1Model:   "claude-haiku-4-5",
			EscalatedAt:  pgtype.Timestamptz{Time: time.Date(2026, 5, 18, 14, 0, 0, 0, time.UTC), Valid: true},
		},
	}
	handler := NewSetEscalationVerdictHandler(mock, nil)

	comment := "Account renewed despite signal."
	result, err := handler.Execute(context.Background(), &SetEscalationVerdictInput{
		ID:      "250518a",
		Verdict: "false_positive",
		Comment: &comment,
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result == nil || result.IsError {
		t.Fatalf("Execute() = %+v, want success", result)
	}
	out, ok := result.Data.(*EscalationOutput)
	if !ok {
		t.Fatalf("result.Data type = %T", result.Data)
	}
	if out.Verdict != "false_positive" {
		t.Fatalf("output verdict = %q", out.Verdict)
	}
	if out.VerdictComment != comment {
		t.Fatalf("output verdictComment = %q", out.VerdictComment)
	}
	if out.VerdictAt == "" {
		t.Fatalf("output verdictAt empty")
	}
	if len(mock.updateCalls) != 1 {
		t.Fatalf("update calls = %d, want 1", len(mock.updateCalls))
	}
	if mock.updateCalls[0].Verdict.String != "false_positive" {
		t.Fatalf("params verdict = %q", mock.updateCalls[0].Verdict.String)
	}
}

func TestSetEscalationVerdict_NotFound(t *testing.T) {
	mock := &mockSetEscalationVerdictQuerier{updateErr: pgx.ErrNoRows}
	handler := NewSetEscalationVerdictHandler(mock, nil)
	result, err := handler.Execute(context.Background(), &SetEscalationVerdictInput{
		ID:      "missing",
		Verdict: "valid",
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("Execute() = %+v, want error", result)
	}
	if result.Error != "escalation not found: missing" {
		t.Fatalf("error = %q", result.Error)
	}
}

func TestSetEscalationVerdict_Validation(t *testing.T) {
	tests := []struct {
		name    string
		input   *SetEscalationVerdictInput
		wantErr string
	}{
		{name: "nil", input: nil, wantErr: "input is required"},
		{name: "empty id", input: &SetEscalationVerdictInput{Verdict: "valid"}, wantErr: "id is required"},
		{name: "empty verdict", input: &SetEscalationVerdictInput{ID: "abc"}, wantErr: "verdict is required"},
		{name: "bad verdict", input: &SetEscalationVerdictInput{ID: "abc", Verdict: "ok"}, wantErr: "invalid verdict"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockSetEscalationVerdictQuerier{}
			handler := NewSetEscalationVerdictHandler(mock, nil)
			result, err := handler.Execute(context.Background(), tt.input)
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if result == nil || !result.IsError {
				t.Fatalf("Execute() = %+v, want tool error %q", result, tt.wantErr)
			}
			if result.Error != tt.wantErr {
				t.Fatalf("error = %q, want %q", result.Error, tt.wantErr)
			}
			if len(mock.updateCalls) != 0 {
				t.Fatalf("expected no update calls, got %d", len(mock.updateCalls))
			}
		})
	}
}

func TestSetEscalationVerdict_GenericDBError(t *testing.T) {
	mock := &mockSetEscalationVerdictQuerier{updateErr: errors.New("boom")}
	handler := NewSetEscalationVerdictHandler(mock, nil)
	result, err := handler.Execute(context.Background(), &SetEscalationVerdictInput{
		ID:      "abc",
		Verdict: "useful",
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("expected error result")
	}
	if result.Error != "Failed to set escalation verdict" {
		t.Fatalf("error = %q", result.Error)
	}
}
