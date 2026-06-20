package tools

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// RecordEscalationQuerier defines the database interface for recording
// Hermes-agent escalations and resolving account names to UUIDs.
type RecordEscalationQuerier interface {
	RecordHermesEscalation(ctx context.Context, arg db.RecordHermesEscalationParams) (db.HermesEscalation, error)
	ResolveCompanyNameToID(ctx context.Context, name string) (pgtype.UUID, error)
	FindRecentDuplicateEscalation(ctx context.Context, arg db.FindRecentDuplicateEscalationParams) (db.HermesEscalation, error)
}

// RecordEscalationInput is the user-facing input for the record_escalation
// tool. Fields mirror the hermes_escalations table.
type RecordEscalationInput struct {
	ID            string         `json:"id"`
	BriefingType  string         `json:"briefing_type"`
	BriefingDate  string         `json:"briefing_date,omitempty"`
	SignalType    string         `json:"signal_type"`
	SignalPayload map[string]any `json:"signal_payload,omitempty"`
	AccountName   string         `json:"account_name"`
	OwningCSM     *string        `json:"owning_csm,omitempty"`
	Tier1Model    string         `json:"tier1_model"`
	Tier2Model    *string        `json:"tier2_model,omitempty"`
	Tier2Summary  *string        `json:"tier2_summary,omitempty"`
	// DedupWithinSeconds, if > 0, suppresses the insert when an existing row
	// with the same (account_id, signal_type) was escalated within this many
	// seconds and has no verdict yet, OR has verdict='false_positive' within
	// the last 14 days regardless of the seconds window. Returns the prior
	// row with a Duplicate=true flag instead of inserting.
	DedupWithinSeconds *int `json:"dedup_within_seconds,omitempty"`
}

// EscalationOutput is the JSON-tagged representation of a hermes_escalations
// row returned by every escalation tool.
type EscalationOutput struct {
	ID             string         `json:"id"`
	BriefingType   string         `json:"briefingType"`
	BriefingDate   string         `json:"briefingDate"`
	SignalType     string         `json:"signalType"`
	SignalPayload  map[string]any `json:"signalPayload"`
	AccountID      string         `json:"accountId,omitempty"`
	AccountName    string         `json:"accountName"`
	OwningCSM      string         `json:"owningCsm,omitempty"`
	Tier1Model     string         `json:"tier1Model"`
	Tier2Model     string         `json:"tier2Model,omitempty"`
	Tier2Summary   string         `json:"tier2Summary,omitempty"`
	EscalatedAt    string         `json:"escalatedAt"`
	Verdict        string         `json:"verdict,omitempty"`
	VerdictComment string         `json:"verdictComment,omitempty"`
	VerdictAt      string         `json:"verdictAt,omitempty"`
	Duplicate      bool           `json:"duplicate,omitempty"` // true when dedup hit a prior row; the returned id is the prior id, not a new insert
}

// Length caps for free-text fields. Mirrors the caps in activity_log_create.
const (
	escalationIDMaxLen           = 64
	escalationBriefingTypeMaxLen = 64
	escalationSignalTypeMaxLen   = 64
	escalationAccountNameMaxLen  = 512
	escalationOwningCSMMaxLen    = 256
	escalationModelNameMaxLen    = 128
	escalationTier2SummaryMaxLen = 8192
	escalationCommentMaxLen      = 4096
)

var (
	validEscalationBriefingTypes = map[string]struct{}{
		"daily-ticket-triage":  {},
		"weekly-cadence-brief": {},
	}
	validEscalationSignalTypes = map[string]struct{}{
		"churn_risk":         {},
		"negative_sentiment": {},
		"dormant":            {},
		"renewal_at_risk":    {},
	}
	validEscalationVerdicts = map[string]struct{}{
		"valid":          {},
		"false_positive": {},
		"useful":         {},
		"mistimed":       {},
	}
)

// RecordEscalationHandler handles the record_escalation MCP tool.
type RecordEscalationHandler struct {
	queries RecordEscalationQuerier
	logger  *slog.Logger
	now     func() time.Time
}

// NewRecordEscalationHandler constructs the handler with an injected logger.
func NewRecordEscalationHandler(queries RecordEscalationQuerier, logger *slog.Logger) *RecordEscalationHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &RecordEscalationHandler{
		queries: queries,
		logger:  logger,
		now:     time.Now,
	}
}

