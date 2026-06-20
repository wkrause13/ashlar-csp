package zendesk

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"
)

// Zendesk webhook event type identifiers. These match the values Zendesk sends
// in the top-level `type` field of a webhook payload.
const (
	EventTypeTicketCreated      = "zen:event-type:ticket.created"
	EventTypeTicketUpdated      = "zen:event-type:ticket.updated"
	EventTypeTicketCommentAdded = "zen:event-type:ticket.comment_added"
)

// subjectTicketPrefix is the Zendesk webhook envelope's `subject` prefix for
// ticket-scoped events: `zen:ticket:<numeric id>`. We use the subject as the
// canonical source of the parent ticket id — it is present on every webhook
// we have observed empirically, including ticket.comment_added.
const subjectTicketPrefix = "zen:ticket:"

// WebhookEvent is a Zendesk webhook payload normalized so downstream code can
// dispatch without re-parsing JSON:
//
//   - ID is the Zendesk event id, used for idempotency.
//   - Type is one of the EventType* constants (or any other value Zendesk sends).
//   - Time is the event-level timestamp (best proxy for comment creation time;
//     Zendesk does NOT send per-comment created_at in webhooks).
//   - TicketID is the parent ticket id, parsed from the `subject` field
//     (`zen:ticket:<id>`) — 0 when the event has no ticket scope.
//   - Comment is populated for ticket.comment_added only.
//
// Deliberately NOT here: a parsed Ticket. The full ticket payload on a
// ticket.created event arrives in webhook `detail`, but to keep the database
// path consistent with the polling reconcile we always re-fetch the canonical
// ticket via client.GetTicket. This avoids two diverging JSON shapes hitting
// UpsertTicketFromPayload (webhook detail uses string ids / UPPERCASE status,
// the REST API returns numeric ids / lowercase status).
type WebhookEvent struct {
	ID       string
	Type     string
	Time     time.Time
	TicketID int64
	Comment  *WebhookComment
}

// WebhookComment is the comment payload as carried inside a
// ticket.comment_added webhook event. Fields match the empirical shape
// Zendesk delivers (NOT the /tickets/{id}/comments.json REST shape):
//
//   - String numeric IDs (parsed to int64 here)
//   - `is_public` (not REST's `public`)
//   - Nested `author` object (not flat `author_id`)
//   - No `html_body`, no `created_at`, no `attachments`
type WebhookComment struct {
	ID       int64
	Body     string
	IsPublic bool
	Author   WebhookCommentAuthor
}

// WebhookCommentAuthor is the nested author block inside a webhook comment.
// `IsStaff` maps to the legacy Zendesk role taxonomy via roleFromIsStaff:
// true -> "agent", false -> "end-user". The webhook does not distinguish
// admins from agents; the polling reconcile's BackfillCommentRoles is what
// upgrades the role to "admin" when applicable.
type WebhookCommentAuthor struct {
	ID      int64
	Name    string
	IsStaff bool
}

// roleFromIsStaff returns the canonical role string used by
// UpsertCommentFromPayload / BackfillCommentRoles for a webhook author.
// Matches the values stored in zendesk_comments.author_role.
func roleFromIsStaff(isStaff bool) string {
	if isStaff {
		return "agent"
	}
	return "end-user"
}

// ReconstructCommentHTMLBody wraps a plain-text comment body in the same
// minimal HTML envelope Zendesk emits for API-created plain-text comments:
//
//	<div class="zd-comment" dir="auto"><p dir="auto">{escaped body}</p></div>
//
// Zendesk webhooks do NOT carry html_body for comment events, so the
// webhook ingestion path reconstructs it here so the comment frontend has
// something to render between the webhook landing and the polling reconcile.
// For agent UI replies and email-in customer replies, Zendesk's real
// html_body carries richer formatting (bold/lists/links/quotes/images);
// the periodic polling reconcile overwrites this reconstruction with the
// authoritative html_body on its next pass.
func ReconstructCommentHTMLBody(body string) string {
	return `<div class="zd-comment" dir="auto"><p dir="auto">` +
		html.EscapeString(body) + `</p></div>`
}

