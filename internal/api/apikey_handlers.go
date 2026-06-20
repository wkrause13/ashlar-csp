package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
)

// Swagger type references for documentation
var (
	_ docs.ErrorResponse
	_ docs.MessageResponse
)

// APIKeyResponse represents an API key in responses
type APIKeyResponse struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Role         string  `json:"role"`
	Key          *string `json:"key,omitempty"` // Only included on creation or when viewing
	CreatorID    string  `json:"creatorId"`
	CreatorEmail string  `json:"creatorEmail"`
	CreatorName  string  `json:"creatorName,omitempty"`
	ExpiresAt    *string `json:"expiresAt,omitempty"`
	CreatedAt    string  `json:"createdAt"`
	LastUsedAt   *string `json:"lastUsedAt,omitempty"`
}

// CreateAPIKeyRequest represents the request to create an API key
type CreateAPIKeyRequest struct {
	Name      string  `json:"name"`
	Role      string  `json:"role"`                // "admin" or "user"
	ExpiresAt *string `json:"expiresAt,omitempty"` // ISO 8601 timestamp, optional
}

// handleAdminListAPIKeys lists all API keys (admin only)
//
//	@Summary		List all API keys
//	@Description	Returns a paginated list of all API keys in the system. Requires admin role.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			limit	query		int	false	"Maximum number of results (1-100, default 50)"
//	@Param			offset	query		int	false	"Number of results to skip (default 0)"
//	@Success		200		{object}	object{keys=[]APIKeyResponse,total=int64,limit=int,offset=int}
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		403		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/admin/api-keys [get]
func (s *Server) handleAdminListAPIKeys(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()

	// Parse pagination
	limit := 50
	offset := 0
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	// List API keys
	keys, err := s.queries.ListAllAPIKeys(ctx, db.ListAllAPIKeysParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		s.logger.Error("failed to list API keys", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list API keys")
		return
	}

	totalCount, _ := s.queries.CountAPIKeys(ctx)

	response := make([]APIKeyResponse, len(keys))
	for i, key := range keys {
		response[i] = APIKeyResponse{
			ID:           formatUUID(key.ID.Bytes),
			Name:         key.Name,
			Role:         key.Role,
			CreatorID:    formatUUID(key.CreatedByUserID.Bytes),
			CreatorEmail: key.CreatorEmail,
			CreatedAt:    key.CreatedAt.Time.Format(time.RFC3339),
		}
		if key.CreatorName.Valid {
			response[i].CreatorName = key.CreatorName.String
		}
		if key.ExpiresAt.Valid {
			exp := key.ExpiresAt.Time.Format(time.RFC3339)
			response[i].ExpiresAt = &exp
		}
		if key.LastUsedAt.Valid {
			last := key.LastUsedAt.Time.Format(time.RFC3339)
			response[i].LastUsedAt = &last
		}
	}

	s.jsonResponse(w, http.StatusOK, map[string]interface{}{
		"keys":   response,
		"total":  totalCount,
		"limit":  limit,
		"offset": offset,
	})
}

// handleAdminCreateAPIKey creates a new API key (admin only - can create admin or user keys)
//
//	@Summary		Create API key (admin)
//	@Description	Creates a new API key with specified role. Admins can create keys with admin or user role. The raw key is only returned in this response.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		CreateAPIKeyRequest	true	"API key creation parameters"
//	@Success		201		{object}	APIKeyResponse
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		403		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/admin/api-keys [post]
func (s *Server) handleAdminCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()
	currentUser := getUserFromContext(ctx)

	var req CreateAPIKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Name == "" {
		s.errorResponse(w, http.StatusBadRequest, "Name is required")
		return
	}

	// Validate role
	if req.Role != "admin" && req.Role != "user" {
		s.errorResponse(w, http.StatusBadRequest, "Role must be 'admin' or 'user'")
		return
	}

	response, rawKey, err := s.createAPIKey(w, r, currentUser, req)
	if err != nil {
		return // Error already sent
	}
	response.Key = &rawKey

	s.jsonResponse(w, http.StatusCreated, response)
}

