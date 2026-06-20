package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	_ "github.com/solo-io/customer360/internal/api/docs" // swagger docs types
	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/db"
)

// View represents a saved view for the API
type View struct {
	ID          string          `json:"id"`
	EntityType  string          `json:"entityType"`
	Name        string          `json:"name"`
	Description *string         `json:"description,omitempty"`
	IsDefault   bool            `json:"isDefault"`
	Config      json.RawMessage `json:"config"`
	CategoryID  *string         `json:"categoryId,omitempty"`
	GroupBy     *string         `json:"groupBy,omitempty"`
	Icon        *string         `json:"icon,omitempty"`
	Color       *string         `json:"color,omitempty"`
	IsPinned    bool            `json:"isPinned"`
	IsPrivate   bool            `json:"isPrivate"`
	CreatedAt   string          `json:"createdAt"`
	UpdatedAt   string          `json:"updatedAt"`
}

// ViewCategory represents a category for organizing views
type ViewCategory struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Icon         *string `json:"icon,omitempty"`
	Color        *string `json:"color,omitempty"`
	DisplayOrder int     `json:"order"`
	EntityType   string  `json:"entityType"`
	CreatedAt    string  `json:"createdAt"`
	UpdatedAt    string  `json:"updatedAt"`
}

// CreateViewRequest represents a request to create a view
type CreateViewRequest struct {
	EntityType  string          `json:"entityType"`
	Name        string          `json:"name"`
	Description *string         `json:"description,omitempty"`
	IsDefault   bool            `json:"isDefault"`
	Config      json.RawMessage `json:"config"`
	CategoryID  *string         `json:"categoryId,omitempty"`
	GroupBy     *string         `json:"groupBy,omitempty"`
	Icon        *string         `json:"icon,omitempty"`
	Color       *string         `json:"color,omitempty"`
	IsPinned    bool            `json:"isPinned"`
	IsPrivate   bool            `json:"isPrivate"`
}

// UpdateViewRequest represents a request to update a view
type UpdateViewRequest struct {
	Name        string          `json:"name"`
	Description *string         `json:"description,omitempty"`
	Config      json.RawMessage `json:"config"`
	CategoryID  *string         `json:"categoryId,omitempty"`
	GroupBy     *string         `json:"groupBy,omitempty"`
	Icon        *string         `json:"icon,omitempty"`
	Color       *string         `json:"color,omitempty"`
	IsPinned    bool            `json:"isPinned"`
	IsPrivate   *bool           `json:"isPrivate,omitempty"`
}

// DuplicateViewRequest represents a request to duplicate a view
type DuplicateViewRequest struct {
	Name string `json:"name"`
}

// CreateViewCategoryRequest represents a request to create a view category
type CreateViewCategoryRequest struct {
	Name       string  `json:"name"`
	Icon       *string `json:"icon,omitempty"`
	Color      *string `json:"color,omitempty"`
	Order      int     `json:"order"`
	EntityType string  `json:"entityType"`
}

// UpdateViewCategoryRequest represents a request to update a view category
type UpdateViewCategoryRequest struct {
	Name  string  `json:"name"`
	Icon  *string `json:"icon,omitempty"`
	Color *string `json:"color,omitempty"`
}

func ptrToUUID(s *string) pgtype.UUID {
	if s == nil {
		return pgtype.UUID{}
	}
	u, err := parseUUID(*s)
	if err != nil {
		return pgtype.UUID{}
	}
	return u
}

func toAPIView(v db.View) View {
	view := View{
		ID:          uuidToString(v.ID),
		EntityType:  v.EntityType,
		Name:        v.Name,
		Description: textToPtr(v.Description),
		IsDefault:   v.IsDefault.Bool,
		Config:      v.Config,
		CategoryID:  uuidToPtr(v.CategoryID),
		GroupBy:     textToPtr(v.GroupBy),
		Icon:        textToPtr(v.Icon),
		Color:       textToPtr(v.Color),
		IsPinned:    v.IsPinned,
		IsPrivate:   v.IsPrivate,
	}
	if v.CreatedAt.Valid {
		view.CreatedAt = v.CreatedAt.Time.Format(time.RFC3339)
	}
	if v.UpdatedAt.Valid {
		view.UpdatedAt = v.UpdatedAt.Time.Format(time.RFC3339)
	}
	return view
}

