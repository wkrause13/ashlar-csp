package slack

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
)

// Processor handles Slack event processing
type Processor struct {
	client    SlackClient
	queries   db.Querier
	logger    *slog.Logger
	userCache map[string]*User
}

// NewProcessor creates a new event processor
func NewProcessor(client SlackClient, queries db.Querier, logger *slog.Logger) *Processor {
	return &Processor{
		client:    client,
		queries:   queries,
		logger:    logger,
		userCache: make(map[string]*User),
	}
}

// ProcessMessageEvent handles a message event
func (p *Processor) ProcessMessageEvent(ctx context.Context, event Event) error {
	// Check if channel is mapped
	mapping, err := p.queries.GetSlackChannelMapping(ctx, event.Channel)
	if err != nil {
		p.logger.Debug("channel not mapped, skipping", "channel", event.Channel)
		return nil // Not an error, just skip unmapped channels
	}

	if !mapping.IsActive {
		p.logger.Debug("channel mapping inactive, skipping", "channel", event.Channel)
		return nil
	}

	// Check if thread is already ticketed
	threadTS := event.ThreadTS
	if threadTS == "" {
		threadTS = event.TS
	}

	isTicketed, err := p.queries.IsSlackThreadTicketed(ctx, db.IsSlackThreadTicketedParams{
		ChannelID: event.Channel,
		MessageTs: threadTS,
	})
	if err == nil && isTicketed {
		p.logger.Debug("thread already ticketed, skipping", "channel", event.Channel, "thread_ts", threadTS)
		return nil
	}

	// Resolve author
	author, err := p.resolveUser(ctx, event.User)
	if err != nil {
		p.logger.Warn("failed to resolve user", "user_id", event.User, "error", err)
	}

	// Parse occurred_at from event timestamp
	occurredAt := parseSlackTimestamp(event.TS)

	// Build message params
	params := db.UpsertSlackMessageParams{
		ChannelID:     event.Channel,
		MessageTs:     event.TS,
		ThreadTs:      pgtype.Text{String: event.ThreadTS, Valid: event.ThreadTS != ""},
		CompanyID:     mapping.CompanyID,
		AuthorSlackID: pgtype.Text{String: event.User, Valid: event.User != ""},
		Content:       pgtype.Text{String: event.Text, Valid: event.Text != ""},
		IsTicketed:    false,
		OccurredAt:    pgtype.Timestamptz{Time: occurredAt, Valid: true},
	}

	if author != nil {
		params.AuthorName = pgtype.Text{String: author.RealName, Valid: author.RealName != ""}
		params.AuthorEmail = pgtype.Text{String: author.Profile.Email, Valid: author.Profile.Email != ""}
		// Try to match to internal user by email
		if author.Profile.Email != "" {
			userID, err := p.queries.GetUserIDByEmail(ctx, author.Profile.Email)
			if err == nil {
				params.AuthorUserID = userID
			}
		}
	}

	// Upsert message
	savedMsg, err := p.queries.UpsertSlackMessage(ctx, params)
	if err != nil {
		return fmt.Errorf("upserting message: %w", err)
	}

	// Create interaction
	if err := p.createInteraction(ctx, savedMsg, mapping); err != nil {
		p.logger.Warn("failed to create interaction", "message_id", savedMsg.ID, "error", err)
	}

	p.logger.Debug("processed message",
		"channel", event.Channel,
		"message_ts", event.TS,
		"message_id", savedMsg.ID)

	return nil
}

// ProcessReactionEvent handles a reaction_added event
func (p *Processor) ProcessReactionEvent(ctx context.Context, event Event) error {
	// Only care about ticket emoji
	if event.Reaction != "ticket" {
		return nil
	}

	// Only process reactions on messages
	if event.Item.Type != "message" {
		return nil
	}

	channelID := event.Item.Channel
	messageTS := event.Item.TS

	// Check if channel is mapped
	_, err := p.queries.GetSlackChannelMapping(ctx, channelID)
	if err != nil {
		p.logger.Debug("channel not mapped, skipping reaction", "channel", channelID)
		return nil
	}

	// Get the parent message to find thread_ts
	msg, err := p.queries.GetSlackMessage(ctx, db.GetSlackMessageParams{
		ChannelID: channelID,
		MessageTs: messageTS,
	})
	if err != nil {
		p.logger.Debug("message not found for reaction", "channel", channelID, "message_ts", messageTS)
		return nil
	}

	// Determine thread root
	threadTS := messageTS
	if msg.ThreadTs.Valid && msg.ThreadTs.String != "" {
		threadTS = msg.ThreadTs.String
	}

	// Build conversation key
	conversationKey := fmt.Sprintf("%s:%s", channelID, threadTS)

	// Delete interactions for this thread
	if err := p.queries.DeleteSlackInteractionsByConversationKey(ctx, pgtype.Text{String: conversationKey, Valid: true}); err != nil {
		p.logger.Warn("failed to delete interactions", "conversation_key", conversationKey, "error", err)
	}

	// Mark all messages in thread as ticketed
	if err := p.queries.MarkSlackThreadTicketed(ctx, db.MarkSlackThreadTicketedParams{
		ChannelID: channelID,
		ThreadTs:  pgtype.Text{String: threadTS, Valid: true},
	}); err != nil {
		return fmt.Errorf("marking thread ticketed: %w", err)
	}

	p.logger.Info("marked thread as ticketed",
		"channel", channelID,
		"thread_ts", threadTS,
		"conversation_key", conversationKey)

	return nil
}

