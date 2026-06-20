package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

const (
	digestDefaultWindow = 7 * 24 * time.Hour
	digestMaxWindow     = 30 * 24 * time.Hour
	digestQueryLimit    = 100
)

var digestIntervalRegex = regexp.MustCompile(`^(\d+)(h|d)$`)

// parseDigestInterval parses a digest time-window string such as "24h" or
// "7d". Invalid input falls back to the 7-day default; windows larger than
// 30 days are clamped to 30 days.
func parseDigestInterval(s string) time.Duration {
	matches := digestIntervalRegex.FindStringSubmatch(s)
	if matches == nil {
		return digestDefaultWindow
	}
	n, err := strconv.Atoi(matches[1])
	if err != nil {
		return digestDefaultWindow
	}
	var d time.Duration
	switch matches[2] {
	case "h":
		d = time.Duration(n) * time.Hour
	case "d":
		d = time.Duration(n) * 24 * time.Hour
	default:
		return digestDefaultWindow
	}
	if d > digestMaxWindow {
		return digestMaxWindow
	}
	return d
}

// churnSignalTitle builds a human title from a churn interaction's signal
// labels, falling back to a generic phrase when none are present.
func churnSignalTitle(signals []string) string {
	if len(signals) == 0 {
		return "Churn risk signal"
	}
	joined := strings.Join(signals, ", ")
	if joined == "" {
		return "Churn risk signal"
	}
	return joined
}

