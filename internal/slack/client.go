package slack

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// SlackClient defines the interface for Slack API interactions
type SlackClient interface {
	GetConversationHistory(ctx context.Context, channelID string, opts HistoryOpts) (*HistoryResponse, error)
	GetConversationReplies(ctx context.Context, channelID, threadTS string) (*RepliesResponse, error)
	GetUserInfo(ctx context.Context, userID string) (*User, error)
	GetReactions(ctx context.Context, channelID, messageTS string) ([]Reaction, error)
}

// Ensure Client implements SlackClient
var _ SlackClient = (*Client)(nil)

// Client is a Slack API client
type Client struct {
	token      string
	httpClient *http.Client
	baseURL    string
}

// NewClient creates a new Slack API client
func NewClient(token string) *Client {
	return &Client{
		token:      token,
		httpClient: &http.Client{Timeout: 30 * time.Second},
		baseURL:    "https://slack.com/api",
	}
}

// doRequest performs an authenticated request to the Slack API
func (c *Client) doRequest(ctx context.Context, method, path string, params url.Values) ([]byte, error) {
	reqURL := c.baseURL + path
	if params != nil {
		reqURL += "?" + params.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, method, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	// Handle rate limiting
	if resp.StatusCode == 429 {
		retryAfter := resp.Header.Get("Retry-After")
		return nil, fmt.Errorf("rate limited, retry after %s seconds", retryAfter)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	return body, nil
}

// GetConversationHistory fetches messages from a channel
func (c *Client) GetConversationHistory(ctx context.Context, channelID string, opts HistoryOpts) (*HistoryResponse, error) {
	params := url.Values{
		"channel": {channelID},
	}
	if opts.Oldest != "" {
		params.Set("oldest", opts.Oldest)
	}
	if opts.Latest != "" {
		params.Set("latest", opts.Latest)
	}
	if opts.Cursor != "" {
		params.Set("cursor", opts.Cursor)
	}
	if opts.Limit > 0 {
		params.Set("limit", strconv.Itoa(opts.Limit))
	} else {
		params.Set("limit", "100")
	}

	body, err := c.doRequest(ctx, "GET", "/conversations.history", params)
	if err != nil {
		return nil, err
	}

	var resp HistoryResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	if !resp.OK {
		return nil, fmt.Errorf("Slack API error: %s", resp.Error)
	}

	return &resp, nil
}

// GetConversationReplies fetches thread replies
func (c *Client) GetConversationReplies(ctx context.Context, channelID, threadTS string) (*RepliesResponse, error) {
	params := url.Values{
		"channel": {channelID},
		"ts":      {threadTS},
	}

	body, err := c.doRequest(ctx, "GET", "/conversations.replies", params)
	if err != nil {
		return nil, err
	}

	var resp RepliesResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	if !resp.OK {
		return nil, fmt.Errorf("Slack API error: %s", resp.Error)
	}

	return &resp, nil
}

// GetUserInfo fetches user details
func (c *Client) GetUserInfo(ctx context.Context, userID string) (*User, error) {
	params := url.Values{
		"user": {userID},
	}

	body, err := c.doRequest(ctx, "GET", "/users.info", params)
	if err != nil {
		return nil, err
	}

	var resp UserResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	if !resp.OK {
		return nil, fmt.Errorf("Slack API error: %s", resp.Error)
	}

	return &resp.User, nil
}

// GetReactions fetches reactions for a message
func (c *Client) GetReactions(ctx context.Context, channelID, messageTS string) ([]Reaction, error) {
	params := url.Values{
		"channel":   {channelID},
		"timestamp": {messageTS},
	}

	body, err := c.doRequest(ctx, "GET", "/reactions.get", params)
	if err != nil {
		return nil, err
	}

	var resp ReactionsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	if !resp.OK {
		// No reactions is not an error
		if resp.Error == "no_item_found" {
			return nil, nil
		}
		return nil, fmt.Errorf("Slack API error: %s", resp.Error)
	}

	return resp.Message.Reactions, nil
}
