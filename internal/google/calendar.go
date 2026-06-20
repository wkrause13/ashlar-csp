package google

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/solo-io/customer360/internal/httputil"
)

const (
	calendarAPIBase = "https://www.googleapis.com/calendar/v3"
)

// CalendarClient handles Google Calendar API operations
type CalendarClient struct {
	accessToken     string
	httpClient      *http.Client
	retryableClient *httputil.RetryableClient
}

// NewCalendarClient creates a new Google Calendar API client
func NewCalendarClient(accessToken string) *CalendarClient {
	httpClient := &http.Client{
		Timeout: 60 * time.Second,
	}
	return &CalendarClient{
		accessToken:     accessToken,
		httpClient:      httpClient,
		retryableClient: httputil.NewRetryableClientFromHTTP(httpClient, httputil.DefaultRetryConfig()),
	}
}

// Event represents a Google Calendar event
type Event struct {
	ID               string          `json:"id"`
	Status           string          `json:"status"` // confirmed, tentative, canceled
	HTMLLink         string          `json:"htmlLink"`
	Created          string          `json:"created"`
	Updated          string          `json:"updated"`
	Summary          string          `json:"summary"`
	Description      string          `json:"description"`
	Location         string          `json:"location"`
	Creator          *EventAttendee  `json:"creator"`
	Organizer        *EventAttendee  `json:"organizer"`
	Start            *EventDateTime  `json:"start"`
	End              *EventDateTime  `json:"end"`
	Recurrence       []string        `json:"recurrence"`
	RecurringEventID string          `json:"recurringEventId"`
	Attendees        []EventAttendee `json:"attendees"`
	HangoutLink      string          `json:"hangoutLink"`
	ConferenceData   *ConferenceData `json:"conferenceData"`
	Visibility       string          `json:"visibility"`   // default, public, private, confidential
	Transparency     string          `json:"transparency"` // opaque, transparent
	ICalUID          string          `json:"iCalUID"`
	Sequence         int             `json:"sequence"`
}

// EventDateTime represents start/end time of an event
type EventDateTime struct {
	Date     string `json:"date"`     // For all-day events (YYYY-MM-DD)
	DateTime string `json:"dateTime"` // For timed events (RFC3339)
	TimeZone string `json:"timeZone"`
}

// EventAttendee represents an event attendee
type EventAttendee struct {
	ID             string `json:"id"`
	Email          string `json:"email"`
	DisplayName    string `json:"displayName"`
	Organizer      bool   `json:"organizer"`
	Self           bool   `json:"self"`
	Resource       bool   `json:"resource"`
	Optional       bool   `json:"optional"`
	ResponseStatus string `json:"responseStatus"` // needsAction, declined, tentative, accepted
	Comment        string `json:"comment"`
}

// ConferenceData contains video conferencing info
type ConferenceData struct {
	EntryPoints []ConferenceEntryPoint `json:"entryPoints"`
}

// ConferenceEntryPoint represents a way to join a conference
type ConferenceEntryPoint struct {
	EntryPointType string `json:"entryPointType"` // video, phone, sip, more
	URI            string `json:"uri"`
	Label          string `json:"label"`
}

// EventsListResponse is the response from events.list
type EventsListResponse struct {
	Kind          string  `json:"kind"`
	Etag          string  `json:"etag"`
	Summary       string  `json:"summary"`
	Description   string  `json:"description"`
	Updated       string  `json:"updated"`
	TimeZone      string  `json:"timeZone"`
	AccessRole    string  `json:"accessRole"`
	NextPageToken string  `json:"nextPageToken"`
	NextSyncToken string  `json:"nextSyncToken"`
	Items         []Event `json:"items"`
}

// doRequest performs an authenticated request to the Calendar API
func (c *CalendarClient) doRequest(ctx context.Context, method, endpoint string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, calendarAPIBase+endpoint, body)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.accessToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.retryableClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error: %s (status %d)", string(respBody), resp.StatusCode)
	}

	return respBody, nil
}

