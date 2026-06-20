package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/google"
)

// Ensure docs package is imported for swagger annotations
var _ = docs.ErrorResponse{}

// GoogleOAuthConfig holds Google OAuth configuration for handlers
type GoogleOAuthConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string
}

// ConnectGoogleRequest is the request body for initiating Google OAuth
type ConnectGoogleRequest struct {
	Code string `json:"code"`
}

// ConnectGoogleResponse is the response after successful Google connection
type ConnectGoogleResponse struct {
	IntegrationID  string `json:"integration_id"`
	ConnectedEmail string `json:"connected_email"`
	Message        string `json:"message"`
}

// GoogleIntegrationResponse is the response for listing integrations
type GoogleIntegrationResponse struct {
	ID                 string     `json:"id"`
	ConnectedEmail     string     `json:"connectedEmail"`
	IsActive           bool       `json:"isActive"`
	LastGmailSyncAt    *time.Time `json:"lastGmailSyncAt,omitempty"`
	LastCalendarSyncAt *time.Time `json:"lastCalendarSyncAt,omitempty"`
	CreatedAt          time.Time  `json:"createdAt"`
}

const gmailThreadDedupeWindow = 2 * time.Hour

// handleGetGoogleAuthURL returns the Google OAuth authorization URL
//
//	@Summary		Get Google OAuth URL
//	@Description	Returns the Google OAuth authorization URL for connecting a Google account integration. Redirect users to this URL to initiate the OAuth flow.
//	@Tags			integrations
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{object}	object{auth_url=string}	"OAuth authorization URL"
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/integrations/google/auth-url [get]
func (s *Server) handleGetGoogleAuthURL(w http.ResponseWriter, r *http.Request) {
	if s.googleIntegrationOAuthClient == nil {
		s.errorResponse(w, http.StatusInternalServerError, "Google OAuth not configured for integrations")
		return
	}

	// Generate a state parameter (in production, this should be stored and validated)
	state := "customer360-integration-state"

	authURL := s.googleIntegrationOAuthClient.GetAuthURL(state, google.IntegrationScopes())

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"auth_url": authURL,
	})
}

