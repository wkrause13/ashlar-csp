package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
)

// ---------------------------------------------------------------------------
// Mock querier
// ---------------------------------------------------------------------------

type mockSuggestionQuerier struct {
	db.Querier
	ListPendingSuggestionsByCompanyFn  func(ctx context.Context, companyID pgtype.UUID) ([]db.ListPendingSuggestionsByCompanyRow, error)
	CountPendingSuggestionsByCompanyFn func(ctx context.Context, companyID pgtype.UUID) (int64, error)
	GetSuggestionFn                    func(ctx context.Context, id pgtype.UUID) (db.GetSuggestionRow, error)
	DismissSuggestionFn                func(ctx context.Context, arg db.DismissSuggestionParams) (db.EnvironmentSuggestion, error)
	GetUserByEmailFn                   func(ctx context.Context, email string) (db.User, error)
}

func (m *mockSuggestionQuerier) ListPendingSuggestionsByCompany(ctx context.Context, companyID pgtype.UUID) ([]db.ListPendingSuggestionsByCompanyRow, error) {
	if m.ListPendingSuggestionsByCompanyFn != nil {
		return m.ListPendingSuggestionsByCompanyFn(ctx, companyID)
	}
	return []db.ListPendingSuggestionsByCompanyRow{}, nil
}

func (m *mockSuggestionQuerier) CountPendingSuggestionsByCompany(ctx context.Context, companyID pgtype.UUID) (int64, error) {
	if m.CountPendingSuggestionsByCompanyFn != nil {
		return m.CountPendingSuggestionsByCompanyFn(ctx, companyID)
	}
	return 0, nil
}

func (m *mockSuggestionQuerier) GetSuggestion(ctx context.Context, id pgtype.UUID) (db.GetSuggestionRow, error) {
	if m.GetSuggestionFn != nil {
		return m.GetSuggestionFn(ctx, id)
	}
	return db.GetSuggestionRow{}, nil
}

func (m *mockSuggestionQuerier) DismissSuggestion(ctx context.Context, arg db.DismissSuggestionParams) (db.EnvironmentSuggestion, error) {
	if m.DismissSuggestionFn != nil {
		return m.DismissSuggestionFn(ctx, arg)
	}
	return db.EnvironmentSuggestion{}, nil
}

func (m *mockSuggestionQuerier) GetUserByEmail(ctx context.Context, email string) (db.User, error) {
	if m.GetUserByEmailFn != nil {
		return m.GetUserByEmailFn(ctx, email)
	}
	return db.User{}, nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func sugTestUUID(id byte) pgtype.UUID {
	return pgtype.UUID{
		Bytes: [16]byte{id, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		Valid: true,
	}
}

func sugTestTimestamp() pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC), Valid: true}
}

func sugTestText(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: true}
}

