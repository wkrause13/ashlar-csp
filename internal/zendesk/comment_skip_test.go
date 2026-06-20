package zendesk

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// commentSkipFakeClient is a ZendeskClient stub focused on the comment-count
// probe path. Other methods inherit from mockDownloadClient (mostly nils).
type commentSkipFakeClient struct {
	mockDownloadClient

	countByTicket map[int64]int
	countErr      map[int64]error

	getCountCalls    int
	getCommentsCalls int
}

func (c *commentSkipFakeClient) GetTicketCommentCount(_ context.Context, ticketID int64) (int, error) {
	c.getCountCalls++
	if err, ok := c.countErr[ticketID]; ok {
		return 0, err
	}
	n, ok := c.countByTicket[ticketID]
	if !ok {
		return 0, fmt.Errorf("not staged: %d", ticketID)
	}
	return n, nil
}

func (c *commentSkipFakeClient) GetTicketComments(_ context.Context, _ int64) ([]Comment, error) {
	c.getCommentsCalls++
	return nil, nil
}

// commentSkipFakeQueries records CountCommentsByTicket responses and is
// otherwise nil-method (panics if anything else is called).
type commentSkipFakeQueries struct {
	db.Querier

	countByTicket map[string]int64
	countErr      error

	countCalls int
}

func (q *commentSkipFakeQueries) CountCommentsByTicket(_ context.Context, ticketID pgtype.UUID) (int64, error) {
	q.countCalls++
	if q.countErr != nil {
		return 0, q.countErr
	}
	key := formatUUIDBytes(ticketID.Bytes)
	return q.countByTicket[key], nil
}

func uuidFor(b byte) pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte{b}, Valid: true}
}

func TestCanSkipCommentFetch_TrueWhenCountsMatch(t *testing.T) {
	tID := uuidFor(1)
	queries := &commentSkipFakeQueries{
		countByTicket: map[string]int64{formatUUIDBytes(tID.Bytes): 5},
	}
	client := &commentSkipFakeClient{
		countByTicket: map[int64]int{12345: 5},
	}

	syncer := &Syncer{client: client, queries: queries, logger: quietLogger()}

	if !syncer.canSkipCommentFetch(context.Background(), 12345, tID) {
		t.Errorf("expected skip when DB=5 Zendesk=5")
	}
	if client.getCountCalls != 1 {
		t.Errorf("getCountCalls = %d, want 1", client.getCountCalls)
	}
	if client.getCommentsCalls != 0 {
		t.Errorf("getCommentsCalls = %d, want 0", client.getCommentsCalls)
	}
}

func TestCanSkipCommentFetch_FalseWhenCountsDiffer(t *testing.T) {
	tID := uuidFor(1)
	queries := &commentSkipFakeQueries{
		countByTicket: map[string]int64{formatUUIDBytes(tID.Bytes): 5},
	}
	client := &commentSkipFakeClient{
		countByTicket: map[int64]int{12345: 6},
	}

	syncer := &Syncer{client: client, queries: queries, logger: quietLogger()}

	if syncer.canSkipCommentFetch(context.Background(), 12345, tID) {
		t.Errorf("expected no skip when DB=5 Zendesk=6")
	}
}

func TestCanSkipCommentFetch_FalseOnZendeskError(t *testing.T) {
	tID := uuidFor(1)
	queries := &commentSkipFakeQueries{
		countByTicket: map[string]int64{formatUUIDBytes(tID.Bytes): 5},
	}
	client := &commentSkipFakeClient{
		countErr: map[int64]error{12345: fmt.Errorf("rate-limited")},
	}

	syncer := &Syncer{client: client, queries: queries, logger: quietLogger()}

	if syncer.canSkipCommentFetch(context.Background(), 12345, tID) {
		t.Errorf("expected no skip when Zendesk probe errors; must fall back to full fetch")
	}
}

func TestCanSkipCommentFetch_FalseOnDBError(t *testing.T) {
	queries := &commentSkipFakeQueries{
		countErr: fmt.Errorf("pg connection lost"),
	}
	client := &commentSkipFakeClient{}

	syncer := &Syncer{client: client, queries: queries, logger: quietLogger()}

	if syncer.canSkipCommentFetch(context.Background(), 12345, uuidFor(1)) {
		t.Errorf("expected no skip when DB count errors; must fall back to full fetch")
	}
	if client.getCountCalls != 0 {
		t.Errorf("expected no Zendesk probe call when DB fails first, got %d", client.getCountCalls)
	}
}

func TestCanSkipCommentFetch_FalseWhenTicketIDInvalid(t *testing.T) {
	queries := &commentSkipFakeQueries{}
	client := &commentSkipFakeClient{}

	syncer := &Syncer{client: client, queries: queries, logger: quietLogger()}

	if syncer.canSkipCommentFetch(context.Background(), 12345, pgtype.UUID{}) {
		t.Errorf("expected no skip when DB ticket id is invalid")
	}
}
