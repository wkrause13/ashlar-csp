package gong

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/solo-io/customer360/internal/httputil"
)

const baseURL = "https://api.gong.io/v2"

// GongClient defines the interface for interacting with the Gong API.
// This interface enables mocking for unit tests.
type GongClient interface {
	// ListCalls fetches calls within a time range
	ListCalls(ctx context.Context, fromDateTime, toDateTime time.Time, cursor string) (*CallsResponse, error)
	// GetExtensiveCalls fetches detailed call data with AI summaries
	GetExtensiveCalls(ctx context.Context, callIDs []string, cursor string) (*ExtensiveCallsResponse, error)
	// GetTranscripts fetches transcripts for a list of call IDs
	GetTranscripts(ctx context.Context, callIDs []string) (*TranscriptResponse, error)
}

// Ensure Client implements GongClient
var _ GongClient = (*Client)(nil)

// Client is a Gong API client
type Client struct {
	accessKey       string
	secretKey       string
	httpClient      *http.Client
	retryableClient *httputil.RetryableClient
}

// NewClient creates a new Gong API client
func NewClient(accessKey, secretKey string) *Client {
	httpClient := &http.Client{Timeout: 60 * time.Second}
	return &Client{
		accessKey:       accessKey,
		secretKey:       secretKey,
		httpClient:      httpClient,
		retryableClient: httputil.NewRetryableClientFromHTTP(httpClient, httputil.DefaultRetryConfig()),
	}
}

// doRequest performs an authenticated request to the Gong API
func (c *Client) doRequest(ctx context.Context, method, path string, body interface{}) ([]byte, error) {
	reqURL := baseURL + path

	var reqBody io.Reader
	var jsonBodyBytes []byte
	if body != nil {
		var err error
		jsonBodyBytes, err = json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshaling request body: %w", err)
		}
		reqBody = bytes.NewReader(jsonBodyBytes)
	}

	req, err := http.NewRequestWithContext(ctx, method, reqURL, reqBody)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	// Basic auth with access key and secret key
	auth := base64.StdEncoding.EncodeToString([]byte(c.accessKey + ":" + c.secretKey))
	req.Header.Set("Authorization", "Basic "+auth)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	// Enable body re-reading for retries
	if jsonBodyBytes != nil {
		req.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(jsonBodyBytes)), nil
		}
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

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

// Call represents a Gong call (basic info from list endpoint)
type Call struct {
	ID              string     `json:"id"`
	Title           string     `json:"title"`
	Scheduled       *time.Time `json:"scheduled"`
	Started         *time.Time `json:"started"`
	Duration        int        `json:"duration"` // in seconds
	PrimaryUserID   string     `json:"primaryUserId"`
	Direction       string     `json:"direction"` // Inbound, Outbound, Conference, Unknown
	Scope           string     `json:"scope"`     // Internal, External, Unknown
	Media           string     `json:"media"`     // Video, Audio
	Language        string     `json:"language"`
	URL             string     `json:"url"`
	WorkspaceID     string     `json:"workspaceId"`
	ScopeID         string     `json:"scopeId"`
	IsPrivate       bool       `json:"isPrivate"`
	CalendarEventID string     `json:"calendarEventId"`
}

// ExtensiveCall represents detailed call data with AI summaries
type ExtensiveCall struct {
	MetaData    CallMetaData     `json:"metaData"`
	Content     *CallContent     `json:"content,omitempty"`
	Interaction *CallInteraction `json:"interaction,omitempty"`
	Parties     []Party          `json:"parties"`
}

// CallMetaData contains basic call metadata
type CallMetaData struct {
	ID             string     `json:"id"`
	Title          string     `json:"title"`
	Scheduled      *time.Time `json:"scheduled"`
	Started        *time.Time `json:"started"`
	Duration       int        `json:"duration"`
	PrimaryUserID  string     `json:"primaryUserId"`
	Direction      string     `json:"direction"`
	Scope          string     `json:"scope"`
	Media          string     `json:"media"`
	Language       string     `json:"language"`
	URL            string     `json:"url"`
	WorkspaceID    string     `json:"workspaceId"`
	Purpose        string     `json:"purpose"`
	MeetingURL     string     `json:"meetingUrl"`
	IsPrivate      bool       `json:"isPrivate"`
	ClientUniqueID string     `json:"clientUniqueId"`
}

