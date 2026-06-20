package tools

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// CreateTaskQuerier is the DB surface used by create_task.
type CreateTaskQuerier interface {
	CreateTaskWithAssignee(ctx context.Context, arg db.CreateTaskWithAssigneeParams) (db.Task, error)
}

// CreateTaskInput is the input for the create_task tool.
type CreateTaskInput struct {
	CompanyID        string  `json:"company_id"`
	Action           string  `json:"action"`
	Description      *string `json:"description,omitempty"`
	Status           *string `json:"status,omitempty"`
	Priority         *string `json:"priority,omitempty"`
	DueDate          *string `json:"due_date,omitempty"`
	GoalID           *string `json:"goal_id,omitempty"`
	AssigneeID       *string `json:"assignee_id,omitempty"`
	ExternalAssignee *string `json:"external_assignee,omitempty"`
}

// TaskSummary is the shared output shape for task CRUD tools.
type TaskSummary struct {
	ID               string  `json:"id"`
	CompanyID        string  `json:"company_id,omitempty"`
	Action           string  `json:"action,omitempty"`
	Description      *string `json:"description,omitempty"`
	Status           string  `json:"status,omitempty"`
	Priority         string  `json:"priority,omitempty"`
	DueDate          string  `json:"due_date,omitempty"`
	GoalID           string  `json:"goal_id,omitempty"`
	AssigneeID       string  `json:"assignee_id,omitempty"`
	ExternalAssignee string  `json:"external_assignee,omitempty"`
	OwnerSourceID    string  `json:"owner_source_id,omitempty"`
	Source           string  `json:"source,omitempty"`
	AsanaGid         string  `json:"asana_gid,omitempty"`
	CreatedAt        string  `json:"created_at,omitempty"`
	UpdatedAt        string  `json:"updated_at,omitempty"`
}

// CreateTaskOutput is the output for the create_task tool.
type CreateTaskOutput struct {
	Task TaskSummary `json:"task"`
}

// CreateTaskHandler handles the create_task MCP tool.
type CreateTaskHandler struct {
	queries    CreateTaskQuerier
	logger     *slog.Logger
	userID     pgtype.UUID
	ownerEmail string
}

// NewCreateTaskHandler creates a handler for create_task.
func NewCreateTaskHandler(queries CreateTaskQuerier, logger *slog.Logger) *CreateTaskHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &CreateTaskHandler{queries: queries, logger: logger}
}

// SetUserContext attributes the created task to the calling user.
// userID becomes the default assignee_id; email becomes the owner_source_id (used for "My Tasks").
func (h *CreateTaskHandler) SetUserContext(userID pgtype.UUID, email string) {
	h.userID = userID
	h.ownerEmail = email
}