func sugAuthContext(req *http.Request) *http.Request {
	return req.WithContext(context.WithValue(req.Context(), userContextKey, &auth.User{Email: "test@solo.io", Role: "user"}))
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

// Note: handleApproveSuggestion is not tested here because it uses s.pool.Begin()
// for a transaction, which requires a real pgxpool.Pool or a mock pool interface.
// Testing it properly would require integration tests with a database connection.

func TestSuggestionListSuccess(t *testing.T) {
	companyID := sugTestUUID(1)
	sugID1 := sugTestUUID(10)
	sugID2 := sugTestUUID(11)
	targetID := sugTestUUID(20)
	ts := sugTestTimestamp()

	mock := &mockSuggestionQuerier{
		ListPendingSuggestionsByCompanyFn: func(ctx context.Context, cID pgtype.UUID) ([]db.ListPendingSuggestionsByCompanyRow, error) {
			return []db.ListPendingSuggestionsByCompanyRow{
				{
					ID:             sugID1,
					CompanyID:      companyID,
					SuggestionType: "add_product",
					TargetID:       targetID,
					ProposedData:   []byte(`{"productName":"Istio"}`),
					Reasoning:      "Detected Istio in Gong call",
					SourceType:     sugTestText("gong_call"),
					Confidence:     0.85,
					Status:         "pending",
					CreatedAt:      ts,
				},
				{
					ID:             sugID2,
					CompanyID:      companyID,
					SuggestionType: "update_cluster",
					TargetID:       targetID,
					ProposedData:   []byte(`{"nodeCount":20}`),
					Reasoning:      "Mentioned scaling in email",
					SourceType:     sugTestText("gmail_email"),
					Confidence:     0.72,
					Status:         "pending",
					CreatedAt:      ts,
				},
			}, nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodGet, "/api/companies/"+companyIDStr+"/suggestions", nil)
	req.SetPathValue("id", companyIDStr)
	req = sugAuthContext(req)
	w := httptest.NewRecorder()

	server.handleListSuggestions(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var result []SuggestionResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("expected 2 suggestions, got %d", len(result))
	}

	if result[0].SuggestionType != "add_product" {
		t.Errorf("expected suggestion type 'add_product', got %q", result[0].SuggestionType)
	}
	if result[0].Confidence != 0.85 {
		t.Errorf("expected confidence 0.85, got %v", result[0].Confidence)
	}
	if result[0].Reasoning != "Detected Istio in Gong call" {
		t.Errorf("expected reasoning 'Detected Istio in Gong call', got %q", result[0].Reasoning)
	}
	if result[0].Status != "pending" {
		t.Errorf("expected status 'pending', got %q", result[0].Status)
	}
}

func TestSuggestionListFilterByType(t *testing.T) {
	companyID := sugTestUUID(1)
	targetID := sugTestUUID(20)
	ts := sugTestTimestamp()

	mock := &mockSuggestionQuerier{
		ListPendingSuggestionsByCompanyFn: func(ctx context.Context, cID pgtype.UUID) ([]db.ListPendingSuggestionsByCompanyRow, error) {
			return []db.ListPendingSuggestionsByCompanyRow{
				{
					ID:             sugTestUUID(10),
					CompanyID:      companyID,
					SuggestionType: "add_product",
					TargetID:       targetID,
					ProposedData:   []byte(`{"productName":"Istio"}`),
					Reasoning:      "reason 1",
					Confidence:     0.85,
					Status:         "pending",
					CreatedAt:      ts,
				},
				{
					ID:             sugTestUUID(11),
					CompanyID:      companyID,
					SuggestionType: "update_cluster",
					TargetID:       targetID,
					ProposedData:   []byte(`{"nodeCount":20}`),
					Reasoning:      "reason 2",
					Confidence:     0.72,
					Status:         "pending",
					CreatedAt:      ts,
				},
				{
					ID:             sugTestUUID(12),
					CompanyID:      companyID,
					SuggestionType: "add_product",
					TargetID:       targetID,
					ProposedData:   []byte(`{"productName":"Gloo"}`),
					Reasoning:      "reason 3",
					Confidence:     0.60,
					Status:         "pending",
					CreatedAt:      ts,
				},
			}, nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodGet, "/api/companies/"+companyIDStr+"/suggestions?type=add_product", nil)
	req.SetPathValue("id", companyIDStr)
	req = sugAuthContext(req)
	w := httptest.NewRecorder()

	server.handleListSuggestions(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var result []SuggestionResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("expected 2 filtered suggestions, got %d", len(result))
	}

	for _, s := range result {
		if s.SuggestionType != "add_product" {
			t.Errorf("expected all results to be 'add_product', got %q", s.SuggestionType)
		}
	}
}

func TestSuggestionCountSuccess(t *testing.T) {
	mock := &mockSuggestionQuerier{
		CountPendingSuggestionsByCompanyFn: func(ctx context.Context, cID pgtype.UUID) (int64, error) {
			return 5, nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodGet, "/api/companies/"+companyIDStr+"/suggestions/count", nil)
	req.SetPathValue("id", companyIDStr)
	req = sugAuthContext(req)
	w := httptest.NewRecorder()

	server.handleCountSuggestions(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var result SuggestionCountResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if result.Count != 5 {
		t.Errorf("expected count 5, got %d", result.Count)
	}
}

func TestSuggestionDismissSuccess(t *testing.T) {
	sugID := sugTestUUID(10)
	companyID := sugTestUUID(1)
	targetID := sugTestUUID(20)
	userID := sugTestUUID(50)
	ts := sugTestTimestamp()

	dismissCalled := false
	mock := &mockSuggestionQuerier{
		GetUserByEmailFn: func(ctx context.Context, email string) (db.User, error) {
			return db.User{ID: userID, Email: email}, nil
		},
		GetSuggestionFn: func(ctx context.Context, id pgtype.UUID) (db.GetSuggestionRow, error) {
			if !dismissCalled {
				// First call: return pending suggestion
				return db.GetSuggestionRow{
					ID:             sugID,
					CompanyID:      companyID,
					SuggestionType: "add_product",
					TargetID:       targetID,
					ProposedData:   []byte(`{"productName":"Istio"}`),
					Reasoning:      "Detected Istio",
					Confidence:     0.85,
					Status:         "pending",
					CreatedAt:      ts,
				}, nil
			}
			// Second call (re-fetch after dismiss): return dismissed suggestion
			return db.GetSuggestionRow{
				ID:               sugID,
				CompanyID:        companyID,
				SuggestionType:   "add_product",
				TargetID:         targetID,
				ProposedData:     []byte(`{"productName":"Istio"}`),
				Reasoning:        "Detected Istio",
				Confidence:       0.85,
				Status:           "dismissed",
				DismissedReason:  sugTestText("Not relevant"),
				ReviewedByUserID: userID,
				ReviewedByName:   sugTestText("Test User"),
				ReviewedAt:       ts,
				CreatedAt:        ts,
			}, nil
		},
		DismissSuggestionFn: func(ctx context.Context, arg db.DismissSuggestionParams) (db.EnvironmentSuggestion, error) {
			dismissCalled = true
			return db.EnvironmentSuggestion{
				ID:               sugID,
				CompanyID:        companyID,
				SuggestionType:   "add_product",
				TargetID:         targetID,
				ProposedData:     []byte(`{"productName":"Istio"}`),
				Reasoning:        "Detected Istio",
				Confidence:       0.85,
				Status:           "dismissed",
				DismissedReason:  sugTestText("Not relevant"),
				ReviewedByUserID: userID,
				ReviewedAt:       ts,
				CreatedAt:        ts,
			}, nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	body := `{"reason":"Not relevant"}`
	sugIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPut, "/api/suggestions/"+sugIDStr+"/dismiss", bytes.NewBufferString(body))
	req.SetPathValue("id", sugIDStr)
	req = sugAuthContext(req)
	w := httptest.NewRecorder()

	server.handleDismissSuggestion(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	if !dismissCalled {
		t.Error("expected DismissSuggestion to be called")
	}

	var result SuggestionResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if result.Status != "dismissed" {
		t.Errorf("expected status 'dismissed', got %q", result.Status)
	}
	if result.DismissedReason == nil || *result.DismissedReason != "Not relevant" {
		t.Errorf("expected dismissed reason 'Not relevant', got %v", result.DismissedReason)
	}
}

func TestSuggestionDismissWithoutReason(t *testing.T) {
	sugID := sugTestUUID(10)
	companyID := sugTestUUID(1)
	targetID := sugTestUUID(20)
	userID := sugTestUUID(50)
	ts := sugTestTimestamp()

	dismissCalled := false
	mock := &mockSuggestionQuerier{
		GetUserByEmailFn: func(ctx context.Context, email string) (db.User, error) {
			return db.User{ID: userID, Email: email}, nil
		},
		GetSuggestionFn: func(ctx context.Context, id pgtype.UUID) (db.GetSuggestionRow, error) {
			if !dismissCalled {
				return db.GetSuggestionRow{
					ID:             sugID,
					CompanyID:      companyID,
					SuggestionType: "add_product",
					TargetID:       targetID,
					ProposedData:   []byte(`{"productName":"Istio"}`),
					Reasoning:      "Detected Istio",
					Confidence:     0.85,
					Status:         "pending",
					CreatedAt:      ts,
				}, nil
			}
			return db.GetSuggestionRow{
				ID:               sugID,
				CompanyID:        companyID,
				SuggestionType:   "add_product",
				TargetID:         targetID,
				ProposedData:     []byte(`{"productName":"Istio"}`),
				Reasoning:        "Detected Istio",
				Confidence:       0.85,
				Status:           "dismissed",
				ReviewedByUserID: userID,
				ReviewedByName:   sugTestText("Test User"),
				ReviewedAt:       ts,
				CreatedAt:        ts,
			}, nil
		},
		DismissSuggestionFn: func(ctx context.Context, arg db.DismissSuggestionParams) (db.EnvironmentSuggestion, error) {
			dismissCalled = true
			return db.EnvironmentSuggestion{
				ID:               sugID,
				CompanyID:        companyID,
				SuggestionType:   "add_product",
				TargetID:         targetID,
				ProposedData:     []byte(`{"productName":"Istio"}`),
				Reasoning:        "Detected Istio",
				Confidence:       0.85,
				Status:           "dismissed",
				ReviewedByUserID: userID,
				ReviewedAt:       ts,
				CreatedAt:        ts,
			}, nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	// Send request with no body (ContentLength will be 0)
	sugIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPut, "/api/suggestions/"+sugIDStr+"/dismiss", nil)
	req.SetPathValue("id", sugIDStr)
	req = sugAuthContext(req)
	w := httptest.NewRecorder()

	server.handleDismissSuggestion(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	if !dismissCalled {
		t.Error("expected DismissSuggestion to be called")
	}

	var result SuggestionResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if result.Status != "dismissed" {
		t.Errorf("expected status 'dismissed', got %q", result.Status)
	}
	// No reason should be set
	if result.DismissedReason != nil {
		t.Errorf("expected nil dismissed reason, got %v", result.DismissedReason)
	}
}

func TestSuggestionNotPending(t *testing.T) {
	sugID := sugTestUUID(10)
	ts := sugTestTimestamp()

	mock := &mockSuggestionQuerier{
		GetSuggestionFn: func(ctx context.Context, id pgtype.UUID) (db.GetSuggestionRow, error) {
			return db.GetSuggestionRow{
				ID:             sugID,
				CompanyID:      sugTestUUID(1),
				SuggestionType: "add_product",
				TargetID:       sugTestUUID(20),
				ProposedData:   []byte(`{"productName":"Istio"}`),
				Reasoning:      "Detected Istio",
				Confidence:     0.85,
				Status:         "approved",
				CreatedAt:      ts,
			}, nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	sugIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPut, "/api/suggestions/"+sugIDStr+"/dismiss", bytes.NewBufferString(`{"reason":"test"}`))
	req.SetPathValue("id", sugIDStr)
	req = sugAuthContext(req)
	w := httptest.NewRecorder()

	server.handleDismissSuggestion(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

func TestSuggestionInvalidUUID(t *testing.T) {
	server := NewServer(nil, slog.Default(), WithQueries(&mockSuggestionQuerier{}))

	tests := []struct {
		name    string
		method  string
		path    string
		body    string
		handler func(*Server, http.ResponseWriter, *http.Request)
	}{
		{
			name:    "list suggestions with invalid company ID",
			method:  http.MethodGet,
			path:    "/api/companies/bad-uuid/suggestions",
			handler: (*Server).handleListSuggestions,
		},
		{
			name:    "count suggestions with invalid company ID",
			method:  http.MethodGet,
			path:    "/api/companies/bad-uuid/suggestions/count",
			handler: (*Server).handleCountSuggestions,
		},
		{
			name:    "dismiss suggestion with invalid ID",
			method:  http.MethodPut,
			path:    "/api/suggestions/bad-uuid/dismiss",
			body:    `{"reason":"test"}`,
			handler: (*Server).handleDismissSuggestion,
		},
		{
			name:    "approve suggestion with invalid ID",
			method:  http.MethodPut,
			path:    "/api/suggestions/bad-uuid/approve",
			handler: (*Server).handleApproveSuggestion,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var bodyReader *bytes.Buffer
			if tt.body != "" {
				bodyReader = bytes.NewBufferString(tt.body)
			} else {
				bodyReader = bytes.NewBuffer(nil)
			}
			req := httptest.NewRequest(tt.method, tt.path, bodyReader)
			req.SetPathValue("id", "bad-uuid")
			req = sugAuthContext(req)
			w := httptest.NewRecorder()

			tt.handler(server, w, req)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
			}
		})
	}
}
