package db

import (
	"strings"
	"testing"
)

func TestRenewalsQueries_FilterCustomerAccountsOnly(t *testing.T) {
	t.Parallel()

	expectedClause := "LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'"
	queries := map[string]string{
		"listRenewals":             listRenewals,
		"listRenewalsFiltered":     listRenewalsFiltered,
		"countRenewals":            countRenewals,
		"countRenewalsFiltered":    countRenewalsFiltered,
		"getRenewalsFilterOptions": getRenewalsFilterOptions,
	}

	for name, query := range queries {
		if !strings.Contains(query, expectedClause) {
			t.Fatalf("expected %s query to filter to customer accounts only", name)
		}
	}
}

func TestRenewalsQueries_IncludePastDueRenewals(t *testing.T) {
	t.Parallel()

	if strings.Contains(countRenewals, "AND o.term_end_date >= CURRENT_DATE") {
		t.Fatal("expected CountRenewals query to include past-due renewals")
	}
	if strings.Contains(countRenewalsFiltered, "AND o.term_end_date >= CURRENT_DATE") {
		t.Fatal("expected CountRenewalsFiltered query to include past-due renewals")
	}

	selectionOrderClause := "CASE WHEN term_end_date >= CURRENT_DATE THEN 0 ELSE 1 END"
	if !strings.Contains(listRenewals, selectionOrderClause) {
		t.Fatal("expected ListRenewals query to prioritize upcoming renewals but include past-due")
	}
	if !strings.Contains(listRenewalsFiltered, selectionOrderClause) {
		t.Fatal("expected ListRenewalsFiltered query to prioritize upcoming renewals but include past-due")
	}
}

func TestRenewalsQueries_RequireNonNullTermEndDate(t *testing.T) {
	t.Parallel()

	queries := map[string]string{
		"listRenewals":             listRenewals,
		"listRenewalsFiltered":     listRenewalsFiltered,
		"countRenewals":            countRenewals,
		"countRenewalsFiltered":    countRenewalsFiltered,
		"getRenewalsFilterOptions": getRenewalsFilterOptions,
	}

	for name, query := range queries {
		if !strings.Contains(query, "term_end_date IS NOT NULL") {
			t.Fatalf("expected %s query to require non-null term_end_date", name)
		}
	}
}
