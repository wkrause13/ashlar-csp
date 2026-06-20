package triggers

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// mockQuerier implements db.Querier for testing StateTracker
type mockQuerier struct {
	db.Querier // Embed to satisfy interface, panic on unimplemented methods

	getEntityStateFunc         func(ctx context.Context, arg db.GetEntityStateParams) (db.TriggerEntityState, error)
	upsertEntityStateFunc      func(ctx context.Context, arg db.UpsertEntityStateParams) error
	resetUnmatchedEntitiesFunc func(ctx context.Context, arg db.ResetUnmatchedEntitiesParams) error
	listMatchedEntityIDsFunc   func(ctx context.Context, triggerID pgtype.UUID) ([]pgtype.UUID, error)
	deleteEntityStateFunc      func(ctx context.Context, triggerID pgtype.UUID) error
}

func (m *mockQuerier) GetEntityState(ctx context.Context, arg db.GetEntityStateParams) (db.TriggerEntityState, error) {
	if m.getEntityStateFunc != nil {
		return m.getEntityStateFunc(ctx, arg)
	}
	return db.TriggerEntityState{}, pgx.ErrNoRows
}

func (m *mockQuerier) UpsertEntityState(ctx context.Context, arg db.UpsertEntityStateParams) error {
	if m.upsertEntityStateFunc != nil {
		return m.upsertEntityStateFunc(ctx, arg)
	}
	return nil
}

func (m *mockQuerier) ResetUnmatchedEntities(ctx context.Context, arg db.ResetUnmatchedEntitiesParams) error {
	if m.resetUnmatchedEntitiesFunc != nil {
		return m.resetUnmatchedEntitiesFunc(ctx, arg)
	}
	return nil
}

func (m *mockQuerier) ListMatchedEntityIDs(ctx context.Context, triggerID pgtype.UUID) ([]pgtype.UUID, error) {
	if m.listMatchedEntityIDsFunc != nil {
		return m.listMatchedEntityIDsFunc(ctx, triggerID)
	}
	return nil, nil
}

func (m *mockQuerier) DeleteEntityStateByTrigger(ctx context.Context, triggerID pgtype.UUID) error {
	if m.deleteEntityStateFunc != nil {
		return m.deleteEntityStateFunc(ctx, triggerID)
	}
	return nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))
}

func TestNewStateTracker(t *testing.T) {
	mock := &mockQuerier{}
	logger := testLogger()

	tracker := NewStateTracker(mock, logger)

	if tracker == nil {
		t.Fatal("expected non-nil StateTracker")
		return
	}
	if tracker.queries != mock {
		t.Error("queries not set correctly")
	}
	if tracker.logger != logger {
		t.Error("logger not set correctly")
	}
}

func TestStateTracker_ShouldFire(t *testing.T) {
	tests := []struct {
		name           string
		previousState  *bool // nil means no previous state
		wantShouldFire bool
		wantErr        bool
	}{
		{
			name:           "no previous state - should fire (first time)",
			previousState:  nil,
			wantShouldFire: true,
			wantErr:        false,
		},
		{
			name:           "false->true transition - should fire",
			previousState:  ptr(false),
			wantShouldFire: true,
			wantErr:        false,
		},
		{
			name:           "true->true - should NOT fire (already fired)",
			previousState:  ptr(true),
			wantShouldFire: false,
			wantErr:        false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			triggerID := uuid.New()
			entityID := uuid.New()

			mock := &mockQuerier{
				getEntityStateFunc: func(ctx context.Context, arg db.GetEntityStateParams) (db.TriggerEntityState, error) {
					if tt.previousState == nil {
						return db.TriggerEntityState{}, pgx.ErrNoRows
					}
					return db.TriggerEntityState{
						TriggerID:         arg.TriggerID,
						EntityID:          arg.EntityID,
						ConditionsMatched: *tt.previousState,
					}, nil
				},
			}

			tracker := NewStateTracker(mock, testLogger())
			shouldFire, err := tracker.ShouldFire(context.Background(), triggerID, entityID)

			if (err != nil) != tt.wantErr {
				t.Errorf("ShouldFire() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if shouldFire != tt.wantShouldFire {
				t.Errorf("ShouldFire() = %v, want %v", shouldFire, tt.wantShouldFire)
			}
		})
	}
}

