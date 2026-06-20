package api

import "testing"

// TestCustomerAccountTypeClause locks the predicate to the canonical form used
// by sentiment_reporting.sql, end_users.sql, etc. The expression index
// idx_companies_customer_type relies on this exact LOWER(TRIM(COALESCE(...)))
// shape, so a drift here would silently disable the index.
func TestCustomerAccountTypeClause(t *testing.T) {
	got := customerAccountTypeClause()
	want := "LOWER(TRIM(COALESCE(companies.raw->>'Type', ''))) = 'customer'"
	if got != want {
		t.Errorf("customerAccountTypeClause() = %q, want %q", got, want)
	}
}
