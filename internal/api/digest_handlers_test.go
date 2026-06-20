package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
)

func TestParseDigestInterval(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected time.Duration
	}{
		{"default empty", "", 7 * 24 * time.Hour},
		{"24h", "24h", 24 * time.Hour},
		{"48h", "48h", 48 * time.Hour},
		{"7d", "7d", 7 * 24 * time.Hour},
		{"14d", "14d", 14 * 24 * time.Hour},
		{"garbage falls back to default", "lol", 7 * 24 * time.Hour},
		{"over cap clamps to 30d", "90d", 30 * 24 * time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseDigestInterval(tt.input); got != tt.expected {
				t.Errorf("parseDigestInterval(%q) = %v, want %v", tt.input, got, tt.expected)
			}
		})
	}
}

// digestMockQuerier embeds db.Querier so only the four methods handleGetDigest
// calls need overriding; any other method left nil would panic if called,
// which is the desired signal that the handler reached unexpected code.
type digestMockQuerier struct {
	db.Querier
	churn       []db.GetPortfolioChurnRiskInteractionsRow
	churnErr    error
	escalations []db.ListDigestEscalationsRow
	escErr      error
	tickets     []db.ListDigestCriticalTicketsRow
	ticketErr   error
	acks        []db.ListSignalAcknowledgmentsRow
	ackErr      error

	userID       pgtype.UUID
	userIDErr    error
	ackCalls     []db.AcknowledgeSignalParams
	ackSignalErr error
	unackCalls   []db.UnacknowledgeSignalParams
	unackErr     error

	churnFPCalls []db.SetInteractionChurnFalsePositiveParams
	churnFPErr   error
	verdictCalls []db.SetHermesEscalationVerdictParams
	verdictErr   error
	dismissCalls []db.DismissSignalParams
	dismissErr   error
}

func (m *digestMockQuerier) GetPortfolioChurnRiskInteractions(_ context.Context, _ db.GetPortfolioChurnRiskInteractionsParams) ([]db.GetPortfolioChurnRiskInteractionsRow, error) {
	return m.churn, m.churnErr
}

func (m *digestMockQuerier) ListDigestEscalations(_ context.Context, _ db.ListDigestEscalationsParams) ([]db.ListDigestEscalationsRow, error) {
	return m.escalations, m.escErr
}

func (m *digestMockQuerier) ListDigestCriticalTickets(_ context.Context, _ db.ListDigestCriticalTicketsParams) ([]db.ListDigestCriticalTicketsRow, error) {
	return m.tickets, m.ticketErr
}

func (m *digestMockQuerier) ListSignalAcknowledgments(_ context.Context) ([]db.ListSignalAcknowledgmentsRow, error) {
	return m.acks, m.ackErr
}

func (m *digestMockQuerier) GetUserIDByEmail(_ context.Context, _ string) (pgtype.UUID, error) {
	return m.userID, m.userIDErr
}

func (m *digestMockQuerier) AcknowledgeSignal(_ context.Context, arg db.AcknowledgeSignalParams) (int64, error) {
	m.ackCalls = append(m.ackCalls, arg)
	return 1, m.ackSignalErr
}

func (m *digestMockQuerier) UnacknowledgeSignal(_ context.Context, arg db.UnacknowledgeSignalParams) error {
	m.unackCalls = append(m.unackCalls, arg)
	return m.unackErr
}

func (m *digestMockQuerier) SetInteractionChurnFalsePositive(_ context.Context, arg db.SetInteractionChurnFalsePositiveParams) error {
	m.churnFPCalls = append(m.churnFPCalls, arg)
	return m.churnFPErr
}

func (m *digestMockQuerier) SetHermesEscalationVerdict(_ context.Context, arg db.SetHermesEscalationVerdictParams) (db.HermesEscalation, error) {
	m.verdictCalls = append(m.verdictCalls, arg)
	return db.HermesEscalation{}, m.verdictErr
}

