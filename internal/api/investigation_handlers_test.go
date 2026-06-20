package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
)

// InvestigationMockQuerier embeds db.Querier and overrides investigation methods
type InvestigationMockQuerier struct {
	db.Querier

	ListInvestigationsByAccountFunc func(ctx context.Context, arg db.ListInvestigationsByAccountParams) ([]db.Investigation, error)
	GetInvestigationByIDFunc        func(ctx context.Context, id pgtype.UUID) (db.Investigation, error)
	ListInvestigationLogsFunc       func(ctx context.Context, investigationID pgtype.UUID) ([]db.InvestigationLog, error)
}

func (m *InvestigationMockQuerier) ListInvestigationsByAccount(ctx context.Context, arg db.ListInvestigationsByAccountParams) ([]db.Investigation, error) {
	if m.ListInvestigationsByAccountFunc != nil {
		return m.ListInvestigationsByAccountFunc(ctx, arg)
	}
	return []db.Investigation{}, nil
}

func (m *InvestigationMockQuerier) GetInvestigationByID(ctx context.Context, id pgtype.UUID) (db.Investigation, error) {
	if m.GetInvestigationByIDFunc != nil {
		return m.GetInvestigationByIDFunc(ctx, id)
	}
	return db.Investigation{}, nil
}

func (m *InvestigationMockQuerier) ListInvestigationLogs(ctx context.Context, investigationID pgtype.UUID) ([]db.InvestigationLog, error) {
	if m.ListInvestigationLogsFunc != nil {
		return m.ListInvestigationLogsFunc(ctx, investigationID)
	}
	return []db.InvestigationLog{}, nil
}

