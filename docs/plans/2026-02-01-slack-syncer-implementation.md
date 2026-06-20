# Slack Syncer Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Implement real-time Slack message syncing via Events API with catch-up recovery.

**Architecture:** Webhook endpoint receives Slack events, queues them for async processing. Worker processes messages, resolves authors, creates interactions. Periodic catch-up sync recovers missed events via Web API.

**Tech Stack:** Go, PostgreSQL, Slack Events API, Slack Web API

---

## Task 1: Database Migration

**Files:**
- Create: `db/migrations/032_create_slack_tables.up.sql`
- Create: `db/migrations/032_create_slack_tables.down.sql`

**Step 1: Create up migration**

```sql
-- 032_create_slack_tables.up.sql

-- Channel-to-company mappings (admin-maintained)
CREATE TABLE slack_channel_mappings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    channel_id VARCHAR(20) NOT NULL UNIQUE,
    channel_name VARCHAR(255),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_slack_channel_mappings_company ON slack_channel_mappings(company_id);
CREATE INDEX idx_slack_channel_mappings_active ON slack_channel_mappings(is_active) WHERE is_active = true;

-- Synced messages
CREATE TABLE slack_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    channel_id VARCHAR(20) NOT NULL,
    message_ts VARCHAR(50) NOT NULL,
    thread_ts VARCHAR(50),
    company_id UUID REFERENCES companies(id) ON DELETE SET NULL,
    author_slack_id VARCHAR(20),
    author_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    author_name VARCHAR(255),
    author_email VARCHAR(255),
    content TEXT,
    attachments JSONB,
    is_ticketed BOOLEAN NOT NULL DEFAULT false,
    occurred_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(channel_id, message_ts)
);

CREATE INDEX idx_slack_messages_company ON slack_messages(company_id);
CREATE INDEX idx_slack_messages_channel ON slack_messages(channel_id);
CREATE INDEX idx_slack_messages_thread ON slack_messages(channel_id, thread_ts) WHERE thread_ts IS NOT NULL;
CREATE INDEX idx_slack_messages_occurred ON slack_messages(occurred_at);
CREATE INDEX idx_slack_messages_ticketed ON slack_messages(is_ticketed) WHERE is_ticketed = true;

-- Event cursor for catch-up sync
CREATE TABLE slack_event_cursors (
    id INTEGER PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    last_event_ts TIMESTAMPTZ,
    last_catch_up_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Initialize singleton row
INSERT INTO slack_event_cursors (id) VALUES (1);

-- Trigger to auto-delete interactions when slack_message is deleted
CREATE OR REPLACE FUNCTION delete_slack_message_interactions()
RETURNS TRIGGER AS $$
BEGIN
    DELETE FROM interactions
    WHERE source_type = 'slack_message'
    AND source_record_id = OLD.id;
    RETURN OLD;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_delete_slack_message_interactions
BEFORE DELETE ON slack_messages
FOR EACH ROW
EXECUTE FUNCTION delete_slack_message_interactions();
```

**Step 2: Create down migration**

```sql
-- 032_create_slack_tables.down.sql

DROP TRIGGER IF EXISTS trg_delete_slack_message_interactions ON slack_messages;
DROP FUNCTION IF EXISTS delete_slack_message_interactions();
DROP TABLE IF EXISTS slack_event_cursors;
DROP TABLE IF EXISTS slack_messages;
DROP TABLE IF EXISTS slack_channel_mappings;
```

**Step 3: Apply migration**

Run: `make migrate-up`
Expected: Migration applies successfully

**Step 4: Commit**

```bash
git add db/migrations/032_create_slack_tables.up.sql db/migrations/032_create_slack_tables.down.sql
git commit -m "feat(slack): add database tables for Slack syncer"
```

---

## Task 2: SQL Queries

**Files:**
- Create: `db/queries/slack_messages.sql`

**Step 1: Create sqlc queries**

