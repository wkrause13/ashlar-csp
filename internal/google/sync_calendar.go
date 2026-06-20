package google

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// CalendarSyncer handles syncing Google Calendar events to the database
type CalendarSyncer struct {
	queries            db.Querier
	oauthClient        *OAuthClient
	logger             *slog.Logger
	domainLookup       *DomainLookup
	interactionCreator *CalendarInteractionCreator
	// userDomain is the domain of the integration's connected_email. It is
	// excluded from company-domain matching so an event with the user and an
	// external attendee is attributed to the external company.
	userDomain string
}

// NewCalendarSyncer creates a new Calendar syncer
func NewCalendarSyncer(queries db.Querier, oauthClient *OAuthClient, logger *slog.Logger) *CalendarSyncer {
	return &CalendarSyncer{
		queries:            queries,
		oauthClient:        oauthClient,
		logger:             logger,
		interactionCreator: NewCalendarInteractionCreator(logger),
	}
}

// CalendarSyncResult contains the results of a calendar sync operation
type CalendarSyncResult struct {
	EventsProcessed  int
	EventsSaved      int
	EventsFiltered   int
	EventsCanceled   int
	EventsReconciled int
	Errors           int
	NewSyncToken     string
}

// eventOutcome represents the result of processing a single event
type eventOutcome int

const (
	outcomeFiltered eventOutcome = iota // Event didn't match any company
	outcomeSaved                        // Event was saved successfully
	outcomeCanceled                     // Event was marked as canceled
)

const googleCalendarStatusCancelled = "cancelled" //nolint:misspell // Google Calendar API uses this spelling.

func isCancelledCalendarEventStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case googleCalendarStatusCancelled, "canceled":
		return true
	default:
		return false
	}
}

func calendarSyncWindow(now time.Time) (time.Time, time.Time) {
	return now.AddDate(0, 0, -30), now.AddDate(1, 0, 0)
}

// SyncIntegration syncs Calendar for a specific integration
func (s *CalendarSyncer) SyncIntegration(ctx context.Context, integration db.GoogleIntegration) (*CalendarSyncResult, error) {
	s.logger.Info("starting Calendar sync",
		"email", integration.ConnectedEmail,
		"has_sync_token", integration.CalendarSyncToken.Valid)

	// Build domain lookup
	var err error
	s.domainLookup, err = NewDomainLookup(ctx, s.queries, s.logger)
	if err != nil {
		return nil, fmt.Errorf("building domain lookup: %w", err)
	}

	s.userDomain = ExtractDomain(integration.ConnectedEmail)

	s.logger.Info("loaded company domains",
		"domains", s.domainLookup.DomainCount(),
		"companies", s.domainLookup.CompanyCount())

	if s.domainLookup.DomainCount() == 0 {
		s.logger.Warn("no company domains configured - no events will be synced")
		return &CalendarSyncResult{}, nil
	}

	// Check if access token needs refresh
	if time.Now().After(integration.TokenExpiry.Time) {
		s.logger.Info("refreshing access token")
		tokenResp, err := s.oauthClient.RefreshAccessToken(ctx, integration.RefreshToken)
		if err != nil {
			return nil, fmt.Errorf("refreshing access token: %w", err)
		}

		// Update tokens in database
		expiry := CalculateExpiry(tokenResp.ExpiresIn)
		integration, err = s.queries.UpdateGoogleIntegrationTokens(ctx, db.UpdateGoogleIntegrationTokensParams{
			ID:           integration.ID,
			AccessToken:  tokenResp.AccessToken,
			RefreshToken: tokenResp.RefreshToken,
			TokenExpiry:  pgtype.Timestamptz{Time: expiry, Valid: true},
		})
		if err != nil {
			return nil, fmt.Errorf("updating tokens: %w", err)
		}
	}

	// Create Calendar client with current access token
	calendarClient := NewCalendarClient(integration.AccessToken)

	// Sync the primary calendar
	result, err := s.syncCalendar(ctx, calendarClient, integration, "primary")
	if err != nil {
		// Record the error using a detached context: ctx may already be
		// canceled (per-integration timeout), which would otherwise abort this
		// status write and lose the failure.
		writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		_ = s.queries.UpdateCalendarSyncError(writeCtx, db.UpdateCalendarSyncErrorParams{
			ID:                integration.ID,
			CalendarSyncError: pgtype.Text{String: err.Error(), Valid: true},
		})
		cancel()
		return result, err
	}

	// Update sync cursor if we have a new token (also sets status to success)
	if result.NewSyncToken != "" {
		err = s.queries.UpdateCalendarSyncCursor(ctx, db.UpdateCalendarSyncCursorParams{
			ID:                integration.ID,
			CalendarSyncToken: pgtype.Text{String: result.NewSyncToken, Valid: true},
		})
		if err != nil {
			s.logger.Error("failed to update sync cursor", "error", err)
		}
	} else {
		// Still update the last sync timestamp even without a new token
		err = s.queries.UpdateCalendarLastSyncAt(ctx, integration.ID)
		if err != nil {
			s.logger.Error("failed to update last sync timestamp", "error", err)
		}
	}

	s.logger.Info("Calendar sync complete",
		"email", integration.ConnectedEmail,
		"processed", result.EventsProcessed,
		"saved", result.EventsSaved,
		"filtered", result.EventsFiltered,
		"canceled", result.EventsCanceled,
		"reconciled", result.EventsReconciled,
		"errors", result.Errors)

	return result, nil
}