// CallContent contains AI-generated content for a call
type CallContent struct {
	Brief            string            `json:"brief"`
	Highlights       []Highlight       `json:"highlights,omitempty"`
	Outline          []OutlineItem     `json:"outline,omitempty"`
	Structure        []Structure       `json:"structure,omitempty"`
	Topics           []Topic           `json:"topics,omitempty"`
	PointsOfInterest *PointsOfInterest `json:"pointsOfInterest,omitempty"`
}

// Highlight represents a call highlight
type Highlight struct {
	Text      string  `json:"text"`
	StartTime float64 `json:"startTime"`
}

// OutlineItem represents an outline section
type OutlineItem struct {
	Section   string  `json:"section"`
	StartTime float64 `json:"startTime"`
	Duration  float64 `json:"duration"`
}

// Structure represents a call structure element
type Structure struct {
	Name      string  `json:"name"`
	Duration  float64 `json:"duration"`
	StartTime float64 `json:"startTime"`
}

// Topic represents a topic discussed in the call
type Topic struct {
	Name     string  `json:"name"`
	Duration float64 `json:"duration"`
}

// PointsOfInterest contains action items and other notable items
type PointsOfInterest struct {
	ActionItems []ActionItem `json:"actionItems,omitempty"`
}

// ActionItem represents an action item from a call
type ActionItem struct {
	SnippetStartTime float64 `json:"snippetStartTime"`
	SnippetEndTime   float64 `json:"snippetEndTime"`
	SpeakerID        string  `json:"speakerId"`
	Snippet          string  `json:"snippet"`
}

// CallInteraction contains interaction data
type CallInteraction struct {
	Speakers  []SpeakerStats `json:"speakers,omitempty"`
	Video     *VideoStats    `json:"video,omitempty"`
	Questions *QuestionStats `json:"questions,omitempty"`
}

// SpeakerStats contains statistics for a speaker
type SpeakerStats struct {
	ID        string  `json:"id"`
	TalkTime  float64 `json:"talkTime"`
	TalkRatio float64 `json:"talkRatio"`
}

// VideoStats contains video statistics
type VideoStats struct {
	TotalDuration float64 `json:"totalDuration"`
}

// QuestionStats contains question statistics
type QuestionStats struct {
	CompanyCount    float64 `json:"companyCount"`
	NonCompanyCount float64 `json:"nonCompanyCount"`
}

// Party represents a participant in a call
type Party struct {
	ID              string         `json:"id"`
	EmailAddress    string         `json:"emailAddress"`
	Name            string         `json:"name"`
	Title           string         `json:"title"`
	UserID          string         `json:"userId"`
	SpeakerID       string         `json:"speakerId"`
	AffiliationType string         `json:"affiliation"` // Internal, External, Unknown
	PhoneNumber     string         `json:"phoneNumber"`
	Methods         []string       `json:"methods"` // Invitee, Attendee, etc.
	Context         []PartyContext `json:"context,omitempty"`
}

// PartyContext provides additional context for a party
type PartyContext struct {
	System  string               `json:"system"`
	Objects []PartyContextObject `json:"objects,omitempty"`
}

// PartyContextObject represents a context object
type PartyContextObject struct {
	ObjectType string              `json:"objectType"`
	ObjectID   string              `json:"objectId"`
	Fields     []PartyContextField `json:"fields,omitempty"`
}

// PartyContextField represents a field in context
type PartyContextField struct {
	Name  string      `json:"name"`
	Value interface{} `json:"value"` // Can be string, number, or other types
}

// User represents a Gong user
type User struct {
	ID                    string        `json:"id"`
	EmailAddress          string        `json:"emailAddress"`
	FirstName             string        `json:"firstName"`
	LastName              string        `json:"lastName"`
	Title                 string        `json:"title"`
	PhoneNumber           string        `json:"phoneNumber"`
	Extension             string        `json:"extension"`
	PersonalMeetingURLs   []string      `json:"personalMeetingUrls"`
	Settings              *UserSettings `json:"settings,omitempty"`
	ManagerID             string        `json:"managerId"`
	MeetingConsentPageURL string        `json:"meetingConsentPageUrl"`
	Active                bool          `json:"active"`
	Created               *time.Time    `json:"created"`
}

