package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// ArchiveTeamQuerier defines the database interface for archiving teams.
type ArchiveTeamQuerier interface {
	ArchiveTeam(ctx context.Context, params db.ArchiveTeamParams) error
	GetTeamCompanyID(ctx context.Context, teamID pgtype.UUID) (pgtype.UUID, error)
}

// ArchiveTeamInput is the input for archive_account_team
type ArchiveTeamInput struct {
	TeamID string `json:"team_id"`
	Reason string `json:"reason,omitempty"`
}

// ArchiveTeamOutput is the output for archive_account_team
type ArchiveTeamOutput struct {
	Message string `json:"message"`
	TeamID  string `json:"team_id"`
}

// ArchiveTeamHandler handles the archive_account_team MCP tool
type ArchiveTeamHandler struct {
	queries ArchiveTeamQuerier
	logger  *slog.Logger
	userID  pgtype.UUID
}

// NewArchiveTeamHandler creates a new handler for archiving teams
func NewArchiveTeamHandler(queries ArchiveTeamQuerier, logger *slog.Logger) *ArchiveTeamHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &ArchiveTeamHandler{queries: queries, logger: logger}
}

// SetUserID attributes the archive to a user.
func (h *ArchiveTeamHandler) SetUserID(userID pgtype.UUID) { h.userID = userID }

// Execute runs the archive_account_team tool
func (h *ArchiveTeamHandler) Execute(ctx context.Context, input *ArchiveTeamInput) (*ToolResult, error) {
	start := time.Now()

	if input == nil || input.TeamID == "" {
		return NewToolError("team_id is required"), nil
	}

	var teamUUID pgtype.UUID
	if err := teamUUID.Scan(input.TeamID); err != nil {
		return NewToolError(fmt.Sprintf("Invalid team_id format: %v", err)), nil
	}

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if _, err := h.queries.GetTeamCompanyID(queryCtx, teamUUID); err != nil {
		return NewToolError("Team not found"), nil
	}

	if err := h.queries.ArchiveTeam(queryCtx, db.ArchiveTeamParams{
		ID: teamUUID, UpdatedByUserID: h.userID,
	}); err != nil {
		h.logger.Error("failed to archive team", "error", err, "team_id", input.TeamID)
		return nil, fmt.Errorf("archiving team: %w", err)
	}

	h.logger.Info("archive_account_team completed",
		"team_id", input.TeamID, "reason", input.Reason, "duration", time.Since(start))

	return NewToolResult(&ArchiveTeamOutput{
		Message: "Team archived successfully",
		TeamID:  input.TeamID,
	}), nil
}
