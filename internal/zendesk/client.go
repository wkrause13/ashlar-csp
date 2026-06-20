package zendesk

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// maxAttachmentSize is the maximum size for attachment downloads (50MB, matches Zendesk's default max).
const maxAttachmentSize = 50 << 20

// ZendeskClient defines the interface for interacting with the Zendesk API.
// This interface enables mocking for unit tests.
type ZendeskClient interface {
	// ListRecentTickets fetches tickets using the incremental export API.
	// For a full sync, pass a zero time and cursor=0.
	// For incremental sync, pass the last sync time and cursor=0.
	ListRecentTickets(ctx context.Context, since time.Time, cursor int64) (*TicketsResponse, error)
	// SearchTickets runs a Zendesk Search API query (type:ticket ...) and
	// returns all matching tickets, walking pagination internally.
	SearchTickets(ctx context.Context, query string) ([]Ticket, error)
	// GetUser fetches a single user by ID
	GetUser(ctx context.Context, userID int64) (*User, error)
	// GetUsers fetches multiple users by IDs (batch)
	GetUsers(ctx context.Context, userIDs []int64) ([]User, error)
	// GetOrganization fetches a single organization by ID
	GetOrganization(ctx context.Context, orgID int64) (*Organization, error)
	// GetOrganizations fetches multiple organizations by IDs (batch)
	GetOrganizations(ctx context.Context, orgIDs []int64) ([]Organization, error)
	// ListOrganizations fetches all organizations from Zendesk
	ListOrganizations(ctx context.Context, page int) (*OrganizationsResponse, error)
	// GetTicketComments fetches all comments for a ticket
	GetTicketComments(ctx context.Context, ticketID int64) ([]Comment, error)
	// GetTicketCommentCount returns the total comment count for a ticket via
	// a cheap probe (per_page=1). Used to short-circuit GetTicketComments
	// when the DB already has every comment.
	GetTicketCommentCount(ctx context.Context, ticketID int64) (int, error)
	// GetTicket fetches a single ticket by Zendesk numeric id. The response
	// is the bare ticket only — no comments, users, or other entities are
	// sideloaded. Intended for the webhook processor's bootstrap path
	// (fetching a parent ticket that arrived as a comment_added event before
	// its ticket.created/updated counterpart). Other callers should prefer
	// ListRecentTickets or SearchTickets, which carry richer context.
	GetTicket(ctx context.Context, ticketID int64) (*Ticket, error)
	// GetSubdomain returns the Zendesk subdomain for URL construction
	GetSubdomain() string
	// DownloadAttachment downloads an attachment by URL and returns the raw bytes.
	DownloadAttachment(ctx context.Context, attachmentURL string) ([]byte, error)
}

// Ensure Client implements ZendeskClient
var _ ZendeskClient = (*Client)(nil)

// Client is a Zendesk API client
type Client struct {
	subdomain      string
	email          string
	apiToken       string
	httpClient     *http.Client
	downloadClient *http.Client
	baseURL        string
}

// NewClient creates a new Zendesk API client
func NewClient(subdomain, email, apiToken string) *Client {
	return &Client{
		subdomain:      subdomain,
		email:          email,
		apiToken:       apiToken,
		httpClient:     &http.Client{Timeout: 2 * time.Minute},
		downloadClient: &http.Client{Timeout: 5 * time.Minute},
		baseURL:        fmt.Sprintf("https://%s.zendesk.com/api/v2", subdomain),
	}
}

// GetSubdomain returns the Zendesk subdomain for URL construction
func (c *Client) GetSubdomain() string {
	return c.subdomain
}