// Execute validates the input and inserts a hermes_escalations row.
func (h *RecordEscalationHandler) Execute(ctx context.Context, input *RecordEscalationInput) (*ToolResult, error) {
	if input == nil {
		return NewToolError("input is required"), nil
	}

	id := strings.TrimSpace(input.ID)
	if id == "" {
		return NewToolError("id is required"), nil
	}
	if len(id) > escalationIDMaxLen {
		return NewToolError("id is too long"), nil
	}

	briefingType := strings.TrimSpace(input.BriefingType)
	if briefingType == "" {
		return NewToolError("briefing_type is required"), nil
	}
	if _, ok := validEscalationBriefingTypes[briefingType]; !ok {
		return NewToolError("invalid briefing_type"), nil
	}
	if len(briefingType) > escalationBriefingTypeMaxLen {
		return NewToolError("briefing_type is too long"), nil
	}

	signalType := strings.TrimSpace(input.SignalType)
	if signalType == "" {
		return NewToolError("signal_type is required"), nil
	}
	if _, ok := validEscalationSignalTypes[signalType]; !ok {
		return NewToolError("invalid signal_type"), nil
	}
	if len(signalType) > escalationSignalTypeMaxLen {
		return NewToolError("signal_type is too long"), nil
	}

	accountName := strings.TrimSpace(input.AccountName)
	if accountName == "" {
		return NewToolError("account_name is required"), nil
	}
	if len(accountName) > escalationAccountNameMaxLen {
		return NewToolError("account_name is too long"), nil
	}

	tier1Model := strings.TrimSpace(input.Tier1Model)
	if tier1Model == "" {
		return NewToolError("tier1_model is required"), nil
	}
	if len(tier1Model) > escalationModelNameMaxLen {
		return NewToolError("tier1_model is too long"), nil
	}

	briefingDate := pgtype.Date{Time: h.now(), Valid: true}
	if strings.TrimSpace(input.BriefingDate) != "" {
		parsed, err := time.Parse("2006-01-02", strings.TrimSpace(input.BriefingDate))
		if err != nil {
			return NewToolError("invalid briefing_date (expected YYYY-MM-DD)"), nil
		}
		briefingDate = pgtype.Date{Time: parsed, Valid: true}
	}

	signalPayload := input.SignalPayload
	if signalPayload == nil {
		signalPayload = map[string]any{}
	}
	signalPayloadJSON, err := json.Marshal(signalPayload)
	if err != nil {
		return NewToolError("invalid signal_payload"), nil
	}

	owningCSM := pgtype.Text{}
	if input.OwningCSM != nil {
		trimmed := strings.TrimSpace(*input.OwningCSM)
		if trimmed != "" {
			if len(trimmed) > escalationOwningCSMMaxLen {
				return NewToolError("owning_csm is too long"), nil
			}
			owningCSM = pgtype.Text{String: trimmed, Valid: true}
		}
	}

	tier2Model := pgtype.Text{}
	if input.Tier2Model != nil {
		trimmed := strings.TrimSpace(*input.Tier2Model)
		if trimmed != "" {
			if len(trimmed) > escalationModelNameMaxLen {
				return NewToolError("tier2_model is too long"), nil
			}
			tier2Model = pgtype.Text{String: trimmed, Valid: true}
		}
	}

	tier2Summary := pgtype.Text{}
	if input.Tier2Summary != nil {
		trimmed := strings.TrimSpace(*input.Tier2Summary)
		if trimmed != "" {
			if len(trimmed) > escalationTier2SummaryMaxLen {
				trimmed = trimmed[:escalationTier2SummaryMaxLen]
			}
			tier2Summary = pgtype.Text{String: trimmed, Valid: true}
		}
	}

	// Resolve account_name to a companies.id; on miss, log and leave NULL so
	// Hermes can still record escalations when the name is slightly off.
	accountID := pgtype.UUID{}
	resolveCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	resolved, resolveErr := h.queries.ResolveCompanyNameToID(resolveCtx, accountName)
	cancel()
	if resolveErr != nil {
		h.logger.Warn("hermes escalation: could not resolve account name; storing NULL account_id",
			"account_name", accountName,
			"error", resolveErr)
	} else {
		accountID = resolved
	}

	// Server-side dedup: when the caller opts in via dedup_within_seconds and
	// account_name resolved to a real account_id, suppress the insert if the
	// same (account_id, signal_type) was already escalated and is still
	// pending verdict within the window, or was marked false_positive in the
	// last 14 days. A NULL account_id (resolution miss) never participates in
	// dedup — that case falls through to a straight INSERT as before.
	if input.DedupWithinSeconds != nil && *input.DedupWithinSeconds > 0 && accountID.Valid {
		dedupParams := db.FindRecentDuplicateEscalationParams{
			AccountID:          accountID,
			SignalType:         signalType,
			DedupWithinSeconds: int32(*input.DedupWithinSeconds),
		}
		prior, dedupErr := h.queries.FindRecentDuplicateEscalation(ctx, dedupParams)
		switch {
		case dedupErr == nil:
			h.logger.Info("hermes escalation: suppressed duplicate insert",
				"suppressed_id", id,
				"matched_id", prior.ID,
				"account_name", accountName,
				"signal_type", signalType,
				"dedup_within_seconds", *input.DedupWithinSeconds)
			out := escalationRowToOutput(prior, h.logger)
			out.Duplicate = true
			return NewToolResult(out), nil
		case errors.Is(dedupErr, pgx.ErrNoRows):
			// fall through to INSERT
		default:
			h.logger.Warn("hermes escalation: dedup probe failed; proceeding with insert",
				"id", id,
				"account_name", accountName,
				"signal_type", signalType,
				"error", dedupErr)
		}
	}

	params := db.RecordHermesEscalationParams{
		ID:            id,
		BriefingType:  briefingType,
		BriefingDate:  briefingDate,
		SignalType:    signalType,
		SignalPayload: signalPayloadJSON,
		AccountID:     accountID,
		AccountName:   accountName,
		OwningCsm:     owningCSM,
		Tier1Model:    tier1Model,
		Tier2Model:    tier2Model,
		Tier2Summary:  tier2Summary,
	}

	row, err := h.queries.RecordHermesEscalation(ctx, params)
	if err != nil {
		h.logger.Error("failed to record hermes escalation", "id", id, "error", err)
		return NewToolError("Failed to record escalation"), nil
	}

	return NewToolResult(escalationRowToOutput(row, h.logger)), nil
}

