package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/google"
)

const (
	authCookieName    = "auth_token"
	refreshCookieName = "refresh_token"
	// Access token cookie max age: 1 hour
	accessCookieMaxAge = 60 * 60
	// Refresh token cookie max age: 90 days (absolute max)
	refreshCookieMaxAge = 90 * 24 * 60 * 60
)

// AuthConfig holds authentication configuration
type AuthConfig struct {
	JWTSecret          string
	AllowedEmailDomain string
	CookieSecure       bool // Set to true in production (HTTPS)
}

// UserResponse represents the user info returned to the frontend
type UserResponse struct {
	Email   string `json:"email"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
	Role    string `json:"role"`
}

// handleAuthLogin returns the Google OAuth URL for authentication
//
//	@Summary		Get OAuth login URL
//	@Description	Returns Google OAuth URL for user authentication. Redirect users to this URL to initiate login.
//	@Tags			auth
//	@Produce		json
//	@Success		200	{object}	object{auth_url=string}	"OAuth URL"
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/auth/login [get]
func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if s.googleOAuthClient == nil {
		s.errorResponse(w, http.StatusInternalServerError, "Google OAuth not configured")
		return
	}

	state := "customer360-auth-state"
	authURL := s.googleOAuthClient.GetAuthURL(state, google.LoginScopes())

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"auth_url": authURL,
	})
}

// handleAuthCallback handles the OAuth callback and creates a session
//
//	@Summary		OAuth callback
//	@Description	Exchanges OAuth authorization code for session cookies. Sets auth_token and refresh_token cookies on success.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		object{code=string}		true	"OAuth authorization code from Google callback"
//	@Success		200		{object}	UserResponse			"User info with cookies set"
//	@Failure		400		{object}	docs.ErrorResponse		"Invalid request or authorization code"
//	@Failure		403		{object}	docs.ErrorResponse		"Email domain not allowed"
//	@Failure		500		{object}	docs.ErrorResponse		"Server error"
//	@Router			/auth/callback [post]
func (s *Server) handleAuthCallback(w http.ResponseWriter, r *http.Request) {
	if s.googleOAuthClient == nil {
		s.errorResponse(w, http.StatusInternalServerError, "Google OAuth not configured")
		return
	}

	if s.authConfig == nil || s.jwtManager == nil {
		s.errorResponse(w, http.StatusInternalServerError, "Auth not configured")
		return
	}

	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Code == "" {
		s.errorResponse(w, http.StatusBadRequest, "Authorization code is required")
		return
	}

	ctx := r.Context()

	// Exchange the code for tokens
	tokenResp, err := s.googleOAuthClient.ExchangeCode(ctx, req.Code)
	if err != nil {
		s.logger.Error("failed to exchange code for tokens", "error", err)
		s.errorResponse(w, http.StatusBadRequest, "Failed to exchange authorization code")
		return
	}

	// Get user info
	userInfo, err := s.googleOAuthClient.GetUserInfo(ctx, tokenResp.AccessToken)
	if err != nil {
		s.logger.Error("failed to get user info", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get user info")
		return
	}

	// Validate email domain
	if s.authConfig.AllowedEmailDomain != "" {
		expectedSuffix := "@" + s.authConfig.AllowedEmailDomain
		if !strings.HasSuffix(strings.ToLower(userInfo.Email), strings.ToLower(expectedSuffix)) {
			s.logger.Warn("login rejected: email domain not allowed", "email", userInfo.Email, "required_domain", s.authConfig.AllowedEmailDomain)
			s.errorResponse(w, http.StatusForbidden, "Access restricted to "+s.authConfig.AllowedEmailDomain+" accounts only")
			return
		}
	}

	// Upsert user record (creates if not exists, updates if exists)
	// This ensures all authenticated users are in the users table
	dbUser, err := s.queries.UpsertUser(ctx, db.UpsertUserParams{
		Email: userInfo.Email,
		Name: pgtype.Text{
			String: userInfo.Name,
			Valid:  userInfo.Name != "",
		},
		FirstName: pgtype.Text{Valid: false}, // Google doesn't provide first/last separately
		LastName:  pgtype.Text{Valid: false},
		PictureUrl: pgtype.Text{
			String: userInfo.Picture,
			Valid:  userInfo.Picture != "",
		},
		LastLoginAt: pgtype.Timestamptz{
			Time:  time.Now(),
			Valid: true,
		},
	})

	// Get user's role (default to "user" if upsert failed)
	userRole := "user"
	if err != nil {
		s.logger.Warn("failed to upsert user record", "email", userInfo.Email, "error", err)
		// Non-fatal error - continue with login even if user upsert fails
	} else {
		userRole = dbUser.Role
	}

	// Generate JWT access token with role and tenant
	accessToken, accessExpiresAt, err := s.jwtManager.GenerateToken(userInfo.Email, userInfo.Name, userInfo.Picture, userRole, dbUser.TenantID)
	if err != nil {
		s.logger.Error("failed to generate JWT", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create session")
		return
	}

	// Generate refresh token
	rawRefreshToken, refreshTokenHash, err := auth.GenerateRefreshToken()
	if err != nil {
		s.logger.Error("failed to generate refresh token", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create session")
		return
	}

	// Store refresh token in database
	refreshExpiresAt := auth.CalculateRefreshTokenExpiry()
	_, err = s.queries.CreateRefreshToken(ctx, db.CreateRefreshTokenParams{
		UserID:     dbUser.ID,
		TokenHash:  refreshTokenHash,
		ExpiresAt:  pgtype.Timestamptz{Time: refreshExpiresAt, Valid: true},
		LastUsedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		UserAgent:  pgtype.Text{String: r.UserAgent(), Valid: true},
		IpAddress:  pgtype.Text{String: getClientIP(r), Valid: true},
	})
	if err != nil {
		s.logger.Error("failed to store refresh token", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create session")
		return
	}

	// Set access token cookie
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    accessToken,
		Path:     "/",
		Expires:  accessExpiresAt,
		MaxAge:   accessCookieMaxAge,
		HttpOnly: true,
		Secure:   s.authConfig.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})

	// Set refresh token cookie
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    rawRefreshToken,
		Path:     "/api/auth", // Only sent to auth endpoints
		Expires:  time.Now().Add(auth.RefreshTokenMaxLifetime),
		MaxAge:   refreshCookieMaxAge,
		HttpOnly: true,
		Secure:   s.authConfig.CookieSecure,
		SameSite: http.SameSiteStrictMode, // Stricter for refresh token
	})

	s.logger.Info("user logged in", "email", userInfo.Email)

	// Audit log for login
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    userInfo.Email,
		UserName:     userInfo.Name,
		Action:       audit.ActionLogin,
		ResourceType: audit.ResourceAuth,
		Request:      r,
	})

	s.jsonResponse(w, http.StatusOK, UserResponse{
		Email:   userInfo.Email,
		Name:    userInfo.Name,
		Picture: userInfo.Picture,
		Role:    userRole,
	})
}

// handleAuthMe returns the current authenticated user
//
//	@Summary		Get current user
//	@Description	Returns information about the currently authenticated user based on the auth cookie
//	@Tags			auth
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{object}	UserResponse
//	@Failure		401	{object}	docs.ErrorResponse
//	@Router			/auth/me [get]
func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	user := getUserFromContext(r.Context())
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Not authenticated")
		return
	}

	s.jsonResponse(w, http.StatusOK, UserResponse{
		Email:   user.Email,
		Name:    user.Name,
		Picture: user.Picture,
		Role:    user.Role,
	})
}

// handleAuthLogout clears the auth cookies and revokes the refresh token
//
//	@Summary		Logout
//	@Description	Clears authentication cookies and revokes the refresh token
//	@Tags			auth
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{object}	docs.MessageResponse
//	@Router			/auth/logout [post]
func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := getUserFromContext(ctx)

	// Revoke the refresh token if present
	if refreshCookie, err := r.Cookie(refreshCookieName); err == nil && refreshCookie.Value != "" {
		tokenHash := auth.HashRefreshToken(refreshCookie.Value)
		if err := s.queries.RevokeRefreshTokenByHash(ctx, tokenHash); err != nil {
			s.logger.Warn("failed to revoke refresh token on logout", "error", err)
		}
	}

	// Clear the access token cookie
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.authConfig != nil && s.authConfig.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})

	// Clear the refresh token cookie
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     "/api/auth",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.authConfig != nil && s.authConfig.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})

	// Audit log for logout
	if user != nil {
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionLogout,
			ResourceType: audit.ResourceAuth,
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"message": "Logged out successfully",
	})
}

// handleAuthRefresh handles refresh token rotation and issues new tokens
//
//	@Summary		Refresh tokens
//	@Description	Uses refresh token cookie to issue new access and refresh tokens. Implements token rotation for security.
//	@Tags			auth
//	@Produce		json
//	@Success		200	{object}	UserResponse
//	@Failure		401	{object}	docs.ErrorResponse	"Invalid or expired refresh token"
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/auth/refresh [post]
func (s *Server) handleAuthRefresh(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	if s.authConfig == nil || s.jwtManager == nil {
		s.errorResponse(w, http.StatusInternalServerError, "Auth not configured")
		return
	}

	// Get refresh token from cookie
	refreshCookie, err := r.Cookie(refreshCookieName)
	if err != nil || refreshCookie.Value == "" {
		s.errorResponse(w, http.StatusUnauthorized, "No refresh token")
		return
	}

	// Hash the token to look it up
	tokenHash := auth.HashRefreshToken(refreshCookie.Value)

	// Look up the token in the database
	tokenRow, err := s.queries.GetRefreshTokenByHash(ctx, tokenHash)
	if err != nil {
		s.logger.Debug("refresh token not found or invalid", "error", err)
		s.clearAuthCookies(w)
		s.errorResponse(w, http.StatusUnauthorized, "Invalid refresh token")
		return
	}

	// Check idle timeout (30 days since last use)
	if auth.IsRefreshTokenIdle(tokenRow.LastUsedAt.Time) {
		s.logger.Debug("refresh token idle timeout exceeded", "lastUsedAt", tokenRow.LastUsedAt.Time)
		// Revoke the token
		_ = s.queries.RevokeRefreshToken(ctx, tokenRow.ID)
		s.clearAuthCookies(w)
		s.errorResponse(w, http.StatusUnauthorized, "Session expired due to inactivity")
		return
	}

	// Check absolute max lifetime (90 days since creation)
	if auth.IsRefreshTokenExpiredAbsolute(tokenRow.CreatedAt.Time) {
		s.logger.Debug("refresh token absolute lifetime exceeded", "createdAt", tokenRow.CreatedAt.Time)
		// Revoke the token
		_ = s.queries.RevokeRefreshToken(ctx, tokenRow.ID)
		s.clearAuthCookies(w)
		s.errorResponse(w, http.StatusUnauthorized, "Session expired")
		return
	}

	// Token is valid - revoke old token (rotation)
	if err := s.queries.RevokeRefreshToken(ctx, tokenRow.ID); err != nil {
		s.logger.Error("failed to revoke old refresh token", "error", err)
		// Continue anyway - better to issue new tokens than fail
	}

	// Generate new access token
	pictureURL := ""
	if tokenRow.PictureUrl.Valid {
		pictureURL = tokenRow.PictureUrl.String
	}
	name := ""
	if tokenRow.Name.Valid {
		name = tokenRow.Name.String
	}

	accessToken, accessExpiresAt, err := s.jwtManager.GenerateToken(
		tokenRow.Email,
		name,
		pictureURL,
		tokenRow.Role,
		tokenRow.TenantID,
	)
	if err != nil {
		s.logger.Error("failed to generate access token on refresh", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to refresh session")
		return
	}

	// Generate new refresh token
	newRawRefreshToken, newRefreshTokenHash, err := auth.GenerateRefreshToken()
	if err != nil {
		s.logger.Error("failed to generate new refresh token", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to refresh session")
		return
	}

	// Store new refresh token with updated expiry, preserving original session start time
	newRefreshExpiresAt := auth.CalculateRefreshTokenExpiry()
	_, err = s.queries.CreateRefreshTokenWithCreatedAt(ctx, db.CreateRefreshTokenWithCreatedAtParams{
		UserID:     tokenRow.UserID,
		TokenHash:  newRefreshTokenHash,
		ExpiresAt:  pgtype.Timestamptz{Time: newRefreshExpiresAt, Valid: true},
		LastUsedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		UserAgent:  pgtype.Text{String: r.UserAgent(), Valid: true},
		IpAddress:  pgtype.Text{String: getClientIP(r), Valid: true},
		CreatedAt:  tokenRow.CreatedAt, // Preserve original session start time for absolute max lifetime
	})
	if err != nil {
		s.logger.Error("failed to store new refresh token", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to refresh session")
		return
	}

	// Set new access token cookie
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    accessToken,
		Path:     "/",
		Expires:  accessExpiresAt,
		MaxAge:   accessCookieMaxAge,
		HttpOnly: true,
		Secure:   s.authConfig.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})

	// Set new refresh token cookie
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    newRawRefreshToken,
		Path:     "/api/auth",
		Expires:  time.Now().Add(auth.RefreshTokenMaxLifetime),
		MaxAge:   refreshCookieMaxAge,
		HttpOnly: true,
		Secure:   s.authConfig.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})

	s.logger.Debug("tokens refreshed", "email", tokenRow.Email)

	s.jsonResponse(w, http.StatusOK, UserResponse{
		Email:   tokenRow.Email,
		Name:    name,
		Picture: pictureURL,
		Role:    tokenRow.Role,
	})
}

// clearAuthCookies clears both access and refresh token cookies
func (s *Server) clearAuthCookies(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.authConfig != nil && s.authConfig.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     "/api/auth",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.authConfig != nil && s.authConfig.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

// getClientIP extracts the client IP address from the request
func getClientIP(r *http.Request) string {
	// Check X-Forwarded-For header (for proxied requests)
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		// Take the first IP in the list
		if idx := strings.Index(xff, ","); idx != -1 {
			return strings.TrimSpace(xff[:idx])
		}
		return strings.TrimSpace(xff)
	}
	// Check X-Real-IP header
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}
	// Fall back to RemoteAddr
	if idx := strings.LastIndex(r.RemoteAddr, ":"); idx != -1 {
		return r.RemoteAddr[:idx]
	}
	return r.RemoteAddr
}