// doRequest performs an authenticated request to the Zendesk API
func (c *Client) doRequest(ctx context.Context, method, path string) ([]byte, error) {
	url := c.baseURL + path

	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	// Basic auth with email/token:api_token
	req.SetBasicAuth(c.email+"/token", c.apiToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	return body, nil
}

// Ticket represents a Zendesk ticket
type Ticket struct {
	ID             int64         `json:"id"`
	URL            string        `json:"url"`
	Subject        string        `json:"subject"`
	Description    string        `json:"description"`
	Status         string        `json:"status"`
	Priority       string        `json:"priority"`
	RequesterID    int64         `json:"requester_id"`
	AssigneeID     *int64        `json:"assignee_id"`
	OrganizationID *int64        `json:"organization_id"`
	Tags           []string      `json:"tags"`
	CustomFields   []CustomField `json:"custom_fields"`
	CreatedAt      time.Time     `json:"created_at"`
	UpdatedAt      time.Time     `json:"updated_at"`
}

// TicketsResponse is the API response for listing tickets
type TicketsResponse struct {
	Tickets      []Ticket `json:"tickets"`
	NextPage     string   `json:"next_page"`
	PreviousPage string   `json:"previous_page"`
	Count        int      `json:"count"`
	EndTime      int64    `json:"end_time"`      // For incremental API
	EndOfStream  bool     `json:"end_of_stream"` // For incremental API
}

// ListRecentTickets fetches tickets using the Zendesk incremental export API.
// This endpoint returns all tickets (including closed/solved) unlike /tickets.json
// which returns a view-scoped subset.
// cursor is the start_time (unix timestamp) - use 0 or since.Unix() for first call
func (c *Client) ListRecentTickets(ctx context.Context, since time.Time, cursor int64) (*TicketsResponse, error) {
	// Use the incremental tickets API for efficiency
	// cursor is either the initial start_time or end_time from previous response
	startTime := cursor
	if startTime == 0 {
		startTime = since.Unix()
	}
	path := fmt.Sprintf("/incremental/tickets.json?start_time=%d", startTime)

	body, err := c.doRequest(ctx, "GET", path)
	if err != nil {
		return nil, err
	}

	var resp TicketsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp, nil
}

// searchResponse mirrors the Zendesk /search.json payload for ticket queries.
type searchResponse struct {
	Results  []Ticket `json:"results"`
	NextPage string   `json:"next_page"`
	Count    int      `json:"count"`
}

// SearchTickets runs the Zendesk Search API with the given query and returns
// every matching ticket, walking next_page links until exhausted. The query
// should be pre-formatted Zendesk search syntax (e.g.
// `type:ticket custom_field_49219970297108:true`). Callers are responsible
// for narrowing the result set under Zendesk's 1000-result Search API cap;
// if you might exceed it, partition the query (e.g. by created date range).
func (c *Client) SearchTickets(ctx context.Context, query string) ([]Ticket, error) {
	path := "/search.json?query=" + url.QueryEscape(query)

	var all []Ticket
	for path != "" {
		body, err := c.doRequest(ctx, "GET", path)
		if err != nil {
			return nil, err
		}

		var resp searchResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("parsing search response: %w", err)
		}

		all = append(all, resp.Results...)

		if resp.NextPage == "" {
			break
		}
		// next_page is a fully-qualified URL; strip base so doRequest can
		// rebuild it. If it doesn't share our base (shouldn't happen) bail.
		if len(resp.NextPage) <= len(c.baseURL) || resp.NextPage[:len(c.baseURL)] != c.baseURL {
			break
		}
		path = resp.NextPage[len(c.baseURL):]
	}

	return all, nil
}

// User represents a Zendesk user
type User struct {
	ID             int64  `json:"id"`
	Email          string `json:"email"`
	Name           string `json:"name"`
	Role           string `json:"role"` // "end-user", "agent", or "admin"
	OrganizationID *int64 `json:"organization_id"`
}

// UsersResponse is the API response for listing users
type UsersResponse struct {
	Users    []User `json:"users"`
	NextPage string `json:"next_page"`
	Count    int    `json:"count"`
}

