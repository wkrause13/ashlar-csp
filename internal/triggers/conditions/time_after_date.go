package conditions

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/solo-io/customer360/internal/triggers"
)

// TimeAfterDateEvaluator evaluates "X days after date field" conditions
// Used for follow-up triggers (e.g., "7 days after last contact")
type TimeAfterDateEvaluator struct {
	logger *slog.Logger
}

// NewTimeAfterDateEvaluator creates a new time after date evaluator
func NewTimeAfterDateEvaluator(logger *slog.Logger) *TimeAfterDateEvaluator {
	return &TimeAfterDateEvaluator{
		logger: logger,
	}
}

// Type returns the condition type
func (e *TimeAfterDateEvaluator) Type() triggers.ConditionType {
	return triggers.ConditionTypeTimeAfterDate
}

// Evaluate checks if the entity matches the time after date condition
func (e *TimeAfterDateEvaluator) Evaluate(
	ctx context.Context,
	entity triggers.Entity,
	config json.RawMessage,
) (bool, error) {
	var cfg triggers.TimeAfterDateConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, fmt.Errorf("parsing time_after_date config: %w", err)
	}

	// Get the date field value from entity data
	dateValue, ok := entity.Data[cfg.Field]
	if !ok {
		e.logger.Debug("date field not found in entity",
			"field", cfg.Field,
			"entityID", entity.ID,
		)
		return false, nil
	}

	// Parse the date value
	var targetDate time.Time
	switch v := dateValue.(type) {
	case time.Time:
		targetDate = v
	case string:
		// Try parsing common date formats
		var err error
		targetDate, err = parseDate(v)
		if err != nil {
			e.logger.Debug("failed to parse date",
				"field", cfg.Field,
				"value", v,
				"error", err,
			)
			return false, nil
		}
	default:
		e.logger.Debug("unsupported date field type",
			"field", cfg.Field,
			"type", fmt.Sprintf("%T", dateValue),
		)
		return false, nil
	}

	// Calculate the threshold date (target date + days)
	now := time.Now().UTC()
	thresholdDate := targetDate.AddDate(0, 0, cfg.Days)

	// Check if we are past the threshold date
	// For "7 days after last contact", we want now >= threshold date
	matches := !now.Before(thresholdDate)

	if matches {
		e.logger.Debug("time_after_date condition matched",
			"entityID", entity.ID,
			"dateField", cfg.Field,
			"targetDate", targetDate,
			"days", cfg.Days,
			"thresholdDate", thresholdDate,
		)
	}

	return matches, nil
}
