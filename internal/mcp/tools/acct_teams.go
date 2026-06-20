package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// AcctTeamsQuerier defines the database interface for team queries
type AcctTeamsQuerier interface {
	ListTeamsByCompany(ctx context.Context, companyID pgtype.UUID) ([]db.ListTeamsByCompanyRow, error)
	ListTeamMembers(ctx context.Context, teamID pgtype.UUID) ([]db.ListTeamMembersRow, error)
	ListTeamEnvironments(ctx context.Context, teamID pgtype.UUID) ([]db.ListTeamEnvironmentsRow, error)
}

// AcctTeamsInput is the input for get_account_teams
type AcctTeamsInput struct {
	CompanyID string `json:"company_id"`
}

// AcctTeamsOutput is the output for get_account_teams
type AcctTeamsOutput struct {
	Teams []TeamDetail `json:"teams"`
}

// TeamDetail represents a team with its members and environment links
type TeamDetail struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Function     *string            `json:"function,omitempty"`
	Description  *string            `json:"description,omitempty"`
	Members      []TeamMemberDetail `json:"members"`
	Environments []TeamEnvLink      `json:"environments"`
}

// TeamMemberDetail represents a contact who is a member of a team
type TeamMemberDetail struct {
	ContactID string  `json:"contactId"`
	FirstName string  `json:"firstName"`
	LastName  string  `json:"lastName"`
	Email     string  `json:"email"`
	Title     *string `json:"title,omitempty"`
	Role      *string `json:"role,omitempty"`
}

// TeamEnvLink represents an environment linked to a team
type TeamEnvLink struct {
	EnvironmentID   string `json:"environmentId"`
	EnvironmentName string `json:"environmentName"`
	Relationship    string `json:"relationship"`
}

// AcctTeamsHandler handles the get_account_teams MCP tool
type AcctTeamsHandler struct {
	queries AcctTeamsQuerier
	logger  *slog.Logger
}

// NewAcctTeamsHandler creates a new handler for account teams
func NewAcctTeamsHandler(queries AcctTeamsQuerier, logger *slog.Logger) *AcctTeamsHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AcctTeamsHandler{
		queries: queries,
		logger:  logger,
	}
}

// Execute runs the get_account_teams tool
func (h *AcctTeamsHandler) Execute(ctx context.Context, input *AcctTeamsInput) (*ToolResult, error) {
	start := time.Now()

	if input == nil || input.CompanyID == "" {
		return NewToolError("company_id is required"), nil
	}

	h.logger.Info("executing get_account_teams", "company_id", input.CompanyID)

	var companyUUID pgtype.UUID
	if err := companyUUID.Scan(input.CompanyID); err != nil {
		return NewToolError(fmt.Sprintf("Invalid company_id format: %v", err)), nil
	}

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	teamRows, err := h.queries.ListTeamsByCompany(queryCtx, companyUUID)
	if err != nil {
		return nil, fmt.Errorf("listing teams: %w", err)
	}

	teams := make([]TeamDetail, 0, len(teamRows))
	for _, t := range teamRows {
		detail := TeamDetail{
			ID:          formatUUID(t.ID),
			Name:        t.Name,
			Function:    pgTextToPtr(t.Function),
			Description: pgTextToPtr(t.Description),
		}

		// Fetch members for this team
		members, err := h.queries.ListTeamMembers(queryCtx, t.ID)
		if err != nil {
			h.logger.Error("failed to list members for team", "team_id", formatUUID(t.ID), "error", err)
		} else {
			detail.Members = make([]TeamMemberDetail, 0, len(members))
			for _, m := range members {
				detail.Members = append(detail.Members, TeamMemberDetail{
					ContactID: formatUUID(m.ContactID),
					FirstName: pgTextToString(m.FirstName),
					LastName:  pgTextToString(m.LastName),
					Email:     pgTextToString(m.Email),
					Title:     pgTextToPtr(m.Title),
					Role:      pgTextToPtr(m.Role),
				})
			}
		}

		// Fetch environment links for this team
		envLinks, err := h.queries.ListTeamEnvironments(queryCtx, t.ID)
		if err != nil {
			h.logger.Error("failed to list environments for team", "team_id", formatUUID(t.ID), "error", err)
		} else {
			detail.Environments = make([]TeamEnvLink, 0, len(envLinks))
			for _, e := range envLinks {
				detail.Environments = append(detail.Environments, TeamEnvLink{
					EnvironmentID:   formatUUID(e.EnvironmentID),
					EnvironmentName: e.EnvironmentName,
					Relationship:    e.Relationship,
				})
			}
		}

		teams = append(teams, detail)
	}

	output := &AcctTeamsOutput{
		Teams: teams,
	}

	h.logger.Info("get_account_teams completed",
		"company_id", input.CompanyID,
		"team_count", len(teams),
		"duration", time.Since(start))

	return NewToolResult(output), nil
}
