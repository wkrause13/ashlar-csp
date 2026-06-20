# Zendesk Webhook Ingestion Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Move Zendesk ticket/comment ingestion off the high-frequency polling cron and onto a real-time webhook handler. Keep a low-frequency polling reconcile as a backstop against missed webhooks.

**Architecture:**
- New `POST /api/zendesk/webhooks` endpoint on the api binary (mirrors the existing `/api/slack/events` pattern: public path, HMAC verify, ack immediately, process async).
- New `zendesk_webhook_events` table acts as the durable inbox — every payload is persisted before processing so we can replay/audit. Idempotency lives here.
- `processTicket` / `syncTicketComments` get split into pure functions taking a typed input, so both the legacy polling path and the new webhook handler invoke the same upsert + interaction-job logic.
- The existing `cmd/sync zendesk` polling becomes the low-frequency reconcile job, run every 6 hours instead of every N minutes. The cron change happens *after* webhook ingestion is verified live.
- A `/api/health/zendesk-webhook` endpoint exposes `last_event_received_at` so existing alerting can page when webhook traffic goes silent.

**Tech Stack:**
- Go 1.25, `net/http` mux (already used)
- HMAC-SHA256 (`crypto/hmac`, `crypto/sha256`) — Zendesk webhook signing standard
- sqlc + pgx/v5 for the new table
- Existing `internal/zendesk` package for shared business logic

**Out of scope (explicit):**
- Attachments: webhook payloads do not include attachments. Comment-attachment sync continues to run via the polling reconcile.
- Organization sync: still polled.
- Bulk historical backfill: webhooks only deliver forward; existing data is already in the DB.

---

## Pre-flight notes for the implementer

1. **Read first:** `internal/api/slack_events_handler.go` — this is the pattern you're copying. The signature verification, public path registration, async processing, and the `SlackConfig` ServerOption are all things you'll mirror for Zendesk.

2. **HMAC details:** Zendesk webhooks sign requests with HMAC-SHA256 over the raw request body using a shared secret. Headers: `X-Zendesk-Webhook-Signature` (base64-encoded), `X-Zendesk-Webhook-Signature-Timestamp`. The string to sign is `timestamp + body`. Reject requests where the timestamp is more than 5 minutes from now (replay protection).

