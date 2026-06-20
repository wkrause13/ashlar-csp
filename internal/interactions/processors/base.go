package processors

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
)

// BaseProcessor provides shared functionality for all source processors
type BaseProcessor struct {
	store       Store
	logger      *slog.Logger
	textChunker *interactions.TextChunker
}

// BackfillParams contains converted parameters for backfill queries
type BackfillParams struct {
	CompanyID pgtype.UUID
	Since     pgtype.Timestamptz
}

// ConvertProcessOptions converts ProcessOptions to database-compatible types
func ConvertProcessOptions(opts interactions.ProcessOptions) BackfillParams {
	var params BackfillParams
	if opts.CompanyID != nil {
		params.CompanyID = *opts.CompanyID
	}
	if opts.Since != nil {
		params.Since = pgtype.Timestamptz{Time: *opts.Since, Valid: true}
	}
	return params
}

// NewBaseProcessor creates a new base processor with a Transactor interface
func NewBaseProcessor(store Store, logger *slog.Logger) *BaseProcessor {
	return &BaseProcessor{
		store:       store,
		logger:      logger,
		textChunker: interactions.NewTextChunker(),
	}
}

// NewBaseProcessorWithPool creates a new base processor from a pgxpool.Pool
// This is a convenience function for production code
func NewBaseProcessorWithPool(pool *pgxpool.Pool, logger *slog.Logger) *BaseProcessor {
	return NewBaseProcessor(NewDBStore(pool), logger)
}

// SaveInteractionWithChunks saves an interaction and its chunks, creating embed jobs
func (p *BaseProcessor) SaveInteractionWithChunks(
	ctx context.Context,
	w InteractionWriter,
	inter *interactions.Interaction,
	chunks []interactions.ChunkData,
	result *interactions.SourceResult,
) error {
	// Marshal metadata to JSON
	metadataJSON, err := json.Marshal(inter.Metadata)
	if err != nil {
		metadataJSON = []byte("{}")
	}

	// Sanitize text fields to remove invalid UTF-8 sequences
	safeTitle := strings.ToValidUTF8(inter.Title, "")
	safePreview := strings.ToValidUTF8(inter.Preview, "")
	safeConvKey := strings.ToValidUTF8(inter.ConversationKey, "")

	// Upsert interaction
	savedInter, err := w.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       inter.CompanyID,
		SourceType:      string(inter.SourceType),
		SourceRecordID:  inter.SourceRecordID,
		ConversationKey: pgtype.Text{String: safeConvKey, Valid: safeConvKey != ""},
		OccurredAt:      pgtype.Timestamptz{Time: inter.OccurredAt, Valid: true},
		Title:           pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Preview:         pgtype.Text{String: safePreview, Valid: safePreview != ""},
		Metadata:        metadataJSON,
	})
	if err != nil {
		return err
	}
	result.InteractionsCreated++

	// Save chunks and create embed jobs
	for _, chunk := range chunks {
		// Chunks don't have separate metadata in this design - use empty JSON
		chunkMetaJSON := []byte("{}")

		chunkIndex, err := checkedInt32("chunk_index", chunk.ChunkIndex)
		if err != nil {
			return err
		}

		var startMs, endMs pgtype.Int8
		if chunk.StartMs != nil {
			startMs = pgtype.Int8{Int64: int64(*chunk.StartMs), Valid: true}
		}
		if chunk.EndMs != nil {
			endMs = pgtype.Int8{Int64: int64(*chunk.EndMs), Valid: true}
		}

		// Sanitize chunk text fields
		safeSpeaker := strings.ToValidUTF8(chunk.Speaker, "")
		safeContent := strings.ToValidUTF8(chunk.Content, "")

		savedChunk, err := w.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
			InteractionID: savedInter.ID,
			CompanyID:     inter.CompanyID,
			SourceType:    string(inter.SourceType),
			OccurredAt:    pgtype.Timestamptz{Time: inter.OccurredAt, Valid: true},
			ChunkIndex:    chunkIndex,
			ChunkKind:     string(chunk.ChunkKind),
			StartMs:       startMs,
			EndMs:         endMs,
			Speaker:       pgtype.Text{String: safeSpeaker, Valid: safeSpeaker != ""},
			Title:         pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
			Content:       safeContent,
			ContentHash:   chunk.ContentHash,
			Metadata:      chunkMetaJSON,
		})
		if err != nil {
			// Return error to trigger savepoint rollback - transaction is likely aborted
			return fmt.Errorf("saving chunk %d: %w", chunk.ChunkIndex, err)
		}
		result.ChunksCreated++

		// Create embed job for this chunk
		_, err = w.CreateChunkJob(ctx, db.CreateChunkJobParams{
			ChunkID: savedChunk.ID,
			JobType: "embed",
		})
		if err != nil {
			// Return error to trigger savepoint rollback
			return fmt.Errorf("creating embed job for chunk %d: %w", chunk.ChunkIndex, err)
		}
		result.JobsEnqueued++
	}

	return nil
}

// GetStore returns the store used by processors (for reads and transactional writes).
func (p *BaseProcessor) GetStore() Store {
	return p.store
}

// GetLogger returns the logger
func (p *BaseProcessor) GetLogger() *slog.Logger {
	return p.logger
}

// GetTextChunker returns the text chunker
func (p *BaseProcessor) GetTextChunker() *interactions.TextChunker {
	return p.textChunker
}
