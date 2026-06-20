// internal/api/team_handlers.go
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// verifyTeamOwnership checks that a team exists and returns its company ID.
func (s *Server) verifyTeamOwnership(ctx context.Context, w http.ResponseWriter, teamID pgtype.UUID) (pgtype.UUID, bool) {
	companyID, err := s.queries.GetTeamCompanyID(ctx, teamID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "Team not found")
		} else {
			s.logger.Error("failed to verify team ownership", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to verify team")
		}
		return pgtype.UUID{}, false
	}
	return companyID, true
}

// TeamResponse represents a team in API responses
type TeamResponse struct {
	ID           string                        `json:"id"`
	CompanyID    string                        `json:"companyId"`
	Name         string                        `json:"name"`
	Function     *string                       `json:"function,omitempty"`
	Description  *string                       `json:"description,omitempty"`
	CreatedAt    string                        `json:"createdAt"`
	UpdatedAt    string                        `json:"updatedAt"`
	UpdatedBy    *TeamUpdater                  `json:"updatedBy,omitempty"`
	Members      []TeamMemberResponse          `json:"members"`
	Environments []TeamEnvironmentLinkResponse `json:"environments"`
}

// TeamUpdater represents who last updated the team
type TeamUpdater struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TeamMemberResponse represents a team member in API responses
type TeamMemberResponse struct {
	ContactID string  `json:"contactId"`
	FirstName string  `json:"firstName"`
	LastName  string  `json:"lastName"`
	Email     string  `json:"email"`
	Title     *string `json:"title,omitempty"`
	Role      *string `json:"role,omitempty"`
}

// TeamEnvironmentLinkResponse represents a team-environment link in API responses
type TeamEnvironmentLinkResponse struct {
	EnvironmentID   string `json:"environmentId"`
	EnvironmentName string `json:"environmentName"`
	Relationship    string `json:"relationship"`
}

// CreateTeamRequest is the request body for creating a team
type CreateTeamRequest struct {
	Name        string  `json:"name"`
	Function    *string `json:"function,omitempty"`
	Description *string `json:"description,omitempty"`
}

// UpdateTeamRequest is the request body for updating a team
type UpdateTeamRequest struct {
	Name        *string `json:"name,omitempty"`
	Function    *string `json:"function,omitempty"`
	Description *string `json:"description,omitempty"`
}

// AddTeamMemberRequest is the request body for adding a member to a team
type AddTeamMemberRequest struct {
	ContactID string  `json:"contactId"`
	Role      *string `json:"role,omitempty"`
}

// UpdateTeamMemberRequest is the request body for updating a team member's role
type UpdateTeamMemberRequest struct {
	Role *string `json:"role,omitempty"`
}

// LinkTeamEnvironmentRequest is the request body for linking a team to an environment
type LinkTeamEnvironmentRequest struct {
	EnvironmentID string `json:"environmentId"`
	Relationship  string `json:"relationship"`
}

