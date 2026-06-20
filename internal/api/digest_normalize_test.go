package api

import "testing"

func TestChurnSeverity(t *testing.T) {
	tests := []struct {
		name     string
		label    string
		score    float32
		expected string
	}{
		{"label critical wins", "critical", 0.5, "critical"},
		{"label high wins", "high", 0.9, "high"},
		{"label elevated wins", "elevated", 0.9, "elevated"},
		{"no label, score 0.8 is critical", "", 0.8, "critical"},
		{"no label, score 0.6 is high", "", 0.6, "high"},
		{"no label, score 0.4 is elevated", "", 0.4, "elevated"},
		{"unknown label falls back to score", "weird", 0.85, "critical"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := churnSeverity(tt.label, tt.score); got != tt.expected {
				t.Errorf("churnSeverity(%q, %v) = %q, want %q", tt.label, tt.score, got, tt.expected)
			}
		})
	}
}

func TestEscalationSeverity(t *testing.T) {
	tests := []struct {
		signalType string
		expected   string
	}{
		{"churn_risk", "critical"},
		{"negative_sentiment", "high"},
		{"renewal_at_risk", "high"},
		{"dormant", "elevated"},
		{"something_new", "elevated"},
	}
	for _, tt := range tests {
		t.Run(tt.signalType, func(t *testing.T) {
			if got := escalationSeverity(tt.signalType); got != tt.expected {
				t.Errorf("escalationSeverity(%q) = %q, want %q", tt.signalType, got, tt.expected)
			}
		})
	}
}

func TestTicketSeverity(t *testing.T) {
	tests := []struct {
		priority string
		expected string
	}{
		{"urgent", "critical"},
		{"high", "high"},
		{"normal", "elevated"},
		{"", "elevated"},
	}
	for _, tt := range tests {
		t.Run("priority_"+tt.priority, func(t *testing.T) {
			if got := ticketSeverity(tt.priority); got != tt.expected {
				t.Errorf("ticketSeverity(%q) = %q, want %q", tt.priority, got, tt.expected)
			}
		})
	}
}

func TestSeverityRank(t *testing.T) {
	if severityRank("critical") <= severityRank("high") ||
		severityRank("high") <= severityRank("elevated") {
		t.Error("severity ranks must order critical > high > elevated")
	}
	if severityRank("nonsense") >= severityRank("elevated") {
		t.Error("unknown severity must rank below elevated")
	}
}
