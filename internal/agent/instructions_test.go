package agent

import (
	"strings"
	"testing"
	"time"
)

// TestInsightsPromptNoInvestigation verifies investigation mode is NOT in the insights system prompt
// (investigation tools have been moved to the account chat handler)
func TestInsightsPromptNoInvestigation(t *testing.T) {
	testDate := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	result := BuildInsightsInstruction(testDate, nil)

	investigationTerms := []string{
		"Investigation Mode",
		"reproduce_issue",
		"list_playbooks",
		"get_results",
		"query_environment",
		"manage_environment",
		"Kind Reproduction",
	}

	for _, term := range investigationTerms {
		if strings.Contains(result, term) {
			t.Errorf("insights prompt should not contain %q (investigation moved to account chat handler)", term)
		}
	}
}
