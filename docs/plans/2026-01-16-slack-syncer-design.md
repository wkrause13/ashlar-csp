# Slack Syncer Design

## Overview

A new syncer for Customer360 that imports Slack messages from shared customer channels. Messages are stored and processed through the interaction pipeline for use in risk scoring and the account bot.

## Requirements

- Import messages and thread replies from Slack channels shared with customers
- Link channels to companies via manual admin mapping
- Match message authors to internal/external users by email
- Real-time sync via Events API (no historical backfill)
- Remove threads from interaction pipeline when `:ticket:` reaction is added (to avoid duplication with Zendesk)
- Detect `:ticket:` reactions added at any time (not just during initial sync)

## Architecture

```
┌─────────────────┐     ┌──────────────────┐     ┌─────────────────┐
│   Slack API     │────▶│  Webhook Handler │────▶│  Event Queue    │
│  (Events API)   │     │  (3s ack)        │     │  (async)        │
└─────────────────┘     └──────────────────┘     └────────┬────────┘
                                                          │
                                                          ▼
┌─────────────────┐     ┌──────────────────┐     ┌─────────────────┐
│   Web API       │◀────│  Event Processor │◀────│  Message Worker │
│  (catch-up)     │     │                  │     │                 │
└─────────────────┘     └──────────────────┘     └─────────────────┘
                                  │
                                  ▼
                        ┌─────────────────┐
                        │   PostgreSQL    │
                        │  + Interactions │
                        └─────────────────┘
```

**Key components:**
- **Webhook Handler**: Receives Slack events, acknowledges within 3 seconds, queues for processing
- **Event Queue**: Buffers events for async processing (prevents webhook timeouts)
- **Message Worker**: Processes queued events, resolves authors, creates interactions
- **Catch-up Sync**: Periodic Web API scan to recover any missed events

## Authentication

Bot token authentication (`xoxb-`). A Slack app with the following scopes:
- `channels:history` — Read messages from public channels
- `groups:history` — Read messages from private channels
- `reactions:read` — Read reactions (for ticket emoji detection)
- `users:read` — Get user info for author resolution
- `users:read.email` — Get user email for matching

Environment variable: `SLACK_BOT_TOKEN`

## Events API

### Subscribed Events

Subscribe to these bot events in the Slack app configuration:

- `message.channels` — Messages in public channels
- `message.groups` — Messages in private channels
- `reaction_added` — Reactions added to messages

### Rate Limits

Events API limit: **30,000 events per workspace per app per 60 minutes**.

To stay within limits:
- Only invite the bot to customer channels being synced
- Avoid adding the bot to high-volume internal channels

When the limit is exceeded, Slack sends an `app_rate_limited` event and drops subsequent events until the window passes.

### Webhook Endpoint

```
POST /api/slack/events
```

Must respond with 200 OK within 3 seconds. Events are queued for async processing.

**URL Verification**: On initial setup, Slack sends a `url_verification` challenge that must be echoed back.

## Data Model

### slack_channel_mappings

Maps Slack channels to companies. Maintained by admins.

```sql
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
```

### slack_messages

Stores synced messages.

```sql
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
```

### slack_event_cursors

Tracks last processed event for catch-up sync.

```sql
CREATE TABLE slack_event_cursors (
    id INTEGER PRIMARY KEY DEFAULT 1 CHECK (id = 1),  -- singleton row
    last_event_ts TIMESTAMPTZ,
    last_catch_up_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

### Trigger for Interaction Cleanup

```sql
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

## Package Structure

```
internal/slack/
  client.go       -- Slack API client (interface + implementation)
  events.go       -- Events API webhook handler
  processor.go    -- Event processing logic
  catchup.go      -- Catch-up sync using Web API
  types.go        -- Slack API response types

internal/api/
  slack_events_handler.go  -- HTTP handler for /api/slack/events

cmd/sync/
  sync_slack.go   -- CLI command for catch-up sync

cmd/cli/
  slack.go        -- CLI commands for channel management

db/queries/
  slack.sql       -- sqlc queries

db/migrations/
  XXX_create_slack_tables.up.sql
  XXX_create_slack_tables.down.sql
```

## API Client

