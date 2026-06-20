package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
)

// ActivityLogInteractionCreator creates interactions from activity logs
type ActivityLogInteractionCreator struct {
	logger *slog.Logger
}

// NewActivityLogInteractionCreator creates a new activity log interaction creator
func NewActivityLogInteractionCreator(logger *slog.Logger) *ActivityLogInteractionCreator {
	return &ActivityLogInteractionCreator{
		logger: logger,
	}
}

// CreateFromActivityLog creates an interaction and chunks from a saved activity log
func (c *ActivityLogInteractionCreator) CreateFromActivityLog(
	ctx context.Context,
	queries db.Querier,
	log db.CreateActivityLogRow,
) error {
	if isTranscriptActivityLog(log.CustomFieldValues) {
		return c.createTranscriptInteraction(ctx, queries, log)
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
		c.logger.Debug("skipping interaction creation - content too short",
			"activity_log_id", log.ID,
			"content_length", len(normalized))
		return nil
	}

	// Build metadata
	metadata := map[string]interface{}{
		"activity_type_id":    uuidToString(log.ActivityTypeID),
		"created_by_user_id":  uuidToString(log.CreatedByUserID),
		"custom_field_values": string(log.CustomFieldValues),
	}
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		metadataJSON = []byte("{}")
	}

	// Sanitize text fields
	safeTitle := strings.ToValidUTF8(log.Subject.String, "")
	safePreview := interactions.ExtractPreview(normalized)

	// Upsert interaction
	savedInter, err := queries.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       log.CompanyID,
		SourceType:      string(interactions.SourceTypeActivityLog),
		SourceRecordID:  log.ID,
		ConversationKey: pgtype.Text{}, // Activity logs don't have conversation threads
		OccurredAt:      log.ActivityDate,
		Title:           pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Preview:         pgtype.Text{String: safePreview, Valid: safePreview != ""},
		Metadata:        metadataJSON,
	})
	if err != nil {
		return err
	}

	// Activity logs are typically single chunks (full content)
	safeContent := strings.ToValidUTF8(normalized, "")
	savedChunk, err := queries.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
		InteractionID: savedInter.ID,
		CompanyID:     log.CompanyID,
		SourceType:    string(interactions.SourceTypeActivityLog),
		OccurredAt:    log.ActivityDate,
		ChunkIndex:    0,
		ChunkKind:     string(interactions.ChunkKindFull),
		StartMs:       pgtype.Int8{},
		EndMs:         pgtype.Int8{},
		Speaker:       pgtype.Text{},
		Title:         pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Content:       safeContent,
		ContentHash:   interactions.HashContent(normalized),
		Metadata:      []byte("{}"),
	})
	if err != nil {
		return err
	}

	// Create embed job
	_, err = queries.CreateChunkJob(ctx, db.CreateChunkJobParams{
		ChunkID: savedChunk.ID,
		JobType: "embed",
	})
	if err != nil {
		return err
	}

	c.logger.Debug("created interaction from activity log",
		"activity_log_id", log.ID,
		"interaction_id", savedInter.ID)

	return nil
}

func (c *ActivityLogInteractionCreator) createTranscriptInteraction(
	ctx context.Context,
	queries db.Querier,
	log db.CreateActivityLogRow,
) error {
	transcript, err := queries.GetActivityLogTranscript(ctx, log.ID)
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
		c.logger.Debug("skipping transcript interaction creation - no chunks",
			"activity_log_id", log.ID)
		return nil
	}

	metadata := map[string]interface{}{
		"activity_type_id":    uuidToString(log.ActivityTypeID),
		"created_by_user_id":  uuidToString(log.CreatedByUserID),
		"custom_field_values": string(log.CustomFieldValues),
	}
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		metadataJSON = []byte("{}")
	}

	safeTitle := strings.ToValidUTF8(log.Subject.String, "")
	safePreview := strings.ToValidUTF8(preview, "")

	savedInter, err := queries.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       log.CompanyID,
		SourceType:      string(interactions.SourceTypeActivityLog),
		SourceRecordID:  log.ID,
		ConversationKey: pgtype.Text{},
		OccurredAt:      log.ActivityDate,
		Title:           pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Preview:         pgtype.Text{String: safePreview, Valid: safePreview != ""},
		Metadata:        metadataJSON,
	})
	if err != nil {
		return err
	}

	if err := queries.DeleteInteractionChunksByInteractionID(ctx, savedInter.ID); err != nil {
		return err
	}

	for _, chunk := range chunks {
		var startMs, endMs pgtype.Int8
		if chunk.StartMs != nil {
			startMs = pgtype.Int8{Int64: int64(*chunk.StartMs), Valid: true}
		}
		if chunk.EndMs != nil {
			endMs = pgtype.Int8{Int64: int64(*chunk.EndMs), Valid: true}
		}

		safeSpeaker := strings.ToValidUTF8(chunk.Speaker, "")
		safeContent := strings.ToValidUTF8(chunk.Content, "")

		savedChunk, err := queries.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
			InteractionID: savedInter.ID,
			CompanyID:     log.CompanyID,
			SourceType:    string(interactions.SourceTypeActivityLog),
			OccurredAt:    log.ActivityDate,
			ChunkIndex:    int32(chunk.ChunkIndex),
			ChunkKind:     string(chunk.ChunkKind),
			StartMs:       startMs,
			EndMs:         endMs,
			Speaker:       pgtype.Text{String: safeSpeaker, Valid: safeSpeaker != ""},
			Title:         pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
			Content:       safeContent,
			ContentHash:   chunk.ContentHash,
			Metadata:      []byte("{}"),
		})
		if err != nil {
			return err
		}

		if _, err := queries.CreateChunkJob(ctx, db.CreateChunkJobParams{
			ChunkID: savedChunk.ID,
			JobType: "embed",
		}); err != nil {
			return err
		}
	}

	c.logger.Debug("created transcript interaction from activity log",
		"activity_log_id", log.ID,
		"interaction_id", savedInter.ID,
		"chunks", len(chunks))

	return nil
}

func isTranscriptActivityLog(customFieldValues []byte) bool {
	if len(customFieldValues) == 0 {
		return false
	}

	var fields map[string]any
	if err := json.Unmarshal(customFieldValues, &fields); err != nil {
		return false
	}

	systemType, _ := fields["system_type"].(string)
	return systemType == transcriptSystemType
}