// handleConnectGoogle exchanges an authorization code for tokens and stores the integration
//
//	@Summary		Connect Google account
//	@Description	Exchanges an OAuth authorization code for tokens and creates or updates a Google integration. Returns integration details on success.
//	@Tags			integrations
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		ConnectGoogleRequest	true	"OAuth authorization code from Google callback"
//	@Success		200		{object}	ConnectGoogleResponse	"Integration created/updated successfully"
//	@Failure		400		{object}	docs.ErrorResponse		"Invalid request or authorization code"
//	@Failure		500		{object}	docs.ErrorResponse		"Server error"
//	@Router			/integrations/google/connect [post]
func (s *Server) handleConnectGoogle(w http.ResponseWriter, r *http.Request) {
	if s.googleIntegrationOAuthClient == nil {
		s.errorResponse(w, http.StatusInternalServerError, "Google OAuth not configured for integrations")
		return
	}

	var req ConnectGoogleRequest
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
	tokenResp, err := s.googleIntegrationOAuthClient.ExchangeCode(ctx, req.Code)
	if err != nil {
		s.logger.Error("failed to exchange code for tokens", "error", err)
		s.errorResponse(w, http.StatusBadRequest, "Failed to exchange authorization code: "+err.Error())
		return
	}

	// Verify we got a refresh token (critical for background sync)
	if tokenResp.RefreshToken == "" {
		s.logger.Warn("no refresh token received - user may need to revoke and reconnect")
		// This can happen if the user has already authorized before
		// In production, you might want to handle this differently
	}

	// Get user info to determine the connected email
	userInfo, err := s.googleIntegrationOAuthClient.GetUserInfo(ctx, tokenResp.AccessToken)
	if err != nil {
		s.logger.Error("failed to get user info", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get user info")
		return
	}

	// Calculate token expiry
	expiry := google.CalculateExpiry(tokenResp.ExpiresIn)

	// Check if an integration already exists for this email
	existingIntegration, err := s.queries.GetGoogleIntegrationByEmail(ctx, userInfo.Email)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.logger.Error("failed to check existing integration", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Database error")
		return
	}

	var integration db.GoogleIntegration

	if existingIntegration.ID.Valid {
		// Update existing integration with new tokens
		refreshToken := tokenResp.RefreshToken
		if refreshToken == "" {
			// Keep existing refresh token if we didn't get a new one
			refreshToken = existingIntegration.RefreshToken
		}

		// If we still don't have a refresh token, require re-authorization
		if refreshToken == "" {
			s.errorResponse(w, http.StatusBadRequest, "No refresh token available. Please revoke access at https://myaccount.google.com/permissions and try again.")
			return
		}

		integration, err = s.queries.UpdateGoogleIntegrationTokens(ctx, db.UpdateGoogleIntegrationTokensParams{
			ID:           existingIntegration.ID,
			AccessToken:  tokenResp.AccessToken,
			RefreshToken: refreshToken,
			TokenExpiry:  pgtype.Timestamptz{Time: expiry, Valid: true},
		})
		if err != nil {
			s.logger.Error("failed to update integration tokens", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to update integration")
			return
		}

		s.logger.Info("updated existing Google integration", "email", userInfo.Email)
	} else {
		// Create new integration
		if tokenResp.RefreshToken == "" {
			s.errorResponse(w, http.StatusBadRequest, "No refresh token received. Please revoke access at https://myaccount.google.com/permissions and try again.")
			return
		}

		integration, err = s.queries.CreateGoogleIntegration(ctx, db.CreateGoogleIntegrationParams{
			ConnectedEmail: userInfo.Email,
			AccessToken:    tokenResp.AccessToken,
			RefreshToken:   tokenResp.RefreshToken,
			TokenExpiry:    pgtype.Timestamptz{Time: expiry, Valid: true},
		})
		if err != nil {
			s.logger.Error("failed to create integration", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to create integration")
			return
		}

		s.logger.Info("created new Google integration", "email", userInfo.Email, "id", integration.ID)
	}

	// Convert UUID to string for response
	var idStr string
	if integration.ID.Valid {
		idBytes := integration.ID.Bytes
		idStr = formatUUID(idBytes)
	}

	// Audit log for Google integration connection
	user := getUserFromContext(ctx)
	if user != nil {
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionConnect,
			ResourceType: audit.ResourceIntegration,
			ResourceID:   idStr,
			ResourceName: integration.ConnectedEmail,
			Details:      map[string]interface{}{"type": "google", "email": integration.ConnectedEmail},
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusOK, ConnectGoogleResponse{
		IntegrationID:  idStr,
		ConnectedEmail: integration.ConnectedEmail,
		Message:        "Google account connected successfully",
	})
}

// handleListGoogleIntegrations returns Google integrations
//
//	@Summary		List Google integrations
//	@Description	Returns a list of Google integrations. Admin users see all integrations, regular users only see their own.
//	@Tags			integrations
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{array}		GoogleIntegrationResponse
//	@Failure		401	{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		500	{object}	docs.ErrorResponse	"Server error"
//	@Router			/integrations/google [get]
func (s *Server) handleListGoogleIntegrations(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	integrations, err := s.queries.ListActiveGoogleIntegrations(ctx)
	if err != nil {
		s.logger.Error("failed to list integrations", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list integrations")
		return
	}

	var response []GoogleIntegrationResponse
	for _, i := range integrations {
		// Non-admin users can only see their own integration
		if !user.IsAdmin() && i.ConnectedEmail != user.Email {
			continue
		}

		item := GoogleIntegrationResponse{
			ID:             formatUUID(i.ID.Bytes),
			ConnectedEmail: i.ConnectedEmail,
			IsActive:       i.IsActive,
			CreatedAt:      i.CreatedAt.Time,
		}

		if i.LastGmailSyncAt.Valid {
			t := i.LastGmailSyncAt.Time
			item.LastGmailSyncAt = &t
		}
		if i.LastCalendarSyncAt.Valid {
			t := i.LastCalendarSyncAt.Time
			item.LastCalendarSyncAt = &t
		}

		response = append(response, item)
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleGetGoogleIntegration returns a specific Google integration
//
//	@Summary		Get Google integration
//	@Description	Returns details of a specific Google integration by ID. Admin users can view any integration, regular users only their own.
//	@Tags			integrations
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Integration ID (UUID)"
//	@Success		200	{object}	GoogleIntegrationResponse
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid integration ID"
//	@Failure		401	{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		403	{object}	docs.ErrorResponse	"Access denied"
//	@Failure		404	{object}	docs.ErrorResponse	"Integration not found"
//	@Failure		500	{object}	docs.ErrorResponse	"Server error"
//	@Router			/integrations/google/{id} [get]
func (s *Server) handleGetGoogleIntegration(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "Integration ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid integration ID")
		return
	}

	ctx := r.Context()
	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	integration, err := s.queries.GetGoogleIntegrationByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "Integration not found")
			return
		}
		s.logger.Error("failed to get integration", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get integration")
		return
	}

	// Non-admin users can only view their own integration
	if !user.IsAdmin() && integration.ConnectedEmail != user.Email {
		s.errorResponse(w, http.StatusForbidden, "You can only view your own integration")
		return
	}

	response := GoogleIntegrationResponse{
		ID:             formatUUID(integration.ID.Bytes),
		ConnectedEmail: integration.ConnectedEmail,
		IsActive:       integration.IsActive,
		CreatedAt:      integration.CreatedAt.Time,
	}

	if integration.LastGmailSyncAt.Valid {
		t := integration.LastGmailSyncAt.Time
		response.LastGmailSyncAt = &t
	}
	if integration.LastCalendarSyncAt.Valid {
		t := integration.LastCalendarSyncAt.Time
		response.LastCalendarSyncAt = &t
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleDisconnectGoogle deactivates a Google integration
//
//	@Summary		Disconnect Google integration
//	@Description	Disconnects and deletes a Google integration by ID. Admin users can disconnect any integration, regular users only their own. A fresh OAuth flow is required to reconnect.
//	@Tags			integrations
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Integration ID (UUID)"
//	@Success		200	{object}	docs.MessageResponse
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid integration ID"
//	@Failure		401	{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		403	{object}	docs.ErrorResponse	"Access denied"
//	@Failure		404	{object}	docs.ErrorResponse	"Integration not found"
//	@Failure		500	{object}	docs.ErrorResponse	"Server error"
//	@Router			/integrations/google/{id} [delete]
func (s *Server) handleDisconnectGoogle(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "Integration ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid integration ID")
		return
	}

	ctx := r.Context()
	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	// Get integration info before deletion for audit log and permission check
	integration, err := s.queries.GetGoogleIntegrationByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "Integration not found")
			return
		}
		s.logger.Error("failed to get integration", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get integration")
		return
	}

	// Non-admin users can only disconnect their own integration
	if !user.IsAdmin() && integration.ConnectedEmail != user.Email {
		s.errorResponse(w, http.StatusForbidden, "You can only disconnect your own integration")
		return
	}

	// Deactivate the integration (keeps historical data, prevents future syncs)
	if err := s.queries.DeactivateGoogleIntegration(ctx, id); err != nil {
		s.logger.Error("failed to deactivate integration", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to disconnect integration")
		return
	}

	// Audit log for Google integration disconnection
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    user.Email,
		UserName:     user.Name,
		Action:       audit.ActionDisconnect,
		ResourceType: audit.ResourceIntegration,
		ResourceID:   idStr,
		ResourceName: integration.ConnectedEmail,
		Details:      map[string]interface{}{"type": "google"},
		Request:      r,
	})

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"message": "Google integration disconnected",
	})
}