// syncCalendar syncs events from a specific calendar
func (s *CalendarSyncer) syncCalendar(ctx context.Context, client *CalendarClient, integration db.GoogleIntegration, calendarID string) (*CalendarSyncResult, error) {
	result := &CalendarSyncResult{}

	// Determine if this is initial or incremental sync
	var syncToken string
	if integration.CalendarSyncToken.Valid {
		syncToken = integration.CalendarSyncToken.String
	}

	var pageToken string
	for {
		// List events
		listResp, err := client.ListEvents(ctx, calendarID, syncToken, pageToken)
		if err != nil {
			// Sync token may be invalid - fall back to full sync
			if syncToken != "" && (strings.Contains(err.Error(), "410") || strings.Contains(err.Error(), "fullSyncRequired")) {
				s.logger.Warn("sync token expired, performing full sync")
				syncToken = ""
				continue
			}
			return result, fmt.Errorf("listing events: %w", err)
		}

		// Process each event
		for _, event := range listResp.Items {
			result.EventsProcessed++

			outcome, err := s.processEvent(ctx, integration.ID, calendarID, &event)
			if err != nil {
				s.logger.Error("failed to process event", "id", event.ID, "error", err)
				result.Errors++
				continue
			}

			switch outcome {
			case outcomeSaved:
				result.EventsSaved++
			case outcomeCanceled:
				result.EventsCanceled++
			case outcomeFiltered:
				// Will be calculated at the end
			}
		}

		// Check for more pages
		if listResp.NextPageToken == "" {
			// Store the sync token for next time
			result.NewSyncToken = listResp.NextSyncToken
			break
		}
		pageToken = listResp.NextPageToken
	}

	windowStart, windowEnd := calendarSyncWindow(time.Now())
	reconciled, err := s.reconcileActiveCalendarWindow(ctx, client, integration.ID, calendarID, windowStart, windowEnd)
	if err != nil {
		return result, fmt.Errorf("reconciling active calendar window: %w", err)
	}
	result.EventsReconciled += reconciled

	// Calculate filtered count (events without matching company domains)
	result.EventsFiltered = result.EventsProcessed - result.EventsSaved - result.EventsCanceled - result.Errors

	return result, nil
}

