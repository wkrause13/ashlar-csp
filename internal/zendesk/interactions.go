package zendesk

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
)

// CommentInteractionCreator creates interactions from Zendesk comments during sync
type CommentInteractionCreator struct {
	logger *slog.Logger
}

// NewCommentInteractionCreator creates a new comment interaction creator
func NewCommentInteractionCreator(logger *slog.Logger) *CommentInteractionCreator {
	return &CommentInteractionCreator{
		logger: logger,
	}
}

// CommentWithContext contains a saved comment plus ticket context needed for interaction creation
type CommentWithContext struct {
	Comment        db.UpsertZendeskCommentRow
	TicketID       pgtype.UUID
	TicketSubject  string
	TicketStatus   string
	TicketPriority string
	TicketTags     []string
	CompanyID      pgtype.UUID
}

// CreateFromComment creates an interaction and chunks from a saved Zendesk comment
func (c *CommentInteractionCreator) CreateFromComment(
	ctx context.Context,
	queries db.Querier,
	commentCtx CommentWithContext,
) error {
	comment := commentCtx.Comment

	// Skip if no company linked to ticket
	if !commentCtx.CompanyID.Valid {
		return nil
	}

	// Skip records with invalid created date
	if !comment.ZendeskCreatedAt.Valid {
		return nil
	}

	// Use body text
	content := ""
	if comment.Body.Valid && comment.Body.String != "" {
		content = comment.Body.String
	}

	normalized := interactions.NormalizeContent(content)
	if len(normalized) < interactions.MinChunkLength {
		c.logger.Debug("skipping interaction creation - content too short",
			"comment_id", comment.ID,
			"content_length", len(normalized))
		return nil
	}

	// Build metadata
	metadata := map[string]interface{}{
		"comment_id":      comment.CommentID,
		"ticket_id":       formatUUID(commentCtx.TicketID),
		"author_id":       comment.AuthorID.String,
		"author_name":     comment.AuthorName.String,
		"author_email":    comment.AuthorEmail.String,
		"is_public":       comment.IsPublic,
		"ticket_status":   commentCtx.TicketStatus,
		"ticket_priority": commentCtx.TicketPriority,
		"ticket_tags":     commentCtx.TicketTags,
	}
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		metadataJSON = []byte("{}")
	}

	// Sanitize text fields
	safeTitle := strings.ToValidUTF8(commentCtx.TicketSubject, "")
	safePreview := interactions.ExtractPreview(normalized)

	// Upsert interaction
	savedInter, err := queries.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       commentCtx.CompanyID,
		SourceType:      string(interactions.SourceTypeZendeskComment),
		SourceRecordID:  comment.ID,
		ConversationKey: pgtype.Text{String: formatUUID(commentCtx.TicketID), Valid: true}, // Group by ticket
		OccurredAt:      comment.ZendeskCreatedAt,
		Title:           pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Preview:         pgtype.Text{String: safePreview, Valid: safePreview != ""},
		Metadata:        metadataJSON,
	})
	if err != nil {
		return err
	}

	// Zendesk comments are typically single chunks (full comment)
	safeContent := strings.ToValidUTF8(normalized, "")
	savedChunk, err := queries.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
		InteractionID: savedInter.ID,
		CompanyID:     commentCtx.CompanyID,
		SourceType:    string(interactions.SourceTypeZendeskComment),
		OccurredAt:    comment.ZendeskCreatedAt,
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

	c.logger.Debug("created interaction from comment",
		"comment_id", comment.ID,
		"interaction_id", savedInter.ID)

	return nil
}

// formatUUID formats a pgtype.UUID to string
func formatUUID(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	return formatUUIDBytes(u.Bytes)
}
