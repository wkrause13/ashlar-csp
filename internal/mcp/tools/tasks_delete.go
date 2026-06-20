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

// DeleteTaskQuerier is the DB surface used by delete_task.
type DeleteTaskQuerier interface {
	GetTaskByID(ctx context.Context, id pgtype.UUID) (db.Task, error)
	DeleteTask(ctx context.Context, id pgtype.UUID) error
}

// DeleteTaskInput is the input for the delete_task tool.
type DeleteTaskInput struct {
	TaskID string `json:"task_id"`
}

// DeleteTaskOutput is the output for the delete_task tool.
type DeleteTaskOutput struct {
	ID       string `json:"id"`
	Deleted  bool   `json:"deleted"`
	AsanaGid string `json:"asana_gid,omitempty"`
}

// DeleteTaskHandler handles the delete_task MCP tool.
type DeleteTaskHandler struct {
	queries DeleteTaskQuerier
	logger  *slog.Logger
}

// NewDeleteTaskHandler creates a handler for delete_task.
func NewDeleteTaskHandler(queries DeleteTaskQuerier, logger *slog.Logger) *DeleteTaskHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &DeleteTaskHandler{queries: queries, logger: logger}
}

// Execute runs the delete_task tool.
func (h *DeleteTaskHandler) Execute(ctx context.Context, input *DeleteTaskInput) (*ToolResult, error) {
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
		h.logger.Error("delete_task lookup failed", "task_id", input.TaskID, "error", err)
		return NewToolError(fmt.Sprintf("Failed to load task: %v", err)), nil
	}

	if err := h.queries.DeleteTask(queryCtx, taskID); err != nil {
		h.logger.Error("delete_task failed", "task_id", input.TaskID, "error", err)
		return NewToolError(fmt.Sprintf("Failed to delete task: %v", err)), nil
	}

	out := &DeleteTaskOutput{ID: input.TaskID, Deleted: true}
	if existing.AsanaGid.Valid {
		out.AsanaGid = existing.AsanaGid.String
	}

	h.logger.Info("delete_task completed", "task_id", input.TaskID, "asana_gid", out.AsanaGid)

	return NewToolResult(out), nil
}
