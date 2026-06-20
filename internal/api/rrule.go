package api

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseRRULEToCadence converts an RRULE string to a human-readable cadence string.
// Examples:
//   - "RRULE:FREQ=WEEKLY;BYDAY=WE" -> "Weekly on Wed"
//   - "RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=TU" -> "Every 2 weeks on Tue"
//   - "RRULE:FREQ=MONTHLY;BYMONTHDAY=15" -> "Monthly on the 15th"
//   - "RRULE:FREQ=DAILY" -> "Daily"
func ParseRRULEToCadence(rrule string) string {
	if rrule == "" {
		return ""
	}

	// Remove RRULE: prefix if present
	rrule = strings.TrimPrefix(rrule, "RRULE:")

	// Parse into key-value pairs
	parts := strings.Split(rrule, ";")
	params := make(map[string]string)
	for _, part := range parts {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) == 2 {
			params[kv[0]] = kv[1]
		}
	}

	freq := params["FREQ"]
	interval := 1
	if intervalStr, ok := params["INTERVAL"]; ok {
		if i, err := strconv.Atoi(intervalStr); err == nil {
			interval = i
		}
	}

	var cadence string

	switch freq {
	case "DAILY":
		if interval == 1 {
			cadence = "Daily"
		} else {
			cadence = fmt.Sprintf("Every %d days", interval)
		}

	case "WEEKLY":
		if interval == 1 {
			cadence = "Weekly"
		} else if interval == 2 {
			cadence = "Every 2 weeks"
		} else {
			cadence = fmt.Sprintf("Every %d weeks", interval)
		}
		// Add day(s) if specified
		if byday, ok := params["BYDAY"]; ok {
			days := parseDays(byday)
			if len(days) > 0 {
				cadence += " on " + strings.Join(days, ", ")
			}
		}

	case "MONTHLY":
		if interval == 1 {
			cadence = "Monthly"
		} else {
			cadence = fmt.Sprintf("Every %d months", interval)
		}
		// Add day of month if specified
		if bymonthday, ok := params["BYMONTHDAY"]; ok {
			cadence += " on the " + ordinal(bymonthday)
		}
		// Add day of week if specified (e.g., "2TU" = second Tuesday)
		if byday, ok := params["BYDAY"]; ok {
			weekday := parseWeekdayPosition(byday)
			if weekday != "" {
				cadence += " on the " + weekday
			}
		}

	case "YEARLY":
		if interval == 1 {
			cadence = "Yearly"
		} else {
			cadence = fmt.Sprintf("Every %d years", interval)
		}

	default:
		// Unknown frequency, return empty
		return ""
	}

	return cadence
}

// parseDays converts BYDAY values like "MO,WE,FR" to ["Mon", "Wed", "Fri"]
func parseDays(byday string) []string {
	dayMap := map[string]string{
		"MO": "Mon",
		"TU": "Tue",
		"WE": "Wed",
		"TH": "Thu",
		"FR": "Fri",
		"SA": "Sat",
		"SU": "Sun",
	}

	var days []string
	for _, d := range strings.Split(byday, ",") {
		// Handle cases like "1MO" (first Monday) - take just the day part
		d = strings.TrimLeft(d, "-0123456789")
		if name, ok := dayMap[d]; ok {
			days = append(days, name)
		}
	}
	return days
}

// parseWeekdayPosition parses values like "2TU" to "2nd Tuesday"
func parseWeekdayPosition(byday string) string {
	dayMap := map[string]string{
		"MO": "Monday",
		"TU": "Tuesday",
		"WE": "Wednesday",
		"TH": "Thursday",
		"FR": "Friday",
		"SA": "Saturday",
		"SU": "Sunday",
	}

	// Extract position number and day code
	var pos string
	var dayCode string
	for i, c := range byday {
		if c >= '0' && c <= '9' || c == '-' {
			pos += string(c)
		} else {
			dayCode = byday[i:]
			break
		}
	}

	if pos == "" || dayCode == "" {
		return ""
	}

	dayName, ok := dayMap[dayCode]
	if !ok {
		return ""
	}

	if pos == "-1" {
		return "last " + dayName
	}
	return ordinal(pos) + " " + dayName
}

// ordinal converts a number string to its ordinal form (1 -> "1st", 2 -> "2nd", etc.)
func ordinal(n string) string {
	num, err := strconv.Atoi(n)
	if err != nil {
		return n
	}

	suffix := "th"
	switch num % 10 {
	case 1:
		if num%100 != 11 {
			suffix = "st"
		}
	case 2:
		if num%100 != 12 {
			suffix = "nd"
		}
	case 3:
		if num%100 != 13 {
			suffix = "rd"
		}
	}
	return fmt.Sprintf("%d%s", num, suffix)
}

// ParseRecurrenceArray takes an array of recurrence strings and returns the cadence.
// Google Calendar stores recurrence as an array, typically with one RRULE entry.
func ParseRecurrenceArray(recurrence []string) string {
	for _, r := range recurrence {
		if strings.HasPrefix(r, "RRULE:") {
			return ParseRRULEToCadence(r)
		}
	}
	return ""
}
