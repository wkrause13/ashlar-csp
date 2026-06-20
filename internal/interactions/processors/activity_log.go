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

// ActivityLogProcessor processes activity_logs into interactions
type ActivityLogProcessor struct {
	*BaseProcessor
}

// NewActivityLogProcessor creates a new activity log processor
func NewActivityLogProcessor(pool *pgxpool.Pool, logger *slog.Logger) *ActivityLogProcessor {
	return &ActivityLogProcessor{
		BaseProcessor: NewBaseProcessorWithPool(pool, logger),
	}
}

// SourceType returns the source type
func (p *ActivityLogProcessor) SourceType() interactions.SourceType {
	return interactions.SourceTypeActivityLog
}

// Count returns the total number of records to process
func (p *ActivityLogProcessor) Count(ctx context.Context, opts interactions.ProcessOptions) (int, error) {
	params := ConvertProcessOptions(opts)
	count, err := p.GetStore().CountActivityLogsForBackfill(ctx, db.CountActivityLogsForBackfillParams{
		Column1: params.CompanyID,
		Column2: params.Since,
	})
	if err != nil {
		return 0, err
	}
	return int(count), nil
}

// ProcessBatch processes a batch of activity logs
func (p *ActivityLogProcessor) ProcessBatch(ctx context.Context, opts interactions.ProcessOptions) (*interactions.SourceResult, error) {
	result := &interactions.SourceResult{
		SourceType: interactions.SourceTypeActivityLog,
	}

	params := ConvertProcessOptions(opts)

	// Fetch batch
	limit, err := checkedInt32("limit", opts.Limit)
	if err != nil {
		return result, err
	}
	offset, err := checkedInt32("offset", opts.Offset)
	if err != nil {
		return result, err
	}

	logs, err := p.GetStore().ListActivityLogsForBackfill(ctx, db.ListActivityLogsForBackfillParams{
		Column1: params.CompanyID,
		Column2: params.Since,
		Limit:   limit,
		Offset:  offset,
	})
	if err != nil {
		return result, fmt.Errorf("fetching activity logs: %w", err)
	}

	if err := p.GetStore().WithinTx(ctx, func(ctx context.Context, tx InteractionTx) error {
		for i, log := range logs {
			result.RecordsProcessed++

			// Create savepoint
			savepointName := fmt.Sprintf("sp_%d", i)
			if _, err := tx.Exec(ctx, "SAVEPOINT "+savepointName); err != nil {
				p.GetLogger().Error("failed to create savepoint", "error", err)
				result.Errors++
				continue
			}

			if err := p.processOne(ctx, tx, log, result); err != nil {
				p.GetLogger().Warn("failed to process activity log",
					"id", log.ID,
					"error", err)
				if _, rbErr := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT "+savepointName); rbErr != nil {
					p.GetLogger().Error("failed to rollback savepoint", "error", rbErr)
				}
				result.Errors++
				continue
			}

			if _, err := tx.Exec(ctx, "RELEASE SAVEPOINT "+savepointName); err != nil {
				p.GetLogger().Warn("failed to release savepoint", "error", err)
			}
		}
		return nil
	}); err != nil {
		return result, fmt.Errorf("processing activity logs: %w", err)
	}

	return result, nil
}

func (p *ActivityLogProcessor) processOne(
	ctx context.Context,
	w InteractionWriter,
	log db.ListActivityLogsForBackfillRow,
	result *interactions.SourceResult,
) error {
	// Skip records with invalid activity date
	if !log.ActivityDate.Valid {
		result.SkippedEmptyContent++
		return nil
	}
	if isTranscriptBackfillLog(log.CustomFieldValues) {
		return p.processTranscriptLog(ctx, w, log, result)
	}

	// Build content from subject and content
	var contentParts []string
	if log.Subject.Valid && log.Subject.String != "" {
		contentParts = append(contentParts, log.Subject.String)
	}
	if log.Content.Valid && log.Content.String != "" {
		contentParts = append(contentParts, log.Content.String)
	}

	content := strings.Join(contentParts, "\n\n")
	normalized := interactions.NormalizeContent(content)
	if len(normalized) < interactions.MinChunkLength {
		result.SkippedEmptyContent++
		return nil
	}

	// Build interaction
	inter := &interactions.Interaction{
		CompanyID:      log.CompanyID,
		SourceType:     interactions.SourceTypeActivityLog,
		SourceRecordID: log.ID,
		OccurredAt:     log.ActivityDate.Time,
		Title:          log.Subject.String,
		Preview:        interactions.ExtractPreview(normalized),
		Metadata: map[string]interface{}{
			"activity_type_id":   formatUUID(log.ActivityTypeID),
			"activity_type_name": log.ActivityTypeName,
			"created_by_user_id": formatUUID(log.CreatedByUserID),
		},
	}

	// Chunk the content
	chunks := p.GetTextChunker().Chunk(normalized, inter.Title)
	if len(chunks) == 0 {
		result.SkippedEmptyContent++
		return nil
	}

	return p.SaveInteractionWithChunks(ctx, w, inter, chunks, result)
}

