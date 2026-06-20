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

type mockActivityLogGoalResponseQuerier struct {
	db.Querier

	GetUserByEmailFn             func(ctx context.Context, email string) (db.User, error)
	CreateActivityLogFn          func(ctx context.Context, arg db.CreateActivityLogParams) (db.CreateActivityLogRow, error)
	CreateInteractionJobFn       func(ctx context.Context, arg db.CreateInteractionJobParams) (db.InteractionJob, error)
	CompleteInteractionJobFn     func(ctx context.Context, arg db.CompleteInteractionJobParams) error
	GetActivityLogFn             func(ctx context.Context, id pgtype.UUID) (db.GetActivityLogRow, error)
	GetActivityLogByIDFn         func(ctx context.Context, id pgtype.UUID) (db.GetActivityLogByIDRow, error)
	UpdateActivityLogFn          func(ctx context.Context, arg db.UpdateActivityLogParams) (db.UpdateActivityLogRow, error)
	ListActivityLogsByCompanyFn  func(ctx context.Context, arg db.ListActivityLogsByCompanyParams) ([]db.ListActivityLogsByCompanyRow, error)
	CountActivityLogsByCompanyFn func(ctx context.Context, companyID pgtype.UUID) (int64, error)
	GetInternalAttendeesFn       func(ctx context.Context, id pgtype.UUID) ([]db.User, error)
	GetExternalAttendeesFn       func(ctx context.Context, id pgtype.UUID) ([]db.EndUser, error)
	ClearInternalAttendeesFn     func(ctx context.Context, activityLogID pgtype.UUID) error
	ClearExternalAttendeesFn     func(ctx context.Context, activityLogID pgtype.UUID) error
	CreateAuditLogFn             func(ctx context.Context, arg db.CreateAuditLogParams) (db.AuditLog, error)
	AddActivityLogGoalFn         func(ctx context.Context, arg db.AddActivityLogGoalParams) error
	ClearActivityLogGoalsFn      func(ctx context.Context, activityLogID pgtype.UUID) error
	ListActivityLogGoalsByIDsFn  func(ctx context.Context, ids []pgtype.UUID) ([]db.ListActivityLogGoalsByActivityLogIDsRow, error)
	ListGoalSummariesByIDsFn     func(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error)
}

func (m *mockActivityLogGoalResponseQuerier) GetUserByEmail(ctx context.Context, email string) (db.User, error) {
	if m.GetUserByEmailFn != nil {
		return m.GetUserByEmailFn(ctx, email)
	}
	return db.User{}, pgx.ErrNoRows
}

func (m *mockActivityLogGoalResponseQuerier) CreateActivityLog(ctx context.Context, arg db.CreateActivityLogParams) (db.CreateActivityLogRow, error) {
	if m.CreateActivityLogFn != nil {
		return m.CreateActivityLogFn(ctx, arg)
	}
	return db.CreateActivityLogRow{}, nil
}

func (m *mockActivityLogGoalResponseQuerier) CreateInteractionJob(ctx context.Context, arg db.CreateInteractionJobParams) (db.InteractionJob, error) {
	if m.CreateInteractionJobFn != nil {
		return m.CreateInteractionJobFn(ctx, arg)
	}
	return db.InteractionJob{}, nil
}

func (m *mockActivityLogGoalResponseQuerier) CompleteInteractionJob(ctx context.Context, arg db.CompleteInteractionJobParams) error {
	if m.CompleteInteractionJobFn != nil {
		return m.CompleteInteractionJobFn(ctx, arg)
	}
	return nil
}

func (m *mockActivityLogGoalResponseQuerier) GetActivityLog(ctx context.Context, id pgtype.UUID) (db.GetActivityLogRow, error) {
	if m.GetActivityLogFn != nil {
		return m.GetActivityLogFn(ctx, id)
	}
	return db.GetActivityLogRow{}, pgx.ErrNoRows
}

