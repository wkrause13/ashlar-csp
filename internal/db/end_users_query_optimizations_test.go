package db

import (
	"strings"
	"testing"
)

func TestListEndUsersByCompanyWithActivityCounts_ScopesActivityLookupsToCompanyContacts(t *testing.T) {
	t.Parallel()

	query := listEndUsersByCompanyWithActivityCounts

	expectedClauses := []string{
		"WITH company_contacts AS",
		"FROM company_contacts e",
		"LEFT JOIN LATERAL (",
		"FROM gong_call_participants gcp",
		"WHERE gcp.end_user_id = e.id",
		"FROM gmail_email_participants gep",
		"WHERE gep.end_user_id = e.id",
		"FROM calendar_event_attendees cea",
		"WHERE cea.end_user_id = e.id",
		"JOIN company_contacts cc ON LOWER(cc.email) = LOWER(z.author_email)",
	}

	for _, clause := range expectedClauses {
		if !strings.Contains(query, clause) {
			t.Fatalf("expected contacts activity query to contain %q", clause)
		}
	}

	unexpectedClauses := []string{
		"FROM end_users e\nLEFT JOIN (\n    SELECT end_user_id, COUNT(*) AS call_count",
		"FROM calendar_event_attendees\n    WHERE end_user_id IS NOT NULL\n    GROUP BY end_user_id",
		"FROM zendesk_ticket_comments c\n    WHERE c.author_email IS NOT NULL\n    GROUP BY LOWER(c.author_email)",
	}

	for _, clause := range unexpectedClauses {
		if strings.Contains(query, clause) {
			t.Fatalf("expected contacts activity query to avoid global aggregate %q", clause)
		}
	}
}
