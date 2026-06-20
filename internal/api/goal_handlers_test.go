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

type mockGoalQuerier struct {
	db.Querier

	GetUserIDByEmailFn              func(ctx context.Context, email string) (pgtype.UUID, error)
	GetUserByIDFn                   func(ctx context.Context, id pgtype.UUID) (db.User, error)
	CreateAccountGoalFn             func(ctx context.Context, arg db.CreateAccountGoalParams) (db.CreateAccountGoalRow, error)
	ListCompanyGoalsFn              func(ctx context.Context, companyID pgtype.UUID) ([]db.ListCompanyGoalsRow, error)
	ListTasksByCompanyWithDetailsFn func(ctx context.Context, arg db.ListTasksByCompanyWithDetailsParams) ([]db.ListTasksByCompanyWithDetailsRow, error)
	ListGoalLinkedActivitiesFn      func(ctx context.Context, companyID pgtype.UUID) ([]db.ListGoalLinkedActivitiesByCompanyRow, error)
	GetAccountGoalFn                func(ctx context.Context, id pgtype.UUID) (db.GetAccountGoalRow, error)
	UpdateAccountGoalFn             func(ctx context.Context, arg db.UpdateAccountGoalParams) (db.UpdateAccountGoalRow, error)
	DeleteAccountGoalFn             func(ctx context.Context, id pgtype.UUID) error
	CreateAuditLogFn                func(ctx context.Context, arg db.CreateAuditLogParams) (db.AuditLog, error)
}

func (m *mockGoalQuerier) GetUserIDByEmail(ctx context.Context, email string) (pgtype.UUID, error) {
	if m.GetUserIDByEmailFn != nil {
		return m.GetUserIDByEmailFn(ctx, email)
	}
	return pgtype.UUID{}, pgx.ErrNoRows
}

func (m *mockGoalQuerier) GetUserByID(ctx context.Context, id pgtype.UUID) (db.User, error) {
	if m.GetUserByIDFn != nil {
		return m.GetUserByIDFn(ctx, id)
	}
	return db.User{}, pgx.ErrNoRows
}

func (m *mockGoalQuerier) CreateAccountGoal(ctx context.Context, arg db.CreateAccountGoalParams) (db.CreateAccountGoalRow, error) {
	if m.CreateAccountGoalFn != nil {
		return m.CreateAccountGoalFn(ctx, arg)
	}
	return db.CreateAccountGoalRow{}, nil
}

func (m *mockGoalQuerier) ListCompanyGoals(ctx context.Context, companyID pgtype.UUID) ([]db.ListCompanyGoalsRow, error) {
	if m.ListCompanyGoalsFn != nil {
		return m.ListCompanyGoalsFn(ctx, companyID)
	}
	return nil, nil
}

func (m *mockGoalQuerier) ListTasksByCompanyWithDetails(ctx context.Context, arg db.ListTasksByCompanyWithDetailsParams) ([]db.ListTasksByCompanyWithDetailsRow, error) {
	if m.ListTasksByCompanyWithDetailsFn != nil {
		return m.ListTasksByCompanyWithDetailsFn(ctx, arg)
	}
	return nil, nil
}

func (m *mockGoalQuerier) ListGoalLinkedActivitiesByCompany(ctx context.Context, companyID pgtype.UUID) ([]db.ListGoalLinkedActivitiesByCompanyRow, error) {
	if m.ListGoalLinkedActivitiesFn != nil {
		return m.ListGoalLinkedActivitiesFn(ctx, companyID)
	}
	return nil, nil
}

func (m *mockGoalQuerier) GetAccountGoal(ctx context.Context, id pgtype.UUID) (db.GetAccountGoalRow, error) {
	if m.GetAccountGoalFn != nil {
		return m.GetAccountGoalFn(ctx, id)
	}
	return db.GetAccountGoalRow{}, pgx.ErrNoRows
}

func (m *mockGoalQuerier) UpdateAccountGoal(ctx context.Context, arg db.UpdateAccountGoalParams) (db.UpdateAccountGoalRow, error) {
	if m.UpdateAccountGoalFn != nil {
		return m.UpdateAccountGoalFn(ctx, arg)
	}
	return db.UpdateAccountGoalRow{}, nil
}