```sql
-- name: UpsertSlackChannelMapping :one
INSERT INTO slack_channel_mappings (channel_id, channel_name, company_id, is_active)
VALUES ($1, $2, $3, $4)
ON CONFLICT (channel_id) DO UPDATE SET
    channel_name = EXCLUDED.channel_name,
    company_id = EXCLUDED.company_id,
    is_active = EXCLUDED.is_active,
    updated_at = now()
RETURNING *;

-- name: GetSlackChannelMapping :one
SELECT * FROM slack_channel_mappings WHERE channel_id = $1;

-- name: ListActiveSlackChannelMappings :many
SELECT * FROM slack_channel_mappings WHERE is_active = true ORDER BY channel_name;

-- name: ListSlackChannelMappings :many
SELECT * FROM slack_channel_mappings ORDER BY channel_name;

-- name: DisableSlackChannel :exec
UPDATE slack_channel_mappings SET is_active = false, updated_at = now() WHERE channel_id = $1;

-- name: EnableSlackChannel :exec
UPDATE slack_channel_mappings SET is_active = true, updated_at = now() WHERE channel_id = $1;

-- name: UpsertSlackMessage :one
INSERT INTO slack_messages (
    channel_id, message_ts, thread_ts, company_id,
    author_slack_id, author_user_id, author_name, author_email,
    content, attachments, is_ticketed, occurred_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
ON CONFLICT (channel_id, message_ts) DO UPDATE SET
    content = EXCLUDED.content,
    attachments = EXCLUDED.attachments,
    is_ticketed = EXCLUDED.is_ticketed,
    updated_at = now()
RETURNING *;

-- name: GetSlackMessage :one
SELECT * FROM slack_messages WHERE channel_id = $1 AND message_ts = $2;

-- name: GetSlackMessageByID :one
SELECT * FROM slack_messages WHERE id = $1;

-- name: ListSlackMessagesInThread :many
SELECT * FROM slack_messages
WHERE channel_id = $1 AND (thread_ts = $2 OR message_ts = $2)
ORDER BY occurred_at;

-- name: MarkSlackThreadTicketed :exec
UPDATE slack_messages
SET is_ticketed = true, updated_at = now()
WHERE channel_id = $1 AND (thread_ts = $2 OR message_ts = $2);

-- name: IsSlackThreadTicketed :one
SELECT EXISTS(
    SELECT 1 FROM slack_messages
    WHERE channel_id = $1 AND message_ts = $2 AND is_ticketed = true
) AS is_ticketed;

-- name: ListSlackMessagesForCatchup :many
SELECT * FROM slack_messages
WHERE channel_id = $1 AND occurred_at > $2
ORDER BY occurred_at;

-- name: GetSlackEventCursor :one
SELECT * FROM slack_event_cursors WHERE id = 1;

-- name: UpdateSlackEventCursor :exec
UPDATE slack_event_cursors
SET last_event_ts = $1, last_catch_up_at = $2, updated_at = now()
WHERE id = 1;

-- name: DeleteSlackInteractionsByConversationKey :exec
DELETE FROM interactions
WHERE source_type = 'slack_message'
AND conversation_key = $1;
```

**Step 2: Generate Go code**

Run: `make sqlc`
Expected: No errors, generates `internal/db/slack_messages.sql.go`

**Step 3: Commit**

```bash
git add db/queries/slack_messages.sql
git commit -m "feat(slack): add sqlc queries for Slack tables"
```

---

## Task 3: Add SourceType Constant

**Files:**
- Modify: `internal/interactions/domain.go`

**Step 1: Add slack message source type**

Add after line 17 (after `SourceTypeCalendarEvent`):

```go
	SourceTypeSlackMessage SourceType = "slack_message"
```

**Step 2: Update AllSourceTypes**

Add `SourceTypeSlackMessage` to the `AllSourceTypes()` function slice.

**Step 3: Verify build**

Run: `go build ./internal/interactions/...`
Expected: No errors

**Step 4: Commit**

```bash
git add internal/interactions/domain.go
git commit -m "feat(slack): add SourceTypeSlackMessage constant"
```

---

## Task 4: Configuration

**Files:**
- Modify: `internal/config/config.go`

**Step 1: Add Slack fields to Config struct**

Add after line 70 (after ChurnSoloProducts):

```go
	// Slack
	SlackBotToken      string
	SlackSigningSecret string
```

**Step 2: Add config loading in Load()**

Add after the ChurnSoloProducts lines (around line 147):

```go
		// Slack
		SlackBotToken:      getEnv("SLACK_BOT_TOKEN", ""),
		SlackSigningSecret: getEnv("SLACK_SIGNING_SECRET", ""),
```

**Step 3: Add validation method**

Add after `GongConfigured()` function:

```go
// ValidateSlack checks that required Slack configuration is present
func (c *Config) ValidateSlack() error {
	if c.SlackBotToken == "" {
		return fmt.Errorf("SLACK_BOT_TOKEN is required")
	}
	if c.SlackSigningSecret == "" {
		return fmt.Errorf("SLACK_SIGNING_SECRET is required")
	}
	return nil
}

// SlackConfigured returns true if Slack credentials are configured
func (c *Config) SlackConfigured() bool {
	return c.SlackBotToken != "" && c.SlackSigningSecret != ""
}
```

