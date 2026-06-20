package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/db"
)

// ActivityTypeResponse represents an activity type in API responses
type ActivityTypeResponse struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	Description    string          `json:"description,omitempty"`
	DefaultContent string          `json:"defaultContent,omitempty"`
	CustomFields   json.RawMessage `json:"customFields"`
	Icon           string          `json:"icon"`
	Color          string          `json:"color"`
	IsActive       bool            `json:"isActive"`
	SystemType     string          `json:"systemType,omitempty"`
	CreatedAt      string          `json:"createdAt"`
	UpdatedAt      string          `json:"updatedAt"`
}

// CreateActivityTypeRequest represents a request to create an activity type
type CreateActivityTypeRequest struct {
	Name           string          `json:"name"`
	Description    string          `json:"description,omitempty"`
	DefaultContent string          `json:"defaultContent,omitempty"`
	CustomFields   json.RawMessage `json:"customFields,omitempty"`
	Icon           string          `json:"icon,omitempty"`
	Color          string          `json:"color,omitempty"`
}

// UpdateActivityTypeRequest represents a request to update an activity type
type UpdateActivityTypeRequest struct {
	Name           string          `json:"name"`
	Description    string          `json:"description,omitempty"`
	DefaultContent string          `json:"defaultContent,omitempty"`
	CustomFields   json.RawMessage `json:"customFields,omitempty"`
	Icon           string          `json:"icon,omitempty"`
	Color          string          `json:"color,omitempty"`
}

func toActivityTypeResponse(at db.ActivityType) ActivityTypeResponse {
	resp := ActivityTypeResponse{
		ID:           uuidToString(at.ID),
		Name:         at.Name,
		CustomFields: at.CustomFields,
		Icon:         "message-square", // default
		Color:        "blue",           // default
		IsActive:     at.IsActive.Bool,
	}

	if at.Description.Valid {
		resp.Description = at.Description.String
	}
	if at.DefaultContent.Valid {
		resp.DefaultContent = at.DefaultContent.String
	}
	if at.Icon.Valid && at.Icon.String != "" {
		resp.Icon = at.Icon.String
	}
	if at.Color.Valid && at.Color.String != "" {
		resp.Color = at.Color.String
	}
	if at.SystemType.Valid && at.SystemType.String != "" {
		resp.SystemType = at.SystemType.String
	}
	if at.CreatedAt.Valid {
		resp.CreatedAt = at.CreatedAt.Time.Format(time.RFC3339)
	}
	if at.UpdatedAt.Valid {
		resp.UpdatedAt = at.UpdatedAt.Time.Format(time.RFC3339)
	}

	// Ensure customFields is never null
	if resp.CustomFields == nil {
		resp.CustomFields = json.RawMessage("[]")
	}

	return resp
}

// handleListActivityTypes lists all active activity types
//
//	@Summary		List activity types
//	@Description	Returns all active activity types available for activity logging
//	@Tags			activities
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{array}		ActivityTypeResponse
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/activity-types [get]
func (s *Server) handleListActivityTypes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	types, err := s.queries.ListActivityTypes(ctx)
	if err != nil {
		s.logger.Error("failed to list activity types", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list activity types")
		return
	}

	result := make([]ActivityTypeResponse, 0, len(types))
	for _, t := range types {
		result = append(result, toActivityTypeResponse(t))
	}

	s.jsonResponse(w, http.StatusOK, result)
}

// handleGetActivityType gets a single activity type by ID
//
//	@Summary		Get activity type
//	@Description	Returns a single activity type by its ID
//	@Tags			activities
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Activity Type ID (UUID)"
//	@Success		200	{object}	ActivityTypeResponse
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Router			/activity-types/{id} [get]
func (s *Server) handleGetActivityType(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid activity type ID")
		return
	}

	actType, err := s.queries.GetActivityType(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Activity type not found")
		return
	}

	s.jsonResponse(w, http.StatusOK, toActivityTypeResponse(actType))
}

