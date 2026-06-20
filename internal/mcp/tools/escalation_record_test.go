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

type mockRecordEscalationQuerier struct {
	recordErr  error
	resolveErr error
	resolved   pgtype.UUID

	// dedupRow / dedupErr drive FindRecentDuplicateEscalation responses.
	// When dedupErr is nil and dedupRow has a non-empty ID, the mock
	// returns the row (dedup hit); when dedupErr is pgx.ErrNoRows the
	// mock simulates a no-match probe.
	dedupRow    db.HermesEscalation
	dedupErr    error
	dedupParams db.FindRecentDuplicateEscalationParams
	dedupCalled bool

	recordParams  db.RecordHermesEscalationParams
	resolveCalls  []string
	recordCalled  bool
	resolveCalled bool
}

func (m *mockRecordEscalationQuerier) RecordHermesEscalation(ctx context.Context, arg db.RecordHermesEscalationParams) (db.HermesEscalation, error) {
	m.recordCalled = true
	m.recordParams = arg
	if m.recordErr != nil {
		return db.HermesEscalation{}, m.recordErr
	}
	return db.HermesEscalation{
		ID:             arg.ID,
		BriefingType:   arg.BriefingType,
		BriefingDate:   arg.BriefingDate,
		SignalType:     arg.SignalType,
		SignalPayload:  arg.SignalPayload,
		AccountID:      arg.AccountID,
		AccountName:    arg.AccountName,
		OwningCsm:      arg.OwningCsm,
		Tier1Model:     arg.Tier1Model,
		Tier2Model:     arg.Tier2Model,
		Tier2Summary:   arg.Tier2Summary,
		EscalatedAt:    pgtype.Timestamptz{Time: time.Date(2026, 5, 18, 14, 0, 0, 0, time.UTC), Valid: true},
		Verdict:        pgtype.Text{},
		VerdictComment: pgtype.Text{},
		VerdictAt:      pgtype.Timestamptz{},
	}, nil
}

func (m *mockRecordEscalationQuerier) ResolveCompanyNameToID(ctx context.Context, name string) (pgtype.UUID, error) {
	m.resolveCalled = true
	m.resolveCalls = append(m.resolveCalls, name)
	if m.resolveErr != nil {
		return pgtype.UUID{}, m.resolveErr
	}
	return m.resolved, nil
}

func (m *mockRecordEscalationQuerier) FindRecentDuplicateEscalation(ctx context.Context, arg db.FindRecentDuplicateEscalationParams) (db.HermesEscalation, error) {
	m.dedupCalled = true
	m.dedupParams = arg
	if m.dedupErr != nil {
		return db.HermesEscalation{}, m.dedupErr
	}
	return m.dedupRow, nil
}

