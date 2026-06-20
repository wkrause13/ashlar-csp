package conditions

import (
	"testing"

	"github.com/solo-io/customer360/internal/test"
	"github.com/solo-io/customer360/internal/triggers"
)

func TestRegisterAll(t *testing.T) {
	logger := test.TestLogger(t)
	registry := triggers.NewEvaluatorRegistry(logger)

	// Register all evaluators
	RegisterAll(registry, logger)

	// Verify all expected condition types are registered
	// Note: FieldChangedFrom and FieldChangedTo removed in triggers redesign
	expectedTypes := []triggers.ConditionType{
		triggers.ConditionTypeFieldEquals,
		triggers.ConditionTypeAffectThreshold,
		triggers.ConditionTypeSentimentThreshold,
		triggers.ConditionTypeSeverityThreshold,
		triggers.ConditionTypeTimeBeforeDate,
		triggers.ConditionTypeTimeAfterDate,
		triggers.ConditionTypeTimeInStage,
	}

	for _, condType := range expectedTypes {
		t.Run(string(condType), func(t *testing.T) {
			evaluator, ok := registry.Get(condType)
			if !ok {
				t.Errorf("Evaluator for %s not registered", condType)
				return
			}
			if evaluator.Type() != condType {
				t.Errorf("Evaluator type = %s, want %s", evaluator.Type(), condType)
			}
		})
	}
}

func TestFieldEqualsEvaluator_Type(t *testing.T) {
	logger := test.TestLogger(t)
	evaluator := NewFieldEqualsEvaluator(logger)

	if evaluator.Type() != triggers.ConditionTypeFieldEquals {
		t.Errorf("Type() = %s, want %s", evaluator.Type(), triggers.ConditionTypeFieldEquals)
	}
}

func TestTimeBeforeDateEvaluator_Type(t *testing.T) {
	logger := test.TestLogger(t)
	evaluator := NewTimeBeforeDateEvaluator(logger)

	if evaluator.Type() != triggers.ConditionTypeTimeBeforeDate {
		t.Errorf("Type() = %s, want %s", evaluator.Type(), triggers.ConditionTypeTimeBeforeDate)
	}
}

func TestTimeAfterDateEvaluator_Type(t *testing.T) {
	logger := test.TestLogger(t)
	evaluator := NewTimeAfterDateEvaluator(logger)

	if evaluator.Type() != triggers.ConditionTypeTimeAfterDate {
		t.Errorf("Type() = %s, want %s", evaluator.Type(), triggers.ConditionTypeTimeAfterDate)
	}
}

func TestSentimentThresholdEvaluator_Type(t *testing.T) {
	logger := test.TestLogger(t)
	evaluator := NewSentimentThresholdEvaluator(logger)

	if evaluator.Type() != triggers.ConditionTypeSentimentThreshold {
		t.Errorf("Type() = %s, want %s", evaluator.Type(), triggers.ConditionTypeSentimentThreshold)
	}
}