func TestStateTracker_ShouldFire_TransitionLogic(t *testing.T) {
	// This test explicitly tests all four transition scenarios
	tests := []struct {
		name       string
		wasMatched bool
		nowMatches bool
		shouldFire bool
	}{
		{"false->true fires", false, true, true},
		{"true->true skips", true, true, false},
		{"false->false skips", false, false, false}, // Entity doesn't match, so we don't fire
		{"true->false resets", true, false, false},  // Entity no longer matches, so we don't fire
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			triggerID := uuid.New()
			entityID := uuid.New()

			mock := &mockQuerier{
				getEntityStateFunc: func(ctx context.Context, arg db.GetEntityStateParams) (db.TriggerEntityState, error) {
					return db.TriggerEntityState{
						TriggerID:         arg.TriggerID,
						EntityID:          arg.EntityID,
						ConditionsMatched: tt.wasMatched,
					}, nil
				},
			}

			tracker := NewStateTracker(mock, testLogger())

			// ShouldFire only tells us if a transition from false->true occurred
			// It returns true when wasMatched was false (meaning we should fire if entity now matches)
			shouldFire, err := tracker.ShouldFire(context.Background(), triggerID, entityID)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// For transition logic:
			// - false->true: wasMatched=false, nowMatches=true -> shouldFire returns true
			// - true->true: wasMatched=true, nowMatches=true -> shouldFire returns false
			// - false->false: wasMatched=false, nowMatches=false -> shouldFire would return true,
			//   but the caller won't call ShouldFire if nowMatches is false
			// - true->false: wasMatched=true, nowMatches=false -> shouldFire would return false,
			//   but the caller won't call ShouldFire if nowMatches is false

			// The actual firing decision combines nowMatches AND shouldFire
			actualShouldFire := tt.nowMatches && shouldFire
			if actualShouldFire != tt.shouldFire {
				t.Errorf("transition %q: got shouldFire=%v, want %v (wasMatched=%v, nowMatches=%v, ShouldFire()=%v)",
					tt.name, actualShouldFire, tt.shouldFire, tt.wasMatched, tt.nowMatches, shouldFire)
			}
		})
	}
}

func TestStateTracker_ShouldFire_DBError(t *testing.T) {
	triggerID := uuid.New()
	entityID := uuid.New()
	dbErr := errors.New("database connection failed")

	mock := &mockQuerier{
		getEntityStateFunc: func(ctx context.Context, arg db.GetEntityStateParams) (db.TriggerEntityState, error) {
			return db.TriggerEntityState{}, dbErr
		},
	}

	tracker := NewStateTracker(mock, testLogger())
	_, err := tracker.ShouldFire(context.Background(), triggerID, entityID)

	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("expected wrapped error containing %v, got %v", dbErr, err)
	}
}

func TestStateTracker_MarkMatched(t *testing.T) {
	tests := []struct {
		name    string
		matched bool
	}{
		{"mark as matched", true},
		{"mark as not matched", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			triggerID := uuid.New()
			entityID := uuid.New()
			var capturedArg db.UpsertEntityStateParams

			mock := &mockQuerier{
				upsertEntityStateFunc: func(ctx context.Context, arg db.UpsertEntityStateParams) error {
					capturedArg = arg
					return nil
				},
			}

			tracker := NewStateTracker(mock, testLogger())
			err := tracker.MarkMatched(context.Background(), triggerID, entityID, tt.matched)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// Verify the correct values were passed
			if capturedArg.TriggerID.Bytes != triggerID {
				t.Errorf("wrong trigger ID: got %v, want %v", capturedArg.TriggerID.Bytes, triggerID)
			}
			if capturedArg.EntityID.Bytes != entityID {
				t.Errorf("wrong entity ID: got %v, want %v", capturedArg.EntityID.Bytes, entityID)
			}
			if capturedArg.ConditionsMatched != tt.matched {
				t.Errorf("wrong matched state: got %v, want %v", capturedArg.ConditionsMatched, tt.matched)
			}
		})
	}
}

