package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/solo-io/customer360/internal/ai"
	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
)

type aiGoalToolsMockQuerier struct {
	db.Querier
	listCompanyGoalsFn          func(ctx context.Context, companyID pgtype.UUID) ([]db.ListCompanyGoalsRow, error)
	listTasksByCompanyDetailsFn func(ctx context.Context, params db.ListTasksByCompanyWithDetailsParams) ([]db.ListTasksByCompanyWithDetailsRow, error)
	listGoalLinkedActivitiesFn  func(ctx context.Context, companyID pgtype.UUID) ([]db.ListGoalLinkedActivitiesByCompanyRow, error)
	getUserIDByEmailFn          func(ctx context.Context, email string) (pgtype.UUID, error)
	createAccountGoalFn         func(ctx context.Context, params db.CreateAccountGoalParams) (db.CreateAccountGoalRow, error)
	listGoalSummariesFn         func(ctx context.Context, params db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error)
	clearGoalLinksBySourceFn    func(ctx context.Context, params db.ClearGoalLinksBySourceRecordParams) error
	clearGoalLinksByThreadFn    func(ctx context.Context, params db.ClearGoalLinksByConversationKeyParams) error
	addGoalActivityLinkFn       func(ctx context.Context, params db.AddGoalActivityLinkParams) error
	createAuditLogFn            func(ctx context.Context, params db.CreateAuditLogParams) (db.AuditLog, error)
}

func (m *aiGoalToolsMockQuerier) ListCompanyGoals(ctx context.Context, companyID pgtype.UUID) ([]db.ListCompanyGoalsRow, error) {
	return m.listCompanyGoalsFn(ctx, companyID)
}

func (m *aiGoalToolsMockQuerier) ListTasksByCompanyWithDetails(ctx context.Context, params db.ListTasksByCompanyWithDetailsParams) ([]db.ListTasksByCompanyWithDetailsRow, error) {
	return m.listTasksByCompanyDetailsFn(ctx, params)
}

func (m *aiGoalToolsMockQuerier) ListGoalLinkedActivitiesByCompany(ctx context.Context, companyID pgtype.UUID) ([]db.ListGoalLinkedActivitiesByCompanyRow, error) {
	if m.listGoalLinkedActivitiesFn != nil {
		return m.listGoalLinkedActivitiesFn(ctx, companyID)
	}
	return nil, nil
}

func (m *aiGoalToolsMockQuerier) GetUserIDByEmail(ctx context.Context, email string) (pgtype.UUID, error) {
	return m.getUserIDByEmailFn(ctx, email)
}

func (m *aiGoalToolsMockQuerier) CreateAccountGoal(ctx context.Context, params db.CreateAccountGoalParams) (db.CreateAccountGoalRow, error) {
	return m.createAccountGoalFn(ctx, params)
}

func (m *aiGoalToolsMockQuerier) ListGoalSummariesByCompanyAndIDs(ctx context.Context, params db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error) {
	return m.listGoalSummariesFn(ctx, params)
}

func (m *aiGoalToolsMockQuerier) ClearGoalLinksBySourceRecord(ctx context.Context, params db.ClearGoalLinksBySourceRecordParams) error {
	return m.clearGoalLinksBySourceFn(ctx, params)
}

func (m *aiGoalToolsMockQuerier) ClearGoalLinksByConversationKey(ctx context.Context, params db.ClearGoalLinksByConversationKeyParams) error {
	return m.clearGoalLinksByThreadFn(ctx, params)
}

func (m *aiGoalToolsMockQuerier) AddGoalActivityLink(ctx context.Context, params db.AddGoalActivityLinkParams) error {
	return m.addGoalActivityLinkFn(ctx, params)
}

func (m *aiGoalToolsMockQuerier) CreateAuditLog(ctx context.Context, params db.CreateAuditLogParams) (db.AuditLog, error) {
	if m.createAuditLogFn != nil {
		return m.createAuditLogFn(ctx, params)
	}
	return db.AuditLog{}, nil
}

func mustAIGoalUUID(t *testing.T, value string) pgtype.UUID {
	t.Helper()

	var id pgtype.UUID
	err := id.Scan(value)
	require.NoError(t, err)
	return id
}

