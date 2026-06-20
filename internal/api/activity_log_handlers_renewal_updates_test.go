package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/test"
)

type renewalUpdatesMockQuerier struct {
	db.Querier

	ListRenewalUpdatesByCompanyFunc  func(ctx context.Context, params db.ListRenewalUpdatesByCompanyParams) ([]db.ListRenewalUpdatesByCompanyRow, error)
	CountRenewalUpdatesByCompanyFunc func(ctx context.Context, companyID pgtype.UUID) (int64, error)

	ListActivityLogsByCompanyFunc  func(ctx context.Context, params db.ListActivityLogsByCompanyParams) ([]db.ListActivityLogsByCompanyRow, error)
	CountActivityLogsByCompanyFunc func(ctx context.Context, companyID pgtype.UUID) (int64, error)

	GetInternalAttendeesFunc func(ctx context.Context, logID pgtype.UUID) ([]db.User, error)
	GetExternalAttendeesFunc func(ctx context.Context, logID pgtype.UUID) ([]db.EndUser, error)
}

func (m *renewalUpdatesMockQuerier) ListRenewalUpdatesByCompany(ctx context.Context, params db.ListRenewalUpdatesByCompanyParams) ([]db.ListRenewalUpdatesByCompanyRow, error) {
	return m.ListRenewalUpdatesByCompanyFunc(ctx, params)
}

func (m *renewalUpdatesMockQuerier) CountRenewalUpdatesByCompany(ctx context.Context, companyID pgtype.UUID) (int64, error) {
	return m.CountRenewalUpdatesByCompanyFunc(ctx, companyID)
}

func (m *renewalUpdatesMockQuerier) ListActivityLogsByCompany(ctx context.Context, params db.ListActivityLogsByCompanyParams) ([]db.ListActivityLogsByCompanyRow, error) {
	return m.ListActivityLogsByCompanyFunc(ctx, params)
}

func (m *renewalUpdatesMockQuerier) CountActivityLogsByCompany(ctx context.Context, companyID pgtype.UUID) (int64, error) {
	return m.CountActivityLogsByCompanyFunc(ctx, companyID)
}

func (m *renewalUpdatesMockQuerier) GetInternalAttendees(ctx context.Context, logID pgtype.UUID) ([]db.User, error) {
	if m.GetInternalAttendeesFunc == nil {
		return nil, nil
	}
	return m.GetInternalAttendeesFunc(ctx, logID)
}

func (m *renewalUpdatesMockQuerier) GetExternalAttendees(ctx context.Context, logID pgtype.UUID) ([]db.EndUser, error) {
	if m.GetExternalAttendeesFunc == nil {
		return nil, nil
	}
	return m.GetExternalAttendeesFunc(ctx, logID)
}

func TestListActivityLogs_SystemTypeRenewalUpdate(t *testing.T) {
	companyID := "00000000-0000-0000-0000-000000000001"

	calledRenewalList := false

	mock := &renewalUpdatesMockQuerier{
		ListRenewalUpdatesByCompanyFunc: func(ctx context.Context, params db.ListRenewalUpdatesByCompanyParams) ([]db.ListRenewalUpdatesByCompanyRow, error) {
			calledRenewalList = true
			if uuidToString(params.CompanyID) != companyID {
				t.Fatalf("unexpected company id: %s", uuidToString(params.CompanyID))
			}
			return nil, nil
		},
		CountRenewalUpdatesByCompanyFunc: func(ctx context.Context, companyID pgtype.UUID) (int64, error) {
			return 0, nil
		},
		ListActivityLogsByCompanyFunc: func(ctx context.Context, params db.ListActivityLogsByCompanyParams) ([]db.ListActivityLogsByCompanyRow, error) {
			t.Fatalf("ListActivityLogsByCompany should not be called when systemType=renewal_update")
			return nil, nil
		},
		CountActivityLogsByCompanyFunc: func(ctx context.Context, companyID pgtype.UUID) (int64, error) {
			t.Fatalf("CountActivityLogsByCompany should not be called when systemType=renewal_update")
			return 0, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodGet, "/api/companies/"+companyID+"/activity-logs?systemType=renewal_update", nil)
	req.SetPathValue("id", companyID)
	rr := httptest.NewRecorder()

	server.handleListActivityLogs(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d, body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	var payload struct {
		Logs   []any `json:"logs"`
		Total  int64 `json:"total"`
		Limit  int   `json:"limit"`
		Offset int   `json:"offset"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("failed to unmarshal response: %v (body=%s)", err, rr.Body.String())
	}
	if payload.Total != 0 {
		t.Fatalf("total=%d, want 0", payload.Total)
	}
	if !calledRenewalList {
		t.Fatalf("expected ListRenewalUpdatesByCompany to be called")
	}
}
