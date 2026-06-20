package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
)

type TriggerLoopMockQuerier struct {
	db.Querier

	ListTriggersFunc             func(ctx context.Context, params db.ListTriggersParams) ([]db.Trigger, error)
	GetActionsByTriggerIDFunc    func(ctx context.Context, triggerID pgtype.UUID) ([]db.TriggerAction, error)
	GetConditionsByTriggerIDFunc func(ctx context.Context, triggerID pgtype.UUID) ([]db.TriggerCondition, error)
}

func (m *TriggerLoopMockQuerier) ListTriggers(ctx context.Context, params db.ListTriggersParams) ([]db.Trigger, error) {
	if m.ListTriggersFunc != nil {
		return m.ListTriggersFunc(ctx, params)
	}
	return nil, nil
}

func (m *TriggerLoopMockQuerier) GetActionsByTriggerID(ctx context.Context, triggerID pgtype.UUID) ([]db.TriggerAction, error) {
	if m.GetActionsByTriggerIDFunc != nil {
		return m.GetActionsByTriggerIDFunc(ctx, triggerID)
	}
	return nil, nil
}

func (m *TriggerLoopMockQuerier) GetConditionsByTriggerID(ctx context.Context, triggerID pgtype.UUID) ([]db.TriggerCondition, error) {
	if m.GetConditionsByTriggerIDFunc != nil {
		return m.GetConditionsByTriggerIDFunc(ctx, triggerID)
	}
	return nil, nil
}

func TestAnalyzeLoop_UsesCurrentSchema(t *testing.T) {
	triggerID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}

	mockDB := &TriggerLoopMockQuerier{
		ListTriggersFunc: func(ctx context.Context, params db.ListTriggersParams) ([]db.Trigger, error) {
			return []db.Trigger{
				{
					ID:     triggerID,
					Status: "active",
				},
			}, nil
		},
		GetActionsByTriggerIDFunc: func(ctx context.Context, id pgtype.UUID) ([]db.TriggerAction, error) {
			return []db.TriggerAction{
				{
					TriggerID:  id,
					ActionType: "field_mutation",
					Config:     []byte(`{"field":"status"}`),
				},
			}, nil
		},
		GetConditionsByTriggerIDFunc: func(ctx context.Context, id pgtype.UUID) ([]db.TriggerCondition, error) {
			return []db.TriggerCondition{
				{
					TriggerID:     id,
					ConditionType: "field_contains",
					Config:        []byte(`{"field":"status","value":"At Risk"}`),
				},
			}, nil
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	jwtManager := auth.NewJWTManager("secret", time.Hour)
	authConfig := AuthConfig{JWTSecret: "secret"}
	server := NewServer(nil, logger, WithQueries(mockDB), WithJWTManager(jwtManager), WithAuthConfig(authConfig))

	token, _, _ := jwtManager.GenerateToken("user@example.com", "User", "", "user", "solo-io")

	req := httptest.NewRequest(http.MethodPost, "/api/triggers/analyze-loop", nil)
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", rr.Code)
	}

	var result LoopAnalysisResult
	if err := json.Unmarshal(rr.Body.Bytes(), &result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if result.HasLoops {
		t.Fatalf("expected no loops for legacy field_contains conditions, got warnings: %v", result.Warnings)
	}
}