**Step 4: Verify build**

Run: `go build ./internal/config/...`
Expected: No errors

**Step 5: Commit**

```bash
git add internal/config/config.go
git commit -m "feat(slack): add Slack configuration fields"
```

---

## Task 5: Slack Types

**Files:**
- Create: `internal/slack/types.go`

**Step 1: Create types file**

```go
package slack

import "time"

// Message represents a Slack message from the API
type Message struct {
	Type      string  `json:"type"`
	User      string  `json:"user"`
	Text      string  `json:"text"`
	TS        string  `json:"ts"`
	ThreadTS  string  `json:"thread_ts,omitempty"`
	Channel   string  `json:"channel"`
	ReplyCount int    `json:"reply_count,omitempty"`
	Reactions []Reaction `json:"reactions,omitempty"`
}

// Reaction represents a Slack reaction
type Reaction struct {
	Name  string   `json:"name"`
	Users []string `json:"users"`
	Count int      `json:"count"`
}

// User represents a Slack user
type User struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	RealName string      `json:"real_name"`
	Profile  UserProfile `json:"profile"`
}

// UserProfile contains user profile details
type UserProfile struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	RealName    string `json:"real_name"`
}

// HistoryOpts contains options for conversation history requests
type HistoryOpts struct {
	Oldest string
	Latest string
	Cursor string
	Limit  int
}

// HistoryResponse is the response from conversations.history
type HistoryResponse struct {
	OK               bool      `json:"ok"`
	Messages         []Message `json:"messages"`
	HasMore          bool      `json:"has_more"`
	ResponseMetadata struct {
		NextCursor string `json:"next_cursor"`
	} `json:"response_metadata"`
	Error string `json:"error,omitempty"`
}

// RepliesResponse is the response from conversations.replies
type RepliesResponse struct {
	OK       bool      `json:"ok"`
	Messages []Message `json:"messages"`
	HasMore  bool      `json:"has_more"`
	Error    string    `json:"error,omitempty"`
}

// UserResponse is the response from users.info
type UserResponse struct {
	OK    bool   `json:"ok"`
	User  User   `json:"user"`
	Error string `json:"error,omitempty"`
}

// ReactionsResponse is the response from reactions.get
type ReactionsResponse struct {
	OK      bool    `json:"ok"`
	Message Message `json:"message"`
	Error   string  `json:"error,omitempty"`
}

// Event types for Events API
type EventWrapper struct {
	Token     string `json:"token"`
	TeamID    string `json:"team_id"`
	APIAppID  string `json:"api_app_id"`
	Type      string `json:"type"`
	Challenge string `json:"challenge,omitempty"`
	Event     Event  `json:"event"`
	EventTime int64  `json:"event_time"`
}

// Event represents a Slack event payload
type Event struct {
	Type           string `json:"type"`
	User           string `json:"user"`
	Text           string `json:"text"`
	TS             string `json:"ts"`
	ThreadTS       string `json:"thread_ts,omitempty"`
	Channel        string `json:"channel"`
	ChannelType    string `json:"channel_type"`
	EventTS        string `json:"event_ts"`
	// For reaction events
	Reaction       string    `json:"reaction,omitempty"`
	ItemUser       string    `json:"item_user,omitempty"`
	Item           EventItem `json:"item,omitempty"`
}

// EventItem represents the item a reaction was added to
type EventItem struct {
	Type    string `json:"type"`
	Channel string `json:"channel"`
	TS      string `json:"ts"`
}

// SyncResult contains the results of a sync operation
type SyncResult struct {
	EventsReceived    int
	MessagesProcessed int
	MessagesSaved     int
	ThreadsTicketed   int
	InteractionsCreated int
	Errors            int
	Duration          time.Duration
}
```

**Step 2: Verify build**

Run: `go build ./internal/slack/...`
Expected: No errors

**Step 3: Commit**

```bash
git add internal/slack/types.go
git commit -m "feat(slack): add Slack API types"
```

---

## Task 6: Slack Client

**Files:**
- Create: `internal/slack/client.go`

**Step 1: Create client interface and implementation**

```go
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
```

**Step 2: Write test file**

Create `internal/slack/client_test.go`:

```go
package slack

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewClient(t *testing.T) {
	client := NewClient("xoxb-test-token")
	if client == nil {
		t.Fatal("expected non-nil client")
	}
	if client.token != "xoxb-test-token" {
		t.Errorf("expected token 'xoxb-test-token', got %q", client.token)
	}
}

func TestGetUserInfo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing or invalid Authorization header")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"ok": true,
			"user": {
				"id": "U123",
				"name": "testuser",
				"profile": {
					"email": "test@example.com",
					"display_name": "Test User"
				}
			}
		}`))
	}))
	defer server.Close()

	client := &Client{
		token:      "test-token",
		httpClient: http.DefaultClient,
		baseURL:    server.URL,
	}

	user, err := client.GetUserInfo(context.Background(), "U123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user.ID != "U123" {
		t.Errorf("expected user ID 'U123', got %q", user.ID)
	}
	if user.Profile.Email != "test@example.com" {
		t.Errorf("expected email 'test@example.com', got %q", user.Profile.Email)
	}
}
```

**Step 3: Run tests**

Run: `go test ./internal/slack/... -v`
Expected: PASS

**Step 4: Commit**

```bash
git add internal/slack/client.go internal/slack/client_test.go
git commit -m "feat(slack): add Slack API client"
```

---

## Task 7: Webhook Signature Verification

**Files:**
- Create: `internal/slack/verify.go`

**Step 1: Create signature verification**

```go
package slack

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

const (
	// SlackSignatureVersion is the version prefix for Slack signatures
	SlackSignatureVersion = "v0"
	// SignatureMaxAge is the maximum age of a valid signature (5 minutes)
	SignatureMaxAge = 5 * time.Minute
)