// handleListTeams handles GET /api/companies/{id}/teams
//
//	@Summary		List teams for a company
//	@Description	Returns all teams for a company with nested members and environment links
//	@Tags			teams
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string			true	"Company ID (UUID)"
//	@Success		200	{array}		TeamResponse	"List of teams"
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid company ID"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to list teams"
//	@Router			/companies/{id}/teams [get]
func (s *Server) handleListTeams(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyIDStr := r.PathValue("id")

	var companyID pgtype.UUID
	if err := companyID.Scan(companyIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
		return
	}

	teams, err := s.queries.ListTeamsByCompany(ctx, companyID)
	if err != nil {
		s.logger.Error("failed to list teams", "error", err, "company_id", companyIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list teams")
		return
	}

	response := make([]TeamResponse, 0, len(teams))
	for _, t := range teams {
		tr := teamRowToResponse(t)

		// Fetch members for this team
		members, err := s.queries.ListTeamMembers(ctx, t.ID)
		if err != nil {
			s.logger.Error("failed to list team members", "error", err, "team_id", uuidToString(t.ID))
			s.errorResponse(w, http.StatusInternalServerError, "Failed to list teams")
			return
		}
		tr.Members = teamMembersToResponse(members)

		// Fetch environment links for this team
		envLinks, err := s.queries.ListTeamEnvironments(ctx, t.ID)
		if err != nil {
			s.logger.Error("failed to list team environments", "error", err, "team_id", uuidToString(t.ID))
			s.errorResponse(w, http.StatusInternalServerError, "Failed to list teams")
			return
		}
		tr.Environments = teamEnvironmentsToResponse(envLinks)

		response = append(response, tr)
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleCreateTeam handles POST /api/companies/{id}/teams
//
//	@Summary		Create a team
//	@Description	Creates a new team for a company
//	@Tags			teams
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string				true	"Company ID (UUID)"
//	@Param			request	body		CreateTeamRequest	true	"Team details"
//	@Success		201		{object}	TeamResponse		"Created team"
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid company ID or request body"
//	@Failure		500		{object}	docs.ErrorResponse	"Failed to create team"
//	@Router			/companies/{id}/teams [post]
func (s *Server) handleCreateTeam(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyIDStr := r.PathValue("id")

	var companyID pgtype.UUID
	if err := companyID.Scan(companyIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
		return
	}

	var req CreateTeamRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Name == "" {
		s.errorResponse(w, http.StatusBadRequest, "Team name is required")
		return
	}

	userID := s.getCurrentUserID(ctx)

	params := db.CreateTeamParams{
		CompanyID:       companyID,
		Name:            req.Name,
		UpdatedByUserID: userID,
	}
	if req.Function != nil {
		params.Function = pgtype.Text{String: *req.Function, Valid: true}
	}
	if req.Description != nil {
		params.Description = pgtype.Text{String: *req.Description, Valid: true}
	}

	team, err := s.queries.CreateTeam(ctx, params)
	if err != nil {
		s.logger.Error("failed to create team", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create team")
		return
	}

	response := TeamResponse{
		ID:           uuidToString(team.ID),
		CompanyID:    uuidToString(team.CompanyID),
		Name:         team.Name,
		Function:     textToPtr(team.Function),
		Description:  textToPtr(team.Description),
		CreatedAt:    team.CreatedAt.Time.Format(time.RFC3339),
		UpdatedAt:    team.UpdatedAt.Time.Format(time.RFC3339),
		Members:      []TeamMemberResponse{},
		Environments: []TeamEnvironmentLinkResponse{},
	}

	s.jsonResponse(w, http.StatusCreated, response)
}

// handleUpdateTeam handles PUT /api/teams/{id}
//
//	@Summary		Update a team
//	@Description	Updates an existing team's name, function, or description
//	@Tags			teams
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string				true	"Team ID (UUID)"
//	@Param			request	body		UpdateTeamRequest	true	"Team update details"
//	@Success		200		{object}	TeamResponse		"Updated team"
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid team ID or request body"
//	@Failure		404		{object}	docs.ErrorResponse	"Team not found"
//	@Failure		500		{object}	docs.ErrorResponse	"Failed to update team"
//	@Router			/teams/{id} [put]
func (s *Server) handleUpdateTeam(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	teamIDStr := r.PathValue("id")

	var teamID pgtype.UUID
	if err := teamID.Scan(teamIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid team ID")
		return
	}

	if _, ok := s.verifyTeamOwnership(ctx, w, teamID); !ok {
		return
	}

	var req UpdateTeamRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	userID := s.getCurrentUserID(ctx)

	params := db.UpdateTeamParams{
		ID:              teamID,
		UpdatedByUserID: userID,
	}
	if req.Name != nil {
		params.Name = pgtype.Text{String: *req.Name, Valid: true}
	}
	if req.Function != nil {
		params.Function = pgtype.Text{String: *req.Function, Valid: true}
	}
	if req.Description != nil {
		params.Description = pgtype.Text{String: *req.Description, Valid: true}
	}

	team, err := s.queries.UpdateTeam(ctx, params)
	if err != nil {
		s.logger.Error("failed to update team", "error", err, "team_id", teamIDStr)
		s.errorResponse(w, http.StatusNotFound, "Team not found")
		return
	}

	response := TeamResponse{
		ID:           uuidToString(team.ID),
		CompanyID:    uuidToString(team.CompanyID),
		Name:         team.Name,
		Function:     textToPtr(team.Function),
		Description:  textToPtr(team.Description),
		CreatedAt:    team.CreatedAt.Time.Format(time.RFC3339),
		UpdatedAt:    team.UpdatedAt.Time.Format(time.RFC3339),
		Members:      []TeamMemberResponse{},
		Environments: []TeamEnvironmentLinkResponse{},
	}

	// Fetch members and environments for the response
	members, err := s.queries.ListTeamMembers(ctx, team.ID)
	if err == nil {
		response.Members = teamMembersToResponse(members)
	}
	envLinks, err := s.queries.ListTeamEnvironments(ctx, team.ID)
	if err == nil {
		response.Environments = teamEnvironmentsToResponse(envLinks)
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleDeleteTeam handles DELETE /api/teams/{id}
//
//	@Summary		Delete a team
//	@Description	Deletes a team and all its member and environment associations
//	@Tags			teams
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string				true	"Team ID (UUID)"
//	@Success		200	{object}	object{message=string}	"Team deleted successfully"
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid team ID"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to delete team"
//	@Router			/teams/{id} [delete]
func (s *Server) handleDeleteTeam(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	teamIDStr := r.PathValue("id")

	var teamID pgtype.UUID
	if err := teamID.Scan(teamIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid team ID")
		return
	}

	if _, ok := s.verifyTeamOwnership(ctx, w, teamID); !ok {
		return
	}

	if err := s.queries.DeleteTeam(ctx, teamID); err != nil {
		s.logger.Error("failed to delete team", "error", err, "team_id", teamIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete team")
		return
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"message": "Team deleted successfully",
	})
}

// handleAddTeamMember handles POST /api/teams/{id}/members
//
//	@Summary		Add a member to a team
//	@Description	Adds a contact as a member of a team with an optional role
//	@Tags			teams
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string					true	"Team ID (UUID)"
//	@Param			request	body		AddTeamMemberRequest	true	"Member details"
//	@Success		200		{object}	object{message=string}	"Member added successfully"
//	@Failure		400		{object}	docs.ErrorResponse		"Invalid team ID or request body"
//	@Failure		500		{object}	docs.ErrorResponse		"Failed to add team member"
//	@Router			/teams/{id}/members [post]
func (s *Server) handleAddTeamMember(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	teamIDStr := r.PathValue("id")

	var teamID pgtype.UUID
	if err := teamID.Scan(teamIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid team ID")
		return
	}

	if _, ok := s.verifyTeamOwnership(ctx, w, teamID); !ok {
		return
	}

	var req AddTeamMemberRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.ContactID == "" {
		s.errorResponse(w, http.StatusBadRequest, "Contact ID is required")
		return
	}

	var contactID pgtype.UUID
	if err := contactID.Scan(req.ContactID); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid contact ID")
		return
	}

	params := db.AddTeamMemberParams{
		TeamID:    teamID,
		ContactID: contactID,
	}
	if req.Role != nil {
		params.Role = pgtype.Text{String: *req.Role, Valid: true}
	}

	if err := s.queries.AddTeamMember(ctx, params); err != nil {
		s.logger.Error("failed to add team member", "error", err, "team_id", teamIDStr, "contact_id", req.ContactID)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to add team member")
		return
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"message": "Member added successfully",
	})
}

// handleUpdateTeamMember handles PATCH /api/teams/{id}/members/{contactId}
//
//	@Summary		Update a team member's role
//	@Description	Updates the role of an existing team member (e.g., setting them as lead)
//	@Tags			teams
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id			path		string					true	"Team ID (UUID)"
//	@Param			contactId	path		string					true	"Contact ID (UUID)"
//	@Param			request		body		UpdateTeamMemberRequest	true	"Role update details"
//	@Success		200			{object}	object{message=string}	"Member role updated successfully"
//	@Failure		400			{object}	docs.ErrorResponse		"Invalid team ID, contact ID, or request body"
//	@Failure		500			{object}	docs.ErrorResponse		"Failed to update team member role"
//	@Router			/teams/{id}/members/{contactId} [patch]
func (s *Server) handleUpdateTeamMember(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	teamIDStr := r.PathValue("id")
	contactIDStr := r.PathValue("contactId")

	var teamID pgtype.UUID
	if err := teamID.Scan(teamIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid team ID")
		return
	}

	if _, ok := s.verifyTeamOwnership(ctx, w, teamID); !ok {
		return
	}

	var contactID pgtype.UUID
	if err := contactID.Scan(contactIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid contact ID")
		return
	}

	var req UpdateTeamMemberRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	params := db.AddTeamMemberParams{
		TeamID:    teamID,
		ContactID: contactID,
	}
	if req.Role != nil {
		params.Role = pgtype.Text{String: *req.Role, Valid: true}
	}

	if err := s.queries.AddTeamMember(ctx, params); err != nil {
		s.logger.Error("failed to update team member role", "error", err, "team_id", teamIDStr, "contact_id", contactIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update team member role")
		return
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"message": "Member role updated successfully",
	})
}

// handleRemoveTeamMember handles DELETE /api/teams/{id}/members/{contactId}
//
//	@Summary		Remove a member from a team
//	@Description	Removes a contact from a team
//	@Tags			teams
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id			path		string				true	"Team ID (UUID)"
//	@Param			contactId	path		string				true	"Contact ID (UUID)"
//	@Success		200			{object}	object{message=string}	"Member removed successfully"
//	@Failure		400			{object}	docs.ErrorResponse	"Invalid team ID or contact ID"
//	@Failure		500			{object}	docs.ErrorResponse	"Failed to remove team member"
//	@Router			/teams/{id}/members/{contactId} [delete]
func (s *Server) handleRemoveTeamMember(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	teamIDStr := r.PathValue("id")
	contactIDStr := r.PathValue("contactId")

	var teamID pgtype.UUID
	if err := teamID.Scan(teamIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid team ID")
		return
	}

	if _, ok := s.verifyTeamOwnership(ctx, w, teamID); !ok {
		return
	}

	var contactID pgtype.UUID
	if err := contactID.Scan(contactIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid contact ID")
		return
	}

	if err := s.queries.RemoveTeamMember(ctx, db.RemoveTeamMemberParams{
		TeamID:    teamID,
		ContactID: contactID,
	}); err != nil {
		s.logger.Error("failed to remove team member", "error", err, "team_id", teamIDStr, "contact_id", contactIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to remove team member")
		return
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"message": "Member removed successfully",
	})
}

// handleLinkTeamEnvironment handles POST /api/teams/{id}/environments
//
//	@Summary		Link a team to an environment
//	@Description	Creates a link between a team and an environment with a relationship type
//	@Tags			teams
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string							true	"Team ID (UUID)"
//	@Param			request	body		LinkTeamEnvironmentRequest		true	"Environment link details"
//	@Success		200		{object}	object{message=string}			"Environment linked successfully"
//	@Failure		400		{object}	docs.ErrorResponse				"Invalid team ID or request body"
//	@Failure		500		{object}	docs.ErrorResponse				"Failed to link team environment"
//	@Router			/teams/{id}/environments [post]
func (s *Server) handleLinkTeamEnvironment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	teamIDStr := r.PathValue("id")

	var teamID pgtype.UUID
	if err := teamID.Scan(teamIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid team ID")
		return
	}

	if _, ok := s.verifyTeamOwnership(ctx, w, teamID); !ok {
		return
	}

	var req LinkTeamEnvironmentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.EnvironmentID == "" {
		s.errorResponse(w, http.StatusBadRequest, "Environment ID is required")
		return
	}
	if req.Relationship == "" {
		s.errorResponse(w, http.StatusBadRequest, "Relationship is required")
		return
	}

	var envID pgtype.UUID
	if err := envID.Scan(req.EnvironmentID); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid environment ID")
		return
	}

	if err := s.queries.LinkTeamEnvironment(ctx, db.LinkTeamEnvironmentParams{
		TeamID:        teamID,
		EnvironmentID: envID,
		Relationship:  req.Relationship,
	}); err != nil {
		s.logger.Error("failed to link team environment", "error", err, "team_id", teamIDStr, "environment_id", req.EnvironmentID)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to link team environment")
		return
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"message": "Environment linked successfully",
	})
}

// handleUnlinkTeamEnvironment handles DELETE /api/teams/{id}/environments/{envId}
//
//	@Summary		Unlink a team from an environment
//	@Description	Removes the link between a team and an environment
//	@Tags			teams
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id		path		string				true	"Team ID (UUID)"
//	@Param			envId	path		string				true	"Environment ID (UUID)"
//	@Success		200		{object}	object{message=string}	"Environment unlinked successfully"
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid team ID or environment ID"
//	@Failure		500		{object}	docs.ErrorResponse	"Failed to unlink team environment"
//	@Router			/teams/{id}/environments/{envId} [delete]
func (s *Server) handleUnlinkTeamEnvironment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	teamIDStr := r.PathValue("id")
	envIDStr := r.PathValue("envId")

	var teamID pgtype.UUID
	if err := teamID.Scan(teamIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid team ID")
		return
	}

	if _, ok := s.verifyTeamOwnership(ctx, w, teamID); !ok {
		return
	}

	var envID pgtype.UUID
	if err := envID.Scan(envIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid environment ID")
		return
	}

	if err := s.queries.UnlinkTeamEnvironment(ctx, db.UnlinkTeamEnvironmentParams{
		TeamID:        teamID,
		EnvironmentID: envID,
	}); err != nil {
		s.logger.Error("failed to unlink team environment", "error", err, "team_id", teamIDStr, "environment_id", envIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to unlink team environment")
		return
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"message": "Environment unlinked successfully",
	})
}