```go
type Client interface {
    // GetConversationHistory fetches messages from a channel (for catch-up)
    GetConversationHistory(ctx context.Context, channelID string, opts HistoryOpts) (*HistoryResponse, error)

    // GetConversationReplies fetches thread replies
    GetConversationReplies(ctx context.Context, channelID, threadTS string) (*RepliesResponse, error)

    // GetUserInfo fetches user details (email, display name)
    GetUserInfo(ctx context.Context, userID string) (*User, error)
}

type HistoryOpts struct {
    Oldest string // Unix timestamp, fetch messages after this
    Cursor string // Pagination cursor
    Limit  int    // Max messages per request (default 100, max 1000)
}
```

Slack API endpoints used:
- `conversations.history` — Channel messages with pagination
- `conversations.replies` — Thread replies
- `users.info` — User details for author resolution

Rate limiting: Tier 3 methods (~50 requests/minute). Client implements retry with exponential backoff on 429 responses.

## Event Processing

### Message Events

When a `message` event is received:

```
1. Acknowledge immediately (200 OK)
2. Queue event for async processing
3. Worker picks up event:
   a. Check if channel_id is in active slack_channel_mappings
      - If not: discard event
   b. Check if thread parent is ticketed (is_ticketed = true)
      - If yes: discard event (don't create interaction)
   c. Resolve author via users.info (cached)
   d. Upsert to slack_messages
   e. Create interaction with conversation_key
   f. Queue interaction_job for AI processing
```

### Reaction Events

When a `reaction_added` event is received with `:ticket:` emoji:

```
1. Acknowledge immediately (200 OK)
2. Queue event for async processing
3. Worker picks up event:
   a. Check if reaction is on a parent message (not a thread reply)
   b. Build conversation_key: {channel_id}:{thread_ts}
   c. Find all slack_messages in that thread
   d. Delete interactions where source_type='slack_message' AND conversation_key matches
   e. Mark all thread messages: is_ticketed = true
   f. Log removal for audit
```

### Author Resolution

1. Fetch user info from Slack API (cached in-memory per worker lifetime)
2. Extract `profile.email`
3. Look up email in `users` table
4. If found: set `author_user_id`
5. If not found: check if email domain matches a company (external contact)
6. Store `author_slack_id`, `author_user_id` (nullable), `author_name`, `author_email`

## Catch-up Sync

Periodic sync to recover events missed due to:
- Webhook endpoint downtime
- Rate limiting (`app_rate_limited` events)
- Transient failures

### Flow

```
1. Run every 6 hours (configurable)
2. For each active channel mapping:
   a. Fetch messages from last 24 hours via conversations.history
   b. For each message not already in slack_messages:
      - Process as if it were a new event
   c. Check reactions on parent messages
      - If :ticket: found but not marked: process as reaction event
3. Update last_catch_up_at timestamp
```

### CLI Command

```bash
# Manual catch-up sync
./bin/sync sync slack --catch-up

# Catch-up for specific channel
./bin/sync sync slack --catch-up --channel C01ABC123
```

## Error Handling

### Webhook Failures

- Must acknowledge within 3 seconds or Slack retries
- Use async queue to prevent timeout
- If queue is unavailable, log and rely on catch-up sync

### Slack API Failures

- Retry with exponential backoff on 429 (rate limit)
- Skip and log on 404 (channel/message deleted)
- Skip and log on permission errors (bot removed from channel)

### Event Processing Failures

- Individual event failures don't stop processing
- Failed events logged with full payload for debugging
- Catch-up sync recovers missed messages

### Catch-up Sync Failures

- Channel-level failures logged and skipped
- Continue with remaining channels
- Alert if catch-up fails completely

## Interaction Integration

Each message creates an interaction:

```go
CreateInteractionParams{
    CompanyID:       message.CompanyID,
    SourceType:      "slack_message",
    SourceRecordID:  message.ID,
    ConversationKey: fmt.Sprintf("%s:%s", channelID, threadTS),
    OccurredAt:      message.OccurredAt,
    Title:           fmt.Sprintf("Slack: #%s", channelName),
    Preview:         truncate(message.Content, 200),
    Metadata: map[string]any{
        "channel_id":      channelID,
        "channel_name":    channelName,
        "author_name":     authorName,
        "author_email":    authorEmail,
        "is_thread_reply": threadTS != "" && threadTS != messageTS,
    },
}
```

Interaction jobs queued for AI processing (embeddings, chunking).

## CLI Interface

### Channel Management

```bash
# Add a channel mapping
./bin/c360 slack add-channel --channel-id C01ABC123 --channel-name "ext-acme" --company-id <uuid>

# List mapped channels
./bin/c360 slack list-channels

# Disable a channel (stop syncing without deleting history)
./bin/c360 slack disable-channel --channel-id C01ABC123

# Re-enable a channel
./bin/c360 slack enable-channel --channel-id C01ABC123
```