// VerifySignature verifies the Slack request signature
func VerifySignature(r *http.Request, signingSecret string) ([]byte, error) {
	timestamp := r.Header.Get("X-Slack-Request-Timestamp")
	signature := r.Header.Get("X-Slack-Signature")

	if timestamp == "" || signature == "" {
		return nil, fmt.Errorf("missing signature headers")
	}

	// Parse timestamp
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid timestamp: %w", err)
	}

	// Check timestamp is recent (prevent replay attacks)
	requestTime := time.Unix(ts, 0)
	if time.Since(requestTime) > SignatureMaxAge {
		return nil, fmt.Errorf("request too old")
	}

	// Read body
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fmt.Errorf("reading body: %w", err)
	}
	// Restore body for later use
	r.Body = io.NopCloser(bytes.NewBuffer(body))

	// Compute expected signature
	baseString := fmt.Sprintf("%s:%s:%s", SlackSignatureVersion, timestamp, string(body))
	mac := hmac.New(sha256.New, []byte(signingSecret))
	mac.Write([]byte(baseString))
	expectedSig := SlackSignatureVersion + "=" + hex.EncodeToString(mac.Sum(nil))

	// Compare signatures
	if !hmac.Equal([]byte(signature), []byte(expectedSig)) {
		return nil, fmt.Errorf("invalid signature")
	}

	return body, nil
}
```

**Step 2: Write test**

Create `internal/slack/verify_test.go`:

```go
package slack

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestVerifySignature(t *testing.T) {
	signingSecret := "test-secret"
	body := []byte(`{"type":"event_callback"}`)
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)

	// Compute valid signature
	baseString := fmt.Sprintf("v0:%s:%s", timestamp, string(body))
	mac := hmac.New(sha256.New, []byte(signingSecret))
	mac.Write([]byte(baseString))
	signature := "v0=" + hex.EncodeToString(mac.Sum(nil))

	t.Run("valid signature", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/slack/events", bytes.NewReader(body))
		req.Header.Set("X-Slack-Request-Timestamp", timestamp)
		req.Header.Set("X-Slack-Signature", signature)

		resultBody, err := VerifySignature(req, signingSecret)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !bytes.Equal(resultBody, body) {
			t.Error("body mismatch")
		}
	})

	t.Run("invalid signature", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/slack/events", bytes.NewReader(body))
		req.Header.Set("X-Slack-Request-Timestamp", timestamp)
		req.Header.Set("X-Slack-Signature", "v0=invalid")

		_, err := VerifySignature(req, signingSecret)
		if err == nil {
			t.Error("expected error for invalid signature")
		}
	})

	t.Run("missing headers", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/slack/events", bytes.NewReader(body))

		_, err := VerifySignature(req, signingSecret)
		if err == nil {
			t.Error("expected error for missing headers")
		}
	})

	t.Run("old timestamp", func(t *testing.T) {
		oldTimestamp := strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10)
		oldBaseString := fmt.Sprintf("v0:%s:%s", oldTimestamp, string(body))
		oldMac := hmac.New(sha256.New, []byte(signingSecret))
		oldMac.Write([]byte(oldBaseString))
		oldSig := "v0=" + hex.EncodeToString(oldMac.Sum(nil))

		req := httptest.NewRequest("POST", "/api/slack/events", bytes.NewReader(body))
		req.Header.Set("X-Slack-Request-Timestamp", oldTimestamp)
		req.Header.Set("X-Slack-Signature", oldSig)

		_, err := VerifySignature(req, signingSecret)
		if err == nil {
			t.Error("expected error for old timestamp")
		}
	})
}
```

**Step 3: Run tests**

Run: `go test ./internal/slack/... -v`
Expected: PASS

**Step 4: Commit**

```bash
git add internal/slack/verify.go internal/slack/verify_test.go
git commit -m "feat(slack): add webhook signature verification"
```

---

## Task 8: Event Processor

**Files:**
- Create: `internal/slack/processor.go`

**Step 1: Create processor**

```go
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
		// Try to match to internal user
		if author.Profile.Email != "" {
			userID, _ := p.queries.GetUserIDByEmail(ctx, author.Profile.Email)
			if userID.Valid {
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
		MessageTs: threadTS,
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
func (p *Processor) createInteraction(ctx context.Context, msg db.UpsertSlackMessageRow, mapping db.SlackChannelMapping) error {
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
	metadata := map[string]interface{}{
		"channel_id":      msg.ChannelID,
		"channel_name":    mapping.ChannelName,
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
	channelName := mapping.ChannelName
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
```

**Step 2: Write test**

Create `internal/slack/processor_test.go`:

```go
package slack

import (
	"testing"
	"time"
)

func TestParseSlackTimestamp(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantYear int
	}{
		{"valid timestamp", "1704067200.123456", 2024},
		{"no micros", "1704067200", 2024},
		{"empty", "", time.Now().Year()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseSlackTimestamp(tt.input)
			if result.Year() != tt.wantYear {
				t.Errorf("expected year %d, got %d", tt.wantYear, result.Year())
			}
		})
	}
}
```

**Step 3: Verify build**

Run: `go build ./internal/slack/...`
Expected: No errors (tests may fail until DB queries are generated)

**Step 4: Commit**

```bash
git add internal/slack/processor.go internal/slack/processor_test.go
git commit -m "feat(slack): add event processor"
```

---

## Task 9: Catch-up Sync

**Files:**
- Create: `internal/slack/catchup.go`

**Step 1: Create catch-up syncer**

```go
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
```

**Step 2: Verify build**

Run: `go build ./internal/slack/...`
Expected: No errors

**Step 3: Commit**

```bash
git add internal/slack/catchup.go
git commit -m "feat(slack): add catch-up syncer"
```

---

## Task 10: CLI Commands

**Files:**
- Create: `cmd/sync/sync_slack.go`

**Step 1: Create Slack sync command**

```go
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/slack"
)

var (
	slackCatchupFlag  bool
	slackChannelFlag  string
	slackWindowFlag   string
)

func newSlackSyncCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "slack",
		Short: "Sync messages from Slack",
		Run:   runSlackSync,
	}

	cmd.Flags().BoolVar(&slackCatchupFlag, "catch-up", false, "Run catch-up sync to recover missed events")
	cmd.Flags().StringVar(&slackChannelFlag, "channel", "", "Sync specific channel ID only")
	cmd.Flags().StringVar(&slackWindowFlag, "window", "24h", "How far back to look for catch-up sync")

	return cmd
}

