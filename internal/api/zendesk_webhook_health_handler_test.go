package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/test"
)

// zendeskWebhookHealthFakeQueries is a focused fake that only implements the
// single query the health endpoint depends on. It's a sibling of the larger
// zendeskWebhookFakeQueries used by the receiver handler tests — keeping it
// separate avoids muddying that fake with health-specific knobs that no other
// test needs.
type zendeskWebhookHealthFakeQueries struct {
	db.Querier

	latestTs  pgtype.Timestamptz
	latestErr error
}

func (q *zendeskWebhookHealthFakeQueries) GetLatestWebhookEventReceivedAt(_ context.Context) (pgtype.Timestamptz, error) {
	if q.latestErr != nil {
		return pgtype.Timestamptz{}, q.latestErr
	}
	return q.latestTs, nil
}

// newZendeskWebhookHealthServer builds a Server with the supplied fake querier
// and a no-op logger. No Zendesk config or processor is required for the
// health endpoint — it reads inbox state and nothing more.
func newZendeskWebhookHealthServer(t *testing.T, fake *zendeskWebhookHealthFakeQueries) *Server {
	t.Helper()
	return NewServer(
		nil,
		test.TestLogger(t),
		WithQueries(fake),
	)
}

func TestZendeskWebhookHealth_ReturnsLastEventAge(t *testing.T) {
	// 120 seconds ago, truncated to second precision so the JSON round-trips
	// cleanly. The handler computes seconds via time.Since() which uses the
	// monotonic clock, so the result is robust against wall-clock skips.
	target := time.Now().UTC().Add(-120 * time.Second).Truncate(time.Second)

	fake := &zendeskWebhookHealthFakeQueries{
		latestTs: pgtype.Timestamptz{Time: target, Valid: true},
	}
	s := newZendeskWebhookHealthServer(t, fake)

	req := httptest.NewRequest(http.MethodGet, "/api/health/zendesk-webhook", nil)
	rr := httptest.NewRecorder()
	s.handleZendeskWebhookHealth(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}

	// Decode into a map of json.RawMessage so we can verify that the two fields
	// are present and non-null, then assert types/values individually.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rr.Body.Bytes(), &raw); err != nil {
		t.Fatalf("json.Unmarshal: %v; body=%s", err, rr.Body.String())
	}
	if _, ok := raw["last_event_received_at"]; !ok {
		t.Fatalf("response missing last_event_received_at; body=%s", rr.Body.String())
	}
	if _, ok := raw["seconds_since_last_event"]; !ok {
		t.Fatalf("response missing seconds_since_last_event; body=%s", rr.Body.String())
	}
	if string(raw["last_event_received_at"]) == "null" {
		t.Errorf("last_event_received_at should be non-null; body=%s", rr.Body.String())
	}

	// seconds_since_last_event must be an integer (no decimals). Decode into
	// int64 directly to catch any float drift.
	var secs int64
	if err := json.Unmarshal(raw["seconds_since_last_event"], &secs); err != nil {
		t.Fatalf("seconds_since_last_event not an int64: %v; raw=%s", err, raw["seconds_since_last_event"])
	}
	if secs < 119 || secs > 122 {
		t.Errorf("seconds_since_last_event = %d, want ~120 (window 119..122)", secs)
	}

	// last_event_received_at should be parseable as RFC3339 and match the
	// timestamp we configured.
	var gotTs time.Time
	if err := json.Unmarshal(raw["last_event_received_at"], &gotTs); err != nil {
		t.Fatalf("last_event_received_at not a timestamp: %v; raw=%s", err, raw["last_event_received_at"])
	}
	if !gotTs.Equal(target) {
		t.Errorf("last_event_received_at = %s, want %s", gotTs, target)
	}
}

func TestZendeskWebhookHealth_NoEventsEver_Returns200WithNull(t *testing.T) {
	// MAX() against an empty table returns SQL NULL, which pgx surfaces as
	// pgtype.Timestamptz{Valid: false}.
	fake := &zendeskWebhookHealthFakeQueries{
		latestTs: pgtype.Timestamptz{Valid: false},
	}
	s := newZendeskWebhookHealthServer(t, fake)

	req := httptest.NewRequest(http.MethodGet, "/api/health/zendesk-webhook", nil)
	rr := httptest.NewRecorder()
	s.handleZendeskWebhookHealth(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (empty table is not an error); body=%s",
			rr.Code, rr.Body.String())
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rr.Body.Bytes(), &raw); err != nil {
		t.Fatalf("json.Unmarshal: %v; body=%s", err, rr.Body.String())
	}
	if got, ok := raw["last_event_received_at"]; !ok || string(got) != "null" {
		t.Errorf("last_event_received_at = %s, want null", got)
	}
	if got, ok := raw["seconds_since_last_event"]; !ok || string(got) != "null" {
		t.Errorf("seconds_since_last_event = %s, want null", got)
	}
}

func TestZendeskWebhookHealth_FutureTimestampClampsToZero(t *testing.T) {
	// Postgres clock can drift slightly ahead of the api pod's wall clock, so
	// the latest received_at can arrive "in the future" by a few seconds. The
	// handler clamps the resulting negative duration to 0 rather than emitting
	// a negative seconds_since_last_event that would confuse alerting.
	future := time.Now().UTC().Add(30 * time.Second).Truncate(time.Second)
	fake := &zendeskWebhookHealthFakeQueries{
		latestTs: pgtype.Timestamptz{Time: future, Valid: true},
	}
	s := newZendeskWebhookHealthServer(t, fake)

	req := httptest.NewRequest(http.MethodGet, "/api/health/zendesk-webhook", nil)
	rr := httptest.NewRecorder()
	s.handleZendeskWebhookHealth(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rr.Body.Bytes(), &raw); err != nil {
		t.Fatalf("json.Unmarshal: %v; body=%s", err, rr.Body.String())
	}
	var secs int64
	if err := json.Unmarshal(raw["seconds_since_last_event"], &secs); err != nil {
		t.Fatalf("seconds_since_last_event not int64: %v; raw=%s", err, raw["seconds_since_last_event"])
	}
	if secs != 0 {
		t.Errorf("seconds_since_last_event = %d, want 0 (clamped)", secs)
	}
}

func TestZendeskWebhookHealth_DBError_Returns500(t *testing.T) {
	fake := &zendeskWebhookHealthFakeQueries{
		latestErr: errors.New("connection refused"),
	}
	s := newZendeskWebhookHealthServer(t, fake)

	req := httptest.NewRequest(http.MethodGet, "/api/health/zendesk-webhook", nil)
	rr := httptest.NewRecorder()
	s.handleZendeskWebhookHealth(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500; body=%s", rr.Code, rr.Body.String())
	}
}

func TestZendeskWebhookHealth_NonGET_405(t *testing.T) {
	// Exercise the registered mux so the method-based pattern fires — Go 1.22's
	// pattern matcher returns 405 for the wrong method on a method-prefixed
	// pattern like "GET /api/health/zendesk-webhook".
	fake := &zendeskWebhookHealthFakeQueries{
		latestTs: pgtype.Timestamptz{Valid: false},
	}
	s := newZendeskWebhookHealthServer(t, fake)

	req := httptest.NewRequest(http.MethodPost, "/api/health/zendesk-webhook", nil)
	rr := httptest.NewRecorder()
	s.mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405 (Go's mux rejects non-GET for GET-only patterns); body=%s",
			rr.Code, rr.Body.String())
	}
}