// processEvent processes a single calendar event
func (s *CalendarSyncer) processEvent(ctx context.Context, integrationID pgtype.UUID, calendarID string, event *Event) (eventOutcome, error) {
	// Handle canceled events
	if isCancelledCalendarEventStatus(event.Status) {
		cancelledIDs, err := s.queries.MarkCalendarEventCancelledReturningIDs(ctx, db.MarkCalendarEventCancelledReturningIDsParams{
			IntegrationID: integrationID,
			EventID:       event.ID,
		})
		if err != nil {
			return outcomeCanceled, fmt.Errorf("marking event canceled: %w", err)
		}
		if err := s.retireCalendarEventDerivedData(ctx, cancelledIDs); err != nil {
			return outcomeCanceled, err
		}
		s.logger.Debug("marked event canceled",
			"id", event.ID,
			"rows", len(cancelledIDs))
		return outcomeCanceled, nil
	}

	// Parse the event
	parsed, err := ParseEvent(event, calendarID)
	if err != nil {
		return outcomeFiltered, fmt.Errorf("parsing event: %w", err)
	}

	// Extract external attendee domains
	externalDomains := ExtractExternalAttendeeDomains(parsed)

	// Check if any external attendee domain matches a company. The
	// integration's own domain is excluded so events between the user and an
	// external party are always attributed to the external company. Title is
	// passed in so a domain shared between two accounts (e.g. a consulting
	// firm appearing in multiple customers' meetings) can be disambiguated
	// when the event title names one of the candidates.
	companyID := s.domainLookup.FindCompanyByDomainsAndTitle(externalDomains, s.userDomain, parsed.Title)
	if companyID == nil {
		// No matching company - skip this event
		return outcomeFiltered, nil
	}

	// Convert attendees to JSON
	attendeesJSON, err := json.Marshal(parsed.Attendees)
	if err != nil {
		return outcomeFiltered, fmt.Errorf("marshaling attendees: %w", err)
	}

	// Save the event
	_, err = s.queries.UpsertCalendarEvent(ctx, db.UpsertCalendarEventParams{
		IntegrationID:        integrationID,
		EventID:              parsed.EventID,
		CalendarID:           parsed.CalendarID,
		Title:                pgtype.Text{String: parsed.Title, Valid: parsed.Title != ""},
		Description:          pgtype.Text{String: parsed.Description, Valid: parsed.Description != ""},
		Location:             pgtype.Text{String: parsed.Location, Valid: parsed.Location != ""},
		StartTime:            pgtype.Timestamptz{Time: parsed.StartTime, Valid: !parsed.StartTime.IsZero()},
		EndTime:              pgtype.Timestamptz{Time: parsed.EndTime, Valid: !parsed.EndTime.IsZero()},
		IsAllDay:             parsed.IsAllDay,
		Timezone:             pgtype.Text{String: parsed.Timezone, Valid: parsed.Timezone != ""},
		Recurrence:           parsed.Recurrence,
		RecurringEventID:     pgtype.Text{String: parsed.RecurringEventID, Valid: parsed.RecurringEventID != ""},
		Attendees:            attendeesJSON,
		OrganizerEmail:       pgtype.Text{String: parsed.OrganizerEmail, Valid: parsed.OrganizerEmail != ""},
		OrganizerDisplayName: pgtype.Text{String: parsed.OrganizerDisplayName, Valid: parsed.OrganizerDisplayName != ""},
		Status:               parsed.Status,
		HtmlLink:             pgtype.Text{String: parsed.HTMLLink, Valid: parsed.HTMLLink != ""},
		HangoutLink:          pgtype.Text{String: parsed.HangoutLink, Valid: parsed.HangoutLink != ""},
		Visibility:           pgtype.Text{String: parsed.Visibility, Valid: parsed.Visibility != ""},
		Transparency:         pgtype.Text{String: parsed.Transparency, Valid: parsed.Transparency != ""},
		GoogleCreatedAt:      pgtype.Timestamptz{Time: parsed.GoogleCreatedAt, Valid: !parsed.GoogleCreatedAt.IsZero()},
		GoogleUpdatedAt:      pgtype.Timestamptz{Time: parsed.GoogleUpdatedAt, Valid: !parsed.GoogleUpdatedAt.IsZero()},
	})
	if err != nil {
		return outcomeFiltered, fmt.Errorf("upserting event: %w", err)
	}

	// Link event to company
	savedEvent, err := s.queries.GetCalendarEventByEventID(ctx, db.GetCalendarEventByEventIDParams{
		IntegrationID: integrationID,
		CalendarID:    parsed.CalendarID,
		EventID:       parsed.EventID,
	})
	if err != nil {
		return outcomeFiltered, fmt.Errorf("fetching saved event: %w", err)
	}

	err = s.queries.LinkCalendarEventToCompany(ctx, db.LinkCalendarEventToCompanyParams{
		ID:        savedEvent.ID,
		CompanyID: *companyID,
	})
	if err != nil {
		return outcomeFiltered, fmt.Errorf("linking event to company: %w", err)
	}

	// Save attendees and link to end users
	// HIGH PRIORITY FIX: Attendee save failures now fail the event save
	if err := s.saveEventAttendees(ctx, savedEvent.ID, parsed.Attendees, *companyID); err != nil {
		return outcomeFiltered, fmt.Errorf("saving attendees: %w", err)
	}

	// Create interaction job first (ensures we can retry if inline creation fails)
	_, jobErr := s.queries.CreateInteractionJob(ctx, db.CreateInteractionJobParams{
		SourceType:     "calendar_event",
		SourceRecordID: savedEvent.ID,
		CompanyID:      *companyID,
	})
	if jobErr != nil {
		s.logger.Warn("failed to create interaction job",
			"event_id", savedEvent.ID,
			"error", jobErr)
	}

	// Try inline creation
	if err := s.interactionCreator.CreateFromEvent(ctx, s.queries, savedEvent, *companyID); err != nil {
		s.logger.Warn("failed to create interaction for event",
			"event_id", savedEvent.ID,
			"error", err)
		// Mark job as failed for retry
		_ = s.queries.FailInteractionJob(ctx, db.FailInteractionJobParams{
			SourceType:     "calendar_event",
			SourceRecordID: savedEvent.ID,
			LastError:      pgtype.Text{String: err.Error(), Valid: true},
		})
	} else {
		// Mark job as completed
		_ = s.queries.CompleteInteractionJob(ctx, db.CompleteInteractionJobParams{
			SourceType:     "calendar_event",
			SourceRecordID: savedEvent.ID,
		})
	}

	s.logger.Debug("saved event",
		"title", parsed.Title,
		"start", parsed.StartTime,
		"attendees", len(parsed.Attendees),
		"company", s.domainLookup.GetCompanyName(*companyID))

	return outcomeSaved, nil
}