func (m *digestMockQuerier) DismissSignal(_ context.Context, arg db.DismissSignalParams) error {
	m.dismissCalls = append(m.dismissCalls, arg)
	return m.dismissErr
}

func digestUUID(b byte) pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte{b}, Valid: true}
}

func ts(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}

func callDigest(t *testing.T, q db.Querier) (*httptest.ResponseRecorder, DigestResponse) {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := NewServer(nil, logger, WithQueries(q))

	req := httptest.NewRequest("GET", "/api/digest?interval=7d", nil)
	rec := httptest.NewRecorder()
	s.handleGetDigest(rec, req)

	var resp DigestResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v (body=%s)", err, rec.Body.String())
	}
	return rec, resp
}

func TestHandleGetDigest_HappyPath(t *testing.T) {
	now := time.Now()
	companyA := digestUUID(1) // acme — gets the worst (critical) severity
	companyB := digestUUID(2) // globex

	q := &digestMockQuerier{
		churn: []db.GetPortfolioChurnRiskInteractionsRow{
			{
				InteractionID:      digestUUID(10),
				OccurredAt:         ts(now.Add(-1 * time.Hour)),
				ChurnRiskScore:     0.9, // -> critical
				ChurnRiskLabel:     pgtype.Text{},
				ChurnSignals:       []string{"competitor mentioned"},
				ChurnEvidenceQuote: "they are evaluating a competitor",
				CompanyID:          companyA,
				CompanyName:        pgtype.Text{String: "Acme", Valid: true},
			},
		},
		escalations: []db.ListDigestEscalationsRow{
			{
				ID:          "esc-1",
				SignalType:  "negative_sentiment", // -> high
				AccountID:   companyB,
				AccountName: "Globex",
				EscalatedAt: ts(now.Add(-2 * time.Hour)),
			},
			{
				ID:          "esc-acked",
				SignalType:  "renewal_at_risk", // -> high
				AccountID:   companyB,
				AccountName: "Globex",
				EscalatedAt: ts(now.Add(-3 * time.Hour)),
			},
		},
		tickets: []db.ListDigestCriticalTicketsRow{
			{
				TicketID:         "tkt-1",
				Subject:          pgtype.Text{String: "outage", Valid: true},
				Priority:         pgtype.Text{String: "high", Valid: true}, // -> high
				Status:           "open",
				ZendeskCreatedAt: ts(now.Add(-90 * time.Minute)),
				ZendeskUpdatedAt: ts(now.Add(-90 * time.Minute)),
				CompanyID:        companyA,
				CompanyName:      pgtype.Text{String: "Acme", Valid: true},
			},
		},
		acks: []db.ListSignalAcknowledgmentsRow{
			{
				SignalType: SignalTypeEscalation,
				SignalID:   "esc-acked",
				AckedAt:    ts(now),
				UserName:   "Will",
			},
		},
	}

	rec, resp := callDigest(t, q)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if len(resp.Warnings) != 0 {
		t.Fatalf("expected no warnings, got %v", resp.Warnings)
	}

	// Two accounts (Acme, Globex); acked escalation must be excluded here.
	if len(resp.Accounts) != 2 {
		t.Fatalf("expected 2 accounts, got %d: %+v", len(resp.Accounts), resp.Accounts)
	}

	// Worst-severity ordering: Acme (critical churn) comes before Globex (high).
	if resp.Accounts[0].CompanyName != "Acme" {
		t.Errorf("expected Acme first (critical), got %q", resp.Accounts[0].CompanyName)
	}
	if resp.Accounts[0].WorstSeverity != "critical" {
		t.Errorf("Acme worstSeverity = %q, want critical", resp.Accounts[0].WorstSeverity)
	}
	if resp.Accounts[1].CompanyName != "Globex" {
		t.Errorf("expected Globex second, got %q", resp.Accounts[1].CompanyName)
	}
	if resp.Accounts[1].WorstSeverity != "high" {
		t.Errorf("Globex worstSeverity = %q, want high", resp.Accounts[1].WorstSeverity)
	}

	// Grouping: Acme has churn + ticket (2), Globex has the single unacked escalation (1).
	if len(resp.Accounts[0].Signals) != 2 {
		t.Errorf("Acme signals = %d, want 2", len(resp.Accounts[0].Signals))
	}
	if len(resp.Accounts[1].Signals) != 1 {
		t.Errorf("Globex signals = %d, want 1", len(resp.Accounts[1].Signals))
	}

	// The acked escalation must land in Acknowledged, not Accounts.
	if len(resp.Acknowledged) != 1 {
		t.Fatalf("expected 1 acknowledged signal, got %d: %+v", len(resp.Acknowledged), resp.Acknowledged)
	}
	if resp.Acknowledged[0].ID != "esc-acked" {
		t.Errorf("acknowledged id = %q, want esc-acked", resp.Acknowledged[0].ID)
	}
	if resp.Acknowledged[0].AckedBy != "Will" {
		t.Errorf("acknowledged ackedBy = %q, want Will", resp.Acknowledged[0].AckedBy)
	}
	// And it must not appear in any account card.
	for _, acct := range resp.Accounts {
		for _, sg := range acct.Signals {
			if sg.ID == "esc-acked" {
				t.Errorf("acked signal esc-acked leaked into account %q", acct.CompanyName)
			}
		}
	}
}

