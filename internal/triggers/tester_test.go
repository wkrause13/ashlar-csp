//go:build ignore
// +build ignore

// TODO: This file tests tester.go which is temporarily disabled during redesign.

package triggers

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/test"
)

// mockQuerier implements db.Querier for testing
type mockQuerier struct {
	db.Querier
	companies     []db.Company
	opportunities []db.Opportunity
}

func (m *mockQuerier) ListCompanies(ctx context.Context, params db.ListCompaniesParams) ([]db.Company, error) {
	if int(params.Offset) >= len(m.companies) {
		return nil, nil
	}
	end := int(params.Offset) + int(params.Limit)
	if end > len(m.companies) {
		end = len(m.companies)
	}
	return m.companies[params.Offset:end], nil
}

func (m *mockQuerier) ListOpportunities(ctx context.Context, params db.ListOpportunitiesParams) ([]db.Opportunity, error) {
	if int(params.Offset) >= len(m.opportunities) {
		return nil, nil
	}
	end := int(params.Offset) + int(params.Limit)
	if end > len(m.opportunities) {
		end = len(m.opportunities)
	}
	return m.opportunities[params.Offset:end], nil
}

func TestTriggerTester_Test(t *testing.T) {
	logger := test.TestLogger(t)

	// Create a registry with field_equals evaluator
	registry := NewEvaluatorRegistry(logger)
	registry.Register(&mockFieldEqualsEvaluator{})

	tests := []struct {
		name           string
		companies      []db.Company
		conditions     []Condition
		entityType     EntityType
		wantWouldFire  bool
		wantMatchCount int
		wantErrors     int
	}{
		{
			name:       "no conditions returns error",
			companies:  []db.Company{},
			conditions: []Condition{},
			entityType: EntityTypeCompany,
			wantErrors: 1,
		},
		{
			name: "matches company with field_equals",
			companies: []db.Company{
				{
					ID:             pgtype.UUID{Bytes: uuid.MustParse("11111111-1111-1111-1111-111111111111"), Valid: true},
					Name:           pgtype.Text{String: "Acme Corp", Valid: true},
					LifecyclePhase: pgtype.Text{String: "customer", Valid: true},
				},
				{
					ID:             pgtype.UUID{Bytes: uuid.MustParse("22222222-2222-2222-2222-222222222222"), Valid: true},
					Name:           pgtype.Text{String: "Beta Inc", Valid: true},
					LifecyclePhase: pgtype.Text{String: "prospect", Valid: true},
				},
			},
			conditions: []Condition{
				{
					Type:   ConditionTypeFieldEquals,
					Config: mustMarshal(FieldEqualsConfig{Field: "lifecycle_phase", Value: "customer"}),
				},
			},
			entityType:     EntityTypeCompany,
			wantWouldFire:  true,
			wantMatchCount: 1,
		},
		{
			name: "no matches when field doesn't match",
			companies: []db.Company{
				{
					ID:             pgtype.UUID{Bytes: uuid.MustParse("11111111-1111-1111-1111-111111111111"), Valid: true},
					Name:           pgtype.Text{String: "Acme Corp", Valid: true},
					LifecyclePhase: pgtype.Text{String: "prospect", Valid: true},
				},
			},
			conditions: []Condition{
				{
					Type:   ConditionTypeFieldEquals,
					Config: mustMarshal(FieldEqualsConfig{Field: "lifecycle_phase", Value: "customer"}),
				},
			},
			entityType:     EntityTypeCompany,
			wantWouldFire:  false,
			wantMatchCount: 0,
		},
		{
			name:      "unsupported entity type returns error",
			companies: []db.Company{},
			conditions: []Condition{
				{
					Type:   ConditionTypeFieldEquals,
					Config: mustMarshal(FieldEqualsConfig{Field: "name", Value: "test"}),
				},
			},
			entityType: EntityType("unknown"),
			wantErrors: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			querier := &mockQuerier{
				companies: tt.companies,
			}

			tester := NewTriggerTester(querier, registry, logger)
			result, err := tester.Test(context.Background(), uuid.New(), tt.conditions, tt.entityType)

			if err != nil {
				t.Fatalf("Test() returned error: %v", err)
			}

			if result.WouldFire != tt.wantWouldFire {
				t.Errorf("WouldFire = %v, want %v", result.WouldFire, tt.wantWouldFire)
			}

			if len(result.MatchingEntities) != tt.wantMatchCount {
				t.Errorf("MatchingEntities count = %d, want %d", len(result.MatchingEntities), tt.wantMatchCount)
			}

			if len(result.Errors) != tt.wantErrors {
				t.Errorf("Errors count = %d, want %d; errors: %v", len(result.Errors), tt.wantErrors, result.Errors)
			}
		})
	}
}

func TestTriggerTester_OpportunityEntities(t *testing.T) {
	logger := test.TestLogger(t)

	registry := NewEvaluatorRegistry(logger)
	registry.Register(&mockFieldEqualsEvaluator{})

	opportunities := []db.Opportunity{
		{
			ID:        pgtype.UUID{Bytes: uuid.MustParse("11111111-1111-1111-1111-111111111111"), Valid: true},
			Name:      pgtype.Text{String: "Big Deal", Valid: true},
			StageName: pgtype.Text{String: "closed_won", Valid: true},
		},
		{
			ID:        pgtype.UUID{Bytes: uuid.MustParse("22222222-2222-2222-2222-222222222222"), Valid: true},
			Name:      pgtype.Text{String: "Lost Deal", Valid: true},
			StageName: pgtype.Text{String: "closed_lost", Valid: true},
		},
	}

	querier := &mockQuerier{
		opportunities: opportunities,
	}

	tester := NewTriggerTester(querier, registry, logger)

	conditions := []Condition{
		{
			Type:   ConditionTypeFieldEquals,
			Config: mustMarshal(FieldEqualsConfig{Field: "stage_name", Value: "closed_won"}),
		},
	}

	result, err := tester.Test(context.Background(), uuid.New(), conditions, EntityTypeOpportunity)
	if err != nil {
		t.Fatalf("Test() returned error: %v", err)
	}

	if !result.WouldFire {
		t.Error("WouldFire = false, want true")
	}

	if len(result.MatchingEntities) != 1 {
		t.Errorf("MatchingEntities count = %d, want 1", len(result.MatchingEntities))
	}

	if len(result.MatchingEntities) > 0 {
		name, ok := result.MatchingEntities[0].Data["name"].(string)
		if !ok || name != "Big Deal" {
			t.Errorf("Matching entity name = %v, want 'Big Deal'", name)
		}
	}
}

// mockFieldEqualsEvaluator is a simple evaluator for testing
type mockFieldEqualsEvaluator struct{}

func (e *mockFieldEqualsEvaluator) Type() ConditionType {
	return ConditionTypeFieldEquals
}

func (e *mockFieldEqualsEvaluator) Evaluate(ctx context.Context, entity Entity, config json.RawMessage) (bool, error) {
	var cfg FieldEqualsConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, err
	}

	fieldValue, ok := entity.Data[cfg.Field]
	if !ok {
		return false, nil
	}

	// Simple string comparison
	return fieldValue == cfg.Value, nil
}

func mustMarshal(v interface{}) json.RawMessage {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}
