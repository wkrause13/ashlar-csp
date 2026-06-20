package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/pgutil"
	"github.com/solo-io/customer360/internal/salesforce"
)

// Engine orchestrates Salesforce to Postgres sync
type Engine struct {
	sfClient       salesforce.SalesforceClient
	store          Store
	logger         *slog.Logger
	lock           LockManager
	now            func() time.Time
	includeDeleted bool   // When true, use queryAll to include deleted records
	tenantID       string // Identifies which tenant's mappings to use

	mappings *salesforce.MappingService
	cache    *salesforce.MappingCache
}

// NewEngine creates a new sync engine
func NewEngine(sfClient salesforce.SalesforceClient, pool *pgxpool.Pool, logger *slog.Logger, tenantID string) *Engine {
	store := NewDBStore(pool)
	lock := NewSyncLock(pool, logger)
	return NewEngineWithStore(sfClient, store, lock, logger, tenantID)
}

// NewEngineWithQueries creates a new sync engine with custom queries (for testing)
func NewEngineWithQueries(sfClient salesforce.SalesforceClient, pool *pgxpool.Pool, queries db.Querier, logger *slog.Logger, tenantID string) *Engine {
	store := NewDBStoreWithQueries(pool, queries)
	lock := NewSyncLock(pool, logger)
	return NewEngineWithStore(sfClient, store, lock, logger, tenantID)
}

const DefaultTenantID = "solo-io"

// NewEngineWithStore creates a new sync engine with injected dependencies (for testing).
func NewEngineWithStore(sfClient salesforce.SalesforceClient, store Store, lock LockManager, logger *slog.Logger, tenantID string) *Engine {
	if lock == nil {
		lock = noopLock{}
	}
	if tenantID == "" {
		tenantID = DefaultTenantID
	}

	// Extract querier from store for the mapping service
	queries := store.GetQuerier()

	return &Engine{
		sfClient:       sfClient,
		store:          store,
		logger:         logger,
		lock:           lock,
		now:            time.Now,
		includeDeleted: true,
		tenantID:       tenantID,
		mappings:       salesforce.NewMappingService(queries),
		cache:          salesforce.NewMappingCache(queries),
	}
}

// SetClock overrides the clock used for timestamps (useful in tests).
func (e *Engine) SetClock(now func() time.Time) {
	if now != nil {
		e.now = now
	}
}

// SetIncludeDeleted configures whether to include deleted records in sync
func (e *Engine) SetIncludeDeleted(include bool) {
	e.includeDeleted = include
}

// SyncAll syncs all supported objects
// Note: Task sync is now handled via Asana integration, not Salesforce
// Note: User sync disabled - internal users managed separately
func (e *Engine) SyncAll(ctx context.Context) error {
	objects := []string{"Account", "Contact", "Opportunity", "OpportunityLineItem", "Asset"}

	for _, obj := range objects {
		if err := e.SyncObject(ctx, obj); err != nil {
			e.logger.Error("sync failed", "object", obj, "error", err)
			// Continue with other objects
		}
	}

	return nil
}

