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

// UpdateTaskQuerier is the DB surface used by update_task.
type UpdateTaskQuerier interface {
	GetTaskByID(ctx context.Context, id pgtype.UUID) (db.Task, error)
	UpdateTaskFields(ctx context.Context, arg db.UpdateTaskFieldsParams) (db.Task, error)
}

// UpdateTaskInput is the input for the update_task tool.
//
// Patch semantics: omit a field to leave it unchanged. For NullableString fields
// (description, due_date, assignee_id, external_assignee, goal_id), pass JSON null
// or an empty string to clear the field.
type UpdateTaskInput struct {
	TaskID           string         `json:"task_id"`
	Action           *string        `json:"action,omitempty"`
	Description      NullableString `json:"description,omitempty"`
	Status           *string        `json:"status,omitempty"`
	Priority         *string        `json:"priority,omitempty"`
	DueDate          NullableString `json:"due_date,omitempty"`
	AssigneeID       NullableString `json:"assignee_id,omitempty"`
	ExternalAssignee NullableString `json:"external_assignee,omitempty"`
	GoalID           NullableString `json:"goal_id,omitempty"`
}

// UpdateTaskOutput is the output for the update_task tool.
type UpdateTaskOutput struct {
	Task TaskSummary `json:"task"`
}

// UpdateTaskHandler handles the update_task MCP tool.
type UpdateTaskHandler struct {
	queries UpdateTaskQuerier
	logger  *slog.Logger
}

// NewUpdateTaskHandler creates a handler for update_task.
func NewUpdateTaskHandler(queries UpdateTaskQuerier, logger *slog.Logger) *UpdateTaskHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &UpdateTaskHandler{queries: queries, logger: logger}
}

const updateTaskClearSentinel = "__clear__"

// Execute runs the update_task tool.
func (h *UpdateTaskHandler) Execute(ctx context.Context, input *UpdateTaskInput) (*ToolResult, error) {
	if input == nil || strings.TrimSpace(input.TaskID) == "" {
		return NewToolError("task_id is required"), nil
	}

	taskID, err := scanUUID(input.TaskID)
	if err != nil {
		return NewToolError(fmt.Sprintf("invalid task_id: %v", err)), nil
	}

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	existing, err := h.queries.GetTaskByID(queryCtx, taskID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return NewToolError("task not found"), nil
		}
		h.logger.Error("update_task lookup failed", "task_id", input.TaskID, "error", err)
		return NewToolError(fmt.Sprintf("Failed to load task: %v", err)), nil
	}

	params := db.UpdateTaskFieldsParams{ID: taskID}

	// action: omit -> empty (no change in SQL). Setting requires non-empty.
	if input.Action != nil {
		action := strings.TrimSpace(*input.Action)
		if action == "" {
			return NewToolError("action cannot be empty"), nil
		}
		params.Action = action
	}

	// description: SQL treats empty as "clear". To support "leave alone", echo back
	// the existing value when the caller didn't ask for a change.
	switch {
	case !input.Description.Set:
		if existing.Description.Valid {
			params.Description = existing.Description.String
		}
	case input.Description.Value == nil:
		params.Description = "" // clear
	default:
		trimmed := strings.TrimSpace(*input.Description.Value)
		if trimmed == "" {
			params.Description = "" // clear
		} else {
			params.Description = trimmed
		}
	}

	if input.Status != nil {
		status := strings.TrimSpace(*input.Status)
		if status == "" {
			return NewToolError("status cannot be empty"), nil
		}
		if !isTaskStatus(status) {
			return NewToolError("invalid status: must be pending, in_progress, or complete"), nil
		}
		params.Status = status
	}

	if input.Priority != nil {
		priority := strings.TrimSpace(*input.Priority)
		if priority == "" {
			return NewToolError("priority cannot be empty"), nil
		}
		if !isTaskPriority(priority) {
			return NewToolError("invalid priority: must be low, medium, or high"), nil
		}
		params.Priority = priority
	}

	if input.DueDate.Set {
		if input.DueDate.Value == nil || strings.TrimSpace(*input.DueDate.Value) == "" {
			params.DueDate = updateTaskClearSentinel
		} else {
			parsed, err := parseTaskDueDate(*input.DueDate.Value)
			if err != nil {
				return NewToolError("invalid due_date: must be YYYY-MM-DD or RFC3339"), nil
			}
			params.DueDate = parsed.Time.Format(time.RFC3339)
		}
	}

	// Mutually exclusive: setting one assignee field clears the other.
	settingInternal := input.AssigneeID.Set && input.AssigneeID.Value != nil && strings.TrimSpace(*input.AssigneeID.Value) != ""
	settingExternal := input.ExternalAssignee.Set && input.ExternalAssignee.Value != nil && strings.TrimSpace(*input.ExternalAssignee.Value) != ""
	if settingInternal && settingExternal {
		return NewToolError("set either assignee_id or external_assignee, not both"), nil
	}

	if input.AssigneeID.Set {
		if input.AssigneeID.Value == nil || strings.TrimSpace(*input.AssigneeID.Value) == "" {
			params.AssigneeID = updateTaskClearSentinel
		} else {
			trimmed := strings.TrimSpace(*input.AssigneeID.Value)
			if _, err := scanUUID(trimmed); err != nil {
				return NewToolError(fmt.Sprintf("invalid assignee_id: %v", err)), nil
			}
			params.AssigneeID = trimmed
			// Clear external when setting internal.
			if !input.ExternalAssignee.Set {
				params.ExternalAssignee = updateTaskClearSentinel
			}
		}
	}
	if input.ExternalAssignee.Set {
		if input.ExternalAssignee.Value == nil || strings.TrimSpace(*input.ExternalAssignee.Value) == "" {
			params.ExternalAssignee = updateTaskClearSentinel
		} else {
			params.ExternalAssignee = strings.TrimSpace(*input.ExternalAssignee.Value)
			// Clear internal when setting external.
			if !input.AssigneeID.Set {
				params.AssigneeID = updateTaskClearSentinel
			}
		}
	}

	if input.GoalID.Set {
		if input.GoalID.Value == nil || strings.TrimSpace(*input.GoalID.Value) == "" {
			params.GoalID = updateTaskClearSentinel
		} else {
			trimmed := strings.TrimSpace(*input.GoalID.Value)
			if _, err := scanUUID(trimmed); err != nil {
				return NewToolError(fmt.Sprintf("invalid goal_id: %v", err)), nil
			}
			params.GoalID = trimmed
		}
	}

	updated, err := h.queries.UpdateTaskFields(queryCtx, params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return NewToolError("task not found"), nil
		}
		h.logger.Error("update_task failed", "task_id", input.TaskID, "error", err)
		return NewToolError(fmt.Sprintf("Failed to update task: %v", err)), nil
	}

	h.logger.Info("update_task completed", "task_id", input.TaskID)

	return NewToolResult(&UpdateTaskOutput{Task: taskSummaryFromDB(updated)}), nil
}
