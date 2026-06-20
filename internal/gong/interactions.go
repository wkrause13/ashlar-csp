package gong

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
)

// InteractionCreator creates interactions from Gong calls during sync
type InteractionCreator struct {
	logger *slog.Logger
}

// NewInteractionCreator creates a new interaction creator
func NewInteractionCreator(logger *slog.Logger) *InteractionCreator {
	return &InteractionCreator{
		logger: logger,
	}
}

// CreateFromCall creates an interaction and chunks from a saved Gong call
// This should be called within the same transaction as UpsertGongCall
func (c *InteractionCreator) CreateFromCall(
	ctx context.Context,
	qtx *db.Queries,
	call db.UpsertGongCallRow,
	transcript []TranscriptSegment,
	participants []db.GongCallParticipant,
) error {
	// Skip if no company linked
	if !call.CompanyID.Valid {
		c.logger.Debug("skipping interaction creation - no company linked",
			"gong_call_id", call.GongCallID)
		return nil
	}

	// Build affiliation map from participants
	affiliations := make(map[string]string)
	for _, p := range participants {
		if p.SpeakerID.Valid && p.Affiliation.Valid {
			affiliations[p.SpeakerID.String] = p.Affiliation.String
		}
	}

	// Create summary chunk from brief, highlights, action_items
	summaryContent := c.buildSummaryContent(call)
	chunks := interactions.BuildTranscriptChunks(summaryContent, transcript, affiliations, func(seg TranscriptSegment) interactions.TranscriptSegment {
		sentences := make([]interactions.TranscriptSentence, 0, len(seg.Sentences))
		for _, s := range seg.Sentences {
			sentences = append(sentences, interactions.TranscriptSentence{
				Start: s.Start,
				End:   s.End,
				Text:  s.Text,
			})
		}
		return interactions.TranscriptSegment{
			SpeakerID: seg.SpeakerID,
			Topic:     seg.Topic,
			Sentences: sentences,
		}
	})

	// If no chunks were created, skip
	if len(chunks) == 0 {
		c.logger.Debug("skipping interaction creation - no content",
			"gong_call_id", call.GongCallID)
		return nil
	}

	// Build preview from summary or first transcript chunk
	preview := ""
	if summaryContent != "" {
		preview = interactions.ExtractPreview(summaryContent)
	} else if len(chunks) > 0 {
		preview = interactions.ExtractPreview(chunks[0].Content)
	}

	// Build metadata
	metadata := map[string]interface{}{
		"gong_call_id":       call.GongCallID,
		"duration_seconds":   call.DurationSeconds.Int32,
		"direction":          call.Direction.String,
		"primary_user_id":    call.PrimaryUserID.String,
		"primary_user_email": call.PrimaryUserEmail.String,
		"primary_user_name":  call.PrimaryUserName.String,
		"url":                call.Url.String,
	}
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		metadataJSON = []byte("{}")
	}

	// Sanitize text fields
	safeTitle := strings.ToValidUTF8(call.Title.String, "")
	safePreview := strings.ToValidUTF8(preview, "")

	// Upsert interaction
	savedInter, err := qtx.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       call.CompanyID,
		SourceType:      string(interactions.SourceTypeGongCall),
		SourceRecordID:  call.ID,
		ConversationKey: pgtype.Text{String: call.GongCallID, Valid: true},
		OccurredAt:      call.StartedAt,
		Title:           pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Preview:         pgtype.Text{String: safePreview, Valid: safePreview != ""},
		Metadata:        metadataJSON,
	})
	if err != nil {
		return err
	}

	// Save chunks and create embed jobs
	for _, chunk := range chunks {
		chunkMetaJSON := []byte("{}")

		var startMs, endMs pgtype.Int8
		if chunk.StartMs != nil {
			startMs = pgtype.Int8{Int64: int64(*chunk.StartMs), Valid: true}
		}
		if chunk.EndMs != nil {
			endMs = pgtype.Int8{Int64: int64(*chunk.EndMs), Valid: true}
		}

		// Serialize segments to JSON for storage
		var segmentsJSON []byte
		if len(chunk.Segments) > 0 {
			segmentsJSON, _ = json.Marshal(chunk.Segments)
		}

		safeSpeaker := strings.ToValidUTF8(chunk.Speaker, "")
		safeContent := strings.ToValidUTF8(chunk.Content, "")

		savedChunk, err := qtx.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
			InteractionID:      savedInter.ID,
			CompanyID:          call.CompanyID,
			SourceType:         string(interactions.SourceTypeGongCall),
			OccurredAt:         call.StartedAt,
			ChunkIndex:         int32(chunk.ChunkIndex),
			ChunkKind:          string(chunk.ChunkKind),
			StartMs:            startMs,
			EndMs:              endMs,
			Speaker:            pgtype.Text{String: safeSpeaker, Valid: safeSpeaker != ""},
			Title:              pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
			Content:            safeContent,
			ContentHash:        chunk.ContentHash,
			Metadata:           chunkMetaJSON,
			Segments:           segmentsJSON,
			ExternalTokenCount: pgtype.Int4{Int32: int32(chunk.ExternalTokenCount), Valid: chunk.ExternalTokenCount > 0},
			TotalTokenCount:    pgtype.Int4{Int32: int32(chunk.TotalTokenCount), Valid: chunk.TotalTokenCount > 0},
		})
		if err != nil {
			return err
		}

		// Create embed job for this chunk
		_, err = qtx.CreateChunkJob(ctx, db.CreateChunkJobParams{
			ChunkID: savedChunk.ID,
			JobType: "embed",
		})
		if err != nil {
			return err
		}
	}

	c.logger.Debug("created interaction from call",
		"gong_call_id", call.GongCallID,
		"interaction_id", savedInter.ID,
		"chunks", len(chunks))

	return nil
}

// buildSummaryContent creates summary content from ai_summary (preferred) or brief, highlights, and action items
func (c *InteractionCreator) buildSummaryContent(call db.UpsertGongCallRow) string {
	// Prefer Claude's AI summary if available
	if call.AiSummary.Valid && call.AiSummary.String != "" {
		return call.AiSummary.String
	}

	// Fallback to Gong's brief + highlights + action items
	var parts []string

	// Add brief
	if call.Brief.Valid && call.Brief.String != "" {
		parts = append(parts, "Summary:\n"+call.Brief.String)
	}

	// Add highlights
	if len(call.Highlights) > 0 {
		parts = append(parts, "Key Highlights:\n"+strings.Join(call.Highlights, "\n"))
	}

	// Add action items - uses ActionItem from client.go
	if len(call.ActionItems) > 0 {
		var actionItems []ActionItem
		if err := json.Unmarshal(call.ActionItems, &actionItems); err == nil && len(actionItems) > 0 {
			var items []string
			for _, ai := range actionItems {
				if ai.Snippet != "" {
					items = append(items, "- "+ai.Snippet)
				}
			}
			if len(items) > 0 {
				parts = append(parts, "Action Items:\n"+strings.Join(items, "\n"))
			}
		}
	}

	return strings.Join(parts, "\n\n")
}
