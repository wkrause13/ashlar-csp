package sync

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/db"
)

// TxManager handles database transactions for sync operations
type TxManager struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
}

// NewTxManager creates a new transaction manager
func NewTxManager(pool *pgxpool.Pool, logger *slog.Logger) *TxManager {
	return &TxManager{
		pool:   pool,
		logger: logger,
	}
}

// TxFunc is a function that executes within a transaction
type TxFunc func(ctx context.Context, qtx *db.Queries) error

// WithTransaction executes the given function within a database transaction.
// If the function returns an error, the transaction is rolled back.
// If the function succeeds, the transaction is committed.
func (tm *TxManager) WithTransaction(ctx context.Context, fn TxFunc) error {
	tx, err := tm.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}

	// Create transaction-bound queries
	qtx := db.New(tx)

	// Execute the function
	if err := fn(ctx, qtx); err != nil {
		// Rollback on error
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			tm.logger.Error("failed to rollback transaction", "error", rbErr)
		}
		return err
	}

	// Commit the transaction
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	return nil
}

// BatchResult tracks the result of a batch sync operation
type BatchResult struct {
	Processed   int
	Succeeded   int
	Failed      int
	FailedItems []FailedItem
}

// FailedItem represents an item that failed during batch processing
type FailedItem struct {
	ID    string
	Error error
}

// BatchTxFunc processes a single item within a transaction
type BatchTxFunc[T any] func(ctx context.Context, qtx *db.Queries, item T) error

// WithBatchTransaction processes items in batches, each batch in its own transaction.
// Failed items are tracked and returned without stopping the entire sync.
// This provides atomicity at the batch level while allowing progress on successful batches.
func WithBatchTransaction[T any](
	tm *TxManager,
	ctx context.Context,
	items []T,
	batchSize int,
	getID func(T) string,
	processItem BatchTxFunc[T],
) (*BatchResult, error) {
	result := &BatchResult{}

	for i := 0; i < len(items); i += batchSize {
		end := i + batchSize
		if end > len(items) {
			end = len(items)
		}
		batch := items[i:end]

		// Process each batch in a transaction
		batchFailed := make([]FailedItem, 0)

		err := tm.WithTransaction(ctx, func(ctx context.Context, qtx *db.Queries) error {
			for _, item := range batch {
				result.Processed++
				if err := processItem(ctx, qtx, item); err != nil {
					itemID := getID(item)
					batchFailed = append(batchFailed, FailedItem{
						ID:    itemID,
						Error: err,
					})
					tm.logger.Error("item processing failed",
						"id", itemID,
						"error", err)
					// Continue processing other items in batch
					// The transaction will still commit for successful items
					// unless we return an error here
				} else {
					result.Succeeded++
				}
			}

			// If all items in batch failed, rollback
			if len(batchFailed) == len(batch) {
				return fmt.Errorf("all items in batch failed")
			}

			return nil
		})

		if err != nil {
			// Batch transaction failed - all items in this batch are considered failed
			for _, item := range batch {
				result.Failed++
				result.FailedItems = append(result.FailedItems, FailedItem{
					ID:    getID(item),
					Error: err,
				})
			}
		} else {
			// Track individually failed items
			result.Failed += len(batchFailed)
			result.FailedItems = append(result.FailedItems, batchFailed...)
		}
	}

	return result, nil
}

// SavepointManager manages savepoints within a transaction for fine-grained rollback
type SavepointManager struct {
	tx     pgx.Tx
	logger *slog.Logger
	count  int
}

// NewSavepointManager creates a savepoint manager for the given transaction
func NewSavepointManager(tx pgx.Tx, logger *slog.Logger) *SavepointManager {
	return &SavepointManager{
		tx:     tx,
		logger: logger,
		count:  0,
	}
}