// isViewOwner checks if the current user owns the view
func (s *Server) isViewOwner(ctx context.Context, view db.View) bool {
	user := getUserFromContext(ctx)
	if user == nil {
		return false
	}
	dbUser, err := s.queries.GetUserByEmail(ctx, user.Email)
	if err != nil {
		return false
	}
	return view.CreatedByUserID.Valid && uuidToString(view.CreatedByUserID) == uuidToString(dbUser.ID)
}

// getCurrentUserID gets the database user ID for the current authenticated user
func (s *Server) getCurrentUserID(ctx context.Context) pgtype.UUID {
	user := getUserFromContext(ctx)
	if user == nil {
		return pgtype.UUID{}
	}
	dbUser, err := s.queries.GetUserByEmail(ctx, user.Email)
	if err != nil {
		return pgtype.UUID{}
	}
	return dbUser.ID
}

func toAPIViewCategory(c db.ViewCategory) ViewCategory {
	cat := ViewCategory{
		ID:           uuidToString(c.ID),
		Name:         c.Name,
		Icon:         textToPtr(c.Icon),
		Color:        textToPtr(c.Color),
		DisplayOrder: int(c.DisplayOrder),
		EntityType:   c.EntityType,
	}
	if c.CreatedAt.Valid {
		cat.CreatedAt = c.CreatedAt.Time.Format(time.RFC3339)
	}
	if c.UpdatedAt.Valid {
		cat.UpdatedAt = c.UpdatedAt.Time.Format(time.RFC3339)
	}
	return cat
}

// handleListViews lists all views for an entity type (shared views + user's private views)
//
//	@Summary		List views
//	@Description	Lists all views for an entity type, including shared views and the current user's private views
//	@Tags			views
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			entity_type	query		string	true	"Entity type to filter views (e.g., companies, contacts)"
//	@Success		200			{array}		View
//	@Failure		400			{object}	docs.ErrorResponse	"Invalid or missing entity_type parameter"
//	@Failure		401			{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		500			{object}	docs.ErrorResponse	"Server error"
//	@Router			/views [get]
func (s *Server) handleListViews(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	entityType := r.URL.Query().Get("entity_type")

	if entityType == "" {
		s.errorResponse(w, http.StatusBadRequest, "entity_type query parameter is required")
		return
	}

	if !ValidEntityType(entityType) {
		s.errorResponse(w, http.StatusBadRequest, "invalid entity type")
		return
	}

	// Use ListViewsForUser to include user's private views
	userID := s.getCurrentUserID(ctx)
	views, err := s.queries.ListViewsForUser(ctx, db.ListViewsForUserParams{
		EntityType:      entityType,
		CreatedByUserID: userID,
	})
	if err != nil {
		s.logger.Error("failed to list views", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to list views")
		return
	}

	result := make([]View, 0, len(views))
	for _, v := range views {
		result = append(result, toAPIView(v))
	}

	s.jsonResponse(w, http.StatusOK, result)
}

// handleGetView gets a view by ID
//
//	@Summary		Get view
//	@Description	Retrieves a view by its ID. Private views are only accessible by their owner.
//	@Tags			views
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"View ID (UUID)"
//	@Success		200	{object}	View
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid view ID"
//	@Failure		401	{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		404	{object}	docs.ErrorResponse	"View not found"
//	@Router			/views/{id} [get]
func (s *Server) handleGetView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid view ID")
		return
	}

	view, err := s.queries.GetView(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "view not found")
		return
	}

	// Check authorization for private views - return 404 to avoid leaking existence
	if view.IsPrivate && !s.isViewOwner(ctx, view) {
		s.errorResponse(w, http.StatusNotFound, "view not found")
		return
	}

	s.jsonResponse(w, http.StatusOK, toAPIView(view))
}