// escalationRowToOutput converts a db.HermesEscalation row into the
// camelCase EscalationOutput surfaced to the LLM.
func escalationRowToOutput(row db.HermesEscalation, logger *slog.Logger) *EscalationOutput {
	out := &EscalationOutput{
		ID:            row.ID,
		BriefingType:  row.BriefingType,
		SignalType:    row.SignalType,
		AccountName:   row.AccountName,
		Tier1Model:    row.Tier1Model,
		SignalPayload: map[string]any{},
	}
	if row.BriefingDate.Valid {
		out.BriefingDate = row.BriefingDate.Time.Format("2006-01-02")
	}
	if row.AccountID.Valid {
		out.AccountID = uuidToString(row.AccountID)
	}
	if row.OwningCsm.Valid {
		out.OwningCSM = row.OwningCsm.String
	}
	if row.Tier2Model.Valid {
		out.Tier2Model = row.Tier2Model.String
	}
	if row.Tier2Summary.Valid {
		out.Tier2Summary = row.Tier2Summary.String
	}
	if row.EscalatedAt.Valid {
		out.EscalatedAt = row.EscalatedAt.Time.Format(time.RFC3339)
	}
	if row.Verdict.Valid {
		out.Verdict = row.Verdict.String
	}
	if row.VerdictComment.Valid {
		out.VerdictComment = row.VerdictComment.String
	}
	if row.VerdictAt.Valid {
		out.VerdictAt = row.VerdictAt.Time.Format(time.RFC3339)
	}
	if len(row.SignalPayload) > 0 && string(row.SignalPayload) != "null" {
		var payload map[string]any
		if err := json.Unmarshal(row.SignalPayload, &payload); err != nil {
			if logger != nil {
				logger.Warn("failed to decode hermes escalation signal_payload", "id", row.ID, "error", err)
			}
		} else if payload != nil {
			out.SignalPayload = payload
		}
	}
	return out
}