// SyncObject syncs a specific Salesforce object
// For bidirectional objects (Account), it pushes local changes first, then pulls remote changes
func (e *Engine) SyncObject(ctx context.Context, objectName string) error {
	e.logger.Info("starting sync", "object", objectName)

	// Acquire distributed lock to prevent concurrent syncs
	release, err := e.lock.AcquireLock(ctx, "sf_"+objectName)
	if err != nil {
		e.logger.Warn("could not acquire sync lock", "object", objectName, "error", err)
		return fmt.Errorf("acquiring sync lock: %w", err)
	}
	defer release()

	// For Account, push local changes before pulling remote changes
	// This ensures local edits are sent to Salesforce before we overwrite with remote data
	if objectName == "Account" {
		if err := e.pushAccounts(ctx); err != nil {
			// Log but don't fail - we still want to pull even if push fails
			// However, getCursor will check for pending changes and skip full re-sync if any remain
			e.logger.Error("failed to push local changes", "object", objectName, "error", err)
		}
	}

	// Get cursor (includes safety check for pending local changes before forcing full re-sync)
	cursor, err := e.getCursor(ctx, objectName)
	if err != nil {
		return fmt.Errorf("getting cursor: %w", err)
	}

	e.logger.Info("sync cursor", "object", objectName, "cursor", cursor.Format(time.RFC3339))

	// Build and execute query
	// Note: Task sync is now handled via Asana integration, not Salesforce
	var syncer objectSyncer
	switch objectName {
	case "User":
		syncer = &userSyncer{engine: e}
	case "Account":
		syncer = &accountSyncer{engine: e}
	case "Contact":
		syncer = &contactSyncer{engine: e}
	case "Opportunity":
		syncer = &opportunitySyncer{engine: e}
	case "Asset":
		syncer = &assetSyncer{engine: e}
	case "OpportunityLineItem":
		syncer = &opportunityLineItemSyncer{engine: e}
	default:
		return fmt.Errorf("unsupported object: %s", objectName)
	}

	// Execute sync with transaction support
	// Critical fix: cursor is only updated after ALL records are successfully processed
	var recordCount int64
	var maxLastModified *time.Time

	err = e.store.WithinTx(ctx, func(ctx context.Context, qtx SyncTx) error {
		var syncErr error
		recordCount, maxLastModified, syncErr = e.syncWithCursorTx(ctx, qtx, syncer, cursor)
		if syncErr != nil {
			return syncErr
		}

		// Update cursor INSIDE the transaction - only commits if all records succeeded
		if recordCount > 0 && maxLastModified != nil {
			if err := e.updateCursorTx(ctx, qtx, objectName, *maxLastModified, recordCount); err != nil {
				return fmt.Errorf("updating cursor: %w", err)
			}
		}

		return nil
	})

	if err != nil {
		return fmt.Errorf("syncing records: %w", err)
	}

	e.logger.Info("sync completed", "object", objectName, "records", recordCount)
	return nil
}

func (e *Engine) getCursor(ctx context.Context, objectName string) (time.Time, error) {
	epoch := time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)

	cursor, err := e.store.GetSyncCursor(ctx, objectName)
	if err != nil {
		// Return epoch if no cursor exists
		return epoch, nil
	}

	if !cursor.LastModifiedCursor.Valid {
		return epoch, nil
	}

	cursorTime := cursor.LastModifiedCursor.Time

	// Check if any field mappings were added/updated after the last sync
	// If so, we need to do a full re-sync to pick up the new fields
	latestMapping, err := e.store.GetLatestMappingUpdateForObject(ctx, objectName)
	if err != nil {
		e.logger.Warn("failed to check latest mapping update", "object", objectName, "error", err)
		// Continue with existing cursor on error
		return cursorTime, nil
	}

	if latestMapping.Valid && latestMapping.Time.After(cursorTime) {
		// SAFETY CHECK: Don't force full re-sync if there are unpushed local changes
		// This prevents overwriting local edits that haven't been sent to Salesforce yet
		hasPending, err := e.store.HasPendingLocalChanges(ctx, objectName)
		if err != nil {
			e.logger.Warn("failed to check pending local changes", "object", objectName, "error", err)
			// Continue with existing cursor on error - safer to not force re-sync
			return cursorTime, nil
		}

		if hasPending {
			e.logger.Warn("field mappings updated but skipping full re-sync due to unpushed local changes",
				"object", objectName,
				"lastSync", cursorTime.Format(time.RFC3339),
				"latestMapping", latestMapping.Time.Format(time.RFC3339),
				"action", "push local changes first, then re-sync")
			return cursorTime, nil
		}

		e.logger.Info("field mappings updated since last sync, forcing full re-sync",
			"object", objectName,
			"lastSync", cursorTime.Format(time.RFC3339),
			"latestMapping", latestMapping.Time.Format(time.RFC3339))
		return epoch, nil
	}

	return cursorTime, nil
}

// updateCursorTx updates the cursor within a transaction
func (e *Engine) updateCursorTx(ctx context.Context, qtx SyncTx, objectName string, lastModified time.Time, recordCount int64) error {
	_, err := qtx.UpsertSyncCursor(ctx, db.UpsertSyncCursorParams{
		ObjectName: objectName,
		LastModifiedCursor: pgtype.Timestamptz{
			Time:  lastModified,
			Valid: true,
		},
		LastSyncAt: pgtype.Timestamptz{
			Time:  e.now(),
			Valid: true,
		},
		RecordsSynced: recordCount,
		Status:        "success",
		ErrorMessage:  pgtype.Text{Valid: false},
	})
	return err
}