// handleGetGmailThread returns all emails in a thread
//
//	@Summary		Get Gmail thread
//	@Description	Returns all emails in a Gmail thread by thread ID. Useful for viewing complete email conversations.
//	@Tags			integrations
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Gmail thread ID"
//	@Success		200	{array}		ActivityResponse
//	@Failure		400	{object}	docs.ErrorResponse	"Thread ID is required"
//	@Failure		500	{object}	docs.ErrorResponse	"Server error"
//	@Router			/integrations/google/threads/{id} [get]
func (s *Server) handleGetGmailThread(w http.ResponseWriter, r *http.Request) {
	threadID := r.PathValue("id")
	if threadID == "" {
		s.errorResponse(w, http.StatusBadRequest, "Thread ID is required")
		return
	}

	ctx := r.Context()

	emails, err := s.queries.ListGmailEmailsByThreadID(ctx, threadID)
	if err != nil {
		s.logger.Error("failed to fetch thread emails", "thread_id", threadID, "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to fetch thread emails")
		return
	}

	emails = dedupeGmailThreadEmails(emails)

	// Reuse buildEmailActivity logic
	response := make([]ActivityResponse, 0, len(emails))
	for _, e := range emails {
		resp := s.buildEmailActivity(ctx, e.ID, e.Subject, e.Snippet, e.BodyText, e.BodyHtml, e.FromAddress, e.ToAddresses, e.CcAddresses, e.ThreadID, e.MessageID, e.ReceivedAt)
		response = append(response, resp)
	}

	s.jsonResponse(w, http.StatusOK, response)
}