// handleGetDigest aggregates churn, escalation, and support-ticket signals
// across the portfolio into a per-account digest, partitioning acknowledged
// signals out into a separate list. Individual source failures degrade
// gracefully into warnings rather than failing the whole request.
//
//	@Summary		Get portfolio signal digest
//	@Description	Aggregates churn, escalation, and ticket signals into a per-account homepage digest. Each source is capped at the 100 most-relevant in-window items, so the digest is a high-signal summary rather than an exhaustive list.
//	@Tags			digest
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			interval		query		string	false	"Time window: Nh or Nd (e.g. 24h, 7d). Default 7d, max 30d"
//	@Param			min_churn_score	query		number	false	"Minimum churn risk score (0.0-1.0)"	default(0.5)
//	@Param			viewId			query		string	false	"View UUID to filter to companies matching the saved view"
//	@Success		200				{object}	DigestResponse
//	@Failure		400				{object}	docs.ErrorResponse	"Invalid viewId format or view configuration"
//	@Router			/digest [get]
func (s *Server) handleGetDigest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	window := parseDigestInterval(r.URL.Query().Get("interval"))
	windowStart := time.Now().Add(-window)

	minChurnScore := float32(0.5)
	if ms := r.URL.Query().Get("min_churn_score"); ms != "" {
		if parsed, err := strconv.ParseFloat(ms, 32); err == nil {
			v := float32(parsed)
			if v < 0 {
				v = 0
			}
			if v > 1 {
				v = 1
			}
			minChurnScore = v
		}
	}

	// Optional viewId cohort filter.
	companyFilter := map[string]struct{}{}
	filterApplied := false
	if viewIDStr := r.URL.Query().Get("viewId"); viewIDStr != "" {
		viewID, err := parseUUID(viewIDStr)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "invalid viewId format")
			return
		}
		view, err := s.dashboardQueries.GetView(ctx, viewID)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "view not found")
			return
		}
		companyIDs, applied, err := s.resolveViewToCompanyIDs(ctx, view.Config)
		if err != nil {
			s.logger.Error("failed to resolve digest view filter", "error", err)
			s.errorResponse(w, http.StatusBadRequest, "invalid view configuration")
			return
		}
		filterApplied = applied
		for _, id := range companyIDs {
			companyFilter[uuidToString(id)] = struct{}{}
		}
	}

	windowStartTS := pgtype.Timestamptz{Time: windowStart, Valid: true}

	var (
		mu       sync.Mutex
		signals  = []DigestSignal{}
		acks     = map[string]ackInfo{}
		warnings = []string{}
	)

	addSignals := func(s ...DigestSignal) {
		mu.Lock()
		defer mu.Unlock()
		signals = append(signals, s...)
	}
	addWarning := func(msg string) {
		mu.Lock()
		defer mu.Unlock()
		warnings = append(warnings, msg)
	}

	var wg sync.WaitGroup
	wg.Add(4)

	// spawn runs a digest source in its own goroutine, calling wg.Done on exit
	// and recovering any panic. net/http's per-request recover does NOT cover
	// goroutines we spawn ourselves, so an unrecovered panic here would crash
	// the whole api process; instead we log it and degrade to a warning, the
	// same as a query error would. (mirrors zendesk_webhook_handler.go)
	spawn := func(source string, body func()) {
		go func() {
			defer wg.Done()
			defer func() {
				if rec := recover(); rec != nil {
					s.logger.Error("digest_source_panic", "source", source, "panic", rec)
					addWarning(source + " signals are temporarily unavailable")
				}
			}()
			body()
		}()
	}

	// 1. Churn interactions.
	spawn("Churn", func() {
		// Unlike the other sources, this query takes a RELATIVE interval
		// (window as a duration) rather than the absolute windowStartTS
		// timestamp; both are derived from the same window.
		interval := pgtype.Interval{
			Microseconds: int64(window / time.Microsecond),
			Valid:        true,
		}
		rows, err := s.queries.GetPortfolioChurnRiskInteractions(ctx, db.GetPortfolioChurnRiskInteractionsParams{
			MinScore:     pgtype.Float4{Float32: minChurnScore, Valid: true},
			TimeInterval: interval,
			SourceTypes:  nil,
			ResultLimit:  digestQueryLimit,
		})
		if err != nil {
			s.logger.Error("digest: failed to get churn interactions", "error", err)
			addWarning("Churn signals are temporarily unavailable")
			return
		}
		out := make([]DigestSignal, 0, len(rows))
		for _, row := range rows {
			score := row.ChurnRiskScore
			label := ""
			if row.ChurnRiskLabel.Valid {
				label = row.ChurnRiskLabel.String
			}
			companyName := ""
			if row.CompanyName.Valid {
				companyName = row.CompanyName.String
			}
			out = append(out, DigestSignal{
				Type:        SignalTypeChurn,
				ID:          uuidToString(row.InteractionID),
				OccurredAt:  row.OccurredAt.Time,
				Title:       churnSignalTitle(row.ChurnSignals),
				Evidence:    row.ChurnEvidenceQuote,
				Severity:    churnSeverity(label, score),
				Score:       &score,
				CompanyID:   uuidToString(row.CompanyID),
				CompanyName: companyName,
				updatedAt:   row.OccurredAt.Time,
			})
		}
		addSignals(out...)
	})

	// 2. Escalations.
	spawn("Escalation", func() {
		rows, err := s.queries.ListDigestEscalations(ctx, db.ListDigestEscalationsParams{
			WindowStart: windowStartTS,
			Lim:         digestQueryLimit,
		})
		if err != nil {
			s.logger.Error("digest: failed to get escalations", "error", err)
			addWarning("Escalation signals are temporarily unavailable")
			return
		}
		out := make([]DigestSignal, 0, len(rows))
		for _, row := range rows {
			out = append(out, DigestSignal{
				Type:        SignalTypeEscalation,
				ID:          row.ID,
				OccurredAt:  row.EscalatedAt.Time,
				Title:       "Escalation: " + row.SignalType,
				Evidence:    row.Tier2Summary.String,
				Severity:    escalationSeverity(row.SignalType),
				CompanyID:   uuidToString(row.AccountID),
				CompanyName: row.AccountName,
				updatedAt:   row.EscalatedAt.Time,
			})
		}
		addSignals(out...)
	})

	// 3. Critical support tickets.
	spawn("Support ticket", func() {
		rows, err := s.queries.ListDigestCriticalTickets(ctx, db.ListDigestCriticalTicketsParams{
			WindowStart: windowStartTS,
			Lim:         digestQueryLimit,
		})
		if err != nil {
			s.logger.Error("digest: failed to get critical tickets", "error", err)
			addWarning("Support ticket signals are temporarily unavailable")
			return
		}
		out := make([]DigestSignal, 0, len(rows))
		for _, row := range rows {
			out = append(out, DigestSignal{
				Type:        SignalTypeTicket,
				ID:          row.TicketID,
				OccurredAt:  row.ZendeskCreatedAt.Time,
				Title:       row.Subject.String,
				Evidence:    row.Priority.String + " priority, " + row.Status,
				Severity:    ticketSeverity(row.Priority.String),
				Link:        row.Url.String,
				CompanyID:   uuidToString(row.CompanyID),
				CompanyName: row.CompanyName.String,
				updatedAt:   row.ZendeskUpdatedAt.Time,
			})
		}
		addSignals(out...)
	})

	// 4. Acknowledgments.
	spawn("Acknowledgment", func() {
		rows, err := s.queries.ListSignalAcknowledgments(ctx)
		if err != nil {
			s.logger.Error("digest: failed to get signal acknowledgments", "error", err)
			addWarning("Acknowledgment state is temporarily unavailable")
			return
		}
		mu.Lock()
		defer mu.Unlock()
		for _, row := range rows {
			acks[ackKey(row.SignalType, row.SignalID)] = ackInfo{
				UserName:    row.UserName,
				AckedAt:     row.AckedAt.Time,
				Disposition: row.Disposition,
			}
		}
	})

	wg.Wait()

	// Drop signals with no company (e.g. escalations/tickets with a null
	// account); a card with no company is useless and would break grouping.
	filtered := make([]DigestSignal, 0, len(signals))
	for _, sig := range signals {
		if sig.CompanyID == "" {
			continue
		}
		if filterApplied {
			if _, ok := companyFilter[sig.CompanyID]; !ok {
				continue
			}
		}
		filtered = append(filtered, sig)
	}

	unacked, acked := partitionSignals(filtered, acks)
	resp := DigestResponse{
		Accounts:     groupByAccount(unacked),
		Acknowledged: acked,
		Warnings:     warnings,
	}
	s.jsonResponse(w, http.StatusOK, resp)
}

