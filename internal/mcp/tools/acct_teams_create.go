package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// CreateTeamQuerier defines the database interface for team creation
type CreateTeamQuerier interface {
	CreateTeam(ctx context.Context, params db.CreateTeamParams) (db.AccountTeam, error)
}

// CreateTeamInput is the input for create_account_team
type CreateTeamInput struct {
	CompanyID   string  `json:"company_id"`
	Name        string  `json:"name"`
	Function    *string `json:"function,omitempty"`
	Description *string `json:"description,omitempty"`
}

// CreateTeamOutput is the output for create_account_team
type CreateTeamOutput struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Function     *string            `json:"function,omitempty"`
	Description  *string            `json:"description,omitempty"`
	Members      []TeamMemberDetail `json:"members"`
	Environments []TeamEnvLink      `json:"environments"`
}

// CreateTeamHandler handles the create_account_team MCP tool
type CreateTeamHandler struct {
	queries CreateTeamQuerier
	logger  *slog.Logger
	userID  pgtype.UUID
}

// NewCreateTeamHandler creates a new handler for creating teams
func NewCreateTeamHandler(queries CreateTeamQuerier, logger *slog.Logger) *CreateTeamHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &CreateTeamHandler{
		queries: queries,
		logger:  logger,
	}
}

// SetUserID sets the user ID to attribute the team creation to
func (h *CreateTeamHandler) SetUserID(userID pgtype.UUID) {
	h.userID = userID
}

// Execute runs the create_account_team tool
func (h *CreateTeamHandler) Execute(ctx context.Context, input *CreateTeamInput) (*ToolResult, error) {
	start := time.Now()

	if input == nil || input.CompanyID == "" {
		return NewToolError("company_id is required"), nil
	}
	if input.Name == "" {
		return NewToolError("name is required"), nil
	}

	h.logger.Info("executing create_account_team", "company_id", input.CompanyID, "name", input.Name)

	var companyUUID pgtype.UUID
	if err := companyUUID.Scan(input.CompanyID); err != nil {
		return NewToolError(fmt.Sprintf("Invalid company_id format: %v", err)), nil
	}

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	params := db.CreateTeamParams{
		CompanyID:       companyUUID,
		Name:            input.Name,
		UpdatedByUserID: h.userID,
	}
	if input.Function != nil {
		params.Function = pgtype.Text{String: *input.Function, Valid: true}
	}
	if input.Description != nil {
		params.Description = pgtype.Text{String: *input.Description, Valid: true}
	}

	team, err := h.queries.CreateTeam(queryCtx, params)
	if err != nil {
		h.logger.Error("failed to create team", "error", err, "company_id", input.CompanyID)
		return nil, fmt.Errorf("creating team: %w", err)
	}

	output := &CreateTeamOutput{
		ID:           formatUUID(team.ID),
		Name:         team.Name,
		Function:     pgTextToPtr(team.Function),
		Description:  pgTextToPtr(team.Description),
		Members:      make([]TeamMemberDetail, 0),
		Environments: make([]TeamEnvLink, 0),
	}

	h.logger.Info("create_account_team completed",
		"company_id", input.CompanyID,
		"team_id", formatUUID(team.ID),
		"duration", time.Since(start))

	return NewToolResult(output), nil
}
