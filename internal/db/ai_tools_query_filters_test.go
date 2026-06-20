package db

import (
	"strings"
	"testing"
)

func TestSearchPortfolioInteractions_RestrictsToActiveSalesforceCustomers(t *testing.T) {
	t.Parallel()

	if !strings.Contains(searchPortfolioInteractions, "c.source = 'salesforce'") {
		t.Fatal("expected SearchPortfolioInteractions query to restrict to salesforce source")
	}
	if !strings.Contains(searchPortfolioInteractions, "COALESCE(c.sf_is_deleted, false) = false") {
		t.Fatal("expected SearchPortfolioInteractions query to exclude sf_is_deleted accounts")
	}
}

func TestSearchPortfolioInteractionsWithScope_RestrictsToActiveSalesforceCustomers(t *testing.T) {
	t.Parallel()

	if !strings.Contains(searchPortfolioInteractionsWithScope, "c.source = 'salesforce'") {
		t.Fatal("expected SearchPortfolioInteractionsWithScope query to restrict to salesforce source")
	}
	if !strings.Contains(searchPortfolioInteractionsWithScope, "COALESCE(c.sf_is_deleted, false) = false") {
		t.Fatal("expected SearchPortfolioInteractionsWithScope query to exclude sf_is_deleted accounts")
	}
}