// handleCreateView creates a new view
//
//	@Summary		Create view
//	@Description	Creates a new saved view. Private views cannot be set as default.
//	@Tags			views
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		CreateViewRequest	true	"View creation request"
//	@Success		201		{object}	View
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid request body or validation error"
//	@Failure		401		{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		500		{object}	docs.ErrorResponse	"Server error"
//	@Router			/views [post]
func (s *Server) handleCreateView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req CreateViewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.EntityType == "" || req.Name == "" {
		s.errorResponse(w, http.StatusBadRequest, "entityType and name are required")
		return
	}

	if !ValidEntityType(req.EntityType) {
		s.errorResponse(w, http.StatusBadRequest, "invalid entity type")
		return
	}

	// Private views cannot be set as default
	if req.IsPrivate && req.IsDefault {
		s.errorResponse(w, http.StatusBadRequest, "private views cannot be set as default")
		return
	}

	// If this view should be default, clear existing default first
	if req.IsDefault {
		if err := s.queries.ClearDefaultView(ctx, req.EntityType); err != nil {
			s.logger.Error("failed to clear default view", "error", err)
		}
	}

	// Get user ID for created_by_user_id
	var createdByUserID pgtype.UUID
	user := getUserFromContext(ctx)
	if user != nil {
		dbUser, err := s.queries.GetUserByEmail(ctx, user.Email)
		if err == nil {
			createdByUserID = dbUser.ID
		}
	}

	view, err := s.queries.CreateView(ctx, db.CreateViewParams{
		EntityType:      req.EntityType,
		Name:            req.Name,
		IsDefault:       pgtype.Bool{Bool: req.IsDefault, Valid: true},
		Config:          req.Config,
		Description:     ptrToText(req.Description),
		CategoryID:      ptrToUUID(req.CategoryID),
		GroupBy:         ptrToText(req.GroupBy),
		Icon:            ptrToText(req.Icon),
		Color:           ptrToText(req.Color),
		IsPinned:        req.IsPinned,
		IsPrivate:       req.IsPrivate,
		CreatedByUserID: createdByUserID,
	})
	if err != nil {
		s.logger.Error("failed to create view", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to create view")
		return
	}

	// Audit log for view creation
	if user != nil {
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionCreate,
			ResourceType: audit.ResourceView,
			ResourceID:   uuidToString(view.ID),
			ResourceName: req.Name,
			Details:      map[string]interface{}{"entityType": req.EntityType, "isPrivate": req.IsPrivate},
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusCreated, toAPIView(view))
}

// handleUpdateView updates a view
//
//	@Summary		Update view
//	@Description	Updates an existing view. Private views can only be modified by their owner.
//	@Tags			views
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string				true	"View ID (UUID)"
//	@Param			request	body		UpdateViewRequest	true	"View update request"
//	@Success		200		{object}	View
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid request body or view ID"
//	@Failure		401		{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		403		{object}	docs.ErrorResponse	"Cannot modify view you do not own"
//	@Failure		404		{object}	docs.ErrorResponse	"View not found"
//	@Failure		500		{object}	docs.ErrorResponse	"Server error"
//	@Router			/views/{id} [put]
func (s *Server) handleUpdateView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid view ID")
		return
	}

	var req UpdateViewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Name == "" {
		s.errorResponse(w, http.StatusBadRequest, "name is required")
		return
	}

	// Get existing view for authorization check
	existingView, err := s.queries.GetView(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "view not found")
		return
	}

	// Check authorization: private views can only be modified by owner
	if existingView.IsPrivate && !s.isViewOwner(ctx, existingView) {
		s.errorResponse(w, http.StatusForbidden, "cannot modify view you do not own")
		return
	}

	// Check authorization: only owner can change privacy setting
	if req.IsPrivate != nil && *req.IsPrivate != existingView.IsPrivate {
		if !s.isViewOwner(ctx, existingView) {
			s.errorResponse(w, http.StatusForbidden, "cannot change privacy of view you do not own")
			return
		}
	}

	// Determine the new privacy value
	newIsPrivate := existingView.IsPrivate
	if req.IsPrivate != nil {
		newIsPrivate = *req.IsPrivate
	}

	view, err := s.queries.UpdateViewFull(ctx, db.UpdateViewFullParams{
		ID:          uuid,
		Name:        req.Name,
		Config:      req.Config,
		Description: ptrToText(req.Description),
		CategoryID:  ptrToUUID(req.CategoryID),
		GroupBy:     ptrToText(req.GroupBy),
		Icon:        ptrToText(req.Icon),
		Color:       ptrToText(req.Color),
		IsPinned:    req.IsPinned,
		IsPrivate:   newIsPrivate,
	})
	if err != nil {
		s.logger.Error("failed to update view", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to update view")
		return
	}

	// Audit log for view update
	user := getUserFromContext(ctx)
	if user != nil {
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionUpdate,
			ResourceType: audit.ResourceView,
			ResourceID:   id,
			ResourceName: req.Name,
			Details:      map[string]interface{}{"isPrivate": newIsPrivate},
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusOK, toAPIView(view))
}

