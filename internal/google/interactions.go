package google

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
)

// EmailInteractionCreator creates interactions from Gmail emails during sync
type EmailInteractionCreator struct {
	logger      *slog.Logger
	textChunker *interactions.TextChunker
}

// NewEmailInteractionCreator creates a new email interaction creator
func NewEmailInteractionCreator(logger *slog.Logger) *EmailInteractionCreator {
	return &EmailInteractionCreator{
		logger:      logger,
		textChunker: interactions.NewTextChunker(),
	}
}

// CreateFromEmail creates an interaction and chunks from a saved Gmail email
func (c *EmailInteractionCreator) CreateFromEmail(
	ctx context.Context,
	queries db.Querier,
	email db.GetGmailEmailByMessageIDRow,
	companyID pgtype.UUID,
) error {
	// Build content from subject and body_text (prefer cleaned text over HTML)
	var contentParts []string

	if email.Subject.Valid && email.Subject.String != "" {
		contentParts = append(contentParts, email.Subject.String)
	}

	if email.BodyClean.Valid && email.BodyClean.String != "" {
		contentParts = append(contentParts, email.BodyClean.String)
	} else if email.BodyText.Valid && email.BodyText.String != "" {
		contentParts = append(contentParts, email.BodyText.String)
	} else if email.Snippet.Valid && email.Snippet.String != "" {
		// Fallback to snippet if no body text
		contentParts = append(contentParts, email.Snippet.String)
	}

	content := strings.Join(contentParts, "\n\n")
	normalized := interactions.NormalizeContent(content)
	if len(normalized) < interactions.MinChunkLength {
		c.logger.Debug("skipping interaction creation - content too short",
			"email_id", email.ID,
			"content_length", len(normalized))
		return nil
	}

	// Determine direction (inbound if from_address domain differs from internal domains)
	direction := inferEmailDirection(email.FromAddress)

	// Build metadata
	metadata := map[string]interface{}{
		"thread_id":    email.ThreadID,
		"from_address": email.FromAddress,
		"to_addresses": email.ToAddresses,
		"direction":    direction,
		"label_ids":    email.LabelIds,
	}
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		metadataJSON = []byte("{}")
	}

	// Sanitize text fields
	safeTitle := strings.ToValidUTF8(email.Subject.String, "")
	safePreview := interactions.ExtractPreview(normalized)

	// Upsert interaction
	savedInter, err := queries.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       companyID,
		SourceType:      string(interactions.SourceTypeGmailEmail),
		SourceRecordID:  email.ID,
		ConversationKey: pgtype.Text{String: email.ThreadID, Valid: email.ThreadID != ""},
		OccurredAt:      email.ReceivedAt,
		Title:           pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Preview:         pgtype.Text{String: safePreview, Valid: safePreview != ""},
		Metadata:        metadataJSON,
	})
	if err != nil {
		return err
	}

	// Chunk the content
	chunks := c.textChunker.Chunk(normalized, safeTitle)
	if len(chunks) == 0 {
		c.logger.Debug("no chunks created for email",
			"email_id", email.ID)
		return nil
	}

	// Save chunks and create embed jobs
	for _, chunk := range chunks {
		chunkMetaJSON := []byte("{}")

		safeContent := strings.ToValidUTF8(chunk.Content, "")

		savedChunk, err := queries.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
			InteractionID: savedInter.ID,
			CompanyID:     companyID,
			SourceType:    string(interactions.SourceTypeGmailEmail),
			OccurredAt:    email.ReceivedAt,
			ChunkIndex:    int32(chunk.ChunkIndex),
			ChunkKind:     string(chunk.ChunkKind),
			StartMs:       pgtype.Int8{}, // Not applicable for emails
			EndMs:         pgtype.Int8{}, // Not applicable for emails
			Speaker:       pgtype.Text{}, // Not applicable for emails
			Title:         pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
			Content:       safeContent,
			ContentHash:   chunk.ContentHash,
			Metadata:      chunkMetaJSON,
		})
		if err != nil {
			return err
		}

		// Create embed job for this chunk
		_, err = queries.CreateChunkJob(ctx, db.CreateChunkJobParams{
			ChunkID: savedChunk.ID,
			JobType: "embed",
		})
		if err != nil {
			return err
		}
	}

	c.logger.Debug("created interaction from email",
		"email_id", email.ID,
		"interaction_id", savedInter.ID,
		"chunks", len(chunks))

	return nil
}

