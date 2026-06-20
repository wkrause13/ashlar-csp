package conditions

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/solo-io/customer360/internal/triggers"
)

// ChurnRiskThresholdConfig configures the churn risk threshold condition
type ChurnRiskThresholdConfig struct {
	MinScore    float64  `json:"min_score"`    // Minimum churn risk score (0-1)
	SignalTypes []string `json:"signal_types"` // Optional: only trigger on specific signals
	Competitors []string `json:"competitors"`  // Optional: only trigger on specific competitors
}

// ChurnRiskThresholdEvaluator evaluates churn risk score threshold conditions
type ChurnRiskThresholdEvaluator struct {
	logger *slog.Logger
}

// NewChurnRiskThresholdEvaluator creates a new churn risk threshold evaluator
func NewChurnRiskThresholdEvaluator(logger *slog.Logger) *ChurnRiskThresholdEvaluator {
	return &ChurnRiskThresholdEvaluator{
		logger: logger,
	}
}

// Type returns the condition type
func (e *ChurnRiskThresholdEvaluator) Type() triggers.ConditionType {
	return triggers.ConditionTypeChurnRiskThreshold
}

// Evaluate checks if the entity matches the churn risk threshold condition
func (e *ChurnRiskThresholdEvaluator) Evaluate(
	ctx context.Context,
	entity triggers.Entity,
	config json.RawMessage,
) (bool, error) {
	var cfg ChurnRiskThresholdConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, fmt.Errorf("parsing churn_risk_threshold config: %w", err)
	}

	// Get churn risk score from entity data
	scoreValue, ok := entity.Data["churn_risk_score"]
	if !ok {
		return false, nil
	}

	score, err := toFloat64(scoreValue)
	if err != nil {
		return false, nil
	}

	// Check score threshold
	if score < cfg.MinScore {
		return false, nil
	}

	// Optional: filter by signal types
	if len(cfg.SignalTypes) > 0 {
		signals := toStringSlice(entity.Data["churn_signals"])
		if !hasOverlap(signals, cfg.SignalTypes) {
			return false, nil
		}
	}

	// Optional: filter by competitors
	if len(cfg.Competitors) > 0 {
		competitors := toStringSlice(entity.Data["competitors_mentioned"])
		if !hasOverlap(competitors, cfg.Competitors) {
			return false, nil
		}
	}

	e.logger.Debug("churn_risk_threshold condition matched",
		"entityID", entity.ID,
		"score", score,
		"minScore", cfg.MinScore,
	)

	return true, nil
}

// hasOverlap checks if two string slices have any common elements
func hasOverlap(a, b []string) bool {
	set := make(map[string]bool, len(b))
	for _, s := range b {
		set[s] = true
	}
	for _, s := range a {
		if set[s] {
			return true
		}
	}
	return false
}

// toStringSlice converts an interface{} to []string
// Handles both []string and []interface{} types
func toStringSlice(v interface{}) []string {
	if v == nil {
		return nil
	}

	// Direct []string
	if ss, ok := v.([]string); ok {
		return ss
	}

	// []interface{} (common from JSON unmarshaling)
	if arr, ok := v.([]interface{}); ok {
		result := make([]string, 0, len(arr))
		for _, item := range arr {
			if s, ok := item.(string); ok {
				result = append(result, s)
			}
		}
		return result
	}

	return nil
}