func (s *CalendarSyncer) reconcileActiveCalendarWindow(
	ctx context.Context,
	client *CalendarClient,
	integrationID pgtype.UUID,
	calendarID string,
	windowStart time.Time,
	windowEnd time.Time,
) (int, error) {
	activeEventIDs, err := s.fetchActiveCalendarEventIDs(ctx, client, calendarID, windowStart, windowEnd)
	if err != nil {
		return 0, err
	}

	cancelledIDs, err := s.queries.MarkMissingCalendarEventsCancelled(ctx, db.MarkMissingCalendarEventsCancelledParams{
		IntegrationID:  integrationID,
		CalendarID:     calendarID,
		WindowStart:    pgtype.Timestamptz{Time: windowStart, Valid: true},
		WindowEnd:      pgtype.Timestamptz{Time: windowEnd, Valid: true},
		ActiveEventIds: activeEventIDs,
	})
	if err != nil {
		return 0, fmt.Errorf("marking missing calendar events canceled: %w", err)
	}

	if err := s.retireCalendarEventDerivedData(ctx, cancelledIDs); err != nil {
		return 0, err
	}

	if len(cancelledIDs) > 0 {
		s.logger.Info("reconciled stale calendar events",
			"calendar_id", calendarID,
			"canceled_count", len(cancelledIDs))
	}

	return len(cancelledIDs), nil
}

