package slack

import (
	"testing"
	"time"
)

func TestParseSlackTimestamp(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantYear int
	}{
		// Use timestamp for Jan 2, 2024 to avoid timezone edge cases
		{"valid timestamp", "1704200000.123456", 2024},
		{"no micros", "1704200000", 2024},
		{"empty", "", time.Now().Year()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseSlackTimestamp(tt.input)
			if result.Year() != tt.wantYear {
				t.Errorf("expected year %d, got %d", tt.wantYear, result.Year())
			}
		})
	}
}
