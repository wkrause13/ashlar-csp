package api

import (
	"encoding/json"
	"net/http"
	"time"
)

// zendeskWebhookHealthResponse is the JSON shape returned by
// GET /api/health/zendesk-webhook. Both fields are pointers so they marshal as
// JSON null when no webhook event has ever been received (MAX() against an
// empty inbox). Alerting consumers decide whether NULL pages or not — this
// endpoint just reports the facts.
type zendeskWebhookHealthResponse struct {
	LastEventReceivedAt   *time.Time `json:"last_event_received_at"`
	SecondsSinceLastEvent *int64     `json:"seconds_since_last_event"`
}

// handleZendeskWebhookHealth reports how stale our Zendesk webhook ingest is
// by exposing MAX(received_at) from zendesk_webhook_events. External alerting
// uses this to detect quiet deliveries — e.g. a Zendesk admin disabled a
// trigger by mistake or our ingress is broken.
//
// Empty inbox -> 200 with both fields JSON null. Query error -> 500.
//
// The endpoint is registered as a public path (no JWT) so monitoring agents
// can poll it without provisioning credentials.
//
//	@Summary		Zendesk webhook ingest health
//	@Description	Reports staleness of the Zendesk webhook inbox by returning MAX(received_at) from zendesk_webhook_events. Both fields are null when the inbox is empty. Public endpoint — no authentication required so monitoring agents can poll without credentials.
//	@Tags			system
//	@Produce		json
//	@Success		200	{object}	zendeskWebhookHealthResponse	"Webhook ingest staleness; fields are null on empty inbox"
//	@Failure		500	{object}	docs.ErrorResponse				"Failed to read webhook health"
//	@Router			/health/zendesk-webhook [get]
func (s *Server) handleZendeskWebhookHealth(w http.ResponseWriter, r *http.Request) {
	ts, err := s.queries.GetLatestWebhookEventReceivedAt(r.Context())
	if err != nil {
		s.logger.Error("zendesk_webhook_health_query_error", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to read webhook health")
		return
	}

	resp := zendeskWebhookHealthResponse{}
	// pgtype.Timestamptz.Valid is false when the underlying SQL value was NULL
	// — exactly what MAX() against an empty table returns. In that case both
	// pointers stay nil and the response carries JSON nulls.
	if ts.Valid {
		t := ts.Time.UTC()
		resp.LastEventReceivedAt = &t
		// Clamp to zero: the DB timestamp arrives as a wall-clock-only
		// time.Time, so a small clock skew between Postgres and the api pod
		// can produce a negative duration. Alerting rules express staleness
		// as "value > N", so a negative reading is at best surprising and at
		// worst confusing on a dashboard.
		secs := int64(time.Since(t).Seconds())
		if secs < 0 {
			secs = 0
		}
		resp.SecondsSinceLastEvent = &secs
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		// Body is already half-written by this point; nothing useful to do
		// besides logging so an operator can correlate.
		s.logger.Warn("zendesk_webhook_health_encode_error", "error", err)
	}
}
