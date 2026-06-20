package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// UpdateTeamQuerier defines the database interface for team updates
type UpdateTeamQuerier interface {
	UpdateTeam(ctx context.Context, params db.UpdateTeamParams) (db.AccountTeam, error)
}

// UpdateTeamInput is the input for update_account_team. Any field left nil is
// preserved (sqlc COALESCEs against the existing value); pass an empty string
// to explicitly blank function or description.
type UpdateTeamInput struct {
	TeamID      string  `json:"team_id"`
	Name        *string `json:"name,omitempty"`
	Function    *string `json:"function,omitempty"`
	Description *string `json:"description,omitempty"`
}

// UpdateTeamOutput is the output for update_account_team
type UpdateTeamOutput struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Function    *string `json:"function,omitempty"`
	Description *string `json:"description,omitempty"`
}

// UpdateTeamHandler handles the update_account_team MCP tool
type UpdateTeamHandler struct {
	queries UpdateTeamQuerier
	logger  *slog.Logger
	userID  pgtype.UUID
}

// NewUpdateTeamHandler creates a new handler for updating teams
func NewUpdateTeamHandler(queries UpdateTeamQuerier, logger *slog.Logger) *UpdateTeamHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &UpdateTeamHandler{queries: queries, logger: logger}
}

// SetUserID attributes the change to a user.
func (h *UpdateTeamHandler) SetUserID(userID pgtype.UUID) { h.userID = userID }

// Execute runs the update_account_team tool
func (h *UpdateTeamHandler) Execute(ctx context.Context, input *UpdateTeamInput) (*ToolResult, error) {
	start := time.Now()

	if input == nil || input.TeamID == "" {
		return NewToolError("team_id is required"), nil
	}
	if input.Name == nil && input.Function == nil && input.Description == nil {
		return NewToolError("at least one of name, function, description must be provided"), nil
	}

	var teamUUID pgtype.UUID
	if err := teamUUID.Scan(input.TeamID); err != nil {
		return NewToolError(fmt.Sprintf("Invalid team_id format: %v", err)), nil
	}

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	params := db.UpdateTeamParams{ID: teamUUID, UpdatedByUserID: h.userID}
	if input.Name != nil {
		params.Name = pgtype.Text{String: *input.Name, Valid: true}
	}
	if input.Function != nil {
		params.Function = pgtype.Text{String: *input.Function, Valid: true}
	}
	if input.Description != nil {
		params.Description = pgtype.Text{String: *input.Description, Valid: true}
	}

	team, err := h.queries.UpdateTeam(queryCtx, params)
	if err != nil {
		h.logger.Error("failed to update team", "error", err, "team_id", input.TeamID)
		return nil, fmt.Errorf("updating team: %w", err)
	}

	h.logger.Info("update_account_team completed",
		"team_id", input.TeamID, "duration", time.Since(start))

	return NewToolResult(&UpdateTeamOutput{
		ID:          formatUUID(team.ID),
		Name:        team.Name,
		Function:    pgTextToPtr(team.Function),
		Description: pgTextToPtr(team.Description),
	}), nil
}
