package conditions

import (
	"log/slog"

	"github.com/solo-io/customer360/internal/triggers"
)

// RegisterAll registers all condition evaluators with the registry
func RegisterAll(registry *triggers.EvaluatorRegistry, logger *slog.Logger) {
	registry.Register(NewFieldEqualsEvaluator(logger))
	registry.Register(NewFieldComparisonEvaluator(logger))
	registry.Register(NewAffectThresholdEvaluator(logger))
	registry.Register(NewSentimentThresholdEvaluator(logger))
	registry.Register(NewSeverityThresholdEvaluator(logger))
	registry.Register(NewTimeBeforeDateEvaluator(logger))
	registry.Register(NewTimeAfterDateEvaluator(logger))
	registry.Register(NewTimeInStageEvaluator(logger))
	registry.Register(NewChurnRiskThresholdEvaluator(logger))
}
