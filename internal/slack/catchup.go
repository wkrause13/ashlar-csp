package slack

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// CatchupSyncer handles periodic catch-up syncs
type CatchupSyncer struct {
	client    SlackClient
	queries   db.Querier
	logger    *slog.Logger
	processor *Processor
}

// NewCatchupSyncer creates a new catch-up syncer
func NewCatchupSyncer(client SlackClient, queries db.Querier, logger *slog.Logger) *CatchupSyncer {
	return &CatchupSyncer{
		client:    client,
		queries:   queries,
		logger:    logger,
		processor: NewProcessor(client, queries, logger),
	}
}

// Sync runs a catch-up sync for all active channels
func (s *CatchupSyncer) Sync(ctx context.Context, since time.Time) (*SyncResult, error) {
	start := time.Now()
	result := &SyncResult{}

	s.logger.Info("starting Slack catch-up sync", "since", since.Format(time.RFC3339))

	// Get all active channel mappings
	mappings, err := s.queries.ListActiveSlackChannelMappings(ctx)
	if err != nil {
		return result, fmt.Errorf("listing channel mappings: %w", err)
	}

	if len(mappings) == 0 {
		s.logger.Info("no active channel mappings found")
		return result, nil
	}

	s.logger.Info("syncing channels", "count", len(mappings))

	for _, mapping := range mappings {
		if err := s.syncChannel(ctx, mapping, since, result); err != nil {
			s.logger.Error("failed to sync channel",
				"channel_id", mapping.ChannelID,
				"channel_name", mapping.ChannelName,
				"error", err)
			result.Errors++
		}
	}

	// Update cursor
	if err := s.queries.UpdateSlackEventCursor(ctx, db.UpdateSlackEventCursorParams{
		LastEventTs:   pgtype.Timestamptz{Time: time.Now(), Valid: true},
		LastCatchUpAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}); err != nil {
		s.logger.Warn("failed to update event cursor", "error", err)
	}

	result.Duration = time.Since(start)
	s.logger.Info("catch-up sync complete",
		"messages_processed", result.MessagesProcessed,
		"messages_saved", result.MessagesSaved,
		"threads_ticketed", result.ThreadsTicketed,
		"errors", result.Errors,
		"duration", result.Duration)

	return result, nil
}

// syncChannel syncs a single channel
func (s *CatchupSyncer) syncChannel(ctx context.Context, mapping db.SlackChannelMapping, since time.Time, result *SyncResult) error {
	s.logger.Debug("syncing channel", "channel_id", mapping.ChannelID, "channel_name", mapping.ChannelName)

	// Convert since time to Slack timestamp format
	oldest := strconv.FormatInt(since.Unix(), 10)

	// Fetch messages with pagination
	var cursor string
	for {
		opts := HistoryOpts{
			Oldest: oldest,
			Cursor: cursor,
			Limit:  100,
		}

		resp, err := s.client.GetConversationHistory(ctx, mapping.ChannelID, opts)
		if err != nil {
			return fmt.Errorf("fetching history: %w", err)
		}

		for _, msg := range resp.Messages {
			result.MessagesProcessed++

			// Convert to event format for processor
			event := Event{
				Type:     "message",
				User:     msg.User,
				Text:     msg.Text,
				TS:       msg.TS,
				ThreadTS: msg.ThreadTS,
				Channel:  mapping.ChannelID,
			}

			if err := s.processor.ProcessMessageEvent(ctx, event); err != nil {
				s.logger.Warn("failed to process message", "ts", msg.TS, "error", err)
				result.Errors++
				continue
			}

			result.MessagesSaved++

			// Check for ticket emoji on parent messages
			if msg.ThreadTS == "" || msg.ThreadTS == msg.TS {
				if s.hasTicketReaction(msg.Reactions) {
					reactionEvent := Event{
						Type:     "reaction_added",
						Reaction: "ticket",
						Item: EventItem{
							Type:    "message",
							Channel: mapping.ChannelID,
							TS:      msg.TS,
						},
					}
					if err := s.processor.ProcessReactionEvent(ctx, reactionEvent); err != nil {
						s.logger.Warn("failed to process ticket reaction", "ts", msg.TS, "error", err)
					} else {
						result.ThreadsTicketed++
					}
				}
			}

			// Fetch thread replies if this is a parent message with replies
			if msg.ReplyCount > 0 && (msg.ThreadTS == "" || msg.ThreadTS == msg.TS) {
				if err := s.syncThreadReplies(ctx, mapping.ChannelID, msg.TS, result); err != nil {
					s.logger.Warn("failed to sync thread replies", "thread_ts", msg.TS, "error", err)
				}
			}
		}

		if !resp.HasMore || resp.ResponseMetadata.NextCursor == "" {
			break
		}
		cursor = resp.ResponseMetadata.NextCursor

		// Rate limiting
		time.Sleep(100 * time.Millisecond)
	}

	return nil
}

// syncThreadReplies fetches and processes thread replies
func (s *CatchupSyncer) syncThreadReplies(ctx context.Context, channelID, threadTS string, result *SyncResult) error {
	resp, err := s.client.GetConversationReplies(ctx, channelID, threadTS)
	if err != nil {
		return err
	}

	for _, msg := range resp.Messages {
		// Skip the parent message (already processed)
		if msg.TS == threadTS {
			continue
		}

		result.MessagesProcessed++

		event := Event{
			Type:     "message",
			User:     msg.User,
			Text:     msg.Text,
			TS:       msg.TS,
			ThreadTS: threadTS,
			Channel:  channelID,
		}

		if err := s.processor.ProcessMessageEvent(ctx, event); err != nil {
			s.logger.Warn("failed to process thread reply", "ts", msg.TS, "error", err)
			result.Errors++
			continue
		}

		result.MessagesSaved++
	}

	return nil
}

// hasTicketReaction checks if reactions include :ticket:
func (s *CatchupSyncer) hasTicketReaction(reactions []Reaction) bool {
	for _, r := range reactions {
		if r.Name == "ticket" {
			return true
		}
	}
	return false
}
