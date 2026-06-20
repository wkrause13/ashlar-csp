package triggers

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// engineMockQuerier implements db.Querier for testing TriggerEngine
type engineMockQuerier struct {
	db.Querier

	// Mock data
	trigger         *db.Trigger
	conditions      []db.TriggerCondition
	actions         []db.TriggerAction
	recentExecCount int64
	entityState     *db.TriggerEntityState
	entityStateErr  error

	// Tracking calls
	updateLastEvaluatedCalled bool
	upsertEntityStateCalls    []db.UpsertEntityStateParams
	resetUnmatchedCalled      bool
}

func (m *engineMockQuerier) GetTriggerByID(ctx context.Context, id pgtype.UUID) (db.Trigger, error) {
	if m.trigger == nil {
		return db.Trigger{}, nil
	}
	return *m.trigger, nil
}

func (m *engineMockQuerier) GetConditionsByTriggerID(ctx context.Context, triggerID pgtype.UUID) ([]db.TriggerCondition, error) {
	return m.conditions, nil
}

func (m *engineMockQuerier) GetActionsByTriggerID(ctx context.Context, triggerID pgtype.UUID) ([]db.TriggerAction, error) {
	return m.actions, nil
}

func (m *engineMockQuerier) CountRecentExecutions(ctx context.Context, triggerID pgtype.UUID) (int64, error) {
	return m.recentExecCount, nil
}

func (m *engineMockQuerier) GetEntityState(ctx context.Context, params db.GetEntityStateParams) (db.TriggerEntityState, error) {
	if m.entityStateErr != nil {
		return db.TriggerEntityState{}, m.entityStateErr
	}
	if m.entityState == nil {
		return db.TriggerEntityState{}, nil
	}
	return *m.entityState, nil
}

func (m *engineMockQuerier) UpsertEntityState(ctx context.Context, params db.UpsertEntityStateParams) error {
	m.upsertEntityStateCalls = append(m.upsertEntityStateCalls, params)
	return nil
}

func (m *engineMockQuerier) ResetUnmatchedEntities(ctx context.Context, params db.ResetUnmatchedEntitiesParams) error {
	m.resetUnmatchedCalled = true
	return nil
}

func (m *engineMockQuerier) UpdateTriggerLastEvaluated(ctx context.Context, id pgtype.UUID) error {
	m.updateLastEvaluatedCalled = true
	return nil
}

func (m *engineMockQuerier) ListTriggersReadyForEvaluation(ctx context.Context) ([]db.Trigger, error) {
	if m.trigger == nil {
		return nil, nil
	}
	return []db.Trigger{*m.trigger}, nil
}

func TestNewTriggerEngine(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	queries := &engineMockQuerier{}

	engine := NewTriggerEngine(nil, queries, nil, logger)

	if engine == nil {
		t.Fatal("expected non-nil engine")
		return
	}
	if engine.queries != queries {
		t.Error("expected queries to be set")
	}
	if engine.logger != logger {
		t.Error("expected logger to be set")
	}
	if engine.stateTracker == nil {
		t.Error("expected stateTracker to be initialized")
	}
}

func TestBuildConditionTree(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	engine := NewTriggerEngine(nil, nil, nil, logger)

	rootID := uuid.New()
	child1ID := uuid.New()
	child2ID := uuid.New()

	tests := []struct {
		name       string
		conditions []db.TriggerCondition
		wantRoots  int
		wantChild  int // children of first root
	}{
		{
			name:       "empty conditions",
			conditions: nil,
			wantRoots:  0,
		},
		{
			name: "single root condition",
			conditions: []db.TriggerCondition{
				{
					ID:            uuidToPgtype(rootID),
					TriggerID:     uuidToPgtype(uuid.New()),
					ConditionType: string(ConditionTypeFieldEquals),
					Config:        []byte(`{"field":"name","value":"test"}`),
				},
			},
			wantRoots: 1,
			wantChild: 0,
		},
		{
			name: "root with children",
			conditions: []db.TriggerCondition{
				{
					ID:            uuidToPgtype(rootID),
					TriggerID:     uuidToPgtype(uuid.New()),
					ConditionType: string(ConditionTypeAnd),
					Config:        []byte(`{}`),
				},
				{
					ID:                uuidToPgtype(child1ID),
					TriggerID:         uuidToPgtype(uuid.New()),
					ParentConditionID: uuidToPgtype(rootID),
					ConditionType:     string(ConditionTypeFieldEquals),
					Config:            []byte(`{"field":"name","value":"test1"}`),
				},
				{
					ID:                uuidToPgtype(child2ID),
					TriggerID:         uuidToPgtype(uuid.New()),
					ParentConditionID: uuidToPgtype(rootID),
					ConditionType:     string(ConditionTypeFieldEquals),
					Config:            []byte(`{"field":"name","value":"test2"}`),
				},
			},
			wantRoots: 1,
			wantChild: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := engine.buildConditionTree(tt.conditions)

			if len(result) != tt.wantRoots {
				t.Errorf("got %d roots, want %d", len(result), tt.wantRoots)
			}

			if tt.wantRoots > 0 && len(result[0].Children) != tt.wantChild {
				t.Errorf("got %d children, want %d", len(result[0].Children), tt.wantChild)
			}
		})
	}
}