// handleCreateActivityType creates a new activity type
//
//	@Summary		Create activity type
//	@Description	Creates a new activity type with the specified name, icon, color, and optional custom fields
//	@Tags			activities
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		CreateActivityTypeRequest	true	"Activity type details"
//	@Success		201		{object}	ActivityTypeResponse
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/activity-types [post]
func (s *Server) handleCreateActivityType(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req CreateActivityTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Name == "" {
		s.errorResponse(w, http.StatusBadRequest, "Name is required")
		return
	}
	if strings.EqualFold(req.Name, "Transcript") {
		s.errorResponse(w, http.StatusBadRequest, "Transcript is a reserved activity type")
		return
	}

	// Default custom fields to empty array if not provided
	customFields := req.CustomFields
	if customFields == nil {
		customFields = json.RawMessage("[]")
	}

	actType, err := s.queries.CreateActivityType(ctx, db.CreateActivityTypeParams{
		Name:           req.Name,
		Description:    pgtype.Text{String: req.Description, Valid: req.Description != ""},
		DefaultContent: pgtype.Text{String: req.DefaultContent, Valid: req.DefaultContent != ""},
		CustomFields:   customFields,
		Icon:           pgtype.Text{String: req.Icon, Valid: req.Icon != ""},
		Color:          pgtype.Text{String: req.Color, Valid: req.Color != ""},
		SystemType:     pgtype.Text{},
	})
	if err != nil {
		s.logger.Error("failed to create activity type", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create activity type")
		return
	}

	// Audit log for activity type creation
	user := getUserFromContext(ctx)
	if user != nil {
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionCreate,
			ResourceType: audit.ResourceActivityType,
			ResourceID:   uuidToString(actType.ID),
			ResourceName: req.Name,
			Details:      map[string]interface{}{"name": req.Name, "icon": req.Icon, "color": req.Color},
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusCreated, toActivityTypeResponse(actType))
}

// handleUpdateActivityType updates an existing activity type
//
//	@Summary		Update activity type
//	@Description	Updates an existing activity type's name, description, icon, color, or custom fields
//	@Tags			activities
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Activity Type ID (UUID)"
//	@Param			request	body		UpdateActivityTypeRequest	true	"Updated activity type details"
//	@Success		200		{object}	ActivityTypeResponse
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/activity-types/{id} [put]
func (s *Server) handleUpdateActivityType(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid activity type ID")
		return
	}

	existing, err := s.queries.GetActivityType(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Activity type not found")
		return
	}
	if existing.SystemType.Valid && existing.SystemType.String != "" {
		s.errorResponse(w, http.StatusBadRequest, "System-backed activity types cannot be updated")
		return
	}

	var req UpdateActivityTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Name == "" {
		s.errorResponse(w, http.StatusBadRequest, "Name is required")
		return
	}
	if strings.EqualFold(req.Name, "Transcript") {
		s.errorResponse(w, http.StatusBadRequest, "Transcript is a reserved activity type")
		return
	}

	// Default custom fields to empty array if not provided
	customFields := req.CustomFields
	if customFields == nil {
		customFields = json.RawMessage("[]")
	}

	actType, err := s.queries.UpdateActivityType(ctx, db.UpdateActivityTypeParams{
		ID:             uuid,
		Name:           req.Name,
		Description:    pgtype.Text{String: req.Description, Valid: req.Description != ""},
		DefaultContent: pgtype.Text{String: req.DefaultContent, Valid: req.DefaultContent != ""},
		CustomFields:   customFields,
		Icon:           pgtype.Text{String: req.Icon, Valid: req.Icon != ""},
		Color:          pgtype.Text{String: req.Color, Valid: req.Color != ""},
	})
	if err != nil {
		s.logger.Error("failed to update activity type", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update activity type")
		return
	}

	// Audit log for activity type update
	user := getUserFromContext(ctx)
	if user != nil {
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionUpdate,
			ResourceType: audit.ResourceActivityType,
			ResourceID:   id,
			ResourceName: req.Name,
			Details:      map[string]interface{}{"name": req.Name, "icon": req.Icon, "color": req.Color},
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusOK, toActivityTypeResponse(actType))
}

// handleDeleteActivityType soft-deletes an activity type
//
//	@Summary		Delete activity type
//	@Description	Soft-deletes an activity type by marking it as inactive
//	@Tags			activities
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Activity Type ID (UUID)"
//	@Success		200	{object}	docs.MessageResponse
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/activity-types/{id} [delete]
func (s *Server) handleDeleteActivityType(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid activity type ID")
		return
	}

	// Get the activity type first for audit logging
	actType, err := s.queries.GetActivityType(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Activity type not found")
		return
	}
	if actType.SystemType.Valid && actType.SystemType.String != "" {
		s.errorResponse(w, http.StatusBadRequest, "System-backed activity types cannot be deleted")
		return
	}

	if err := s.queries.DeleteActivityType(ctx, uuid); err != nil {
		s.logger.Error("failed to delete activity type", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete activity type")
		return
	}

	// Audit log for activity type deletion
	user := getUserFromContext(ctx)
	if user != nil {
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionDelete,
			ResourceType: audit.ResourceActivityType,
			ResourceID:   id,
			ResourceName: actType.Name,
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{"message": "Activity type deleted"})
}
