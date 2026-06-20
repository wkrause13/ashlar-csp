package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/zendesk"
)

// ZendeskConfig holds Zendesk webhook-related configuration for the API
// server. WebhookSecret is the shared HMAC secret configured in Zendesk's
// webhook admin UI; without it the handler refuses deliveries with 503 so the
// operator notices the misconfiguration (Zendesk will retry on its own).
type ZendeskConfig struct {
	WebhookSecret string
}

// maxZendeskWebhookBodyBytes caps the body read at 5 MiB. Real Zendesk
// payloads are well under 100 KiB; the cap is defensive against malformed
// or hostile requests, not a tuning knob.
const maxZendeskWebhookBodyBytes = 5 << 20

// handleZendeskWebhook receives Zendesk webhook deliveries at
// POST /api/zendesk/webhooks. It mirrors the Slack events pattern: verify
// signature, persist the raw payload to the inbox, ack 200 immediately, and
// dispatch processing to a goroutine using context.Background() (the request
// context is torn down once we ack).
//
//	@Summary		Zendesk webhook receiver
//	@Description	Receives Zendesk webhook deliveries (ticket.created/updated/comment_added). Public endpoint — authenticated via Zendesk webhook HMAC signature headers, not cookie/API key. Persists the raw body to the inbox before parsing, then acks 200 and processes asynchronously. Duplicate event IDs are idempotently ignored.
//	@Tags			integrations
//	@Accept			json
//	@Produce		json
//	@Param			X-Zendesk-Webhook-Signature				header	string	true	"Zendesk webhook HMAC-SHA256 signature"
//	@Param			X-Zendesk-Webhook-Signature-Timestamp	header	string	true	"Zendesk-provided timestamp used in signature verification"
//	@Success		200	{string}	string				"Event accepted (or duplicate idempotent no-op)"
//	@Failure		400	{object}	docs.ErrorResponse	"Could not read request body"
//	@Failure		401	{object}	docs.ErrorResponse	"Invalid signature"
//	@Failure		413	{object}	docs.ErrorResponse	"Payload too large"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to persist webhook event"
//	@Failure		503	{object}	docs.ErrorResponse	"Zendesk webhook not configured"
//	@Router			/zendesk/webhooks [post]
func (s *Server) handleZendeskWebhook(w http.ResponseWriter, r *http.Request) {
	if s.zendeskConfig == nil || s.zendeskConfig.WebhookSecret == "" {
		s.logger.Warn("Zendesk webhook received but Zendesk is not configured")
		s.errorResponse(w, http.StatusServiceUnavailable, "Zendesk webhook not configured")
		return
	}

	// MaxBytesReader (not io.LimitReader) so an oversized body surfaces as a
	// 413 Payload Too Large with a distinct log line. io.LimitReader would
	// silently truncate at the cap; the truncated bytes would then fail HMAC
	// verification with a misleading 401 "Invalid signature" and burn operator
	// time chasing a phantom signing bug.
	r.Body = http.MaxBytesReader(w, r.Body, maxZendeskWebhookBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			s.logger.Warn("Zendesk webhook body exceeded size cap", "limit", mbe.Limit)
			s.errorResponse(w, http.StatusRequestEntityTooLarge, "payload too large")
			return
		}
		s.logger.Warn("Zendesk webhook body read failed", "error", err)
		s.errorResponse(w, http.StatusBadRequest, "could not read request body")
		return
	}

	sig := r.Header.Get("X-Zendesk-Webhook-Signature")
	ts := r.Header.Get("X-Zendesk-Webhook-Signature-Timestamp")
	if err := zendesk.VerifyWebhookSignature([]byte(s.zendeskConfig.WebhookSecret), body, sig, ts, time.Now()); err != nil {
		s.logger.Warn("Zendesk webhook signature verification failed", "error", err)
		s.errorResponse(w, http.StatusUnauthorized, "Invalid signature")
		return
	}

	// Insert-first: persist the raw body to the inbox BEFORE attempting full
	// parsing. Capturing the raw payload regardless of parse success is
	// load-bearing for debugging payload-shape drift — Zendesk doesn't expose
	// invocation request bodies via API, and the api pod logs only carry the
	// parser's error message, not the body itself. With insert-first, every
	// signed delivery survives in the zendesk_webhook_events.payload column
	// no matter how badly we mis-modeled the shape.
	//
	// Extract just enough envelope fields here (id, type, subject) to drive
	// the unique-constraint dedup key. Full parse happens in the async path.
	preview := extractEnvelopePreview(body)

	row, err := s.queries.InsertZendeskWebhookEvent(r.Context(), db.InsertZendeskWebhookEventParams{
		EventID:         preview.eventID,
		EventType:       preview.eventType,
		ZendeskTicketID: pgtype.Text{String: strconv.FormatInt(preview.ticketID, 10), Valid: preview.ticketID > 0},
		Payload:         body,
		Signature:       sig,
	})
	if err != nil {
		// Per InsertZendeskWebhookEvent docstring: a duplicate event_id
		// surfaces as pgx.ErrNoRows because ON CONFLICT DO NOTHING returns
		// zero rows. That's a successful idempotent no-op — ack 200 and
		// skip processing. Any other error is a real failure.
		if errors.Is(err, pgx.ErrNoRows) {
			s.logger.Info("Zendesk webhook duplicate event ignored", "event_id", preview.eventID)
			w.WriteHeader(http.StatusOK)
			return
		}
		s.logger.Error("failed to insert Zendesk webhook event", "event_id", preview.eventID, "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Ack immediately — Zendesk's delivery timeout is short, so we never
	// block on processing.
	w.WriteHeader(http.StatusOK)

	// Belt-and-suspenders: row.ID.Valid distinguishes a freshly inserted row
	// from the (already-handled) duplicate path above. Only dispatch when we
	// actually persisted a new inbox row.
	//
	// The goroutine is wrapped with a panic recover() so a bug downstream
	// (nil-deref in the processor, panic in an enrichment call, etc.) cannot
	// crash the api process AND leaves the inbox row marked failed instead of
	// stuck at 'received' forever. Zendesk has already exhausted its retries
	// by the time we process, so a panic without recovery is doubly costly.
	// The stable log key zendesk_webhook_panic lets log-based alerting fire
	// without scraping.
	if row.ID.Valid {
		go func() {
			defer func() {
				if rec := recover(); rec != nil {
					s.logger.Error("zendesk_webhook_panic",
						"event_id", preview.eventID,
						"row_id", row.ID,
						"panic", rec,
					)
					_ = s.queries.MarkZendeskWebhookEventFailed(context.Background(),
						db.MarkZendeskWebhookEventFailedParams{
							ID:    row.ID,
							Error: pgtype.Text{String: fmt.Sprintf("panic: %v", rec), Valid: true},
						})
				}
			}()
			s.processZendeskWebhookBody(row, body)
		}()
	}
}

// envelopePreview is the minimum metadata extracted before the inbox insert.
// All fields are best-effort; on total parse failure they default to a
// sha256-derived synthetic event_id so duplicate-garbage retries still dedup.
type envelopePreview struct {
	eventID   string
	eventType string
	ticketID  int64
}

// extractEnvelopePreview pulls (id, type, subject) out of the Zendesk webhook
// envelope for the inbox insert. Tolerant: any unmarshal failure falls back
// to a synthetic sha256-derived event_id so we never lose deduplication.
func extractEnvelopePreview(body []byte) envelopePreview {
	var raw struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Subject string `json:"subject"`
	}
	_ = json.Unmarshal(body, &raw)

	out := envelopePreview{eventID: raw.ID, eventType: raw.Type}

	// Subject is "zen:ticket:<id>" on every ticket-scoped event we've seen.
	if rest, ok := strings.CutPrefix(raw.Subject, "zen:ticket:"); ok {
		if id, err := strconv.ParseInt(rest, 10, 64); err == nil {
			out.ticketID = id
		}
	}

	if out.eventID == "" {
		sum := sha256.Sum256(body)
		out.eventID = "sha256:" + hex.EncodeToString(sum[:])
	}
	return out
}

