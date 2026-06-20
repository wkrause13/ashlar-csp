package db

import (
	"os"
	"strings"
	"testing"
)

func TestGoogleCalendarCancellationQueriesRetireRecurringSeries(t *testing.T) {
	sql := readCalendarEventsQuerySQL(t)

	if !strings.Contains(sql, "WHERE event_id = $1") {
		t.Fatalf("MarkCalendarEventCancelled must cancel a concrete event tombstone")
	}
	if !strings.Contains(sql, "OR (recurring_event_id = $1 AND start_time >= NOW())") {
		t.Fatalf("MarkCalendarEventCancelled must cancel future instances when Google sends a recurring parent tombstone")
	}
	if !strings.Contains(sql, "-- name: MarkCalendarEventCancelledReturningIDs :many") {
		t.Fatalf("calendar sync needs a returning cancellation query so derived interactions can be retired")
	}
	if !strings.Contains(sql, "WHERE integration_id = @integration_id") {
		t.Fatalf("returning cancellation query must be scoped to the syncing Google integration")
	}
	if !strings.Contains(sql, "RETURNING id") {
		t.Fatalf("calendar cancellation must return affected event IDs so derived interactions can be retired")
	}
}

func TestGoogleCalendarQueriesSupportMissingWindowReconciliation(t *testing.T) {
	sql := readCalendarEventsQuerySQL(t)

	for _, fragment := range []string{
		"-- name: MarkMissingCalendarEventsCancelled :many",
		"event_id = ANY(@active_event_ids::text[])",
		"-- name: DeleteInteractionsForCalendarEvents :exec",
		"DELETE FROM interactions",
		"source_type = 'calendar_event'",
		"-- name: DeleteInteractionJobsForCalendarEvents :exec",
	} {
		if !strings.Contains(sql, fragment) {
			t.Fatalf("google calendar event queries missing reconciliation fragment %q", fragment)
		}
	}
}

func readCalendarEventsQuerySQL(t *testing.T) string {
	t.Helper()

	content, err := os.ReadFile("../../db/queries/google_calendar_events.sql")
	if err != nil {
		t.Fatalf("read google calendar query file: %v", err)
	}
	return string(content)
}
