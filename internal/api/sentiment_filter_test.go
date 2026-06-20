package api

import (
	"testing"
)

func TestHasSentimentRiskFilter(t *testing.T) {
	tests := []struct {
		name     string
		filters  *FilterGroup
		expected bool
	}{
		{
			name:     "nil filters",
			filters:  nil,
			expected: false,
		},
		{
			name: "no sentiment filter",
			filters: &FilterGroup{
				Conditions: []interface{}{
					map[string]interface{}{"field": "name", "operator": "eq", "value": "Test"},
				},
			},
			expected: false,
		},
		{
			name: "direct sentiment filter",
			filters: &FilterGroup{
				Conditions: []interface{}{
					map[string]interface{}{"field": "sentiment_risk", "operator": "eq", "value": "critical"},
				},
			},
			expected: true,
		},
		{
			name: "nested sentiment filter",
			filters: &FilterGroup{
				Conditions: []interface{}{
					map[string]interface{}{
						"logic": "AND",
						"conditions": []interface{}{
							map[string]interface{}{"field": "sentiment_risk", "operator": "eq", "value": "critical"},
						},
					},
				},
			},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasSentimentRiskFilter(tt.filters); got != tt.expected {
				t.Errorf("hasSentimentRiskFilter() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestExtractSentimentRiskParams(t *testing.T) {
	tests := []struct {
		name             string
		filters          *FilterGroup
		expectedCategory string
		expectedDays     int32
	}{
		{
			name:             "nil filters",
			filters:          nil,
			expectedCategory: "",
			expectedDays:     90,
		},
		{
			name: "basic filter",
			filters: &FilterGroup{
				Conditions: []interface{}{
					map[string]interface{}{
						"field":     "sentiment_risk",
						"operator":  "eq",
						"value":     "critical",
						"timeRange": 30,
					},
				},
			},
			expectedCategory: "critical",
			expectedDays:     30,
		},
		{
			name: "default days",
			filters: &FilterGroup{
				Conditions: []interface{}{
					map[string]interface{}{
						"field":    "sentiment_risk",
						"operator": "eq",
						"value":    "at_risk",
					},
				},
			},
			expectedCategory: "at_risk",
			expectedDays:     90,
		},
		{
			name: "nested filter",
			filters: &FilterGroup{
				Conditions: []interface{}{
					map[string]interface{}{
						"logic": "AND",
						"conditions": []interface{}{
							map[string]interface{}{
								"field":     "sentiment_risk",
								"operator":  "eq",
								"value":     "healthy",
								"timeRange": 180,
							},
						},
					},
				},
			},
			expectedCategory: "healthy",
			expectedDays:     180,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cat, days := extractSentimentRiskParams(tt.filters)
			if cat != tt.expectedCategory {
				t.Errorf("extractSentimentRiskParams() category = %v, want %v", cat, tt.expectedCategory)
			}
			if days != tt.expectedDays {
				t.Errorf("extractSentimentRiskParams() days = %v, want %v", days, tt.expectedDays)
			}
		})
	}
}