// Helper functions

func teamRowToResponse(t db.ListTeamsByCompanyRow) TeamResponse {
	tr := TeamResponse{
		ID:          uuidToString(t.ID),
		CompanyID:   uuidToString(t.CompanyID),
		Name:        t.Name,
		Function:    textToPtr(t.Function),
		Description: textToPtr(t.Description),
		CreatedAt:   t.CreatedAt.Time.Format(time.RFC3339),
		UpdatedAt:   t.UpdatedAt.Time.Format(time.RFC3339),
	}

	if t.UpdatedByUserID.Valid && t.UpdatedByName.Valid {
		tr.UpdatedBy = &TeamUpdater{
			ID:   uuidToString(t.UpdatedByUserID),
			Name: t.UpdatedByName.String,
		}
	}

	return tr
}

func teamMembersToResponse(members []db.ListTeamMembersRow) []TeamMemberResponse {
	result := make([]TeamMemberResponse, 0, len(members))
	for _, m := range members {
		mr := TeamMemberResponse{
			ContactID: uuidToString(m.ContactID),
		}
		if m.FirstName.Valid {
			mr.FirstName = m.FirstName.String
		}
		if m.LastName.Valid {
			mr.LastName = m.LastName.String
		}
		if m.Email.Valid {
			mr.Email = m.Email.String
		}
		if m.Title.Valid {
			mr.Title = &m.Title.String
		}
		if m.Role.Valid {
			mr.Role = &m.Role.String
		}
		result = append(result, mr)
	}
	return result
}

func teamEnvironmentsToResponse(envLinks []db.ListTeamEnvironmentsRow) []TeamEnvironmentLinkResponse {
	result := make([]TeamEnvironmentLinkResponse, 0, len(envLinks))
	for _, e := range envLinks {
		result = append(result, TeamEnvironmentLinkResponse{
			EnvironmentID:   uuidToString(e.EnvironmentID),
			EnvironmentName: e.EnvironmentName,
			Relationship:    e.Relationship,
		})
	}
	return result
}
