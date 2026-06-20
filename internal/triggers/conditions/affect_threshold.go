package conditions

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/solo-io/customer360/internal/triggers"
)

// AffectThresholdEvaluator evaluates affect strength threshold conditions
// Used for detecting strong emotional affect in interactions
type AffectThresholdEvaluator struct {
	logger *slog.Logger
}

// NewAffectThresholdEvaluator creates a new affect threshold evaluator
func NewAffectThresholdEvaluator(logger *slog.Logger) *AffectThresholdEvaluator {
	return &AffectThresholdEvaluator{
		logger: logger,
	}
}

// Type returns the condition type
func (e *AffectThresholdEvaluator) Type() triggers.ConditionType {
	return triggers.ConditionTypeAffectThreshold
}

// Evaluate checks if the entity matches the affect threshold condition
// Affect strength ranges from 0.0 (low affect) to 1.0 (strong affect)
func (e *AffectThresholdEvaluator) Evaluate(
	ctx context.Context,
	entity triggers.Entity,
	config json.RawMessage,
) (bool, error) {
	var cfg triggers.ThresholdConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, fmt.Errorf("parsing affect_threshold config: %w", err)
	}

	// Get affect value from entity data
	// Try both "affect_strength" (from DB) and "affect" (normalized)
	var affectValue interface{}
	var ok bool

	affectValue, ok = entity.Data["affect_strength"]
	if !ok {
		affectValue, ok = entity.Data["affect"]
		if !ok {
			e.logger.Debug("affect field not found in entity",
				"entityID", entity.ID,
				"entityType", entity.Type,
			)
			return false, nil
		}
	}

	// Convert to float64
	affect, err := toFloat64(affectValue)
	if err != nil {
		e.logger.Debug("failed to convert affect to float64",
			"entityID", entity.ID,
			"value", affectValue,
			"error", err,
		)
		return false, nil
	}

	// Compare using the operator
	matches := triggers.CompareWithOperator(affect, cfg.Operator, cfg.Value)
	if matches {
		e.logger.Debug("affect_threshold condition matched",
			"entityID", entity.ID,
			"affect", affect,
			"operator", cfg.Operator,
			"threshold", cfg.Value,
		)
	}

	return matches, nil
}