func TestHandleGetDigest_EmptyCompanyIDDropped(t *testing.T) {
	now := time.Now()
	valid := digestUUID(1)

	q := &digestMockQuerier{
		escalations: []db.ListDigestEscalationsRow{
			{
				ID:          "esc-valid",
				SignalType:  "negative_sentiment",
				AccountID:   valid,
				AccountName: "Acme",
				EscalatedAt: ts(now.Add(-1 * time.Hour)),
			},
			{
				ID:          "esc-null-company",
				SignalType:  "negative_sentiment",
				AccountID:   pgtype.UUID{Valid: false}, // null account -> empty CompanyID
				AccountName: "Orphan",
				EscalatedAt: ts(now.Add(-2 * time.Hour)),
			},
		},
		tickets: []db.ListDigestCriticalTicketsRow{
			{
				TicketID:         "tkt-null",
				Subject:          pgtype.Text{String: "no company", Valid: true},
				Priority:         pgtype.Text{String: "urgent", Valid: true},
				Status:           "open",
				ZendeskCreatedAt: ts(now),
				ZendeskUpdatedAt: ts(now),
				CompanyID:        pgtype.UUID{Valid: false}, // null -> dropped
				CompanyName:      pgtype.Text{},
			},
		},
	}

	rec, resp := callDigest(t, q)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if len(resp.Accounts) != 1 {
		t.Fatalf("expected 1 account, got %d: %+v", len(resp.Accounts), resp.Accounts)
	}
	if resp.Accounts[0].CompanyName != "Acme" {
		t.Errorf("expected only Acme, got %q", resp.Accounts[0].CompanyName)
	}
	for _, acct := range resp.Accounts {
		for _, sg := range acct.Signals {
			if sg.ID == "esc-null-company" || sg.ID == "tkt-null" {
				t.Errorf("signal with empty companyId leaked into accounts: %q", sg.ID)
			}
		}
	}
}

