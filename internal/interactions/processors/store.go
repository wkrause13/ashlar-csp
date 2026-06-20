package processors

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/db"
)

var errNilDB = errors.New("nil db store")

// BackfillStore is the minimal read surface needed by the interaction backfill processors.
// Keeping this small avoids forcing tests to mock the entire sqlc-generated db.Querier.
type BackfillStore interface {
	CountActivityLogsForBackfill(ctx context.Context, arg db.CountActivityLogsForBackfillParams) (int64, error)
	ListActivityLogsForBackfill(ctx context.Context, arg db.ListActivityLogsForBackfillParams) ([]db.ListActivityLogsForBackfillRow, error)
	GetActivityLogTranscript(ctx context.Context, activityLogID pgtype.UUID) (db.ActivityLogTranscript, error)

	CountCalendarEventsForBackfill(ctx context.Context, arg db.CountCalendarEventsForBackfillParams) (int64, error)
	ListCalendarEventsForBackfill(ctx context.Context, arg db.ListCalendarEventsForBackfillParams) ([]db.ListCalendarEventsForBackfillRow, error)

	CountGmailEmailsForBackfill(ctx context.Context, arg db.CountGmailEmailsForBackfillParams) (int64, error)
	ListGmailEmailsForBackfill(ctx context.Context, arg db.ListGmailEmailsForBackfillParams) ([]db.ListGmailEmailsForBackfillRow, error)

	CountGongCallsForBackfill(ctx context.Context, arg db.CountGongCallsForBackfillParams) (int64, error)
	ListGongCallsForBackfill(ctx context.Context, arg db.ListGongCallsForBackfillParams) ([]db.ListGongCallsForBackfillRow, error)

	CountZendeskCommentsForBackfill(ctx context.Context, arg db.CountZendeskCommentsForBackfillParams) (int64, error)
	ListZendeskCommentsForBackfill(ctx context.Context, arg db.ListZendeskCommentsForBackfillParams) ([]db.ListZendeskCommentsForBackfillRow, error)
}

// InteractionWriter is the minimal write surface needed by SaveInteractionWithChunks.
// Keeping it separate from transaction/savepoint mechanics makes it easy to unit test chunk/job creation.
type InteractionWriter interface {
	UpsertInteraction(ctx context.Context, arg db.UpsertInteractionParams) (db.Interaction, error)
	UpsertInteractionChunk(ctx context.Context, arg db.UpsertInteractionChunkParams) (db.UpsertInteractionChunkRow, error)
	CreateChunkJob(ctx context.Context, arg db.CreateChunkJobParams) (db.InteractionChunkJob, error)
}

// InteractionTx is the minimal surface needed for batch processing with savepoints.
type InteractionTx interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	InteractionWriter
}

type TxRunner interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context, tx InteractionTx) error) error
}

type Store interface {
	BackfillStore
	TxRunner
}

// DBStore implements Store using a pgx pool + sqlc queries.
type DBStore struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func NewDBStore(pool *pgxpool.Pool) *DBStore {
	var q *db.Queries
	if pool != nil {
		q = db.New(pool)
	}
	return &DBStore{pool: pool, queries: q}
}

func (s *DBStore) ensureQueries() (*db.Queries, error) {
	if s.queries == nil {
		return nil, errNilDB
	}
	return s.queries, nil
}

func (s *DBStore) WithinTx(ctx context.Context, fn func(ctx context.Context, tx InteractionTx) error) error {
	if s.pool == nil {
		return errNilDB
	}

	pgxTx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}

	committed := false
	defer func() {
		if !committed {
			_ = pgxTx.Rollback(ctx)
		}
	}()

	tx := db.NewTransaction(pgxTx)
	if err := fn(ctx, tx); err != nil {
		return err
	}

	if err := pgxTx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	committed = true
	return nil
}

func (s *DBStore) CountActivityLogsForBackfill(ctx context.Context, arg db.CountActivityLogsForBackfillParams) (int64, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return 0, err
	}
	return q.CountActivityLogsForBackfill(ctx, arg)
}

func (s *DBStore) ListActivityLogsForBackfill(ctx context.Context, arg db.ListActivityLogsForBackfillParams) ([]db.ListActivityLogsForBackfillRow, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return nil, err
	}
	return q.ListActivityLogsForBackfill(ctx, arg)
}

func (s *DBStore) GetActivityLogTranscript(ctx context.Context, activityLogID pgtype.UUID) (db.ActivityLogTranscript, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return db.ActivityLogTranscript{}, err
	}
	return q.GetActivityLogTranscript(ctx, activityLogID)
}

func (s *DBStore) CountCalendarEventsForBackfill(ctx context.Context, arg db.CountCalendarEventsForBackfillParams) (int64, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return 0, err
	}
	return q.CountCalendarEventsForBackfill(ctx, arg)
}

func (s *DBStore) ListCalendarEventsForBackfill(ctx context.Context, arg db.ListCalendarEventsForBackfillParams) ([]db.ListCalendarEventsForBackfillRow, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return nil, err
	}
	return q.ListCalendarEventsForBackfill(ctx, arg)
}

func (s *DBStore) CountGmailEmailsForBackfill(ctx context.Context, arg db.CountGmailEmailsForBackfillParams) (int64, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return 0, err
	}
	return q.CountGmailEmailsForBackfill(ctx, arg)
}

func (s *DBStore) ListGmailEmailsForBackfill(ctx context.Context, arg db.ListGmailEmailsForBackfillParams) ([]db.ListGmailEmailsForBackfillRow, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return nil, err
	}
	return q.ListGmailEmailsForBackfill(ctx, arg)
}

func (s *DBStore) CountGongCallsForBackfill(ctx context.Context, arg db.CountGongCallsForBackfillParams) (int64, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return 0, err
	}
	return q.CountGongCallsForBackfill(ctx, arg)
}

func (s *DBStore) ListGongCallsForBackfill(ctx context.Context, arg db.ListGongCallsForBackfillParams) ([]db.ListGongCallsForBackfillRow, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return nil, err
	}
	return q.ListGongCallsForBackfill(ctx, arg)
}

func (s *DBStore) CountZendeskCommentsForBackfill(ctx context.Context, arg db.CountZendeskCommentsForBackfillParams) (int64, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return 0, err
	}
	return q.CountZendeskCommentsForBackfill(ctx, arg)
}

func (s *DBStore) ListZendeskCommentsForBackfill(ctx context.Context, arg db.ListZendeskCommentsForBackfillParams) ([]db.ListZendeskCommentsForBackfillRow, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return nil, err
	}
	return q.ListZendeskCommentsForBackfill(ctx, arg)
}
