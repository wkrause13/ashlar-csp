package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/test"
)

type auditRenewalMockQuerier struct {
	db.Querier

	GetActivityLogFunc    func(ctx context.Context, id pgtype.UUID) (db.GetActivityLogRow, error)
	UpdateActivityLogFunc func(ctx context.Context, arg db.UpdateActivityLogParams) (db.UpdateActivityLogRow, error)

	// Derived cache recompute
	GetLatestRenewalUpdateByCompanyFunc func(ctx context.Context, companyID pgtype.UUID) (db.GetLatestRenewalUpdateByCompanyRow, error)
	SetCompanyCSMRenewalNotesCacheFunc  func(ctx context.Context, arg db.SetCompanyCSMRenewalNotesCacheParams) error

	// Audit
	CreateAuditLogFunc func(ctx context.Context, arg db.CreateAuditLogParams) (db.AuditLog, error)
}

func (m *auditRenewalMockQuerier) GetActivityLog(ctx context.Context, id pgtype.UUID) (db.GetActivityLogRow, error) {
	return m.GetActivityLogFunc(ctx, id)
}

func (m *auditRenewalMockQuerier) UpdateActivityLog(ctx context.Context, arg db.UpdateActivityLogParams) (db.UpdateActivityLogRow, error) {
	return m.UpdateActivityLogFunc(ctx, arg)
}

func (m *auditRenewalMockQuerier) ClearInternalAttendees(ctx context.Context, id pgtype.UUID) error {
	return nil
}
func (m *auditRenewalMockQuerier) ClearExternalAttendees(ctx context.Context, id pgtype.UUID) error {
	return nil
}
func (m *auditRenewalMockQuerier) GetInternalAttendees(ctx context.Context, id pgtype.UUID) ([]db.User, error) {
	return nil, nil
}
func (m *auditRenewalMockQuerier) GetExternalAttendees(ctx context.Context, id pgtype.UUID) ([]db.EndUser, error) {
	return nil, nil
}

func (m *auditRenewalMockQuerier) ListActivityLogGoalsByActivityLogIDs(ctx context.Context, ids []pgtype.UUID) ([]db.ListActivityLogGoalsByActivityLogIDsRow, error) {
	return nil, nil
}

func (m *auditRenewalMockQuerier) GetLatestRenewalUpdateByCompany(ctx context.Context, companyID pgtype.UUID) (db.GetLatestRenewalUpdateByCompanyRow, error) {
	if m.GetLatestRenewalUpdateByCompanyFunc == nil {
		return db.GetLatestRenewalUpdateByCompanyRow{}, pgx.ErrNoRows
	}
	return m.GetLatestRenewalUpdateByCompanyFunc(ctx, companyID)
}

func (m *auditRenewalMockQuerier) SetCompanyCSMRenewalNotesCache(ctx context.Context, arg db.SetCompanyCSMRenewalNotesCacheParams) error {
	if m.SetCompanyCSMRenewalNotesCacheFunc == nil {
		return nil
	}
	return m.SetCompanyCSMRenewalNotesCacheFunc(ctx, arg)
}

func (m *auditRenewalMockQuerier) CreateAuditLog(ctx context.Context, arg db.CreateAuditLogParams) (db.AuditLog, error) {
	return m.CreateAuditLogFunc(ctx, arg)
}

func TestUpdateActivityLog_RenewalUpdateWritesDetailedAudit(t *testing.T) {
	companyIDStr := "00000000-0000-0000-0000-000000000001"
	logIDStr := "00000000-0000-0000-0000-000000000099"

	companyUUID, _ := parseUUID(companyIDStr)
	logUUID, _ := parseUUID(logIDStr)

	existing := db.GetActivityLogRow{
		ID:                logUUID,
		CompanyID:         companyUUID,
		Subject:           test.NewValidText("Renewal Update"),
		Content:           test.NewValidText("before"),
		ActivityDate:      test.NewValidTimestamptz(time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)),
		CustomFieldValues: []byte(`{"system_type":"renewal_update"}`),
		UpdatedAt:         test.NewValidTimestamptz(time.Date(2026, 2, 2, 12, 0, 0, 0, time.UTC)),
	}

	auditCh := make(chan db.CreateAuditLogParams, 1)

	mock := &auditRenewalMockQuerier{
		GetActivityLogFunc: func(ctx context.Context, id pgtype.UUID) (db.GetActivityLogRow, error) {
			return existing, nil
		},
		UpdateActivityLogFunc: func(ctx context.Context, arg db.UpdateActivityLogParams) (db.UpdateActivityLogRow, error) {
			return db.UpdateActivityLogRow{
				ID:                arg.ID,
				CompanyID:         existing.CompanyID,
				ActivityTypeID:    existing.ActivityTypeID,
				Subject:           arg.Subject,
				Content:           arg.Content,
				ActivityDate:      existing.ActivityDate,
				CustomFieldValues: arg.CustomFieldValues,
				CreatedByUserID:   existing.CreatedByUserID,
				CreatedAt:         existing.CreatedAt,
				UpdatedAt:         test.NewValidTimestamptz(time.Now()),
			}, nil
		},
		CreateAuditLogFunc: func(ctx context.Context, arg db.CreateAuditLogParams) (db.AuditLog, error) {
			auditCh <- arg
			return db.AuditLog{}, nil
		},
	}

	s := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	body, _ := json.Marshal(UpdateActivityLogRequest{
		Content: "after",
	})
	req := httptest.NewRequest(http.MethodPut, "/api/companies/"+companyIDStr+"/activity-logs/"+logIDStr, bytes.NewBuffer(body))
	req.SetPathValue("id", companyIDStr)
	req.SetPathValue("logId", logIDStr)
	req = req.WithContext(context.WithValue(req.Context(), userContextKey, &auth.User{Email: "user@example.com", Name: "User", Role: "user"}))
	rr := httptest.NewRecorder()

	s.handleUpdateActivityLog(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want %d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	select {
	case params := <-auditCh:
		if params.ResourceType != "activity_log" || params.Action != "update" {
			t.Fatalf("unexpected audit: type=%s action=%s", params.ResourceType, params.Action)
		}
		var details map[string]any
		if len(params.Details) == 0 {
			t.Fatalf("expected audit details")
		}
		if err := json.Unmarshal(params.Details, &details); err != nil {
			t.Fatalf("unmarshal details: %v", err)
		}
		if details["systemType"] != "renewal_update" {
			t.Fatalf("expected systemType=renewal_update, got %v", details["systemType"])
		}
		if _, ok := details["beforeHash"]; !ok {
			t.Fatalf("expected beforeHash in details, got %v", details)
		}
		if _, ok := details["afterHash"]; !ok {
			t.Fatalf("expected afterHash in details, got %v", details)
		}
	case <-time.After(1 * time.Second):
		t.Fatalf("timed out waiting for CreateAuditLog to be called")
	}
}
