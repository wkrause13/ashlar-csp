//go:build ignore
// +build ignore

// TODO: This file needs to be updated for the triggers redesign.
// It references functions (companyToEntity, opportunityToEntity) from scheduler.go.

package triggers

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/solo-io/customer360/internal/db"
)

// TriggerTestResult represents the result of testing a trigger
type TriggerTestResult struct {
	WouldFire        bool
	MatchingEntities []Entity
	Errors           []string
}

// TriggerTester evaluates triggers without executing actions
type TriggerTester struct {
	queries       db.Querier
	treeEvaluator *TreeEvaluator
	logger        *slog.Logger
}

// NewTriggerTester creates a new trigger tester
func NewTriggerTester(queries db.Querier, registry *EvaluatorRegistry, logger *slog.Logger) *TriggerTester {
	return &TriggerTester{
		queries:       queries,
		treeEvaluator: NewTreeEvaluator(registry, logger),
		logger:        logger,
	}
}

// Test evaluates a trigger and returns which entities would match
func (t *TriggerTester) Test(ctx context.Context, triggerID uuid.UUID, conditions []Condition, entityType EntityType) (*TriggerTestResult, error) {
	result := &TriggerTestResult{
		MatchingEntities: []Entity{},
		Errors:           []string{},
	}

	if len(conditions) == 0 {
		result.Errors = append(result.Errors, "no conditions defined")
		return result, nil
	}

	// Get entities based on entity type
	var entities []Entity
	var err error

	switch entityType {
	case EntityTypeCompany:
		entities, err = t.getCompanyEntities(ctx)
	case EntityTypeOpportunity:
		entities, err = t.getOpportunityEntities(ctx)
	default:
		result.Errors = append(result.Errors, fmt.Sprintf("unsupported entity type: %s", entityType))
		return result, nil
	}

	if err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("failed to fetch entities: %v", err))
		return result, nil
	}

	// Build condition tree from flat conditions
	rootCondition := conditions[0]

	// Evaluate each entity against the conditions
	for _, entity := range entities {
		matched, err := t.treeEvaluator.EvaluateConditions(ctx, []Condition{rootCondition}, entity)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("evaluation error for entity %s: %v", entity.ID, err))
			continue
		}

		if matched {
			result.MatchingEntities = append(result.MatchingEntities, entity)
		}
	}

	result.WouldFire = len(result.MatchingEntities) > 0
	return result, nil
}

// getCompanyEntities retrieves company entities for evaluation
func (t *TriggerTester) getCompanyEntities(ctx context.Context) ([]Entity, error) {
	companies, err := t.queries.ListCompanies(ctx, db.ListCompaniesParams{
		Limit:  100, // Limit for testing to avoid too many results
		Offset: 0,
	})
	if err != nil {
		return nil, fmt.Errorf("listing companies: %w", err)
	}

	entities := make([]Entity, len(companies))
	for i, c := range companies {
		entities[i] = companyToEntity(c)
	}

	return entities, nil
}

// getOpportunityEntities retrieves opportunity entities for evaluation
func (t *TriggerTester) getOpportunityEntities(ctx context.Context) ([]Entity, error) {
	opportunities, err := t.queries.ListOpportunities(ctx, db.ListOpportunitiesParams{
		Limit:  100, // Limit for testing to avoid too many results
		Offset: 0,
	})
	if err != nil {
		return nil, fmt.Errorf("listing opportunities: %w", err)
	}

	entities := make([]Entity, len(opportunities))
	for i, o := range opportunities {
		entities[i] = opportunityToEntity(o)
	}

	return entities, nil
}

// NewDefaultEvaluatorRegistry creates an EvaluatorRegistry with all default evaluators
func NewDefaultEvaluatorRegistry(logger *slog.Logger) *EvaluatorRegistry {
	registry := NewEvaluatorRegistry(logger)
	// Note: Individual evaluators are registered via the RegisterEvaluators function
	// in the conditions package. The API server should call that function.
	return registry
}
