package db

import (
	"strings"
	"testing"
)

func TestListGoalLinkedActivitiesByCompanySQL_PreviewCoalesceHasEmptyStringFallback(t *testing.T) {
	// The Preview column is scanned into a non-nullable Go string. The COALESCE
	// over source-content fields (activity_logs.content, gong_calls.brief,
	// calendar_events.description, zendesk_tickets.description,
	// gmail_emails.snippet) must terminate in an empty-string literal so the
	// column can never be NULL — otherwise pgx fails to scan NULL into *string
	// and the entire endpoint returns 500 as soon as a row has no preview text.
	const previewFragment = "NULLIF(gh.notes, ''),\n        ''\n    ) AS text) AS preview"
	if !strings.Contains(listGoalLinkedActivitiesByCompany, previewFragment) {
		t.Fatalf("listGoalLinkedActivitiesByCompany preview COALESCE must terminate in an empty-string fallback; got:\n%s", listGoalLinkedActivitiesByCompany)
	}
}
