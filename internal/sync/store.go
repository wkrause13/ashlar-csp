package sync

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/db"
)

var errNilStore = errors.New("nil sync store")

// SyncReader is the minimal read surface used by the sync engine.
type SyncReader interface {
	GetSyncCursor(ctx context.Context, objectName string) (db.SyncCursor, error)
	GetReceiveFields(ctx context.Context, objectName string) ([]db.FieldMapping, error)
	GetSendFields(ctx context.Context, objectName string) ([]db.FieldMapping, error)
	GetCompaniesWithLocalChanges(ctx context.Context) ([]db.Company, error)
	ClearLocalLastModified(ctx context.Context, id pgtype.UUID) error
	GetCompanyBySourceID(ctx context.Context, arg db.GetCompanyBySourceIDParams) (db.Company, error)
	GetOpportunityBySourceID(ctx context.Context, arg db.GetOpportunityBySourceIDParams) (db.Opportunity, error)
	GetLatestMappingUpdateForObject(ctx context.Context, objectName string) (pgtype.Timestamptz, error)
	HasPendingLocalChanges(ctx context.Context, objectName string) (bool, error)
}

// SyncTx is the minimal transaction-bound write surface used by syncers.
type SyncTx interface {
	UpsertSyncCursor(ctx context.Context, arg db.UpsertSyncCursorParams) (db.SyncCursor, error)
	UpsertCompany(ctx context.Context, arg db.UpsertCompanyParams) (db.Company, error)
	UpsertEndUser(ctx context.Context, arg db.UpsertEndUserParams) (db.EndUser, error)
	UpsertOpportunity(ctx context.Context, arg db.UpsertOpportunityParams) (db.Opportunity, error)
	UpsertOpportunityLineItem(ctx context.Context, arg db.UpsertOpportunityLineItemParams) (db.OpportunityLineItem, error)
	UpsertAsset(ctx context.Context, arg db.UpsertAssetParams) (db.Asset, error)
	UpsertUserFromSalesforce(ctx context.Context, arg db.UpsertUserFromSalesforceParams) (db.User, error)
	GetUserByEmail(ctx context.Context, lower string) (db.User, error)
}

// TxRunner executes a function within a transaction.
type TxRunner interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context, tx SyncTx) error) error
}

type Store interface {
	SyncReader
	TxRunner
	GetQuerier() db.Querier
}

// DBStore implements Store using a pgx pool + sqlc queries.
type DBStore struct {
	pool    *pgxpool.Pool
	queries db.Querier
}

func NewDBStore(pool *pgxpool.Pool) *DBStore {
	var queries db.Querier
	if pool != nil {
		queries = db.New(pool)
	}
	return &DBStore{
		pool:    pool,
		queries: queries,
	}
}

func NewDBStoreWithQueries(pool *pgxpool.Pool, queries db.Querier) *DBStore {
	return &DBStore{
		pool:    pool,
		queries: queries,
	}
}

func (s *DBStore) ensureQueries() (db.Querier, error) {
	if s.queries == nil {
		return nil, errNilStore
	}
	return s.queries, nil
}

func (s *DBStore) WithinTx(ctx context.Context, fn func(ctx context.Context, tx SyncTx) error) error {
	if s.pool == nil {
		return errNilStore
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}

	qtx := db.New(tx)
	if err := fn(ctx, qtx); err != nil {
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			return fmt.Errorf("rollback: %v (original error: %w)", rbErr, err)
		}
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	return nil
}

func (s *DBStore) GetSyncCursor(ctx context.Context, objectName string) (db.SyncCursor, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return db.SyncCursor{}, err
	}
	return q.GetSyncCursor(ctx, objectName)
}

func (s *DBStore) GetReceiveFields(ctx context.Context, objectName string) ([]db.FieldMapping, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return nil, err
	}
	return q.GetReceiveFields(ctx, objectName)
}

func (s *DBStore) GetSendFields(ctx context.Context, objectName string) ([]db.FieldMapping, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return nil, err
	}
	return q.GetSendFields(ctx, objectName)
}

func (s *DBStore) GetCompaniesWithLocalChanges(ctx context.Context) ([]db.Company, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return nil, err
	}
	return q.GetCompaniesWithLocalChanges(ctx)
}

func (s *DBStore) ClearLocalLastModified(ctx context.Context, id pgtype.UUID) error {
	q, err := s.ensureQueries()
	if err != nil {
		return err
	}
	return q.ClearLocalLastModified(ctx, id)
}

func (s *DBStore) GetCompanyBySourceID(ctx context.Context, arg db.GetCompanyBySourceIDParams) (db.Company, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return db.Company{}, err
	}
	return q.GetCompanyBySourceID(ctx, arg)
}

func (s *DBStore) GetOpportunityBySourceID(ctx context.Context, arg db.GetOpportunityBySourceIDParams) (db.Opportunity, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return db.Opportunity{}, err
	}
	return q.GetOpportunityBySourceID(ctx, arg)
}

func (s *DBStore) GetLatestMappingUpdateForObject(ctx context.Context, objectName string) (pgtype.Timestamptz, error) {
	q, err := s.ensureQueries()
	if err != nil {
		return pgtype.Timestamptz{}, err
	}
	return q.GetLatestMappingUpdateForObject(ctx, objectName)
}

func (s *DBStore) HasPendingLocalChanges(ctx context.Context, objectName string) (bool, error) {
	// Currently only Account/companies support bidirectional sync with local changes
	if objectName != "Account" {
		return false, nil
	}

	q, err := s.ensureQueries()
	if err != nil {
		return false, err
	}

	companies, err := q.GetCompaniesWithLocalChanges(ctx)
	if err != nil {
		return false, err
	}

	return len(companies) > 0, nil
}

func (s *DBStore) GetQuerier() db.Querier {
	return s.queries
}