func TestRecordEscalation_HappyPath(t *testing.T) {
	resolved := mustScanUUID(t, "11111111-1111-1111-1111-111111111111")
	mock := &mockRecordEscalationQuerier{resolved: resolved}
	handler := NewRecordEscalationHandler(mock, nil)
	handler.now = func() time.Time { return time.Date(2026, 5, 18, 0, 0, 0, 0, time.UTC) }

	owningCSM := "william@solo.io"
	tier2Model := "claude-sonnet-4-7"
	tier2Summary := "ARR at risk; multiple P1 tickets unresolved."

	result, err := handler.Execute(context.Background(), &RecordEscalationInput{
		ID:            "250518a",
		BriefingType:  "daily-ticket-triage",
		BriefingDate:  "2026-05-18",
		SignalType:    "churn_risk",
		SignalPayload: map[string]any{"tickets": []any{"Z-1", "Z-2"}, "sentiment_avg_30d": -0.32},
		AccountName:   "Acme Corp",
		OwningCSM:     &owningCSM,
		Tier1Model:    "claude-haiku-4-5",
		Tier2Model:    &tier2Model,
		Tier2Summary:  &tier2Summary,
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
	if out.ID != "250518a" {
		t.Fatalf("output id = %q", out.ID)
	}
	if out.AccountID != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("output accountId = %q", out.AccountID)
	}
	if out.BriefingDate != "2026-05-18" {
		t.Fatalf("output briefingDate = %q", out.BriefingDate)
	}
	if out.SignalType != "churn_risk" {
		t.Fatalf("output signalType = %q", out.SignalType)
	}
	if out.Tier2Model != "claude-sonnet-4-7" {
		t.Fatalf("output tier2Model = %q", out.Tier2Model)
	}
	if out.SignalPayload["sentiment_avg_30d"] == nil {
		t.Fatalf("output signalPayload missing sentiment_avg_30d")
	}
	if !mock.resolveCalled {
		t.Fatalf("resolve not called")
	}
	if !mock.recordCalled {
		t.Fatalf("record not called")
	}
	if !mock.recordParams.AccountID.Valid {
		t.Fatalf("expected resolved account id, got NULL")
	}
}

func TestRecordEscalation_ResolveMissLeavesAccountIDNull(t *testing.T) {
	mock := &mockRecordEscalationQuerier{resolveErr: errors.New("no rows")}
	handler := NewRecordEscalationHandler(mock, nil)
	handler.now = func() time.Time { return time.Date(2026, 5, 18, 0, 0, 0, 0, time.UTC) }

	result, err := handler.Execute(context.Background(), &RecordEscalationInput{
		ID:           "250518b",
		BriefingType: "weekly-cadence-brief",
		SignalType:   "dormant",
		AccountName:  "Mystery Account",
		Tier1Model:   "claude-haiku-4-5",
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result == nil || result.IsError {
		t.Fatalf("Execute() = %+v, want success", result)
	}
	if mock.recordParams.AccountID.Valid {
		t.Fatalf("expected NULL account id on resolve miss, got %+v", mock.recordParams.AccountID)
	}
	out := result.Data.(*EscalationOutput)
	if out.AccountID != "" {
		t.Fatalf("output accountId = %q, want empty", out.AccountID)
	}
	if out.BriefingDate != "2026-05-18" {
		t.Fatalf("briefingDate default = %q", out.BriefingDate)
	}
}

func TestRecordEscalation_ValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		input   *RecordEscalationInput
		wantErr string
	}{
		{
			name:    "nil input",
			input:   nil,
			wantErr: "input is required",
		},
		{
			name: "empty id",
			input: &RecordEscalationInput{
				BriefingType: "daily-ticket-triage",
				SignalType:   "churn_risk",
				AccountName:  "Acme",
				Tier1Model:   "claude-haiku-4-5",
			},
			wantErr: "id is required",
		},
		{
			name: "invalid briefing_type",
			input: &RecordEscalationInput{
				ID:           "abc",
				BriefingType: "annual-review",
				SignalType:   "churn_risk",
				AccountName:  "Acme",
				Tier1Model:   "claude-haiku-4-5",
			},
			wantErr: "invalid briefing_type",
		},
		{
			name: "invalid signal_type",
			input: &RecordEscalationInput{
				ID:           "abc",
				BriefingType: "daily-ticket-triage",
				SignalType:   "happy_path",
				AccountName:  "Acme",
				Tier1Model:   "claude-haiku-4-5",
			},
			wantErr: "invalid signal_type",
		},
		{
			name: "empty account_name",
			input: &RecordEscalationInput{
				ID:           "abc",
				BriefingType: "daily-ticket-triage",
				SignalType:   "churn_risk",
				Tier1Model:   "claude-haiku-4-5",
			},
			wantErr: "account_name is required",
		},
		{
			name: "empty tier1_model",
			input: &RecordEscalationInput{
				ID:           "abc",
				BriefingType: "daily-ticket-triage",
				SignalType:   "churn_risk",
				AccountName:  "Acme",
			},
			wantErr: "tier1_model is required",
		},
		{
			name: "invalid briefing_date",
			input: &RecordEscalationInput{
				ID:           "abc",
				BriefingType: "daily-ticket-triage",
				BriefingDate: "05/18/2026",
				SignalType:   "churn_risk",
				AccountName:  "Acme",
				Tier1Model:   "claude-haiku-4-5",
			},
			wantErr: "invalid briefing_date (expected YYYY-MM-DD)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockRecordEscalationQuerier{}
			handler := NewRecordEscalationHandler(mock, nil)
			handler.now = func() time.Time { return time.Date(2026, 5, 18, 0, 0, 0, 0, time.UTC) }
			result, err := handler.Execute(context.Background(), tt.input)
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if result == nil || !result.IsError {
				t.Fatalf("Execute() = %+v, want tool error %q", result, tt.wantErr)
			}
			if result.Error != tt.wantErr {
				t.Fatalf("tool error = %q, want %q", result.Error, tt.wantErr)
			}
			if mock.recordCalled {
				t.Fatalf("record called despite validation error")
			}
		})
	}
}

