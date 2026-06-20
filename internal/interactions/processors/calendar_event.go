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

// CalendarEventProcessor processes google_calendar_events into interactions
type CalendarEventProcessor struct {
	*BaseProcessor
}

// NewCalendarEventProcessor creates a new calendar event processor
func NewCalendarEventProcessor(pool *pgxpool.Pool, logger *slog.Logger) *CalendarEventProcessor {
	return &CalendarEventProcessor{
		BaseProcessor: NewBaseProcessorWithPool(pool, logger),
	}
}

// SourceType returns the source type
func (p *CalendarEventProcessor) SourceType() interactions.SourceType {
	return interactions.SourceTypeCalendarEvent
}

// Count returns the total number of records to process
func (p *CalendarEventProcessor) Count(ctx context.Context, opts interactions.ProcessOptions) (int, error) {
	params := ConvertProcessOptions(opts)
	count, err := p.GetStore().CountCalendarEventsForBackfill(ctx, db.CountCalendarEventsForBackfillParams{
		Column1: params.CompanyID,
		Column2: params.Since,
	})
	if err != nil {
		return 0, err
	}
	return int(count), nil
}

// ProcessBatch processes a batch of calendar events
func (p *CalendarEventProcessor) ProcessBatch(ctx context.Context, opts interactions.ProcessOptions) (*interactions.SourceResult, error) {
	result := &interactions.SourceResult{
		SourceType: interactions.SourceTypeCalendarEvent,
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

	events, err := p.GetStore().ListCalendarEventsForBackfill(ctx, db.ListCalendarEventsForBackfillParams{
		Column1: params.CompanyID,
		Column2: params.Since,
		Limit:   limit,
		Offset:  offset,
	})
	if err != nil {
		return result, fmt.Errorf("fetching events: %w", err)
	}

	if err := p.GetStore().WithinTx(ctx, func(ctx context.Context, tx InteractionTx) error {
		for i, event := range events {
			result.RecordsProcessed++

			savepointName := fmt.Sprintf("sp_%d", i)
			if _, err := tx.Exec(ctx, "SAVEPOINT "+savepointName); err != nil {
				p.GetLogger().Error("failed to create savepoint", "error", err)
				result.Errors++
				continue
			}

			if err := p.processOne(ctx, tx, event, result); err != nil {
				p.GetLogger().Warn("failed to process calendar event",
					"id", event.ID,
					"event_id", event.EventID,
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
		return result, fmt.Errorf("processing calendar events: %w", err)
	}

	return result, nil
}

// CalendarAttendee represents an attendee in the JSONB
type CalendarAttendee struct {
	Email          string `json:"email"`
	DisplayName    string `json:"displayName"`
	ResponseStatus string `json:"responseStatus"`
	Organizer      bool   `json:"organizer"`
}

func (p *CalendarEventProcessor) processOne(
	ctx context.Context,
	w InteractionWriter,
	event db.ListCalendarEventsForBackfillRow,
	result *interactions.SourceResult,
) error {
	// Build content from title, description, and location
	var contentParts []string

	if event.Title.Valid && event.Title.String != "" {
		contentParts = append(contentParts, event.Title.String)
	}

	if event.Description.Valid && event.Description.String != "" {
		contentParts = append(contentParts, event.Description.String)
	}

	if event.Location.Valid && event.Location.String != "" {
		contentParts = append(contentParts, "Location: "+event.Location.String)
	}

	content := strings.Join(contentParts, "\n\n")
	normalized := interactions.NormalizeContent(content)

	// For calendar events, we create the interaction even if content is minimal
	// since the meeting itself is valuable metadata
	if len(normalized) < interactions.MinChunkLength {
		// Use title as minimal content
		normalized = event.Title.String
		if len(normalized) < interactions.MinChunkLength {
			result.SkippedEmptyContent++
			return nil
		}
	}

	// Parse attendees for metadata
	var attendees []CalendarAttendee
	attendeeCount := 0
	if len(event.Attendees) > 0 {
		if err := json.Unmarshal(event.Attendees, &attendees); err == nil {
			attendeeCount = len(attendees)
		}
	}

	// Get meeting link
	meetingLink := ""
	if event.HangoutLink.Valid && event.HangoutLink.String != "" {
		meetingLink = event.HangoutLink.String
	}

	// Build interaction
	inter := &interactions.Interaction{
		CompanyID:       event.CompanyID,
		SourceType:      interactions.SourceTypeCalendarEvent,
		SourceRecordID:  event.ID,
		ConversationKey: event.EventID,
		OccurredAt:      event.StartTime.Time,
		Title:           event.Title.String,
		Preview:         interactions.ExtractPreview(normalized),
		Metadata: map[string]interface{}{
			"event_id":        event.EventID,
			"calendar_id":     event.CalendarID,
			"location":        event.Location.String,
			"organizer_email": event.OrganizerEmail.String,
			"attendee_count":  attendeeCount,
			"meeting_link":    meetingLink,
			"status":          event.Status,
			"is_all_day":      event.IsAllDay,
		},
	}

	// Calendar events are typically single chunks
	chunks := []interactions.ChunkData{{
		ChunkIndex:  0,
		ChunkKind:   interactions.ChunkKindFull,
		Content:     normalized,
		ContentHash: interactions.HashContent(normalized),
	}}

	return p.SaveInteractionWithChunks(ctx, w, inter, chunks, result)
}