func runSlackSync(cmd *cobra.Command, args []string) {
	ctx := context.Background()

	if err := cfg.ValidateSlack(); err != nil {
		logger.Error("Slack configuration error", "error", err)
		fmt.Println("Please set SLACK_BOT_TOKEN and SLACK_SIGNING_SECRET environment variables")
		os.Exit(1)
	}

	pool := getPool(ctx)
	defer pool.Close()

	queries := getQueries(pool)

	client := slack.NewClient(cfg.SlackBotToken)

	if slackCatchupFlag {
		syncer := slack.NewCatchupSyncer(client, queries, logger)

		// Parse window duration
		window, err := time.ParseDuration(slackWindowFlag)
		if err != nil {
			logger.Error("invalid window duration", "error", err)
			os.Exit(1)
		}

		since := time.Now().Add(-window)
		fmt.Printf("Running Slack catch-up sync (looking back %s)...\n", slackWindowFlag)

		result, err := syncer.Sync(ctx, since)
		if err != nil {
			logger.Error("Slack catch-up sync failed", "error", err)
			os.Exit(1)
		}

		fmt.Printf("\nSlack catch-up sync complete:\n")
		fmt.Printf("  Messages processed: %d\n", result.MessagesProcessed)
		fmt.Printf("  Messages saved:     %d\n", result.MessagesSaved)
		fmt.Printf("  Threads ticketed:   %d\n", result.ThreadsTicketed)
		fmt.Printf("  Errors:             %d\n", result.Errors)
		fmt.Printf("  Duration:           %s\n", result.Duration)
	} else {
		fmt.Println("Slack sync runs via Events API webhook.")
		fmt.Println("Use --catch-up to run a catch-up sync for missed events.")
		fmt.Println("")
		fmt.Println("Channel mappings:")

		mappings, err := queries.ListSlackChannelMappings(ctx)
		if err != nil {
			logger.Error("failed to list channel mappings", "error", err)
			os.Exit(1)
		}

		if len(mappings) == 0 {
			fmt.Println("  (no channel mappings configured)")
			fmt.Println("")
			fmt.Println("Use 'c360 slack add-channel' to add channel mappings.")
		} else {
			for _, m := range mappings {
				status := "active"
				if !m.IsActive {
					status = "disabled"
				}
				fmt.Printf("  %s (#%s) -> %s [%s]\n",
					m.ChannelID, m.ChannelName, m.CompanyID, status)
			}
		}
	}
}
```

**Step 2: Register command in main.go**

Add to `cmd/sync/main.go` after line 61:

```go
	syncCmd.AddCommand(newSlackSyncCmd())
```

**Step 3: Verify build**

Run: `go build ./cmd/sync/...`
Expected: No errors

**Step 4: Commit**

```bash
git add cmd/sync/sync_slack.go cmd/sync/main.go
git commit -m "feat(slack): add CLI sync command"
```

---

## Task 11: API Webhook Handler

**Files:**
- Create: `internal/api/slack_events_handler.go`
- Modify: `internal/api/server.go`

**Step 1: Create webhook handler**

```go
package api

import (
	"encoding/json"
	"net/http"

	"github.com/solo-io/customer360/internal/slack"
)

// handleSlackEvents handles POST /api/slack/events
func (s *Server) handleSlackEvents(w http.ResponseWriter, r *http.Request) {
	// Verify signature
	body, err := slack.VerifySignature(r, s.cfg.SlackSigningSecret)
	if err != nil {
		s.logger.Warn("Slack signature verification failed", "error", err)
		s.errorResponse(w, http.StatusUnauthorized, "Invalid signature")
		return
	}

	// Parse event wrapper
	var wrapper slack.EventWrapper
	if err := json.Unmarshal(body, &wrapper); err != nil {
		s.logger.Error("failed to parse Slack event", "error", err)
		s.errorResponse(w, http.StatusBadRequest, "Invalid JSON")
		return
	}

	// Handle URL verification challenge
	if wrapper.Type == "url_verification" {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte(wrapper.Challenge))
		return
	}

	// Acknowledge immediately (must respond within 3 seconds)
	w.WriteHeader(http.StatusOK)

	// Process event asynchronously
	if wrapper.Type == "event_callback" {
		go s.processSlackEvent(wrapper.Event)
	}
}

// processSlackEvent processes a Slack event asynchronously
func (s *Server) processSlackEvent(event slack.Event) {
	ctx := r.Context() // Note: This won't work in goroutine, need background context

	// Create background context since we're in a goroutine
	ctx := context.Background()

	client := slack.NewClient(s.cfg.SlackBotToken)
	processor := slack.NewProcessor(client, s.queries, s.logger)

	switch event.Type {
	case "message":
		// Skip bot messages, message_changed, message_deleted subtypes
		if event.User == "" {
			return
		}
		if err := processor.ProcessMessageEvent(ctx, event); err != nil {
			s.logger.Error("failed to process message event", "error", err)
		}

	case "reaction_added":
		if err := processor.ProcessReactionEvent(ctx, event); err != nil {
			s.logger.Error("failed to process reaction event", "error", err)
		}
	}
}
```

**Step 2: Register route in server.go**

Add to `registerRoutes()` function:

```go
	// Slack Events API webhook
	mux.HandleFunc("POST /api/slack/events", s.handleSlackEvents)
