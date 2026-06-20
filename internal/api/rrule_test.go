package api

import "testing"

func TestParseRRULEToCadence(t *testing.T) {
	tests := []struct {
		name     string
		rrule    string
		expected string
	}{
		{
			name:     "empty string",
			rrule:    "",
			expected: "",
		},
		{
			name:     "daily",
			rrule:    "RRULE:FREQ=DAILY",
			expected: "Daily",
		},
		{
			name:     "every 2 days",
			rrule:    "RRULE:FREQ=DAILY;INTERVAL=2",
			expected: "Every 2 days",
		},
		{
			name:     "weekly",
			rrule:    "RRULE:FREQ=WEEKLY",
			expected: "Weekly",
		},
		{
			name:     "weekly on wednesday",
			rrule:    "RRULE:FREQ=WEEKLY;BYDAY=WE",
			expected: "Weekly on Wed",
		},
		{
			name:     "every 2 weeks on tuesday",
			rrule:    "RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=TU",
			expected: "Every 2 weeks on Tue",
		},
		{
			name:     "weekly on multiple days",
			rrule:    "RRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR",
			expected: "Weekly on Mon, Wed, Fri",
		},
		{
			name:     "monthly",
			rrule:    "RRULE:FREQ=MONTHLY",
			expected: "Monthly",
		},
		{
			name:     "monthly on 15th",
			rrule:    "RRULE:FREQ=MONTHLY;BYMONTHDAY=15",
			expected: "Monthly on the 15th",
		},
		{
			name:     "monthly on 1st",
			rrule:    "RRULE:FREQ=MONTHLY;BYMONTHDAY=1",
			expected: "Monthly on the 1st",
		},
		{
			name:     "monthly on 2nd",
			rrule:    "RRULE:FREQ=MONTHLY;BYMONTHDAY=2",
			expected: "Monthly on the 2nd",
		},
		{
			name:     "monthly on 3rd",
			rrule:    "RRULE:FREQ=MONTHLY;BYMONTHDAY=3",
			expected: "Monthly on the 3rd",
		},
		{
			name:     "monthly on 11th (special case)",
			rrule:    "RRULE:FREQ=MONTHLY;BYMONTHDAY=11",
			expected: "Monthly on the 11th",
		},
		{
			name:     "monthly on 2nd Tuesday",
			rrule:    "RRULE:FREQ=MONTHLY;BYDAY=2TU",
			expected: "Monthly on the 2nd Tuesday",
		},
		{
			name:     "monthly on last Friday",
			rrule:    "RRULE:FREQ=MONTHLY;BYDAY=-1FR",
			expected: "Monthly on the last Friday",
		},
		{
			name:     "every 3 months",
			rrule:    "RRULE:FREQ=MONTHLY;INTERVAL=3",
			expected: "Every 3 months",
		},
		{
			name:     "yearly",
			rrule:    "RRULE:FREQ=YEARLY",
			expected: "Yearly",
		},
		{
			name:     "every 2 years",
			rrule:    "RRULE:FREQ=YEARLY;INTERVAL=2",
			expected: "Every 2 years",
		},
		{
			name:     "without RRULE prefix",
			rrule:    "FREQ=WEEKLY;BYDAY=TH",
			expected: "Weekly on Thu",
		},
		{
			name:     "unknown frequency",
			rrule:    "RRULE:FREQ=UNKNOWN",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ParseRRULEToCadence(tt.rrule)
			if result != tt.expected {
				t.Errorf("ParseRRULEToCadence(%q) = %q, want %q", tt.rrule, result, tt.expected)
			}
		})
	}
}

func TestParseRecurrenceArray(t *testing.T) {
	tests := []struct {
		name       string
		recurrence []string
		expected   string
	}{
		{
			name:       "empty array",
			recurrence: []string{},
			expected:   "",
		},
		{
			name:       "single RRULE",
			recurrence: []string{"RRULE:FREQ=WEEKLY;BYDAY=WE"},
			expected:   "Weekly on Wed",
		},
		{
			name:       "RRULE with EXDATE",
			recurrence: []string{"RRULE:FREQ=WEEKLY;BYDAY=FR", "EXDATE:20240101T100000Z"},
			expected:   "Weekly on Fri",
		},
		{
			name:       "no RRULE",
			recurrence: []string{"EXDATE:20240101T100000Z"},
			expected:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ParseRecurrenceArray(tt.recurrence)
			if result != tt.expected {
				t.Errorf("ParseRecurrenceArray(%v) = %q, want %q", tt.recurrence, result, tt.expected)
			}
		})
	}
}
