package api

import (
	"testing"
	"time"
)

func TestCalculateTimeWindow(t *testing.T) {
	// Fixed reference time for consistent testing
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		daysStr     string
		startStr    string
		endStr      string
		wantStart   time.Time
		wantEnd     time.Time
		wantErr     bool
		errContains string
	}{
		{
			name:      "default 120 days when no params provided",
			daysStr:   "",
			startStr:  "",
			endStr:    "",
			wantStart: now.AddDate(0, 0, -120),
			wantEnd:   now,
			wantErr:   false,
		},
		{
			name:      "valid days=7",
			daysStr:   "7",
			startStr:  "",
			endStr:    "",
			wantStart: now.AddDate(0, 0, -7),
			wantEnd:   now,
			wantErr:   false,
		},
		{
			name:      "valid days=30",
			daysStr:   "30",
			startStr:  "",
			endStr:    "",
			wantStart: now.AddDate(0, 0, -30),
			wantEnd:   now,
			wantErr:   false,
		},
		{
			name:      "valid days=60",
			daysStr:   "60",
			startStr:  "",
			endStr:    "",
			wantStart: now.AddDate(0, 0, -60),
			wantEnd:   now,
			wantErr:   false,
		},
		{
			name:      "valid days=90",
			daysStr:   "90",
			startStr:  "",
			endStr:    "",
			wantStart: now.AddDate(0, 0, -90),
			wantEnd:   now,
			wantErr:   false,
		},
		{
			name:      "valid days=120",
			daysStr:   "120",
			startStr:  "",
			endStr:    "",
			wantStart: now.AddDate(0, 0, -120),
			wantEnd:   now,
			wantErr:   false,
		},
		{
			name:        "invalid days=15 (not in allowed list)",
			daysStr:     "15",
			startStr:    "",
			endStr:      "",
			wantErr:     true,
			errContains: "invalid days parameter",
		},
		{
			name:        "invalid days=abc (not a number)",
			daysStr:     "abc",
			startStr:    "",
			endStr:      "",
			wantErr:     true,
			errContains: "invalid days parameter",
		},
		{
			name:        "invalid days=-7 (negative)",
			daysStr:     "-7",
			startStr:    "",
			endStr:      "",
			wantErr:     true,
			errContains: "invalid days parameter",
		},
		{
			name:      "custom date range takes precedence over days",
			daysStr:   "30",
			startStr:  "2026-01-01",
			endStr:    "2026-01-31",
			wantStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2026, 1, 31, 23, 59, 59, 999999999, time.UTC),
			wantErr:   false,
		},
		{
			name:      "custom date range without days",
			daysStr:   "",
			startStr:  "2026-01-01",
			endStr:    "2026-01-31",
			wantStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2026, 1, 31, 23, 59, 59, 999999999, time.UTC),
			wantErr:   false,
		},
		{
			name:        "invalid start date format",
			daysStr:     "",
			startStr:    "01-01-2026",
			endStr:      "2026-01-31",
			wantErr:     true,
			errContains: "invalid start date format",
		},
		{
			name:        "invalid end date format",
			daysStr:     "",
			startStr:    "2026-01-01",
			endStr:      "31-01-2026",
			wantErr:     true,
			errContains: "invalid end date format",
		},
		{
			name:        "end date before start date",
			daysStr:     "",
			startStr:    "2026-01-31",
			endStr:      "2026-01-01",
			wantErr:     true,
			errContains: "invalid date range",
		},
		{
			name:      "only start provided (incomplete range uses days logic)",
			daysStr:   "",
			startStr:  "2026-01-01",
			endStr:    "",
			wantStart: now.AddDate(0, 0, -120), // Falls through to default
			wantEnd:   now,
			wantErr:   false,
		},
		{
			name:      "only end provided (incomplete range uses days logic)",
			daysStr:   "",
			startStr:  "",
			endStr:    "2026-01-31",
			wantStart: now.AddDate(0, 0, -120), // Falls through to default
			wantEnd:   now,
			wantErr:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := calculateTimeWindowWithNow(tt.daysStr, tt.startStr, tt.endStr, now)

			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error containing %q, got nil", tt.errContains)
					return
				}
				if tt.errContains != "" && !containsString(err.Error(), tt.errContains) {
					t.Errorf("error = %q, want error containing %q", err.Error(), tt.errContains)
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if got == nil {
				t.Errorf("expected non-nil TimeWindow, got nil")
				return
			}

			if !got.Start.Equal(tt.wantStart) {
				t.Errorf("Start = %v, want %v", got.Start, tt.wantStart)
			}

			if !got.End.Equal(tt.wantEnd) {
				t.Errorf("End = %v, want %v", got.End, tt.wantEnd)
			}
		})
	}
}

func TestValidDays(t *testing.T) {
	// Test that valid days map contains exactly the allowed values
	expected := map[int]bool{7: true, 30: true, 60: true, 90: true, 120: true}

	if len(ValidDays) != len(expected) {
		t.Errorf("ValidDays has %d entries, want %d", len(ValidDays), len(expected))
	}

	for k, v := range expected {
		if ValidDays[k] != v {
			t.Errorf("ValidDays[%d] = %v, want %v", k, ValidDays[k], v)
		}
	}
}

func TestDefaultDays(t *testing.T) {
	if DefaultDays != 120 {
		t.Errorf("DefaultDays = %d, want 120", DefaultDays)
	}
}

// containsString is a helper to check if a string contains a substring
func containsString(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && len(substr) > 0 && stringContains(s, substr)))
}

func stringContains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
