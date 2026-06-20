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

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/test"
)

type updateRenewalMockQuerier struct {
	db.Querier

	GetActivityLogFunc                  func(ctx context.Context, id pgtype.UUID) (db.GetActivityLogRow, error)
	UpdateActivityLogFunc               func(ctx context.Context, arg db.UpdateActivityLogParams) (db.UpdateActivityLogRow, error)
	GetLatestRenewalUpdateByCompanyFunc func(ctx context.Context, companyID pgtype.UUID) (db.GetLatestRenewalUpdateByCompanyRow, error)
	SetCompanyCSMRenewalNotesCacheFunc  func(ctx context.Context, arg db.SetCompanyCSMRenewalNotesCacheParams) error

	ClearInternalAttendeesFunc func(ctx context.Context, id pgtype.UUID) error
	ClearExternalAttendeesFunc func(ctx context.Context, id pgtype.UUID) error
	GetInternalAttendeesFunc   func(ctx context.Context, id pgtype.UUID) ([]db.User, error)
	GetExternalAttendeesFunc   func(ctx context.Context, id pgtype.UUID) ([]db.EndUser, error)
}

func (m *updateRenewalMockQuerier) GetActivityLog(ctx context.Context, id pgtype.UUID) (db.GetActivityLogRow, error) {
	return m.GetActivityLogFunc(ctx, id)
}

func (m *updateRenewalMockQuerier) UpdateActivityLog(ctx context.Context, arg db.UpdateActivityLogParams) (db.UpdateActivityLogRow, error) {
	return m.UpdateActivityLogFunc(ctx, arg)
}

func (m *updateRenewalMockQuerier) GetLatestRenewalUpdateByCompany(ctx context.Context, companyID pgtype.UUID) (db.GetLatestRenewalUpdateByCompanyRow, error) {
	if m.GetLatestRenewalUpdateByCompanyFunc == nil {
		return db.GetLatestRenewalUpdateByCompanyRow{}, pgx.ErrNoRows
	}
	return m.GetLatestRenewalUpdateByCompanyFunc(ctx, companyID)
}

func (m *updateRenewalMockQuerier) SetCompanyCSMRenewalNotesCache(ctx context.Context, arg db.SetCompanyCSMRenewalNotesCacheParams) error {
	if m.SetCompanyCSMRenewalNotesCacheFunc == nil {
		return nil
	}
	return m.SetCompanyCSMRenewalNotesCacheFunc(ctx, arg)
}

func (m *updateRenewalMockQuerier) ClearInternalAttendees(ctx context.Context, id pgtype.UUID) error {
	if m.ClearInternalAttendeesFunc == nil {
		return nil
	}
	return m.ClearInternalAttendeesFunc(ctx, id)
}

func (m *updateRenewalMockQuerier) ClearExternalAttendees(ctx context.Context, id pgtype.UUID) error {
	if m.ClearExternalAttendeesFunc == nil {
		return nil
	}
	return m.ClearExternalAttendeesFunc(ctx, id)
}

func (m *updateRenewalMockQuerier) GetInternalAttendees(ctx context.Context, id pgtype.UUID) ([]db.User, error) {
	if m.GetInternalAttendeesFunc == nil {
		return nil, nil
	}
	return m.GetInternalAttendeesFunc(ctx, id)
}

func (m *updateRenewalMockQuerier) GetExternalAttendees(ctx context.Context, id pgtype.UUID) ([]db.EndUser, error) {
	if m.GetExternalAttendeesFunc == nil {
		return nil, nil
	}
	return m.GetExternalAttendeesFunc(ctx, id)
}

func (m *updateRenewalMockQuerier) ListActivityLogGoalsByActivityLogIDs(ctx context.Context, ids []pgtype.UUID) ([]db.ListActivityLogGoalsByActivityLogIDsRow, error) {
	return nil, nil
}

func TestUpdateActivityLog_RenewalUpdateLocksActivityDate(t *testing.T) {
	companyIDStr := "00000000-0000-0000-0000-000000000001"
	logIDStr := "00000000-0000-0000-0000-000000000099"

	companyUUID, _ := parseUUID(companyIDStr)
	logUUID, _ := parseUUID(logIDStr)

	t1 := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)

	existing := db.GetActivityLogRow{
		ID:                logUUID,
		CompanyID:         companyUUID,
		ActivityDate:      pgtype.Timestamptz{Time: t1, Valid: true},
		CustomFieldValues: []byte(`{"system_type":"renewal_update"}`),
	}

	var gotActivityDate pgtype.Timestamptz

	mock := &updateRenewalMockQuerier{
		GetActivityLogFunc: func(ctx context.Context, id pgtype.UUID) (db.GetActivityLogRow, error) {
			return existing, nil
		},
		UpdateActivityLogFunc: func(ctx context.Context, arg db.UpdateActivityLogParams) (db.UpdateActivityLogRow, error) {
			gotActivityDate = arg.ActivityDate
			return db.UpdateActivityLogRow{
				ID:                arg.ID,
				CompanyID:         existing.CompanyID,
				ActivityTypeID:    existing.ActivityTypeID,
				Subject:           arg.Subject,
				Content:           arg.Content,
				ActivityDate:      arg.ActivityDate,
				CustomFieldValues: arg.CustomFieldValues,
				CreatedByUserID:   existing.CreatedByUserID,
				CreatedAt:         existing.CreatedAt,
				UpdatedAt:         pgtype.Timestamptz{Time: time.Now(), Valid: true},
			}, nil
		},
	}

	s := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	body, _ := json.Marshal(UpdateActivityLogRequest{
		ActivityDate: t2.Format(time.RFC3339),
		Content:      "new",
	})

	req := httptest.NewRequest(http.MethodPut, "/api/companies/"+companyIDStr+"/activity-logs/"+logIDStr, bytes.NewBuffer(body))
	req.SetPathValue("id", companyIDStr)
	req.SetPathValue("logId", logIDStr)
	rr := httptest.NewRecorder()

	s.handleUpdateActivityLog(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want %d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	if !gotActivityDate.Valid || !gotActivityDate.Time.Equal(t1) {
		t.Fatalf("activity_date=%v want %v", gotActivityDate.Time, t1)
	}
}