// WithSavepoint executes a function with a savepoint, rolling back to the savepoint on error
func (sm *SavepointManager) WithSavepoint(ctx context.Context, fn func() error) error {
	sm.count++
	savepointName := fmt.Sprintf("sp_%d", sm.count)

	// Create savepoint
	if _, err := sm.tx.Exec(ctx, "SAVEPOINT "+savepointName); err != nil {
		return fmt.Errorf("creating savepoint: %w", err)
	}

	// Execute function
	if err := fn(); err != nil {
		// Rollback to savepoint
		if _, rbErr := sm.tx.Exec(ctx, "ROLLBACK TO SAVEPOINT "+savepointName); rbErr != nil {
			sm.logger.Error("failed to rollback to savepoint", "savepoint", savepointName, "error", rbErr)
		}
		return err
	}

	// Release savepoint (optional, but good practice)
	if _, err := sm.tx.Exec(ctx, "RELEASE SAVEPOINT "+savepointName); err != nil {
		sm.logger.Warn("failed to release savepoint", "savepoint", savepointName, "error", err)
	}

	return nil
}

// RetryConfig configures retry behavior for transient failures
type RetryConfig struct {
	MaxAttempts int
	InitialWait time.Duration
	MaxWait     time.Duration
	Multiplier  float64
}

// DefaultRetryConfig returns sensible retry defaults
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxAttempts: 3,
		InitialWait: 100 * time.Millisecond,
		MaxWait:     5 * time.Second,
		Multiplier:  2.0,
	}
}

// RetryableFunc is a function that can be retried
type RetryableFunc func(ctx context.Context) error

// IsRetryable determines if an error should trigger a retry
type IsRetryable func(error) bool

// WithRetry executes a function with exponential backoff retry
func WithRetry(ctx context.Context, config RetryConfig, isRetryable IsRetryable, fn RetryableFunc) error {
	var lastErr error
	wait := config.InitialWait

	for attempt := 1; attempt <= config.MaxAttempts; attempt++ {
		err := fn(ctx)
		if err == nil {
			return nil
		}

		lastErr = err

		// Check if error is retryable
		if !isRetryable(err) {
			return err
		}

		// Don't sleep after the last attempt
		if attempt == config.MaxAttempts {
			break
		}

		// Wait with exponential backoff
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}

		// Calculate next wait time
		wait = time.Duration(float64(wait) * config.Multiplier)
		if wait > config.MaxWait {
			wait = config.MaxWait
		}
	}

	return fmt.Errorf("max retries exceeded: %w", lastErr)
}

// ConflictDetector helps detect sync conflicts in bidirectional sync
type ConflictDetector struct {
	logger *slog.Logger
}

// NewConflictDetector creates a new conflict detector
func NewConflictDetector(logger *slog.Logger) *ConflictDetector {
	return &ConflictDetector{
		logger: logger,
	}
}

// ConflictResolution represents how a conflict should be resolved
type ConflictResolution int

const (
	// NoConflict indicates no conflict exists
	NoConflict ConflictResolution = iota
	// LocalWins indicates local changes should overwrite remote
	LocalWins
	// RemoteWins indicates remote changes should overwrite local
	RemoteWins
	// ManualResolution indicates the conflict needs manual intervention
	ManualResolution
)

// ConflictInfo contains information about a detected conflict
type ConflictInfo struct {
	Resolution       ConflictResolution
	LocalModified    time.Time
	RemoteModified   time.Time
	LocalVersion     int
	RemoteVersion    int
	ConflictingField string
}