func (m *mockActivityLogGoalResponseQuerier) GetActivityLogByID(ctx context.Context, id pgtype.UUID) (db.GetActivityLogByIDRow, error) {
	if m.GetActivityLogByIDFn != nil {
		return m.GetActivityLogByIDFn(ctx, id)
	}
	return db.GetActivityLogByIDRow{}, pgx.ErrNoRows
}

func (m *mockActivityLogGoalResponseQuerier) UpdateActivityLog(ctx context.Context, arg db.UpdateActivityLogParams) (db.UpdateActivityLogRow, error) {
	if m.UpdateActivityLogFn != nil {
		return m.UpdateActivityLogFn(ctx, arg)
	}
	return db.UpdateActivityLogRow{}, nil
}

func (m *mockActivityLogGoalResponseQuerier) ListActivityLogsByCompany(ctx context.Context, arg db.ListActivityLogsByCompanyParams) ([]db.ListActivityLogsByCompanyRow, error) {
	if m.ListActivityLogsByCompanyFn != nil {
		return m.ListActivityLogsByCompanyFn(ctx, arg)
	}
	return nil, nil
}

func (m *mockActivityLogGoalResponseQuerier) CountActivityLogsByCompany(ctx context.Context, companyID pgtype.UUID) (int64, error) {
	if m.CountActivityLogsByCompanyFn != nil {
		return m.CountActivityLogsByCompanyFn(ctx, companyID)
	}
	return 0, nil
}

func (m *mockActivityLogGoalResponseQuerier) GetInternalAttendees(ctx context.Context, id pgtype.UUID) ([]db.User, error) {
	if m.GetInternalAttendeesFn != nil {
		return m.GetInternalAttendeesFn(ctx, id)
	}
	return []db.User{}, nil
}

func (m *mockActivityLogGoalResponseQuerier) GetExternalAttendees(ctx context.Context, id pgtype.UUID) ([]db.EndUser, error) {
	if m.GetExternalAttendeesFn != nil {
		return m.GetExternalAttendeesFn(ctx, id)
	}
	return []db.EndUser{}, nil
}

func (m *mockActivityLogGoalResponseQuerier) ClearInternalAttendees(ctx context.Context, activityLogID pgtype.UUID) error {
	if m.ClearInternalAttendeesFn != nil {
		return m.ClearInternalAttendeesFn(ctx, activityLogID)
	}
	return nil
}

func (m *mockActivityLogGoalResponseQuerier) ClearExternalAttendees(ctx context.Context, activityLogID pgtype.UUID) error {
	if m.ClearExternalAttendeesFn != nil {
		return m.ClearExternalAttendeesFn(ctx, activityLogID)
	}
	return nil
}

func (m *mockActivityLogGoalResponseQuerier) CreateAuditLog(ctx context.Context, arg db.CreateAuditLogParams) (db.AuditLog, error) {
	if m.CreateAuditLogFn != nil {
		return m.CreateAuditLogFn(ctx, arg)
	}
	return db.AuditLog{}, nil
}

func (m *mockActivityLogGoalResponseQuerier) AddActivityLogGoal(ctx context.Context, arg db.AddActivityLogGoalParams) error {
	if m.AddActivityLogGoalFn != nil {
		return m.AddActivityLogGoalFn(ctx, arg)
	}
	return nil
}

func (m *mockActivityLogGoalResponseQuerier) ClearActivityLogGoals(ctx context.Context, activityLogID pgtype.UUID) error {
	if m.ClearActivityLogGoalsFn != nil {
		return m.ClearActivityLogGoalsFn(ctx, activityLogID)
	}
	return nil
}

func (m *mockActivityLogGoalResponseQuerier) ListActivityLogGoalsByActivityLogIDs(ctx context.Context, ids []pgtype.UUID) ([]db.ListActivityLogGoalsByActivityLogIDsRow, error) {
	if m.ListActivityLogGoalsByIDsFn != nil {
		return m.ListActivityLogGoalsByIDsFn(ctx, ids)
	}
	return nil, nil
}

