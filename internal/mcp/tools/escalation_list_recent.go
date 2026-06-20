package tools

import (
	"context"
	"log/slog"

	"github.com/solo-io/customer360/internal/db"
)

// ListRecentEscalationsQuerier defines the database interface for paging
// recent Hermes escalations.
type ListRecentEscalationsQuerier interface {
	ListRecentHermesEscalations(ctx context.Context, arg db.ListRecentHermesEscalationsParams) ([]db.HermesEscalation, error)
}

// ListRecentEscalationsInput is the input for the list_recent_escalations
// tool. All fields are optional; defaults are applied server-side.
type ListRecentEscalationsInput struct {
	Days            *int `json:"days,omitempty"`
	WithVerdictOnly bool `json:"with_verdict_only,omitempty"`
	Limit           *int `json:"limit,omitempty"`
}

// ListRecentEscalationsOutput is the response surface for the tool.
type ListRecentEscalationsOutput struct {
	Escalations []*EscalationOutput `json:"escalations"`
	TotalCount  int                 `json:"totalCount"`
}

const (
	escalationListDefaultDays  = 60
	escalationListMaxDays      = 365
	escalationListDefaultLimit = 50
	escalationListMaxLimit     = 200
)

// ListRecentEscalationsHandler handles the list_recent_escalations MCP tool.
type ListRecentEscalationsHandler struct {
	queries ListRecentEscalationsQuerier
	logger  *slog.Logger
}

// NewListRecentEscalationsHandler constructs the handler with an injected
// logger.
func NewListRecentEscalationsHandler(queries ListRecentEscalationsQuerier, logger *slog.Logger) *ListRecentEscalationsHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &ListRecentEscalationsHandler{
		queries: queries,
		logger:  logger,
	}
}

// Execute applies defaults / clamps and returns rows ordered newest-first.
func (h *ListRecentEscalationsHandler) Execute(ctx context.Context, input *ListRecentEscalationsInput) (*ToolResult, error) {
	if input == nil {
		input = &ListRecentEscalationsInput{}
	}

	days := escalationListDefaultDays
	if input.Days != nil {
		days = *input.Days
	}
	if days < 1 {
		days = 1
	}
	if days > escalationListMaxDays {
		days = escalationListMaxDays
	}

	limit := escalationListDefaultLimit
	if input.Limit != nil {
		limit = *input.Limit
	}
	if limit < 1 {
		limit = 1
	}
	if limit > escalationListMaxLimit {
		limit = escalationListMaxLimit
	}

	rows, err := h.queries.ListRecentHermesEscalations(ctx, db.ListRecentHermesEscalationsParams{
		Days:            int32(days),
		WithVerdictOnly: input.WithVerdictOnly,
		Lim:             int32(limit),
	})
	if err != nil {
		h.logger.Error("failed to list recent hermes escalations", "error", err)
		return NewToolError("Failed to list recent escalations"), nil
	}

	out := &ListRecentEscalationsOutput{
		Escalations: make([]*EscalationOutput, 0, len(rows)),
	}
	for _, row := range rows {
		out.Escalations = append(out.Escalations, escalationRowToOutput(row, h.logger))
	}
	out.TotalCount = len(out.Escalations)

	return NewToolResult(out), nil
}
