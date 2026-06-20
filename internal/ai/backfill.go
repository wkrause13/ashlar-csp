package ai

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
	"github.com/solo-io/customer360/internal/interactions/processors"
)

// BackfillEngine orchestrates the backfill process across all sources
type BackfillEngine struct {
	pool     *pgxpool.Pool
	queries  db.Querier
	registry *interactions.ProcessorRegistry
	logger   *slog.Logger
}

// NewBackfillEngine creates a new backfill engine with all processors registered
func NewBackfillEngine(pool *pgxpool.Pool, logger *slog.Logger) *BackfillEngine {
	engine := &BackfillEngine{
		pool:     pool,
		queries:  db.New(pool),
		registry: interactions.NewProcessorRegistry(),
		logger:   logger,
	}

	// Register all source processors
	engine.registerProcessors()

	return engine
}

// registerProcessors registers all available source processors
// These process content types that have text for AI/sentiment analysis
func (e *BackfillEngine) registerProcessors() {
	e.registry.Register(processors.NewActivityLogProcessor(e.pool, e.logger))
	e.registry.Register(processors.NewGmailEmailProcessor(e.pool, e.logger))
	e.registry.Register(processors.NewZendeskCommentProcessor(e.pool, e.logger))
	e.registry.Register(processors.NewGongCallProcessor(e.pool, e.logger))
	e.registry.Register(processors.NewCalendarEventProcessor(e.pool, e.logger))
}

// Backfill runs the backfill process for all or selected sources
func (e *BackfillEngine) Backfill(ctx context.Context, opts interactions.BackfillOptions) (*interactions.BackfillResult, error) {
	startTime := time.Now()
	result := interactions.NewBackfillResult()

	// Get processors to run
	processorList := e.registry.GetByTypes(opts.SourceTypes)
	if len(processorList) == 0 {
		return result, fmt.Errorf("no processors found for specified source types")
	}

	e.logger.Info("starting backfill",
		"sourceTypes", len(processorList),
		"since", opts.Since,
		"companyID", opts.CompanyID,
		"batchSize", opts.BatchSize)

	// Process each source type
	for _, processor := range processorList {
		sourceResult, err := e.processSource(ctx, processor, opts)
		if err != nil {
			e.logger.Error("source processing failed",
				"sourceType", processor.SourceType(),
				"error", err)
			// Continue with other sources
		}
		if sourceResult != nil {
			result.AddSourceResult(sourceResult)
		}
	}

	result.Duration = time.Since(startTime)

	e.logger.Info("backfill complete",
		"interactionsProcessed", result.InteractionsProcessed,
		"interactionsCreated", result.InteractionsCreated,
		"chunksCreated", result.ChunksCreated,
		"jobsEnqueued", result.JobsEnqueued,
		"errors", result.Errors,
		"duration", result.Duration)

	return result, nil
}