func TestInvestigation_HandleListInvestigations_EmptyResult(t *testing.T) {
	mockDB := &InvestigationMockQuerier{
		ListInvestigationsByAccountFunc: func(ctx context.Context, arg db.ListInvestigationsByAccountParams) ([]db.Investigation, error) {
			return []db.Investigation{}, nil
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	jwtManager := auth.NewJWTManager("secret", time.Hour)
	authConfig := AuthConfig{JWTSecret: "secret"}
	server := NewServer(nil, logger, WithQueries(mockDB), WithJWTManager(jwtManager), WithAuthConfig(authConfig))

	token, _, _ := jwtManager.GenerateToken("user@example.com", "User", "", "user", "solo-io")

	req := httptest.NewRequest(http.MethodGet, "/api/companies/00000000-0000-0000-0000-000000000001/investigations", nil)
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var result []Investigation
	if err := json.Unmarshal(rr.Body.Bytes(), &result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(result) != 0 {
		t.Errorf("expected empty array, got %d items", len(result))
	}
}

func TestInvestigation_HandleGetInvestigation_InvalidUUID(t *testing.T) {
	mockDB := &InvestigationMockQuerier{}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	jwtManager := auth.NewJWTManager("secret", time.Hour)
	authConfig := AuthConfig{JWTSecret: "secret"}
	server := NewServer(nil, logger, WithQueries(mockDB), WithJWTManager(jwtManager), WithAuthConfig(authConfig))

	token, _, _ := jwtManager.GenerateToken("user@example.com", "User", "", "user", "solo-io")

	req := httptest.NewRequest(http.MethodGet, "/api/investigations/not-a-uuid", nil)
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}

	var response map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if response["error"] != "invalid investigation ID" {
		t.Errorf("expected error 'invalid investigation ID', got %q", response["error"])
	}
}

func TestInvestigation_HandleGetInvestigation_NotFound(t *testing.T) {
	mockDB := &InvestigationMockQuerier{
		GetInvestigationByIDFunc: func(ctx context.Context, id pgtype.UUID) (db.Investigation, error) {
			return db.Investigation{}, pgx.ErrNoRows
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	jwtManager := auth.NewJWTManager("secret", time.Hour)
	authConfig := AuthConfig{JWTSecret: "secret"}
	server := NewServer(nil, logger, WithQueries(mockDB), WithJWTManager(jwtManager), WithAuthConfig(authConfig))

	token, _, _ := jwtManager.GenerateToken("user@example.com", "User", "", "user", "solo-io")

	req := httptest.NewRequest(http.MethodGet, "/api/investigations/00000000-0000-0000-0000-000000000099", nil)
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d: %s", rr.Code, rr.Body.String())
	}

	var response map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if response["error"] != "investigation not found" {
		t.Errorf("expected error 'investigation not found', got %q", response["error"])
	}
}

func TestInvestigation_HandleGetInvestigation_DBError(t *testing.T) {
	mockDB := &InvestigationMockQuerier{
		GetInvestigationByIDFunc: func(ctx context.Context, id pgtype.UUID) (db.Investigation, error) {
			return db.Investigation{}, fmt.Errorf("connection refused")
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	jwtManager := auth.NewJWTManager("secret", time.Hour)
	authConfig := AuthConfig{JWTSecret: "secret"}
	server := NewServer(nil, logger, WithQueries(mockDB), WithJWTManager(jwtManager), WithAuthConfig(authConfig))

	token, _, _ := jwtManager.GenerateToken("user@example.com", "User", "", "user", "solo-io")

	req := httptest.NewRequest(http.MethodGet, "/api/investigations/00000000-0000-0000-0000-000000000099", nil)
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestInvestigation_HandleGetInvestigation_WithLogs(t *testing.T) {
	now := time.Now()
	invUUID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	accountUUID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	userUUID := pgtype.UUID{Bytes: [16]byte{3}, Valid: true}

	mockDB := &InvestigationMockQuerier{
		GetInvestigationByIDFunc: func(ctx context.Context, id pgtype.UUID) (db.Investigation, error) {
			return db.Investigation{
				ID:          invUUID,
				AccountID:   accountUUID,
				InitiatedBy: userUUID,
				Product:     "gloo-mesh",
				Description: "Test investigation",
				Mode:        "automated",
				Status:      "completed",
				Conclusion:  pgtype.Text{String: "resolved", Valid: true},
				Summary:     pgtype.Text{String: "Issue was resolved", Valid: true},
				CreatedAt:   pgtype.Timestamptz{Time: now, Valid: true},
				UpdatedAt:   pgtype.Timestamptz{Time: now, Valid: true},
			}, nil
		},
		ListInvestigationLogsFunc: func(ctx context.Context, investigationID pgtype.UUID) ([]db.InvestigationLog, error) {
			return []db.InvestigationLog{
				{
					ID:              pgtype.UUID{Bytes: [16]byte{10}, Valid: true},
					InvestigationID: invUUID,
					StepNumber:      1,
					Command:         "kubectl get pods",
					Output:          pgtype.Text{String: "pod-1 Running", Valid: true},
					Status:          "success",
					ExecutedAt:      pgtype.Timestamptz{Time: now, Valid: true},
				},
			}, nil
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	jwtManager := auth.NewJWTManager("secret", time.Hour)
	authConfig := AuthConfig{JWTSecret: "secret"}
	server := NewServer(nil, logger, WithQueries(mockDB), WithJWTManager(jwtManager), WithAuthConfig(authConfig))

	token, _, _ := jwtManager.GenerateToken("user@example.com", "User", "", "user", "solo-io")

	req := httptest.NewRequest(http.MethodGet, "/api/investigations/01000000-0000-0000-0000-000000000000", nil)
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var response map[string]json.RawMessage
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	// Verify investigation field exists
	if _, ok := response["investigation"]; !ok {
		t.Fatal("response missing 'investigation' field")
	}

	// Verify logs field exists
	if _, ok := response["logs"]; !ok {
		t.Fatal("response missing 'logs' field")
	}

	// Verify investigation content
	var inv Investigation
	if err := json.Unmarshal(response["investigation"], &inv); err != nil {
		t.Fatalf("failed to decode investigation: %v", err)
	}

	if inv.Product != "gloo-mesh" {
		t.Errorf("expected product 'gloo-mesh', got %q", inv.Product)
	}
	if inv.Status != "completed" {
		t.Errorf("expected status 'completed', got %q", inv.Status)
	}
	if inv.Conclusion == nil || *inv.Conclusion != "resolved" {
		t.Errorf("expected conclusion 'resolved', got %v", inv.Conclusion)
	}

	// Verify logs content
	var logs []InvestigationLog
	if err := json.Unmarshal(response["logs"], &logs); err != nil {
		t.Fatalf("failed to decode logs: %v", err)
	}

	if len(logs) != 1 {
		t.Fatalf("expected 1 log, got %d", len(logs))
	}
	if logs[0].Command != "kubectl get pods" {
		t.Errorf("expected command 'kubectl get pods', got %q", logs[0].Command)
	}
	if logs[0].StepNumber != 1 {
		t.Errorf("expected step number 1, got %d", logs[0].StepNumber)
	}
}
