package salesforce

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/db"
)

// IndexerService manages database indexes for custom fields
type IndexerService struct {
	pool    *pgxpool.Pool
	queries db.Querier
	logger  *slog.Logger
}

var objectToTable = map[string]string{
	"Account":             "companies",
	"Contact":             "end_users",
	"Opportunity":         "opportunities",
	"Asset":               "assets",
	"OpportunityLineItem": "opportunity_line_items",
}

func NewIndexerService(pool *pgxpool.Pool, queries db.Querier, logger *slog.Logger) *IndexerService {
	return &IndexerService{
		pool:    pool,
		queries: queries,
		logger:  logger.With("service", "indexer"),
	}
}

// Start starts the indexing worker
func (s *IndexerService) Start(ctx context.Context, interval time.Duration) {
	s.logger.Info("starting indexer service", "interval", interval)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.ProcessPendingIndexes(ctx); err != nil {
				s.logger.Error("failed to process pending indexes", "error", err)
			}
		}
	}
}

// ProcessPendingIndexes finds and processes mappings that need index actions
func (s *IndexerService) ProcessPendingIndexes(ctx context.Context) error {
	mappings, err := s.queries.GetMappingsPendingIndexAction(ctx)
	if err != nil {
		return fmt.Errorf("getting pending mappings: %w", err)
	}

	if len(mappings) == 0 {
		return nil
	}

	s.logger.Info("found pending index actions", "count", len(mappings))

	for _, m := range mappings {
		if m.IsSearchable && (m.IndexStatus == "pending" || m.IndexStatus == "error") {
			if err := s.createIndex(ctx, m); err != nil {
				s.logger.Error("failed to create index", "mapping_id", m.ID, "field", m.LocalFieldName, "error", err)
			}
		} else if !m.IsSearchable && m.IndexStatus == "ready" {
			if err := s.dropIndex(ctx, m); err != nil {
				s.logger.Error("failed to drop index", "mapping_id", m.ID, "field", m.LocalFieldName, "error", err)
			}
		}
	}

	return nil
}

func (s *IndexerService) createIndex(ctx context.Context, m db.FieldMapping) error {
	table, ok := objectToTable[m.ObjectName]
	if !ok {
		return fmt.Errorf("unsupported object: %s", m.ObjectName)
	}

	indexName := fmt.Sprintf("idx_fm_%s", m.ID.String()[:8]) // Short ID for index name
	if m.IndexName.Valid && m.IndexName.String != "" {
		indexName = m.IndexName.String
	}

	s.logger.Info("creating index", "table", table, "field", m.LocalFieldName, "index", indexName)

	// Update status to creating
	_, _ = s.queries.UpdateIndexStatus(ctx, db.UpdateIndexStatusParams{
		ID:          m.ID,
		IndexStatus: db.IndexStatusCreating,
		IndexName:   pgtype.Text{String: indexName, Valid: true},
	})

	// CREATE INDEX CONCURRENTLY cannot run in a transaction
	// We use the pool to execute it directly
	// For JSONB we use a B-tree index on the expression (custom_fields->>'field')
	sql := fmt.Sprintf("CREATE INDEX CONCURRENTLY IF NOT EXISTS %s ON %s ((custom_fields->>'%s'))",
		indexName, table, m.LocalFieldName)

	_, err := s.pool.Exec(ctx, sql)
	if err != nil {
		errMsg := err.Error()
		_, _ = s.queries.UpdateIndexStatus(ctx, db.UpdateIndexStatusParams{
			ID:             m.ID,
			IndexStatus:    db.IndexStatusError,
			LastIndexError: pgtype.Text{String: errMsg, Valid: true},
		})
		return err
	}

	// Update status to ready
	_, err = s.queries.UpdateIndexStatus(ctx, db.UpdateIndexStatusParams{
		ID:          m.ID,
		IndexStatus: db.IndexStatusReady,
		IndexName:   pgtype.Text{String: indexName, Valid: true},
	})

	return err
}

func (s *IndexerService) dropIndex(ctx context.Context, m db.FieldMapping) error {
	if !m.IndexName.Valid || m.IndexName.String == "" {
		// Nothing to drop, just update status
		_, err := s.queries.UpdateIndexStatus(ctx, db.UpdateIndexStatusParams{
			ID:          m.ID,
			IndexStatus: db.IndexStatusPending,
		})
		return err
	}

	indexName := m.IndexName.String
	s.logger.Info("dropping index", "index", indexName)

	// Update status to dropping
	_, _ = s.queries.UpdateIndexStatus(ctx, db.UpdateIndexStatusParams{
		ID:          m.ID,
		IndexStatus: db.IndexStatusDropping,
	})

	sql := fmt.Sprintf("DROP INDEX CONCURRENTLY IF EXISTS %s", indexName)
	_, err := s.pool.Exec(ctx, sql)
	if err != nil {
		errMsg := err.Error()
		_, _ = s.queries.UpdateIndexStatus(ctx, db.UpdateIndexStatusParams{
			ID:             m.ID,
			IndexStatus:    db.IndexStatusError,
			LastIndexError: pgtype.Text{String: errMsg, Valid: true},
		})
		return err
	}

	// Update status back to pending (not ready anymore)
	_, err = s.queries.UpdateIndexStatus(ctx, db.UpdateIndexStatusParams{
		ID:          m.ID,
		IndexStatus: db.IndexStatusPending,
		IndexName:   pgtype.Text{Valid: false},
	})

	return err
}