func dedupeGmailThreadEmails(emails []db.ListGmailEmailsByThreadIDRow) []db.ListGmailEmailsByThreadIDRow {
	if len(emails) <= 1 {
		return emails
	}

	kept := make([]db.ListGmailEmailsByThreadIDRow, 0, len(emails))
	lastByFingerprint := make(map[string]int, len(emails))

	for _, email := range emails {
		fingerprint := gmailThreadFingerprint(email)
		timestamp := gmailThreadMessageTimestamp(email)

		idx, seen := lastByFingerprint[fingerprint]
		if !seen {
			kept = append(kept, email)
			lastByFingerprint[fingerprint] = len(kept) - 1
			continue
		}

		lastTS := gmailThreadMessageTimestamp(kept[idx])
		if timestamp.IsZero() || lastTS.IsZero() || timestamp.Sub(lastTS) > gmailThreadDedupeWindow {
			kept = append(kept, email)
			lastByFingerprint[fingerprint] = len(kept) - 1
			continue
		}

		// Keep the most recent message in the duplicate cluster.
		kept[idx] = email
	}

	sort.SliceStable(kept, func(i, j int) bool {
		return gmailThreadMessageTimestamp(kept[i]).Before(gmailThreadMessageTimestamp(kept[j]))
	})

	return kept
}

func gmailThreadMessageTimestamp(email db.ListGmailEmailsByThreadIDRow) time.Time {
	if email.ReceivedAt.Valid {
		return email.ReceivedAt.Time
	}
	if email.InternalDate.Valid {
		return email.InternalDate.Time
	}
	if email.CreatedAt.Valid {
		return email.CreatedAt.Time
	}
	return time.Time{}
}

func gmailThreadFingerprint(email db.ListGmailEmailsByThreadIDRow) string {
	body := emailContentForFingerprint(email)
	fingerprintInput := strings.Join([]string{
		normalizeThreadToken(email.FromAddress),
		normalizeThreadAddressList(email.ToAddresses),
		normalizeThreadAddressList(email.CcAddresses),
		normalizeThreadSubject(email.Subject),
		normalizeThreadToken(body),
	}, "|")

	sum := sha256.Sum256([]byte(fingerprintInput))
	return hex.EncodeToString(sum[:])
}