func TestStateTracker_MarkMatched_DBError(t *testing.T) {
	triggerID := uuid.New()
	entityID := uuid.New()
	dbErr := errors.New("database write failed")

	mock := &mockQuerier{
		upsertEntityStateFunc: func(ctx context.Context, arg db.UpsertEntityStateParams) error {
			return dbErr
		},
	}

	tracker := NewStateTracker(mock, testLogger())
	err := tracker.MarkMatched(context.Background(), triggerID, entityID, true)

	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("expected wrapped error containing %v, got %v", dbErr, err)
	}
}

func TestStateTracker_ResetUnmatched(t *testing.T) {
	triggerID := uuid.New()
	matchedIDs := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	var capturedArg db.ResetUnmatchedEntitiesParams

	mock := &mockQuerier{
		resetUnmatchedEntitiesFunc: func(ctx context.Context, arg db.ResetUnmatchedEntitiesParams) error {
			capturedArg = arg
			return nil
		},
	}

	tracker := NewStateTracker(mock, testLogger())
	err := tracker.ResetUnmatched(context.Background(), triggerID, matchedIDs)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify correct trigger ID
	if capturedArg.TriggerID.Bytes != triggerID {
		t.Errorf("wrong trigger ID: got %v, want %v", capturedArg.TriggerID.Bytes, triggerID)
	}

	// Verify correct number of entity IDs
	if len(capturedArg.Column2) != len(matchedIDs) {
		t.Errorf("wrong number of entity IDs: got %d, want %d", len(capturedArg.Column2), len(matchedIDs))
	}

	// Verify each entity ID matches
	for i, id := range matchedIDs {
		if capturedArg.Column2[i].Bytes != id {
			t.Errorf("wrong entity ID at index %d: got %v, want %v", i, capturedArg.Column2[i].Bytes, id)
		}
	}
}

func TestStateTracker_ResetUnmatched_EmptyList(t *testing.T) {
	triggerID := uuid.New()
	var capturedArg db.ResetUnmatchedEntitiesParams

	mock := &mockQuerier{
		resetUnmatchedEntitiesFunc: func(ctx context.Context, arg db.ResetUnmatchedEntitiesParams) error {
			capturedArg = arg
			return nil
		},
	}

	tracker := NewStateTracker(mock, testLogger())
	err := tracker.ResetUnmatched(context.Background(), triggerID, []uuid.UUID{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(capturedArg.Column2) != 0 {
		t.Errorf("expected empty entity ID list, got %d items", len(capturedArg.Column2))
	}
}

func TestStateTracker_ResetUnmatched_DBError(t *testing.T) {
	triggerID := uuid.New()
	dbErr := errors.New("database update failed")

	mock := &mockQuerier{
		resetUnmatchedEntitiesFunc: func(ctx context.Context, arg db.ResetUnmatchedEntitiesParams) error {
			return dbErr
		},
	}

	tracker := NewStateTracker(mock, testLogger())
	err := tracker.ResetUnmatched(context.Background(), triggerID, []uuid.UUID{uuid.New()})

	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("expected wrapped error containing %v, got %v", dbErr, err)
	}
}

func TestStateTracker_GetMatchedEntityIDs(t *testing.T) {
	triggerID := uuid.New()
	expectedIDs := []uuid.UUID{uuid.New(), uuid.New()}

	mock := &mockQuerier{
		listMatchedEntityIDsFunc: func(ctx context.Context, tid pgtype.UUID) ([]pgtype.UUID, error) {
			result := make([]pgtype.UUID, len(expectedIDs))
			for i, id := range expectedIDs {
				result[i] = pgtype.UUID{Bytes: id, Valid: true}
			}
			return result, nil
		},
	}

	tracker := NewStateTracker(mock, testLogger())
	ids, err := tracker.GetMatchedEntityIDs(context.Background(), triggerID)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(ids) != len(expectedIDs) {
		t.Fatalf("wrong number of IDs: got %d, want %d", len(ids), len(expectedIDs))
	}

	for i, id := range ids {
		if id != expectedIDs[i] {
			t.Errorf("wrong ID at index %d: got %v, want %v", i, id, expectedIDs[i])
		}
	}
}

func TestStateTracker_GetMatchedEntityIDs_Empty(t *testing.T) {
	triggerID := uuid.New()

	mock := &mockQuerier{
		listMatchedEntityIDsFunc: func(ctx context.Context, tid pgtype.UUID) ([]pgtype.UUID, error) {
			return []pgtype.UUID{}, nil
		},
	}

	tracker := NewStateTracker(mock, testLogger())
	ids, err := tracker.GetMatchedEntityIDs(context.Background(), triggerID)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(ids) != 0 {
		t.Errorf("expected empty list, got %d items", len(ids))
	}
}

func TestStateTracker_GetMatchedEntityIDs_DBError(t *testing.T) {
	triggerID := uuid.New()
	dbErr := errors.New("database read failed")

	mock := &mockQuerier{
		listMatchedEntityIDsFunc: func(ctx context.Context, tid pgtype.UUID) ([]pgtype.UUID, error) {
			return nil, dbErr
		},
	}

	tracker := NewStateTracker(mock, testLogger())
	_, err := tracker.GetMatchedEntityIDs(context.Background(), triggerID)

	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("expected wrapped error containing %v, got %v", dbErr, err)
	}
}