// ListEvents lists events from a calendar
// If syncToken is provided, returns only changes since the last sync
// If syncToken is empty, returns events from the last 30 days
func (c *CalendarClient) ListEvents(ctx context.Context, calendarID string, syncToken string, pageToken string) (*EventsListResponse, error) {
	params := url.Values{
		"singleEvents": {"true"}, // Expand recurring events
		"maxResults":   {"250"},
	}

	if syncToken != "" {
		// Incremental sync - use sync token
		params.Set("syncToken", syncToken)
	} else {
		// Initial sync - get events from last 30 days to 1 year ahead
		thirtyDaysAgo := time.Now().AddDate(0, 0, -30)
		oneYearAhead := time.Now().AddDate(1, 0, 0)
		params.Set("timeMin", thirtyDaysAgo.Format(time.RFC3339))
		params.Set("timeMax", oneYearAhead.Format(time.RFC3339))
	}

	if pageToken != "" {
		params.Set("pageToken", pageToken)
	}

	return c.listEvents(ctx, calendarID, params)
}

// ListEventsWindow lists active events from a bounded time window.
func (c *CalendarClient) ListEventsWindow(ctx context.Context, calendarID string, windowStart, windowEnd time.Time, pageToken string) (*EventsListResponse, error) {
	params := url.Values{
		"singleEvents": {"true"}, // Expand recurring events
		"maxResults":   {"250"},
		"timeMin":      {windowStart.Format(time.RFC3339)},
		"timeMax":      {windowEnd.Format(time.RFC3339)},
	}

	if pageToken != "" {
		params.Set("pageToken", pageToken)
	}

	return c.listEvents(ctx, calendarID, params)
}

func (c *CalendarClient) listEvents(ctx context.Context, calendarID string, params url.Values) (*EventsListResponse, error) {
	endpoint := fmt.Sprintf("/calendars/%s/events?%s", url.PathEscape(calendarID), params.Encode())

	body, err := c.doRequest(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, err
	}

	var resp EventsListResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing events list: %w", err)
	}

	return &resp, nil
}

// GetEvent gets a single event by ID
func (c *CalendarClient) GetEvent(ctx context.Context, calendarID, eventID string) (*Event, error) {
	endpoint := fmt.Sprintf("/calendars/%s/events/%s", url.PathEscape(calendarID), url.PathEscape(eventID))

	body, err := c.doRequest(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, err
	}

	var event Event
	if err := json.Unmarshal(body, &event); err != nil {
		return nil, fmt.Errorf("parsing event: %w", err)
	}

	return &event, nil
}

// ParsedEvent contains extracted calendar event data
type ParsedEvent struct {
	EventID              string
	CalendarID           string
	Title                string
	Description          string
	Location             string
	StartTime            time.Time
	EndTime              time.Time
	IsAllDay             bool
	Timezone             string
	Recurrence           []string
	RecurringEventID     string
	Attendees            []AttendeeInfo
	OrganizerEmail       string
	OrganizerDisplayName string
	Status               string
	HTMLLink             string
	HangoutLink          string
	Visibility           string
	Transparency         string
	GoogleCreatedAt      time.Time
	GoogleUpdatedAt      time.Time
}

// AttendeeInfo contains parsed attendee information
type AttendeeInfo struct {
	Email          string `json:"email"`
	DisplayName    string `json:"displayName,omitempty"`
	ResponseStatus string `json:"responseStatus,omitempty"`
	Organizer      bool   `json:"organizer,omitempty"`
	Self           bool   `json:"self,omitempty"`
}