// processSource processes all records from a single source
func (e *BackfillEngine) processSource(
	ctx context.Context,
	processor interactions.SourceProcessor,
	opts interactions.BackfillOptions,
) (*interactions.SourceResult, error) {
	sourceType := processor.SourceType()
	aggregateResult := &interactions.SourceResult{
		SourceType: sourceType,
	}

	// Get total count for progress logging
	processOpts := interactions.ProcessOptions{
		Since:     opts.Since,
		CompanyID: opts.CompanyID,
		Limit:     opts.BatchSize,
		Offset:    0,
	}

	totalCount, err := processor.Count(ctx, processOpts)
	if err != nil {
		e.logger.Warn("failed to get count for source",
			"sourceType", sourceType,
			"error", err)
		totalCount = 0
	}

	e.logger.Info("processing source",
		"sourceType", sourceType,
		"totalRecords", totalCount,
		"batchSize", opts.BatchSize)

	// Process in batches
	offset := 0
	batchNum := 0

	for {
		batchNum++
		processOpts.Offset = offset

		batchResult, err := processor.ProcessBatch(ctx, processOpts)
		if err != nil {
			// Don't log error if context was canceled (user interrupt)
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return aggregateResult, err
			}
			e.logger.Error("batch processing failed",
				"sourceType", sourceType,
				"batch", batchNum,
				"offset", offset,
				"error", err)
			aggregateResult.Errors++
			// Continue to next batch
			offset += opts.BatchSize
			continue
		}

		// Aggregate results
		aggregateResult.RecordsProcessed += batchResult.RecordsProcessed
		aggregateResult.InteractionsCreated += batchResult.InteractionsCreated
		aggregateResult.ChunksCreated += batchResult.ChunksCreated
		aggregateResult.JobsEnqueued += batchResult.JobsEnqueued
		aggregateResult.Errors += batchResult.Errors
		aggregateResult.SkippedEmptyContent += batchResult.SkippedEmptyContent

		e.logger.Debug("batch processed",
			"sourceType", sourceType,
			"batch", batchNum,
			"recordsProcessed", batchResult.RecordsProcessed,
			"interactionsCreated", batchResult.InteractionsCreated,
			"chunksCreated", batchResult.ChunksCreated)

		// Check if we've processed all records
		if batchResult.RecordsProcessed < opts.BatchSize {
			break
		}

		offset += opts.BatchSize

		// Check for context cancellation
		select {
		case <-ctx.Done():
			e.logger.Warn("backfill canceled",
				"sourceType", sourceType,
				"processedSoFar", aggregateResult.RecordsProcessed)
			return aggregateResult, ctx.Err()
		default:
		}
	}

	e.logger.Info("source processing complete",
		"sourceType", sourceType,
		"recordsProcessed", aggregateResult.RecordsProcessed,
		"interactionsCreated", aggregateResult.InteractionsCreated,
		"chunksCreated", aggregateResult.ChunksCreated,
		"jobsEnqueued", aggregateResult.JobsEnqueued,
		"skippedEmpty", aggregateResult.SkippedEmptyContent,
		"errors", aggregateResult.Errors)

	return aggregateResult, nil
}

// GetStats returns current statistics for interactions and chunks
func (e *BackfillEngine) GetStats(ctx context.Context) (*BackfillStats, error) {
	stats := &BackfillStats{}

	// Count interactions
	interactionCount, err := e.queries.CountAllInteractions(ctx)
	if err != nil {
		return nil, fmt.Errorf("counting interactions: %w", err)
	}
	stats.TotalInteractions = int(interactionCount)

	// Count chunks
	chunkCount, err := e.queries.CountChunks(ctx)
	if err != nil {
		return nil, fmt.Errorf("counting chunks: %w", err)
	}
	stats.TotalChunks = int(chunkCount)

	// Count chunks with embeddings
	embeddedCount, err := e.queries.CountChunksWithEmbedding(ctx)
	if err != nil {
		return nil, fmt.Errorf("counting embedded chunks: %w", err)
	}
	stats.ChunksWithEmbedding = int(embeddedCount)

	// Count pending jobs
	pendingJobs, err := e.queries.CountChunkJobsByStatus(ctx, "queued")
	if err != nil {
		return nil, fmt.Errorf("counting pending jobs: %w", err)
	}
	stats.PendingJobs = int(pendingJobs)

	return stats, nil
}

// BackfillStats contains statistics about the backfill state
type BackfillStats struct {
	TotalInteractions   int
	TotalChunks         int
	ChunksWithEmbedding int
	PendingJobs         int
}

// BuildBackfillOptions creates BackfillOptions from CLI parameters
func BuildBackfillOptions(sourceTypes []string, since *time.Time, batchSize int) interactions.BackfillOptions {
	opts := interactions.BackfillOptions{
		Since:     since,
		BatchSize: batchSize,
	}

	// Convert string source types to SourceType
	if len(sourceTypes) > 0 {
		opts.SourceTypes = make([]interactions.SourceType, 0, len(sourceTypes))
		for _, st := range sourceTypes {
			opts.SourceTypes = append(opts.SourceTypes, interactions.SourceType(st))
		}
	} else {
		// Default to all source types
		opts.SourceTypes = interactions.AllSourceTypes()
	}

	return opts
}