// handleDeleteView deletes a view
//
//	@Summary		Delete view
//	@Description	Deletes a view. Private views can only be deleted by their owner.
//	@Tags			views
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"View ID (UUID)"
//	@Success		200	{object}	docs.MessageResponse
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid view ID"
//	@Failure		401	{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		403	{object}	docs.ErrorResponse	"Cannot delete view you do not own"
//	@Failure		404	{object}	docs.ErrorResponse	"View not found"
//	@Failure		500	{object}	docs.ErrorResponse	"Server error"
//	@Router			/views/{id} [delete]
func (s *Server) handleDeleteView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid view ID")
		return
	}

	// Get view for authorization check and audit log
	view, err := s.queries.GetView(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "view not found")
		return
	}

	// Check authorization: private views can only be deleted by owner
	if view.IsPrivate && !s.isViewOwner(ctx, view) {
		s.errorResponse(w, http.StatusForbidden, "cannot delete view you do not own")
		return
	}

	if err := s.queries.DeleteView(ctx, uuid); err != nil {
		s.logger.Error("failed to delete view", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to delete view")
		return
	}

	// Audit log for view deletion
	user := getUserFromContext(ctx)
	if user != nil {
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionDelete,
			ResourceType: audit.ResourceView,
			ResourceID:   id,
			ResourceName: view.Name,
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{"message": "view deleted"})
}

// handleDuplicateView duplicates a view with a new name
//
//	@Summary		Duplicate view
//	@Description	Creates a copy of an existing view with a new name. The duplicate is created as a shared (non-private) view.
//	@Tags			views
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string					true	"View ID to duplicate (UUID)"
//	@Param			request	body		DuplicateViewRequest	true	"Duplicate view request with new name"
//	@Success		201		{object}	View
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid request body or view ID"
//	@Failure		401		{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		404		{object}	docs.ErrorResponse	"View not found"
//	@Failure		500		{object}	docs.ErrorResponse	"Server error"
//	@Router			/views/{id}/duplicate [post]
func (s *Server) handleDuplicateView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid view ID")
		return
	}

	var req DuplicateViewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Name == "" {
		s.errorResponse(w, http.StatusBadRequest, "name is required")
		return
	}

	// Get existing view
	existingView, err := s.queries.GetView(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "view not found")
		return
	}

	// Get user ID for created_by_user_id
	var createdByUserID pgtype.UUID
	user := getUserFromContext(ctx)
	if user != nil {
		dbUser, err := s.queries.GetUserByEmail(ctx, user.Email)
		if err == nil {
			createdByUserID = dbUser.ID
		}
	}

	// Create new view with same config but new name
	newView, err := s.queries.CreateView(ctx, db.CreateViewParams{
		EntityType:      existingView.EntityType,
		Name:            req.Name,
		IsDefault:       pgtype.Bool{Bool: false, Valid: true},
		Config:          existingView.Config,
		Description:     existingView.Description,
		CategoryID:      existingView.CategoryID,
		GroupBy:         existingView.GroupBy,
		Icon:            existingView.Icon,
		Color:           existingView.Color,
		IsPinned:        false,
		IsPrivate:       false, // Duplicated views are shared by default
		CreatedByUserID: createdByUserID,
	})
	if err != nil {
		s.logger.Error("failed to duplicate view", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to duplicate view")
		return
	}

	// Audit log for view duplication
	if user != nil {
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionDuplicate,
			ResourceType: audit.ResourceView,
			ResourceID:   uuidToString(newView.ID),
			ResourceName: req.Name,
			Details:      map[string]interface{}{"sourceViewId": id},
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusCreated, toAPIView(newView))
}