func validSignalType(t string) bool {
	switch t {
	case SignalTypeChurn, SignalTypeEscalation, SignalTypeTicket:
		return true
	}
	return false
}

type ackRequest struct {
	SignalType string `json:"signalType"`
	SignalID   string `json:"signalId"`
}

func (s *Server) decodeAckRequest(w http.ResponseWriter, r *http.Request) (ackRequest, bool) {
	var req ackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return req, false
	}
	if !validSignalType(req.SignalType) || req.SignalID == "" {
		s.errorResponse(w, http.StatusBadRequest, "signalType must be churn_interaction|escalation|support_ticket and signalId is required")
		return req, false
	}
	return req, true
}

// resolveDigestUserID resolves the authenticated user to a users.id row. On
// failure it writes the appropriate error response and returns ok=false, so
// callers can simply `return` without further handling.
func (s *Server) resolveDigestUserID(ctx context.Context, w http.ResponseWriter) (pgtype.UUID, bool) {
	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "authentication required")
		return pgtype.UUID{}, false
	}
	userID, err := s.queries.GetUserIDByEmail(ctx, user.Email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.logger.Warn("digest: no user row for authenticated email", "email", user.Email)
			s.errorResponse(w, http.StatusUnauthorized, "authentication required")
			return pgtype.UUID{}, false
		}
		s.logger.Error("digest: user lookup failed", "error", err, "email", user.Email)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to resolve user")
		return pgtype.UUID{}, false
	}
	return userID, true
}