// ParseWebhookEvent parses a raw webhook body. It tolerates unknown event
// types (returns a populated WebhookEvent with Comment==nil, TicketID
// populated when the subject is present) so the caller can persist the
// inbox row and mark it 'ignored' rather than rejecting the delivery.
//
// Error contract:
//   - Malformed top-level envelope JSON returns an error. The caller should
//     log the raw body and reject the delivery (Zendesk will retry).
//   - A known event type with a malformed inner body (e.g. event:"a string"
//     when an object is required) also returns an error: the delivery cannot
//     be routed and the inbox row should be marked failed.
//   - Missing or null event field on a known type returns the envelope with
//     a nil Comment (but TicketID may still be populated from `subject`)
//     and no error.
func ParseWebhookEvent(body []byte) (*WebhookEvent, error) {
	var raw struct {
		ID      string          `json:"id"`
		Type    string          `json:"type"`
		Time    time.Time       `json:"time"`
		Subject string          `json:"subject"`
		Event   json.RawMessage `json:"event"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("parsing envelope: %w", err)
	}

	e := &WebhookEvent{
		ID:       raw.ID,
		Type:     raw.Type,
		Time:     raw.Time,
		TicketID: parseSubjectTicketID(raw.Subject),
	}

	// A missing or explicit-null event field is treated uniformly: return the
	// envelope with no Comment populated. The len==0 check covers the omitted
	// case; bytes.Equal against "null" covers explicit JSON null
	// (json.RawMessage retains "null" as a 4-byte literal).
	if len(raw.Event) == 0 || bytes.Equal(raw.Event, []byte("null")) {
		return e, nil
	}

	switch raw.Type {
	case EventTypeTicketCreated, EventTypeTicketUpdated:
		// We deliberately ignore the inner event body for ticket events.
		// The processor will re-fetch the canonical Ticket via client.GetTicket.
		// We still try to unmarshal so a malformed body surfaces as a parse
		// error (consistent with the comment path) rather than silently passing
		// junk through.
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(raw.Event, &probe); err != nil {
			return nil, fmt.Errorf("parsing ticket event body: %w", err)
		}
	case EventTypeTicketCommentAdded:
		var body struct {
			Comment *webhookCommentRaw `json:"comment"`
		}
		if err := json.Unmarshal(raw.Event, &body); err != nil {
			return nil, fmt.Errorf("parsing comment event body: %w", err)
		}
		if body.Comment != nil {
			c, err := body.Comment.toWebhookComment()
			if err != nil {
				return nil, fmt.Errorf("parsing comment fields: %w", err)
			}
			e.Comment = c
		}
	}

	return e, nil
}

// parseSubjectTicketID extracts the numeric ticket id from a webhook
// `subject` value of the form `zen:ticket:<id>`. Returns 0 on any mismatch
// or parse failure — the caller treats 0 as "no ticket scope".
func parseSubjectTicketID(subject string) int64 {
	rest, ok := strings.CutPrefix(subject, subjectTicketPrefix)
	if !ok {
		return 0
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	if err != nil {
		return 0
	}
	return id
}

// webhookCommentRaw is the on-the-wire shape of `event.comment` inside a
// ticket.comment_added envelope. Numeric IDs arrive as JSON strings; we
// parse them to int64 in toWebhookComment.
type webhookCommentRaw struct {
	ID       string                  `json:"id"`
	Body     string                  `json:"body"`
	IsPublic bool                    `json:"is_public"`
	Author   webhookCommentAuthorRaw `json:"author"`
}

type webhookCommentAuthorRaw struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	IsStaff bool   `json:"is_staff"`
}

func (r *webhookCommentRaw) toWebhookComment() (*WebhookComment, error) {
	id, err := strconv.ParseInt(r.ID, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("comment id %q: %w", r.ID, err)
	}
	authorID, err := strconv.ParseInt(r.Author.ID, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("comment author id %q: %w", r.Author.ID, err)
	}
	return &WebhookComment{
		ID:       id,
		Body:     r.Body,
		IsPublic: r.IsPublic,
		Author: WebhookCommentAuthor{
			ID:      authorID,
			Name:    r.Author.Name,
			IsStaff: r.Author.IsStaff,
		},
	}, nil
}
