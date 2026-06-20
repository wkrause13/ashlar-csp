package conditions

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/solo-io/customer360/internal/triggers"
)

// FieldEqualsEvaluator evaluates field equality conditions
// Used for checking if a field has a specific value
type FieldEqualsEvaluator struct {
	logger *slog.Logger
}

// NewFieldEqualsEvaluator creates a new field equals evaluator
func NewFieldEqualsEvaluator(logger *slog.Logger) *FieldEqualsEvaluator {
	return &FieldEqualsEvaluator{
		logger: logger,
	}
}

// Type returns the condition type
func (e *FieldEqualsEvaluator) Type() triggers.ConditionType {
	return triggers.ConditionTypeFieldEquals
}

// Evaluate checks if the entity field equals the configured value
func (e *FieldEqualsEvaluator) Evaluate(
	ctx context.Context,
	entity triggers.Entity,
	config json.RawMessage,
) (bool, error) {
	var cfg triggers.FieldEqualsConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, fmt.Errorf("parsing field_equals config: %w", err)
	}

	if cfg.Field == "" {
		e.logger.Debug("field_equals condition has empty field name")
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

	// Compare values with type coercion
	matches := valuesEqual(fieldValue, cfg.Value)
	if matches {
		e.logger.Debug("field_equals condition matched",
			"entityID", entity.ID,
			"field", cfg.Field,
			"value", cfg.Value,
		)
	}

	return matches, nil
}

// valuesEqual compares two values with type coercion for common cases
func valuesEqual(a, b interface{}) bool {
	// Handle nil cases
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}

	// Convert both to strings for comparison (handles most cases)
	strA := fmt.Sprintf("%v", a)
	strB := fmt.Sprintf("%v", b)

	// Case-insensitive string comparison
	return strings.EqualFold(strA, strB)
}
