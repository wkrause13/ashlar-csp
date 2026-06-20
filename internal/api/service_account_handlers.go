package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/google"
)

// ---------------------------------------------------------------------------
// Request / Response types
// ---------------------------------------------------------------------------

// ServiceAccountResponse is the API response for a service account.
type ServiceAccountResponse struct {
	ID              string `json:"id"`
	Email           string `json:"email"`
	IsActive        bool   `json:"isActive"`
	TokenExpiry     string `json:"tokenExpiry"`
	CreatedByUserID string `json:"createdByUserId"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
	CampaignCount   *int64 `json:"campaignCount,omitempty"`
}

// ServiceAccountUserResponse is a user with access to a service account.
type ServiceAccountUserResponse struct {
	ID              string `json:"id"`
	UserID          string `json:"userId"`
	UserEmail       string `json:"userEmail"`
	UserName        string `json:"userName"`
	GrantedByUserID string `json:"grantedByUserId"`
	GrantedByEmail  string `json:"grantedByEmail"`
	GrantedByName   string `json:"grantedByName"`
	GrantedAt       string `json:"grantedAt"`
}

// ServiceAccountDetailResponse includes the service account and its users.
type ServiceAccountDetailResponse struct {
	ServiceAccountResponse
	Users []ServiceAccountUserResponse `json:"users"`
}

// ConnectServiceAccountRequest is the request to connect a new service account.
type ConnectServiceAccountRequest struct {
	Code string `json:"code"`
}

// GrantServiceAccountAccessRequest is the request to grant user access.
type GrantServiceAccountAccessRequest struct {
	UserIDs []string `json:"userIds"`
}

// UpdateServiceAccountRequest is the request to update a service account.
type UpdateServiceAccountRequest struct {
	IsActive *bool `json:"isActive,omitempty"`
}

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

// handleGetServiceAccountAuthURL returns the OAuth URL for connecting a service account.
//
//	@Summary		Get service account OAuth URL
//	@Description	Returns the Google OAuth URL for connecting a service account (admin only)
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{object}	object{auth_url=string}
//	@Failure		403	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/admin/service-accounts/auth-url [get]
func (s *Server) handleGetServiceAccountAuthURL(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	if s.googleIntegrationOAuthClient == nil {
		s.errorResponse(w, http.StatusInternalServerError, "Google OAuth not configured")
		return
	}

	// Use a distinct state for service account OAuth
	state := "customer360-service-account"

	// Only need gmail.send scope for service accounts
	scopes := []string{
		google.ScopeGmailSend,
		google.ScopeUserInfoEmail,
		google.ScopeUserInfoProfile,
	}

	authURL := s.googleIntegrationOAuthClient.GetAuthURL(state, scopes)

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"auth_url": authURL,
	})
}

// handleConnectServiceAccount exchanges an OAuth code and creates a service account.
//
//	@Summary		Connect service account
//	@Description	Exchanges OAuth code for tokens and creates a service account (admin only)
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		ConnectServiceAccountRequest	true	"OAuth code"
//	@Success		201		{object}	ServiceAccountResponse
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		403		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/admin/service-accounts/connect [post]
func (s *Server) handleConnectServiceAccount(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	if s.googleIntegrationOAuthClient == nil {
		s.errorResponse(w, http.StatusInternalServerError, "Google OAuth not configured")
		return
	}

	var req ConnectServiceAccountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Code == "" {
		s.errorResponse(w, http.StatusBadRequest, "Authorization code is required")
		return
	}

	ctx := r.Context()
	user := getUserFromContext(ctx)

	// Exchange code for tokens
	tokenResp, err := s.googleIntegrationOAuthClient.ExchangeCode(ctx, req.Code)
	if err != nil {
		s.logger.Error("failed to exchange code for tokens", "error", err)
		s.errorResponse(w, http.StatusBadRequest, "Failed to exchange authorization code: "+err.Error())
		return
	}

	if tokenResp.RefreshToken == "" {
		s.errorResponse(w, http.StatusBadRequest, "No refresh token received. Please revoke access at https://myaccount.google.com/permissions and try again.")
		return
	}

	// Get user info to determine the email
	userInfo, err := s.googleIntegrationOAuthClient.GetUserInfo(ctx, tokenResp.AccessToken)
	if err != nil {
		s.logger.Error("failed to get user info", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get account info")
		return
	}

	// Check if service account already exists
	existing, err := s.queries.GetServiceAccountByEmail(ctx, userInfo.Email)
	if err == nil && existing.ID.Valid {
		// Update existing account
		expiry := google.CalculateExpiry(tokenResp.ExpiresIn)
		updated, err := s.queries.UpdateServiceAccountTokens(ctx, db.UpdateServiceAccountTokensParams{
			ID:           existing.ID,
			AccessToken:  tokenResp.AccessToken,
			TokenExpiry:  pgtype.Timestamptz{Time: expiry, Valid: true},
			RefreshToken: tokenResp.RefreshToken,
		})
		if err != nil {
			s.logger.Error("failed to update service account tokens", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to update service account")
			return
		}

		s.logger.Info("updated service account tokens", "email", userInfo.Email)
		s.jsonResponse(w, http.StatusOK, toAPIServiceAccount(updated))
		return
	}

	// Get admin's user ID
	dbUser, err := s.queries.GetUserByEmail(ctx, user.Email)
	if err != nil {
		s.logger.Error("failed to get admin user", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to resolve user")
		return
	}

	// Create new service account
	expiry := google.CalculateExpiry(tokenResp.ExpiresIn)
	account, err := s.queries.CreateServiceAccount(ctx, db.CreateServiceAccountParams{
		Email:           userInfo.Email,
		AccessToken:     tokenResp.AccessToken,
		RefreshToken:    tokenResp.RefreshToken,
		TokenExpiry:     pgtype.Timestamptz{Time: expiry, Valid: true},
		CreatedByUserID: dbUser.ID,
	})
	if err != nil {
		s.logger.Error("failed to create service account", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create service account")
		return
	}

	// Audit log
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    user.Email,
		UserName:     user.Name,
		Action:       audit.ActionConnect,
		ResourceType: "service_account",
		ResourceID:   uuidToString(account.ID),
		ResourceName: account.Email,
		Details:      map[string]interface{}{"email": account.Email},
		Request:      r,
	})

	s.logger.Info("created service account", "email", userInfo.Email, "id", uuidToString(account.ID))
	s.jsonResponse(w, http.StatusCreated, toAPIServiceAccount(account))
}

// handleListServiceAccounts lists all service accounts (admin only).
//
//	@Summary		List service accounts
//	@Description	Returns all service accounts (admin only)
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{array}		ServiceAccountResponse
//	@Failure		403	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/admin/service-accounts [get]
func (s *Server) handleListServiceAccounts(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()

	accounts, err := s.queries.ListServiceAccounts(ctx)
	if err != nil {
		s.logger.Error("failed to list service accounts", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list service accounts")
		return
	}

	result := make([]ServiceAccountResponse, 0, len(accounts))
	for _, a := range accounts {
		resp := toAPIServiceAccount(a)
		// Get campaign count
		count, err := s.queries.CountServiceAccountCampaigns(ctx, a.ID)
		if err == nil {
			resp.CampaignCount = &count
		}
		result = append(result, resp)
	}

	s.jsonResponse(w, http.StatusOK, result)
}

// handleGetServiceAccount returns a specific service account with users (admin only).
//
//	@Summary		Get service account
//	@Description	Returns a service account with its authorized users (admin only)
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Service account ID"
//	@Success		200	{object}	ServiceAccountDetailResponse
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		403	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/admin/service-accounts/{id} [get]
func (s *Server) handleGetServiceAccount(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "Service account ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid service account ID")
		return
	}

	ctx := r.Context()

	account, err := s.queries.GetServiceAccountByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "Service account not found")
			return
		}
		s.logger.Error("failed to get service account", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get service account")
		return
	}

	users, err := s.queries.ListServiceAccountUsers(ctx, id)
	if err != nil {
		s.logger.Error("failed to list service account users", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get users")
		return
	}

	resp := ServiceAccountDetailResponse{
		ServiceAccountResponse: toAPIServiceAccount(account),
		Users:                  make([]ServiceAccountUserResponse, 0, len(users)),
	}

	for _, u := range users {
		resp.Users = append(resp.Users, ServiceAccountUserResponse{
			ID:              uuidToString(u.ID),
			UserID:          uuidToString(u.UserID),
			UserEmail:       u.UserEmail,
			UserName:        stringValue(u.UserName),
			GrantedByUserID: uuidToString(u.GrantedByUserID),
			GrantedByEmail:  u.GrantedByEmail,
			GrantedByName:   stringValue(u.GrantedByName),
			GrantedAt:       u.CreatedAt.Time.Format(time.RFC3339),
		})
	}

	// Get campaign count
	count, err := s.queries.CountServiceAccountCampaigns(ctx, id)
	if err == nil {
		resp.CampaignCount = &count
	}

	s.jsonResponse(w, http.StatusOK, resp)
}

// handleUpdateServiceAccount updates a service account (admin only).
//
//	@Summary		Update service account
//	@Description	Updates a service account's status (admin only)
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Service account ID"
//	@Param			request	body		UpdateServiceAccountRequest	true	"Update request"
//	@Success		200		{object}	ServiceAccountResponse
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		403		{object}	docs.ErrorResponse
//	@Failure		404		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/admin/service-accounts/{id} [patch]
func (s *Server) handleUpdateServiceAccount(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "Service account ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid service account ID")
		return
	}

	var req UpdateServiceAccountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	ctx := r.Context()
	user := getUserFromContext(ctx)

	// Check account exists
	account, err := s.queries.GetServiceAccountByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "Service account not found")
			return
		}
		s.logger.Error("failed to get service account", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get service account")
		return
	}

	if req.IsActive != nil {
		if err := s.queries.UpdateServiceAccountStatus(ctx, db.UpdateServiceAccountStatusParams{
			ID:       id,
			IsActive: *req.IsActive,
		}); err != nil {
			s.logger.Error("failed to update service account status", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to update service account")
			return
		}
		account.IsActive = *req.IsActive

		// Audit log
		action := "deactivate"
		if *req.IsActive {
			action = "activate"
		}
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionUpdate,
			ResourceType: "service_account",
			ResourceID:   idStr,
			ResourceName: account.Email,
			Details:      map[string]interface{}{"action": action},
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusOK, toAPIServiceAccount(account))
}

// handleDeleteServiceAccount deletes a service account (admin only).
//
//	@Summary		Delete service account
//	@Description	Deletes a service account (admin only)
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Service account ID"
//	@Success		200	{object}	docs.MessageResponse
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		403	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/admin/service-accounts/{id} [delete]
func (s *Server) handleDeleteServiceAccount(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "Service account ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid service account ID")
		return
	}

	ctx := r.Context()
	user := getUserFromContext(ctx)

	// Get account for audit log
	account, err := s.queries.GetServiceAccountByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "Service account not found")
			return
		}
		s.logger.Error("failed to get service account", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get service account")
		return
	}

	if err := s.queries.DeleteServiceAccount(ctx, id); err != nil {
		s.logger.Error("failed to delete service account", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete service account")
		return
	}

	// Audit log
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    user.Email,
		UserName:     user.Name,
		Action:       audit.ActionDelete,
		ResourceType: "service_account",
		ResourceID:   idStr,
		ResourceName: account.Email,
		Request:      r,
	})

	s.jsonResponse(w, http.StatusOK, map[string]string{"message": "Service account deleted"})
}

// handleGrantServiceAccountAccess grants users access to a service account (admin only).
//
//	@Summary		Grant service account access
//	@Description	Grants users access to a service account (admin only)
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string							true	"Service account ID"
//	@Param			request	body		GrantServiceAccountAccessRequest	true	"User IDs to grant"
//	@Success		200		{object}	docs.MessageResponse
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		403		{object}	docs.ErrorResponse
//	@Failure		404		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/admin/service-accounts/{id}/users [post]
func (s *Server) handleGrantServiceAccountAccess(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "Service account ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid service account ID")
		return
	}

	var req GrantServiceAccountAccessRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if len(req.UserIDs) == 0 {
		s.errorResponse(w, http.StatusBadRequest, "At least one user ID is required")
		return
	}

	ctx := r.Context()
	user := getUserFromContext(ctx)

	// Verify service account exists
	account, err := s.queries.GetServiceAccountByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "Service account not found")
			return
		}
		s.logger.Error("failed to get service account", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get service account")
		return
	}

	// Get admin user ID
	dbUser, err := s.queries.GetUserByEmail(ctx, user.Email)
	if err != nil {
		s.logger.Error("failed to get admin user", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to resolve user")
		return
	}

	grantedEmails := make([]string, 0, len(req.UserIDs))
	for _, userIDStr := range req.UserIDs {
		userID, err := parseUUID(userIDStr)
		if err != nil {
			continue
		}

		// Get user email for audit log
		grantedUser, err := s.queries.GetUserByID(ctx, userID)
		if err != nil {
			continue
		}

		_, err = s.queries.GrantServiceAccountAccess(ctx, db.GrantServiceAccountAccessParams{
			ServiceAccountID: id,
			UserID:           userID,
			GrantedByUserID:  dbUser.ID,
		})
		if err != nil {
			s.logger.Error("failed to grant access", "user_id", userIDStr, "error", err)
			continue
		}

		grantedEmails = append(grantedEmails, grantedUser.Email)
	}

	// Audit log
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    user.Email,
		UserName:     user.Name,
		Action:       "grant",
		ResourceType: "service_account",
		ResourceID:   idStr,
		ResourceName: account.Email,
		Details:      map[string]interface{}{"granted_users": grantedEmails},
		Request:      r,
	})

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"message": "Access granted",
	})
}

// handleRevokeServiceAccountAccess revokes a user's access to a service account (admin only).
//
//	@Summary		Revoke service account access
//	@Description	Revokes a user's access to a service account (admin only)
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id		path		string	true	"Service account ID"
//	@Param			userId	path		string	true	"User ID to revoke"
//	@Success		200		{object}	docs.MessageResponse
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		403		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/admin/service-accounts/{id}/users/{userId} [delete]
func (s *Server) handleRevokeServiceAccountAccess(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	idStr := r.PathValue("id")
	userIDStr := r.PathValue("userId")

	if idStr == "" || userIDStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "Service account ID and user ID are required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid service account ID")
		return
	}

	userID, err := parseUUID(userIDStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid user ID")
		return
	}

	ctx := r.Context()
	user := getUserFromContext(ctx)

	// Get account and user for audit log
	account, _ := s.queries.GetServiceAccountByID(ctx, id)
	revokedUser, _ := s.queries.GetUserByID(ctx, userID)

	if err := s.queries.RevokeServiceAccountAccess(ctx, db.RevokeServiceAccountAccessParams{
		ServiceAccountID: id,
		UserID:           userID,
	}); err != nil {
		s.logger.Error("failed to revoke access", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to revoke access")
		return
	}

	// Audit log
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    user.Email,
		UserName:     user.Name,
		Action:       "revoke",
		ResourceType: "service_account",
		ResourceID:   idStr,
		ResourceName: account.Email,
		Details:      map[string]interface{}{"revoked_user": revokedUser.Email},
		Request:      r,
	})

	s.jsonResponse(w, http.StatusOK, map[string]string{"message": "Access revoked"})
}

// handleListServiceAccountUsers lists all users with access to a service account (admin only).
//
//	@Summary		List service account users
//	@Description	Returns all users with access to a service account (admin only)
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Service account ID"
//	@Success		200	{array}		ServiceAccountUserResponse
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		403	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/admin/service-accounts/{id}/users [get]
func (s *Server) handleListServiceAccountUsers(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "Service account ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid service account ID")
		return
	}

	ctx := r.Context()

	// Verify service account exists
	_, err = s.queries.GetServiceAccountByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "Service account not found")
			return
		}
		s.logger.Error("failed to get service account", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get service account")
		return
	}

	users, err := s.queries.ListServiceAccountUsers(ctx, id)
	if err != nil {
		s.logger.Error("failed to list service account users", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list users")
		return
	}

	result := make([]ServiceAccountUserResponse, 0, len(users))
	for _, u := range users {
		result = append(result, ServiceAccountUserResponse{
			ID:              uuidToString(u.ID),
			UserID:          uuidToString(u.UserID),
			UserEmail:       u.UserEmail,
			UserName:        stringValue(u.UserName),
			GrantedByUserID: uuidToString(u.GrantedByUserID),
			GrantedByEmail:  u.GrantedByEmail,
			GrantedByName:   stringValue(u.GrantedByName),
			GrantedAt:       u.CreatedAt.Time.Format(time.RFC3339),
		})
	}

	s.jsonResponse(w, http.StatusOK, result)
}

// handleListUserServiceAccounts lists service accounts accessible to the current user.
//
//	@Summary		List my service accounts
//	@Description	Returns service accounts the current user can use for sending
//	@Tags			bulk-email
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{array}		ServiceAccountResponse
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/bulk-email/service-accounts [get]
func (s *Server) handleListUserServiceAccounts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	dbUser, err := s.queries.GetUserByEmail(ctx, user.Email)
	if err != nil {
		s.logger.Error("failed to get user", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to resolve user")
		return
	}

	accounts, err := s.queries.ListUserServiceAccounts(ctx, dbUser.ID)
	if err != nil {
		s.logger.Error("failed to list user service accounts", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list service accounts")
		return
	}

	result := make([]ServiceAccountResponse, 0, len(accounts))
	for _, a := range accounts {
		result = append(result, toAPIServiceAccount(a))
	}

	s.jsonResponse(w, http.StatusOK, result)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func toAPIServiceAccount(a db.EmailServiceAccount) ServiceAccountResponse {
	return ServiceAccountResponse{
		ID:              uuidToString(a.ID),
		Email:           a.Email,
		IsActive:        a.IsActive,
		TokenExpiry:     a.TokenExpiry.Time.Format(time.RFC3339),
		CreatedByUserID: uuidToString(a.CreatedByUserID),
		CreatedAt:       a.CreatedAt.Time.Format(time.RFC3339),
		UpdatedAt:       a.UpdatedAt.Time.Format(time.RFC3339),
	}
}

func stringValue(t pgtype.Text) string {
	if t.Valid {
		return t.String
	}
	return ""
}
