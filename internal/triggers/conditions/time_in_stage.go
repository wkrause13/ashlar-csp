package conditions

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/solo-io/customer360/internal/triggers"
)

// TimeInStageEvaluator evaluates "has been in stage for X days" conditions
// Used for detecting stalled lifecycle stages (e.g., "in Onboarding for 45+ days")
type TimeInStageEvaluator struct {
	logger *slog.Logger
}

// NewTimeInStageEvaluator creates a new time in stage evaluator
func NewTimeInStageEvaluator(logger *slog.Logger) *TimeInStageEvaluator {
	return &TimeInStageEvaluator{
		logger: logger,
	}
}

// Type returns the condition type
func (e *TimeInStageEvaluator) Type() triggers.ConditionType {
	return triggers.ConditionTypeTimeInStage
}

// Evaluate checks if the entity has been in a specific stage for more than X days
func (e *TimeInStageEvaluator) Evaluate(
	ctx context.Context,
	entity triggers.Entity,
	config json.RawMessage,
) (bool, error) {
	var cfg triggers.TimeInStageConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, fmt.Errorf("parsing time_in_stage config: %w", err)
	}

	// Get the stage field value from entity data
	stageValue, ok := entity.Data[cfg.StageField]
	if !ok {
		e.logger.Debug("stage field not found in entity",
			"field", cfg.StageField,
			"entityID", entity.ID,
		)
		return false, nil
	}

	// Check if current stage matches the configured stage
	currentStage, ok := stageValue.(string)
	if !ok {
		e.logger.Debug("stage field is not a string",
			"field", cfg.StageField,
			"entityID", entity.ID,
			"type", fmt.Sprintf("%T", stageValue),
		)
		return false, nil
	}

	if currentStage != cfg.StageValue {
		// Not in the target stage
		return false, nil
	}

	// Get the stage change timestamp
	// First try lifecycle_stage_changed_at, then fall back to updated_at
	var stageChangedAt time.Time
	if changedAt, ok := entity.Data["lifecycle_stage_changed_at"]; ok {
		stageChangedAt, ok = parseTime(changedAt)
		if !ok {
			e.logger.Debug("failed to parse lifecycle_stage_changed_at",
				"entityID", entity.ID,
				"value", changedAt,
			)
		}
	}

	// Fall back to updated_at if no specific change timestamp
	if stageChangedAt.IsZero() {
		if updatedAt, ok := entity.Data["updated_at"]; ok {
			stageChangedAt, ok = parseTime(updatedAt)
			if !ok {
				e.logger.Debug("failed to parse updated_at",
					"entityID", entity.ID,
					"value", updatedAt,
				)
				return false, nil
			}
		}
	}

	if stageChangedAt.IsZero() {
		e.logger.Debug("no timestamp available for stage duration calculation",
			"entityID", entity.ID,
		)
		return false, nil
	}

	// Calculate days in stage
	now := time.Now().UTC()
	daysInStage := int(now.Sub(stageChangedAt).Hours() / 24)

	matches := daysInStage >= cfg.DaysThreshold
	if matches {
		e.logger.Debug("time_in_stage condition matched",
			"entityID", entity.ID,
			"stageField", cfg.StageField,
			"stageValue", cfg.StageValue,
			"daysInStage", daysInStage,
			"threshold", cfg.DaysThreshold,
		)
	}

	return matches, nil
}

// parseTime attempts to parse a time value from various types
func parseTime(v interface{}) (time.Time, bool) {
	switch val := v.(type) {
	case time.Time:
		return val, true
	case string:
		// Try common formats
		formats := []string{
			time.RFC3339,
			"2006-01-02T15:04:05Z",
			"2006-01-02T15:04:05.000Z",
			"2006-01-02",
		}
		for _, format := range formats {
			if t, err := time.Parse(format, val); err == nil {
				return t, true
			}
		}
	}
	return time.Time{}, false
}
