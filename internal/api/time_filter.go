package api

import (
	"fmt"
	"strconv"
	"time"
)

// TimeWindow represents the calculated time range for dashboard filtering
type TimeWindow struct {
	Start time.Time
	End   time.Time
}

// ValidDays are the allowed preset day values
var ValidDays = map[int]bool{7: true, 30: true, 60: true, 90: true, 120: true}

// DefaultDays is the default time window when no params provided
const DefaultDays = 120

// CalculateTimeWindow determines the effective time window from query params.
// Priority: custom date range > days preset > default 120 days
func CalculateTimeWindow(daysStr, startStr, endStr string) (*TimeWindow, error) {
	return calculateTimeWindowWithNow(daysStr, startStr, endStr, time.Now())
}

// calculateTimeWindowWithNow is an internal version that accepts a custom "now" for testing
func calculateTimeWindowWithNow(daysStr, startStr, endStr string, now time.Time) (*TimeWindow, error) {
	// Priority 1: Custom date range (if both start and end provided)
	if startStr != "" && endStr != "" {
		start, err := time.Parse("2006-01-02", startStr)
		if err != nil {
			return nil, fmt.Errorf("invalid start date format: use YYYY-MM-DD")
		}
		end, err := time.Parse("2006-01-02", endStr)
		if err != nil {
			return nil, fmt.Errorf("invalid end date format: use YYYY-MM-DD")
		}
		if end.Before(start) {
			return nil, fmt.Errorf("invalid date range: end must be on or after start")
		}
		// Include full end day (end of day)
		end = end.Add(24*time.Hour - time.Nanosecond)
		return &TimeWindow{Start: start, End: end}, nil
	}

	// Priority 2: Days preset
	if daysStr != "" {
		days, err := strconv.Atoi(daysStr)
		if err != nil || !ValidDays[days] {
			return nil, fmt.Errorf("invalid days parameter: must be 7, 30, 60, 90, or 120")
		}
		return &TimeWindow{
			Start: now.AddDate(0, 0, -days),
			End:   now,
		}, nil
	}

	// Priority 3: Default 90 days
	return &TimeWindow{
		Start: now.AddDate(0, 0, -DefaultDays),
		End:   now,
	}, nil
}