func TestDbToTrigger(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))

	triggerID := uuid.New()
	userID := uuid.New()
	conditionID := uuid.New()
	actionID := uuid.New()

	now := time.Now()

	queries := &engineMockQuerier{
		trigger: &db.Trigger{
			ID:                      uuidToPgtype(triggerID),
			Name:                    "Test Trigger",
			Description:             pgtype.Text{String: "Test description", Valid: true},
			CreatedByUserID:         uuidToPgtype(userID),
			Scope:                   string(ScopeTeam),
			EntityType:              string(EntityTypeCompany),
			ScheduleIntervalMinutes: 15,
			MaxFiresPerHour:         10,
			IsEnabled:               true,
			Status:                  string(TriggerStatusActive),
			CreatedAt:               pgtype.Timestamptz{Time: now, Valid: true},
			UpdatedAt:               pgtype.Timestamptz{Time: now, Valid: true},
		},
		conditions: []db.TriggerCondition{
			{
				ID:            uuidToPgtype(conditionID),
				TriggerID:     uuidToPgtype(triggerID),
				Position:      0,
				ConditionType: string(ConditionTypeFieldEquals),
				Config:        []byte(`{"field":"name","value":"test"}`),
				CreatedAt:     pgtype.Timestamptz{Time: now, Valid: true},
				UpdatedAt:     pgtype.Timestamptz{Time: now, Valid: true},
			},
		},
		actions: []db.TriggerAction{
			{
				ID:         uuidToPgtype(actionID),
				TriggerID:  uuidToPgtype(triggerID),
				Position:   0,
				ActionType: string(ActionTypeSlackMessage),
				Config:     []byte(`{"webhook_name":"test","message_template":"Hello"}`),
				CreatedAt:  pgtype.Timestamptz{Time: now, Valid: true},
				UpdatedAt:  pgtype.Timestamptz{Time: now, Valid: true},
			},
		},
	}

	engine := NewTriggerEngine(nil, queries, nil, logger)

	trigger, err := engine.LoadTrigger(context.Background(), triggerID)
	if err != nil {
		t.Fatalf("LoadTrigger failed: %v", err)
	}

	// Verify trigger fields
	if trigger.ID != triggerID {
		t.Errorf("got ID %v, want %v", trigger.ID, triggerID)
	}
	if trigger.Name != "Test Trigger" {
		t.Errorf("got Name %q, want %q", trigger.Name, "Test Trigger")
	}
	if trigger.Description != "Test description" {
		t.Errorf("got Description %q, want %q", trigger.Description, "Test description")
	}
	if trigger.Scope != ScopeTeam {
		t.Errorf("got Scope %v, want %v", trigger.Scope, ScopeTeam)
	}
	if trigger.EntityType != EntityTypeCompany {
		t.Errorf("got EntityType %v, want %v", trigger.EntityType, EntityTypeCompany)
	}
	if trigger.ScheduleIntervalMinutes != 15 {
		t.Errorf("got ScheduleIntervalMinutes %d, want %d", trigger.ScheduleIntervalMinutes, 15)
	}
	if trigger.MaxFiresPerHour != 10 {
		t.Errorf("got MaxFiresPerHour %d, want %d", trigger.MaxFiresPerHour, 10)
	}
	if !trigger.IsEnabled {
		t.Error("expected IsEnabled to be true")
	}
	if trigger.Status != TriggerStatusActive {
		t.Errorf("got Status %v, want %v", trigger.Status, TriggerStatusActive)
	}

	// Verify conditions
	if len(trigger.Conditions) != 1 {
		t.Fatalf("got %d conditions, want 1", len(trigger.Conditions))
	}
	if trigger.Conditions[0].Type != ConditionTypeFieldEquals {
		t.Errorf("got condition type %v, want %v", trigger.Conditions[0].Type, ConditionTypeFieldEquals)
	}

	// Verify actions
	if len(trigger.Actions) != 1 {
		t.Fatalf("got %d actions, want 1", len(trigger.Actions))
	}
	if trigger.Actions[0].Type != ActionTypeSlackMessage {
		t.Errorf("got action type %v, want %v", trigger.Actions[0].Type, ActionTypeSlackMessage)
	}
}

