package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// RemoveTeamMemberQuerier defines the database interface for removing team members
type RemoveTeamMemberQuerier interface {
	RemoveTeamMember(ctx context.Context, params db.RemoveTeamMemberParams) error
	GetTeamCompanyID(ctx context.Context, teamID pgtype.UUID) (pgtype.UUID, error)
}

// RemoveTeamMemberInput is the input for remove_account_team_member
type RemoveTeamMemberInput struct {
	TeamID    string `json:"team_id"`
	ContactID string `json:"contact_id"`
}

// RemoveTeamMemberOutput is the output for remove_account_team_member
type RemoveTeamMemberOutput struct {
	Message   string `json:"message"`
	TeamID    string `json:"team_id"`
	ContactID string `json:"contact_id"`
}

// RemoveTeamMemberHandler handles the remove_account_team_member MCP tool
type RemoveTeamMemberHandler struct {
	queries RemoveTeamMemberQuerier
	logger  *slog.Logger
}

// NewRemoveTeamMemberHandler creates a new handler for removing team members
func NewRemoveTeamMemberHandler(queries RemoveTeamMemberQuerier, logger *slog.Logger) *RemoveTeamMemberHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &RemoveTeamMemberHandler{queries: queries, logger: logger}
}

// Execute runs the remove_account_team_member tool
func (h *RemoveTeamMemberHandler) Execute(ctx context.Context, input *RemoveTeamMemberInput) (*ToolResult, error) {
	start := time.Now()

	if input == nil || input.TeamID == "" {
		return NewToolError("team_id is required"), nil
	}
	if input.ContactID == "" {
		return NewToolError("contact_id is required"), nil
	}

	var teamUUID pgtype.UUID
	if err := teamUUID.Scan(input.TeamID); err != nil {
		return NewToolError(fmt.Sprintf("Invalid team_id format: %v", err)), nil
	}
	var contactUUID pgtype.UUID
	if err := contactUUID.Scan(input.ContactID); err != nil {
		return NewToolError(fmt.Sprintf("Invalid contact_id format: %v", err)), nil
	}

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if _, err := h.queries.GetTeamCompanyID(queryCtx, teamUUID); err != nil {
		return NewToolError("Team not found"), nil
	}

	if err := h.queries.RemoveTeamMember(queryCtx, db.RemoveTeamMemberParams{
		TeamID: teamUUID, ContactID: contactUUID,
	}); err != nil {
		h.logger.Error("failed to remove team member", "error", err, "team_id", input.TeamID, "contact_id", input.ContactID)
		return nil, fmt.Errorf("removing team member: %w", err)
	}

	h.logger.Info("remove_account_team_member completed",
		"team_id", input.TeamID, "contact_id", input.ContactID, "duration", time.Since(start))

	return NewToolResult(&RemoveTeamMemberOutput{
		Message:   "Member removed successfully",
		TeamID:    input.TeamID,
		ContactID: input.ContactID,
	}), nil
}