func TestHandleGetDigest_PartialFailureWarns(t *testing.T) {
	now := time.Now()
	valid := digestUUID(1)

	q := &digestMockQuerier{
		churnErr: errors.New("boom"), // churn source fails
		escalations: []db.ListDigestEscalationsRow{
			{
				ID:          "esc-1",
				SignalType:  "negative_sentiment",
				AccountID:   valid,
				AccountName: "Acme",
				EscalatedAt: ts(now.Add(-1 * time.Hour)),
			},
		},
	}

	rec, resp := callDigest(t, q)
	// Partial failure still returns 200.
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	// Other sources still present.
	if len(resp.Accounts) != 1 {
		t.Fatalf("expected 1 account from surviving source, got %d", len(resp.Accounts))
	}
	if resp.Accounts[0].CompanyName != "Acme" {
		t.Errorf("expected Acme, got %q", resp.Accounts[0].CompanyName)
	}
	// And a warning was recorded for the failed source.
	if len(resp.Warnings) != 1 {
		t.Fatalf("expected 1 warning, got %d: %v", len(resp.Warnings), resp.Warnings)
	}
}

func TestValidSignalType(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"churn_interaction", true},
		{"escalation", true},
		{"support_ticket", true},
		{"", false},
		{"tasks", false},
		{"CHURN_INTERACTION", false},
	}
	for _, tt := range tests {
		t.Run("type_"+tt.input, func(t *testing.T) {
			if got := validSignalType(tt.input); got != tt.expected {
				t.Errorf("validSignalType(%q) = %v, want %v", tt.input, got, tt.expected)
			}
		})
	}
}

func newAckServer(q db.Querier) *Server {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewServer(nil, logger, WithQueries(q))
}

func ackRequestWithUser(method, body string, user *auth.User) *http.Request {
	req := httptest.NewRequest(method, "/api/digest/ack", bytes.NewBufferString(body))
	if user != nil {
		req = req.WithContext(context.WithValue(req.Context(), userContextKey, user))
	}
	return req
}

func TestHandleAckSignal_InvalidInput(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"invalid signal type", `{"signalType":"tasks","signalId":"abc"}`},
		{"missing signal id", `{"signalType":"escalation","signalId":""}`},
		{"malformed json", `{not json`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A nil-embedded mock would panic if any DB method were reached,
			// proving validation short-circuits before any DB call.
			q := &digestMockQuerier{}
			s := newAckServer(q)
			rec := httptest.NewRecorder()
			s.handleAckSignal(rec, ackRequestWithUser(http.MethodPost, tt.body, &auth.User{Email: "rep@solo.io"}))

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d (body=%s)", rec.Code, rec.Body.String())
			}
			if len(q.ackCalls) != 0 {
				t.Fatalf("expected no AcknowledgeSignal calls, got %d", len(q.ackCalls))
			}
		})
	}
}

func TestHandleAckSignal_Unauthenticated(t *testing.T) {
	q := &digestMockQuerier{}
	s := newAckServer(q)
	rec := httptest.NewRecorder()
	// Valid body, but no user injected into the context.
	s.handleAckSignal(rec, ackRequestWithUser(http.MethodPost, `{"signalType":"escalation","signalId":"esc-1"}`, nil))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d (body=%s)", rec.Code, rec.Body.String())
	}
	if len(q.ackCalls) != 0 {
		t.Fatalf("expected no AcknowledgeSignal calls, got %d", len(q.ackCalls))
	}
}

func TestHandleAckSignal_NoUserRow(t *testing.T) {
	// Authenticated email with no matching users row: the lookup returns
	// pgx.ErrNoRows, which is a client/auth condition (401), not a 500.
	q := &digestMockQuerier{userIDErr: pgx.ErrNoRows}
	s := newAckServer(q)
	rec := httptest.NewRecorder()
	s.handleAckSignal(rec, ackRequestWithUser(http.MethodPost, `{"signalType":"escalation","signalId":"esc-1"}`, &auth.User{Email: "ghost@solo.io"}))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d (body=%s)", rec.Code, rec.Body.String())
	}
	if len(q.ackCalls) != 0 {
		t.Fatalf("expected no AcknowledgeSignal calls, got %d", len(q.ackCalls))
	}
}