func TestExecuteGeminiFunction_ListAccountGoals(t *testing.T) {
	companyID := mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000001")
	activeGoalID := mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000011")
	completedGoalID := mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000012")
	taskID := mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000021")

	mockQueries := &aiGoalToolsMockQuerier{
		listCompanyGoalsFn: func(ctx context.Context, companyID pgtype.UUID) ([]db.ListCompanyGoalsRow, error) {
			return []db.ListCompanyGoalsRow{
				{
					ID:          activeGoalID,
					CompanyID:   companyID,
					Title:       "Reduce escalations",
					Status:      "on_track",
					OwnerUserID: mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000031"),
					OwnerName:   pgtype.Text{String: "Taylor Owner", Valid: true},
				},
				{
					ID:          completedGoalID,
					CompanyID:   companyID,
					Title:       "Finish migration",
					Status:      "complete",
					OwnerUserID: mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000032"),
					OwnerName:   pgtype.Text{String: "Jordan Owner", Valid: true},
				},
			}, nil
		},
		listTasksByCompanyDetailsFn: func(ctx context.Context, params db.ListTasksByCompanyWithDetailsParams) ([]db.ListTasksByCompanyWithDetailsRow, error) {
			return []db.ListTasksByCompanyWithDetailsRow{
				{
					ID:        taskID,
					CompanyID: companyID,
					GoalID:    activeGoalID,
					Action:    pgtype.Text{String: "Send follow-up plan", Valid: true},
					Status:    pgtype.Text{String: "in_progress", Valid: true},
					Priority:  pgtype.Text{String: "medium", Valid: true},
					CreatedAt: pgtype.Timestamptz{Time: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), Valid: true},
					UpdatedAt: pgtype.Timestamptz{Time: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC), Valid: true},
					Source:    "local",
					SourceID:  "source-1",
				},
			}, nil
		},
	}

	server := NewServer(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), WithQueries(mockQueries))
	toolCtx := &toolExecutorContext{
		server:    server,
		ctx:       context.Background(),
		companyID: companyID,
	}

	result := toolCtx.executeGeminiFunction(ai.GeminiFunctionCall{
		Name: "list_account_goals",
		Args: map[string]interface{}{},
	})

	var goals []GoalResponse
	require.NoError(t, json.Unmarshal([]byte(result.Response["result"].(string)), &goals))
	require.Len(t, goals, 1)
	assert.Equal(t, "Reduce escalations", goals[0].Title)
	require.Len(t, goals[0].Tasks, 1)
	assert.Equal(t, "Send follow-up plan", goals[0].Tasks[0].Title)
}