// UserSettings contains user settings
type UserSettings struct {
	WebConferencesRecorded        bool `json:"webConferencesRecorded"`
	PreventWebConferenceRecording bool `json:"preventWebConferenceRecording"`
	TelephonyCallsImported        bool `json:"telephonyCallsImported"`
	EmailsImported                bool `json:"emailsImported"`
	PreventEmailImport            bool `json:"preventEmailImport"`
	NonRecordedMeetingsImported   bool `json:"nonRecordedMeetingsImported"`
	GongConnectEnabled            bool `json:"gongConnectEnabled"`
}

// ListCallsRequest is the request body for listing calls
type ListCallsRequest struct {
	Filter *CallsFilter `json:"filter,omitempty"`
	Cursor string       `json:"cursor,omitempty"`
}

// CallsFilter contains filter criteria for calls
type CallsFilter struct {
	FromDateTime   string   `json:"fromDateTime,omitempty"` // ISO 8601
	ToDateTime     string   `json:"toDateTime,omitempty"`   // ISO 8601
	WorkspaceID    string   `json:"workspaceId,omitempty"`
	CallIDs        []string `json:"callIds,omitempty"`
	PrimaryUserIDs []string `json:"primaryUserIds,omitempty"`
}

// CallsResponse is the response from the calls list endpoint
type CallsResponse struct {
	RequestID string   `json:"requestId"`
	Calls     []Call   `json:"calls"`
	Records   *Records `json:"records,omitempty"`
}

// Records contains pagination info
type Records struct {
	TotalRecords int    `json:"totalRecords"`
	CurrentPage  int    `json:"currentPageNumber"`
	CurrentSize  int    `json:"currentPageSize"`
	Cursor       string `json:"cursor"`
}

// ExtensiveCallsRequest is the request body for getting extensive call data
type ExtensiveCallsRequest struct {
	Filter          *CallsFilter     `json:"filter,omitempty"`
	ContentSelector *ContentSelector `json:"contentSelector,omitempty"`
	Cursor          string           `json:"cursor,omitempty"`
}

// ContentSelector specifies what content to include
type ContentSelector struct {
	Context       string         `json:"context,omitempty"` // None, Extended, Full
	ExposedFields *ExposedFields `json:"exposedFields,omitempty"`
}

// ExposedFields specifies which fields to include
type ExposedFields struct {
	Parties       bool                 `json:"parties"`
	Content       *ContentFields       `json:"content,omitempty"`
	Collaboration *CollaborationFields `json:"collaboration,omitempty"`
	Interaction   *InteractionFields   `json:"interaction,omitempty"`
}

// ContentFields specifies which content fields to include
type ContentFields struct {
	Brief            bool `json:"brief"`
	Highlights       bool `json:"highlights"`
	Outline          bool `json:"outline"`
	KeyPoints        bool `json:"keyPoints"`
	CallOutcome      bool `json:"callOutcome"`
	PointsOfInterest bool `json:"pointsOfInterest"`
	Structure        bool `json:"structure"`
	Topics           bool `json:"topics"`
	Trackers         bool `json:"trackers"`
}

// CollaborationFields specifies which collaboration fields to include
type CollaborationFields struct {
	PublicComments bool `json:"publicComments"`
}

// InteractionFields specifies which interaction fields to include
type InteractionFields struct {
	Speakers  bool `json:"speakers"`
	Video     bool `json:"video"`
	Questions bool `json:"questions"`
}

// ExtensiveCallsResponse is the response from the extensive calls endpoint
type ExtensiveCallsResponse struct {
	RequestID string          `json:"requestId"`
	Calls     []ExtensiveCall `json:"calls"`
	Records   *Records        `json:"records,omitempty"`
}

// UsersResponse is the response from the users list endpoint
type UsersResponse struct {
	RequestID string   `json:"requestId"`
	Users     []User   `json:"users"`
	Records   *Records `json:"records,omitempty"`
}

// ListCalls fetches calls within a time range
func (c *Client) ListCalls(ctx context.Context, fromDateTime, toDateTime time.Time, cursor string) (*CallsResponse, error) {
	// Build query parameters with URL encoding
	params := url.Values{}
	params.Set("fromDateTime", fromDateTime.Format(time.RFC3339))
	params.Set("toDateTime", toDateTime.Format(time.RFC3339))
	if cursor != "" {
		params.Set("cursor", cursor)
	}

	path := "/calls?" + params.Encode()

	body, err := c.doRequest(ctx, "GET", path, nil)
	if err != nil {
		return nil, err
	}

	var resp CallsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp, nil
}