// handleSetDefaultView sets a view as the default for its entity type
//
//	@Summary		Set default view
//	@Description	Sets a view as the default for its entity type. Private views cannot be set as default.
//	@Tags			views
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"View ID (UUID)"
//	@Success		200	{object}	View
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid view ID"
//	@Failure		401	{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		403	{object}	docs.ErrorResponse	"Cannot set private view as default"
//	@Failure		404	{object}	docs.ErrorResponse	"View not found"
//	@Failure		500	{object}	docs.ErrorResponse	"Server error"
//	@Router			/views/{id}/set-default [post]
func (s *Server) handleSetDefaultView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid view ID")
		return
	}

	// Get the view to find its entity type
	view, err := s.queries.GetView(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "view not found")
		return
	}

	// Private views cannot be set as default
	if view.IsPrivate {
		s.errorResponse(w, http.StatusForbidden, "cannot set private view as default")
		return
	}

	// Clear existing default
	if err := s.queries.ClearDefaultView(ctx, view.EntityType); err != nil {
		s.logger.Error("failed to clear default view", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to set default view")
		return
	}

	// Set new default
	if err := s.queries.SetViewAsDefault(ctx, uuid); err != nil {
		s.logger.Error("failed to set default view", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to set default view")
		return
	}

	// Return updated view
	updatedView, err := s.queries.GetView(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch updated view")
		return
	}

	// Audit log for setting default view
	user := getUserFromContext(ctx)
	if user != nil {
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionSetDefault,
			ResourceType: audit.ResourceView,
			ResourceID:   id,
			ResourceName: updatedView.Name,
			Details:      map[string]interface{}{"entityType": updatedView.EntityType},
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusOK, toAPIView(updatedView))
}

// handleGetDefaultView gets the default view for an entity type
//
//	@Summary		Get default view
//	@Description	Retrieves the default saved view for a specific entity type
//	@Tags			entities
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			type	path		string				true	"Entity type (companies, end_users, opportunities, assets, tasks)"
//	@Success		200		{object}	View
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid entity type"
//	@Failure		401		{object}	docs.ErrorResponse	"Unauthorized"
//	@Failure		404		{object}	docs.ErrorResponse	"No default view found"
//	@Router			/entities/{type}/default-view [get]
func (s *Server) handleGetDefaultView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	entityType := r.PathValue("type")

	if !ValidEntityType(entityType) {
		s.errorResponse(w, http.StatusBadRequest, "invalid entity type")
		return
	}

	view, err := s.queries.GetDefaultView(ctx, entityType)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "no default view found")
		return
	}

	s.jsonResponse(w, http.StatusOK, toAPIView(view))
}

// ============================================
// View Category Handlers
// ============================================

// handleListViewCategories lists all view categories for an entity type
//
//	@Summary		List view categories
//	@Description	Lists all view categories for an entity type, ordered by display order
//	@Tags			views
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			entity_type	query		string	true	"Entity type to filter categories (e.g., companies, contacts)"
//	@Success		200			{array}		ViewCategory
//	@Failure		400			{object}	docs.ErrorResponse	"Invalid or missing entity_type parameter"
//	@Failure		401			{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		500			{object}	docs.ErrorResponse	"Server error"
//	@Router			/view-categories [get]
func (s *Server) handleListViewCategories(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	entityType := r.URL.Query().Get("entity_type")

	if entityType == "" {
		s.errorResponse(w, http.StatusBadRequest, "entity_type query parameter is required")
		return
	}

	if !ValidEntityType(entityType) {
		s.errorResponse(w, http.StatusBadRequest, "invalid entity type")
		return
	}

	categories, err := s.queries.ListViewCategories(ctx, entityType)
	if err != nil {
		s.logger.Error("failed to list view categories", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to list view categories")
		return
	}

	result := make([]ViewCategory, 0, len(categories))
	for _, c := range categories {
		result = append(result, toAPIViewCategory(c))
	}

	s.jsonResponse(w, http.StatusOK, result)
}

// handleGetViewCategory gets a view category by ID
//
//	@Summary		Get view category
//	@Description	Retrieves a view category by its ID
//	@Tags			views
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Category ID (UUID)"
//	@Success		200	{object}	ViewCategory
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid category ID"
//	@Failure		401	{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		404	{object}	docs.ErrorResponse	"Category not found"
//	@Router			/view-categories/{id} [get]
func (s *Server) handleGetViewCategory(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid category ID")
		return
	}

	category, err := s.queries.GetViewCategory(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "category not found")
		return
	}

	s.jsonResponse(w, http.StatusOK, toAPIViewCategory(category))
}

