package tools

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// SetEscalationVerdictQuerier defines the database interface for stamping a
// verdict onto a Hermes escalation row.
type SetEscalationVerdictQuerier interface {
	SetHermesEscalationVerdict(ctx context.Context, arg db.SetHermesEscalationVerdictParams) (db.HermesEscalation, error)
}

// SetEscalationVerdictInput is the input for the set_escalation_verdict tool.
type SetEscalationVerdictInput struct {
	ID      string  `json:"id"`
	Verdict string  `json:"verdict"`
	Comment *string `json:"comment,omitempty"`
}

// SetEscalationVerdictHandler handles the set_escalation_verdict MCP tool.
type SetEscalationVerdictHandler struct {
	queries SetEscalationVerdictQuerier
	logger  *slog.Logger
	now     func() time.Time
}

// NewSetEscalationVerdictHandler constructs the handler with an injected logger.
func NewSetEscalationVerdictHandler(queries SetEscalationVerdictQuerier, logger *slog.Logger) *SetEscalationVerdictHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &SetEscalationVerdictHandler{
		queries: queries,
		logger:  logger,
		now:     time.Now,
	}
}

// Execute validates inputs, runs the update, and surfaces a not-found error
// when no row matches the id.
func (h *SetEscalationVerdictHandler) Execute(ctx context.Context, input *SetEscalationVerdictInput) (*ToolResult, error) {
	if input == nil {
		return NewToolError("input is required"), nil
	}

	id := strings.TrimSpace(input.ID)
	if id == "" {
		return NewToolError("id is required"), nil
	}

	verdict := strings.TrimSpace(input.Verdict)
	if verdict == "" {
		return NewToolError("verdict is required"), nil
	}
	if _, ok := validEscalationVerdicts[verdict]; !ok {
		return NewToolError("invalid verdict"), nil
	}

	comment := pgtype.Text{}
	if input.Comment != nil {
		trimmed := strings.TrimSpace(*input.Comment)
		if trimmed != "" {
			if len(trimmed) > escalationCommentMaxLen {
				trimmed = trimmed[:escalationCommentMaxLen]
			}
			comment = pgtype.Text{String: trimmed, Valid: true}
		}
	}

	row, err := h.queries.SetHermesEscalationVerdict(ctx, db.SetHermesEscalationVerdictParams{
		Verdict:        pgtype.Text{String: verdict, Valid: true},
		VerdictComment: comment,
		ID:             id,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return NewToolError(fmt.Sprintf("escalation not found: %s", id)), nil
		}
		h.logger.Error("failed to set hermes escalation verdict", "id", id, "error", err)
		return NewToolError("Failed to set escalation verdict"), nil
	}

	return NewToolResult(escalationRowToOutput(row, h.logger)), nil
}