func TestCheckRateLimit(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))

	tests := []struct {
		name            string
		maxFiresPerHour int
		recentExecCount int64
		wantErr         bool
	}{
		{
			name:            "no rate limit configured",
			maxFiresPerHour: 0,
			recentExecCount: 100,
			wantErr:         false,
		},
		{
			name:            "under rate limit",
			maxFiresPerHour: 10,
			recentExecCount: 5,
			wantErr:         false,
		},
		{
			name:            "at rate limit",
			maxFiresPerHour: 10,
			recentExecCount: 10,
			wantErr:         true,
		},
		{
			name:            "over rate limit",
			maxFiresPerHour: 10,
			recentExecCount: 15,
			wantErr:         true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			queries := &engineMockQuerier{
				recentExecCount: tt.recentExecCount,
			}

			engine := NewTriggerEngine(nil, queries, nil, logger)

			trigger := &Trigger{
				ID:              uuid.New(),
				MaxFiresPerHour: tt.maxFiresPerHour,
			}

			err := engine.checkRateLimit(context.Background(), trigger)

			if (err != nil) != tt.wantErr {
				t.Errorf("checkRateLimit() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestFindRootCondition(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	engine := NewTriggerEngine(nil, nil, nil, logger)

	rootID := uuid.New()
	childID := uuid.New()

	tests := []struct {
		name       string
		conditions []Condition
		wantNil    bool
		wantID     uuid.UUID
	}{
		{
			name:       "empty conditions",
			conditions: nil,
			wantNil:    true,
		},
		{
			name: "single condition without parent",
			conditions: []Condition{
				{ID: rootID, Type: ConditionTypeFieldEquals},
			},
			wantNil: false,
			wantID:  rootID,
		},
		{
			name: "multiple conditions - find root",
			conditions: []Condition{
				{ID: childID, ParentConditionID: &rootID, Type: ConditionTypeFieldEquals},
				{ID: rootID, Type: ConditionTypeAnd},
			},
			wantNil: false,
			wantID:  rootID,
		},
		{
			name: "no explicit root - use first",
			conditions: []Condition{
				{ID: childID, ParentConditionID: &rootID, Type: ConditionTypeFieldEquals},
			},
			wantNil: false,
			wantID:  childID,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := engine.findRootCondition(tt.conditions)

			if tt.wantNil {
				if result != nil {
					t.Errorf("expected nil, got %v", result)
				}
				return
			}

			if result == nil {
				t.Fatal("expected non-nil result")
				return
			}

			if result.ID != tt.wantID {
				t.Errorf("got ID %v, want %v", result.ID, tt.wantID)
			}
		})
	}
}

func TestCompanyToEntity(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	engine := NewTriggerEngine(nil, nil, nil, logger)

	companyID := uuid.New()
	now := time.Now()

	company := db.Company{
		ID:               uuidToPgtype(companyID),
		Name:             pgtype.Text{String: "Test Company", Valid: true},
		LifecyclePhase:   pgtype.Text{String: "customer", Valid: true},
		ProductionStatus: pgtype.Text{String: "production", Valid: true},
		CsmOwner:         pgtype.Text{String: "john@example.com", Valid: true},
		TerritoryRegion:  pgtype.Text{String: "NA", Valid: true},
		AccountRating:    pgtype.Text{String: "A", Valid: true},
		CsmHealthScore:   pgtype.Int4{Int32: 85, Valid: true},
		CreatedAt:        pgtype.Timestamptz{Time: now, Valid: true},
		UpdatedAt:        pgtype.Timestamptz{Time: now, Valid: true},
		CustomFields:     []byte(`{"custom_field_1":"value1"}`),
	}

	entity := engine.companyToEntity(company)

	if entity.ID != companyID {
		t.Errorf("got ID %v, want %v", entity.ID, companyID)
	}
	if entity.Type != EntityTypeCompany {
		t.Errorf("got Type %v, want %v", entity.Type, EntityTypeCompany)
	}
	if entity.Data["name"] != "Test Company" {
		t.Errorf("got name %v, want %v", entity.Data["name"], "Test Company")
	}
	if entity.Data["csm_health_score"] != int32(85) {
		t.Errorf("got csm_health_score %v, want %v", entity.Data["csm_health_score"], 85)
	}
	if entity.Data["custom_field_1"] != "value1" {
		t.Errorf("got custom_field_1 %v, want %v", entity.Data["custom_field_1"], "value1")
	}
}

func TestOpportunityToEntity(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	engine := NewTriggerEngine(nil, nil, nil, logger)

	oppID := uuid.New()
	companyID := uuid.New()
	now := time.Now()
	termEnd := time.Now().AddDate(1, 0, 0)

	opp := db.Opportunity{
		ID:           uuidToPgtype(oppID),
		CompanyID:    uuidToPgtype(companyID),
		Name:         pgtype.Text{String: "Test Opportunity", Valid: true},
		StageName:    pgtype.Text{String: "Negotiation", Valid: true},
		Arr:          pgtype.Numeric{Valid: true},
		TermEndDate:  pgtype.Date{Time: termEnd, Valid: true},
		CreatedAt:    pgtype.Timestamptz{Time: now, Valid: true},
		UpdatedAt:    pgtype.Timestamptz{Time: now, Valid: true},
		CustomFields: []byte(`{"custom_opp_field":"value2"}`),
	}

	entity := engine.opportunityToEntity(opp)

	if entity.ID != oppID {
		t.Errorf("got ID %v, want %v", entity.ID, oppID)
	}
	if entity.Type != EntityTypeOpportunity {
		t.Errorf("got Type %v, want %v", entity.Type, EntityTypeOpportunity)
	}
	if entity.CompanyID == nil || *entity.CompanyID != companyID {
		t.Errorf("got CompanyID %v, want %v", entity.CompanyID, companyID)
	}
	if entity.Data["name"] != "Test Opportunity" {
		t.Errorf("got name %v, want %v", entity.Data["name"], "Test Opportunity")
	}
	if entity.Data["stage_name"] != "Negotiation" {
		t.Errorf("got stage_name %v, want %v", entity.Data["stage_name"], "Negotiation")
	}
	if entity.Data["custom_opp_field"] != "value2" {
		t.Errorf("got custom_opp_field %v, want %v", entity.Data["custom_opp_field"], "value2")
	}
}

func TestInteractionToEntity(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	engine := NewTriggerEngine(nil, nil, nil, logger)

	interactionID := uuid.New()
	companyID := uuid.New()
	now := time.Now()

	interaction := db.Interaction{
		ID:                uuidToPgtype(interactionID),
		CompanyID:         uuidToPgtype(companyID),
		SourceType:        "zendesk_ticket",
		Title:             pgtype.Text{String: "Support Request", Valid: true},
		Preview:           pgtype.Text{String: "Customer needs help with...", Valid: true},
		IsPinned:          true,
		Sentiment:         pgtype.Float4{Float32: 0.75, Valid: true},
		TicketSeverityMax: pgtype.Float4{Float32: 0.8, Valid: true},
		OccurredAt:        pgtype.Timestamptz{Time: now, Valid: true},
		CreatedAt:         pgtype.Timestamptz{Time: now, Valid: true},
	}

	entity := engine.interactionToEntity(interaction)

	if entity.ID != interactionID {
		t.Errorf("got ID %v, want %v", entity.ID, interactionID)
	}
	if entity.Type != EntityTypeInteraction {
		t.Errorf("got Type %v, want %v", entity.Type, EntityTypeInteraction)
	}
	if entity.CompanyID == nil || *entity.CompanyID != companyID {
		t.Errorf("got CompanyID %v, want %v", entity.CompanyID, companyID)
	}
	if entity.Data["source_type"] != "zendesk_ticket" {
		t.Errorf("got source_type %v, want %v", entity.Data["source_type"], "zendesk_ticket")
	}
	if entity.Data["is_pinned"] != true {
		t.Errorf("got is_pinned %v, want %v", entity.Data["is_pinned"], true)
	}
	if entity.Data["sentiment"] != float32(0.75) {
		t.Errorf("got sentiment %v, want %v", entity.Data["sentiment"], 0.75)
	}
}

func TestListTriggersReadyForEvaluation(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))

	triggerID := uuid.New()
	now := time.Now()

	queries := &engineMockQuerier{
		trigger: &db.Trigger{
			ID:                      uuidToPgtype(triggerID),
			Name:                    "Test Trigger",
			Scope:                   string(ScopeTeam),
			EntityType:              string(EntityTypeCompany),
			ScheduleIntervalMinutes: 15,
			MaxFiresPerHour:         10,
			IsEnabled:               true,
			Status:                  string(TriggerStatusActive),
			CreatedAt:               pgtype.Timestamptz{Time: now, Valid: true},
			UpdatedAt:               pgtype.Timestamptz{Time: now, Valid: true},
		},
		conditions: []db.TriggerCondition{
			{
				ID:            uuidToPgtype(uuid.New()),
				TriggerID:     uuidToPgtype(triggerID),
				ConditionType: string(ConditionTypeFieldEquals),
				Config:        []byte(`{"field":"name","value":"test"}`),
			},
		},
	}

	engine := NewTriggerEngine(nil, queries, nil, logger)

	triggers, err := engine.ListTriggersReadyForEvaluation(context.Background())
	if err != nil {
		t.Fatalf("ListTriggersReadyForEvaluation failed: %v", err)
	}

	if len(triggers) != 1 {
		t.Fatalf("got %d triggers, want 1", len(triggers))
	}

	if triggers[0].ID != triggerID {
		t.Errorf("got ID %v, want %v", triggers[0].ID, triggerID)
	}
}