func TestStateTracker_GetMatchedEntityIDs_SkipsInvalidUUIDs(t *testing.T) {
	triggerID := uuid.New()
	validID := uuid.New()

	mock := &mockQuerier{
		listMatchedEntityIDsFunc: func(ctx context.Context, tid pgtype.UUID) ([]pgtype.UUID, error) {
			return []pgtype.UUID{
				{Bytes: validID, Valid: true},
				{Bytes: [16]byte{}, Valid: false}, // Invalid UUID
			}, nil
		},
	}

	tracker := NewStateTracker(mock, testLogger())
	ids, err := tracker.GetMatchedEntityIDs(context.Background(), triggerID)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should only return the valid ID
	if len(ids) != 1 {
		t.Fatalf("expected 1 ID, got %d", len(ids))
	}
	if ids[0] != validID {
		t.Errorf("wrong ID: got %v, want %v", ids[0], validID)
	}
}

func TestStateTracker_ClearState(t *testing.T) {
	triggerID := uuid.New()
	var capturedTriggerID pgtype.UUID

	mock := &mockQuerier{
		deleteEntityStateFunc: func(ctx context.Context, tid pgtype.UUID) error {
			capturedTriggerID = tid
			return nil
		},
	}

	tracker := NewStateTracker(mock, testLogger())
	err := tracker.ClearState(context.Background(), triggerID)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if capturedTriggerID.Bytes != triggerID {
		t.Errorf("wrong trigger ID: got %v, want %v", capturedTriggerID.Bytes, triggerID)
	}
}

func TestStateTracker_ClearState_DBError(t *testing.T) {
	triggerID := uuid.New()
	dbErr := errors.New("database delete failed")

	mock := &mockQuerier{
		deleteEntityStateFunc: func(ctx context.Context, tid pgtype.UUID) error {
			return dbErr
		},
	}

	tracker := NewStateTracker(mock, testLogger())
	err := tracker.ClearState(context.Background(), triggerID)

	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("expected wrapped error containing %v, got %v", dbErr, err)
	}
}

func TestUuidToPgtype(t *testing.T) {
	id := uuid.New()
	result := uuidToPgtype(id)

	if !result.Valid {
		t.Error("expected Valid to be true")
	}
	if result.Bytes != id {
		t.Errorf("wrong bytes: got %v, want %v", result.Bytes, id)
	}
}

// ptr returns a pointer to a bool value
func ptr(b bool) *bool {
	return &b
}
