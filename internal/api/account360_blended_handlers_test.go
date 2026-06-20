package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
)

type mockAccount360Querier struct {
	db.Querier
	GetCompanyBySourceIDFn       func(ctx context.Context, arg db.GetCompanyBySourceIDParams) (db.Company, error)
	GetCompanyBySourceIDPrefixFn func(ctx context.Context, arg db.GetCompanyBySourceIDPrefixParams) (db.Company, error)
	GetLastTouchBySourceIDsFn    func(ctx context.Context, sourceIDs []string) ([]db.GetLastTouchBySourceIDsRow, error)
}

func (m *mockAccount360Querier) GetCompanyBySourceID(ctx context.Context, arg db.GetCompanyBySourceIDParams) (db.Company, error) {
	if m.GetCompanyBySourceIDFn != nil {
		return m.GetCompanyBySourceIDFn(ctx, arg)
	}
	return db.Company{}, pgx.ErrNoRows
}

func (m *mockAccount360Querier) GetCompanyBySourceIDPrefix(ctx context.Context, arg db.GetCompanyBySourceIDPrefixParams) (db.Company, error) {
	if m.GetCompanyBySourceIDPrefixFn != nil {
		return m.GetCompanyBySourceIDPrefixFn(ctx, arg)
	}
	return db.Company{}, pgx.ErrNoRows
}

func (m *mockAccount360Querier) GetLastTouchBySourceIDs(ctx context.Context, sourceIDs []string) ([]db.GetLastTouchBySourceIDsRow, error) {
	if m.GetLastTouchBySourceIDsFn != nil {
		return m.GetLastTouchBySourceIDsFn(ctx, sourceIDs)
	}
	return nil, nil
}

func account360TestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func account360TestRequest(method, path string, body []byte, user *auth.User) *http.Request {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if user != nil {
		req = req.WithContext(context.WithValue(req.Context(), userContextKey, user))
	}
	return req
}

func TestResolveCompanyBySourceIDFlexible_DatabaseError(t *testing.T) {
	dbErr := errors.New("database unavailable")
	server := NewServer(nil, account360TestLogger(), WithQueries(&mockAccount360Querier{
		GetCompanyBySourceIDFn: func(ctx context.Context, arg db.GetCompanyBySourceIDParams) (db.Company, error) {
			return db.Company{}, dbErr
		},
		GetCompanyBySourceIDPrefixFn: func(ctx context.Context, arg db.GetCompanyBySourceIDPrefixParams) (db.Company, error) {
			t.Fatal("prefix fallback should not run after exact lookup database failure")
			return db.Company{}, nil
		},
	}))

	_, _, err := server.resolveCompanyBySourceIDFlexible(context.Background(), "salesforce", "001ABCDEF123456XYZ")
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected database error, got %v", err)
	}
}

func TestHandleGetCompanyBySourceID_ReturnsInternalErrorOnLookupFailure(t *testing.T) {
	server := NewServer(nil, account360TestLogger(), WithQueries(&mockAccount360Querier{
		GetCompanyBySourceIDFn: func(ctx context.Context, arg db.GetCompanyBySourceIDParams) (db.Company, error) {
			return db.Company{}, errors.New("database unavailable")
		},
	}))

	req := account360TestRequest(http.MethodGet, "/api/companies/by-source-id?source=salesforce&source_id=001ABCDEF123456XYZ", nil, nil)
	rr := httptest.NewRecorder()

	server.handleGetCompanyBySourceID(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, rr.Code)
	}
}

func TestHandleGetCompanyBySourceID_ReturnsNotFoundWhenCompanyMissing(t *testing.T) {
	server := NewServer(nil, account360TestLogger(), WithQueries(&mockAccount360Querier{
		GetCompanyBySourceIDFn: func(ctx context.Context, arg db.GetCompanyBySourceIDParams) (db.Company, error) {
			return db.Company{}, pgx.ErrNoRows
		},
		GetCompanyBySourceIDPrefixFn: func(ctx context.Context, arg db.GetCompanyBySourceIDPrefixParams) (db.Company, error) {
			return db.Company{}, pgx.ErrNoRows
		},
	}))

	req := account360TestRequest(http.MethodGet, "/api/companies/by-source-id?source=salesforce&source_id=001ABCDEF123456XYZ", nil, nil)
	rr := httptest.NewRecorder()

	server.handleGetCompanyBySourceID(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d", http.StatusNotFound, rr.Code)
	}
}