// inferEmailDirection tries to determine if email is inbound or outbound
func inferEmailDirection(fromAddress string) string {
	fromDomain := extractEmailDomain(fromAddress)

	// Known internal domains - emails FROM these domains are outbound
	internalDomains := []string{"solo.io"}
	for _, domain := range internalDomains {
		if strings.HasSuffix(fromDomain, domain) {
			return "outbound"
		}
	}

	return "inbound"
}

func extractEmailDomain(email string) string {
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return ""
	}
	return strings.ToLower(parts[1])
}

// CalendarInteractionCreator creates interactions from Google Calendar events during sync
type CalendarInteractionCreator struct {
	logger      *slog.Logger
	textChunker *interactions.TextChunker
}

// NewCalendarInteractionCreator creates a new calendar interaction creator
func NewCalendarInteractionCreator(logger *slog.Logger) *CalendarInteractionCreator {
	return &CalendarInteractionCreator{
		logger:      logger,
		textChunker: interactions.NewTextChunker(),
	}
}

// CreateFromEvent creates an interaction and chunks from a saved calendar event
func (c *CalendarInteractionCreator) CreateFromEvent(
	ctx context.Context,
	queries db.Querier,
	event db.GetCalendarEventByEventIDRow,
	companyID pgtype.UUID,
) error {
	// Build content from title and description
	var contentParts []string

	if event.Title.Valid && event.Title.String != "" {
		contentParts = append(contentParts, event.Title.String)
	}

	if event.Description.Valid && event.Description.String != "" {
		contentParts = append(contentParts, event.Description.String)
	}

	content := strings.Join(contentParts, "\n\n")
	normalized := interactions.NormalizeContent(content)
	if len(normalized) < interactions.MinChunkLength {
		c.logger.Debug("skipping interaction creation - content too short",
			"event_id", event.ID,
			"content_length", len(normalized))
		return nil
	}

	// Build metadata
	metadata := map[string]interface{}{
		"event_id":     event.EventID,
		"calendar_id":  event.CalendarID,
		"location":     event.Location.String,
		"organizer":    event.OrganizerEmail.String,
		"hangout_link": event.HangoutLink.String,
		"html_link":    event.HtmlLink.String,
		"is_all_day":   event.IsAllDay,
		"status":       event.Status,
	}
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		metadataJSON = []byte("{}")
	}

	// Sanitize text fields
	safeTitle := strings.ToValidUTF8(event.Title.String, "")
	safePreview := interactions.ExtractPreview(normalized)

	// Use event_id as conversation key for recurring events
	conversationKey := event.EventID
	if event.RecurringEventID.Valid && event.RecurringEventID.String != "" {
		conversationKey = event.RecurringEventID.String
	}

	// Upsert interaction
	savedInter, err := queries.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       companyID,
		SourceType:      string(interactions.SourceTypeCalendarEvent),
		SourceRecordID:  event.ID,
		ConversationKey: pgtype.Text{String: conversationKey, Valid: true},
		OccurredAt:      event.StartTime,
		Title:           pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Preview:         pgtype.Text{String: safePreview, Valid: safePreview != ""},
		Metadata:        metadataJSON,
	})
	if err != nil {
		return err
	}

	// Chunk the content
	chunks := c.textChunker.Chunk(normalized, safeTitle)
	if len(chunks) == 0 {
		c.logger.Debug("no chunks created for event",
			"event_id", event.ID)
		return nil
	}

	// Save chunks and create embed jobs
	for _, chunk := range chunks {
		chunkMetaJSON := []byte("{}")

		safeContent := strings.ToValidUTF8(chunk.Content, "")

		savedChunk, err := queries.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
			InteractionID: savedInter.ID,
			CompanyID:     companyID,
			SourceType:    string(interactions.SourceTypeCalendarEvent),
			OccurredAt:    event.StartTime,
			ChunkIndex:    int32(chunk.ChunkIndex),
			ChunkKind:     string(chunk.ChunkKind),
			StartMs:       pgtype.Int8{}, // Not applicable for calendar events
			EndMs:         pgtype.Int8{}, // Not applicable for calendar events
			Speaker:       pgtype.Text{}, // Not applicable for calendar events
			Title:         pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
			Content:       safeContent,
			ContentHash:   chunk.ContentHash,
			Metadata:      chunkMetaJSON,
		})
		if err != nil {
			return err
		}

		// Create embed job for this chunk
		_, err = queries.CreateChunkJob(ctx, db.CreateChunkJobParams{
			ChunkID: savedChunk.ID,
			JobType: "embed",
		})
		if err != nil {
			return err
		}
	}

	c.logger.Debug("created interaction from calendar event",
		"event_id", event.ID,
		"interaction_id", savedInter.ID,
		"chunks", len(chunks))

	return nil
}