// handleCreateViewCategory creates a new view category
//
//	@Summary		Create view category
//	@Description	Creates a new view category for organizing views
//	@Tags			views
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		CreateViewCategoryRequest	true	"Category creation request"
//	@Success		201		{object}	ViewCategory
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid request body or validation error"
//	@Failure		401		{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		500		{object}	docs.ErrorResponse	"Server error"
//	@Router			/view-categories [post]
func (s *Server) handleCreateViewCategory(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req CreateViewCategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Name == "" {
		s.errorResponse(w, http.StatusBadRequest, "name is required")
		return
	}

	if req.EntityType == "" {
		s.errorResponse(w, http.StatusBadRequest, "entityType is required")
		return
	}

	if !ValidEntityType(req.EntityType) {
		s.errorResponse(w, http.StatusBadRequest, "invalid entity type")
		return
	}

	category, err := s.queries.CreateViewCategory(ctx, db.CreateViewCategoryParams{
		Name:         req.Name,
		Icon:         ptrToText(req.Icon),
		Color:        ptrToText(req.Color),
		DisplayOrder: int32(req.Order),
		EntityType:   req.EntityType,
	})
	if err != nil {
		s.logger.Error("failed to create view category", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to create view category")
		return
	}

	s.jsonResponse(w, http.StatusCreated, toAPIViewCategory(category))
}

// handleUpdateViewCategory updates a view category
//
//	@Summary		Update view category
//	@Description	Updates an existing view category
//	@Tags			views
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Category ID (UUID)"
//	@Param			request	body		UpdateViewCategoryRequest	true	"Category update request"
//	@Success		200		{object}	ViewCategory
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid request body or category ID"
//	@Failure		401		{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		500		{object}	docs.ErrorResponse	"Server error"
//	@Router			/view-categories/{id} [put]
func (s *Server) handleUpdateViewCategory(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid category ID")
		return
	}

	var req UpdateViewCategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Name == "" {
		s.errorResponse(w, http.StatusBadRequest, "name is required")
		return
	}

	category, err := s.queries.UpdateViewCategory(ctx, db.UpdateViewCategoryParams{
		ID:    uuid,
		Name:  req.Name,
		Icon:  ptrToText(req.Icon),
		Color: ptrToText(req.Color),
	})
	if err != nil {
		s.logger.Error("failed to update view category", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to update view category")
		return
	}

	s.jsonResponse(w, http.StatusOK, toAPIViewCategory(category))
}

// handleDeleteViewCategory deletes a view category
//
//	@Summary		Delete view category
//	@Description	Deletes a view category
//	@Tags			views
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Category ID (UUID)"
//	@Success		200	{object}	docs.MessageResponse
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid category ID"
//	@Failure		401	{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		500	{object}	docs.ErrorResponse	"Server error"
//	@Router			/view-categories/{id} [delete]
func (s *Server) handleDeleteViewCategory(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid category ID")
		return
	}

	if err := s.queries.DeleteViewCategory(ctx, uuid); err != nil {
		s.logger.Error("failed to delete view category", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to delete view category")
		return
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{"message": "category deleted"})
}

// ReorderViewCategoriesRequest represents a request to reorder view categories
type ReorderViewCategoriesRequest struct {
	Categories []CategoryOrderItem `json:"categories"`
}

// CategoryOrderItem represents a category with its new order
type CategoryOrderItem struct {
	ID    string `json:"id"`
	Order int    `json:"order"`
}

// handleReorderViewCategories updates the display order of multiple categories
//
//	@Summary		Reorder view categories
//	@Description	Updates the display order of multiple view categories at once
//	@Tags			views
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		ReorderViewCategoriesRequest	true	"Reorder request with category IDs and new orders"
//	@Success		200		{object}	docs.MessageResponse
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid request body"
//	@Failure		401		{object}	docs.ErrorResponse	"Not authenticated"
//	@Router			/view-categories/reorder [post]
func (s *Server) handleReorderViewCategories(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req ReorderViewCategoriesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if len(req.Categories) == 0 {
		s.errorResponse(w, http.StatusBadRequest, "categories are required")
		return
	}

	// Update each category's order
	for _, item := range req.Categories {
		uuid, err := parseUUID(item.ID)
		if err != nil {
			s.logger.Warn("invalid category ID in reorder request", "id", item.ID)
			continue
		}

		if err := s.queries.UpdateViewCategoryOrder(ctx, db.UpdateViewCategoryOrderParams{
			ID:           uuid,
			DisplayOrder: int32(item.Order),
		}); err != nil {
			s.logger.Error("failed to update category order", "error", err, "id", item.ID)
			continue
		}
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{"message": "categories reordered"})
}