// handleAdminGetAPIKey gets an API key by ID with decrypted key (admin only)
//
//	@Summary		Get API key
//	@Description	Retrieves an API key by ID including the decrypted key value. Requires admin role.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"API key UUID"
//	@Success		200	{object}	APIKeyResponse
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		403	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/admin/api-keys/{id} [get]
func (s *Server) handleAdminGetAPIKey(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()
	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "API key ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid API key ID")
		return
	}

	apiKey, err := s.queries.GetAPIKeyByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "API key not found")
		return
	}

	// Decrypt the key for viewing
	decryptedKey, err := auth.DecryptAPIKey(apiKey.EncryptedKey, s.authConfig.JWTSecret)
	if err != nil {
		s.logger.Error("failed to decrypt API key", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to decrypt API key")
		return
	}

	response := APIKeyResponse{
		ID:           formatUUID(apiKey.ID.Bytes),
		Name:         apiKey.Name,
		Role:         apiKey.Role,
		Key:          &decryptedKey,
		CreatorID:    formatUUID(apiKey.CreatedByUserID.Bytes),
		CreatorEmail: apiKey.CreatorEmail,
		CreatedAt:    apiKey.CreatedAt.Time.Format(time.RFC3339),
	}
	if apiKey.CreatorName.Valid {
		response.CreatorName = apiKey.CreatorName.String
	}
	if apiKey.ExpiresAt.Valid {
		exp := apiKey.ExpiresAt.Time.Format(time.RFC3339)
		response.ExpiresAt = &exp
	}
	if apiKey.LastUsedAt.Valid {
		last := apiKey.LastUsedAt.Time.Format(time.RFC3339)
		response.LastUsedAt = &last
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleAdminRevokeAPIKey revokes an API key (admin only)
//
//	@Summary		Revoke API key
//	@Description	Revokes an API key, preventing further use. This action cannot be undone. Requires admin role.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"API key UUID"
//	@Success		200	{object}	docs.MessageResponse
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		403	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/admin/api-keys/{id} [delete]
func (s *Server) handleAdminRevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()
	currentUser := getUserFromContext(ctx)

	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "API key ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid API key ID")
		return
	}

	// Get the key first for audit logging
	apiKey, err := s.queries.GetAPIKeyByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "API key not found")
		return
	}

	// Revoke the key
	err = s.queries.RevokeAPIKey(ctx, id)
	if err != nil {
		s.logger.Error("failed to revoke API key", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to revoke API key")
		return
	}

	// Audit log
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    currentUser.Email,
		UserName:     currentUser.Name,
		Action:       audit.ActionDelete,
		ResourceType: "api_key",
		ResourceID:   idStr,
		ResourceName: apiKey.Name,
		Details: map[string]interface{}{
			"keyRole":      apiKey.Role,
			"creatorEmail": apiKey.CreatorEmail,
		},
		Request: r,
	})

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"message": "API key revoked successfully",
	})
}

// ============================================
// User self-service API key endpoints
// ============================================

// handleListMyAPIKeys lists the current user's API keys
//
//	@Summary		List my API keys
//	@Description	Returns a list of API keys created by the current user.
//	@Tags			api-keys
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200		{object}	object{keys=[]APIKeyResponse,total=int64}
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/api-keys [get]
func (s *Server) handleListMyAPIKeys(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	currentUser := getUserFromContext(ctx)
	if currentUser == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	// Look up user ID from database
	dbUser, err := s.queries.GetUserByEmail(ctx, currentUser.Email)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "Failed to look up user")
		return
	}
	userID := dbUser.ID

	keys, err := s.queries.ListAPIKeysByUser(ctx, userID)
	if err != nil {
		s.logger.Error("failed to list API keys", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list API keys")
		return
	}

	totalCount, _ := s.queries.CountAPIKeysByUser(ctx, userID)

	response := make([]APIKeyResponse, len(keys))
	for i, key := range keys {
		response[i] = APIKeyResponse{
			ID:           formatUUID(key.ID.Bytes),
			Name:         key.Name,
			Role:         key.Role,
			CreatorID:    formatUUID(key.CreatedByUserID.Bytes),
			CreatorEmail: key.CreatorEmail,
			CreatedAt:    key.CreatedAt.Time.Format(time.RFC3339),
		}
		if key.CreatorName.Valid {
			response[i].CreatorName = key.CreatorName.String
		}
		if key.ExpiresAt.Valid {
			exp := key.ExpiresAt.Time.Format(time.RFC3339)
			response[i].ExpiresAt = &exp
		}
		if key.LastUsedAt.Valid {
			last := key.LastUsedAt.Time.Format(time.RFC3339)
			response[i].LastUsedAt = &last
		}
	}

	s.jsonResponse(w, http.StatusOK, map[string]interface{}{
		"keys":  response,
		"total": totalCount,
	})
}