func TestHandleTerritoryCustomer360Activity_ReturnsInternalErrorOnLookupFailure(t *testing.T) {
	server := NewServer(nil, account360TestLogger(), WithQueries(&mockAccount360Querier{
		GetCompanyBySourceIDFn: func(ctx context.Context, arg db.GetCompanyBySourceIDParams) (db.Company, error) {
			return db.Company{}, errors.New("database unavailable")
		},
	}))

	body, err := json.Marshal(territoryCustomer360ActivityRequest{
		Source:     "salesforce",
		AccountIDs: []string{"001ABCDEF123456XYZ"},
	})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	req := account360TestRequest(http.MethodPost, "/api/account360/territory-customer360-activity", body, &auth.User{
		Email: "admin@solo.io",
		Role:  "admin",
	})
	rr := httptest.NewRecorder()

	server.handleTerritoryCustomer360Activity(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, rr.Code)
	}
}

func TestHandleTerritoryCustomer360Activity_RejectsNonAdminImpersonation(t *testing.T) {
	server := NewServer(nil, account360TestLogger())

	body, err := json.Marshal(territoryCustomer360ActivityRequest{
		Source:     "salesforce",
		OwnerEmail: "other@solo.io",
		AccountIDs: []string{"001ABCDEF123456XYZ"},
	})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	req := account360TestRequest(http.MethodPost, "/api/account360/territory-customer360-activity", body, &auth.User{
		Email: "rep@solo.io",
		Role:  "user",
	})
	rr := httptest.NewRecorder()

	server.handleTerritoryCustomer360Activity(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, rr.Code)
	}
}

func TestHandleTerritoryCustomer360Activity_RejectsAccountsOutsideTerritory(t *testing.T) {
	const allowedAccountID = "001ALLOWED123456AAA"
	const requestedAccountID = "001BLOCKED123456BBB"

	hivemind := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/accounts" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("ownerEmail"); got != "rep@solo.io" {
			t.Fatalf("ownerEmail mismatch: got %q", got)
		}
		if got := r.URL.Query().Get("page"); got != "1" {
			t.Fatalf("page mismatch: got %q", got)
		}
		if got := r.URL.Query().Get("rows"); got != "2000" {
			t.Fatalf("rows mismatch: got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"records":[{"id":"`+allowedAccountID+`"}]}`); err != nil {
			t.Fatalf("write response: %v", err)
		}
	}))
	defer hivemind.Close()

	server := NewServer(nil, account360TestLogger(), WithHivemindProxy(hivemind.URL, "test-key"))

	body, err := json.Marshal(territoryCustomer360ActivityRequest{
		Source:     "salesforce",
		AccountIDs: []string{requestedAccountID},
	})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	req := account360TestRequest(http.MethodPost, "/api/account360/territory-customer360-activity", body, &auth.User{
		Email: "rep@solo.io",
		Role:  "user",
	})
	rr := httptest.NewRecorder()

	server.handleTerritoryCustomer360Activity(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, rr.Code)
	}
}

func TestEnrichAccountsWithDaysSinceLastActivity_UsesQuerier(t *testing.T) {
	now := time.Now().UTC()
	server := NewServer(nil, account360TestLogger(), WithQueries(&mockAccount360Querier{
		GetLastTouchBySourceIDsFn: func(ctx context.Context, sourceIDs []string) ([]db.GetLastTouchBySourceIDsRow, error) {
			if len(sourceIDs) != 1 || sourceIDs[0] != "001ABCDEF123456" {
				t.Fatalf("unexpected source IDs: %v", sourceIDs)
			}
			return []db.GetLastTouchBySourceIDsRow{
				{
					SourceID:  "001ABCDEF123456",
					LastTouch: now.Add(-48 * time.Hour),
				},
			}, nil
		},
	}))

	input := []byte(`{"records":[{"id":"001ABCDEF123456XYZ"}]}`)

	out, err := server.enrichAccountsWithDaysSinceLastActivity(context.Background(), input)
	if err != nil {
		t.Fatalf("enrichAccountsWithDaysSinceLastActivity() error = %v", err)
	}

	var payload struct {
		Records []map[string]interface{} `json:"records"`
	}
	if err := json.Unmarshal(out, &payload); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(payload.Records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(payload.Records))
	}

	daysValue, ok := payload.Records[0]["days_since_last_activity"].(float64)
	if !ok {
		t.Fatalf("expected numeric days_since_last_activity, got %T", payload.Records[0]["days_since_last_activity"])
	}
	if daysValue < 1 || daysValue > 3 {
		t.Fatalf("expected days_since_last_activity near 2 days, got %v", daysValue)
	}
}
