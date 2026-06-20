package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/test"
)

type taskGoalMockQuerier struct {
	db.Querier

	GetAccountGoalFn                func(ctx context.Context, id pgtype.UUID) (db.GetAccountGoalRow, error)
	CreateTaskWithAssigneeFn        func(ctx context.Context, arg db.CreateTaskWithAssigneeParams) (db.Task, error)
	AddTaskAccountFn                func(ctx context.Context, arg db.AddTaskAccountParams) error
	CreateAuditLogFn                func(ctx context.Context, arg db.CreateAuditLogParams) (db.AuditLog, error)
	GetTaskByIDFn                   func(ctx context.Context, id pgtype.UUID) (db.Task, error)
	GetTaskAccountsFn               func(ctx context.Context, taskID pgtype.UUID) ([]db.GetTaskAccountsRow, error)
	UpdateTaskFieldsFn              func(ctx context.Context, arg db.UpdateTaskFieldsParams) (db.Task, error)
	GetUserByIDFn                   func(ctx context.Context, id pgtype.UUID) (db.User, error)
	ListTaskCommentsFn              func(ctx context.Context, taskID pgtype.UUID) ([]db.TaskComment, error)
	ListTasksByCompanyWithDetailsFn func(ctx context.Context, arg db.ListTasksByCompanyWithDetailsParams) ([]db.ListTasksByCompanyWithDetailsRow, error)
	GetCompanyByIDFn                func(ctx context.Context, id pgtype.UUID) (db.Company, error)
}

func (m *taskGoalMockQuerier) GetAccountGoal(ctx context.Context, id pgtype.UUID) (db.GetAccountGoalRow, error) {
	if m.GetAccountGoalFn != nil {
		return m.GetAccountGoalFn(ctx, id)
	}
	return db.GetAccountGoalRow{}, pgx.ErrNoRows
}

func (m *taskGoalMockQuerier) CreateTaskWithAssignee(ctx context.Context, arg db.CreateTaskWithAssigneeParams) (db.Task, error) {
	if m.CreateTaskWithAssigneeFn != nil {
		return m.CreateTaskWithAssigneeFn(ctx, arg)
	}
	return db.Task{}, nil
}

func (m *taskGoalMockQuerier) AddTaskAccount(ctx context.Context, arg db.AddTaskAccountParams) error {
	if m.AddTaskAccountFn != nil {
		return m.AddTaskAccountFn(ctx, arg)
	}
	return nil
}

func (m *taskGoalMockQuerier) CreateAuditLog(ctx context.Context, arg db.CreateAuditLogParams) (db.AuditLog, error) {
	if m.CreateAuditLogFn != nil {
		return m.CreateAuditLogFn(ctx, arg)
	}
	return db.AuditLog{}, nil
}

func (m *taskGoalMockQuerier) GetTaskByID(ctx context.Context, id pgtype.UUID) (db.Task, error) {
	if m.GetTaskByIDFn != nil {
		return m.GetTaskByIDFn(ctx, id)
	}
	return db.Task{}, pgx.ErrNoRows
}

func (m *taskGoalMockQuerier) GetTaskAccounts(ctx context.Context, taskID pgtype.UUID) ([]db.GetTaskAccountsRow, error) {
	if m.GetTaskAccountsFn != nil {
		return m.GetTaskAccountsFn(ctx, taskID)
	}
	return nil, nil
}

func (m *taskGoalMockQuerier) UpdateTaskFields(ctx context.Context, arg db.UpdateTaskFieldsParams) (db.Task, error) {
	if m.UpdateTaskFieldsFn != nil {
		return m.UpdateTaskFieldsFn(ctx, arg)
	}
	return db.Task{}, nil
}

func (m *taskGoalMockQuerier) GetUserByID(ctx context.Context, id pgtype.UUID) (db.User, error) {
	if m.GetUserByIDFn != nil {
		return m.GetUserByIDFn(ctx, id)
	}
	return db.User{}, pgx.ErrNoRows
}

