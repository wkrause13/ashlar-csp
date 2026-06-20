package ai

import (
	"strings"
	"testing"
)

func TestGetChurnRiskInstructions(t *testing.T) {
	tests := []struct {
		name         string
		cfg          ChurnRiskConfig
		wantEmpty    bool
		wantContains []string
	}{
		{
			name: "disabled returns empty",
			cfg: ChurnRiskConfig{
				Enabled: false,
			},
			wantEmpty: true,
		},
		{
			name: "enabled with defaults",
			cfg: ChurnRiskConfig{
				Enabled: true,
			},
			wantContains: []string{
				"CHURN RISK DETECTION",
				"competitor_preference",
				"formal_evaluation",
				"transition_planning",
				"short_renewal",
				"pricing_complaint",
			},
		},
		{
			name: "custom competitors",
			cfg: ChurnRiskConfig{
				Enabled:      true,
				Competitors:  []string{"Kong", "AWS API Gateway"},
				SoloProducts: []string{"Gloo Gateway"},
			},
			wantContains: []string{
				"Kong, AWS API Gateway",
				"Gloo Gateway",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getChurnRiskInstructions(tt.cfg)

			if tt.wantEmpty && result != "" {
				t.Errorf("expected empty string, got %q", result)
			}

			for _, want := range tt.wantContains {
				if !strings.Contains(result, want) {
					t.Errorf("expected result to contain %q, got %q", want, result)
				}
			}
		})
	}
}
