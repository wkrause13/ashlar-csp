package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// AcctTasksQuerier defines the database interface for get_tasks
type AcctTasksQuerier interface {
	ListTasksByCompanyWithDetails(ctx context.Context, arg db.ListTasksByCompanyWithDetailsParams) ([]db.ListTasksByCompanyWithDetailsRow, error)
}

// AcctTasksInput is the input for the get_tasks tool
type AcctTasksInput struct {
	CompanyID        string `json:"company_id"`
	IncludeCompleted bool   `json:"include_completed,omitempty"`
	Limit            int    `json:"limit,omitempty"`
}

// AcctTaskItem represents a single task in the output
type AcctTaskItem struct {
	ID          string `json:"id"`
	Title       string `json:"title,omitempty"`
	Status      string `json:"status,omitempty"`
	Priority    string `json:"priority,omitempty"`
	DueDate     string `json:"dueDate,omitempty"`
	Description string `json:"description,omitempty"`
}

// AcctTasksOutput is the output for the get_tasks tool
type AcctTasksOutput struct {
	Tasks      []AcctTaskItem `json:"tasks"`
	TotalCount int            `json:"totalCount"`
}

// AcctTasksHandler handles the get_tasks MCP tool
type AcctTasksHandler struct {
	queries AcctTasksQuerier
	logger  *slog.Logger
}

// NewAcctTasksHandler creates a new handler for get_tasks
func NewAcctTasksHandler(queries AcctTasksQuerier, logger *slog.Logger) *AcctTasksHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AcctTasksHandler{queries: queries, logger: logger}
}

// Execute runs the get_tasks tool
func (h *AcctTasksHandler) Execute(ctx context.Context, input *AcctTasksInput) (*ToolResult, error) {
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
	h.logger.Info("executing get_tasks", "company_id", input.CompanyID, "limit", limit, "include_completed", input.IncludeCompleted)

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	tasks, err := h.queries.ListTasksByCompanyWithDetails(queryCtx, db.ListTasksByCompanyWithDetailsParams{
		CompanyID: companyID,
		Limit:     int32(limit),
		Offset:    0,
	})
	if err != nil {
		h.logger.Error("failed to get tasks", "error", err, "duration", time.Since(start))
		return NewToolError(fmt.Sprintf("Failed to retrieve tasks: %v", err)), nil
	}

	// Filter out completed tasks if not requested
	var filtered []db.ListTasksByCompanyWithDetailsRow
	for _, task := range tasks {
		if !input.IncludeCompleted && task.Status.Valid && task.Status.String == "completed" {
			continue
		}
		filtered = append(filtered, task)
	}

	if len(filtered) == 0 {
		return NewToolResult(&AcctTasksOutput{
			Tasks:      []AcctTaskItem{},
			TotalCount: 0,
		}), nil
	}

	items := make([]AcctTaskItem, 0, len(filtered))
	for _, task := range filtered {
		item := AcctTaskItem{
			ID: formatUUID(task.ID),
		}
		if task.Action.Valid {
			item.Title = task.Action.String
		}
		if task.Status.Valid {
			item.Status = task.Status.String
		}
		if task.Priority.Valid {
			item.Priority = task.Priority.String
		}
		if task.DueDate.Valid {
			item.DueDate = task.DueDate.Time.Format("2006-01-02")
		}
		if task.Description.Valid {
			item.Description = truncateStr(task.Description.String, 200)
		}
		items = append(items, item)
	}

	output := &AcctTasksOutput{
		Tasks:      items,
		TotalCount: len(items),
	}

	h.logger.Info("get_tasks completed",
		"company_id", input.CompanyID,
		"count", output.TotalCount,
		"duration", time.Since(start))

	return NewToolResult(output), nil
}