func TestEvaluateTrigger_NoConditions(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))

	queries := &engineMockQuerier{}
	engine := NewTriggerEngine(nil, queries, nil, logger)

	trigger := &Trigger{
		ID:              uuid.New(),
		Name:            "Test Trigger",
		EntityType:      EntityTypeCompany,
		MaxFiresPerHour: 0,
		Conditions:      nil, // No conditions
	}

	err := engine.EvaluateTrigger(context.Background(), trigger)
	if err == nil {
		t.Error("expected error for trigger with no conditions")
	}
}

func TestEvaluateTrigger_RateLimited(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))

	queries := &engineMockQuerier{
		recentExecCount: 100, // Exceeds rate limit
	}
	engine := NewTriggerEngine(nil, queries, nil, logger)

	trigger := &Trigger{
		ID:              uuid.New(),
		Name:            "Test Trigger",
		EntityType:      EntityTypeCompany,
		MaxFiresPerHour: 10, // Rate limit set
		Conditions: []Condition{
			{
				ID:     uuid.New(),
				Type:   ConditionTypeFieldEquals,
				Config: json.RawMessage(`{"field":"name","value":"test"}`),
			},
		},
	}

	err := engine.EvaluateTrigger(context.Background(), trigger)
	if err == nil {
		t.Error("expected error for rate limited trigger")
	}
}

func TestInitializeState_SkipsInteractionTriggers(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))

	queries := &engineMockQuerier{}
	engine := NewTriggerEngine(nil, queries, nil, logger)

	// Create an interaction trigger
	trigger := &Trigger{
		ID:         uuid.New(),
		Name:       "Test Interaction Trigger",
		EntityType: EntityTypeInteraction, // This should cause skip
		Conditions: []Condition{
			{
				ID:     uuid.New(),
				Type:   ConditionTypeSentimentThreshold,
				Config: json.RawMessage(`{"operator":"lt","value":-0.5}`),
			},
		},
	}

	// InitializeState should skip interaction triggers and return 0 with no error
	count, err := engine.InitializeState(context.Background(), trigger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 0 {
		t.Errorf("expected count 0 for interaction trigger, got %d", count)
	}

	// Verify no database calls were made (no state entries created)
	if len(queries.upsertEntityStateCalls) > 0 {
		t.Errorf("expected no UpsertEntityState calls for interaction trigger, got %d", len(queries.upsertEntityStateCalls))
	}
}