// Execute runs the create_task tool.
func (h *CreateTaskHandler) Execute(ctx context.Context, input *CreateTaskInput) (*ToolResult, error) {
	if input == nil || strings.TrimSpace(input.CompanyID) == "" {
		return NewToolError("company_id is required"), nil
	}
	action := strings.TrimSpace(input.Action)
	if action == "" {
		return NewToolError("action is required"), nil
	}

	companyID, err := scanUUID(input.CompanyID)
	if err != nil {
		return NewToolError(fmt.Sprintf("invalid company_id: %v", err)), nil
	}

	priority := "medium"
	if input.Priority != nil && strings.TrimSpace(*input.Priority) != "" {
		priority = strings.TrimSpace(*input.Priority)
	}
	if !isTaskPriority(priority) {
		return NewToolError("invalid priority: must be low, medium, or high"), nil
	}

	status := "pending"
	if input.Status != nil && strings.TrimSpace(*input.Status) != "" {
		status = strings.TrimSpace(*input.Status)
	}
	if !isTaskStatus(status) {
		return NewToolError("invalid status: must be pending, in_progress, or complete"), nil
	}

	hasInternalAssignee := input.AssigneeID != nil && strings.TrimSpace(*input.AssigneeID) != ""
	hasExternalAssignee := input.ExternalAssignee != nil && strings.TrimSpace(*input.ExternalAssignee) != ""
	if hasInternalAssignee && hasExternalAssignee {
		return NewToolError("set either assignee_id or external_assignee, not both"), nil
	}

	params := db.CreateTaskWithAssigneeParams{
		CompanyID: companyID,
		Action:    pgtype.Text{String: action, Valid: true},
		Status:    pgtype.Text{String: status, Valid: true},
		Priority:  pgtype.Text{String: priority, Valid: true},
	}

	if h.ownerEmail != "" {
		params.OwnerSourceID = pgtype.Text{String: h.ownerEmail, Valid: true}
	}

	if input.Description != nil && strings.TrimSpace(*input.Description) != "" {
		params.Description = pgtype.Text{String: *input.Description, Valid: true}
	}

	if input.DueDate != nil && strings.TrimSpace(*input.DueDate) != "" {
		due, err := parseTaskDueDate(*input.DueDate)
		if err != nil {
			return NewToolError("invalid due_date: must be YYYY-MM-DD or RFC3339"), nil
		}
		params.DueDate = due
	}

	if input.GoalID != nil && strings.TrimSpace(*input.GoalID) != "" {
		goalID, err := scanUUID(strings.TrimSpace(*input.GoalID))
		if err != nil {
			return NewToolError(fmt.Sprintf("invalid goal_id: %v", err)), nil
		}
		params.GoalID = goalID
	}

	switch {
	case hasInternalAssignee:
		assigneeID, err := scanUUID(strings.TrimSpace(*input.AssigneeID))
		if err != nil {
			return NewToolError(fmt.Sprintf("invalid assignee_id: %v", err)), nil
		}
		params.AssigneeID = assigneeID
	case hasExternalAssignee:
		params.ExternalAssignee = pgtype.Text{String: strings.TrimSpace(*input.ExternalAssignee), Valid: true}
	case h.userID.Valid:
		params.AssigneeID = h.userID
	}

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	task, err := h.queries.CreateTaskWithAssignee(queryCtx, params)
	if err != nil {
		h.logger.Error("create_task failed", "company_id", input.CompanyID, "error", err)
		return NewToolError(fmt.Sprintf("Failed to create task: %v", err)), nil
	}

	h.logger.Info("create_task completed",
		"company_id", input.CompanyID,
		"task_id", uuidToString(task.ID),
		"action", action)

	return NewToolResult(&CreateTaskOutput{Task: taskSummaryFromDB(task)}), nil
}

func isTaskPriority(value string) bool {
	switch value {
	case "low", "medium", "high":
		return true
	}
	return false
}

func isTaskStatus(value string) bool {
	switch value {
	case "pending", "in_progress", "complete":
		return true
	}
	return false
}

// parseTaskDueDate accepts YYYY-MM-DD or RFC3339 and returns a pgtype.Timestamptz.
func parseTaskDueDate(value string) (pgtype.Timestamptz, error) {
	trimmed := strings.TrimSpace(value)
	for _, format := range []string{time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(format, trimmed); err == nil {
			return pgtype.Timestamptz{Time: t, Valid: true}, nil
		}
	}
	return pgtype.Timestamptz{}, fmt.Errorf("invalid date format: %q", value)
}

func taskSummaryFromDB(t db.Task) TaskSummary {
	out := TaskSummary{
		ID:        uuidToString(t.ID),
		CompanyID: uuidToString(t.CompanyID),
		Source:    t.Source,
		CreatedAt: formatPgTimestamp(t.CreatedAt),
		UpdatedAt: formatPgTimestamp(t.UpdatedAt),
	}
	if t.Action.Valid {
		out.Action = t.Action.String
	}
	if t.Description.Valid {
		out.Description = pgTextToPtr(t.Description)
	}
	if t.Status.Valid {
		out.Status = t.Status.String
	}
	if t.Priority.Valid {
		out.Priority = t.Priority.String
	}
	if t.DueDate.Valid {
		out.DueDate = t.DueDate.Time.Format(time.RFC3339)
	}
	if t.GoalID.Valid {
		out.GoalID = uuidToString(t.GoalID)
	}
	if t.AssigneeID.Valid {
		out.AssigneeID = uuidToString(t.AssigneeID)
	}
	if t.ExternalAssignee.Valid {
		out.ExternalAssignee = t.ExternalAssignee.String
	}
	if t.OwnerSourceID.Valid {
		out.OwnerSourceID = t.OwnerSourceID.String
	}
	if t.AsanaGid.Valid {
		out.AsanaGid = t.AsanaGid.String
	}
	return out
}