// GetExtensiveCalls fetches detailed call data with AI summaries
func (c *Client) GetExtensiveCalls(ctx context.Context, callIDs []string, cursor string) (*ExtensiveCallsResponse, error) {
	req := ExtensiveCallsRequest{
		Filter: &CallsFilter{
			CallIDs: callIDs,
		},
		ContentSelector: &ContentSelector{
			Context: "Extended",
			ExposedFields: &ExposedFields{
				Parties: true,
				Content: &ContentFields{
					Brief:            true,
					Highlights:       true,
					Outline:          true,
					PointsOfInterest: true,
					Topics:           true,
					KeyPoints:        true,
				},
				Interaction: &InteractionFields{
					Speakers:  true,
					Questions: true,
				},
			},
		},
		Cursor: cursor,
	}

	body, err := c.doRequest(ctx, "POST", "/calls/extensive", req)
	if err != nil {
		return nil, err
	}

	var resp ExtensiveCallsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp, nil
}

// GetExtensiveCallsByTimeRange fetches detailed call data for a time range
func (c *Client) GetExtensiveCallsByTimeRange(ctx context.Context, fromDateTime, toDateTime time.Time, cursor string) (*ExtensiveCallsResponse, error) {
	req := ExtensiveCallsRequest{
		Filter: &CallsFilter{
			FromDateTime: fromDateTime.Format(time.RFC3339),
			ToDateTime:   toDateTime.Format(time.RFC3339),
		},
		ContentSelector: &ContentSelector{
			Context: "Extended",
			ExposedFields: &ExposedFields{
				Parties: true,
				Content: &ContentFields{
					Brief:            true,
					Highlights:       true,
					Outline:          true,
					PointsOfInterest: true,
					Topics:           true,
				},
				Interaction: &InteractionFields{
					Speakers:  true,
					Questions: true,
				},
			},
		},
		Cursor: cursor,
	}

	body, err := c.doRequest(ctx, "POST", "/calls/extensive", req)
	if err != nil {
		return nil, err
	}

	var resp ExtensiveCallsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp, nil
}

// TranscriptRequest is the request body for getting call transcripts
type TranscriptRequest struct {
	Filter *CallsFilter `json:"filter,omitempty"`
}

// TranscriptResponse is the response from the transcript endpoint
type TranscriptResponse struct {
	RequestID       string           `json:"requestId"`
	CallTranscripts []CallTranscript `json:"callTranscripts"`
	Records         *Records         `json:"records,omitempty"`
}

// CallTranscript represents a transcript for a single call
type CallTranscript struct {
	CallID     string              `json:"callId"`
	Transcript []TranscriptSegment `json:"transcript"`
}

// TranscriptSegment represents a segment of the transcript
type TranscriptSegment struct {
	SpeakerID string     `json:"speakerId"`
	Topic     string     `json:"topic,omitempty"`
	Sentences []Sentence `json:"sentences"`
}

// Sentence represents a single sentence in the transcript
type Sentence struct {
	Start float64 `json:"start"` // Start time in milliseconds (despite Gong docs saying seconds)
	End   float64 `json:"end"`   // End time in milliseconds (despite Gong docs saying seconds)
	Text  string  `json:"text"`
}

// GetTranscripts fetches transcripts for a list of call IDs
func (c *Client) GetTranscripts(ctx context.Context, callIDs []string) (*TranscriptResponse, error) {
	req := TranscriptRequest{
		Filter: &CallsFilter{
			CallIDs: callIDs,
		},
	}

	body, err := c.doRequest(ctx, "POST", "/calls/transcript", req)
	if err != nil {
		return nil, err
	}

	var resp TranscriptResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp, nil
}

// ListUsers fetches all users
func (c *Client) ListUsers(ctx context.Context, cursor string) (*UsersResponse, error) {
	path := "/users"
	if cursor != "" {
		path += "?cursor=" + cursor
	}

	body, err := c.doRequest(ctx, "GET", path, nil)
	if err != nil {
		return nil, err
	}

	var resp UsersResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp, nil
}
