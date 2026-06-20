package api

// churnSeverity maps a churn interaction to digest severity. The stored
// label takes precedence; fall back to score thresholds matching the
// churn widget's selector (0.8 critical, 0.6 high).
func churnSeverity(label string, score float32) string {
	switch label {
	case "critical", "high", "elevated":
		return label
	}
	switch {
	case score >= 0.8:
		return "critical"
	case score >= 0.6:
		return "high"
	default:
		return "elevated"
	}
}

func escalationSeverity(signalType string) string {
	switch signalType {
	case "churn_risk":
		return "critical"
	case "negative_sentiment", "renewal_at_risk":
		return "high"
	default:
		return "elevated"
	}
}

func ticketSeverity(priority string) string {
	switch priority {
	case "urgent":
		return "critical"
	case "high":
		return "high"
	default:
		return "elevated"
	}
}

func severityRank(severity string) int {
	switch severity {
	case "critical":
		return 3
	case "high":
		return 2
	case "elevated":
		return 1
	default:
		return 0
	}
}