// handleCreateMyAPIKey creates an API key for the current user (user role only)
//
//	@Summary		Create my API key
//	@Description	Creates a new API key for the current user. Non-admin users can only create keys with 'user' role. Admin users can create keys with any role.
//	@Tags			api-keys
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		CreateAPIKeyRequest	true	"API key creation parameters"
//	@Success		201		{object}	APIKeyResponse
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		403		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/api-keys [post]
func (s *Server) handleCreateMyAPIKey(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	currentUser := getUserFromContext(ctx)
	if currentUser == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req CreateAPIKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Name == "" {
		s.errorResponse(w, http.StatusBadRequest, "Name is required")
		return
	}

	// Default to "user" role if not specified
	if req.Role == "" {
		req.Role = "user"
	}

	// Validate role
	if req.Role != "admin" && req.Role != "user" {
		s.errorResponse(w, http.StatusBadRequest, "Role must be 'admin' or 'user'")
		return
	}

	// Non-admins can only create user-role keys
	if req.Role == "admin" && currentUser.Role != "admin" {
		s.errorResponse(w, http.StatusForbidden, "Only admins can create admin-role API keys")
		return
	}

	response, rawKey, err := s.createAPIKey(w, r, currentUser, req)
	if err != nil {
		return // Error already sent
	}
	response.Key = &rawKey

	s.jsonResponse(w, http.StatusCreated, response)
}

// handleGetMyAPIKey gets one of the current user's API keys
//
//	@Summary		Get my API key
//	@Description	Retrieves one of the current user's API keys by ID including the decrypted key value.
//	@Tags			api-keys
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"API key UUID"
//	@Success		200	{object}	APIKeyResponse
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		403	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/api-keys/{id} [get]
func (s *Server) handleGetMyAPIKey(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	currentUser := getUserFromContext(ctx)
	if currentUser == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "API key ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid API key ID")
		return
	}

	apiKey, err := s.queries.GetAPIKeyByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "API key not found")
		return
	}

	// Look up user ID from database for ownership check
	dbUser, err := s.queries.GetUserByEmail(ctx, currentUser.Email)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "Failed to look up user")
		return
	}

	// Verify ownership
	if formatUUID(apiKey.CreatedByUserID.Bytes) != formatUUID(dbUser.ID.Bytes) {
		s.errorResponse(w, http.StatusForbidden, "You can only view your own API keys")
		return
	}

	// Decrypt the key for viewing
	decryptedKey, err := auth.DecryptAPIKey(apiKey.EncryptedKey, s.authConfig.JWTSecret)
	if err != nil {
		s.logger.Error("failed to decrypt API key", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to decrypt API key")
		return
	}

	response := APIKeyResponse{
		ID:           formatUUID(apiKey.ID.Bytes),
		Name:         apiKey.Name,
		Role:         apiKey.Role,
		Key:          &decryptedKey,
		CreatorID:    formatUUID(apiKey.CreatedByUserID.Bytes),
		CreatorEmail: apiKey.CreatorEmail,
		CreatedAt:    apiKey.CreatedAt.Time.Format(time.RFC3339),
	}
	if apiKey.CreatorName.Valid {
		response.CreatorName = apiKey.CreatorName.String
	}
	if apiKey.ExpiresAt.Valid {
		exp := apiKey.ExpiresAt.Time.Format(time.RFC3339)
		response.ExpiresAt = &exp
	}
	if apiKey.LastUsedAt.Valid {
		last := apiKey.LastUsedAt.Time.Format(time.RFC3339)
		response.LastUsedAt = &last
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleRevokeMyAPIKey revokes one of the current user's API keys
//
//	@Summary		Revoke my API key
//	@Description	Revokes one of the current user's API keys. This action cannot be undone.
//	@Tags			api-keys
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"API key UUID"
//	@Success		200	{object}	docs.MessageResponse
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		403	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/api-keys/{id} [delete]
func (s *Server) handleRevokeMyAPIKey(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	currentUser := getUserFromContext(ctx)
	if currentUser == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "API key ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid API key ID")
		return
	}

	// Look up user ID from database
	dbUser, err := s.queries.GetUserByEmail(ctx, currentUser.Email)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "Failed to look up user")
		return
	}
	userID := dbUser.ID

	// Get the key first for audit logging and ownership verification
	apiKey, err := s.queries.GetAPIKeyByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "API key not found")
		return
	}

	// Verify ownership
	if formatUUID(apiKey.CreatedByUserID.Bytes) != formatUUID(userID.Bytes) {
		s.errorResponse(w, http.StatusForbidden, "You can only revoke your own API keys")
		return
	}

	// Revoke the key (only if owned by user)
	err = s.queries.RevokeAPIKeyByUser(ctx, db.RevokeAPIKeyByUserParams{
		ID:              id,
		CreatedByUserID: userID,
	})
	if err != nil {
		s.logger.Error("failed to revoke API key", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to revoke API key")
		return
	}

	// Audit log
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    currentUser.Email,
		UserName:     currentUser.Name,
		Action:       audit.ActionDelete,
		ResourceType: "api_key",
		ResourceID:   idStr,
		ResourceName: apiKey.Name,
		Details: map[string]interface{}{
			"keyRole":     apiKey.Role,
			"selfService": true,
		},
		Request: r,
	})

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"message": "API key revoked successfully",
	})
}

