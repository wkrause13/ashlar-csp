package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/schema"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/db"
)

// Ensure docs package is imported for swagger annotations
var _ = docs.ErrorResponse{}

// ActivityResponse represents an activity for the API
type ActivityResponse struct {
	ID              string                 `json:"id"`
	Type            string                 `json:"type"`
	SourceType      string                 `json:"sourceType,omitempty"`
	SourceRecordID  *string                `json:"sourceRecordId,omitempty"`
	ConversationKey *string                `json:"conversationKey,omitempty"`
	Title           string                 `json:"title"`
	Description     *string                `json:"description"`
	Timestamp       time.Time              `json:"timestamp"`      // Current sort timestamp
	OccurredAt      time.Time              `json:"occurredAt"`     // Original creation time
	LastActivityAt  time.Time              `json:"lastActivityAt"` // Latest comment/activity
	ContactID       *string                `json:"contactId"`
	ContactName     *string                `json:"contactName"`
	UserID          *string                `json:"userId"`
	UserName        *string                `json:"userName"`
	Metadata        map[string]interface{} `json:"metadata"`
	Pinned          bool                   `json:"pinned"`
	// Recurrence fields for calendar events
	IsRecurring       *bool   `json:"isRecurring,omitempty"`
	RecurrenceCadence *string `json:"recurrenceCadence,omitempty"`
	RecurringEventID  *string `json:"recurringEventId,omitempty"`
}

// ActivitiesResponse is the response for the activities endpoint with cursor pagination
type ActivitiesResponse struct {
	Activities []ActivityResponse `json:"activities"`
	NextCursor string             `json:"nextCursor,omitempty"`
	TotalCount int                `json:"totalCount"`
	HasMore    bool               `json:"hasMore"`
}

// ActivitiesQueryParams represents query parameters for activities endpoint
type ActivitiesQueryParams struct {
	Types      []string `schema:"type,omitempty"`
	ContactIDs []string `schema:"contactId,omitempty"`
	UserIDs    []string `schema:"userId,omitempty"`
	DateFrom   string   `schema:"dateFrom,omitempty"`
	DateTo     string   `schema:"dateTo,omitempty"`
	SortBy     string   `schema:"sortBy,omitempty"`
	Cursor     string   `schema:"cursor,omitempty"`
	Limit      int      `schema:"limit,omitempty"`
	Search     string   `schema:"search,omitempty"`     // Search query
	SearchMode string   `schema:"searchMode,omitempty"` // Search mode: hybrid (default), exact, semantic
}

// DefaultLimit is the default page size
const DefaultLimit = 20

// MaxLimit is the maximum page size
const MaxLimit = 100

// typePriority defines priority for relevance sorting (lower = higher priority)
var typePriority = map[string]int{
	// Legacy types
	"meeting": 1,
	"call":    2,
	"email":   3,
	"ticket":  4,
	"slack":   5,
	"note":    6,
	"deploy":  7,
	// Backend source types
	"calendar_event":  1,
	"gong_call":       2,
	"gmail_email":     3,
	"zendesk_ticket":  4,
	"zendesk_comment": 5,
	"activity_log":    6,
	"github_issue":    7,
}

// getTypePriority returns the priority for an activity type, defaulting to lowest
func getTypePriority(activityType string) int {
	if p, ok := typePriority[activityType]; ok {
		return p
	}
	return 999 // Unknown types are lowest priority
}

