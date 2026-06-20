package zendesk

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/solo-io/customer360/internal/db"
)

// backfillFakeQueries embeds db.Querier so test code can satisfy the full
// interface while only implementing UpdateZendeskTicketMigrationFlag. Any
// unimplemented method panics (nil dispatch), which surfaces design drift
// loudly during tests.
type backfillFakeQueries struct {
	db.Querier

	updates   []db.UpdateZendeskTicketMigrationFlagParams
	updateErr error
}

func (f *backfillFakeQueries) UpdateZendeskTicketMigrationFlag(_ context.Context, arg db.UpdateZendeskTicketMigrationFlagParams) error {
	f.updates = append(f.updates, arg)
	if f.updateErr != nil {
		return f.updateErr
	}
	return nil
}

// backfillFakeClient is a ZendeskClient stub where only SearchTickets matters.
type backfillFakeClient struct {
	mockDownloadClient
	searchResults []Ticket
	searchErr     error
	gotQuery      string
}

func (c *backfillFakeClient) SearchTickets(_ context.Context, query string) ([]Ticket, error) {
	c.gotQuery = query
	if c.searchErr != nil {
		return nil, c.searchErr
	}
	return c.searchResults, nil
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestBackfillTicketMigrationFlag_SetsTrueForEverySearchMatch(t *testing.T) {
	queries := &backfillFakeQueries{}
	client := &backfillFakeClient{
		searchResults: []Ticket{
			{ID: 111},
			{ID: 222},
			{ID: 333},
		},
	}

	syncer := &Syncer{client: client, queries: queries, logger: quietLogger()}

	result, err := syncer.BackfillTicketMigrationFlag(context.Background(), 0)
	if err != nil {
		t.Fatalf("BackfillTicketMigrationFlag returned error: %v", err)
	}

	if result.TicketsProcessed != 3 {
		t.Errorf("TicketsProcessed = %d, want 3", result.TicketsProcessed)
	}
	if result.TicketsSaved != 3 {
		t.Errorf("TicketsSaved = %d, want 3", result.TicketsSaved)
	}
	if result.Errors != 0 {
		t.Errorf("Errors = %d, want 0", result.Errors)
	}

	if len(queries.updates) != 3 {
		t.Fatalf("update calls = %d, want 3", len(queries.updates))
	}
	for _, u := range queries.updates {
		if !u.IsMigrationRelated.Valid || !u.IsMigrationRelated.Bool {
			t.Errorf("ticket %s IsMigrationRelated = %+v, want {Bool:true Valid:true}",
				u.TicketID, u.IsMigrationRelated)
		}
	}

	gotIDs := map[string]bool{}
	for _, u := range queries.updates {
		gotIDs[u.TicketID] = true
	}
	for _, want := range []string{"111", "222", "333"} {
		if !gotIDs[want] {
			t.Errorf("expected update for ticket %s, not found", want)
		}
	}
}

func TestBackfillTicketMigrationFlag_QueryFiltersByCustomFieldTrue(t *testing.T) {
	client := &backfillFakeClient{}
	syncer := &Syncer{client: client, queries: &backfillFakeQueries{}, logger: quietLogger()}

	if _, err := syncer.BackfillTicketMigrationFlag(context.Background(), 0); err != nil {
		t.Fatalf("err: %v", err)
	}

	wantSubstrings := []string{"type:ticket", "custom_field_49219970297108:true"}
	for _, want := range wantSubstrings {
		if !contains(client.gotQuery, want) {
			t.Errorf("search query = %q, missing %q", client.gotQuery, want)
		}
	}
}

func TestBackfillTicketMigrationFlag_NoMatchesIsNoOp(t *testing.T) {
	queries := &backfillFakeQueries{}
	client := &backfillFakeClient{searchResults: nil}

	syncer := &Syncer{client: client, queries: queries, logger: quietLogger()}

	result, err := syncer.BackfillTicketMigrationFlag(context.Background(), 0)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if result.TicketsProcessed != 0 || result.TicketsSaved != 0 || result.Errors != 0 {
		t.Errorf("expected zero counts on empty match, got %+v", result)
	}
	if len(queries.updates) != 0 {
		t.Errorf("expected zero updates, got %d", len(queries.updates))
	}
}

func TestBackfillTicketMigrationFlag_SearchErrorReturnsError(t *testing.T) {
	client := &backfillFakeClient{searchErr: fmt.Errorf("zendesk 500")}
	syncer := &Syncer{client: client, queries: &backfillFakeQueries{}, logger: quietLogger()}

	_, err := syncer.BackfillTicketMigrationFlag(context.Background(), 0)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestBackfillTicketMigrationFlag_UpdateErrorCountsAsError(t *testing.T) {
	queries := &backfillFakeQueries{updateErr: fmt.Errorf("pg down")}
	client := &backfillFakeClient{searchResults: []Ticket{{ID: 1}, {ID: 2}}}

	syncer := &Syncer{client: client, queries: queries, logger: quietLogger()}

	result, err := syncer.BackfillTicketMigrationFlag(context.Background(), 0)
	if err != nil {
		t.Fatalf("err: %v (expected per-row errors, not a top-level error)", err)
	}
	if result.TicketsProcessed != 2 {
		t.Errorf("TicketsProcessed = %d, want 2", result.TicketsProcessed)
	}
	if result.Errors != 2 {
		t.Errorf("Errors = %d, want 2", result.Errors)
	}
	if result.TicketsSaved != 0 {
		t.Errorf("TicketsSaved = %d, want 0", result.TicketsSaved)
	}
}

func contains(s, sub string) bool {
	return strings.Contains(s, sub)
}