```

**Step 3: Verify build**

Run: `go build ./internal/api/...`
Expected: No errors

**Step 4: Commit**

```bash
git add internal/api/slack_events_handler.go internal/api/server.go
git commit -m "feat(slack): add Events API webhook handler"
```

---

## Task 12: CLI Channel Management

**Files:**
- Create: `cmd/cli/slack.go`

**Step 1: Create channel management commands**

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/db"
)

func newSlackCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "slack",
		Short: "Manage Slack channel mappings",
	}

	cmd.AddCommand(newSlackAddChannelCmd())
	cmd.AddCommand(newSlackListChannelsCmd())
	cmd.AddCommand(newSlackDisableChannelCmd())
	cmd.AddCommand(newSlackEnableChannelCmd())

	return cmd
}

func newSlackAddChannelCmd() *cobra.Command {
	var channelID, channelName, companyID string

	cmd := &cobra.Command{
		Use:   "add-channel",
		Short: "Add a Slack channel mapping",
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()

			if channelID == "" {
				fmt.Println("Error: --channel-id is required")
				os.Exit(1)
			}
			if companyID == "" {
				fmt.Println("Error: --company-id is required")
				os.Exit(1)
			}

			parsedCompanyID, err := uuid.Parse(companyID)
			if err != nil {
				fmt.Printf("Error: invalid company-id: %v\n", err)
				os.Exit(1)
			}

			pool := getPool(ctx)
			defer pool.Close()

			queries := db.New(pool)

			mapping, err := queries.UpsertSlackChannelMapping(ctx, db.UpsertSlackChannelMappingParams{
				ChannelID:   channelID,
				ChannelName: pgtype.Text{String: channelName, Valid: channelName != ""},
				CompanyID:   pgtype.UUID{Bytes: parsedCompanyID, Valid: true},
				IsActive:    true,
			})
			if err != nil {
				logger.Error("failed to add channel mapping", "error", err)
				os.Exit(1)
			}

			fmt.Printf("Added channel mapping:\n")
			fmt.Printf("  Channel ID:   %s\n", mapping.ChannelID)
			fmt.Printf("  Channel Name: %s\n", mapping.ChannelName.String)
			fmt.Printf("  Company ID:   %s\n", mapping.CompanyID)
			fmt.Printf("  Active:       %v\n", mapping.IsActive)
		},
	}

	cmd.Flags().StringVar(&channelID, "channel-id", "", "Slack channel ID (e.g., C01ABC123)")
	cmd.Flags().StringVar(&channelName, "channel-name", "", "Slack channel name (optional)")
	cmd.Flags().StringVar(&companyID, "company-id", "", "Company UUID to link")

	return cmd
}

func newSlackListChannelsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list-channels",
		Short: "List Slack channel mappings",
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()

			pool := getPool(ctx)
			defer pool.Close()

			queries := db.New(pool)

			mappings, err := queries.ListSlackChannelMappings(ctx)
			if err != nil {
				logger.Error("failed to list channel mappings", "error", err)
				os.Exit(1)
			}

			if len(mappings) == 0 {
				fmt.Println("No channel mappings configured.")
				return
			}

			fmt.Printf("%-12s %-20s %-36s %s\n", "CHANNEL ID", "NAME", "COMPANY ID", "STATUS")
			fmt.Println(strings.Repeat("-", 80))
			for _, m := range mappings {
				status := "active"
				if !m.IsActive {
					status = "disabled"
				}
				name := m.ChannelName.String
				if name == "" {
					name = "(unnamed)"
				}
				fmt.Printf("%-12s %-20s %-36s %s\n",
					m.ChannelID, name, m.CompanyID, status)
			}
		},
	}
}

func newSlackDisableChannelCmd() *cobra.Command {
	var channelID string

	cmd := &cobra.Command{
		Use:   "disable-channel",
		Short: "Disable a Slack channel mapping (stops syncing)",
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()

			if channelID == "" {
				fmt.Println("Error: --channel-id is required")
				os.Exit(1)
			}

			pool := getPool(ctx)
			defer pool.Close()

			queries := db.New(pool)

			if err := queries.DisableSlackChannel(ctx, channelID); err != nil {
				logger.Error("failed to disable channel", "error", err)
				os.Exit(1)
			}

			fmt.Printf("Disabled channel: %s\n", channelID)
		},
	}

	cmd.Flags().StringVar(&channelID, "channel-id", "", "Slack channel ID")
	return cmd
}

func newSlackEnableChannelCmd() *cobra.Command {
	var channelID string

	cmd := &cobra.Command{
		Use:   "enable-channel",
		Short: "Enable a disabled Slack channel mapping",
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()

			if channelID == "" {
				fmt.Println("Error: --channel-id is required")
				os.Exit(1)
			}

			pool := getPool(ctx)
			defer pool.Close()

			queries := db.New(pool)

			if err := queries.EnableSlackChannel(ctx, channelID); err != nil {
				logger.Error("failed to enable channel", "error", err)
				os.Exit(1)
			}

			fmt.Printf("Enabled channel: %s\n", channelID)
		},
	}

	cmd.Flags().StringVar(&channelID, "channel-id", "", "Slack channel ID")
	return cmd
}
```