func (s *CalendarSyncer) fetchActiveCalendarEventIDs(
	ctx context.Context,
	client *CalendarClient,
	calendarID string,
	windowStart time.Time,
	windowEnd time.Time,
) ([]string, error) {
	seen := make(map[string]struct{})
	var pageToken string

	for {
		listResp, err := client.ListEventsWindow(ctx, calendarID, windowStart, windowEnd, pageToken)
		if err != nil {
			return nil, fmt.Errorf("listing active calendar events: %w", err)
		}

		for _, event := range listResp.Items {
			if event.ID == "" || isCancelledCalendarEventStatus(event.Status) {
				continue
			}
			seen[event.ID] = struct{}{}
		}

		if listResp.NextPageToken == "" {
			break
		}
		pageToken = listResp.NextPageToken
	}

	activeEventIDs := make([]string, 0, len(seen))
	for eventID := range seen {
		activeEventIDs = append(activeEventIDs, eventID)
	}
	sort.Strings(activeEventIDs)
	return activeEventIDs, nil
}

func (s *CalendarSyncer) retireCalendarEventDerivedData(ctx context.Context, eventIDs []pgtype.UUID) error {
	if len(eventIDs) == 0 {
		return nil
	}

	if err := s.queries.DeleteInteractionJobsForCalendarEvents(ctx, eventIDs); err != nil {
		return fmt.Errorf("deleting calendar event interaction jobs: %w", err)
	}
	if err := s.queries.DeleteInteractionsForCalendarEvents(ctx, eventIDs); err != nil {
		return fmt.Errorf("deleting calendar event interactions: %w", err)
	}
	return nil
}

// saveEventAttendees saves calendar event attendees and links them to end users
func (s *CalendarSyncer) saveEventAttendees(ctx context.Context, eventID pgtype.UUID, attendees []AttendeeInfo, companyID pgtype.UUID) error {
	var saveErrors []error

	for _, attendee := range attendees {
		if attendee.Email == "" {
			continue
		}

		// Try to find matching end user by email
		var endUserID pgtype.UUID

		// First try to find by email and company
		endUser, err := s.queries.GetEndUserByEmailAndCompany(ctx, db.GetEndUserByEmailAndCompanyParams{
			Lower:     attendee.Email,
			CompanyID: companyID,
		})
		if err == nil {
			endUserID = endUser.ID
		} else {
			// Try just by email
			endUser, err := s.queries.GetEndUserByEmail(ctx, attendee.Email)
			if err == nil {
				endUserID = endUser.ID
			}
		}

		_, err = s.queries.UpsertCalendarEventAttendee(ctx, db.UpsertCalendarEventAttendeeParams{
			EventID:        eventID,
			Email:          attendee.Email,
			DisplayName:    pgtype.Text{String: attendee.DisplayName, Valid: attendee.DisplayName != ""},
			ResponseStatus: pgtype.Text{String: attendee.ResponseStatus, Valid: attendee.ResponseStatus != ""},
			IsOrganizer:    attendee.Organizer,
			IsSelf:         attendee.Self,
			EndUserID:      endUserID,
		})
		if err != nil {
			s.logger.Error("failed to save event attendee",
				"email", attendee.Email,
				"error", err)
			saveErrors = append(saveErrors, err)
		}
	}

	// Fail the event save if any attendees failed to save
	if len(saveErrors) > 0 {
		return fmt.Errorf("failed to save %d attendees", len(saveErrors))
	}

	return nil
}