// DetectCompanyConflict checks if there's a conflict between local and remote company data
func (cd *ConflictDetector) DetectCompanyConflict(
	ctx context.Context,
	localLastModified time.Time,
	remoteLastModified time.Time,
	localHasChanges bool,
) ConflictInfo {
	info := ConflictInfo{
		LocalModified:  localLastModified,
		RemoteModified: remoteLastModified,
	}

	// No local changes - no conflict possible
	if !localHasChanges {
		info.Resolution = NoConflict
		return info
	}

	// Compare timestamps with a small tolerance for clock skew
	const clockSkewTolerance = 5 * time.Second

	localTime := localLastModified.Add(-clockSkewTolerance)
	remoteTime := remoteLastModified.Add(-clockSkewTolerance)

	// If remote was modified after our local modification, we have a conflict
	if remoteTime.After(localTime) {
		cd.logger.Warn("sync conflict detected",
			"localModified", localLastModified,
			"remoteModified", remoteLastModified)

		// Default strategy: remote wins for safety (prevent data loss in source system)
		// This can be made configurable per-field or per-object
		info.Resolution = RemoteWins
		return info
	}

	// Local is newer or same time - safe to push
	info.Resolution = LocalWins
	return info
}

// SyncLock provides distributed locking for sync operations
type LockManager interface {
	AcquireLock(ctx context.Context, objectName string) (func(), error)
}

type noopLock struct{}

func (noopLock) AcquireLock(ctx context.Context, objectName string) (func(), error) {
	return func() {}, nil
}

// SyncLock provides distributed locking for sync operations
type SyncLock struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
}

// NewSyncLock creates a new sync lock manager
func NewSyncLock(pool *pgxpool.Pool, logger *slog.Logger) *SyncLock {
	return &SyncLock{
		pool:   pool,
		logger: logger,
	}
}

// lockKey generates a unique lock key for an object type
func lockKey(objectName string) int64 {
	// Use a simple hash to generate a consistent lock key
	// In production, you might want a more sophisticated approach
	var hash int64
	for i, c := range objectName {
		hash += int64(c) * int64(math.Pow(31, float64(i)))
	}
	return hash
}

// AcquireLock attempts to acquire an advisory lock for the given object type
// Returns a release function that must be called when done
func (sl *SyncLock) AcquireLock(ctx context.Context, objectName string) (func(), error) {
	key := lockKey(objectName)

	// Try to acquire advisory lock (non-blocking)
	var acquired bool
	err := sl.pool.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", key).Scan(&acquired)
	if err != nil {
		return nil, fmt.Errorf("acquiring advisory lock: %w", err)
	}

	if !acquired {
		return nil, fmt.Errorf("sync already in progress for %s", objectName)
	}

	sl.logger.Debug("acquired sync lock", "object", objectName, "key", key)

	// Return release function
	release := func() {
		_, err := sl.pool.Exec(ctx, "SELECT pg_advisory_unlock($1)", key)
		if err != nil {
			sl.logger.Error("failed to release advisory lock", "object", objectName, "error", err)
		} else {
			sl.logger.Debug("released sync lock", "object", objectName)
		}
	}

	return release, nil
}

// AcquireLockBlocking acquires an advisory lock, waiting if necessary
func (sl *SyncLock) AcquireLockBlocking(ctx context.Context, objectName string, timeout time.Duration) (func(), error) {
	key := lockKey(objectName)

	// Set a statement timeout
	_, err := sl.pool.Exec(ctx, fmt.Sprintf("SET LOCAL lock_timeout = '%dms'", timeout.Milliseconds()))
	if err != nil {
		sl.logger.Warn("failed to set lock timeout", "error", err)
	}

	// Acquire advisory lock (blocking)
	_, err = sl.pool.Exec(ctx, "SELECT pg_advisory_lock($1)", key)
	if err != nil {
		return nil, fmt.Errorf("acquiring advisory lock: %w", err)
	}

	sl.logger.Debug("acquired sync lock (blocking)", "object", objectName, "key", key)

	// Return release function
	release := func() {
		_, err := sl.pool.Exec(ctx, "SELECT pg_advisory_unlock($1)", key)
		if err != nil {
			sl.logger.Error("failed to release advisory lock", "object", objectName, "error", err)
		} else {
			sl.logger.Debug("released sync lock", "object", objectName)
		}
	}

	return release, nil
}