3. **Event types we subscribe to** (these are Zendesk's "Webhook Subscription" event names; the user configures these in Zendesk admin):
   - `zen:event-type:ticket.created`
   - `zen:event-type:ticket.updated`
   - `zen:event-type:ticket.comment_added`
   We ignore everything else.

4. **Idempotency key:** every Zendesk event has a top-level `id` (ULID-shaped). We persist that in `zendesk_webhook_events.event_id` with a UNIQUE constraint. Duplicate POSTs are no-ops.

5. **Payload shape (real, current as of writing):**
   ```json
   {
     "id": "01HJF...",
     "type": "zen:event-type:ticket.comment_added",
     "subject": "zen:ticket:35436",
     "time": "2026-05-14T14:30:00Z",
     "account_id": 12345,
     "zendesk_event_version": "2022-11-06",
     "event": { ...event-type-specific body... }
   }
   ```
   For `ticket.created` and `ticket.updated`, `event.ticket` is the full ticket including `custom_fields`. For `ticket.comment_added`, `event.comment` has the comment body and `event.ticket_id` has the parent. The comment payload does NOT include the author's name/email — only `author_id`. We'll need to call `GetUser` from the existing client to enrich.

6. **TDD discipline applies.** The handler logic is heavily branched (verify → parse → dedupe → dispatch → upsert) and easily testable with httptest + the existing fake querier pattern. Every task below has TDD steps.

7. **Commits are per-task.** Don't batch.

---

## Task 1: Schema — `zendesk_webhook_events` table

**Files:**
- Create: `db/migrations/070_create_zendesk_webhook_events.up.sql`
- Create: `db/migrations/070_create_zendesk_webhook_events.down.sql`
- Create: `db/queries/zendesk_webhook_events.sql`

**Step 1: Write the up migration**

```sql
-- db/migrations/070_create_zendesk_webhook_events.up.sql
--
-- Durable inbox for Zendesk webhook deliveries. Every payload is persisted
-- before processing so we can replay, audit, and dedupe across delivery
-- retries. Processing is async; status transitions from 'received' to
-- 'processed' or 'failed' with the error captured.
CREATE TABLE zendesk_webhook_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id text NOT NULL UNIQUE,           -- Zendesk's top-level event id
    event_type text NOT NULL,                -- e.g. "zen:event-type:ticket.comment_added"
    zendesk_ticket_id text,                  -- denormalized for fast lookup (nullable: some events have no ticket id)
    payload jsonb NOT NULL,                  -- full raw payload (post-signature-verify)
    signature text NOT NULL,                 -- the X-Zendesk-Webhook-Signature we received
    received_at timestamptz NOT NULL DEFAULT now(),
    processed_at timestamptz,                -- NULL = not yet processed
    status text NOT NULL DEFAULT 'received', -- received | processed | failed | ignored
    error text,                              -- set when status = 'failed'
    attempts int NOT NULL DEFAULT 0
);

CREATE INDEX idx_zendesk_webhook_events_status_received
    ON zendesk_webhook_events (status, received_at)
    WHERE status IN ('received', 'failed');

CREATE INDEX idx_zendesk_webhook_events_ticket
    ON zendesk_webhook_events (zendesk_ticket_id)
    WHERE zendesk_ticket_id IS NOT NULL;
```

**Step 2: Write the down migration**

```sql
-- db/migrations/070_create_zendesk_webhook_events.down.sql
DROP TABLE IF EXISTS zendesk_webhook_events;
```

**Step 3: Write the sqlc queries**

```sql
-- db/queries/zendesk_webhook_events.sql

-- name: InsertZendeskWebhookEvent :one
-- Inserts a webhook event, returning the inserted row. ON CONFLICT DO
-- NOTHING handles Zendesk's delivery retries — duplicates are silent no-ops.
-- The caller checks the returned row's id: if zero/empty, this was a dupe.
INSERT INTO zendesk_webhook_events (
    event_id, event_type, zendesk_ticket_id, payload, signature
) VALUES (
    $1, $2, $3, $4, $5
)
ON CONFLICT (event_id) DO NOTHING
RETURNING id, event_id, event_type, zendesk_ticket_id, payload, signature,
    received_at, processed_at, status, error, attempts;

-- name: MarkZendeskWebhookEventProcessed :exec
UPDATE zendesk_webhook_events
SET status = 'processed',
    processed_at = NOW(),
    attempts = attempts + 1,
    error = NULL
WHERE id = $1;

-- name: MarkZendeskWebhookEventFailed :exec
UPDATE zendesk_webhook_events
SET status = 'failed',
    attempts = attempts + 1,
    error = $2
WHERE id = $1;

-- name: MarkZendeskWebhookEventIgnored :exec
-- Used for event types we don't handle (subscribed but not parsed).
UPDATE zendesk_webhook_events
SET status = 'ignored',
    processed_at = NOW()
WHERE id = $1;

-- name: GetLatestWebhookEventReceivedAt :one
-- Drives the health endpoint. Returns NULL if no events have ever been received.
SELECT MAX(received_at)::timestamptz FROM zendesk_webhook_events;

-- name: ListFailedZendeskWebhookEvents :many
-- For the replay tool / debugging. Most-recent-first.
SELECT id, event_id, event_type, zendesk_ticket_id, payload, signature,
       received_at, processed_at, status, error, attempts
FROM zendesk_webhook_events
WHERE status = 'failed'
ORDER BY received_at DESC
LIMIT $1 OFFSET $2;
```

**Step 4: Run migration locally**

Run: `make migrate-up`
Expected: migration 070 applied, no errors.

**Step 5: Regenerate sqlc**

Run: `make sqlc`
Expected: `internal/db/zendesk_webhook_events.sql.go` created, querier interface updated.

**Step 6: Verify generated code compiles**

Run: `go build ./internal/db/...`
Expected: exit 0.

**Step 7: Commit**

```bash
git add db/migrations/070_*.sql db/queries/zendesk_webhook_events.sql internal/db/
git commit -m "feat(zendesk): add webhook events table for durable ingestion"
```

---

## Task 2: Refactor `processTicket` into a reusable, payload-agnostic function

**Files:**
- Modify: `internal/zendesk/sync.go`
- Test: `internal/zendesk/sync_test.go` (existing)

**Context:** Currently `processTicket(ctx, ticket Ticket, userCache, orgCache, result)` lives inside the polling loop and depends on populated `userCache` / `orgCache` maps. The webhook path receives one ticket at a time without pre-populated caches. We need to refactor so both paths call the same upsert logic.

**Step 1: Write a failing test for the new shape**

Add to `internal/zendesk/sync_test.go`:

```go
func TestUpsertTicketFromPayload_WritesCompanyLinkAndCustomField(t *testing.T) {
    // Set up a fake querier that captures UpsertZendeskTicket params, with
    // a stubbed ListCompanyDomains returning one company so the domain lookup
    // finds the test company.
    // ...
    // Call: syncer.UpsertTicketFromPayload(ctx, ticket, requester, assignee, org)
    //   where requester/assignee/org are pre-fetched User/Organization values.
    // Assert: UpsertZendeskTicketParams.IsMigrationRelated comes through
    //         and company_id is populated.
}
```

Use the `commentSkipFakeQueries` / `backfillFakeQueries` patterns as templates. The fake needs `UpsertZendeskTicket`, `ListCompanyDomains`, and `CreateInteractionJob` minimally.

**Step 2: Run test to verify failure**

Run: `go test ./internal/zendesk/ -run TestUpsertTicketFromPayload -v`
Expected: FAIL — `UpsertTicketFromPayload undefined`.

**Step 3: Extract and rename**

In `internal/zendesk/sync.go`, split `processTicket` into:
- `UpsertTicketFromPayload(ctx, ticket Ticket, requester, assignee *User, org *Organization) (savedTicket db.UpsertZendeskTicketRow, ticketCtx TicketContext, err error)` — pure upsert + company lookup. No comment sync.
- `processTicket` calls `UpsertTicketFromPayload` then `syncTicketComments`.

Keep `processTicket` for the polling path; webhook path will call `UpsertTicketFromPayload` directly.

**Step 4: Verify all existing tests still pass**

Run: `go test ./internal/zendesk/`
Expected: all green.

**Step 5: Commit**

```bash
git add internal/zendesk/sync.go internal/zendesk/sync_test.go
git commit -m "refactor(zendesk): extract UpsertTicketFromPayload from processTicket"
```

---

## Task 3: Extract `UpsertCommentFromPayload`

**Files:**
- Modify: `internal/zendesk/sync.go`
- Test: `internal/zendesk/sync_test.go`

**Step 1: Write a failing test**

```go
func TestUpsertCommentFromPayload_CreatesInteractionJobWhenLinked(t *testing.T) {
    // fake querier captures UpsertZendeskComment + CreateInteractionJob
    // call: syncer.UpsertCommentFromPayload(ctx, ticketCtx, comment, author)
    // assert: UpsertZendeskCommentParams populated, CreateInteractionJob called
    //         when ticketCtx.CompanyID.Valid && comment recent
}
```

**Step 2: Run, see FAIL.**

Run: `go test ./internal/zendesk/ -run TestUpsertCommentFromPayload -v`

**Step 3: Extract**

Pull the inner per-comment block out of `syncTicketComments` (the loop body starting at `params := db.UpsertZendeskCommentParams{...}`) into:

```go
func (s *Syncer) UpsertCommentFromPayload(
    ctx context.Context,
    ticketCtx TicketContext,
    comment Comment,
    author *User, // may be nil; method enriches what it can
    commentIdx int,
) error
```

`syncTicketComments` keeps the comment-list iteration and calls `UpsertCommentFromPayload` per item.

**Step 4: Verify all tests pass**

Run: `go test ./internal/zendesk/`

**Step 5: Commit**

```bash
git add internal/zendesk/sync.go internal/zendesk/sync_test.go
git commit -m "refactor(zendesk): extract UpsertCommentFromPayload"
```

---

## Task 4: Webhook payload types + parsing

**Files:**
- Create: `internal/zendesk/webhook_payload.go`
- Create: `internal/zendesk/webhook_payload_test.go`

**Step 1: Write failing tests**

```go
// internal/zendesk/webhook_payload_test.go

func TestParseWebhookEvent_TicketCreated(t *testing.T) {
    raw := []byte(`{"id":"01HJF...","type":"zen:event-type:ticket.created","time":"2026-05-14T14:30:00Z","event":{"ticket":{"id":12345,"subject":"hi","status":"new"}}}`)
    e, err := ParseWebhookEvent(raw)
    // assert: e.ID, e.Type, e.TicketID (12345), e.Ticket non-nil
}

func TestParseWebhookEvent_CommentAdded(t *testing.T) {
    raw := []byte(`{"id":"01HJF...","type":"zen:event-type:ticket.comment_added","time":"...","event":{"ticket_id":12345,"comment":{"id":99,"body":"hi","author_id":42,"public":true,"created_at":"2026-05-14T14:30:00Z"}}}`)
    e, err := ParseWebhookEvent(raw)
    // assert: e.Comment non-nil, e.TicketID 12345
}

func TestParseWebhookEvent_UnknownTypeReturnsEvent(t *testing.T) {
    // Unknown event types still parse — handler will route them to 'ignored'.
}

func TestParseWebhookEvent_InvalidJSONReturnsError(t *testing.T) {}
```

**Step 2: Run, see FAIL.**

`go test ./internal/zendesk/ -run TestParseWebhookEvent -v`

**Step 3: Implement**

```go
// internal/zendesk/webhook_payload.go
package zendesk

import (
    "encoding/json"
    "fmt"
    "time"
)

const (
    EventTypeTicketCreated      = "zen:event-type:ticket.created"
    EventTypeTicketUpdated      = "zen:event-type:ticket.updated"
    EventTypeTicketCommentAdded = "zen:event-type:ticket.comment_added"
)

// WebhookEvent is the parsed Zendesk webhook payload, normalized so both
// ticket-shaped and comment-shaped events expose what callers need.
type WebhookEvent struct {
    ID       string    // Zendesk top-level event id (idempotency key)
    Type     string    // e.g. EventTypeTicketCreated
    Time     time.Time // event timestamp from Zendesk
    TicketID int64     // 0 if event has no ticket reference
    Ticket   *Ticket   // populated for ticket.created/updated
    Comment  *Comment  // populated for ticket.comment_added
}

func ParseWebhookEvent(body []byte) (*WebhookEvent, error) {
    var raw struct {
        ID    string          `json:"id"`
        Type  string          `json:"type"`
        Time  time.Time       `json:"time"`
        Event json.RawMessage `json:"event"`
    }
    if err := json.Unmarshal(body, &raw); err != nil {
        return nil, fmt.Errorf("parsing envelope: %w", err)
    }

    e := &WebhookEvent{ID: raw.ID, Type: raw.Type, Time: raw.Time}

    switch raw.Type {
    case EventTypeTicketCreated, EventTypeTicketUpdated:
        var body struct {
            Ticket Ticket `json:"ticket"`
        }
        if err := json.Unmarshal(raw.Event, &body); err != nil {
            return nil, fmt.Errorf("parsing ticket event body: %w", err)
        }
        e.Ticket = &body.Ticket
        e.TicketID = body.Ticket.ID
    case EventTypeTicketCommentAdded:
        var body struct {
            TicketID int64   `json:"ticket_id"`
            Comment  Comment `json:"comment"`
        }
        if err := json.Unmarshal(raw.Event, &body); err != nil {
            return nil, fmt.Errorf("parsing comment event body: %w", err)
        }
        e.Comment = &body.Comment
        e.TicketID = body.TicketID
    }
    return e, nil
}
```

**Step 4: Verify tests pass**

Run: `go test ./internal/zendesk/ -run TestParseWebhookEvent -v`

**Step 5: Commit**

```bash
git add internal/zendesk/webhook_payload.go internal/zendesk/webhook_payload_test.go
git commit -m "feat(zendesk): parse webhook event payloads"
```

---

## Task 5: HMAC signature verification

**Files:**
- Create: `internal/zendesk/webhook_signature.go`
- Create: `internal/zendesk/webhook_signature_test.go`

**Step 1: Failing tests**

```go
func TestVerifyWebhookSignature_ValidSignaturePasses(t *testing.T) {
    secret := []byte("test-secret")
    body := []byte(`{"hello":"world"}`)
    ts := "2026-05-14T14:30:00Z"
    mac := hmac.New(sha256.New, secret)
    mac.Write([]byte(ts))
    mac.Write(body)
    sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))

    err := VerifyWebhookSignature(secret, body, sig, ts, mustParse(ts).Add(time.Minute))
    if err != nil { t.Fatalf(...) }
}

func TestVerifyWebhookSignature_TamperedBodyFails(t *testing.T) {}
func TestVerifyWebhookSignature_MissingSignatureFails(t *testing.T) {}
func TestVerifyWebhookSignature_OldTimestampFails(t *testing.T) {}  // > 5min from `now`
func TestVerifyWebhookSignature_FutureTimestampFails(t *testing.T) {} // > 5min ahead
func TestVerifyWebhookSignature_InvalidBase64Fails(t *testing.T) {}
```

**Step 2: Run, see FAIL.**

**Step 3: Implement**

```go
package zendesk

import (
    "crypto/hmac"
    "crypto/sha256"
    "encoding/base64"
    "fmt"
    "time"
)

const webhookTimestampSkew = 5 * time.Minute

// VerifyWebhookSignature checks Zendesk's HMAC-SHA256 over (timestamp + body).
// `now` is injectable for testing; pass time.Now() in production.
func VerifyWebhookSignature(secret, body []byte, signature, timestamp string, now time.Time) error {
    if signature == "" {
        return fmt.Errorf("missing signature header")
    }
    if timestamp == "" {
        return fmt.Errorf("missing timestamp header")
    }

    ts, err := time.Parse(time.RFC3339, timestamp)
    if err != nil {
        return fmt.Errorf("parsing timestamp: %w", err)
    }
    delta := now.Sub(ts)
    if delta > webhookTimestampSkew || delta < -webhookTimestampSkew {
        return fmt.Errorf("timestamp skew %s exceeds %s", delta, webhookTimestampSkew)
    }

    expectedSig, err := base64.StdEncoding.DecodeString(signature)
    if err != nil {
        return fmt.Errorf("decoding signature: %w", err)
    }
    mac := hmac.New(sha256.New, secret)
    mac.Write([]byte(timestamp))
    mac.Write(body)
    if !hmac.Equal(expectedSig, mac.Sum(nil)) {
        return fmt.Errorf("signature mismatch")
    }
    return nil
}
```

**Step 4: Verify tests pass.**

**Step 5: Commit**

```bash
git add internal/zendesk/webhook_signature*.go
git commit -m "feat(zendesk): HMAC signature verification for webhook payloads"
```

---

## Task 6: Webhook processor — wires payload → DB

**Files:**
- Create: `internal/zendesk/webhook_processor.go`
- Create: `internal/zendesk/webhook_processor_test.go`

**Step 1: Failing tests**

```go
func TestWebhookProcessor_ProcessTicketEvent_UpsertsTicket(t *testing.T) {
    // fake client returns the requester user
    // fake querier captures UpsertZendeskTicket
    // event: ticket.created with full ticket
    // call: processor.Process(ctx, event)
    // assert: UpsertZendeskTicket called with subject/status/etc; user fetched
}

func TestWebhookProcessor_ProcessCommentEvent_FetchesAuthor_UpsertsComment(t *testing.T) {
    // fake client.GetUser returns the author
    // fake querier captures UpsertZendeskComment
    // event: comment_added (note: payload does not include the parent ticket)
    // expectation: processor uses GetTicketByZendeskID to find ticketCtx,
    //              fetches author via GetUser, calls UpsertCommentFromPayload
}

func TestWebhookProcessor_ProcessCommentEvent_BootstrapsTicketWhenMissing(t *testing.T) {
    // Edge: a comment_added arrives before the corresponding ticket.created
    // (Zendesk does not guarantee ordering). Processor should call
    // GetTicket on the client and upsert the parent ticket first.
}

func TestWebhookProcessor_UnknownEventTypeIsIgnored(t *testing.T) {
    // expect: no DB writes, no error returned
}
```

**Step 2: Run, see FAIL.**

**Step 3: Implement**

```go
package zendesk

// WebhookProcessor wires a parsed event to the appropriate Upsert* call.
// It owns the small amount of API-callback logic (fetching the author for a
// comment_added event, or fetching the parent ticket if it's missing from
// our DB).
type WebhookProcessor struct {
    syncer *Syncer
}

func NewWebhookProcessor(syncer *Syncer) *WebhookProcessor {
    return &WebhookProcessor{syncer: syncer}
}

// Process handles one webhook event end-to-end. Returns nil for events the
// processor doesn't recognize (the handler marks them 'ignored' in the inbox).
func (p *WebhookProcessor) Process(ctx context.Context, e *WebhookEvent) error {
    switch e.Type {
    case EventTypeTicketCreated, EventTypeTicketUpdated:
        return p.processTicketEvent(ctx, e)
    case EventTypeTicketCommentAdded:
        return p.processCommentEvent(ctx, e)
    default:
        return nil
    }
}
```

Implement `processTicketEvent` and `processCommentEvent`. For comment events, you'll need a new `Syncer.EnsureTicket(ctx, zendeskTicketID)` helper that returns the `TicketContext` — checks DB first, falls back to `client.GetTicket` + `UpsertTicketFromPayload`.

NOTE: `GetTicket` was removed in the search-API refactor — re-add it to `client.go` and the interface. Update mocks. This time it's not dead code.

**Step 4: Verify tests pass.**

**Step 5: Commit**

```bash
git add internal/zendesk/webhook_processor*.go internal/zendesk/client.go internal/zendesk/sync*.go
git commit -m "feat(zendesk): webhook processor wires events to upsert functions"
```

---

## Task 7: HTTP handler

**Files:**
- Create: `internal/api/zendesk_webhook_handler.go`
- Create: `internal/api/zendesk_webhook_handler_test.go`
- Modify: `internal/api/server.go` — add `ZendeskConfig`, ServerOption, public path, route registration

**Step 1: Failing tests (httptest-based)**

```go
func TestHandleZendeskWebhook_ValidSignature_AcceptsAndPersists(t *testing.T) {
    // build server with WithZendeskConfig(ZendeskConfig{WebhookSecret: "s"})
    // craft signed POST with valid ticket.created payload
    // assert: 200 OK
    // assert: InsertZendeskWebhookEvent called with the payload
}

func TestHandleZendeskWebhook_InvalidSignature_401(t *testing.T) {}
func TestHandleZendeskWebhook_DuplicateEventID_StillReturns200(t *testing.T) {
    // ON CONFLICT DO NOTHING — second POST is a no-op but must still 200
}
func TestHandleZendeskWebhook_NoConfigReturns503(t *testing.T) {}
func TestHandleZendeskWebhook_MalformedJSON_400(t *testing.T) {}
func TestHandleZendeskWebhook_NonPOST_405(t *testing.T) {}
```

**Step 2: Run, see FAIL.**

**Step 3: Implement (sketch — follow the Slack pattern at `internal/api/slack_events_handler.go`)**

```go
// internal/api/zendesk_webhook_handler.go
package api

type ZendeskConfig struct {
    WebhookSecret string
}

func (s *Server) handleZendeskWebhook(w http.ResponseWriter, r *http.Request) {
    if s.zendeskConfig == nil || s.zendeskConfig.WebhookSecret == "" {
        s.errorResponse(w, http.StatusServiceUnavailable, "Zendesk webhook not configured")
        return
    }

    body, err := io.ReadAll(io.LimitReader(r.Body, 5<<20)) // 5MB cap
    if err != nil {
        s.errorResponse(w, http.StatusBadRequest, "read body failed")
        return
    }

    sig := r.Header.Get("X-Zendesk-Webhook-Signature")
    ts := r.Header.Get("X-Zendesk-Webhook-Signature-Timestamp")
    if err := zendesk.VerifyWebhookSignature([]byte(s.zendeskConfig.WebhookSecret), body, sig, ts, time.Now()); err != nil {
        s.logger.Warn("Zendesk webhook signature failed", "error", err)
        s.errorResponse(w, http.StatusUnauthorized, "Invalid signature")
        return
    }

    event, err := zendesk.ParseWebhookEvent(body)
    if err != nil {
        s.errorResponse(w, http.StatusBadRequest, "Invalid payload")
        return
    }

    // Persist inbox row (dedupes via UNIQUE on event_id)
    row, err := s.queries.InsertZendeskWebhookEvent(r.Context(), db.InsertZendeskWebhookEventParams{
        EventID:         event.ID,
        EventType:       event.Type,
        ZendeskTicketID: pgtype.Text{String: fmt.Sprintf("%d", event.TicketID), Valid: event.TicketID > 0},
        Payload:         body,
        Signature:       sig,
    })
    if err != nil {
        s.logger.Error("failed to insert webhook event", "error", err)
        s.errorResponse(w, http.StatusInternalServerError, "internal error")
        return
    }
    // Ack immediately
    w.WriteHeader(http.StatusOK)

    if row.ID.Valid {
        // New row (not a dupe) — process async
        go s.processZendeskWebhook(row, event)
    }
}

func (s *Server) processZendeskWebhook(row db.ZendeskWebhookEvent, event *zendesk.WebhookEvent) {
    ctx := context.Background()
    processor := zendesk.NewWebhookProcessor(s.zendeskSyncer)
    if err := processor.Process(ctx, event); err != nil {
        s.logger.Error("webhook processing failed", "event_id", event.ID, "error", err)
        _ = s.queries.MarkZendeskWebhookEventFailed(ctx, db.MarkZendeskWebhookEventFailedParams{
            ID:    row.ID,
            Error: pgtype.Text{String: err.Error(), Valid: true},
        })
        return
    }
    if event.Type != zendesk.EventTypeTicketCreated &&
       event.Type != zendesk.EventTypeTicketUpdated &&
       event.Type != zendesk.EventTypeTicketCommentAdded {
        _ = s.queries.MarkZendeskWebhookEventIgnored(ctx, row.ID)
        return
    }
    _ = s.queries.MarkZendeskWebhookEventProcessed(ctx, row.ID)
}
```

In `server.go`:
- Add `zendeskConfig *ZendeskConfig` and `zendeskSyncer *zendesk.Syncer` fields.
- Add `WithZendeskConfig(...)` and `WithZendeskSyncer(...)` ServerOptions.
- Add `/api/zendesk/webhooks` to `publicPaths` (matches the Slack pattern).
- Register: `s.mux.HandleFunc("POST /api/zendesk/webhooks", s.handleZendeskWebhook)`.

**Step 4: Verify tests pass.**

**Step 5: Commit**

```bash
git add internal/api/zendesk_webhook*.go internal/api/server.go
git commit -m "feat(api): Zendesk webhook receiver endpoint"
```

---

## Task 8: Health endpoint for webhook freshness

**Files:**
- Create: `internal/api/zendesk_webhook_health_handler.go`
- Modify: `internal/api/server.go`

**Step 1: Failing test**

```go
func TestZendeskWebhookHealth_ReturnsLastEventAge(t *testing.T) {
    // fake querier returns GetLatestWebhookEventReceivedAt = 2 minutes ago
    // GET /api/health/zendesk-webhook
    // assert: 200, JSON contains seconds_since_last_event ~= 120, last_event_received_at present
}

func TestZendeskWebhookHealth_NoEventsEver_Returns200WithNull(t *testing.T) {
    // querier returns NULL — endpoint returns last_event_received_at: null,
    // seconds_since_last_event: null. Not an error; we'd alert on this externally.
}
```

**Step 2: Run, see FAIL.**

**Step 3: Implement.** Public path (add `/api/health/zendesk-webhook` to `publicPaths`). Returns JSON. No auth (consistent with the rest of `/api/health`).

**Step 4: Verify, commit.**

```bash
git add internal/api/zendesk_webhook_health_handler.go internal/api/server.go
git commit -m "feat(api): /api/health/zendesk-webhook reports last event freshness"
```

---

## Task 9: Wire the api binary

**Files:**
- Modify: `cmd/api/main.go` (or wherever the server is constructed)
- Modify: `internal/config/config.go` — add `ZENDESK_WEBHOOK_SECRET` env var

**Step 1: Add config**

In `internal/config/config.go`, add `ZendeskWebhookSecret string` and parse `ZENDESK_WEBHOOK_SECRET`. Add to `.env.example`.

**Step 2: Construct the syncer for the api binary**

In `cmd/api/main.go`, build a `zendesk.Syncer` (same way `cmd/sync` does) and pass it via `WithZendeskSyncer`. Pass `WithZendeskConfig(api.ZendeskConfig{WebhookSecret: cfg.ZendeskWebhookSecret})`.

**Step 3: Run the api locally and smoke test**

Run: `go build ./cmd/api && ./bin/api serve`
Use curl to hit `/api/health/zendesk-webhook` — expect 200 with `last_event_received_at: null`.
Use curl to hit `/api/zendesk/webhooks` with a bogus body — expect 401 (signature missing).

**Step 4: Commit**

```bash
git add cmd/api/main.go internal/config/config.go .env.example
git commit -m "feat(api): wire Zendesk webhook config + syncer"
```

---

## Task 10: Documentation — Zendesk trigger / webhook setup

**Files:**
- Create: `docs/operations/zendesk-webhook-setup.md`

Document:
1. Where to create the webhook in Zendesk admin (Admin Center → Apps and integrations → Webhooks).
2. URL: `https://<api-host>/api/zendesk/webhooks`
3. Auth: "Bearer Token" — actually use signing secret config. Generate a random 32-byte secret, store in our secret manager, set `ZENDESK_WEBHOOK_SECRET`.
4. Subscription event types: `ticket.created`, `ticket.updated`, `ticket.comment_added`.
5. How to test the subscription using Zendesk's "Send test event" button.
6. How to inspect failed events: `SELECT * FROM zendesk_webhook_events WHERE status = 'failed' ORDER BY received_at DESC LIMIT 20;`
7. Replay command (if we add one in a follow-up).

**Commit:**

```bash
git add docs/operations/zendesk-webhook-setup.md
git commit -m "docs: Zendesk webhook setup runbook"
```

---

## Task 11: Cutover — reduce polling cron frequency, deploy

**Files:**
- Modify: Kubernetes CronJob YAML for the Zendesk sync job (wherever it lives — find it in `deploy/k8s/` or in the GitOps repo `customer-success-shared-infrastructure`).

**This task is operational, not code.** It must be done in sequence:

1. Merge + deploy all the above (api binary now serves the webhook endpoint, current cron still runs).
2. Smoke test: configure the webhook in Zendesk admin pointing at the *staging* environment first if you have one. Watch logs, verify events arriving.
3. Promote to prod webhook URL.
4. Watch for 24 hours. Confirm `seconds_since_last_event` stays small.
5. **Only then:** change the polling CronJob's schedule from current (presumably every N minutes) to every 6 hours. Don't delete it — that's the reconcile.

**Step 1: Find the CronJob.** Search both repos:
```bash
grep -r "schedule:" deploy/ ../customer-success-shared-infrastructure/ 2>/dev/null | grep -i zendesk
```

**Step 2: Change the schedule.** From `*/N * * * *` to `0 */6 * * *`.

**Step 3: Commit + open PR in the GitOps repo.** Do not auto-merge — wait until step 4 of the sequence above is complete.

---

## Verification checklist (do before marking the feature complete)

- [ ] Migration 070 applied in prod
- [ ] api binary deployed with `ZENDESK_WEBHOOK_SECRET` set
- [ ] Zendesk webhook configured + active subscriptions
- [ ] First real event arrives within 5 minutes of activation (`SELECT count(*) FROM zendesk_webhook_events`)
- [ ] No events stuck in `status = 'failed'` for >1 hour
- [ ] `/api/health/zendesk-webhook` returns `seconds_since_last_event < 1800`
- [ ] Alerting wired to page when `seconds_since_last_event > 1800` or NULL
- [ ] Polling cron schedule changed to `0 */6 * * *`
- [ ] One full reconcile run completes successfully after cutover

---

## What's deliberately NOT in this plan

- **Replay tool / dead-letter retry CLI.** Add as a follow-up once we see what real failures look like. Don't speculate.
- **Tighter event filtering in Zendesk triggers.** Subscribe to all three event types broadly; filter in our handler. Cheaper to iterate.
- **Pub/Sub / Cloud Tasks queue between handler and processor.** The async-goroutine pattern matches Slack; revisit only if we see real concurrency pressure.
- **Updating `BackfillCommentAuthors` / `BackfillCommentRoles` / `BackfillTicketMigrationFlag`.** They're independent and still work.