func TestHandleAckSignal_HappyPath(t *testing.T) {
	wantUser := digestUUID(7)
	q := &digestMockQuerier{userID: wantUser}
	s := newAckServer(q)
	rec := httptest.NewRecorder()
	s.handleAckSignal(rec, ackRequestWithUser(http.MethodPost, `{"signalType":"churn_interaction","signalId":"int-42"}`, &auth.User{Email: "rep@solo.io"}))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body=%s)", rec.Code, rec.Body.String())
	}
	var resp map[string]bool
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v (body=%s)", err, rec.Body.String())
	}
	if !resp["success"] {
		t.Fatalf("expected success=true, got %v", resp)
	}
	if len(q.ackCalls) != 1 {
		t.Fatalf("expected 1 AcknowledgeSignal call, got %d", len(q.ackCalls))
	}
	got := q.ackCalls[0]
	if got.SignalType != "churn_interaction" || got.SignalID != "int-42" {
		t.Errorf("unexpected ack params: %+v", got)
	}
	if got.UserID != wantUser {
		t.Errorf("expected attributed UserID %v, got %v", wantUser, got.UserID)
	}
}

func TestHandleUnackSignal_HappyPath(t *testing.T) {
	q := &digestMockQuerier{}
	s := newAckServer(q)
	rec := httptest.NewRecorder()
	// The global auth middleware authenticates all /api/digest/ack requests;
	// unack just doesn't use the user identity (no attribution needed), so the
	// handler itself never reads the context user. We pass nil here to document
	// that the handler doesn't depend on it.
	s.handleUnackSignal(rec, ackRequestWithUser(http.MethodDelete, `{"signalType":"support_ticket","signalId":"tkt-9"}`, nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body=%s)", rec.Code, rec.Body.String())
	}
	if len(q.unackCalls) != 1 {
		t.Fatalf("expected 1 UnacknowledgeSignal call, got %d", len(q.unackCalls))
	}
	got := q.unackCalls[0]
	if got.SignalType != "support_ticket" || got.SignalID != "tkt-9" {
		t.Errorf("unexpected unack params: %+v", got)
	}
}

func TestHandleUnackSignal_InvalidInput(t *testing.T) {
	q := &digestMockQuerier{}
	s := newAckServer(q)
	rec := httptest.NewRecorder()
	s.handleUnackSignal(rec, ackRequestWithUser(http.MethodDelete, `{"signalType":"nope","signalId":"x"}`, nil))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d (body=%s)", rec.Code, rec.Body.String())
	}
	if len(q.unackCalls) != 0 {
		t.Fatalf("expected no UnacknowledgeSignal calls, got %d", len(q.unackCalls))
	}
}

func dismissRequest(body string, user *auth.User) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/digest/dismiss", bytes.NewBufferString(body))
	if user != nil {
		req = req.WithContext(context.WithValue(req.Context(), userContextKey, user))
	}
	return req
}

// A churn dismiss writes a churn false positive keyed by interaction UUID, and
// must not touch the ack table or other sources.
func TestHandleDismissSignal_Churn(t *testing.T) {
	interactionID := digestUUID(9)
	q := &digestMockQuerier{}
	s := newAckServer(q)
	rec := httptest.NewRecorder()
	body := `{"signalType":"churn_interaction","signalId":"` + uuidToString(interactionID) + `"}`
	s.handleDismissSignal(rec, dismissRequest(body, &auth.User{Email: "rep@solo.io"}))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body=%s)", rec.Code, rec.Body.String())
	}
	if len(q.churnFPCalls) != 1 {
		t.Fatalf("expected 1 churn FP call, got %d", len(q.churnFPCalls))
	}
	got := q.churnFPCalls[0]
	if !got.IsFalsePositive || got.InteractionID != interactionID {
		t.Errorf("unexpected churn FP params: %+v", got)
	}
	if len(q.dismissCalls) != 0 || len(q.verdictCalls) != 0 {
		t.Error("churn dismiss should not write to dismiss/verdict paths")
	}
}

