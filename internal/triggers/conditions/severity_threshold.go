package conditions

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/solo-io/customer360/internal/triggers"
)

// SeverityThresholdEvaluator evaluates severity score threshold conditions
// Used for detecting high-severity issues in interactions
type SeverityThresholdEvaluator struct {
	logger *slog.Logger
}

// NewSeverityThresholdEvaluator creates a new severity threshold evaluator
func NewSeverityThresholdEvaluator(logger *slog.Logger) *SeverityThresholdEvaluator {
	return &SeverityThresholdEvaluator{
		logger: logger,
	}
}

// Type returns the condition type
func (e *SeverityThresholdEvaluator) Type() triggers.ConditionType {
	return triggers.ConditionTypeSeverityThreshold
}

// Evaluate checks if the entity matches the severity threshold condition
// Severity scores range from 0.0 (low severity) to 1.0 (high severity)
func (e *SeverityThresholdEvaluator) Evaluate(
	ctx context.Context,
	entity triggers.Entity,
	config json.RawMessage,
) (bool, error) {
	var cfg triggers.ThresholdConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, fmt.Errorf("parsing severity_threshold config: %w", err)
	}

	// Get severity value from entity data
	// Try both "severity_score" (from DB) and "severity" (normalized)
	var severityValue interface{}
	var ok bool

	severityValue, ok = entity.Data["severity_score"]
	if !ok {
		severityValue, ok = entity.Data["severity"]
		if !ok {
			e.logger.Debug("severity field not found in entity",
				"entityID", entity.ID,
				"entityType", entity.Type,
			)
			return false, nil
		}
	}

	// Convert to float64
	severity, err := toFloat64(severityValue)
	if err != nil {
		e.logger.Debug("failed to convert severity to float64",
			"entityID", entity.ID,
			"value", severityValue,
			"error", err,
		)
		return false, nil
	}

	// Compare using the operator
	matches := triggers.CompareWithOperator(severity, cfg.Operator, cfg.Value)
	if matches {
		e.logger.Debug("severity_threshold condition matched",
			"entityID", entity.ID,
			"severity", severity,
			"operator", cfg.Operator,
			"threshold", cfg.Value,
		)
	}

	return matches, nil
}
