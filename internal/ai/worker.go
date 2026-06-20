package ai

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/otel"
)

// EmbedWorker processes embedding jobs from the queue
type EmbedWorker struct {
	pool       *pgxpool.Pool
	queries    db.Querier
	client     *RetryableEmbeddingClient
	logger     *slog.Logger
	numWorkers int
}

// EmbedWorkerConfig configures the embedding worker
type EmbedWorkerConfig struct {
	ProjectID  string
	NumWorkers int
}

// NewEmbedWorker creates a new embedding worker
func NewEmbedWorker(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, cfg EmbedWorkerConfig) (*EmbedWorker, error) {
	client, err := NewRetryableEmbeddingClient(ctx, cfg.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("creating embedding client: %w", err)
	}

	numWorkers := cfg.NumWorkers
	if numWorkers <= 0 {
		numWorkers = 5 // Default
	}

	return &EmbedWorker{
		pool:       pool,
		queries:    db.New(pool),
		client:     client,
		logger:     logger,
		numWorkers: numWorkers,
	}, nil
}

// EmbedResult contains the results of an embedding run
type EmbedResult struct {
	Processed   int64
	Succeeded   int64
	Failed      int64
	TotalTokens int64
	Duration    time.Duration
}

// ProcessAll processes all pending embedding jobs
func (w *EmbedWorker) ProcessAll(ctx context.Context) (*EmbedResult, error) {
	startTime := time.Now()
	result := &EmbedResult{}

	w.logger.Info("starting embedding worker", "workers", w.numWorkers)

	// Process in batches until no more jobs
	for {
		processed, err := w.processBatch(ctx, result)
		if err != nil {
			return result, err
		}
		if processed == 0 {
			break
		}

		// Brief pause between batches to allow other operations
		select {
		case <-ctx.Done():
			result.Duration = time.Since(startTime)
			return result, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}

	result.Duration = time.Since(startTime)

	w.logger.Info("embedding worker complete",
		"processed", result.Processed,
		"succeeded", result.Succeeded,
		"failed", result.Failed,
		"totalTokens", result.TotalTokens,
		"duration", result.Duration)

	return result, nil
}

// Watch continuously watches for and processes new embedding jobs
func (w *EmbedWorker) Watch(ctx context.Context, pollInterval time.Duration) error {
	w.logger.Info("starting embedding watcher", "workers", w.numWorkers, "pollInterval", pollInterval)

	for {
		result := &EmbedResult{}
		processed, err := w.processBatch(ctx, result)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			w.logger.Error("batch processing error", "error", err)
		}

		if processed > 0 {
			w.logger.Info("batch complete",
				"processed", result.Processed,
				"succeeded", result.Succeeded,
				"failed", result.Failed)
		}

		// Wait before next poll
		select {
		case <-ctx.Done():
			w.logger.Info("embedding watcher stopped")
			return ctx.Err()
		case <-time.After(pollInterval):
		}
	}
}

// processBatch fetches and processes a batch of pending jobs
func (w *EmbedWorker) processBatch(ctx context.Context, result *EmbedResult) (int, error) {
	// Fetch pending jobs
	batchSize := w.numWorkers * 10 // Fetch more than workers to keep them busy
	if batchSize > 100 {
		batchSize = 100
	}

	jobs, err := w.queries.GetPendingChunkJobs(ctx, db.GetPendingChunkJobsParams{
		JobType: "embed",
		Limit:   int32(batchSize),
	})
	if err != nil {
		return 0, fmt.Errorf("fetching pending jobs: %w", err)
	}

	if len(jobs) == 0 {
		return 0, nil
	}

	w.logger.Debug("processing batch", "jobs", len(jobs))

	// Process jobs concurrently
	var wg sync.WaitGroup
	jobChan := make(chan db.GetPendingChunkJobsRow, len(jobs))

	// Start workers
	for i := 0; i < w.numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobChan {
				w.processJob(ctx, job, result)
			}
		}()
	}

	// Send jobs to workers
	for _, job := range jobs {
		select {
		case jobChan <- job:
		case <-ctx.Done():
			close(jobChan)
			wg.Wait()
			return int(atomic.LoadInt64(&result.Processed)), ctx.Err()
		}
	}
	close(jobChan)

	wg.Wait()

	return len(jobs), nil
}

// markJobFailed updates job status to failed with error handling
func (w *EmbedWorker) markJobFailed(ctx context.Context, jobID int64, originalErr error) {
	if err := w.queries.UpdateChunkJobStatus(ctx, db.UpdateChunkJobStatusParams{
		ID:        jobID,
		Status:    "failed",
		LastError: pgtype.Text{String: originalErr.Error(), Valid: true},
	}); err != nil {
		w.logger.Error("failed to update job status",
			"jobID", jobID,
			"originalError", originalErr,
			"updateError", err)
	}
}

// processJob processes a single embedding job
func (w *EmbedWorker) processJob(ctx context.Context, job db.GetPendingChunkJobsRow, result *EmbedResult) {
	// Check for context cancellation before processing
	select {
	case <-ctx.Done():
		return
	default:
	}

	jobStart := time.Now()
	atomic.AddInt64(&result.Processed, 1)

	// Build text to embed (title + content for better context)
	textToEmbed := job.Content
	if job.Title.Valid && job.Title.String != "" {
		textToEmbed = job.Title.String + "\n\n" + job.Content
	}

	// Get embedding
	embResult, err := w.client.Embed(ctx, textToEmbed)
	if err != nil {
		otel.RecordAIJob("embedding", "failed", time.Since(jobStart))
		atomic.AddInt64(&result.Failed, 1)
		w.logger.Warn("embedding failed",
			"chunkID", job.ChunkID,
			"error", err)
		w.markJobFailed(ctx, job.ID, err)
		return
	}

	// Convert float32 slice to pgvector.Vector
	embedding := pgvector.NewVector(embResult.Embedding)

	// Update chunk with embedding
	err = w.queries.UpdateChunkEmbedding(ctx, db.UpdateChunkEmbeddingParams{
		ID:             job.ChunkID,
		Embedding:      embedding,
		EmbeddingModel: pgtype.Text{String: EmbeddingModel, Valid: true},
	})
	if err != nil {
		otel.RecordAIJob("embedding", "failed", time.Since(jobStart))
		atomic.AddInt64(&result.Failed, 1)
		w.logger.Warn("saving embedding failed",
			"chunkID", job.ChunkID,
			"error", err)
		w.markJobFailed(ctx, job.ID, err)
		return
	}

	// Mark job complete
	if err := w.queries.MarkChunkJobComplete(ctx, job.ID); err != nil {
		w.logger.Error("marking job complete failed",
			"jobID", job.ID,
			"error", err)
	}

	// Chain: queue sentiment job after successful embedding
	if _, err := w.queries.CreateChunkJob(ctx, db.CreateChunkJobParams{
		ChunkID: job.ChunkID,
		JobType: "sentiment",
	}); err != nil {
		w.logger.Warn("failed to queue sentiment job",
			"chunkID", job.ChunkID,
			"error", err)
	}

	otel.RecordAIJob("embedding", "success", time.Since(jobStart))
	atomic.AddInt64(&result.Succeeded, 1)
	atomic.AddInt64(&result.TotalTokens, int64(embResult.TokenCount))
}