func (m *taskGoalMockQuerier) ListTaskComments(ctx context.Context, taskID pgtype.UUID) ([]db.TaskComment, error) {
	if m.ListTaskCommentsFn != nil {
		return m.ListTaskCommentsFn(ctx, taskID)
	}
	return nil, nil
}

func (m *taskGoalMockQuerier) ListTasksByCompanyWithDetails(ctx context.Context, arg db.ListTasksByCompanyWithDetailsParams) ([]db.ListTasksByCompanyWithDetailsRow, error) {
	if m.ListTasksByCompanyWithDetailsFn != nil {
		return m.ListTasksByCompanyWithDetailsFn(ctx, arg)
	}
	return nil, nil
}

func (m *taskGoalMockQuerier) GetCompanyByID(ctx context.Context, id pgtype.UUID) (db.Company, error) {
	if m.GetCompanyByIDFn != nil {
		return m.GetCompanyByIDFn(ctx, id)
	}
	return db.Company{}, pgx.ErrNoRows
}

func taskGoalAuthContext(req *http.Request) *http.Request {
	return req.WithContext(context.WithValue(req.Context(), userContextKey, &auth.User{
		Email: "task-owner@solo.io",
		Name:  "Task Owner",
		Role:  "user",
	}))
}

func newTaskGoalTask(taskID, companyID, goalID pgtype.UUID, title string) db.Task {
	ts := goalTestTimestamp()
	task := db.Task{
		ID:            taskID,
		CompanyID:     companyID,
		Action:        test.NewValidText(title),
		Status:        test.NewValidText("in_progress"),
		Priority:      test.NewValidText("medium"),
		OwnerSourceID: test.NewValidText("task-owner@solo.io"),
		Source:        "local",
		SourceID:      "task-source",
		CreatedAt:     ts,
		UpdatedAt:     ts,
	}
	if goalID.Valid {
		task.GoalID = goalID
	}
	return task
}

func newTaskGoalResponseReader(t *testing.T, body *bytes.Buffer) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.NewDecoder(body).Decode(&decoded); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return decoded
}