// createAPIKey is a helper function to create an API key
func (s *Server) createAPIKey(w http.ResponseWriter, r *http.Request, currentUser *auth.User, req CreateAPIKeyRequest) (*APIKeyResponse, string, error) {
	ctx := r.Context()

	// Look up user ID from database
	dbUser, err := s.queries.GetUserByEmail(ctx, currentUser.Email)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "Failed to look up user")
		return nil, "", err
	}
	userID := dbUser.ID

	// Generate API key
	rawKey, keyHash, err := auth.GenerateAPIKey()
	if err != nil {
		s.logger.Error("failed to generate API key", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to generate API key")
		return nil, "", err
	}

	// Encrypt the key for storage
	if s.authConfig == nil || s.authConfig.JWTSecret == "" {
		s.errorResponse(w, http.StatusInternalServerError, "Encryption not configured")
		return nil, "", err
	}

	encryptedKey, err := auth.EncryptAPIKey(rawKey, s.authConfig.JWTSecret)
	if err != nil {
		s.logger.Error("failed to encrypt API key", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to encrypt API key")
		return nil, "", err
	}

	// Parse expiration if provided
	var expiresAt pgtype.Timestamptz
	if req.ExpiresAt != nil && *req.ExpiresAt != "" {
		t, err := time.Parse(time.RFC3339, *req.ExpiresAt)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "Invalid expiration date format (use RFC3339)")
			return nil, "", err
		}
		expiresAt = pgtype.Timestamptz{Time: t, Valid: true}
	}

	// Create API key record
	apiKey, err := s.queries.CreateAPIKey(ctx, db.CreateAPIKeyParams{
		CreatedByUserID: userID,
		Name:            req.Name,
		Role:            req.Role,
		KeyHash:         keyHash,
		EncryptedKey:    encryptedKey,
		ExpiresAt:       expiresAt,
		UserAgent:       pgtype.Text{String: r.UserAgent(), Valid: true},
		IpAddress:       pgtype.Text{String: getClientIP(r), Valid: true},
	})
	if err != nil {
		s.logger.Error("failed to create API key", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create API key")
		return nil, "", err
	}

	// Audit log
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    currentUser.Email,
		UserName:     currentUser.Name,
		Action:       audit.ActionCreate,
		ResourceType: "api_key",
		ResourceID:   formatUUID(apiKey.ID.Bytes),
		ResourceName: req.Name,
		Details: map[string]interface{}{
			"keyRole": req.Role,
		},
		Request: r,
	})

	response := &APIKeyResponse{
		ID:           formatUUID(apiKey.ID.Bytes),
		Name:         apiKey.Name,
		Role:         apiKey.Role,
		CreatorID:    formatUUID(apiKey.CreatedByUserID.Bytes),
		CreatorEmail: currentUser.Email,
		CreatorName:  currentUser.Name,
		CreatedAt:    apiKey.CreatedAt.Time.Format(time.RFC3339),
	}
	if apiKey.ExpiresAt.Valid {
		exp := apiKey.ExpiresAt.Time.Format(time.RFC3339)
		response.ExpiresAt = &exp
	}

	return response, rawKey, nil
}
