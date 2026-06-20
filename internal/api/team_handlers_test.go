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

type mockTeamQuerier struct {
	db.Querier
	ListTeamsByCompanyFn    func(ctx context.Context, companyID pgtype.UUID) ([]db.ListTeamsByCompanyRow, error)
	ListTeamMembersFn       func(ctx context.Context, teamID pgtype.UUID) ([]db.ListTeamMembersRow, error)
	ListTeamEnvironmentsFn  func(ctx context.Context, teamID pgtype.UUID) ([]db.ListTeamEnvironmentsRow, error)
	CreateTeamFn            func(ctx context.Context, arg db.CreateTeamParams) (db.AccountTeam, error)
	UpdateTeamFn            func(ctx context.Context, arg db.UpdateTeamParams) (db.AccountTeam, error)
	DeleteTeamFn            func(ctx context.Context, id pgtype.UUID) error
	AddTeamMemberFn         func(ctx context.Context, arg db.AddTeamMemberParams) error
	RemoveTeamMemberFn      func(ctx context.Context, arg db.RemoveTeamMemberParams) error
	LinkTeamEnvironmentFn   func(ctx context.Context, arg db.LinkTeamEnvironmentParams) error
	UnlinkTeamEnvironmentFn func(ctx context.Context, arg db.UnlinkTeamEnvironmentParams) error
	GetUserByEmailFn        func(ctx context.Context, email string) (db.User, error)
	GetTeamCompanyIDFn      func(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error)
}

func (m *mockTeamQuerier) ListTeamsByCompany(ctx context.Context, companyID pgtype.UUID) ([]db.ListTeamsByCompanyRow, error) {
	if m.ListTeamsByCompanyFn != nil {
		return m.ListTeamsByCompanyFn(ctx, companyID)
	}
	return []db.ListTeamsByCompanyRow{}, nil
}

func (m *mockTeamQuerier) ListTeamMembers(ctx context.Context, teamID pgtype.UUID) ([]db.ListTeamMembersRow, error) {
	if m.ListTeamMembersFn != nil {
		return m.ListTeamMembersFn(ctx, teamID)
	}
	return []db.ListTeamMembersRow{}, nil
}

func (m *mockTeamQuerier) ListTeamEnvironments(ctx context.Context, teamID pgtype.UUID) ([]db.ListTeamEnvironmentsRow, error) {
	if m.ListTeamEnvironmentsFn != nil {
		return m.ListTeamEnvironmentsFn(ctx, teamID)
	}
	return []db.ListTeamEnvironmentsRow{}, nil
}

func (m *mockTeamQuerier) CreateTeam(ctx context.Context, arg db.CreateTeamParams) (db.AccountTeam, error) {
	if m.CreateTeamFn != nil {
		return m.CreateTeamFn(ctx, arg)
	}
	return db.AccountTeam{}, nil
}

func (m *mockTeamQuerier) UpdateTeam(ctx context.Context, arg db.UpdateTeamParams) (db.AccountTeam, error) {
	if m.UpdateTeamFn != nil {
		return m.UpdateTeamFn(ctx, arg)
	}
	return db.AccountTeam{}, nil
}

func (m *mockTeamQuerier) DeleteTeam(ctx context.Context, id pgtype.UUID) error {
	if m.DeleteTeamFn != nil {
		return m.DeleteTeamFn(ctx, id)
	}
	return nil
}

func (m *mockTeamQuerier) AddTeamMember(ctx context.Context, arg db.AddTeamMemberParams) error {
	if m.AddTeamMemberFn != nil {
		return m.AddTeamMemberFn(ctx, arg)
	}
	return nil
}

func (m *mockTeamQuerier) RemoveTeamMember(ctx context.Context, arg db.RemoveTeamMemberParams) error {
	if m.RemoveTeamMemberFn != nil {
		return m.RemoveTeamMemberFn(ctx, arg)
	}
	return nil
}

func (m *mockTeamQuerier) LinkTeamEnvironment(ctx context.Context, arg db.LinkTeamEnvironmentParams) error {
	if m.LinkTeamEnvironmentFn != nil {
		return m.LinkTeamEnvironmentFn(ctx, arg)
	}
	return nil
}