func TestExecuteGeminiFunction_CreateAccountGoalDefaultsOwnerFromContext(t *testing.T) {
	companyID := mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000001")
	ownerUserID := mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000041")
	goalID := mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000051")

	var capturedEmail string
	var capturedParams db.CreateAccountGoalParams
	mockQueries := &aiGoalToolsMockQuerier{
		getUserIDByEmailFn: func(ctx context.Context, email string) (pgtype.UUID, error) {
			capturedEmail = email
			return ownerUserID, nil
		},
		createAccountGoalFn: func(ctx context.Context, params db.CreateAccountGoalParams) (db.CreateAccountGoalRow, error) {
			capturedParams = params
			return db.CreateAccountGoalRow{
				ID:          goalID,
				CompanyID:   params.CompanyID,
				Title:       params.Title,
				Description: params.Description,
				Status:      params.Status,
				OwnerUserID: params.OwnerUserID,
				TargetDate:  params.TargetDate,
				CreatedAt:   pgtype.Timestamptz{Time: time.Date(2026, 3, 13, 12, 0, 0, 0, time.UTC), Valid: true},
				UpdatedAt:   pgtype.Timestamptz{Time: time.Date(2026, 3, 13, 12, 0, 0, 0, time.UTC), Valid: true},
				OwnerName:   pgtype.Text{String: "Taylor Owner", Valid: true},
			}, nil
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger, WithQueries(mockQueries))
	ctx := context.WithValue(context.Background(), userContextKey, &auth.User{
		Email: "owner@example.com",
		Name:  "Taylor Owner",
	})
	toolCtx := &toolExecutorContext{
		server:    server,
		ctx:       ctx,
		companyID: companyID,
	}

	result := toolCtx.executeGeminiFunction(ai.GeminiFunctionCall{
		Name: "create_account_goal",
		Args: map[string]interface{}{
			"title":       "Reduce escalations",
			"description": "Coordinate weekly support review",
			"target_date": "2026-06-01",
		},
	})

	assert.Equal(t, "owner@example.com", capturedEmail)
	assert.Equal(t, companyID, capturedParams.CompanyID)
	assert.Equal(t, ownerUserID, capturedParams.OwnerUserID)
	assert.Equal(t, "on_track", capturedParams.Status)
	assert.Equal(t, "Reduce escalations", capturedParams.Title)
	assert.Equal(t, "Coordinate weekly support review", capturedParams.Description.String)
	assert.True(t, capturedParams.TargetDate.Valid)

	var goal GoalResponse
	require.NoError(t, json.Unmarshal([]byte(result.Response["result"].(string)), &goal))
	assert.Equal(t, "Reduce escalations", goal.Title)
	assert.Equal(t, "on_track", goal.Status)
	assert.Equal(t, "00000000-0000-0000-0000-000000000041", goal.OwnerUserID)
}

func TestExecuteGeminiFunction_CreateAccountGoalStructuredFields(t *testing.T) {
	companyID := mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000001")
	ownerUserID := mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000041")
	goalID := mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000051")

	var capturedParams db.CreateAccountGoalParams
	mockQueries := &aiGoalToolsMockQuerier{
		getUserIDByEmailFn: func(ctx context.Context, email string) (pgtype.UUID, error) {
			return ownerUserID, nil
		},
		createAccountGoalFn: func(ctx context.Context, params db.CreateAccountGoalParams) (db.CreateAccountGoalRow, error) {
			capturedParams = params
			return db.CreateAccountGoalRow{
				ID:                goalID,
				CompanyID:         params.CompanyID,
				Title:             params.Title,
				GoalStatement:     params.GoalStatement,
				WhyThisMatters:    params.WhyThisMatters,
				EvidenceSummary:   params.EvidenceSummary,
				SuccessIndicators: params.SuccessIndicators,
				Priority:          params.Priority,
				Status:            params.Status,
				OwnerUserID:       params.OwnerUserID,
				CreatedAt:         pgtype.Timestamptz{Time: time.Date(2026, 3, 13, 12, 0, 0, 0, time.UTC), Valid: true},
				UpdatedAt:         pgtype.Timestamptz{Time: time.Date(2026, 3, 13, 12, 0, 0, 0, time.UTC), Valid: true},
				OwnerName:         pgtype.Text{String: "Taylor Owner", Valid: true},
			}, nil
		},
	}

	server := NewServer(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), WithQueries(mockQueries))
	ctx := context.WithValue(context.Background(), userContextKey, &auth.User{
		Email: "owner@example.com",
		Name:  "Taylor Owner",
	})
	toolCtx := &toolExecutorContext{
		server:    server,
		ctx:       ctx,
		companyID: companyID,
	}

	result := toolCtx.executeGeminiFunction(ai.GeminiFunctionCall{
		Name: "create_account_goal",
		Args: map[string]interface{}{
			"title":              "Production adoption",
			"goal_statement":     "Enable production use of Gloo Gateway.",
			"why_this_matters":   "Production adoption proves retained value.",
			"evidence_summary":   "Architecture doc and recent calls identify production readiness.",
			"success_indicators": []interface{}{"Production environment identified", "Cutover complete"},
			"priority":           "high",
		},
	})

	assert.False(t, result.Response["error"] == true)
	assert.Equal(t, "Production adoption", capturedParams.Title)
	assert.Equal(t, "Enable production use of Gloo Gateway.", capturedParams.GoalStatement.String)
	assert.Equal(t, "Production adoption proves retained value.", capturedParams.WhyThisMatters.String)
	assert.Equal(t, "Architecture doc and recent calls identify production readiness.", capturedParams.EvidenceSummary.String)
	assert.Equal(t, `["Production environment identified","Cutover complete"]`, string(capturedParams.SuccessIndicators))
	assert.Equal(t, "high", capturedParams.Priority)

	var goal GoalResponse
	require.NoError(t, json.Unmarshal([]byte(result.Response["result"].(string)), &goal))
	assert.Equal(t, "Production adoption", goal.Title)
	require.NotNil(t, goal.GoalStatement)
	assert.Equal(t, "Enable production use of Gloo Gateway.", *goal.GoalStatement)
	assert.Equal(t, []string{"Production environment identified", "Cutover complete"}, goal.SuccessIndicators)
	assert.Equal(t, "high", goal.Priority)
}

