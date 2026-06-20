package conditions

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/solo-io/customer360/internal/triggers"
)

// TimeBeforeDateEvaluator evaluates "X days before date field" conditions
// Used for renewal countdown triggers (e.g., "30 days before renewal date")
type TimeBeforeDateEvaluator struct {
	logger *slog.Logger
}

// NewTimeBeforeDateEvaluator creates a new time before date evaluator
func NewTimeBeforeDateEvaluator(logger *slog.Logger) *TimeBeforeDateEvaluator {
	return &TimeBeforeDateEvaluator{
		logger: logger,
	}
}

// Type returns the condition type
func (e *TimeBeforeDateEvaluator) Type() triggers.ConditionType {
	return triggers.ConditionTypeTimeBeforeDate
}

// Evaluate checks if the entity matches the time before date condition
func (e *TimeBeforeDateEvaluator) Evaluate(
	ctx context.Context,
	entity triggers.Entity,
	config json.RawMessage,
) (bool, error) {
	var cfg triggers.TimeBeforeDateConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, fmt.Errorf("parsing time_before_date config: %w", err)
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

	// Calculate the threshold date (now + days)
	now := time.Now().UTC()
	thresholdDate := now.AddDate(0, 0, cfg.Days)

	// Check if target date is within the threshold
	// For "30 days before renewal", we want target date <= threshold date
	// AND target date > now (hasn't passed yet)
	if cfg.Days > 0 {
		// Positive days: checking if date is coming up within X days
		matches := !targetDate.Before(now) && !targetDate.After(thresholdDate)
		if matches {
			e.logger.Debug("time_before_date condition matched",
				"entityID", entity.ID,
				"dateField", cfg.Field,
				"targetDate", targetDate,
				"days", cfg.Days,
				"thresholdDate", thresholdDate,
			)
		}
		return matches, nil
	}

	// Zero days: exact day match
	nowDate := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	targetDateOnly := time.Date(targetDate.Year(), targetDate.Month(), targetDate.Day(), 0, 0, 0, 0, time.UTC)
	matches := nowDate.Equal(targetDateOnly)
	if matches {
		e.logger.Debug("time_before_date condition matched (exact day)",
			"entityID", entity.ID,
			"dateField", cfg.Field,
			"targetDate", targetDate,
		)
	}
	return matches, nil
}

// parseDate attempts to parse a date string in various formats
func parseDate(s string) (time.Time, error) {
	formats := []string{
		time.RFC3339,
		"2006-01-02T15:04:05Z",
		"2006-01-02",
		"01/02/2006",
		"2006/01/02",
	}

	for _, format := range formats {
		if t, err := time.Parse(format, s); err == nil {
			return t, nil
		}
	}

	return time.Time{}, fmt.Errorf("unable to parse date: %s", s)
}