// processZendeskWebhookBody parses the raw body that's already persisted to
// the inbox and dispatches it to the processor. Parse failures here are
// recoverable: the row stays in the inbox (status='failed') with the parser
// error captured so operators can inspect the raw bytes and fix the parser.
//
// This is called from a goroutine after the synchronous ack, so it MUST use
// context.Background().
func (s *Server) processZendeskWebhookBody(row db.ZendeskWebhookEvent, body []byte) {
	ctx := context.Background()

	event, err := zendesk.ParseWebhookEvent(body)
	if err != nil {
		s.logger.Warn("Zendesk webhook payload parse failed; row preserved for inspection",
			"row_id", row.ID,
			"event_id", row.EventID,
			"error", err)
		if markErr := s.queries.MarkZendeskWebhookEventFailed(ctx, db.MarkZendeskWebhookEventFailedParams{
			ID:    row.ID,
			Error: pgtype.Text{String: "parse failed: " + err.Error(), Valid: true},
		}); markErr != nil {
			s.logger.Error("zendesk_webhook_mark_error",
				"row_id", row.ID,
				"event_id", row.EventID,
				"transition", "failed",
				"error", markErr)
		}
		return
	}

	s.processZendeskWebhookEvent(row, event)
}

// processZendeskWebhookEvent applies one previously-persisted webhook event
// using the shared WebhookProcessor and records the outcome on the inbox row.
// MUST use context.Background(): the request context that drove the original
// HTTP handler has already been canceled by the time we ack 200.
func (s *Server) processZendeskWebhookEvent(row db.ZendeskWebhookEvent, event *zendesk.WebhookEvent) {
	ctx := context.Background()

	if s.zendeskProcessor == nil {
		s.logger.Error("Zendesk webhook processor not configured; cannot process event",
			"event_id", event.ID, "row_id", row.ID)
		_ = s.queries.MarkZendeskWebhookEventFailed(ctx, db.MarkZendeskWebhookEventFailedParams{
			ID:    row.ID,
			Error: pgtype.Text{String: "zendesk processor not configured", Valid: true},
		})
		return
	}

	if err := s.zendeskProcessor.Process(ctx, event); err != nil {
		s.logger.Error("Zendesk webhook processing failed",
			"event_id", event.ID, "event_type", event.Type, "error", err)
		if markErr := s.queries.MarkZendeskWebhookEventFailed(ctx, db.MarkZendeskWebhookEventFailedParams{
			ID:    row.ID,
			Error: pgtype.Text{String: err.Error(), Valid: true},
		}); markErr != nil {
			// Stable log key zendesk_webhook_mark_error + transition lets
			// log-based alerts catch rows stuck at 'received' due to Mark*
			// DB blips without scraping per-call wording.
			s.logger.Error("zendesk_webhook_mark_error",
				"row_id", row.ID,
				"event_id", event.ID,
				"transition", "failed",
				"error", markErr,
			)
		}
		return
	}

	if !isHandledZendeskEventType(event.Type) {
		if err := s.queries.MarkZendeskWebhookEventIgnored(ctx, row.ID); err != nil {
			s.logger.Error("zendesk_webhook_mark_error",
				"row_id", row.ID,
				"event_id", event.ID,
				"transition", "ignored",
				"error", err,
			)
		}
		return
	}

	if err := s.queries.MarkZendeskWebhookEventProcessed(ctx, row.ID); err != nil {
		s.logger.Error("zendesk_webhook_mark_error",
			"row_id", row.ID,
			"event_id", event.ID,
			"transition", "processed",
			"error", err,
		)
	}
}

// isHandledZendeskEventType reports whether the given Zendesk event type is
// one the processor actually dispatches. Unknown types are parsed (so the
// inbox row is written) but routed to status='ignored' rather than 'processed'.
func isHandledZendeskEventType(eventType string) bool {
	switch eventType {
	case zendesk.EventTypeTicketCreated,
		zendesk.EventTypeTicketUpdated,
		zendesk.EventTypeTicketCommentAdded:
		return true
	}
	return false
}