func TestExecuteGeminiFunction_AttributeGoalActivity(t *testing.T) {
	companyID := mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000001")
	goalID := mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000061")
	gongCallID := mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000071")
	userID := mustAIGoalUUID(t, "00000000-0000-0000-0000-000000000081")

	var capturedParams db.AddGoalActivityLinkParams
	cleared := false
	mockQueries := &aiGoalToolsMockQuerier{
		getUserIDByEmailFn: func(ctx context.Context, email string) (pgtype.UUID, error) {
			return userID, nil
		},
		listGoalSummariesFn: func(ctx context.Context, params db.ListGoalSummariesByCompanyAndIDsParams) ([]db.ListGoalSummariesByCompanyAndIDsRow, error) {
			return []db.ListGoalSummariesByCompanyAndIDsRow{
				{
					ID:        goalID,
					CompanyID: companyID,
					Title:     "Production adoption",
					Status:    "on_track",
				},
			}, nil
		},
		clearGoalLinksBySourceFn: func(ctx context.Context, params db.ClearGoalLinksBySourceRecordParams) error {
			if uuidToString(params.SourceRecordID) != uuidToString(gongCallID) {
				t.Fatalf("unexpected source record id: %s", uuidToString(params.SourceRecordID))
			}
			cleared = true
			return nil
		},
		addGoalActivityLinkFn: func(ctx context.Context, params db.AddGoalActivityLinkParams) error {
			capturedParams = params
			return nil
		},
	}

	server := NewServer(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), WithQueries(mockQueries))
	ctx := context.WithValue(context.Background(), userContextKey, &auth.User{
		Email: "owner@example.com",
		Name:  "Taylor Owner",
	})
	toolCtx := &toolExecutorContext{
		server:    server,
		ctx:       ctx,
		companyID: companyID,
	}

	result := toolCtx.executeGeminiFunction(ai.GeminiFunctionCall{
		Name: "attribute_goal_activity",
		Args: map[string]interface{}{
			"source_type":      "gong_call",
			"source_record_id": "00000000-0000-0000-0000-000000000071",
			"goal_attributions": []interface{}{
				map[string]interface{}{
					"goal_id":           "00000000-0000-0000-0000-000000000061",
					"rationale":         "Call confirmed production rollout blockers.",
					"evidence_strength": "high",
				},
			},
		},
	})

	assert.False(t, result.Response["error"] == true)
	assert.True(t, cleared)
	assert.Equal(t, uuidToString(goalID), uuidToString(capturedParams.GoalID))
	assert.Equal(t, uuidToString(userID), uuidToString(capturedParams.CreatedByUserID))
	assert.Equal(t, "Call confirmed production rollout blockers.", capturedParams.Rationale.String)
	assert.Equal(t, "high", capturedParams.EvidenceStrength)

	var response GoalActivityLinksResponse
	require.NoError(t, json.Unmarshal([]byte(result.Response["result"].(string)), &response))
	require.Len(t, response.Goals, 1)
	require.NotNil(t, response.Goals[0].Rationale)
	assert.Equal(t, "Call confirmed production rollout blockers.", *response.Goals[0].Rationale)
	assert.Equal(t, "high", response.Goals[0].EvidenceStrength)
}

func TestSummarizeToolResult_AccountGoalTools(t *testing.T) {
	assert.Equal(t, "Found 2 goals", summarizeToolResult("list_account_goals", map[string]interface{}{
		"result": `[{"id":"goal-1"},{"id":"goal-2"}]`,
	}))
	assert.Equal(t, "Created account goal", summarizeToolResult("create_account_goal", map[string]interface{}{
		"result": `{"id":"goal-1","title":"Reduce escalations"}`,
	}))
	assert.Equal(t, "Attributed activity to goals", summarizeToolResult("attribute_goal_activity", map[string]interface{}{
		"result": `{"goals":[{"id":"goal-1"}]}`,
	}))
}

func TestChatSystemPromptWithTools_IncludesAccountGoalTools(t *testing.T) {
	assert.True(t, strings.Contains(chatSystemPromptWithTools, "list_account_goals"))
	assert.True(t, strings.Contains(chatSystemPromptWithTools, "create_account_goal"))
	assert.True(t, strings.Contains(chatSystemPromptWithTools, "attribute_goal_activity"))
}