type objectSyncer interface {
	getSOQL(ctx context.Context, cursor time.Time) (string, error)
	// upsertRecordTx is the transaction-aware version of upsertRecord
	upsertRecordTx(ctx context.Context, qtx SyncTx, record map[string]interface{}) error
}

// syncWithCursorTx performs sync within a transaction with stricter error handling
// Critical fix: if ANY record fails, the entire batch is rolled back and cursor is NOT updated
func (e *Engine) syncWithCursorTx(ctx context.Context, qtx SyncTx, syncer objectSyncer, cursor time.Time) (int64, *time.Time, error) {
	soql, err := syncer.getSOQL(ctx, cursor)
	if err != nil {
		return 0, nil, fmt.Errorf("building SOQL: %w", err)
	}
	e.logger.Debug("executing SOQL (tx)", "query", soql, "includeDeleted", e.includeDeleted)

	// Use QueryAll when includeDeleted is true to include soft-deleted records
	var resp *salesforce.QueryResponse
	if e.includeDeleted {
		resp, err = e.sfClient.QueryAll(ctx, soql)
	} else {
		resp, err = e.sfClient.Query(ctx, soql)
	}
	if err != nil {
		return 0, nil, fmt.Errorf("executing query: %w", err)
	}

	var recordCount int64
	var maxLastModified *time.Time

	for {
		for _, record := range resp.Records {
			// Use transaction-bound upsert
			if err := syncer.upsertRecordTx(ctx, qtx, record); err != nil {
				recordID := salesforce.GetID(record)
				e.logger.Error("upsert failed (tx)",
					"recordId", recordID,
					"error", err)
				// Critical change: fail the entire batch on any error
				// This ensures atomicity - either all records sync or none do
				return recordCount, maxLastModified, fmt.Errorf("upsert failed for record %s: %w", recordID, err)
			}
			recordCount++

			// Track max last modified
			lm := salesforce.GetLastModifiedDate(record)
			if lm != nil && (maxLastModified == nil || lm.After(*maxLastModified)) {
				maxLastModified = lm
			}
		}

		if resp.Done {
			break
		}

		// Fetch next page
		resp, err = e.sfClient.QueryMore(ctx, resp.NextRecordsURL)
		if err != nil {
			return recordCount, maxLastModified, fmt.Errorf("fetching next page: %w", err)
		}
	}

	return recordCount, maxLastModified, nil
}

// Helper to convert record to JSON bytes
func recordToJSON(record map[string]interface{}) []byte {
	b, err := json.Marshal(record)
	if err != nil {
		return []byte("{}")
	}
	return b
}

// Thin wrappers around pgutil functions for backward compatibility within the sync package.
// See internal/pgutil/converters.go for the shared implementations.

func toNumeric(f *float64) pgtype.Numeric           { return pgutil.ToNumeric(f) }
func toTimestamptz(t *time.Time) pgtype.Timestamptz { return pgutil.ToTimestamptz(t) }
func toDate(t *time.Time) pgtype.Date               { return pgutil.ToDate(t) }
func toText(s *string) pgtype.Text                  { return pgutil.ToText(s) }
func toBool(b *bool) pgtype.Bool                    { return pgutil.ToBool(b) }
func toInt32(f *float64) pgtype.Int4                { return pgutil.ToInt4(f) }

// resolveOpportunityID looks up an opportunity ID by source_id
func (e *Engine) resolveOpportunityID(ctx context.Context, sourceID string) (pgtype.UUID, error) {
	if sourceID == "" {
		return pgtype.UUID{Valid: false}, nil
	}

	opp, err := e.store.GetOpportunityBySourceID(ctx, db.GetOpportunityBySourceIDParams{
		Source:   "salesforce",
		SourceID: sourceID,
	})
	if err != nil {
		return pgtype.UUID{Valid: false}, nil // Opportunity not yet synced
	}

	return pgtype.UUID{Bytes: opp.ID.Bytes, Valid: true}, nil
}