func (m *mockTeamQuerier) UnlinkTeamEnvironment(ctx context.Context, arg db.UnlinkTeamEnvironmentParams) error {
	if m.UnlinkTeamEnvironmentFn != nil {
		return m.UnlinkTeamEnvironmentFn(ctx, arg)
	}
	return nil
}

func (m *mockTeamQuerier) GetUserByEmail(ctx context.Context, email string) (db.User, error) {
	if m.GetUserByEmailFn != nil {
		return m.GetUserByEmailFn(ctx, email)
	}
	return db.User{}, nil
}

func (m *mockTeamQuerier) GetTeamCompanyID(ctx context.Context, id pgtype.UUID) (pgtype.UUID, error) {
	if m.GetTeamCompanyIDFn != nil {
		return m.GetTeamCompanyIDFn(ctx, id)
	}
	return pgtype.UUID{}, nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func teamTestUUID(id byte) pgtype.UUID {
	return pgtype.UUID{
		Bytes: [16]byte{id, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		Valid: true,
	}
}

func teamTestTimestamp() pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC), Valid: true}
}

func teamTestText(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: true}
}

func teamAuthContext(req *http.Request) *http.Request {
	return req.WithContext(context.WithValue(req.Context(), userContextKey, &auth.User{Email: "test@solo.io", Role: "user"}))
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestTeamListSuccess(t *testing.T) {
	companyID := teamTestUUID(1)
	teamID1 := teamTestUUID(10)
	teamID2 := teamTestUUID(11)
	contactID := teamTestUUID(20)
	envID := teamTestUUID(30)
	userID := teamTestUUID(50)
	ts := teamTestTimestamp()

	mock := &mockTeamQuerier{
		ListTeamsByCompanyFn: func(ctx context.Context, cID pgtype.UUID) ([]db.ListTeamsByCompanyRow, error) {
			return []db.ListTeamsByCompanyRow{
				{
					ID:              teamID1,
					CompanyID:       companyID,
					Name:            "Platform Team",
					Function:        teamTestText("engineering"),
					Description:     teamTestText("Platform engineering team"),
					CreatedAt:       ts,
					UpdatedAt:       ts,
					UpdatedByUserID: userID,
					UpdatedByName:   teamTestText("Test User"),
				},
				{
					ID:        teamID2,
					CompanyID: companyID,
					Name:      "Security Team",
					CreatedAt: ts,
					UpdatedAt: ts,
				},
			}, nil
		},
		ListTeamMembersFn: func(ctx context.Context, tID pgtype.UUID) ([]db.ListTeamMembersRow, error) {
			if tID == teamID1 {
				return []db.ListTeamMembersRow{
					{
						ContactID: contactID,
						FirstName: teamTestText("Jane"),
						LastName:  teamTestText("Doe"),
						Email:     teamTestText("jane@example.com"),
						Title:     teamTestText("Engineer"),
						Role:      teamTestText("lead"),
					},
				}, nil
			}
			return []db.ListTeamMembersRow{}, nil
		},
		ListTeamEnvironmentsFn: func(ctx context.Context, tID pgtype.UUID) ([]db.ListTeamEnvironmentsRow, error) {
			if tID == teamID1 {
				return []db.ListTeamEnvironmentsRow{
					{
						EnvironmentID:   envID,
						EnvironmentName: "Production",
						Relationship:    "owner",
					},
				}, nil
			}
			return []db.ListTeamEnvironmentsRow{}, nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodGet, "/api/companies/"+companyIDStr+"/teams", nil)
	req.SetPathValue("id", companyIDStr)
	req = teamAuthContext(req)
	w := httptest.NewRecorder()

	server.handleListTeams(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var result []TeamResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("expected 2 teams, got %d", len(result))
	}

	// First team should have 1 member, 1 environment link, and updatedBy
	if result[0].Name != "Platform Team" {
		t.Errorf("expected name 'Platform Team', got %q", result[0].Name)
	}
	if result[0].Function == nil || *result[0].Function != "engineering" {
		t.Errorf("expected function 'engineering', got %v", result[0].Function)
	}
	if len(result[0].Members) != 1 {
		t.Errorf("expected 1 member, got %d", len(result[0].Members))
	}
	if len(result[0].Environments) != 1 {
		t.Errorf("expected 1 environment link, got %d", len(result[0].Environments))
	}
	if result[0].UpdatedBy == nil || result[0].UpdatedBy.Name != "Test User" {
		t.Errorf("expected updatedBy name 'Test User', got %v", result[0].UpdatedBy)
	}

	// Verify member details
	member := result[0].Members[0]
	if member.FirstName != "Jane" {
		t.Errorf("expected first name 'Jane', got %q", member.FirstName)
	}
	if member.Role == nil || *member.Role != "lead" {
		t.Errorf("expected role 'lead', got %v", member.Role)
	}

	// Verify environment link details
	envLink := result[0].Environments[0]
	if envLink.EnvironmentName != "Production" {
		t.Errorf("expected environment name 'Production', got %q", envLink.EnvironmentName)
	}
	if envLink.Relationship != "owner" {
		t.Errorf("expected relationship 'owner', got %q", envLink.Relationship)
	}

	// Second team should have empty nested arrays
	if result[1].Name != "Security Team" {
		t.Errorf("expected name 'Security Team', got %q", result[1].Name)
	}
	if len(result[1].Members) != 0 {
		t.Errorf("expected 0 members, got %d", len(result[1].Members))
	}
	if len(result[1].Environments) != 0 {
		t.Errorf("expected 0 environment links, got %d", len(result[1].Environments))
	}
}

func TestTeamListEmpty(t *testing.T) {
	mock := &mockTeamQuerier{
		ListTeamsByCompanyFn: func(ctx context.Context, cID pgtype.UUID) ([]db.ListTeamsByCompanyRow, error) {
			return []db.ListTeamsByCompanyRow{}, nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodGet, "/api/companies/"+companyIDStr+"/teams", nil)
	req.SetPathValue("id", companyIDStr)
	req = teamAuthContext(req)
	w := httptest.NewRecorder()

	server.handleListTeams(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var result []TeamResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(result) != 0 {
		t.Fatalf("expected empty array, got %d items", len(result))
	}
}

func TestTeamCreateSuccess(t *testing.T) {
	companyID := teamTestUUID(1)
	teamID := teamTestUUID(10)
	userID := teamTestUUID(50)
	ts := teamTestTimestamp()

	mock := &mockTeamQuerier{
		GetUserByEmailFn: func(ctx context.Context, email string) (db.User, error) {
			return db.User{ID: userID, Email: email}, nil
		},
		CreateTeamFn: func(ctx context.Context, arg db.CreateTeamParams) (db.AccountTeam, error) {
			return db.AccountTeam{
				ID:              teamID,
				CompanyID:       companyID,
				Name:            arg.Name,
				Function:        arg.Function,
				Description:     arg.Description,
				CreatedAt:       ts,
				UpdatedAt:       ts,
				UpdatedByUserID: userID,
			}, nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	body := `{"name":"Platform Team","function":"engineering","description":"Platform engineering team"}`
	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/companies/"+companyIDStr+"/teams", bytes.NewBufferString(body))
	req.SetPathValue("id", companyIDStr)
	req = teamAuthContext(req)
	w := httptest.NewRecorder()

	server.handleCreateTeam(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, w.Code, w.Body.String())
	}

	var result TeamResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if result.Name != "Platform Team" {
		t.Errorf("expected name 'Platform Team', got %q", result.Name)
	}
	if result.Function == nil || *result.Function != "engineering" {
		t.Errorf("expected function 'engineering', got %v", result.Function)
	}
	if len(result.Members) != 0 {
		t.Errorf("expected empty members, got %d", len(result.Members))
	}
	if len(result.Environments) != 0 {
		t.Errorf("expected empty environments, got %d", len(result.Environments))
	}
}

func TestTeamCreateMissingName(t *testing.T) {
	mock := &mockTeamQuerier{
		GetUserByEmailFn: func(ctx context.Context, email string) (db.User, error) {
			return db.User{ID: teamTestUUID(50), Email: email}, nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	body := `{"function":"engineering"}`
	companyIDStr := "01000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/companies/"+companyIDStr+"/teams", bytes.NewBufferString(body))
	req.SetPathValue("id", companyIDStr)
	req = teamAuthContext(req)
	w := httptest.NewRecorder()

	server.handleCreateTeam(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

func TestTeamAddMemberSuccess(t *testing.T) {
	addCalled := false
	mock := &mockTeamQuerier{
		AddTeamMemberFn: func(ctx context.Context, arg db.AddTeamMemberParams) error {
			addCalled = true
			return nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	contactIDStr := "14000000-0000-0000-0000-000000000000"
	body := `{"contactId":"` + contactIDStr + `","role":"lead"}`
	teamIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/teams/"+teamIDStr+"/members", bytes.NewBufferString(body))
	req.SetPathValue("id", teamIDStr)
	req = teamAuthContext(req)
	w := httptest.NewRecorder()

	server.handleAddTeamMember(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	if !addCalled {
		t.Error("expected AddTeamMember to be called")
	}

	var result map[string]string
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if result["message"] != "Member added successfully" {
		t.Errorf("expected message 'Member added successfully', got %q", result["message"])
	}
}

func TestTeamUpdateMemberSuccess(t *testing.T) {
	updateCalled := false
	mock := &mockTeamQuerier{
		AddTeamMemberFn: func(ctx context.Context, arg db.AddTeamMemberParams) error {
			updateCalled = true
			return nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	contactIDStr := "14000000-0000-0000-0000-000000000000"
	body := `{"role":"lead"}`
	teamIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPatch, "/api/teams/"+teamIDStr+"/members/"+contactIDStr, bytes.NewBufferString(body))
	req.SetPathValue("id", teamIDStr)
	req.SetPathValue("contactId", contactIDStr)
	req = teamAuthContext(req)
	w := httptest.NewRecorder()

	server.handleUpdateTeamMember(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	if !updateCalled {
		t.Error("expected AddTeamMember (upsert) to be called")
	}

	var result map[string]string
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if result["message"] != "Member role updated successfully" {
		t.Errorf("expected message 'Member role updated successfully', got %q", result["message"])
	}
}

func TestTeamUpdateMemberRemoveRole(t *testing.T) {
	updateCalled := false
	mock := &mockTeamQuerier{
		AddTeamMemberFn: func(ctx context.Context, arg db.AddTeamMemberParams) error {
			updateCalled = true
			return nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	contactIDStr := "14000000-0000-0000-0000-000000000000"
	body := `{"role":null}`
	teamIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPatch, "/api/teams/"+teamIDStr+"/members/"+contactIDStr, bytes.NewBufferString(body))
	req.SetPathValue("id", teamIDStr)
	req.SetPathValue("contactId", contactIDStr)
	req = teamAuthContext(req)
	w := httptest.NewRecorder()

	server.handleUpdateTeamMember(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	if !updateCalled {
		t.Error("expected AddTeamMember (upsert) to be called")
	}
}

func TestTeamRemoveMemberSuccess(t *testing.T) {
	removeCalled := false
	mock := &mockTeamQuerier{
		RemoveTeamMemberFn: func(ctx context.Context, arg db.RemoveTeamMemberParams) error {
			removeCalled = true
			return nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	teamIDStr := "0a000000-0000-0000-0000-000000000000"
	contactIDStr := "14000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodDelete, "/api/teams/"+teamIDStr+"/members/"+contactIDStr, nil)
	req.SetPathValue("id", teamIDStr)
	req.SetPathValue("contactId", contactIDStr)
	req = teamAuthContext(req)
	w := httptest.NewRecorder()

	server.handleRemoveTeamMember(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	if !removeCalled {
		t.Error("expected RemoveTeamMember to be called")
	}

	var result map[string]string
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if result["message"] != "Member removed successfully" {
		t.Errorf("expected message 'Member removed successfully', got %q", result["message"])
	}
}

func TestTeamLinkEnvironmentSuccess(t *testing.T) {
	linkCalled := false
	mock := &mockTeamQuerier{
		LinkTeamEnvironmentFn: func(ctx context.Context, arg db.LinkTeamEnvironmentParams) error {
			linkCalled = true
			return nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	envIDStr := "1e000000-0000-0000-0000-000000000000"
	body := `{"environmentId":"` + envIDStr + `","relationship":"owner"}`
	teamIDStr := "0a000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodPost, "/api/teams/"+teamIDStr+"/environments", bytes.NewBufferString(body))
	req.SetPathValue("id", teamIDStr)
	req = teamAuthContext(req)
	w := httptest.NewRecorder()

	server.handleLinkTeamEnvironment(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	if !linkCalled {
		t.Error("expected LinkTeamEnvironment to be called")
	}

	var result map[string]string
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if result["message"] != "Environment linked successfully" {
		t.Errorf("expected message 'Environment linked successfully', got %q", result["message"])
	}
}

func TestTeamUnlinkEnvironmentSuccess(t *testing.T) {
	unlinkCalled := false
	mock := &mockTeamQuerier{
		UnlinkTeamEnvironmentFn: func(ctx context.Context, arg db.UnlinkTeamEnvironmentParams) error {
			unlinkCalled = true
			return nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	teamIDStr := "0a000000-0000-0000-0000-000000000000"
	envIDStr := "1e000000-0000-0000-0000-000000000000"
	req := httptest.NewRequest(http.MethodDelete, "/api/teams/"+teamIDStr+"/environments/"+envIDStr, nil)
	req.SetPathValue("id", teamIDStr)
	req.SetPathValue("envId", envIDStr)
	req = teamAuthContext(req)
	w := httptest.NewRecorder()

	server.handleUnlinkTeamEnvironment(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	if !unlinkCalled {
		t.Error("expected UnlinkTeamEnvironment to be called")
	}

	var result map[string]string
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if result["message"] != "Environment unlinked successfully" {
		t.Errorf("expected message 'Environment unlinked successfully', got %q", result["message"])
	}
}

func TestTeamInvalidUUID(t *testing.T) {
	server := NewServer(nil, slog.Default(), WithQueries(&mockTeamQuerier{}))

	tests := []struct {
		name    string
		method  string
		path    string
		body    string
		handler func(*Server, http.ResponseWriter, *http.Request)
	}{
		{
			name:    "list teams with invalid company ID",
			method:  http.MethodGet,
			path:    "/api/companies/bad-uuid/teams",
			handler: (*Server).handleListTeams,
		},
		{
			name:    "create team with invalid company ID",
			method:  http.MethodPost,
			path:    "/api/companies/bad-uuid/teams",
			body:    `{"name":"Test"}`,
			handler: (*Server).handleCreateTeam,
		},
		{
			name:    "update team with invalid ID",
			method:  http.MethodPut,
			path:    "/api/teams/bad-uuid",
			body:    `{"name":"Test"}`,
			handler: (*Server).handleUpdateTeam,
		},
		{
			name:    "delete team with invalid ID",
			method:  http.MethodDelete,
			path:    "/api/teams/bad-uuid",
			handler: (*Server).handleDeleteTeam,
		},
		{
			name:    "add member with invalid team ID",
			method:  http.MethodPost,
			path:    "/api/teams/bad-uuid/members",
			body:    `{"contactId":"01000000-0000-0000-0000-000000000000"}`,
			handler: (*Server).handleAddTeamMember,
		},
		{
			name:    "update member with invalid team ID",
			method:  http.MethodPatch,
			path:    "/api/teams/bad-uuid/members/01000000-0000-0000-0000-000000000000",
			body:    `{"role":"lead"}`,
			handler: (*Server).handleUpdateTeamMember,
		},
		{
			name:    "remove member with invalid team ID",
			method:  http.MethodDelete,
			path:    "/api/teams/bad-uuid/members/01000000-0000-0000-0000-000000000000",
			handler: (*Server).handleRemoveTeamMember,
		},
		{
			name:    "link environment with invalid team ID",
			method:  http.MethodPost,
			path:    "/api/teams/bad-uuid/environments",
			body:    `{"environmentId":"01000000-0000-0000-0000-000000000000","relationship":"owner"}`,
			handler: (*Server).handleLinkTeamEnvironment,
		},
		{
			name:    "unlink environment with invalid team ID",
			method:  http.MethodDelete,
			path:    "/api/teams/bad-uuid/environments/01000000-0000-0000-0000-000000000000",
			handler: (*Server).handleUnlinkTeamEnvironment,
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
			req = teamAuthContext(req)
			w := httptest.NewRecorder()

			tt.handler(server, w, req)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
			}
		})
	}
}