func (s *Server) handleAckSignal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	req, ok := s.decodeAckRequest(w, r)
	if !ok {
		return
	}

	userID, ok := s.resolveDigestUserID(ctx, w)
	if !ok {
		return
	}

	// Upsert (see AcknowledgeSignal): re-acking advances acked_at so a ticket
	// that re-surfaced on new activity can actually be dismissed again. Races
	// and double-clicks stay idempotent; the latest acker wins attribution.
	if _, err := s.queries.AcknowledgeSignal(ctx, db.AcknowledgeSignalParams{
		SignalType: req.SignalType,
		SignalID:   req.SignalID,
		UserID:     userID,
	}); err != nil {
		s.logger.Error("digest ack failed", "error", err, "signalType", req.SignalType, "signalID", req.SignalID)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to acknowledge signal")
		return
	}
	s.jsonResponse(w, http.StatusOK, map[string]bool{"success": true})
}

// handleDismissSignal records a "not applicable" / false-positive disposition.
// The action is the same gesture in the UI for every signal, but the backing
// store differs by type: churn writes a churn false-positive, escalation stamps
// a false_positive verdict (feeding Hermes calibration), and a support ticket
// gets a permanent not_applicable acknowledgment so it stays hidden even after
// fresh activity. All three are already excluded from the digest GET.
func (s *Server) handleDismissSignal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	req, ok := s.decodeAckRequest(w, r)
	if !ok {
		return
	}

	switch req.SignalType {
	case SignalTypeChurn:
		interactionID, err := parseUUID(req.SignalID)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "signalId must be a valid interaction UUID")
			return
		}
		if err := s.queries.SetInteractionChurnFalsePositive(ctx, db.SetInteractionChurnFalsePositiveParams{
			InteractionID:   interactionID,
			IsFalsePositive: true,
		}); err != nil {
			s.logger.Error("digest dismiss: churn false positive failed", "error", err, "signalID", req.SignalID)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to dismiss signal")
			return
		}
	case SignalTypeEscalation:
		if _, err := s.queries.SetHermesEscalationVerdict(ctx, db.SetHermesEscalationVerdictParams{
			ID:             req.SignalID,
			Verdict:        pgtype.Text{String: "false_positive", Valid: true},
			VerdictComment: pgtype.Text{String: "dismissed from digest", Valid: true},
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				s.errorResponse(w, http.StatusNotFound, "escalation not found")
				return
			}
			s.logger.Error("digest dismiss: escalation verdict failed", "error", err, "signalID", req.SignalID)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to dismiss signal")
			return
		}
	case SignalTypeTicket:
		userID, ok := s.resolveDigestUserID(ctx, w)
		if !ok {
			return
		}
		if err := s.queries.DismissSignal(ctx, db.DismissSignalParams{
			SignalType: req.SignalType,
			SignalID:   req.SignalID,
			UserID:     userID,
		}); err != nil {
			s.logger.Error("digest dismiss: ticket dismiss failed", "error", err, "signalID", req.SignalID)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to dismiss signal")
			return
		}
	default:
		// decodeAckRequest already validated the type; this is defensive.
		s.errorResponse(w, http.StatusBadRequest, "unsupported signalType")
		return
	}

	s.jsonResponse(w, http.StatusOK, map[string]bool{"success": true})
}

func (s *Server) handleUnackSignal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	req, ok := s.decodeAckRequest(w, r)
	if !ok {
		return
	}
	if err := s.queries.UnacknowledgeSignal(ctx, db.UnacknowledgeSignalParams{
		SignalType: req.SignalType,
		SignalID:   req.SignalID,
	}); err != nil {
		s.logger.Error("digest unack failed", "error", err, "signalType", req.SignalType, "signalID", req.SignalID)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to un-acknowledge signal")
		return
	}
	s.jsonResponse(w, http.StatusOK, map[string]bool{"success": true})
}