func (m *mockGoalQuerier) DeleteAccountGoal(ctx context.Context, id pgtype.UUID) error {
	if m.DeleteAccountGoalFn != nil {
		return m.DeleteAccountGoalFn(ctx, id)
	}
	return nil
}

func (m *mockGoalQuerier) CreateAuditLog(ctx context.Context, arg db.CreateAuditLogParams) (db.AuditLog, error) {
	if m.CreateAuditLogFn != nil {
		return m.CreateAuditLogFn(ctx, arg)
	}
	return db.AuditLog{}, nil
}

func goalTestUUID(first byte) pgtype.UUID {
	return test.NewUUID([16]byte{first, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
}

func goalTestDate(year int, month time.Month, day int) pgtype.Date {
	return pgtype.Date{
		Time:  time.Date(year, month, day, 0, 0, 0, 0, time.UTC),
		Valid: true,
	}
}

func goalTestTimestamp() pgtype.Timestamptz {
	return test.NewValidTimestamptz(time.Date(2026, 3, 13, 15, 0, 0, 0, time.UTC))
}

func goalAuthContext(req *http.Request, email string) *http.Request {
	return req.WithContext(context.WithValue(req.Context(), userContextKey, &auth.User{
		Email: email,
		Name:  "Goal Tester",
		Role:  "user",
	}))
}

func TestGoalCreateSuccess(t *testing.T) {
	companyID := goalTestUUID(1)
	goalID := goalTestUUID(2)
	ownerID := goalTestUUID(3)
	ts := goalTestTimestamp()
	auditCh := make(chan db.CreateAuditLogParams, 1)

	mock := &mockGoalQuerier{
		CreateAccountGoalFn: func(ctx context.Context, arg db.CreateAccountGoalParams) (db.CreateAccountGoalRow, error) {
			if uuidToString(arg.CompanyID) != uuidToString(companyID) {
				t.Fatalf("unexpected company id: %s", uuidToString(arg.CompanyID))
			}
			if uuidToString(arg.OwnerUserID) != uuidToString(ownerID) {
				t.Fatalf("unexpected owner id: %s", uuidToString(arg.OwnerUserID))
			}
			if arg.Title != "Launch production" {
				t.Fatalf("unexpected title: %s", arg.Title)
			}
			return db.CreateAccountGoalRow{
				ID:          goalID,
				CompanyID:   companyID,
				Title:       arg.Title,
				Description: test.NewValidText("Reach prod by end of quarter"),
				Status:      "on_track",
				OwnerUserID: ownerID,
				OwnerName:   test.NewValidText("Owner User"),
				StartDate:   goalTestDate(2026, time.March, 1),
				TargetDate:  goalTestDate(2026, time.June, 30),
				SortOrder:   2,
				CreatedAt:   ts,
				UpdatedAt:   ts,
			}, nil
		},
		CreateAuditLogFn: func(ctx context.Context, arg db.CreateAuditLogParams) (db.AuditLog, error) {
			auditCh <- arg
			return db.AuditLog{}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	body := `{"title":"Launch production","description":"Reach prod by end of quarter","status":"on_track","ownerUserId":"03000000-0000-0000-0000-000000000000","startDate":"2026-03-01","targetDate":"2026-06-30","sortOrder":2}`
	req := httptest.NewRequest(http.MethodPost, "/api/companies/01000000-0000-0000-0000-000000000000/goals", bytes.NewBufferString(body))
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	req = goalAuthContext(req, "owner@solo.io")
	rr := httptest.NewRecorder()

	server.handleCreateGoal(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusCreated, rr.Body.String())
	}

	var resp GoalResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if resp.ID != "02000000-0000-0000-0000-000000000000" {
		t.Fatalf("unexpected goal id: %s", resp.ID)
	}
	if resp.OwnerName != "Owner User" {
		t.Fatalf("unexpected owner name: %s", resp.OwnerName)
	}
	if resp.Description == nil || *resp.Description != "Reach prod by end of quarter" {
		t.Fatalf("unexpected description: %#v", resp.Description)
	}

	select {
	case auditEntry := <-auditCh:
		if auditEntry.ResourceType != "goal" {
			t.Fatalf("unexpected audit resource type: %s", auditEntry.ResourceType)
		}
		if auditEntry.Action != "create" {
			t.Fatalf("unexpected audit action: %s", auditEntry.Action)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for goal create audit log")
	}
}

func TestGoalCreateMissingTitle(t *testing.T) {
	server := NewServer(nil, test.TestLogger(t), WithQueries(&mockGoalQuerier{}))

	req := httptest.NewRequest(http.MethodPost, "/api/companies/01000000-0000-0000-0000-000000000000/goals", bytes.NewBufferString(`{"status":"on_track"}`))
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	req = goalAuthContext(req, "owner@solo.io")
	rr := httptest.NewRecorder()

	server.handleCreateGoal(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusBadRequest, rr.Body.String())
	}
}

func TestGoalCreateInvalidStatus(t *testing.T) {
	server := NewServer(nil, test.TestLogger(t), WithQueries(&mockGoalQuerier{}))

	req := httptest.NewRequest(http.MethodPost, "/api/companies/01000000-0000-0000-0000-000000000000/goals", bytes.NewBufferString(`{"title":"Bad goal","status":"not_real"}`))
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	req = goalAuthContext(req, "owner@solo.io")
	rr := httptest.NewRecorder()

	server.handleCreateGoal(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusBadRequest, rr.Body.String())
	}
}

func TestGoalCreateStructuredFields(t *testing.T) {
	companyID := goalTestUUID(1)
	goalID := goalTestUUID(2)
	ownerID := goalTestUUID(3)
	ts := goalTestTimestamp()

	mock := &mockGoalQuerier{
		CreateAccountGoalFn: func(ctx context.Context, arg db.CreateAccountGoalParams) (db.CreateAccountGoalRow, error) {
			if !arg.GoalStatement.Valid || arg.GoalStatement.String != "Enable production use of Gloo Gateway." {
				t.Fatalf("unexpected goal statement: %#v", arg.GoalStatement)
			}
			if !arg.WhyThisMatters.Valid || arg.WhyThisMatters.String != "Production adoption proves retained value." {
				t.Fatalf("unexpected why this matters: %#v", arg.WhyThisMatters)
			}
			if !arg.EvidenceSummary.Valid || arg.EvidenceSummary.String != "Architecture doc and recent calls identify production readiness." {
				t.Fatalf("unexpected evidence summary: %#v", arg.EvidenceSummary)
			}
			if string(arg.SuccessIndicators) != `["Production environment identified","Cutover complete"]` {
				t.Fatalf("unexpected success indicators: %s", string(arg.SuccessIndicators))
			}
			if arg.Priority != "high" {
				t.Fatalf("unexpected priority: %s", arg.Priority)
			}

			return db.CreateAccountGoalRow{
				ID:                goalID,
				CompanyID:         companyID,
				Title:             arg.Title,
				GoalStatement:     arg.GoalStatement,
				WhyThisMatters:    arg.WhyThisMatters,
				EvidenceSummary:   arg.EvidenceSummary,
				SuccessIndicators: arg.SuccessIndicators,
				Priority:          arg.Priority,
				Status:            arg.Status,
				OwnerUserID:       ownerID,
				OwnerName:         test.NewValidText("Owner User"),
				CreatedAt:         ts,
				UpdatedAt:         ts,
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	body := `{"title":"Production adoption","goalStatement":"Enable production use of Gloo Gateway.","whyThisMatters":"Production adoption proves retained value.","evidenceSummary":"Architecture doc and recent calls identify production readiness.","successIndicators":["Production environment identified","Cutover complete"],"priority":"high","ownerUserId":"03000000-0000-0000-0000-000000000000"}`
	req := httptest.NewRequest(http.MethodPost, "/api/companies/01000000-0000-0000-0000-000000000000/goals", bytes.NewBufferString(body))
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	req = goalAuthContext(req, "owner@solo.io")
	rr := httptest.NewRecorder()

	server.handleCreateGoal(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusCreated, rr.Body.String())
	}

	var resp GoalResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.GoalStatement == nil || *resp.GoalStatement != "Enable production use of Gloo Gateway." {
		t.Fatalf("unexpected goal statement: %#v", resp.GoalStatement)
	}
	if resp.WhyThisMatters == nil || *resp.WhyThisMatters != "Production adoption proves retained value." {
		t.Fatalf("unexpected why this matters: %#v", resp.WhyThisMatters)
	}
	if resp.EvidenceSummary == nil || *resp.EvidenceSummary != "Architecture doc and recent calls identify production readiness." {
		t.Fatalf("unexpected evidence summary: %#v", resp.EvidenceSummary)
	}
	if len(resp.SuccessIndicators) != 2 || resp.SuccessIndicators[0] != "Production environment identified" || resp.SuccessIndicators[1] != "Cutover complete" {
		t.Fatalf("unexpected success indicators: %#v", resp.SuccessIndicators)
	}
	if resp.Priority != "high" {
		t.Fatalf("unexpected priority: %s", resp.Priority)
	}
}

func TestGoalCreateStructuredFieldsRejectsInvalidPriority(t *testing.T) {
	server := NewServer(nil, test.TestLogger(t), WithQueries(&mockGoalQuerier{}))

	req := httptest.NewRequest(http.MethodPost, "/api/companies/01000000-0000-0000-0000-000000000000/goals", bytes.NewBufferString(`{"title":"Bad goal","priority":"certain"}`))
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	req = goalAuthContext(req, "owner@solo.io")
	rr := httptest.NewRecorder()

	server.handleCreateGoal(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusBadRequest, rr.Body.String())
	}
}

func TestGoalListGroupsTasks(t *testing.T) {
	companyID := goalTestUUID(1)
	goalOneID := goalTestUUID(2)
	goalTwoID := goalTestUUID(3)
	taskOneID := goalTestUUID(10)
	taskTwoID := goalTestUUID(11)
	ts := goalTestTimestamp()
	taskListCalls := 0

	mock := &mockGoalQuerier{
		ListCompanyGoalsFn: func(ctx context.Context, id pgtype.UUID) ([]db.ListCompanyGoalsRow, error) {
			return []db.ListCompanyGoalsRow{
				{
					ID:          goalOneID,
					CompanyID:   companyID,
					Title:       "Primary goal",
					Status:      "on_track",
					OwnerUserID: goalTestUUID(9),
					OwnerName:   test.NewValidText("Owner One"),
					CreatedAt:   ts,
					UpdatedAt:   ts,
				},
				{
					ID:          goalTwoID,
					CompanyID:   companyID,
					Title:       "Secondary goal",
					Status:      "complete",
					OwnerUserID: goalTestUUID(8),
					OwnerName:   test.NewValidText("Owner Two"),
					CreatedAt:   ts,
					UpdatedAt:   ts,
				},
			}, nil
		},
		ListTasksByCompanyWithDetailsFn: func(ctx context.Context, arg db.ListTasksByCompanyWithDetailsParams) ([]db.ListTasksByCompanyWithDetailsRow, error) {
			taskListCalls++
			return []db.ListTasksByCompanyWithDetailsRow{
				{
					ID:          taskOneID,
					CompanyID:   companyID,
					GoalID:      goalOneID,
					Action:      test.NewValidText("Schedule architecture review"),
					Status:      test.NewValidText("in_progress"),
					Priority:    test.NewValidText("high"),
					DueDate:     test.NewValidTimestamptz(time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC)),
					CreatedAt:   ts,
					UpdatedAt:   ts,
					Source:      "local",
					SourceID:    "task-1",
					Description: test.NewValidText("Review target architecture"),
				},
				{
					ID:        taskTwoID,
					CompanyID: companyID,
					GoalID:    goalTwoID,
					Action:    test.NewValidText("Finalize success plan"),
					Status:    test.NewValidText("pending"),
					Priority:  test.NewValidText("medium"),
					CreatedAt: ts,
					UpdatedAt: ts,
					Source:    "local",
					SourceID:  "task-2",
				},
				{
					ID:        goalTestUUID(12),
					CompanyID: companyID,
					Action:    test.NewValidText("Standalone task"),
					Status:    test.NewValidText("pending"),
					Priority:  test.NewValidText("low"),
					CreatedAt: ts,
					UpdatedAt: ts,
					Source:    "local",
					SourceID:  "task-3",
				},
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodGet, "/api/companies/01000000-0000-0000-0000-000000000000/goals", nil)
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	req = goalAuthContext(req, "owner@solo.io")
	rr := httptest.NewRecorder()

	server.handleListCompanyGoals(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if taskListCalls != 1 {
		t.Fatalf("expected one company task query, got %d", taskListCalls)
	}

	var resp []GoalResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if len(resp) != 2 {
		t.Fatalf("expected 2 goals, got %d", len(resp))
	}
	if len(resp[0].Tasks) != 1 || resp[0].Tasks[0].Title != "Schedule architecture review" {
		t.Fatalf("unexpected tasks for first goal: %#v", resp[0].Tasks)
	}
	if len(resp[1].Tasks) != 1 || resp[1].Tasks[0].Title != "Finalize success plan" {
		t.Fatalf("unexpected tasks for second goal: %#v", resp[1].Tasks)
	}
}

func TestGoalListStructuredFields(t *testing.T) {
	companyID := goalTestUUID(1)
	goalID := goalTestUUID(2)
	ts := goalTestTimestamp()

	mock := &mockGoalQuerier{
		ListCompanyGoalsFn: func(ctx context.Context, id pgtype.UUID) ([]db.ListCompanyGoalsRow, error) {
			return []db.ListCompanyGoalsRow{
				{
					ID:                goalID,
					CompanyID:         companyID,
					Title:             "Production adoption",
					GoalStatement:     test.NewValidText("Enable production use of Gloo Gateway."),
					WhyThisMatters:    test.NewValidText("Production adoption proves retained value."),
					EvidenceSummary:   test.NewValidText("Architecture doc and recent calls identify production readiness."),
					SuccessIndicators: []byte(`["Production environment identified","Cutover complete"]`),
					Priority:          "high",
					Status:            "on_track",
					OwnerUserID:       goalTestUUID(9),
					OwnerName:         test.NewValidText("Owner One"),
					CreatedAt:         ts,
					UpdatedAt:         ts,
				},
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodGet, "/api/companies/01000000-0000-0000-0000-000000000000/goals", nil)
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	req = goalAuthContext(req, "owner@solo.io")
	rr := httptest.NewRecorder()

	server.handleListCompanyGoals(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	var resp []GoalResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp) != 1 {
		t.Fatalf("expected 1 goal, got %d", len(resp))
	}
	if resp[0].GoalStatement == nil || *resp[0].GoalStatement != "Enable production use of Gloo Gateway." {
		t.Fatalf("unexpected goal statement: %#v", resp[0].GoalStatement)
	}
	if resp[0].Priority != "high" {
		t.Fatalf("unexpected priority: %s", resp[0].Priority)
	}
	if len(resp[0].SuccessIndicators) != 2 {
		t.Fatalf("unexpected success indicators: %#v", resp[0].SuccessIndicators)
	}
}

func TestGoalUpdateClearsNullableFields(t *testing.T) {
	goalID := goalTestUUID(2)
	companyID := goalTestUUID(1)
	ts := goalTestTimestamp()

	mock := &mockGoalQuerier{
		UpdateAccountGoalFn: func(ctx context.Context, arg db.UpdateAccountGoalParams) (db.UpdateAccountGoalRow, error) {
			if !arg.ClearDescription || !arg.ClearStartDate || !arg.ClearTargetDate {
				t.Fatalf("expected clear flags to be true: %#v", arg)
			}
			if !arg.StatusSet || arg.Status != "at_risk" {
				t.Fatalf("unexpected status patch: %#v", arg)
			}
			return db.UpdateAccountGoalRow{
				ID:          goalID,
				CompanyID:   companyID,
				Title:       "Updated goal",
				Status:      "at_risk",
				OwnerUserID: goalTestUUID(3),
				OwnerName:   test.NewValidText("Owner User"),
				SortOrder:   4,
				CreatedAt:   ts,
				UpdatedAt:   ts,
			}, nil
		},
		GetAccountGoalFn: func(ctx context.Context, id pgtype.UUID) (db.GetAccountGoalRow, error) {
			return db.GetAccountGoalRow{
				ID:          goalID,
				CompanyID:   companyID,
				Title:       "Current goal",
				Status:      "on_track",
				OwnerUserID: goalTestUUID(3),
				OwnerName:   test.NewValidText("Owner User"),
				CreatedAt:   ts,
				UpdatedAt:   ts,
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	body := `{"title":"Updated goal","status":"at_risk","description":null,"startDate":null,"targetDate":null,"sortOrder":4}`
	req := httptest.NewRequest(http.MethodPatch, "/api/goals/02000000-0000-0000-0000-000000000000", bytes.NewBufferString(body))
	req.SetPathValue("id", "02000000-0000-0000-0000-000000000000")
	req = goalAuthContext(req, "owner@solo.io")
	rr := httptest.NewRecorder()

	server.handleUpdateGoal(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	var resp GoalResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if resp.Description != nil || resp.StartDate != nil || resp.TargetDate != nil {
		t.Fatalf("expected cleared nullable fields, got %#v", resp)
	}
}

func TestGoalUpdateStructuredFields(t *testing.T) {
	goalID := goalTestUUID(2)
	companyID := goalTestUUID(1)
	ts := goalTestTimestamp()

	mock := &mockGoalQuerier{
		UpdateAccountGoalFn: func(ctx context.Context, arg db.UpdateAccountGoalParams) (db.UpdateAccountGoalRow, error) {
			if !arg.ClearGoalStatement {
				t.Fatalf("expected goal statement clear flag: %#v", arg)
			}
			if !arg.WhyThisMattersSet || !arg.WhyThisMatters.Valid || arg.WhyThisMatters.String != "Retains strategic platform value." {
				t.Fatalf("unexpected why this matters patch: %#v", arg)
			}
			if !arg.EvidenceSummarySet || !arg.EvidenceSummary.Valid || arg.EvidenceSummary.String != "Recent activity identifies rollout blockers." {
				t.Fatalf("unexpected evidence summary patch: %#v", arg)
			}
			if !arg.SuccessIndicatorsSet || string(arg.SuccessIndicators) != `["Blockers resolved"]` {
				t.Fatalf("unexpected success indicators patch: %#v", arg)
			}
			if !arg.PrioritySet || arg.Priority != "low" {
				t.Fatalf("unexpected priority patch: %#v", arg)
			}
			return db.UpdateAccountGoalRow{
				ID:                goalID,
				CompanyID:         companyID,
				Title:             "Updated goal",
				WhyThisMatters:    arg.WhyThisMatters,
				EvidenceSummary:   arg.EvidenceSummary,
				SuccessIndicators: arg.SuccessIndicators,
				Priority:          arg.Priority,
				Status:            "on_track",
				OwnerUserID:       goalTestUUID(3),
				OwnerName:         test.NewValidText("Owner User"),
				CreatedAt:         ts,
				UpdatedAt:         ts,
			}, nil
		},
		GetAccountGoalFn: func(ctx context.Context, id pgtype.UUID) (db.GetAccountGoalRow, error) {
			return db.GetAccountGoalRow{
				ID:            goalID,
				CompanyID:     companyID,
				Title:         "Current goal",
				GoalStatement: test.NewValidText("Old statement"),
				Priority:      "medium",
				Status:        "on_track",
				OwnerUserID:   goalTestUUID(3),
				OwnerName:     test.NewValidText("Owner User"),
				CreatedAt:     ts,
				UpdatedAt:     ts,
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	body := `{"goalStatement":null,"whyThisMatters":"Retains strategic platform value.","evidenceSummary":"Recent activity identifies rollout blockers.","successIndicators":["Blockers resolved"],"priority":"low"}`
	req := httptest.NewRequest(http.MethodPatch, "/api/goals/02000000-0000-0000-0000-000000000000", bytes.NewBufferString(body))
	req.SetPathValue("id", "02000000-0000-0000-0000-000000000000")
	req = goalAuthContext(req, "owner@solo.io")
	rr := httptest.NewRecorder()

	server.handleUpdateGoal(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	var resp GoalResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.GoalStatement != nil {
		t.Fatalf("expected cleared goal statement, got %#v", resp.GoalStatement)
	}
	if resp.WhyThisMatters == nil || *resp.WhyThisMatters != "Retains strategic platform value." {
		t.Fatalf("unexpected why this matters: %#v", resp.WhyThisMatters)
	}
	if resp.Priority != "low" {
		t.Fatalf("unexpected priority: %s", resp.Priority)
	}
}

func TestGoalDelete(t *testing.T) {
	goalID := goalTestUUID(2)
	companyID := goalTestUUID(1)
	ts := goalTestTimestamp()
	auditCh := make(chan db.CreateAuditLogParams, 1)

	mock := &mockGoalQuerier{
		GetAccountGoalFn: func(ctx context.Context, id pgtype.UUID) (db.GetAccountGoalRow, error) {
			return db.GetAccountGoalRow{
				ID:          goalID,
				CompanyID:   companyID,
				Title:       "Delete me",
				Status:      "on_track",
				OwnerUserID: goalTestUUID(3),
				OwnerName:   test.NewValidText("Owner User"),
				CreatedAt:   ts,
				UpdatedAt:   ts,
			}, nil
		},
		DeleteAccountGoalFn: func(ctx context.Context, id pgtype.UUID) error {
			if uuidToString(id) != uuidToString(goalID) {
				t.Fatalf("unexpected delete id: %s", uuidToString(id))
			}
			return nil
		},
		CreateAuditLogFn: func(ctx context.Context, arg db.CreateAuditLogParams) (db.AuditLog, error) {
			auditCh <- arg
			return db.AuditLog{}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodDelete, "/api/goals/02000000-0000-0000-0000-000000000000", nil)
	req.SetPathValue("id", "02000000-0000-0000-0000-000000000000")
	req = goalAuthContext(req, "owner@solo.io")
	rr := httptest.NewRecorder()

	server.handleDeleteGoal(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusNoContent, rr.Body.String())
	}

	select {
	case auditEntry := <-auditCh:
		if auditEntry.ResourceType != "goal" || auditEntry.Action != "delete" {
			t.Fatalf("unexpected delete audit entry: %#v", auditEntry)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for goal delete audit log")
	}
}

func TestGoalCreateDefaultsOwnerFromAuthenticatedEmail(t *testing.T) {
	ownerID := goalTestUUID(3)
	companyID := goalTestUUID(1)
	goalID := goalTestUUID(2)
	ts := goalTestTimestamp()
	lookedUpEmail := ""

	mock := &mockGoalQuerier{
		GetUserIDByEmailFn: func(ctx context.Context, email string) (pgtype.UUID, error) {
			lookedUpEmail = email
			return ownerID, nil
		},
		CreateAccountGoalFn: func(ctx context.Context, arg db.CreateAccountGoalParams) (db.CreateAccountGoalRow, error) {
			if uuidToString(arg.OwnerUserID) != uuidToString(ownerID) {
				t.Fatalf("expected defaulted owner id %s, got %s", uuidToString(ownerID), uuidToString(arg.OwnerUserID))
			}
			return db.CreateAccountGoalRow{
				ID:          goalID,
				CompanyID:   companyID,
				Title:       arg.Title,
				Status:      "on_track",
				OwnerUserID: ownerID,
				OwnerName:   test.NewValidText("Goal Tester"),
				CreatedAt:   ts,
				UpdatedAt:   ts,
			}, nil
		},
	}

	server := NewServer(nil, test.TestLogger(t), WithQueries(mock))

	req := httptest.NewRequest(http.MethodPost, "/api/companies/01000000-0000-0000-0000-000000000000/goals", bytes.NewBufferString(`{"title":"Default owner goal"}`))
	req.SetPathValue("id", "01000000-0000-0000-0000-000000000000")
	req = goalAuthContext(req, "default-owner@solo.io")
	rr := httptest.NewRecorder()

	server.handleCreateGoal(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("status=%d want=%d body=%s", rr.Code, http.StatusCreated, rr.Body.String())
	}
	if lookedUpEmail != "default-owner@solo.io" {
		t.Fatalf("expected owner lookup by authenticated email, got %q", lookedUpEmail)
	}
}
