package processors

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
)

// ZendeskCommentProcessor processes zendesk_ticket_comments into interactions
type ZendeskCommentProcessor struct {
	*BaseProcessor
}

// NewZendeskCommentProcessor creates a new zendesk comment processor
func NewZendeskCommentProcessor(pool *pgxpool.Pool, logger *slog.Logger) *ZendeskCommentProcessor {
	return &ZendeskCommentProcessor{
		BaseProcessor: NewBaseProcessorWithPool(pool, logger),
	}
}

// SourceType returns the source type
func (p *ZendeskCommentProcessor) SourceType() interactions.SourceType {
	return interactions.SourceTypeZendeskComment
}

// Count returns the total number of records to process
func (p *ZendeskCommentProcessor) Count(ctx context.Context, opts interactions.ProcessOptions) (int, error) {
	params := ConvertProcessOptions(opts)
	count, err := p.GetStore().CountZendeskCommentsForBackfill(ctx, db.CountZendeskCommentsForBackfillParams{
		Column1: params.CompanyID,
		Column2: params.Since,
	})
	if err != nil {
		return 0, err
	}
	return int(count), nil
}

// ProcessBatch processes a batch of zendesk comments
func (p *ZendeskCommentProcessor) ProcessBatch(ctx context.Context, opts interactions.ProcessOptions) (*interactions.SourceResult, error) {
	result := &interactions.SourceResult{
		SourceType: interactions.SourceTypeZendeskComment,
	}

	params := ConvertProcessOptions(opts)

	// Fetch batch (joins with zendesk_tickets for subject)
	limit, err := checkedInt32("limit", opts.Limit)
	if err != nil {
		return result, err
	}
	offset, err := checkedInt32("offset", opts.Offset)
	if err != nil {
		return result, err
	}

	comments, err := p.GetStore().ListZendeskCommentsForBackfill(ctx, db.ListZendeskCommentsForBackfillParams{
		Column1: params.CompanyID,
		Column2: params.Since,
		Limit:   limit,
		Offset:  offset,
	})
	if err != nil {
		return result, fmt.Errorf("fetching comments: %w", err)
	}

	if err := p.GetStore().WithinTx(ctx, func(ctx context.Context, tx InteractionTx) error {
		for i, comment := range comments {
			result.RecordsProcessed++

			savepointName := fmt.Sprintf("sp_%d", i)
			if _, err := tx.Exec(ctx, "SAVEPOINT "+savepointName); err != nil {
				p.GetLogger().Error("failed to create savepoint", "error", err)
				result.Errors++
				continue
			}

			if err := p.processOne(ctx, tx, comment, result); err != nil {
				p.GetLogger().Warn("failed to process comment",
					"id", comment.ID,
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
		return result, fmt.Errorf("processing zendesk comments: %w", err)
	}

	return result, nil
}

func (p *ZendeskCommentProcessor) processOne(
	ctx context.Context,
	w InteractionWriter,
	comment db.ListZendeskCommentsForBackfillRow,
	result *interactions.SourceResult,
) error {
	// Skip records with invalid created date
	if !comment.ZendeskCreatedAt.Valid {
		result.SkippedEmptyContent++
		return nil
	}

	// Use body text, prefer plain text over HTML
	content := ""
	if comment.Body.Valid && comment.Body.String != "" {
		content = comment.Body.String
	}

	normalized := interactions.NormalizeContent(content)
	if len(normalized) < interactions.MinChunkLength {
		result.SkippedEmptyContent++
		return nil
	}

	// Use ticket subject as title
	title := ""
	if comment.TicketSubject.Valid {
		title = comment.TicketSubject.String
	}

	// Build interaction
	inter := &interactions.Interaction{
		CompanyID:       comment.CompanyID,
		SourceType:      interactions.SourceTypeZendeskComment,
		SourceRecordID:  comment.ID,
		ConversationKey: formatUUID(comment.TicketID), // Group comments by ticket
		OccurredAt:      comment.ZendeskCreatedAt.Time,
		Title:           title,
		Preview:         interactions.ExtractPreview(normalized),
		Metadata: map[string]interface{}{
			"comment_id":      comment.CommentID,
			"ticket_id":       formatUUID(comment.TicketID),
			"author_id":       comment.AuthorID,
			"author_name":     comment.AuthorName,
			"author_email":    comment.AuthorEmail,
			"is_public":       comment.IsPublic,
			"ticket_status":   comment.TicketStatus,
			"ticket_priority": comment.TicketPriority,
			"ticket_tags":     comment.TicketTags,
		},
	}

	// Zendesk comments are typically single chunks (full comment)
	chunks := []interactions.ChunkData{{
		ChunkIndex:  0,
		ChunkKind:   interactions.ChunkKindFull,
		Content:     normalized,
		ContentHash: interactions.HashContent(normalized),
	}}

	return p.SaveInteractionWithChunks(ctx, w, inter, chunks, result)
}