func TestTaskGoalCreateRejectsMultiAccountLink(t *testing.T) {
	createCalled := false
	mock := &taskGoalMockQuerier{
		GetAccountGoalFn: func(ctx context.Context, id pgtype.UUID) (db.GetAccountGoalRow, error) {
			return db.GetAccountGoalRow{
				ID:        goalTestUUID(2),
				CompanyID: goalTestUUID(1),
				Title:     "Production rollout",
				Status:    "on_track",
			}, nil
		},
		CreateTaskWithAssigneeFn: func(ctx context.Context, arg db.CreateTaskWithAssigneeParams) (db.Task, error) {
			createCalled = true
			return db.Task{}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	body := `{"accountIds":["01000000-0000-0000-0000-000000000000","02000000-0000-0000-0000-000000000000"],"title":"Linked task","goalId":"02000000-0000-0000-0000-000000000000"}`
	req := httptest.NewRequest(http.MethodPost, "/api/tasks", bytes.NewBufferString(body))
	req = taskGoalAuthContext(req)
	rr := httptest.NewRecorder()

	server.handleCreateTask(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusBadRequest, rr.Body.String())
	}
	if createCalled {
		t.Fatal("expected create task not to be called")
	}
}

func TestTaskGoalCreatePassesGoalIDOnCreate(t *testing.T) {
	companyID := goalTestUUID(1)
	goalID := goalTestUUID(2)
	taskID := goalTestUUID(4)
	capturedGoalID := pgtype.UUID{}

	mock := &taskGoalMockQuerier{
		GetAccountGoalFn: func(ctx context.Context, id pgtype.UUID) (db.GetAccountGoalRow, error) {
			return db.GetAccountGoalRow{
				ID:        goalID,
				CompanyID: companyID,
				Title:     "Production rollout",
				Status:    "on_track",
			}, nil
		},
		CreateTaskWithAssigneeFn: func(ctx context.Context, arg db.CreateTaskWithAssigneeParams) (db.Task, error) {
			capturedGoalID = arg.GoalID
			return newTaskGoalTask(taskID, companyID, arg.GoalID, "Linked task"), nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	body := `{"accountIds":["01000000-0000-0000-0000-000000000000"],"title":"Linked task","goalId":"02000000-0000-0000-0000-000000000000"}`
	req := httptest.NewRequest(http.MethodPost, "/api/tasks", bytes.NewBufferString(body))
	req = taskGoalAuthContext(req)
	rr := httptest.NewRecorder()

	server.handleCreateTask(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusCreated, rr.Body.String())
	}
	if uuidToString(capturedGoalID) != uuidToString(goalID) {
		t.Fatalf("expected goal id %s, got %s", uuidToString(goalID), uuidToString(capturedGoalID))
	}

	resp := newTaskGoalResponseReader(t, rr.Body)
	if got, ok := resp["goalId"].(string); !ok || got != uuidToString(goalID) {
		t.Fatalf("expected response goalId %s, got %#v", uuidToString(goalID), resp["goalId"])
	}
}

func TestTaskGoalUpdateRejectsMultiAccountLink(t *testing.T) {
	updateCalled := false
	taskID := goalTestUUID(4)
	mock := &taskGoalMockQuerier{
		GetTaskByIDFn: func(ctx context.Context, id pgtype.UUID) (db.Task, error) {
			return newTaskGoalTask(taskID, goalTestUUID(1), pgtype.UUID{}, "Existing task"), nil
		},
		GetTaskAccountsFn: func(ctx context.Context, taskID pgtype.UUID) ([]db.GetTaskAccountsRow, error) {
			return []db.GetTaskAccountsRow{
				{ID: goalTestUUID(1), Name: test.NewValidText("Acme")},
				{ID: goalTestUUID(2), Name: test.NewValidText("Beta")},
			}, nil
		},
		GetAccountGoalFn: func(ctx context.Context, id pgtype.UUID) (db.GetAccountGoalRow, error) {
			return db.GetAccountGoalRow{
				ID:        goalTestUUID(9),
				CompanyID: goalTestUUID(1),
				Title:     "Production rollout",
				Status:    "on_track",
			}, nil
		},
		UpdateTaskFieldsFn: func(ctx context.Context, arg db.UpdateTaskFieldsParams) (db.Task, error) {
			updateCalled = true
			return db.Task{}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodPatch, "/api/tasks/04000000-0000-0000-0000-000000000000", bytes.NewBufferString(`{"goalId":"09000000-0000-0000-0000-000000000000"}`))
	req.SetPathValue("id", "04000000-0000-0000-0000-000000000000")
	req = taskGoalAuthContext(req)
	rr := httptest.NewRecorder()

	server.handleUpdateTask(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusBadRequest, rr.Body.String())
	}
	if updateCalled {
		t.Fatal("expected update task not to be called")
	}
}

func TestTaskGoalUpdateUsesLegacyCompanyWhenNoTaskAccounts(t *testing.T) {
	taskID := goalTestUUID(4)
	goalID := goalTestUUID(9)
	companyID := goalTestUUID(1)
	capturedGoalID := ""

	mock := &taskGoalMockQuerier{
		GetTaskByIDFn: func(ctx context.Context, id pgtype.UUID) (db.Task, error) {
			return newTaskGoalTask(taskID, companyID, pgtype.UUID{}, "Existing task"), nil
		},
		GetTaskAccountsFn: func(ctx context.Context, taskID pgtype.UUID) ([]db.GetTaskAccountsRow, error) {
			return nil, nil
		},
		GetAccountGoalFn: func(ctx context.Context, id pgtype.UUID) (db.GetAccountGoalRow, error) {
			return db.GetAccountGoalRow{
				ID:        goalID,
				CompanyID: companyID,
				Title:     "Production rollout",
				Status:    "on_track",
			}, nil
		},
		UpdateTaskFieldsFn: func(ctx context.Context, arg db.UpdateTaskFieldsParams) (db.Task, error) {
			capturedGoalID = arg.GoalID
			return newTaskGoalTask(taskID, companyID, goalID, "Existing task"), nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodPatch, "/api/tasks/04000000-0000-0000-0000-000000000000", bytes.NewBufferString(`{"goalId":"09000000-0000-0000-0000-000000000000"}`))
	req.SetPathValue("id", "04000000-0000-0000-0000-000000000000")
	req = taskGoalAuthContext(req)
	rr := httptest.NewRecorder()

	server.handleUpdateTask(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if capturedGoalID != uuidToString(goalID) {
		t.Fatalf("expected updated goal id %s, got %s", uuidToString(goalID), capturedGoalID)
	}

	resp := newTaskGoalResponseReader(t, rr.Body)
	if got, ok := resp["goalId"].(string); !ok || got != uuidToString(goalID) {
		t.Fatalf("expected response goalId %s, got %#v", uuidToString(goalID), resp["goalId"])
	}
}

func TestTaskGoalGetIncludesAccountsAndGoalID(t *testing.T) {
	taskID := goalTestUUID(4)
	companyID := goalTestUUID(1)
	goalID := goalTestUUID(9)

	mock := &taskGoalMockQuerier{
		GetTaskByIDFn: func(ctx context.Context, id pgtype.UUID) (db.Task, error) {
			return newTaskGoalTask(taskID, companyID, goalID, "Existing task"), nil
		},
		GetTaskAccountsFn: func(ctx context.Context, taskID pgtype.UUID) ([]db.GetTaskAccountsRow, error) {
			return []db.GetTaskAccountsRow{
				{ID: companyID, Name: test.NewValidText("Acme"), HealthStatus: test.NewValidText("healthy")},
			}, nil
		},
		ListTaskCommentsFn: func(ctx context.Context, taskID pgtype.UUID) ([]db.TaskComment, error) {
			return nil, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/04000000-0000-0000-0000-000000000000", nil)
	req.SetPathValue("id", "04000000-0000-0000-0000-000000000000")
	req = taskGoalAuthContext(req)
	rr := httptest.NewRecorder()

	server.handleGetTask(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	resp := newTaskGoalResponseReader(t, rr.Body)
	if got, ok := resp["goalId"].(string); !ok || got != uuidToString(goalID) {
		t.Fatalf("expected response goalId %s, got %#v", uuidToString(goalID), resp["goalId"])
	}
	accounts, ok := resp["accounts"].([]any)
	if !ok || len(accounts) != 1 {
		t.Fatalf("expected one account, got %#v", resp["accounts"])
	}
}

func TestTaskGoalCompanyTasksIncludeGoalID(t *testing.T) {
	companyID := goalTestUUID(1)
	goalID := goalTestUUID(9)
	mock := &taskGoalMockQuerier{
		ListTasksByCompanyWithDetailsFn: func(ctx context.Context, arg db.ListTasksByCompanyWithDetailsParams) ([]db.ListTasksByCompanyWithDetailsRow, error) {
			return []db.ListTasksByCompanyWithDetailsRow{
				{
					ID:            goalTestUUID(4),
					CompanyID:     companyID,
					GoalID:        goalID,
					Action:        test.NewValidText("Existing task"),
					Status:        test.NewValidText("in_progress"),
					Priority:      test.NewValidText("medium"),
					OwnerSourceID: test.NewValidText("task-owner@solo.io"),
					Source:        "local",
					SourceID:      "task-source",
					CreatedAt:     goalTestTimestamp(),
					UpdatedAt:     goalTestTimestamp(),
				},
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodGet, "/api/companies/01000000-0000-0000-0000-000000000000/tasks", nil)
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	req = taskGoalAuthContext(req)
	rr := httptest.NewRecorder()

	server.handleGetCompanyTasks(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	var resp []map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp) != 1 {
		t.Fatalf("expected one task, got %d", len(resp))
	}
	if got, ok := resp[0]["goalId"].(string); !ok || got != uuidToString(goalID) {
		t.Fatalf("expected response goalId %s, got %#v", uuidToString(goalID), resp[0]["goalId"])
	}
}