func (m *mockActivityLogGoalResponseQuerier) ListGoalSummariesByCompanyAndIDs(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error) {
	if m.ListGoalSummariesByIDsFn != nil {
		return m.ListGoalSummariesByIDsFn(ctx, arg)
	}
	return nil, nil
}

func decodeJSONMap(t *testing.T, body *bytes.Buffer) map[string]any {
	t.Helper()

	var payload map[string]any
	if err := json.NewDecoder(body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return payload
}

func TestCreateActivityLogResponseIncludesGoalsField(t *testing.T) {
	companyID := goalTestUUID(1)
	logID := goalTestUUID(2)
	userID := goalTestUUID(3)
	goalID := goalTestUUID(4)
	ts := goalTestTimestamp()
	addedGoalIDs := make([]string, 0, 1)

	mock := &mockActivityLogGoalResponseQuerier{
		GetUserByEmailFn: func(ctx context.Context, email string) (db.User, error) {
			return db.User{ID: userID, Email: email}, nil
		},
		CreateActivityLogFn: func(ctx context.Context, arg db.CreateActivityLogParams) (db.CreateActivityLogRow, error) {
			return db.CreateActivityLogRow{
				ID:              logID,
				CompanyID:       companyID,
				Subject:         test.NewValidText("QBR"),
				ActivityDate:    test.NewValidTimestamptz(time.Date(2026, 3, 13, 16, 0, 0, 0, time.UTC)),
				CreatedByUserID: userID,
				CreatedAt:       ts,
				UpdatedAt:       ts,
			}, nil
		},
		CreateInteractionJobFn: func(ctx context.Context, arg db.CreateInteractionJobParams) (db.InteractionJob, error) {
			return db.InteractionJob{}, nil
		},
		CompleteInteractionJobFn: func(ctx context.Context, arg db.CompleteInteractionJobParams) error {
			return nil
		},
		ListGoalSummariesByIDsFn: func(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error) {
			return []db.ListGoalSummariesByCompanyAndIDsRow{
				{
					ID:        goalID,
					CompanyID: companyID,
					Title:     "Expand deployment",
					Status:    "on_track",
				},
			}, nil
		},
		AddActivityLogGoalFn: func(ctx context.Context, arg db.AddActivityLogGoalParams) error {
			addedGoalIDs = append(addedGoalIDs, uuidToString(arg.GoalID))
			return nil
		},
		ListActivityLogGoalsByIDsFn: func(ctx context.Context, ids []pgtype.UUID) ([]db.ListActivityLogGoalsByActivityLogIDsRow, error) {
			return []db.ListActivityLogGoalsByActivityLogIDsRow{
				{
					ActivityLogID: logID,
					GoalID:        goalID,
					GoalTitle:     "Expand deployment",
					GoalStatus:    "on_track",
				},
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodPost, "/api/companies/01000000-0000-0000-0000-000000000000/activity-logs", bytes.NewBufferString(`{"subject":"QBR","goalIds":["04000000-0000-0000-0000-000000000000"]}`))
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	req = goalAuthContext(req, "owner@solo.io")
	rr := httptest.NewRecorder()

	server.handleCreateActivityLog(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusCreated, rr.Body.String())
	}

	payload := decodeJSONMap(t, rr.Body)
	goals, ok := payload["goals"].([]any)
	if !ok {
		t.Fatalf("expected response to include goals field, got %#v", payload)
	}
	if len(goals) != 1 {
		t.Fatalf("expected 1 linked goal, got %#v", goals)
	}
	if len(addedGoalIDs) != 1 || addedGoalIDs[0] != "04000000-0000-0000-0000-000000000000" {
		t.Fatalf("expected linked goal to be persisted, got %#v", addedGoalIDs)
	}
}

func TestCreateActivityLogRejectsGoalFromDifferentCompany(t *testing.T) {
	companyID := goalTestUUID(1)
	logCreated := false

	mock := &mockActivityLogGoalResponseQuerier{
		ListGoalSummariesByIDsFn: func(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error) {
			if uuidToString(arg.CompanyID) != uuidToString(companyID) {
				t.Fatalf("unexpected company id: %s", uuidToString(arg.CompanyID))
			}
			return nil, nil
		},
		CreateActivityLogFn: func(ctx context.Context, arg db.CreateActivityLogParams) (db.CreateActivityLogRow, error) {
			logCreated = true
			return db.CreateActivityLogRow{}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodPost, "/api/companies/01000000-0000-0000-0000-000000000000/activity-logs", bytes.NewBufferString(`{"subject":"QBR","goalIds":["04000000-0000-0000-0000-000000000000"]}`))
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	req = goalAuthContext(req, "owner@solo.io")
	rr := httptest.NewRecorder()

	server.handleCreateActivityLog(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusBadRequest, rr.Body.String())
	}
	if logCreated {
		t.Fatal("activity log should not be created when goal validation fails")
	}
}

func TestUpdateActivityLogResponseIncludesGoalsField(t *testing.T) {
	companyID := goalTestUUID(1)
	logID := goalTestUUID(2)
	goalID := goalTestUUID(4)
	ts := goalTestTimestamp()
	clearGoalLinksCalled := false
	addedGoalIDs := make([]string, 0, 1)

	mock := &mockActivityLogGoalResponseQuerier{
		GetActivityLogFn: func(ctx context.Context, id pgtype.UUID) (db.GetActivityLogRow, error) {
			return db.GetActivityLogRow{
				ID:           logID,
				CompanyID:    companyID,
				Subject:      test.NewValidText("Before"),
				ActivityDate: test.NewValidTimestamptz(time.Date(2026, 3, 13, 15, 0, 0, 0, time.UTC)),
				CreatedAt:    ts,
				UpdatedAt:    ts,
			}, nil
		},
		UpdateActivityLogFn: func(ctx context.Context, arg db.UpdateActivityLogParams) (db.UpdateActivityLogRow, error) {
			return db.UpdateActivityLogRow{
				ID:           logID,
				CompanyID:    companyID,
				Subject:      test.NewValidText("After"),
				ActivityDate: test.NewValidTimestamptz(time.Date(2026, 3, 13, 15, 30, 0, 0, time.UTC)),
				CreatedAt:    ts,
				UpdatedAt:    ts,
			}, nil
		},
		ListGoalSummariesByIDsFn: func(ctx context.Context, arg db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error) {
			return []db.ListGoalSummariesByCompanyAndIDsRow{
				{
					ID:        goalID,
					CompanyID: companyID,
					Title:     "Expand deployment",
					Status:    "at_risk",
				},
			}, nil
		},
		ClearActivityLogGoalsFn: func(ctx context.Context, activityLogID pgtype.UUID) error {
			clearGoalLinksCalled = true
			return nil
		},
		AddActivityLogGoalFn: func(ctx context.Context, arg db.AddActivityLogGoalParams) error {
			addedGoalIDs = append(addedGoalIDs, uuidToString(arg.GoalID))
			return nil
		},
		ListActivityLogGoalsByIDsFn: func(ctx context.Context, ids []pgtype.UUID) ([]db.ListActivityLogGoalsByActivityLogIDsRow, error) {
			return []db.ListActivityLogGoalsByActivityLogIDsRow{
				{
					ActivityLogID: logID,
					GoalID:        goalID,
					GoalTitle:     "Expand deployment",
					GoalStatus:    "at_risk",
				},
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodPut, "/api/companies/01000000-0000-0000-0000-000000000000/activity-logs/02000000-0000-0000-0000-000000000000", bytes.NewBufferString(`{"subject":"After","goalIds":["04000000-0000-0000-0000-000000000000"]}`))
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	req.SetPathValue("logId", "02000000-0000-0000-0000-000000000000")
	req = goalAuthContext(req, "owner@solo.io")
	rr := httptest.NewRecorder()

	server.handleUpdateActivityLog(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	payload := decodeJSONMap(t, rr.Body)
	goals, ok := payload["goals"].([]any)
	if !ok {
		t.Fatalf("expected response to include goals field, got %#v", payload)
	}
	if len(goals) != 1 {
		t.Fatalf("expected 1 linked goal, got %#v", goals)
	}
	if !clearGoalLinksCalled {
		t.Fatal("expected existing goal links to be cleared before re-adding")
	}
	if len(addedGoalIDs) != 1 || addedGoalIDs[0] != "04000000-0000-0000-0000-000000000000" {
		t.Fatalf("expected linked goal to be persisted, got %#v", addedGoalIDs)
	}
}

func TestUpdateActivityLogWithoutGoalIDsPreservesExistingLinks(t *testing.T) {
	companyID := goalTestUUID(1)
	logID := goalTestUUID(2)
	goalID := goalTestUUID(4)
	ts := goalTestTimestamp()
	clearGoalLinksCalled := false

	mock := &mockActivityLogGoalResponseQuerier{
		GetActivityLogFn: func(ctx context.Context, id pgtype.UUID) (db.GetActivityLogRow, error) {
			return db.GetActivityLogRow{
				ID:           logID,
				CompanyID:    companyID,
				Subject:      test.NewValidText("Before"),
				ActivityDate: test.NewValidTimestamptz(time.Date(2026, 3, 13, 15, 0, 0, 0, time.UTC)),
				CreatedAt:    ts,
				UpdatedAt:    ts,
			}, nil
		},
		UpdateActivityLogFn: func(ctx context.Context, arg db.UpdateActivityLogParams) (db.UpdateActivityLogRow, error) {
			return db.UpdateActivityLogRow{
				ID:           logID,
				CompanyID:    companyID,
				Subject:      test.NewValidText("After"),
				ActivityDate: test.NewValidTimestamptz(time.Date(2026, 3, 13, 15, 30, 0, 0, time.UTC)),
				CreatedAt:    ts,
				UpdatedAt:    ts,
			}, nil
		},
		ClearActivityLogGoalsFn: func(ctx context.Context, activityLogID pgtype.UUID) error {
			clearGoalLinksCalled = true
			return nil
		},
		ListActivityLogGoalsByIDsFn: func(ctx context.Context, ids []pgtype.UUID) ([]db.ListActivityLogGoalsByActivityLogIDsRow, error) {
			return []db.ListActivityLogGoalsByActivityLogIDsRow{
				{
					ActivityLogID: logID,
					GoalID:        goalID,
					GoalTitle:     "Expand deployment",
					GoalStatus:    "on_track",
				},
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodPut, "/api/companies/01000000-0000-0000-0000-000000000000/activity-logs/02000000-0000-0000-0000-000000000000", bytes.NewBufferString(`{"subject":"After"}`))
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	req.SetPathValue("logId", "02000000-0000-0000-0000-000000000000")
	req = goalAuthContext(req, "owner@solo.io")
	rr := httptest.NewRecorder()

	server.handleUpdateActivityLog(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if clearGoalLinksCalled {
		t.Fatal("existing goal links should be preserved when goalIds is omitted")
	}

	payload := decodeJSONMap(t, rr.Body)
	goals, ok := payload["goals"].([]any)
	if !ok || len(goals) != 1 {
		t.Fatalf("expected existing linked goals in response, got %#v", payload["goals"])
	}
}

func TestGetActivityLogResponseIncludesGoalsField(t *testing.T) {
	companyID := goalTestUUID(1)
	logID := goalTestUUID(2)
	goalID := goalTestUUID(4)
	ts := goalTestTimestamp()

	mock := &mockActivityLogGoalResponseQuerier{
		GetActivityLogByIDFn: func(ctx context.Context, id pgtype.UUID) (db.GetActivityLogByIDRow, error) {
			return db.GetActivityLogByIDRow{
				ID:           logID,
				CompanyID:    companyID,
				Subject:      test.NewValidText("QBR"),
				ActivityDate: test.NewValidTimestamptz(time.Date(2026, 3, 13, 15, 0, 0, 0, time.UTC)),
				CreatedAt:    ts,
				UpdatedAt:    ts,
			}, nil
		},
		ListActivityLogGoalsByIDsFn: func(ctx context.Context, ids []pgtype.UUID) ([]db.ListActivityLogGoalsByActivityLogIDsRow, error) {
			return []db.ListActivityLogGoalsByActivityLogIDsRow{
				{
					ActivityLogID: logID,
					GoalID:        goalID,
					GoalTitle:     "Expand deployment",
					GoalStatus:    "on_track",
				},
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodGet, "/api/companies/01000000-0000-0000-0000-000000000000/activity-logs/02000000-0000-0000-0000-000000000000", nil)
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	req.SetPathValue("logId", "02000000-0000-0000-0000-000000000000")
	rr := httptest.NewRecorder()

	server.handleGetActivityLog(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	payload := decodeJSONMap(t, rr.Body)
	goals, ok := payload["goals"].([]any)
	if !ok {
		t.Fatalf("expected response to include goals field, got %#v", payload)
	}
	if len(goals) != 1 {
		t.Fatalf("expected 1 linked goal, got %#v", goals)
	}
}

func TestListActivityLogsResponseIncludesGoalsField(t *testing.T) {
	companyID := goalTestUUID(1)
	logID := goalTestUUID(2)
	goalID := goalTestUUID(4)
	ts := goalTestTimestamp()

	mock := &mockActivityLogGoalResponseQuerier{
		ListActivityLogsByCompanyFn: func(ctx context.Context, arg db.ListActivityLogsByCompanyParams) ([]db.ListActivityLogsByCompanyRow, error) {
			return []db.ListActivityLogsByCompanyRow{
				{
					ID:           logID,
					CompanyID:    companyID,
					Subject:      test.NewValidText("QBR"),
					ActivityDate: test.NewValidTimestamptz(time.Date(2026, 3, 13, 15, 0, 0, 0, time.UTC)),
					CreatedAt:    ts,
					UpdatedAt:    ts,
				},
			}, nil
		},
		CountActivityLogsByCompanyFn: func(ctx context.Context, companyID pgtype.UUID) (int64, error) {
			return 1, nil
		},
		ListActivityLogGoalsByIDsFn: func(ctx context.Context, ids []pgtype.UUID) ([]db.ListActivityLogGoalsByActivityLogIDsRow, error) {
			return []db.ListActivityLogGoalsByActivityLogIDsRow{
				{
					ActivityLogID: logID,
					GoalID:        goalID,
					GoalTitle:     "Expand deployment",
					GoalStatus:    "complete",
				},
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodGet, "/api/companies/01000000-0000-0000-0000-000000000000/activity-logs", nil)
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	rr := httptest.NewRecorder()

	server.handleListActivityLogs(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	payload := decodeJSONMap(t, rr.Body)
	logs, ok := payload["logs"].([]any)
	if !ok || len(logs) != 1 {
		t.Fatalf("unexpected logs payload: %#v", payload["logs"])
	}

	firstLog, ok := logs[0].(map[string]any)
	if !ok {
		t.Fatalf("unexpected log payload: %#v", logs[0])
	}
	goals, ok := firstLog["goals"].([]any)
	if !ok {
		t.Fatalf("expected log response to include goals field, got %#v", firstLog)
	}
	if len(goals) != 1 {
		t.Fatalf("expected 1 linked goal, got %#v", goals)
	}
}
