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

// DeleteGoalQuerier is the DB surface used by delete_account_goal.
type DeleteGoalQuerier interface {
	GetAccountGoal(ctx context.Context, id pgtype.UUID) (db.GetAccountGoalRow, error)
	DeleteAccountGoal(ctx context.Context, id pgtype.UUID) error
}

type DeleteGoalInput struct {
	GoalID string `json:"goal_id"`
}

type DeleteGoalOutput struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
}

type DeleteGoalHandler struct {
	queries DeleteGoalQuerier
	logger  *slog.Logger
}

func NewDeleteGoalHandler(queries DeleteGoalQuerier, logger *slog.Logger) *DeleteGoalHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &DeleteGoalHandler{queries: queries, logger: logger}
}

func (h *DeleteGoalHandler) Execute(ctx context.Context, input *DeleteGoalInput) (*ToolResult, error) {
	if input == nil || strings.TrimSpace(input.GoalID) == "" {
		return NewToolError("goal_id is required"), nil
	}

	goalID, err := scanUUID(input.GoalID)
	if err != nil {
		return NewToolError(fmt.Sprintf("invalid goal_id: %v", err)), nil
	}

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if _, err := h.queries.GetAccountGoal(queryCtx, goalID); err != nil {
		return NewToolError("goal not found"), nil
	}
	if err := h.queries.DeleteAccountGoal(queryCtx, goalID); err != nil {
		h.logger.Error("delete_account_goal failed", "goal_id", input.GoalID, "error", err)
		return NewToolError(fmt.Sprintf("Failed to delete goal: %v", err)), nil
	}

	h.logger.Info("delete_account_goal completed", "goal_id", input.GoalID)

	return NewToolResult(&DeleteGoalOutput{ID: input.GoalID, Deleted: true}), nil
}
