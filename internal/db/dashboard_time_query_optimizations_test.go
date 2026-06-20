package db

import (
	"strings"
	"testing"
)

func TestDashboardTimeQueries_FilterCustomerInteractionsEarly(t *testing.T) {
	t.Parallel()

	queries := map[string]string{
		"getAtRiskTimeFiltered":                         getAtRiskTimeFiltered,
		"getAtRiskTimeFilteredWithCompanies":            getAtRiskTimeFilteredWithCompanies,
		"getMismatchesTimeFiltered":                     getMismatchesTimeFiltered,
		"getMismatchesTimeFilteredWithCompanies":        getMismatchesTimeFilteredWithCompanies,
		"getSentimentRenewalsTimeFiltered":              getSentimentRenewalsTimeFiltered,
		"getSentimentRenewalsTimeFilteredWithCompanies": getSentimentRenewalsTimeFilteredWithCompanies,
	}

	for name, query := range queries {
		if !strings.Contains(query, "JOIN companies cf ON cf.id = ic.company_id") {
			t.Fatalf("expected %s to join companies inside interaction_sentiments", name)
		}
		if !strings.Contains(query, "LOWER(TRIM(COALESCE(cf.raw->>'Type', ''))) = 'customer'") {
			t.Fatalf("expected %s to filter customer companies inside interaction_sentiments", name)
		}
		if !strings.Contains(query, "ic.occurred_at") {
			t.Fatalf("expected %s to use interaction_chunks.occurred_at", name)
		}
		if strings.Contains(query, "JOIN interactions i ON ic.interaction_id = i.id") {
			t.Fatalf("expected %s to avoid joining interactions for dashboard-time sentiment paths", name)
		}
	}
}