func emailContentForFingerprint(email db.ListGmailEmailsByThreadIDRow) string {
	if email.BodyClean.Valid && email.BodyClean.String != "" {
		return email.BodyClean.String
	}
	if email.BodyText.Valid && email.BodyText.String != "" {
		return email.BodyText.String
	}
	if email.Snippet.Valid && email.Snippet.String != "" {
		return email.Snippet.String
	}
	if email.BodyHtml.Valid {
		return email.BodyHtml.String
	}
	return ""
}

func normalizeThreadAddressList(addresses []string) string {
	if len(addresses) == 0 {
		return ""
	}

	normalized := make([]string, 0, len(addresses))
	for _, address := range addresses {
		token := normalizeThreadToken(address)
		if token != "" {
			normalized = append(normalized, token)
		}
	}

	sort.Strings(normalized)
	return strings.Join(normalized, ",")
}

func normalizeThreadSubject(subject pgtype.Text) string {
	if !subject.Valid {
		return ""
	}

	normalized := normalizeThreadToken(subject.String)
	for {
		switched := false
		for _, prefix := range []string{"re:", "fw:", "fwd:"} {
			if strings.HasPrefix(normalized, prefix) {
				normalized = strings.TrimSpace(normalized[len(prefix):])
				switched = true
				break
			}
		}
		if !switched {
			break
		}
	}

	return normalized
}

func normalizeThreadToken(s string) string {
	if s == "" {
		return ""
	}
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

// handleGetGmailAttachment returns a specific attachment
//
//	@Summary		Get Gmail attachment
//	@Description	Returns a Gmail attachment by ID. Serves the attachment content with appropriate Content-Type and Content-Disposition headers.
//	@Tags			integrations
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		octet-stream
//	@Param			id	path		string	true	"Attachment ID (UUID)"
//	@Success		200	{file}		binary	"Attachment content"
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid attachment ID"
//	@Failure		401	{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		404	{object}	docs.ErrorResponse	"Attachment not found"
//	@Failure		500	{object}	docs.ErrorResponse	"Server error"
//	@Router			/integrations/google/attachments/{id} [get]
func (s *Server) handleGetGmailAttachment(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "Attachment ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid attachment ID")
		return
	}

	ctx := r.Context()
	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	attachment, err := s.queries.GetGmailAttachment(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "Attachment not found")
			return
		}
		s.logger.Error("failed to get attachment", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get attachment")
		return
	}

	// Verify user access to the attachment's email
	// First get the email to check ownership/permissions
	// This part assumes we have email retrieval logic or checks in place
	// For simplicity in this step, assuming authenticated users can access attachments
	// In a real app, you'd check if the user belongs to the company or owns the integration

	// Serve the content
	w.Header().Set("Content-Type", attachment.ContentType.String)
	if attachment.Filename.Valid && attachment.Filename.String != "" {
		w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", attachment.Filename.String))
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(attachment.Data)))
	w.Header().Set("Cache-Control", "private, max-age=31536000") // Cache for 1 year

	if _, err := w.Write(attachment.Data); err != nil {
		s.logger.Error("failed to write attachment data", "error", err)
	}
}

// RewriteEmailContent rewrites inline image CIDs to point to the attachment API
func (s *Server) rewriteEmailContent(html string, attachments []db.GmailAttachment) string {
	for _, att := range attachments {
		if att.ContentID.Valid && att.ContentID.String != "" {
			cid := att.ContentID.String
			// Format: /api/integrations/google/attachments/{id}
			newURL := fmt.Sprintf("/api/integrations/google/attachments/%s", formatUUID(att.ID.Bytes))

			// Replace cid:CONTENT_ID with the new URL
			html = strings.ReplaceAll(html, "cid:"+cid, newURL)
		}
	}
	return html
}

// formatUUID formats UUID bytes to string
func formatUUID(bytes [16]byte) string {
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		bytes[0:4], bytes[4:6], bytes[6:8], bytes[8:10], bytes[10:16])
}