func TestHandleDismissSignal_ChurnInvalidUUID(t *testing.T) {
	q := &digestMockQuerier{}
	s := newAckServer(q)
	rec := httptest.NewRecorder()
	s.handleDismissSignal(rec, dismissRequest(`{"signalType":"churn_interaction","signalId":"not-a-uuid"}`, &auth.User{Email: "rep@solo.io"}))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d (body=%s)", rec.Code, rec.Body.String())
	}
	if len(q.churnFPCalls) != 0 {
		t.Fatalf("expected no churn FP calls, got %d", len(q.churnFPCalls))
	}
}

// An escalation dismiss stamps a false_positive verdict on the text-id row.
func TestHandleDismissSignal_Escalation(t *testing.T) {
	q := &digestMockQuerier{}
	s := newAckServer(q)
	rec := httptest.NewRecorder()
	s.handleDismissSignal(rec, dismissRequest(`{"signalType":"escalation","signalId":"esc-7"}`, &auth.User{Email: "rep@solo.io"}))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body=%s)", rec.Code, rec.Body.String())
	}
	if len(q.verdictCalls) != 1 {
		t.Fatalf("expected 1 verdict call, got %d", len(q.verdictCalls))
	}
	got := q.verdictCalls[0]
	if got.ID != "esc-7" || got.Verdict.String != "false_positive" {
		t.Errorf("unexpected verdict params: %+v", got)
	}
}

func TestHandleDismissSignal_EscalationNotFound(t *testing.T) {
	q := &digestMockQuerier{verdictErr: pgx.ErrNoRows}
	s := newAckServer(q)
	rec := httptest.NewRecorder()
	s.handleDismissSignal(rec, dismissRequest(`{"signalType":"escalation","signalId":"missing"}`, &auth.User{Email: "rep@solo.io"}))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d (body=%s)", rec.Code, rec.Body.String())
	}
}

// A ticket dismiss is a permanent acknowledgment with the dismisser attributed.
func TestHandleDismissSignal_Ticket(t *testing.T) {
	wantUser := digestUUID(3)
	q := &digestMockQuerier{userID: wantUser}
	s := newAckServer(q)
	rec := httptest.NewRecorder()
	s.handleDismissSignal(rec, dismissRequest(`{"signalType":"support_ticket","signalId":"tkt-5"}`, &auth.User{Email: "rep@solo.io"}))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body=%s)", rec.Code, rec.Body.String())
	}
	if len(q.dismissCalls) != 1 {
		t.Fatalf("expected 1 dismiss call, got %d", len(q.dismissCalls))
	}
	got := q.dismissCalls[0]
	if got.SignalType != "support_ticket" || got.SignalID != "tkt-5" || got.UserID != wantUser {
		t.Errorf("unexpected dismiss params: %+v", got)
	}
}

func TestHandleDismissSignal_TicketUnauthenticated(t *testing.T) {
	q := &digestMockQuerier{}
	s := newAckServer(q)
	rec := httptest.NewRecorder()
	// No user in context: ticket dismiss needs attribution -> 401, no write.
	s.handleDismissSignal(rec, dismissRequest(`{"signalType":"support_ticket","signalId":"tkt-5"}`, nil))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d (body=%s)", rec.Code, rec.Body.String())
	}
	if len(q.dismissCalls) != 0 {
		t.Fatalf("expected no dismiss calls, got %d", len(q.dismissCalls))
	}
}

func TestHandleDismissSignal_InvalidInput(t *testing.T) {
	q := &digestMockQuerier{}
	s := newAckServer(q)
	rec := httptest.NewRecorder()
	s.handleDismissSignal(rec, dismissRequest(`{"signalType":"tasks","signalId":"x"}`, &auth.User{Email: "rep@solo.io"}))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d (body=%s)", rec.Code, rec.Body.String())
	}
	if len(q.churnFPCalls)+len(q.verdictCalls)+len(q.dismissCalls) != 0 {
		t.Fatal("invalid signalType must not reach any DB write")
	}
}