// GetUser fetches a single user by ID
func (c *Client) GetUser(ctx context.Context, userID int64) (*User, error) {
	path := fmt.Sprintf("/users/%d.json", userID)

	body, err := c.doRequest(ctx, "GET", path)
	if err != nil {
		return nil, err
	}

	var resp struct {
		User User `json:"user"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp.User, nil
}

// GetUsers fetches multiple users by IDs (batch)
func (c *Client) GetUsers(ctx context.Context, userIDs []int64) ([]User, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}

	// Build comma-separated list of IDs
	ids := ""
	for i, id := range userIDs {
		if i > 0 {
			ids += ","
		}
		ids += fmt.Sprintf("%d", id)
	}

	path := fmt.Sprintf("/users/show_many.json?ids=%s", ids)

	body, err := c.doRequest(ctx, "GET", path)
	if err != nil {
		return nil, err
	}

	var resp UsersResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return resp.Users, nil
}

// Organization represents a Zendesk organization
type Organization struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	DomainNames []string `json:"domain_names"`
}

// OrganizationsResponse is the API response for listing organizations
type OrganizationsResponse struct {
	Organizations []Organization `json:"organizations"`
	NextPage      string         `json:"next_page"`
	Count         int            `json:"count"`
}

// ListOrganizations fetches all organizations from Zendesk
func (c *Client) ListOrganizations(ctx context.Context, page int) (*OrganizationsResponse, error) {
	path := fmt.Sprintf("/organizations.json?page=%d&per_page=100", page)

	body, err := c.doRequest(ctx, "GET", path)
	if err != nil {
		return nil, err
	}

	var resp OrganizationsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp, nil
}

// GetOrganization fetches a single organization by ID
func (c *Client) GetOrganization(ctx context.Context, orgID int64) (*Organization, error) {
	path := fmt.Sprintf("/organizations/%d.json", orgID)

	body, err := c.doRequest(ctx, "GET", path)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Organization Organization `json:"organization"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp.Organization, nil
}

// GetOrganizations fetches multiple organizations by IDs (batch)
func (c *Client) GetOrganizations(ctx context.Context, orgIDs []int64) ([]Organization, error) {
	if len(orgIDs) == 0 {
		return nil, nil
	}

	// Build comma-separated list of IDs
	ids := ""
	for i, id := range orgIDs {
		if i > 0 {
			ids += ","
		}
		ids += fmt.Sprintf("%d", id)
	}

	path := fmt.Sprintf("/organizations/show_many.json?ids=%s", ids)

	body, err := c.doRequest(ctx, "GET", path)
	if err != nil {
		return nil, err
	}

	var resp OrganizationsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return resp.Organizations, nil
}

// Attachment represents a Zendesk attachment on a comment
type Attachment struct {
	ID          int64  `json:"id"`
	FileName    string `json:"file_name"`
	ContentURL  string `json:"content_url"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
}

// Comment represents a Zendesk ticket comment
type Comment struct {
	ID          int64        `json:"id"`
	Type        string       `json:"type"`
	AuthorID    int64        `json:"author_id"`
	Body        string       `json:"body"`
	HTMLBody    string       `json:"html_body"`
	Public      bool         `json:"public"`
	CreatedAt   time.Time    `json:"created_at"`
	Attachments []Attachment `json:"attachments"`
}

// CommentsResponse is the API response for listing comments
type CommentsResponse struct {
	Comments []Comment `json:"comments"`
	NextPage string    `json:"next_page"`
	Count    int       `json:"count"`
}

// GetTicketComments fetches all comments for a ticket (handles pagination)
func (c *Client) GetTicketComments(ctx context.Context, ticketID int64) ([]Comment, error) {
	var allComments []Comment
	path := fmt.Sprintf("/tickets/%d/comments.json?per_page=100", ticketID)

	for path != "" {
		body, err := c.doRequest(ctx, "GET", path)
		if err != nil {
			return nil, err
		}

		var resp CommentsResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("parsing response: %w", err)
		}

		allComments = append(allComments, resp.Comments...)

		// Check for next page - NextPage is a full URL, extract just the path
		if resp.NextPage != "" {
			// NextPage is like "https://subdomain.zendesk.com/api/v2/tickets/123/comments.json?page=2"
			// We need to strip the base URL to get just the path
			if len(resp.NextPage) > len(c.baseURL) {
				path = resp.NextPage[len(c.baseURL):]
			} else {
				break
			}
		} else {
			break
		}
	}

	return allComments, nil
}

// GetTicketCommentCount returns the total comment count for a ticket. It
// requests page=1 with per_page=1 — Zendesk returns the same `count` field
// regardless of page size, so this is the cheapest API call available for
// the probe.
func (c *Client) GetTicketCommentCount(ctx context.Context, ticketID int64) (int, error) {
	path := fmt.Sprintf("/tickets/%d/comments.json?per_page=1", ticketID)

	body, err := c.doRequest(ctx, "GET", path)
	if err != nil {
		return 0, err
	}

	var resp CommentsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return 0, fmt.Errorf("parsing response: %w", err)
	}

	return resp.Count, nil
}

// GetTicket fetches a single ticket by Zendesk numeric id. The response is
// the bare ticket only — no comments, users, or other entities are
// sideloaded. This method is intended for the webhook processor's bootstrap
// path (fetching a parent ticket that arrived as a comment_added event
// before its ticket.created/updated counterpart). Other callers should
// prefer ListRecentTickets or SearchTickets, which carry richer context.
func (c *Client) GetTicket(ctx context.Context, ticketID int64) (*Ticket, error) {
	path := fmt.Sprintf("/tickets/%d.json", ticketID)
	body, err := c.doRequest(ctx, "GET", path)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Ticket Ticket `json:"ticket"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}
	return &resp.Ticket, nil
}

// DownloadAttachment downloads an attachment by URL and returns the raw bytes.
// It enforces a size limit of maxAttachmentSize and only sends credentials
// to *.zendesk.com hosts.
func (c *Client) DownloadAttachment(ctx context.Context, attachmentURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", attachmentURL, nil)
	if err != nil {
		return nil, fmt.Errorf("creating download request: %w", err)
	}

	// Only send credentials to Zendesk hosts to avoid leaking them to CDNs
	parsed, err := url.Parse(attachmentURL)
	if err == nil && strings.HasSuffix(parsed.Hostname(), ".zendesk.com") {
		req.SetBasicAuth(c.email+"/token", c.apiToken)
	}

	resp, err := c.downloadClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("downloading attachment: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("download error %d for %s", resp.StatusCode, attachmentURL)
	}

	// Check Content-Length header for early rejection
	if resp.ContentLength > maxAttachmentSize {
		return nil, fmt.Errorf("attachment too large: %d bytes (max %d)", resp.ContentLength, maxAttachmentSize)
	}

	// Wrap body with a limit reader to enforce the size cap even if Content-Length is missing or wrong
	limited := io.LimitReader(resp.Body, maxAttachmentSize+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("reading attachment body: %w", err)
	}

	if int64(len(data)) > maxAttachmentSize {
		return nil, fmt.Errorf("attachment too large: exceeded %d bytes", maxAttachmentSize)
	}

	return data, nil
}
