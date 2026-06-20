package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// AcctIssuesQuerier defines the database interface for get_open_issues
type AcctIssuesQuerier interface {
	GetOpenIssuesByCompany(ctx context.Context, arg db.GetOpenIssuesByCompanyParams) ([]db.GetOpenIssuesByCompanyRow, error)
}

// AcctIssuesInput is the input for the get_open_issues tool
type AcctIssuesInput struct {
	CompanyID     string `json:"company_id"`
	Limit         int    `json:"limit,omitempty"`
	IncludeClosed bool   `json:"include_closed,omitempty"`
}

// AcctIssueItem represents a single issue in the output
type AcctIssueItem struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Status       string `json:"status"`
	SourceSystem string `json:"sourceSystem"`
	Priority     string `json:"priority,omitempty"`
	ReporterName string `json:"reporterName,omitempty"`
	AssigneeName string `json:"assigneeName,omitempty"`
	CreatedAt    string `json:"createdAt,omitempty"`
}

// AcctIssuesOutput is the output for the get_open_issues tool
type AcctIssuesOutput struct {
	Issues     []AcctIssueItem `json:"issues"`
	TotalCount int             `json:"totalCount"`
}

// AcctIssuesHandler handles the get_open_issues MCP tool
type AcctIssuesHandler struct {
	queries AcctIssuesQuerier
	logger  *slog.Logger
}

// NewAcctIssuesHandler creates a new handler for get_open_issues
func NewAcctIssuesHandler(queries AcctIssuesQuerier, logger *slog.Logger) *AcctIssuesHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AcctIssuesHandler{queries: queries, logger: logger}
}

// Execute runs the get_open_issues tool
func (h *AcctIssuesHandler) Execute(ctx context.Context, input *AcctIssuesInput) (*ToolResult, error) {
	if input == nil || input.CompanyID == "" {
		return NewToolError("company_id is required"), nil
	}

	var companyID pgtype.UUID
	if err := companyID.Scan(input.CompanyID); err != nil {
		return NewToolError(fmt.Sprintf("invalid company_id: %v", err)), nil
	}

	// Apply defaults
	limit := input.Limit
	if limit <= 0 {
		limit = 20
	}

	start := time.Now()
	h.logger.Info("executing get_open_issues", "company_id", input.CompanyID, "limit", limit)

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	issues, err := h.queries.GetOpenIssuesByCompany(queryCtx, db.GetOpenIssuesByCompanyParams{
		CompanyID: companyID,
		Limit:     int32(limit),
		Column3:   input.IncludeClosed,
	})
	if err != nil {
		h.logger.Error("failed to get open issues", "error", err, "duration", time.Since(start))
		return NewToolError(fmt.Sprintf("Failed to retrieve issues: %v", err)), nil
	}

	if len(issues) == 0 {
		return NewToolResult(&AcctIssuesOutput{
			Issues:     []AcctIssueItem{},
			TotalCount: 0,
		}), nil
	}

	items := make([]AcctIssueItem, 0, len(issues))
	for _, issue := range issues {
		item := AcctIssueItem{
			ID:           issue.ID,
			Title:        pgTextToString(issue.Title),
			Status:       issue.Status,
			SourceSystem: issue.SourceSystem,
		}
		if issue.Priority.Valid {
			item.Priority = issue.Priority.String
		}
		if issue.ReporterName.Valid {
			item.ReporterName = issue.ReporterName.String
		}
		if issue.AssigneeName.Valid {
			item.AssigneeName = issue.AssigneeName.String
		}
		if issue.CreatedAt.Valid {
			item.CreatedAt = issue.CreatedAt.Time.Format("2006-01-02")
		}
		items = append(items, item)
	}

	output := &AcctIssuesOutput{
		Issues:     items,
		TotalCount: len(items),
	}

	h.logger.Info("get_open_issues completed",
		"company_id", input.CompanyID,
		"count", output.TotalCount,
		"duration", time.Since(start))

	return NewToolResult(output), nil
}