### Sync Commands

```bash
# Run catch-up sync (recover missed events)
./bin/sync sync slack --catch-up

# Catch-up for specific channel
./bin/sync sync slack --catch-up --channel C01ABC123
```

### Makefile

```makefile
sync-slack-catchup:
	./bin/sync sync slack --catch-up
```

## Configuration

| Variable | Required | Description |
|----------|----------|-------------|
| `SLACK_BOT_TOKEN` | Yes | Bot OAuth token (`xoxb-...`) |
| `SLACK_SIGNING_SECRET` | Yes | Signing secret for verifying webhook requests |
| `SLACK_CATCH_UP_INTERVAL` | No | Catch-up sync interval (default: 6h) |
| `SLACK_CATCH_UP_WINDOW` | No | How far back catch-up looks (default: 24h) |

## Slack App Setup

1. Create Slack app at https://api.slack.com/apps
2. Add bot token scopes: `channels:history`, `groups:history`, `reactions:read`, `users:read`, `users:read.email`
3. Enable Events API:
   - Set Request URL to `https://your-domain/api/slack/events`
   - Subscribe to bot events: `message.channels`, `message.groups`, `reaction_added`
4. Install to workspace
5. Copy Bot User OAuth Token to `SLACK_BOT_TOKEN`
6. Copy Signing Secret to `SLACK_SIGNING_SECRET`
7. Invite bot to customer channels: `/invite @botname`

## Testing

### Mock Client

```go
type MockClient struct {
    Messages  map[string][]*Message    // channelID -> messages
    Users     map[string]*User         // userID -> user
    Reactions map[string][]string      // messageTS -> reaction names
}

func (m *MockClient) GetConversationHistory(...) (*HistoryResponse, error)
func (m *MockClient) GetUserInfo(...) (*User, error)
```

### Test Scenarios

1. **Message flow**: New message in mapped channel creates interaction
2. **Unmapped channel**: Message in unmapped channel is discarded
3. **Thread replies**: Reply to existing thread uses same conversation_key
4. **Ticket emoji on new message**: Thread marked ticketed, no interaction created
5. **Ticket emoji on old message**: Existing interactions deleted, thread marked ticketed
6. **Rate limiting**: 429 response triggers backoff and retry
7. **Webhook timeout**: Slow processing doesn't block acknowledgment
8. **Catch-up recovery**: Missed messages recovered by catch-up sync
9. **Author resolution**: Email matched to user, unmatched stored with email only

### Integration Tests

Use recorded Slack API responses for integration testing. Store fixtures in `internal/slack/testdata/`.

## Observability

### Metrics

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `slack_events_received_total` | Counter | `event_type` | Events received via webhook |
| `slack_events_processed_total` | Counter | `event_type`, `status` | Events processed (success/error/discarded) |
| `slack_webhook_latency_seconds` | Histogram | | Time to acknowledge webhook |
| `slack_processing_latency_seconds` | Histogram | `event_type` | Time to process event |
| `slack_catchup_messages_total` | Counter | `channel_id` | Messages recovered via catch-up |
| `slack_api_requests_total` | Counter | `method`, `status` | Web API requests |
| `slack_rate_limit_events_total` | Counter | | Rate limit events received |

### Alerts

| Alert | Condition | Severity |
|-------|-----------|----------|
| SlackWebhookErrors | >5% error rate over 5min | Warning |
| SlackWebhookLatency | p99 >2s over 5min | Warning |
| SlackProcessingBacklog | Queue depth >1000 | Warning |
| SlackCatchUpFailed | Catch-up sync failed completely | Critical |
| SlackRateLimited | `app_rate_limited` event received | Warning |

### Logging

Structured logging with these key fields:
- `channel_id`: Slack channel ID
- `message_ts`: Message timestamp
- `event_type`: Event type (message, reaction_added)
- `company_id`: Mapped company ID (if applicable)
- `duration_ms`: Processing duration

## Future Considerations

Not in scope for initial implementation:

- **UI for channel mapping** — Currently CLI-only, could add admin UI
- **Bidirectional sync** — Posting to Slack from Customer360
- **File/attachment storage** — Currently stores attachment metadata only, not files
- **Historical backfill** — Could add optional backfill for new channel mappings
