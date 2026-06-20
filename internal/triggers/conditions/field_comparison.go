package conditions

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/solo-io/customer360/internal/triggers"
)

// FieldComparisonEvaluator evaluates numeric field comparison conditions
// Supports operators: gt (>), gte (>=), lt (<), lte (<=), eq (=)
type FieldComparisonEvaluator struct {
	logger *slog.Logger
}

// NewFieldComparisonEvaluator creates a new field comparison evaluator
func NewFieldComparisonEvaluator(logger *slog.Logger) *FieldComparisonEvaluator {
	return &FieldComparisonEvaluator{
		logger: logger,
	}
}

// Type returns the condition type
func (e *FieldComparisonEvaluator) Type() triggers.ConditionType {
	return triggers.ConditionTypeFieldComparison
}

// Evaluate checks if the entity field satisfies the comparison condition
func (e *FieldComparisonEvaluator) Evaluate(
	ctx context.Context,
	entity triggers.Entity,
	config json.RawMessage,
) (bool, error) {
	var cfg triggers.FieldComparisonConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, fmt.Errorf("parsing field_comparison config: %w", err)
	}

	if cfg.Field == "" {
		e.logger.Debug("field_comparison condition has empty field name")
		return false, nil
	}

	if cfg.Operator == "" {
		e.logger.Debug("field_comparison condition has empty operator")
		return false, nil
	}

	// Get the field value from entity data
	fieldValue, ok := entity.Data[cfg.Field]
	if !ok {
		e.logger.Debug("field not found in entity",
			"field", cfg.Field,
			"entityID", entity.ID,
		)
		return false, nil
	}

	// Convert to float64
	numericValue, err := toFloat64(fieldValue)
	if err != nil {
		e.logger.Debug("failed to convert field to numeric value",
			"field", cfg.Field,
			"entityID", entity.ID,
			"value", fieldValue,
			"error", err,
		)
		return false, nil
	}

	// Compare using the operator
	matches := triggers.CompareWithOperator(numericValue, cfg.Operator, cfg.Value)
	if matches {
		e.logger.Debug("field_comparison condition matched",
			"entityID", entity.ID,
			"field", cfg.Field,
			"value", numericValue,
			"operator", cfg.Operator,
			"threshold", cfg.Value,
		)
	}

	return matches, nil
}