// resolveUser fetches user info with caching
func (p *Processor) resolveUser(ctx context.Context, userID string) (*User, error) {
	if userID == "" {
		return nil, nil
	}

	if cached, ok := p.userCache[userID]; ok {
		return cached, nil
	}

	user, err := p.client.GetUserInfo(ctx, userID)
	if err != nil {
		return nil, err
	}

	p.userCache[userID] = user
	return user, nil
}

// createInteraction creates an interaction from a saved message
func (p *Processor) createInteraction(ctx context.Context, msg db.SlackMessage, mapping db.SlackChannelMapping) error {
	if !msg.CompanyID.Valid {
		return nil
	}

	content := ""
	if msg.Content.Valid {
		content = msg.Content.String
	}

	normalized := interactions.NormalizeContent(content)
	if len(normalized) < interactions.MinChunkLength {
		return nil // Skip short messages
	}

	// Build conversation key
	threadTS := msg.MessageTs
	if msg.ThreadTs.Valid && msg.ThreadTs.String != "" {
		threadTS = msg.ThreadTs.String
	}
	conversationKey := fmt.Sprintf("%s:%s", msg.ChannelID, threadTS)

	// Build metadata
	metadata := map[string]any{
		"channel_id":      msg.ChannelID,
		"channel_name":    mapping.ChannelName.String,
		"author_slack_id": msg.AuthorSlackID.String,
		"author_name":     msg.AuthorName.String,
		"author_email":    msg.AuthorEmail.String,
		"is_thread_reply": msg.ThreadTs.Valid && msg.ThreadTs.String != "" && msg.ThreadTs.String != msg.MessageTs,
	}
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		metadataJSON = []byte("{}")
	}

	// Build title
	channelName := mapping.ChannelName.String
	if channelName == "" {
		channelName = msg.ChannelID
	}
	title := fmt.Sprintf("Slack: #%s", channelName)

	safeTitle := strings.ToValidUTF8(title, "")
	safePreview := interactions.ExtractPreview(normalized)

	// Upsert interaction
	savedInter, err := p.queries.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       msg.CompanyID,
		SourceType:      string(interactions.SourceTypeSlackMessage),
		SourceRecordID:  msg.ID,
		ConversationKey: pgtype.Text{String: conversationKey, Valid: true},
		OccurredAt:      msg.OccurredAt,
		Title:           pgtype.Text{String: safeTitle, Valid: true},
		Preview:         pgtype.Text{String: safePreview, Valid: safePreview != ""},
		Metadata:        metadataJSON,
	})
	if err != nil {
		return fmt.Errorf("upserting interaction: %w", err)
	}

	// Create chunk
	safeContent := strings.ToValidUTF8(normalized, "")
	savedChunk, err := p.queries.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
		InteractionID: savedInter.ID,
		CompanyID:     msg.CompanyID,
		SourceType:    string(interactions.SourceTypeSlackMessage),
		OccurredAt:    msg.OccurredAt,
		ChunkIndex:    0,
		ChunkKind:     string(interactions.ChunkKindFull),
		Title:         pgtype.Text{String: safeTitle, Valid: true},
		Content:       safeContent,
		ContentHash:   interactions.HashContent(normalized),
		Metadata:      []byte("{}"),
		Segments:      []byte("[]"),
	})
	if err != nil {
		return fmt.Errorf("upserting chunk: %w", err)
	}

	// Create embed job
	_, err = p.queries.CreateChunkJob(ctx, db.CreateChunkJobParams{
		ChunkID: savedChunk.ID,
		JobType: "embed",
	})
	if err != nil {
		return fmt.Errorf("creating chunk job: %w", err)
	}

	return nil
}

// parseSlackTimestamp parses a Slack timestamp (e.g., "1234567890.123456") to time.Time
func parseSlackTimestamp(ts string) time.Time {
	parts := strings.Split(ts, ".")
	if len(parts) == 0 {
		return time.Now()
	}

	seconds, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return time.Now()
	}

	var micros int64
	if len(parts) > 1 {
		micros, _ = strconv.ParseInt(parts[1], 10, 64)
	}

	return time.Unix(seconds, micros*1000)
}