func (p *ActivityLogProcessor) processTranscriptLog(
	ctx context.Context,
	w InteractionWriter,
	log db.ListActivityLogsForBackfillRow,
	result *interactions.SourceResult,
) error {
	transcript, err := p.GetStore().GetActivityLogTranscript(ctx, log.ID)
	if err != nil {
		return fmt.Errorf("fetching activity log transcript: %w", err)
	}

	chunks, preview, err := interactions.BuildActivityLogTranscriptInteractionData(
		transcript.ParsedTranscript,
		transcript.ShortSummary.String,
		transcript.DetailedSummary.String,
		transcript.Highlights,
		transcript.ActionItems,
		transcript.CallOutline,
	)
	if err != nil {
		return fmt.Errorf("building transcript interaction data: %w", err)
	}
	if len(chunks) == 0 {
		result.SkippedEmptyContent++
		return nil
	}

	inter := &interactions.Interaction{
		CompanyID:      log.CompanyID,
		SourceType:     interactions.SourceTypeActivityLog,
		SourceRecordID: log.ID,
		OccurredAt:     log.ActivityDate.Time,
		Title:          log.Subject.String,
		Preview:        preview,
		Metadata: map[string]interface{}{
			"activity_type_id":   formatUUID(log.ActivityTypeID),
			"activity_type_name": log.ActivityTypeName,
			"created_by_user_id": formatUUID(log.CreatedByUserID),
		},
	}

	metadataJSON, err := json.Marshal(inter.Metadata)
	if err != nil {
		metadataJSON = []byte("{}")
	}

	savedInter, err := w.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       inter.CompanyID,
		SourceType:      string(inter.SourceType),
		SourceRecordID:  inter.SourceRecordID,
		ConversationKey: pgtype.Text{},
		OccurredAt:      pgtype.Timestamptz{Time: inter.OccurredAt, Valid: true},
		Title:           pgtype.Text{String: inter.Title, Valid: inter.Title != ""},
		Preview:         pgtype.Text{String: inter.Preview, Valid: inter.Preview != ""},
		Metadata:        metadataJSON,
	})
	if err != nil {
		return err
	}
	result.InteractionsCreated++

	for _, chunk := range chunks {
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

		savedChunk, err := w.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
			InteractionID: savedInter.ID,
			CompanyID:     inter.CompanyID,
			SourceType:    string(inter.SourceType),
			OccurredAt:    pgtype.Timestamptz{Time: inter.OccurredAt, Valid: true},
			ChunkIndex:    chunkIndex,
			ChunkKind:     string(chunk.ChunkKind),
			StartMs:       startMs,
			EndMs:         endMs,
			Speaker:       pgtype.Text{String: chunk.Speaker, Valid: chunk.Speaker != ""},
			Title:         pgtype.Text{String: inter.Title, Valid: inter.Title != ""},
			Content:       chunk.Content,
			ContentHash:   chunk.ContentHash,
			Metadata:      []byte("{}"),
		})
		if err != nil {
			return fmt.Errorf("saving chunk %d: %w", chunk.ChunkIndex, err)
		}
		result.ChunksCreated++

		if _, err := w.CreateChunkJob(ctx, db.CreateChunkJobParams{
			ChunkID: savedChunk.ID,
			JobType: "embed",
		}); err != nil {
			return fmt.Errorf("creating embed job for chunk %d: %w", chunk.ChunkIndex, err)
		}
		result.JobsEnqueued++
	}

	return nil
}

func isTranscriptBackfillLog(customFieldValues []byte) bool {
	if len(customFieldValues) == 0 {
		return false
	}

	var fields map[string]any
	if err := json.Unmarshal(customFieldValues, &fields); err != nil {
		return false
	}

	value, _ := fields["system_type"].(string)
	return value == "transcript"
}

func formatUUID(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x",
		id.Bytes[0:4], id.Bytes[4:6], id.Bytes[6:8], id.Bytes[8:10], id.Bytes[10:16])
}
