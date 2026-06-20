package conditions

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/solo-io/customer360/internal/triggers"
)

// SentimentThresholdEvaluator evaluates sentiment score threshold conditions
// Used for detecting high-severity negative sentiment in interactions
type SentimentThresholdEvaluator struct {
	logger *slog.Logger
}

// NewSentimentThresholdEvaluator creates a new sentiment threshold evaluator
func NewSentimentThresholdEvaluator(logger *slog.Logger) *SentimentThresholdEvaluator {
	return &SentimentThresholdEvaluator{
		logger: logger,
	}
}

// Type returns the condition type
func (e *SentimentThresholdEvaluator) Type() triggers.ConditionType {
	return triggers.ConditionTypeSentimentThreshold
}

// Evaluate checks if the entity matches the sentiment threshold condition
// Sentiment scores range from -1.0 (very negative) to 1.0 (very positive)
func (e *SentimentThresholdEvaluator) Evaluate(
	ctx context.Context,
	entity triggers.Entity,
	config json.RawMessage,
) (bool, error) {
	var cfg triggers.ThresholdConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, fmt.Errorf("parsing sentiment_threshold config: %w", err)
	}

	// Get sentiment value from entity data
	sentimentValue, ok := entity.Data["sentiment"]
	if !ok {
		e.logger.Debug("sentiment field not found in entity",
			"entityID", entity.ID,
			"entityType", entity.Type,
		)
		return false, nil
	}

	// Convert to float64
	sentiment, err := toFloat64(sentimentValue)
	if err != nil {
		e.logger.Debug("failed to convert sentiment to float64",
			"entityID", entity.ID,
			"value", sentimentValue,
			"error", err,
		)
		return false, nil
	}

	// Compare using the operator
	matches := triggers.CompareWithOperator(sentiment, cfg.Operator, cfg.Value)
	if matches {
		e.logger.Debug("sentiment_threshold condition matched",
			"entityID", entity.ID,
			"sentiment", sentiment,
			"operator", cfg.Operator,
			"threshold", cfg.Value,
		)
	}

	return matches, nil
}

// toFloat64 converts various numeric types to float64
func toFloat64(v interface{}) (float64, error) {
	switch val := v.(type) {
	case float64:
		return val, nil
	case float32:
		return float64(val), nil
	case int:
		return float64(val), nil
	case int64:
		return float64(val), nil
	case int32:
		return float64(val), nil
	case json.Number:
		return val.Float64()
	default:
		return 0, fmt.Errorf("unsupported numeric type: %T", v)
	}
}