// ParseEvent extracts structured data from a Calendar event
func ParseEvent(event *Event, calendarID string) (*ParsedEvent, error) {
	parsed := &ParsedEvent{
		EventID:          event.ID,
		CalendarID:       calendarID,
		Title:            event.Summary,
		Description:      event.Description,
		Location:         event.Location,
		Recurrence:       event.Recurrence,
		RecurringEventID: event.RecurringEventID,
		Status:           event.Status,
		HTMLLink:         event.HTMLLink,
		HangoutLink:      event.HangoutLink,
		Visibility:       event.Visibility,
		Transparency:     event.Transparency,
	}

	// Set default values
	if parsed.Status == "" {
		parsed.Status = "confirmed"
	}
	if parsed.Visibility == "" {
		parsed.Visibility = "default"
	}
	if parsed.Transparency == "" {
		parsed.Transparency = "opaque"
	}

	// Parse organizer
	if event.Organizer != nil {
		parsed.OrganizerEmail = event.Organizer.Email
		parsed.OrganizerDisplayName = event.Organizer.DisplayName
	}

	// Parse start time
	if event.Start != nil {
		if event.Start.DateTime != "" {
			if t, err := time.Parse(time.RFC3339, event.Start.DateTime); err == nil {
				parsed.StartTime = t
			}
			parsed.Timezone = event.Start.TimeZone
		} else if event.Start.Date != "" {
			// All-day event
			if t, err := time.Parse("2006-01-02", event.Start.Date); err == nil {
				parsed.StartTime = t
			}
			parsed.IsAllDay = true
			parsed.Timezone = event.Start.TimeZone
		}
	}

	// Parse end time
	if event.End != nil {
		if event.End.DateTime != "" {
			if t, err := time.Parse(time.RFC3339, event.End.DateTime); err == nil {
				parsed.EndTime = t
			}
		} else if event.End.Date != "" {
			if t, err := time.Parse("2006-01-02", event.End.Date); err == nil {
				parsed.EndTime = t
			}
		}
	}

	// Parse attendees
	for _, a := range event.Attendees {
		// Skip resource rooms
		if a.Resource {
			continue
		}

		parsed.Attendees = append(parsed.Attendees, AttendeeInfo{
			Email:          a.Email,
			DisplayName:    a.DisplayName,
			ResponseStatus: a.ResponseStatus,
			Organizer:      a.Organizer,
			Self:           a.Self,
		})
	}

	// Parse Google timestamps
	if event.Created != "" {
		if t, err := time.Parse(time.RFC3339, event.Created); err == nil {
			parsed.GoogleCreatedAt = t
		}
	}
	if event.Updated != "" {
		if t, err := time.Parse(time.RFC3339, event.Updated); err == nil {
			parsed.GoogleUpdatedAt = t
		}
	}

	// Get hangout/meet link from conference data if not set
	if parsed.HangoutLink == "" && event.ConferenceData != nil {
		for _, ep := range event.ConferenceData.EntryPoints {
			if ep.EntryPointType == "video" {
				parsed.HangoutLink = ep.URI
				break
			}
		}
	}

	return parsed, nil
}

// ExtractExternalAttendeeEmails returns email addresses of attendees that are not "self"
// These are external participants in the meeting
func ExtractExternalAttendeeEmails(event *ParsedEvent) []string {
	var emails []string
	for _, a := range event.Attendees {
		if !a.Self && a.Email != "" {
			emails = append(emails, a.Email)
		}
	}
	return emails
}

// ExtractExternalAttendeeDomains returns unique domains of external (non-self)
// attendees, in the order they appear in the attendee list. Order is
// deterministic so callers iterating to find a company match get stable results.
func ExtractExternalAttendeeDomains(event *ParsedEvent) []string {
	seen := make(map[string]struct{})
	var domains []string

	for _, a := range event.Attendees {
		if a.Self || a.Email == "" {
			continue
		}
		domain := ExtractDomain(a.Email)
		if domain == "" {
			continue
		}
		if _, ok := seen[domain]; ok {
			continue
		}
		seen[domain] = struct{}{}
		domains = append(domains, domain)
	}

	return domains
}