func TestRecordEscalation_RecordError(t *testing.T) {
	mock := &mockRecordEscalationQuerier{recordErr: errors.New("boom")}
	handler := NewRecordEscalationHandler(mock, nil)
	handler.now = func() time.Time { return time.Date(2026, 5, 18, 0, 0, 0, 0, time.UTC) }

	result, err := handler.Execute(context.Background(), &RecordEscalationInput{
		ID:           "250518c",
		BriefingType: "daily-ticket-triage",
		SignalType:   "churn_risk",
		AccountName:  "Acme",
		Tier1Model:   "claude-haiku-4-5",
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("Execute() = %+v, want error", result)
	}
	if result.Error != "Failed to record escalation" {
		t.Fatalf("error = %q", result.Error)
	}
}

// baseDedupInput builds a minimal valid RecordEscalationInput for a given id
// with dedup_within_seconds wired up; tests adjust fields they care about.
func baseDedupInput(id string, dedupSec int) *RecordEscalationInput {
	in := &RecordEscalationInput{
		ID:           id,
		BriefingType: "daily-ticket-triage",
		SignalType:   "churn_risk",
		AccountName:  "Cellebrite",
		Tier1Model:   "claude-haiku-4-5",
	}
	if dedupSec > 0 {
		in.DedupWithinSeconds = ptrInt(dedupSec)
	}
	return in
}

// priorHermesRow fabricates a stored hermes_escalations row for the dedup
// mock to return; verdict/verdictAt configure which branch of the dedup
// predicate the row would satisfy on a live DB.
func priorHermesRow(id string, accountID pgtype.UUID, escalatedAt time.Time, verdict string, verdictAt time.Time) db.HermesEscalation {
	row := db.HermesEscalation{
		ID:            id,
		BriefingType:  "daily-ticket-triage",
		BriefingDate:  pgtype.Date{Time: escalatedAt, Valid: true},
		SignalType:    "churn_risk",
		SignalPayload: []byte("{}"),
		AccountID:     accountID,
		AccountName:   "Cellebrite",
		Tier1Model:    "claude-haiku-4-5",
		EscalatedAt:   pgtype.Timestamptz{Time: escalatedAt, Valid: true},
	}
	if verdict != "" {
		row.Verdict = pgtype.Text{String: verdict, Valid: true}
		row.VerdictAt = pgtype.Timestamptz{Time: verdictAt, Valid: true}
	}
	return row
}

func TestRecordEscalation_DedupZeroIsStraightInsert(t *testing.T) {
	resolved := mustScanUUID(t, "22222222-2222-2222-2222-222222222222")
	mock := &mockRecordEscalationQuerier{resolved: resolved}
	handler := NewRecordEscalationHandler(mock, nil)
	handler.now = func() time.Time { return time.Date(2026, 5, 18, 18, 0, 0, 0, time.UTC) }

	// DedupWithinSeconds explicitly 0 -> behaves identically to nil.
	result, err := handler.Execute(context.Background(), baseDedupInput("250518z", 0))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result == nil || result.IsError {
		t.Fatalf("Execute() = %+v, want success", result)
	}
	if mock.dedupCalled {
		t.Fatalf("dedup probe should be skipped when dedup_within_seconds is 0")
	}
	if !mock.recordCalled {
		t.Fatalf("expected straight INSERT when dedup_within_seconds is 0")
	}
	out := result.Data.(*EscalationOutput)
	if out.Duplicate {
		t.Fatalf("expected Duplicate=false on straight INSERT")
	}
}

func TestRecordEscalation_DedupSuppressesUnverdictedWithinWindow(t *testing.T) {
	resolved := mustScanUUID(t, "33333333-3333-3333-3333-333333333333")
	now := time.Date(2026, 5, 18, 18, 0, 0, 0, time.UTC)
	prior := priorHermesRow("250518a", resolved, now.Add(-1*time.Hour), "", time.Time{})
	mock := &mockRecordEscalationQuerier{
		resolved: resolved,
		dedupRow: prior,
	}
	handler := NewRecordEscalationHandler(mock, nil)
	handler.now = func() time.Time { return now }

	result, err := handler.Execute(context.Background(), baseDedupInput("250518b", 4*60*60))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result == nil || result.IsError {
		t.Fatalf("Execute() = %+v, want success", result)
	}
	if !mock.dedupCalled {
		t.Fatalf("expected dedup probe")
	}
	if mock.recordCalled {
		t.Fatalf("expected dedup suppression; record should NOT be called")
	}
	out := result.Data.(*EscalationOutput)
	if !out.Duplicate {
		t.Fatalf("expected Duplicate=true on dedup hit")
	}
	if out.ID != prior.ID {
		t.Fatalf("expected prior id %q in output, got %q", prior.ID, out.ID)
	}
	if mock.dedupParams.DedupWithinSeconds != 4*60*60 {
		t.Fatalf("dedupWithinSeconds wired through = %d", mock.dedupParams.DedupWithinSeconds)
	}
	if mock.dedupParams.SignalType != "churn_risk" {
		t.Fatalf("dedup signal_type = %q", mock.dedupParams.SignalType)
	}
	if !mock.dedupParams.AccountID.Valid {
		t.Fatalf("dedup account_id should be valid")
	}
}

func TestRecordEscalation_DedupOutsideWindowInserts(t *testing.T) {
	// Beyond the seconds window AND no false_positive verdict -> the mock
	// returns pgx.ErrNoRows (mirroring what the DB would return) and the
	// handler should fall through to INSERT.
	resolved := mustScanUUID(t, "44444444-4444-4444-4444-444444444444")
	mock := &mockRecordEscalationQuerier{
		resolved: resolved,
		dedupErr: pgx.ErrNoRows,
	}
	handler := NewRecordEscalationHandler(mock, nil)
	handler.now = func() time.Time { return time.Date(2026, 5, 18, 18, 0, 0, 0, time.UTC) }

	result, err := handler.Execute(context.Background(), baseDedupInput("250518c", 4*60*60))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result == nil || result.IsError {
		t.Fatalf("Execute() = %+v, want success", result)
	}
	if !mock.dedupCalled {
		t.Fatalf("expected dedup probe")
	}
	if !mock.recordCalled {
		t.Fatalf("expected INSERT when dedup probe returns no rows")
	}
	out := result.Data.(*EscalationOutput)
	if out.Duplicate {
		t.Fatalf("Duplicate should be false on cache miss")
	}
}

func TestRecordEscalation_DedupFalsePositiveWithin14DaysSuppresses(t *testing.T) {
	resolved := mustScanUUID(t, "55555555-5555-5555-5555-555555555555")
	now := time.Date(2026, 5, 18, 18, 0, 0, 0, time.UTC)
	// A row marked false_positive 3 days ago — outside the 4h seconds window,
	// but the 14-day false_positive rule should still suppress.
	prior := priorHermesRow("250515x", resolved, now.Add(-72*time.Hour), "false_positive", now.Add(-72*time.Hour))
	mock := &mockRecordEscalationQuerier{
		resolved: resolved,
		dedupRow: prior,
	}
	handler := NewRecordEscalationHandler(mock, nil)
	handler.now = func() time.Time { return now }

	result, err := handler.Execute(context.Background(), baseDedupInput("250518d", 4*60*60))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result == nil || result.IsError {
		t.Fatalf("Execute() = %+v, want success", result)
	}
	if mock.recordCalled {
		t.Fatalf("expected suppression of repeat false_positive within 14 days")
	}
	out := result.Data.(*EscalationOutput)
	if !out.Duplicate {
		t.Fatalf("expected Duplicate=true on false_positive dedup hit")
	}
	if out.Verdict != "false_positive" {
		t.Fatalf("expected verdict false_positive on returned prior row, got %q", out.Verdict)
	}
}

func TestRecordEscalation_DedupValidVerdictDoesNotSuppress(t *testing.T) {
	// Only verdict IS NULL or verdict = 'false_positive' triggers dedup.
	// A 'valid' verdict in the same window must not suppress — the DB query
	// would return no rows. Simulate that with pgx.ErrNoRows.
	resolved := mustScanUUID(t, "66666666-6666-6666-6666-666666666666")
	mock := &mockRecordEscalationQuerier{
		resolved: resolved,
		dedupErr: pgx.ErrNoRows,
	}
	handler := NewRecordEscalationHandler(mock, nil)
	handler.now = func() time.Time { return time.Date(2026, 5, 18, 18, 0, 0, 0, time.UTC) }

	result, err := handler.Execute(context.Background(), baseDedupInput("250518e", 4*60*60))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result == nil || result.IsError {
		t.Fatalf("Execute() = %+v, want success", result)
	}
	if !mock.dedupCalled {
		t.Fatalf("expected dedup probe to run")
	}
	if !mock.recordCalled {
		t.Fatalf("expected INSERT when prior verdict is 'valid' (no dedup match)")
	}
}

func TestRecordEscalation_DedupSkippedWhenAccountUnresolved(t *testing.T) {
	// Unresolved account_id (NULL) must not trigger dedup, even when the
	// caller asks for it. Straight INSERT, like today.
	mock := &mockRecordEscalationQuerier{resolveErr: errors.New("no rows")}
	handler := NewRecordEscalationHandler(mock, nil)
	handler.now = func() time.Time { return time.Date(2026, 5, 18, 18, 0, 0, 0, time.UTC) }

	result, err := handler.Execute(context.Background(), baseDedupInput("250518f", 4*60*60))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result == nil || result.IsError {
		t.Fatalf("Execute() = %+v, want success", result)
	}
	if mock.dedupCalled {
		t.Fatalf("dedup probe must NOT run when account_id is NULL")
	}
	if !mock.recordCalled {
		t.Fatalf("expected INSERT when account_id is NULL even with dedup requested")
	}
	if mock.recordParams.AccountID.Valid {
		t.Fatalf("expected NULL account_id on unresolved name")
	}
}
