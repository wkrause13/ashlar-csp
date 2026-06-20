package processors

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
)

// GongCallProcessor processes gong_calls into interactions
type GongCallProcessor struct {
	*BaseProcessor
}

// NewGongCallProcessor creates a new gong call processor
func NewGongCallProcessor(pool *pgxpool.Pool, logger *slog.Logger) *GongCallProcessor {
	return &GongCallProcessor{
		BaseProcessor: NewBaseProcessorWithPool(pool, logger),
	}
}

// SourceType returns the source type
func (p *GongCallProcessor) SourceType() interactions.SourceType {
	return interactions.SourceTypeGongCall
}

// Count returns the total number of records to process
func (p *GongCallProcessor) Count(ctx context.Context, opts interactions.ProcessOptions) (int, error) {
	params := ConvertProcessOptions(opts)
	count, err := p.GetStore().CountGongCallsForBackfill(ctx, db.CountGongCallsForBackfillParams{
		Column1: params.CompanyID,
		Column2: params.Since,
	})
	if err != nil {
		return 0, err
	}
	return int(count), nil
}

// ProcessBatch processes a batch of gong calls
func (p *GongCallProcessor) ProcessBatch(ctx context.Context, opts interactions.ProcessOptions) (*interactions.SourceResult, error) {
	result := &interactions.SourceResult{
		SourceType: interactions.SourceTypeGongCall,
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

	calls, err := p.GetStore().ListGongCallsForBackfill(ctx, db.ListGongCallsForBackfillParams{
		Column1: params.CompanyID,
		Column2: params.Since,
		Limit:   limit,
		Offset:  offset,
	})
	if err != nil {
		return result, fmt.Errorf("fetching calls: %w", err)
	}

	if err := p.GetStore().WithinTx(ctx, func(ctx context.Context, tx InteractionTx) error {
		for i, call := range calls {
			result.RecordsProcessed++

			savepointName := fmt.Sprintf("sp_%d", i)
			if _, err := tx.Exec(ctx, "SAVEPOINT "+savepointName); err != nil {
				p.GetLogger().Error("failed to create savepoint", "error", err)
				result.Errors++
				continue
			}

			if err := p.processOne(ctx, tx, call, result); err != nil {
				p.GetLogger().Warn("failed to process gong call",
					"id", call.ID,
					"gong_call_id", call.GongCallID,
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
		return result, fmt.Errorf("processing gong calls: %w", err)
	}

	return result, nil
}

func (p *GongCallProcessor) processOne(
	ctx context.Context,
	w InteractionWriter,
	call db.ListGongCallsForBackfillRow,
	result *interactions.SourceResult,
) error {
	// Create summary chunk from brief, highlights, action_items
	summaryContent := p.buildSummaryContent(call)
	transcriptSegments, err := p.parseTranscript(call.Transcript)
	if err != nil {
		return err
	}

	chunks := interactions.BuildTranscriptChunks(summaryContent, transcriptSegments, nil, func(seg GongTranscriptSegment) interactions.TranscriptSegment {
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
		result.SkippedEmptyContent++
		return nil
	}

	// Build preview from summary or first transcript chunk
	preview := ""
	if summaryContent != "" {
		preview = interactions.ExtractPreview(summaryContent)
	} else if len(chunks) > 0 {
		preview = interactions.ExtractPreview(chunks[0].Content)
	}

	// Build interaction
	inter := &interactions.Interaction{
		CompanyID:       call.CompanyID,
		SourceType:      interactions.SourceTypeGongCall,
		SourceRecordID:  call.ID,
		ConversationKey: call.GongCallID,
		OccurredAt:      call.StartedAt.Time,
		Title:           call.Title.String,
		Preview:         preview,
		Metadata: map[string]interface{}{
			"gong_call_id":       call.GongCallID,
			"duration_seconds":   call.DurationSeconds.Int32,
			"direction":          call.Direction.String,
			"primary_user_id":    call.PrimaryUserID.String,
			"primary_user_email": call.PrimaryUserEmail.String,
			"primary_user_name":  call.PrimaryUserName.String,
			"url":                call.Url.String,
		},
	}

	return p.SaveInteractionWithChunks(ctx, w, inter, chunks, result)
}

// buildSummaryContent creates summary content from ai_summary (preferred) or brief, highlights, and action items
func (p *GongCallProcessor) buildSummaryContent(call db.ListGongCallsForBackfillRow) string {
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

	// Add action items
	if len(call.ActionItems) > 0 {
		var actionItems []ActionItem
		if err := json.Unmarshal(call.ActionItems, &actionItems); err == nil && len(actionItems) > 0 {
			var items []string
			for _, ai := range actionItems {
				if ai.SnippetText != "" {
					items = append(items, "- "+ai.SnippetText)
				}
			}
			if len(items) > 0 {
				parts = append(parts, "Action Items:\n"+strings.Join(items, "\n"))
			}
		}
	}

	return strings.Join(parts, "\n\n")
}

// ActionItem represents an action item from Gong
type ActionItem struct {
	SnippetStartTime float64 `json:"snippetStartTime"`
	SnippetEndTime   float64 `json:"snippetEndTime"`
	SpeakerID        string  `json:"speakerId"`
	SnippetText      string  `json:"snippet"`
}

// GongTranscriptSegment represents a segment in Gong transcript JSONB
type GongTranscriptSegment struct {
	SpeakerID string `json:"speakerId"`
	Topic     string `json:"topic"`
	Sentences []struct {
		Start float64 `json:"start"`
		End   float64 `json:"end"`
		Text  string  `json:"text"`
	} `json:"sentences"`
}

// parseTranscript parses transcript JSONB into Gong transcript segments.
func (p *GongCallProcessor) parseTranscript(transcriptJSON []byte) ([]GongTranscriptSegment, error) {
	if len(transcriptJSON) == 0 {
		return nil, nil
	}

	var segments []GongTranscriptSegment
	if err := json.Unmarshal(transcriptJSON, &segments); err != nil {
		p.GetLogger().Debug("failed to parse transcript JSON", "error", err)
		return nil, nil
	}

	if len(segments) == 0 {
		return nil, nil
	}

	return segments, nil
}