// parseCSVList splits a comma-separated string into a slice, trimming whitespace
func parseCSVList(csv string) []string {
	if csv == "" {
		return nil
	}
	parts := strings.Split(csv, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

// encodeCSVList joins a slice into a comma-separated string
func encodeCSVList(items []string) string {
	return strings.Join(items, ",")
}

// handleListCompanyActivities returns activities for a company with advanced filtering and sorting
// GET /api/companies/{id}/activities/list
// Supports:
// - Filter by activity type(s) (e.g., ?type=email&type=meeting)
// - Filter by contact ID(s)
// - Filter by user ID(s)
// - Date range filtering (dateFrom, dateTo)
// - Sorting: newest, oldest, relevant, contact
// - Cursor-based pagination
//
//	@Summary		List company activities (advanced)
//	@Description	Returns activities for a company with advanced filtering, sorting, and cursor-based pagination. Supports filtering by activity type, contact, user, date range, and search.
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id			path		string		true	"Company UUID"
//	@Param			type		query		[]string	false	"Filter by activity type(s): email, meeting, call, ticket, github_issue, note"
//	@Param			contactId	query		[]string	false	"Filter by contact ID(s)"
//	@Param			userId		query		[]string	false	"Filter by user ID(s)"
//	@Param			dateFrom	query		string		false	"Filter activities from this date (RFC3339)"
//	@Param			dateTo		query		string		false	"Filter activities to this date (RFC3339)"
//	@Param			sortBy		query		string		false	"Sort order: updated, created, relevant, contact"	default(updated)
//	@Param			cursor		query		string		false	"Pagination cursor"
//	@Param			limit		query		int			false	"Page size (max 100)"								default(20)
//	@Param			search		query		string		false	"Search query"
//	@Param			searchMode	query		string		false	"Search mode: hybrid, exact, semantic"				default(hybrid)
//	@Success		200			{object}	ActivitiesResponse
//	@Failure		400			{object}	docs.ErrorResponse	"Invalid company ID or parameters"
//	@Failure		401			{object}	docs.ErrorResponse
//	@Failure		500			{object}	docs.ErrorResponse
//	@Router			/companies/{id}/activities [get]
func (s *Server) handleListCompanyActivities(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get company ID from URL
	id := r.PathValue("id")
	companyID, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid company ID")
		return
	}

	// Parse query parameters
	var qp ActivitiesQueryParams
	if err := schema.NewDecoder().Decode(&qp, r.URL.Query()); err != nil {
		s.logger.Warn("failed to decode query params", "error", err)
		// Continue with defaults on decode error
	}

	// Set default limit
	if qp.Limit <= 0 {
		qp.Limit = DefaultLimit
	}
	if qp.Limit > MaxLimit {
		qp.Limit = MaxLimit
	}

	// Set default sort
	if qp.SortBy == "" {
		qp.SortBy = "newest"
	}

	// Validate sort by
	validSorts := map[string]bool{
		"updated":  true,
		"created":  true,
		"relevant": true,
		"contact":  true,
		"newest":   true, // Kept for backward compatibility
	}
	if !validSorts[qp.SortBy] {
		qp.SortBy = "updated"
	}

	// Parse search mode (default to hybrid)
	searchMode := SearchModeHybrid
	switch qp.SearchMode {
	case "exact":
		searchMode = SearchModeExact
	case "semantic":
		searchMode = SearchModeSemantic
	case "hybrid", "":
		searchMode = SearchModeHybrid
	default:
		s.logger.Warn("invalid search mode, using hybrid", "mode", qp.SearchMode)
	}

	// If search query provided, perform search to get matching record IDs
	var searchFilter *SearchFilter
	searchQuery := strings.TrimSpace(qp.Search)
	if searchQuery != "" && len(searchQuery) >= 2 {
		searchFilter, err = s.performSearch(ctx, companyID, searchQuery, qp.Types, searchMode)
		if err != nil {
			s.logger.Warn("search failed, falling back to unfiltered results", "error", err, "mode", searchMode)
			// Continue without search filter on error
			searchFilter = nil
		}

		// If search returned no results, return empty response
		if searchFilter != nil && len(searchFilter.RecordsByType) == 0 {
			s.jsonResponse(w, http.StatusOK, ActivitiesResponse{
				Activities: []ActivityResponse{},
				NextCursor: "",
				TotalCount: 0,
				HasMore:    false,
			})
			return
		}

		// When search is active, default to relevance sorting (unless user explicitly chose another sort)
		// This ensures best matches appear first
		if qp.SortBy == "newest" || qp.SortBy == "updated" {
			qp.SortBy = "relevant"
		}
	}

	// Build database query with filters and sorting
	activities, nextCursor, totalCount, err := s.queryActivitiesWithSearch(
		ctx,
		companyID,
		qp.Types,
		qp.ContactIDs,
		qp.UserIDs,
		qp.DateFrom,
		qp.DateTo,
		qp.SortBy,
		qp.Cursor,
		qp.Limit,
		searchFilter,
	)
	if err != nil {
		s.logger.Error("failed to query activities", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to query activities")
		return
	}

	// Build response
	response := ActivitiesResponse{
		Activities: activities,
		NextCursor: nextCursor,
		TotalCount: totalCount,
		HasMore:    nextCursor != "",
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleGetCompanyActivities returns activities (emails + calendar events) for a company
// GET /api/companies/{id}/activities
// Supports full-text search via the "search" query parameter for all activity types
func (s *Server) handleGetCompanyActivities(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse limit and offset
	limit := 50
	offset := 0
	searchQuery := r.URL.Query().Get("search")
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	// Parse UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid company ID")
		return
	}

	// Validate search query length
	useSearch := searchQuery != "" && len(searchQuery) <= MaxSearchQueryLength

	// Fetch emails for this company - use FTS if search is provided
	var emails []db.ListGmailEmailsByCompanyRow
	var emailSearchResults []db.SearchGmailEmailsByCompanyRow
	if useSearch {
		emailSearchResults, err = s.queries.SearchGmailEmailsByCompany(ctx, db.SearchGmailEmailsByCompanyParams{
			CompanyID:          uuid,
			WebsearchToTsquery: searchQuery,
			Limit:              int32(limit),
			Offset:             int32(offset),
		})
		if err != nil {
			s.logger.Error("failed to search emails", "error", err)
			emailSearchResults = nil
		}
	} else {
		emails, err = s.queries.ListGmailEmailsByCompany(ctx, db.ListGmailEmailsByCompanyParams{
			CompanyID: uuid,
			Limit:     int32(limit),
			Offset:    int32(offset),
		})
		if err != nil {
			s.logger.Error("failed to fetch emails", "error", err)
			emails = nil
		}
	}

	// Fetch calendar events for this company - use FTS if search is provided
	var events []db.ListCalendarEventsByCompanyRow
	var eventSearchResults []db.SearchCalendarEventsByCompanyRow
	if useSearch {
		eventSearchResults, err = s.queries.SearchCalendarEventsByCompany(ctx, db.SearchCalendarEventsByCompanyParams{
			CompanyID:          uuid,
			WebsearchToTsquery: searchQuery,
			Limit:              int32(limit),
			Offset:             int32(offset),
		})
		if err != nil {
			s.logger.Error("failed to search calendar events", "error", err)
			eventSearchResults = nil
		}
	} else {
		events, err = s.queries.ListCalendarEventsByCompany(ctx, db.ListCalendarEventsByCompanyParams{
			CompanyID: uuid,
			Limit:     int32(limit),
			Offset:    int32(offset),
		})
		if err != nil {
			s.logger.Error("failed to fetch calendar events", "error", err)
			events = nil
		}
	}

	// Fetch tickets for this company - use FTS if search is provided
	var tickets []db.ListTicketsByCompanyRow
	var ticketSearchResults []db.SearchTicketsByCompanyRow
	if useSearch {
		ticketSearchResults, err = s.queries.SearchTicketsByCompany(ctx, db.SearchTicketsByCompanyParams{
			CompanyID:          uuid,
			WebsearchToTsquery: searchQuery,
			Limit:              int32(limit),
			Offset:             int32(offset),
		})
		if err != nil {
			s.logger.Error("failed to search tickets", "error", err)
			ticketSearchResults = nil
		}
	} else {
		tickets, err = s.queries.ListTicketsByCompany(ctx, db.ListTicketsByCompanyParams{
			CompanyID: uuid,
			Limit:     int32(limit),
			Offset:    int32(offset),
		})
		if err != nil {
			s.logger.Error("failed to fetch tickets", "error", err)
			tickets = nil
		}
	}

	// Fetch Gong calls for this company - use FTS if search is provided
	var gongCalls []db.ListGongCallsByCompanyRow
	var gongCallSearchResults []db.SearchGongCallsByCompanyRow
	if useSearch {
		gongCallSearchResults, err = s.queries.SearchGongCallsByCompany(ctx, db.SearchGongCallsByCompanyParams{
			CompanyID:          uuid,
			WebsearchToTsquery: searchQuery,
			Limit:              int32(limit),
			Offset:             int32(offset),
		})
		if err != nil {
			s.logger.Error("failed to search gong calls", "error", err)
			gongCallSearchResults = nil
		}
	} else {
		gongCalls, err = s.queries.ListGongCallsByCompany(ctx, db.ListGongCallsByCompanyParams{
			CompanyID: uuid,
			Limit:     int32(limit),
			Offset:    int32(offset),
		})
		if err != nil {
			s.logger.Error("failed to fetch gong calls", "error", err)
			gongCalls = nil
		}
	}

	// Combine into activities
	activities := make([]ActivityResponse, 0, len(emails)+len(emailSearchResults)+len(events)+len(eventSearchResults)+len(tickets)+len(ticketSearchResults)+len(gongCalls)+len(gongCallSearchResults))

	// Add emails
	if useSearch {
		for _, e := range emailSearchResults {
			activities = append(activities, s.buildEmailActivity(ctx, e.ID, e.Subject, e.Snippet, e.BodyText, e.BodyHtml, e.FromAddress, e.ToAddresses, e.CcAddresses, e.ThreadID, e.MessageID, e.ReceivedAt))
		}
	} else {
		for _, e := range emails {
			activities = append(activities, s.buildEmailActivity(ctx, e.ID, e.Subject, e.Snippet, e.BodyText, e.BodyHtml, e.FromAddress, e.ToAddresses, e.CcAddresses, e.ThreadID, e.MessageID, e.ReceivedAt))
		}
	}

	// Add calendar events
	if useSearch {
		for _, e := range eventSearchResults {
			activities = append(activities, s.buildEventActivity(ctx, e.ID, e.Title, e.Description, e.StartTime, e.EndTime, e.IsAllDay, e.Location, e.OrganizerEmail, e.OrganizerDisplayName, e.HtmlLink, e.HangoutLink))
		}
	} else {
		for _, e := range events {
			activities = append(activities, s.buildEventActivity(ctx, e.ID, e.Title, e.Description, e.StartTime, e.EndTime, e.IsAllDay, e.Location, e.OrganizerEmail, e.OrganizerDisplayName, e.HtmlLink, e.HangoutLink))
		}
	}

	// Add tickets
	if useSearch {
		for _, t := range ticketSearchResults {
			activities = append(activities, s.buildTicketActivity(ctx, t.ID, t.Subject, t.Description, t.RequesterName, t.Status, t.Priority, t.ZendeskCreatedAt, t.LastCommentAt, t.Url, t.AssigneeName, t.Tags, t.TicketID))
		}
	} else {
		for _, t := range tickets {
			activities = append(activities, s.buildTicketActivity(ctx, t.ID, t.Subject, t.Description, t.RequesterName, t.Status, t.Priority, t.ZendeskCreatedAt, t.LastCommentAt, t.Url, t.AssigneeName, t.Tags, t.TicketID))
		}
	}

	// Add Gong calls
	if useSearch {
		for _, c := range gongCallSearchResults {
			activities = append(activities, s.buildGongCallActivity(ctx, c.ID, c.Title, c.Brief, c.Direction, c.Scope, c.Url, c.AiSummary, c.GongCallID, c.StartedAt, c.CreatedAt, c.DurationSeconds, c.Highlights, c.Outline, c.ActionItems, c.Transcript, textToPtr(c.PrimaryUserName)))
		}
	} else {
		for _, c := range gongCalls {
			activities = append(activities, s.buildGongCallActivity(ctx, c.ID, c.Title, c.Brief, c.Direction, c.Scope, c.Url, c.AiSummary, c.GongCallID, c.StartedAt, c.CreatedAt, c.DurationSeconds, c.Highlights, c.Outline, c.ActionItems, c.Transcript, textToPtr(c.PrimaryUserName)))
		}
	}

	// Sort by timestamp descending
	for i := 0; i < len(activities)-1; i++ {
		for j := i + 1; j < len(activities); j++ {
			if activities[j].Timestamp.After(activities[i].Timestamp) {
				activities[i], activities[j] = activities[j], activities[i]
			}
		}
	}

	// Apply limit after sorting (since we fetched limit from each source)
	if len(activities) > limit {
		activities = activities[:limit]
	}

	s.jsonResponse(w, http.StatusOK, activities)
}

func (s *Server) buildEmailActivity(ctx context.Context, emailID pgtype.UUID, subject, snippet, bodyText, bodyHtml pgtype.Text, fromAddress string, toAddresses, ccAddresses []string, threadID, messageID string, receivedAt pgtype.Timestamptz) ActivityResponse {
	var title string
	if subject.Valid && subject.String != "" {
		title = subject.String
	} else {
		title = "(No subject)"
	}

	var description *string
	if snippet.Valid && snippet.String != "" {
		description = &snippet.String
	}

	// Fetch participants from the participants table (includes end user links)
	emailParticipants, _ := s.queries.ListParticipantsByEmail(ctx, emailID)
	var participantsData []map[string]interface{}
	for _, p := range emailParticipants {
		participant := map[string]interface{}{
			"email":           p.Email,
			"name":            textToPtr(p.Name),
			"participantType": p.ParticipantType,
		}
		if p.EndUserID.Valid {
			participant["endUserId"] = uuidToString(p.EndUserID)
			if p.EndUserFirstName.Valid || p.EndUserLastName.Valid {
				fullName := ""
				if p.EndUserFirstName.Valid {
					fullName = p.EndUserFirstName.String
				}
				if p.EndUserLastName.Valid {
					if fullName != "" {
						fullName += " "
					}
					fullName += p.EndUserLastName.String
				}
				participant["endUserName"] = fullName
			}
		}
		participantsData = append(participantsData, participant)
	}

	// Rewrite body HTML if present to serve attachments correctly
	finalBodyHtml := bodyHtml
	if bodyHtml.Valid && bodyHtml.String != "" {
		attachments, err := s.queries.GetGmailAttachments(ctx, emailID)
		if err == nil && len(attachments) > 0 {
			rewritten := s.rewriteEmailContent(bodyHtml.String, attachments)
			finalBodyHtml = pgtype.Text{String: rewritten, Valid: true}
		}
	}

	return ActivityResponse{
		ID:              uuidToString(emailID),
		Type:            "email",
		SourceType:      "gmail_email",
		SourceRecordID:  stringPtr(uuidToString(emailID)),
		ConversationKey: stringPtr(threadID),
		Title:           title,
		Description:     description,
		Timestamp:       receivedAt.Time,
		ContactName:     &fromAddress,
		Metadata: map[string]interface{}{
			"from":         fromAddress,
			"to":           toAddresses,
			"cc":           ccAddresses,
			"threadId":     threadID,
			"messageId":    messageID,
			"bodyText":     textToPtr(bodyText),
			"bodyHtml":     textToPtr(finalBodyHtml),
			"participants": participantsData,
		},
		Pinned: false,
	}
}

func (s *Server) buildEventActivity(ctx context.Context, eventID pgtype.UUID, eventTitle, eventDescription pgtype.Text, startTime, endTime pgtype.Timestamptz, isAllDay bool, location, organizerEmail, organizerDisplayName pgtype.Text, htmlLink, hangoutLink pgtype.Text) ActivityResponse {
	var title string
	if eventTitle.Valid && eventTitle.String != "" {
		title = eventTitle.String
	} else {
		title = "(Untitled event)"
	}

	var description *string
	if eventDescription.Valid && eventDescription.String != "" {
		description = &eventDescription.String
	}

	var organizerName *string
	if organizerDisplayName.Valid && organizerDisplayName.String != "" {
		organizerName = &organizerDisplayName.String
	} else if organizerEmail.Valid {
		organizerName = &organizerEmail.String
	}

	// Fetch attendees from the attendees table (includes end user links)
	eventAttendees, _ := s.queries.ListAttendeesByEvent(ctx, eventID)
	var attendeesData []map[string]interface{}
	for _, a := range eventAttendees {
		attendee := map[string]interface{}{
			"email":          a.Email,
			"displayName":    textToPtr(a.DisplayName),
			"responseStatus": textToPtr(a.ResponseStatus),
			"isOrganizer":    a.IsOrganizer,
			"isSelf":         a.IsSelf,
		}
		if a.EndUserID.Valid {
			attendee["endUserId"] = uuidToString(a.EndUserID)
			if a.EndUserFirstName.Valid || a.EndUserLastName.Valid {
				fullName := ""
				if a.EndUserFirstName.Valid {
					fullName = a.EndUserFirstName.String
				}
				if a.EndUserLastName.Valid {
					if fullName != "" {
						fullName += " "
					}
					fullName += a.EndUserLastName.String
				}
				attendee["endUserName"] = fullName
			}
		}
		attendeesData = append(attendeesData, attendee)
	}

	return ActivityResponse{
		ID:             uuidToString(eventID),
		Type:           "meeting",
		SourceType:     "calendar_event",
		SourceRecordID: stringPtr(uuidToString(eventID)),
		Title:          title,
		Description:    description,
		Timestamp:      startTime.Time,
		UserName:       organizerName,
		Metadata: map[string]interface{}{
			"location":    textToPtr(location),
			"endTime":     endTime.Time,
			"isAllDay":    isAllDay,
			"htmlLink":    textToPtr(htmlLink),
			"hangoutLink": textToPtr(hangoutLink),
			"attendees":   attendeesData,
		},
		Pinned: false,
	}
}

func (s *Server) buildTicketActivity(ctx context.Context, id pgtype.UUID, subject, description, requesterName pgtype.Text, status string, priority pgtype.Text, zendeskCreatedAt pgtype.Timestamptz, lastCommentAt pgtype.Timestamptz, url pgtype.Text, assigneeName pgtype.Text, tags []string, ticketID string) ActivityResponse {
	var title string
	if subject.Valid && subject.String != "" {
		title = subject.String
	} else {
		title = "(No subject)"
	}

	var ticketDescription *string
	if description.Valid && description.String != "" {
		ticketDescription = &description.String
	}

	var timestamp time.Time
	if lastCommentAt.Valid {
		timestamp = lastCommentAt.Time
	} else {
		timestamp = zendeskCreatedAt.Time
	}

	return ActivityResponse{
		ID:             uuidToString(id),
		Type:           "ticket",
		SourceType:     "zendesk_ticket",
		SourceRecordID: stringPtr(uuidToString(id)),
		Title:          title,
		Description:    ticketDescription,
		Timestamp:      timestamp,
		ContactName:    textToPtr(requesterName),
		Metadata: map[string]interface{}{
			"ticketId": ticketID,
			"status":   status,
			"priority": textToPtr(priority),
			"url":      textToPtr(url),
			"assignee": textToPtr(assigneeName),
			"tags":     tags,
		},
		Pinned: false,
	}
}

func (s *Server) buildGongCallActivity(ctx context.Context, callID pgtype.UUID, title, brief, direction, scope, url, aiSummary pgtype.Text, callGongCallID string, startedAt, createdAt pgtype.Timestamptz, durationSeconds pgtype.Int4, highlights []string, outline, actionItems, transcript []byte, userName *string) ActivityResponse {
	var callTitle string
	if title.Valid && title.String != "" {
		callTitle = title.String
	} else {
		callTitle = "(No title)"
	}

	var description *string
	if brief.Valid && brief.String != "" {
		description = &brief.String
	}

	var timestamp time.Time
	if startedAt.Valid {
		timestamp = startedAt.Time
	} else {
		timestamp = createdAt.Time
	}

	// Format duration for display
	var durationStr string
	if durationSeconds.Valid {
		mins := durationSeconds.Int32 / 60
		secs := durationSeconds.Int32 % 60
		if mins > 0 {
			durationStr = strconv.Itoa(int(mins)) + "m " + strconv.Itoa(int(secs)) + "s"
		} else {
			durationStr = strconv.Itoa(int(secs)) + "s"
		}
	}

	// Parse JSON fields
	var outlineData interface{}
	var actionItemsData interface{}
	var transcriptData interface{}
	if len(outline) > 0 {
		_ = json.Unmarshal(outline, &outlineData)
	}
	if len(actionItems) > 0 {
		_ = json.Unmarshal(actionItems, &actionItemsData)
	}
	if len(transcript) > 0 {
		_ = json.Unmarshal(transcript, &transcriptData)
	}

	// Fetch participants
	participants, _ := s.queries.ListParticipantsByGongCall(ctx, callID)
	var partiesData []map[string]interface{}
	for _, p := range participants {
		party := map[string]interface{}{
			"id":           p.GongPartyID,
			"speakerId":    textToPtr(p.SpeakerID),
			"emailAddress": textToPtr(p.Email),
			"name":         textToPtr(p.Name),
			"title":        textToPtr(p.Title),
			"affiliation":  textToPtr(p.Affiliation),
		}
		if p.EndUserID.Valid {
			party["endUserId"] = uuidToString(p.EndUserID)
			if p.EndUserFirstName.Valid || p.EndUserLastName.Valid {
				fullName := ""
				if p.EndUserFirstName.Valid {
					fullName = p.EndUserFirstName.String
				}
				if p.EndUserLastName.Valid {
					if fullName != "" {
						fullName += " "
					}
					fullName += p.EndUserLastName.String
				}
				party["endUserName"] = fullName
			}
		}
		partiesData = append(partiesData, party)
	}

	return ActivityResponse{
		ID:             uuidToString(callID),
		Type:           "call",
		SourceType:     "gong_call",
		SourceRecordID: stringPtr(uuidToString(callID)),
		Title:          callTitle,
		Description:    description,
		Timestamp:      timestamp,
		UserName:       userName,
		Metadata: map[string]interface{}{
			"gongCallId":  callGongCallID,
			"duration":    durationStr,
			"durationSec": durationSeconds.Int32,
			"direction":   textToPtr(direction),
			"scope":       textToPtr(scope),
			"url":         textToPtr(url),
			"highlights":  highlights,
			"outline":     outlineData,
			"actionItems": actionItemsData,
			"parties":     partiesData,
			"transcript":  transcriptData,
			"aiSummary":   textToPtr(aiSummary),
		},
		Pinned: false,
	}
}

func (s *Server) buildGithubIssueActivity(issue db.GithubIssue) ActivityResponse {
	var title string
	if issue.Name != "" {
		title = issue.Name
	} else {
		title = "(No title)"
	}

	var description *string
	if issue.Notes.Valid && issue.Notes.String != "" {
		description = &issue.Notes.String
	}

	var timestamp time.Time
	if issue.AsanaCreatedAt.Valid {
		timestamp = issue.AsanaCreatedAt.Time
	} else {
		timestamp = issue.CreatedAt.Time
	}

	// Parse custom fields from JSON
	var customFields interface{}
	if len(issue.CustomFields) > 0 {
		_ = json.Unmarshal(issue.CustomFields, &customFields)
	}

	return ActivityResponse{
		ID:             uuidToString(issue.ID),
		Type:           "github_issue",
		SourceType:     "github_issue",
		SourceRecordID: stringPtr(uuidToString(issue.ID)),
		Title:          title,
		Description:    description,
		Timestamp:      timestamp,
		ContactName:    textToPtr(issue.AssigneeName),
		Metadata: map[string]interface{}{
			"asana_gid":     issue.AsanaGid,
			"completed":     issue.Completed.Bool,
			"due_on":        issue.DueOn,
			"tags":          issue.Tags,
			"custom_fields": customFields,
		},
		Pinned: false,
	}
}

// handleGetActivity returns a single activity by ID
//
//	@Summary		Get activity
//	@Description	Returns detailed information for a specific activity by its interaction ID. Resolves the source type and returns full activity data.
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id			path		string	true	"Company UUID"
//	@Param			activityId	path		string	true	"Activity/Interaction UUID"
//	@Success		200			{object}	ActivityResponse
//	@Failure		400			{object}	docs.ErrorResponse	"Invalid activity ID"
//	@Failure		401			{object}	docs.ErrorResponse
//	@Failure		404			{object}	docs.ErrorResponse	"Activity not found"
//	@Router			/companies/{id}/activities/{activityId} [get]
func (s *Server) handleGetActivity(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	activityID := r.PathValue("activityId")

	uuid, err := parseUUID(activityID)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid activity ID")
		return
	}

	// 1. Look up the interaction to get source_type and source_record_id
	inter, err := s.queries.GetInteractionByID(ctx, uuid)
	if err != nil {
		// Fallback: try direct lookup by ID in each table (for backward compatibility or if called with source ID)
		s.handleGetActivityFallback(w, r, uuid)
		return
	}

	sourceID := inter.SourceRecordID
	sourceType := inter.SourceType

	switch sourceType {
	case "gong_call":
		call, err := s.queries.GetGongCallByID(ctx, sourceID)
		if err != nil {
			s.errorResponse(w, http.StatusNotFound, "gong call not found")
			return
		}
		resp := s.buildGongCallActivity(ctx, call.ID, call.Title, call.Brief, call.Direction, call.Scope, call.Url, call.AiSummary, call.GongCallID, call.StartedAt, call.CreatedAt, call.DurationSeconds, call.Highlights, call.Outline, call.ActionItems, call.Transcript, nil)
		resp.ID = uuidToString(inter.ID)
		s.jsonResponse(w, http.StatusOK, resp)

	case "zendesk_ticket":
		ticket, err := s.queries.GetTicketByID(ctx, sourceID)
		if err != nil {
			s.errorResponse(w, http.StatusNotFound, "ticket not found")
			return
		}
		resp := s.buildTicketActivity(ctx, ticket.ID, ticket.Subject, ticket.Description, ticket.RequesterName, ticket.Status, ticket.Priority, ticket.ZendeskCreatedAt, ticket.ZendeskUpdatedAt, ticket.Url, ticket.AssigneeName, ticket.Tags, ticket.TicketID)
		resp.ID = uuidToString(inter.ID)
		s.jsonResponse(w, http.StatusOK, resp)

	case "zendesk_comment":
		comment, err := s.queries.GetCommentByID(ctx, sourceID)
		if err != nil {
			s.errorResponse(w, http.StatusNotFound, "comment not found")
			return
		}
		ticket, err := s.queries.GetTicketByID(ctx, comment.TicketID)
		if err != nil {
			s.errorResponse(w, http.StatusNotFound, "parent ticket not found")
			return
		}
		resp := s.buildTicketActivity(ctx, ticket.ID, ticket.Subject, ticket.Description, ticket.RequesterName, ticket.Status, ticket.Priority, ticket.ZendeskCreatedAt, ticket.ZendeskUpdatedAt, ticket.Url, ticket.AssigneeName, ticket.Tags, ticket.TicketID)
		resp.ID = uuidToString(inter.ID)
		s.jsonResponse(w, http.StatusOK, resp)

	case "gmail_email":
		email, err := s.queries.GetGmailEmailByID(ctx, sourceID)
		if err != nil {
			s.errorResponse(w, http.StatusNotFound, "email not found")
			return
		}
		resp := s.buildEmailActivity(ctx, email.ID, email.Subject, email.Snippet, email.BodyText, email.BodyHtml, email.FromAddress, email.ToAddresses, email.CcAddresses, email.ThreadID, email.MessageID, email.ReceivedAt)
		resp.ID = uuidToString(inter.ID)
		s.jsonResponse(w, http.StatusOK, resp)

	case "calendar_event":
		event, err := s.queries.GetCalendarEventByID(ctx, sourceID)
		if err != nil {
			s.errorResponse(w, http.StatusNotFound, "event not found")
			return
		}
		resp := s.buildEventActivity(ctx, event.ID, event.Title, event.Description, event.StartTime, event.EndTime, event.IsAllDay, event.Location, event.OrganizerEmail, event.OrganizerDisplayName, event.HtmlLink, event.HangoutLink)
		resp.ID = uuidToString(inter.ID)
		s.jsonResponse(w, http.StatusOK, resp)
	case "activity_log":
		log, err := s.queries.GetActivityLogByID(ctx, sourceID)
		if err != nil {
			s.errorResponse(w, http.StatusNotFound, "activity log not found")
			return
		}

		// Fetch attendees
		internal, _ := s.queries.GetInternalAttendees(ctx, log.ID)
		external, _ := s.queries.GetExternalAttendees(ctx, log.ID)

		// Map attendees
		internalResp := make([]AttendeeUserResponse, len(internal))
		for i, u := range internal {
			internalResp[i] = AttendeeUserResponse{
				ID:    uuidToString(u.ID),
				Name:  u.Name.String,
				Email: u.Email,
			}
		}
		externalResp := make([]ContactSimpleResponse, len(external))
		for i, eu := range external {
			externalResp[i] = ContactSimpleResponse{
				ID:        uuidToString(eu.ID),
				FirstName: eu.FirstName.String,
				LastName:  eu.LastName.String,
				Email:     eu.Email.String,
				Title:     eu.Title.String,
			}
		}

		logData := ActivityLogResponse{
			ID:                uuidToString(log.ID),
			CompanyID:         uuidToString(log.CompanyID),
			ActivityTypeID:    uuidToString(log.ActivityTypeID),
			ActivityTypeName:  log.ActivityTypeName.String,
			ActivityTypeIcon:  log.ActivityTypeIcon.String,
			ActivityTypeColor: log.ActivityTypeColor.String,
			SystemType:        activityLogSystemType(log.ActivityTypeSystemType, log.CustomFieldValues),
			Subject:           log.Subject.String,
			Content:           log.Content.String,
			ActivityDate:      log.ActivityDate.Time.Format(time.RFC3339),
			CustomFieldValues: json.RawMessage(log.CustomFieldValues),
			CreatedByUserID:   uuidToString(log.CreatedByUserID),
			CreatedByName:     log.CreatedByName.String,
			CreatedByEmail:    log.CreatedByEmail.String,
			InternalAttendees: internalResp,
			ExternalAttendees: externalResp,
			CreatedAt:         log.CreatedAt.Time.Format(time.RFC3339),
			UpdatedAt:         log.UpdatedAt.Time.Format(time.RFC3339),
		}
		s.populateTranscriptResponse(ctx, log.ID, &logData)

		resp := ActivityResponse{
			ID:             uuidToString(inter.ID),
			Type:           "note",
			SourceType:     "activity_log",
			SourceRecordID: stringPtr(uuidToString(log.ID)),
			Title:          log.Subject.String,
			Timestamp:      log.ActivityDate.Time,
			UserName:       textToPtr(log.CreatedByName),
			Metadata: map[string]interface{}{
				"logId":   uuidToString(log.ID),
				"logData": logData,
			},
		}
		if logData.Transcript != nil && logData.Transcript.ShortSummary != "" {
			desc := logData.Transcript.ShortSummary
			resp.Description = &desc
		} else if log.Content.Valid {
			desc := log.Content.String
			resp.Description = &desc
		}
		s.jsonResponse(w, http.StatusOK, resp)

	default:
		s.errorResponse(w, http.StatusBadRequest, "unsupported source type: "+sourceType)
	}
}

func (s *Server) handleGetActivityFallback(w http.ResponseWriter, r *http.Request, uuid pgtype.UUID) {
	ctx := r.Context()
	// Existing logic as fallback
	// Try Gong calls
	call, err := s.queries.GetGongCallByID(ctx, uuid)
	if err == nil {
		resp := s.buildGongCallActivity(ctx, call.ID, call.Title, call.Brief, call.Direction, call.Scope, call.Url, call.AiSummary, call.GongCallID, call.StartedAt, call.CreatedAt, call.DurationSeconds, call.Highlights, call.Outline, call.ActionItems, call.Transcript, nil)
		s.jsonResponse(w, http.StatusOK, resp)
		return
	}

	// Try Tickets
	ticket, err := s.queries.GetTicketByID(ctx, uuid)
	if err == nil {
		resp := s.buildTicketActivity(ctx, ticket.ID, ticket.Subject, ticket.Description, ticket.RequesterName, ticket.Status, ticket.Priority, ticket.ZendeskCreatedAt, ticket.ZendeskUpdatedAt, ticket.Url, ticket.AssigneeName, ticket.Tags, ticket.TicketID)
		s.jsonResponse(w, http.StatusOK, resp)
		return
	}

	// Try Zendesk Comments (resolve to Ticket)
	comment, err := s.queries.GetCommentByID(ctx, uuid)
	if err == nil {
		ticket, err := s.queries.GetTicketByID(ctx, comment.TicketID)
		if err == nil {
			resp := s.buildTicketActivity(ctx, ticket.ID, ticket.Subject, ticket.Description, ticket.RequesterName, ticket.Status, ticket.Priority, ticket.ZendeskCreatedAt, ticket.ZendeskUpdatedAt, ticket.Url, ticket.AssigneeName, ticket.Tags, ticket.TicketID)
			s.jsonResponse(w, http.StatusOK, resp)
			return
		}
	}

	// Try Emails
	email, err := s.queries.GetGmailEmailByID(ctx, uuid)
	if err == nil {
		resp := s.buildEmailActivity(ctx, email.ID, email.Subject, email.Snippet, email.BodyText, email.BodyHtml, email.FromAddress, email.ToAddresses, email.CcAddresses, email.ThreadID, email.MessageID, email.ReceivedAt)
		s.jsonResponse(w, http.StatusOK, resp)
		return
	}

	// Try Calendar events
	event, err := s.queries.GetCalendarEventByID(ctx, uuid)
	if err == nil {
		resp := s.buildEventActivity(ctx, event.ID, event.Title, event.Description, event.StartTime, event.EndTime, event.IsAllDay, event.Location, event.OrganizerEmail, event.OrganizerDisplayName, event.HtmlLink, event.HangoutLink)
		s.jsonResponse(w, http.StatusOK, resp)
		return
	}

	// Try GitHub issues
	issue, err := s.queries.GetGithubIssueByID(ctx, uuid)
	if err == nil {
		resp := s.buildGithubIssueActivity(issue)
		s.jsonResponse(w, http.StatusOK, resp)
		return
	}

	s.errorResponse(w, http.StatusNotFound, "activity not found")
}

// GongCallLookupResponse represents the response for looking up a Gong call by external ID
type GongCallLookupResponse struct {
	ID        string `json:"id"`
	CompanyID string `json:"companyId"`
	Title     string `json:"title"`
}

// handleGetGongCallByGongID looks up a Gong call by its external Gong call ID
// GET /api/gong-calls/by-gong-id/{gongId}
//
//	@Summary		Get Gong call by external ID
//	@Description	Returns the internal activity ID for a Gong call by its external Gong call ID
//	@Tags			gong
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			gongId	path		string	true	"External Gong call ID"
//	@Success		200		{object}	GongCallLookupResponse	"Gong call found"
//	@Failure		404		{object}	docs.ErrorResponse		"Gong call not found"
//	@Failure		401		{object}	docs.ErrorResponse		"Authentication required"
//	@Router			/gong-calls/by-gong-id/{gongId} [get]
func (s *Server) handleGetGongCallByGongID(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	gongID := r.PathValue("gongId")

	if gongID == "" {
		s.errorResponse(w, http.StatusBadRequest, "gong ID is required")
		return
	}

	call, err := s.queries.GetGongCallByGongID(ctx, gongID)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Gong call not found")
		return
	}

	title := "Call"
	if call.Title.Valid {
		title = call.Title.String
	}

	resp := GongCallLookupResponse{
		ID:        uuidToString(call.ID),
		CompanyID: uuidToString(call.CompanyID),
		Title:     title,
	}

	s.jsonResponse(w, http.StatusOK, resp)
}
