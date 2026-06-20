package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// AddTeamMemberQuerier defines the database interface for adding team members
type AddTeamMemberQuerier interface {
	AddTeamMember(ctx context.Context, params db.AddTeamMemberParams) error
	GetTeamCompanyID(ctx context.Context, teamID pgtype.UUID) (pgtype.UUID, error)
}

// AddTeamMemberInput is the input for add_account_team_member
type AddTeamMemberInput struct {
	TeamID    string  `json:"team_id"`
	ContactID string  `json:"contact_id"`
	Role      *string `json:"role,omitempty"`
}

// AddTeamMemberOutput is the output for add_account_team_member
type AddTeamMemberOutput struct {
	Message   string `json:"message"`
	TeamID    string `json:"team_id"`
	ContactID string `json:"contact_id"`
}

// AddTeamMemberHandler handles the add_account_team_member MCP tool
type AddTeamMemberHandler struct {
	queries AddTeamMemberQuerier
	logger  *slog.Logger
}

// NewAddTeamMemberHandler creates a new handler for adding team members
func NewAddTeamMemberHandler(queries AddTeamMemberQuerier, logger *slog.Logger) *AddTeamMemberHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AddTeamMemberHandler{
		queries: queries,
		logger:  logger,
	}
}

// Execute runs the add_account_team_member tool
func (h *AddTeamMemberHandler) Execute(ctx context.Context, input *AddTeamMemberInput) (*ToolResult, error) {
	start := time.Now()

	if input == nil || input.TeamID == "" {
		return NewToolError("team_id is required"), nil
	}
	if input.ContactID == "" {
		return NewToolError("contact_id is required"), nil
	}

	h.logger.Info("executing add_account_team_member", "team_id", input.TeamID, "contact_id", input.ContactID)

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

	// Verify team exists
	_, err := h.queries.GetTeamCompanyID(queryCtx, teamUUID)
	if err != nil {
		h.logger.Error("failed to verify team", "error", err, "team_id", input.TeamID)
		return NewToolError("Team not found"), nil
	}

	params := db.AddTeamMemberParams{
		TeamID:    teamUUID,
		ContactID: contactUUID,
	}
	if input.Role != nil {
		params.Role = pgtype.Text{String: *input.Role, Valid: true}
	}

	if err := h.queries.AddTeamMember(queryCtx, params); err != nil {
		h.logger.Error("failed to add team member", "error", err, "team_id", input.TeamID, "contact_id", input.ContactID)
		return nil, fmt.Errorf("adding team member: %w", err)
	}

	output := &AddTeamMemberOutput{
		Message:   "Member added successfully",
		TeamID:    input.TeamID,
		ContactID: input.ContactID,
	}

	h.logger.Info("add_account_team_member completed",
		"team_id", input.TeamID,
		"contact_id", input.ContactID,
		"duration", time.Since(start))

	return NewToolResult(output), nil
}