**Step 2: Register in main.go**

Add to `cmd/cli/main.go`:

```go
	rootCmd.AddCommand(newSlackCmd())
```

**Step 3: Verify build**

Run: `go build ./cmd/cli/...`
Expected: No errors

**Step 4: Commit**

```bash
git add cmd/cli/slack.go cmd/cli/main.go
git commit -m "feat(slack): add CLI channel management commands"
```

---

## Task 13: Add GetUserIDByEmail Query

**Files:**
- Modify: `db/queries/users.sql` (or appropriate file)

**Step 1: Add query**

```sql
-- name: GetUserIDByEmail :one
SELECT id FROM users WHERE email = $1 LIMIT 1;
```

**Step 2: Regenerate sqlc**

Run: `make sqlc`
Expected: No errors

**Step 3: Commit**

```bash
git add db/queries/users.sql
git commit -m "feat(slack): add GetUserIDByEmail query"
```

---

## Task 14: Integration Test

**Files:**
- Create: `internal/slack/integration_test.go`

**Step 1: Create integration test**

```go
//go:build integration

package slack

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestSlackClientIntegration(t *testing.T) {
	token := os.Getenv("SLACK_BOT_TOKEN")
	if token == "" {
		t.Skip("SLACK_BOT_TOKEN not set")
	}

	client := NewClient(token)
	ctx := context.Background()

	t.Run("GetUserInfo", func(t *testing.T) {
		// This requires a valid user ID from your workspace
		userID := os.Getenv("TEST_SLACK_USER_ID")
		if userID == "" {
			t.Skip("TEST_SLACK_USER_ID not set")
		}

		user, err := client.GetUserInfo(ctx, userID)
		if err != nil {
			t.Fatalf("GetUserInfo failed: %v", err)
		}

		if user.ID != userID {
			t.Errorf("expected user ID %q, got %q", userID, user.ID)
		}

		t.Logf("User: %s <%s>", user.RealName, user.Profile.Email)
	})
}
```

**Step 2: Commit**

```bash
git add internal/slack/integration_test.go
git commit -m "test(slack): add integration test"
```

---

## Task 15: Update Makefile

**Files:**
- Modify: `Makefile`

**Step 1: Add Slack targets**

```makefile
sync-slack-catchup:
	./bin/sync sync slack --catch-up

sync-slack-catchup-48h:
	./bin/sync sync slack --catch-up --window 48h
```

**Step 2: Commit**

```bash
git add Makefile
git commit -m "feat(slack): add Makefile targets for Slack sync"
```

---

## Task 16: Final Build and Test

**Step 1: Generate all code**

Run: `make sqlc`
Expected: No errors

**Step 2: Build all binaries**

Run: `make build`
Expected: No errors

**Step 3: Run tests**

Run: `go test ./internal/slack/... -v`
Expected: All tests pass

**Step 4: Apply migrations**

Run: `make migrate-up`
Expected: Migration 032 applies successfully

**Step 5: Final commit**

```bash
git add -A
git commit -m "feat(slack): complete Slack syncer implementation"
```

---

## Summary

This implementation plan covers:

1. **Database** - Migration with 3 tables + cleanup trigger
2. **Configuration** - Slack config fields and validation
3. **Types** - Slack API types and event structures
4. **Client** - Slack API client with auth and rate limiting
5. **Security** - Webhook signature verification
6. **Processor** - Event processing for messages and reactions
7. **Catch-up** - Periodic sync to recover missed events
8. **CLI** - Sync commands and channel management
9. **API** - Webhook endpoint for Events API
10. **Tests** - Unit tests and integration test skeleton

The implementation follows existing patterns from Zendesk and Gong syncers.
