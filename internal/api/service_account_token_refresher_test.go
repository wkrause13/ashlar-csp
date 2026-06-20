package api

import (
	"testing"
	"time"
)

type warnRecorder struct {
	count int
}

func (w *warnRecorder) Warn(_ string, _ ...any) {
	w.count++
}

func TestGetEnvDurationWithDefault(t *testing.T) {
	t.Run("returns default when unset", func(t *testing.T) {
		t.Setenv("TEST_DURATION", "")
		recorder := &warnRecorder{}
		def := 10 * time.Minute

		got := getEnvDurationWithDefault("TEST_DURATION", def, recorder)

		if got != def {
			t.Fatalf("expected %s, got %s", def, got)
		}
		if recorder.count != 0 {
			t.Fatalf("expected no warnings, got %d", recorder.count)
		}
	})

	t.Run("parses valid duration", func(t *testing.T) {
		t.Setenv("TEST_DURATION", "45m")
		recorder := &warnRecorder{}

		got := getEnvDurationWithDefault("TEST_DURATION", 10*time.Minute, recorder)

		if got != 45*time.Minute {
			t.Fatalf("expected 45m, got %s", got)
		}
		if recorder.count != 0 {
			t.Fatalf("expected no warnings, got %d", recorder.count)
		}
	})

	t.Run("falls back to default on invalid value", func(t *testing.T) {
		t.Setenv("TEST_DURATION", "forty five minutes")
		recorder := &warnRecorder{}
		def := 7 * time.Minute

		got := getEnvDurationWithDefault("TEST_DURATION", def, recorder)

		if got != def {
			t.Fatalf("expected %s, got %s", def, got)
		}
		if recorder.count != 1 {
			t.Fatalf("expected 1 warning, got %d", recorder.count)
		}
	})
}

func TestGetEnvBoolWithDefault(t *testing.T) {
	tests := []struct {
		name         string
		value        string
		defaultValue bool
		expected     bool
	}{
		{name: "unset returns default true", value: "", defaultValue: true, expected: true},
		{name: "unset returns default false", value: "", defaultValue: false, expected: false},
		{name: "true value", value: "true", defaultValue: false, expected: true},
		{name: "one value", value: "1", defaultValue: false, expected: true},
		{name: "yes value", value: "yes", defaultValue: false, expected: true},
		{name: "false value", value: "false", defaultValue: true, expected: false},
		{name: "zero value", value: "0", defaultValue: true, expected: false},
		{name: "off value", value: "off", defaultValue: true, expected: false},
		{name: "invalid falls back to default", value: "sometimes", defaultValue: true, expected: true},
		{name: "invalid falls back to default false", value: "sometimes", defaultValue: false, expected: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TEST_BOOL", tt.value)
			got := getEnvBoolWithDefault("TEST_BOOL", tt.defaultValue)
			if got != tt.expected {
				t.Fatalf("expected %v, got %v", tt.expected, got)
			}
		})
	}
}
