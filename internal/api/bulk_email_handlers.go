package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	_ "github.com/solo-io/customer360/internal/api/docs" // swagger docs types
	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/google"
)

// ---------------------------------------------------------------------------
// Request / Response types
// ---------------------------------------------------------------------------

// CreateBulkEmailCampaignRequest is the request body for creating a campaign
type CreateBulkEmailCampaignRequest struct {
	SubjectTemplate  string                    `json:"subjectTemplate"`
	BodyTemplate     string                    `json:"bodyTemplate"`
	Recipients       []BulkEmailRecipientInput `json:"recipients"`
	ViewID           *string                   `json:"viewId,omitempty"`
	ServiceAccountID *string                   `json:"serviceAccountId,omitempty"`
}

// BulkEmailRecipientInput is a single recipient in the create-campaign request.
type BulkEmailRecipientInput struct {
	EndUserID *string `json:"endUserId,omitempty"`
	Email     string  `json:"email"`
}

// BulkEmailCampaignResponse is the API response for a campaign.
type BulkEmailCampaignResponse struct {
	ID               string                       `json:"id"`
	UserID           string                       `json:"userId"`
	SubjectTemplate  string                       `json:"subjectTemplate"`
	BodyTemplate     string                       `json:"bodyTemplate"`
	ViewID           *string                      `json:"viewId,omitempty"`
	ServiceAccountID *string                      `json:"serviceAccountId,omitempty"`
	Status           string                       `json:"status"`
	TotalRecipients  int                          `json:"totalRecipients"`
	SuccessCount     int                          `json:"successCount"`
	FailureCount     int                          `json:"failureCount"`
	CreatedAt        string                       `json:"createdAt"`
	UpdatedAt        string                       `json:"updatedAt"`
	Recipients       []BulkEmailRecipientResponse `json:"recipients,omitempty"`
}

// BulkEmailRecipientResponse is the API response for a single recipient.
type BulkEmailRecipientResponse struct {
	ID             string  `json:"id"`
	CampaignID     string  `json:"campaignId"`
	EndUserID      *string `json:"endUserId,omitempty"`
	EmailAddress   string  `json:"emailAddress"`
	Status         string  `json:"status"`
	ErrorMessage   *string `json:"errorMessage,omitempty"`
	GmailMessageID *string `json:"gmailMessageId,omitempty"`
	SentAt         *string `json:"sentAt,omitempty"`
}

// BulkEmailSettingsResponse is the API response for bulk email settings.
type BulkEmailSettingsResponse struct {
	ID             string `json:"id"`
	DailySendLimit int    `json:"dailySendLimit"`
	DailySendCount int    `json:"dailySendCount"`
	CountResetAt   string `json:"countResetAt"`
	UpdatedAt      string `json:"updatedAt"`
}

// BulkEmailQuotaResponse is the API response for non-admin quota visibility.
type BulkEmailQuotaResponse struct {
	DailySendLimit int    `json:"dailySendLimit"`
	DailySendCount int    `json:"dailySendCount"`
	CountResetAt   string `json:"countResetAt"`
	UpdatedAt      string `json:"updatedAt"`
}

// UpdateBulkEmailSettingsRequest is the request body for updating settings.
type UpdateBulkEmailSettingsRequest struct {
	DailySendLimit int `json:"dailySendLimit"`
}

// BulkEmailBounceResponse is the API response for a bounced recipient.
type BulkEmailBounceResponse struct {
	ID                string  `json:"id"`
	CampaignID        string  `json:"campaignId"`
	EndUserID         *string `json:"endUserId,omitempty"`
	EmailAddress      string  `json:"emailAddress"`
	ErrorMessage      *string `json:"errorMessage,omitempty"`
	CampaignSubject   string  `json:"campaignSubject"`
	CampaignCreatedAt string  `json:"campaignCreatedAt"`
	SentAt            *string `json:"sentAt,omitempty"`
}

// ---------------------------------------------------------------------------
// Conversion helpers
// ---------------------------------------------------------------------------

func toAPICampaign(c db.BulkEmailCampaign) BulkEmailCampaignResponse {
	resp := BulkEmailCampaignResponse{
		ID:               uuidToString(c.ID),
		UserID:           uuidToString(c.UserID),
		SubjectTemplate:  c.SubjectTemplate,
		BodyTemplate:     c.BodyTemplate,
		ViewID:           uuidToPtr(c.ViewID),
		ServiceAccountID: uuidToPtr(c.ServiceAccountID),
		Status:           c.Status,
		TotalRecipients:  int(c.TotalRecipients),
		SuccessCount:     int(c.SuccessCount),
		FailureCount:     int(c.FailureCount),
	}
	if c.CreatedAt.Valid {
		resp.CreatedAt = c.CreatedAt.Time.Format(time.RFC3339)
	}
	if c.UpdatedAt.Valid {
		resp.UpdatedAt = c.UpdatedAt.Time.Format(time.RFC3339)
	}
	return resp
}

func toAPIRecipient(r db.BulkEmailRecipient) BulkEmailRecipientResponse {
	return BulkEmailRecipientResponse{
		ID:             uuidToString(r.ID),
		CampaignID:     uuidToString(r.CampaignID),
		EndUserID:      uuidToPtr(r.EndUserID),
		EmailAddress:   r.EmailAddress,
		Status:         r.Status,
		ErrorMessage:   textToPtr(r.ErrorMessage),
		GmailMessageID: textToPtr(r.GmailMessageID),
		SentAt:         timestampToPtr(r.SentAt),
	}
}

func toAPISettings(s db.BulkEmailSetting) BulkEmailSettingsResponse {
	resp := BulkEmailSettingsResponse{
		ID:             uuidToString(s.ID),
		DailySendLimit: int(s.DailySendLimit),
		DailySendCount: int(s.DailySendCount),
	}
	if s.CountResetAt.Valid {
		resp.CountResetAt = s.CountResetAt.Time.Format(time.RFC3339)
	}
	if s.UpdatedAt.Valid {
		resp.UpdatedAt = s.UpdatedAt.Time.Format(time.RFC3339)
	}
	return resp
}

func toAPIQuota(s db.BulkEmailSetting) BulkEmailQuotaResponse {
	resp := BulkEmailQuotaResponse{
		DailySendLimit: int(s.DailySendLimit),
		DailySendCount: int(s.DailySendCount),
	}
	if s.CountResetAt.Valid {
		resp.CountResetAt = s.CountResetAt.Time.Format(time.RFC3339)
	}
	if s.UpdatedAt.Valid {
		resp.UpdatedAt = s.UpdatedAt.Time.Format(time.RFC3339)
	}
	return resp
}

func (s *Server) getBulkEmailSettingsWithReset(ctx context.Context) (db.BulkEmailSetting, error) {
	settings, err := s.queries.GetBulkEmailSettings(ctx)
	if err != nil {
		return db.BulkEmailSetting{}, err
	}

	// Lazy reset
	todayStart := time.Now().UTC().Truncate(24 * time.Hour)
	if settings.CountResetAt.Valid && settings.CountResetAt.Time.Before(todayStart) {
		if err := s.queries.ResetBulkEmailDailyCount(ctx); err != nil {
			s.logger.Error("failed to reset daily send count", "error", err)
		}
		settings.DailySendCount = 0
	}

	return settings, nil
}

func toAPIBounce(r db.ListBouncedBulkEmailRecipientsRow) BulkEmailBounceResponse {
	resp := BulkEmailBounceResponse{
		ID:              uuidToString(r.ID),
		CampaignID:      uuidToString(r.CampaignID),
		EndUserID:       uuidToPtr(r.EndUserID),
		EmailAddress:    r.EmailAddress,
		ErrorMessage:    textToPtr(r.ErrorMessage),
		CampaignSubject: r.CampaignSubject,
		SentAt:          timestampToPtr(r.SentAt),
	}
	if r.CampaignCreatedAt.Valid {
		resp.CampaignCreatedAt = r.CampaignCreatedAt.Time.Format(time.RFC3339)
	}
	return resp
}

// gmailClientError carries an HTTP status + user-facing message from a Gmail
// client resolver so the HTTP wrappers can preserve exact responses while the
// resolvers stay usable from non-HTTP (background) callers.
type gmailClientError struct {
	status  int
	message string
}

func (e *gmailClientError) Error() string { return e.message }

// resolveUserGmailClient resolves the given user's Google integration, refreshes
// the token if needed, and returns a ready-to-use GmailClient. It takes only a
// context and email so it can be used from non-HTTP (background) callers. On any
// failure it returns a *gmailClientError carrying the HTTP status + message that
// the HTTP wrappers expect.
func (s *Server) resolveUserGmailClient(ctx context.Context, userEmail string) (*google.GmailClient, error) {
	integration, err := s.queries.GetGoogleIntegrationByEmail(ctx, userEmail)
	if err != nil {
		return nil, &gmailClientError{status: http.StatusBadRequest, message: "Google account not connected. Please connect your Google account in Settings."}
	}

	// Refresh token if expired
	if integration.TokenExpiry.Valid && time.Now().After(integration.TokenExpiry.Time) {
		if s.googleIntegrationOAuthClient == nil {
			return nil, &gmailClientError{status: http.StatusInternalServerError, message: "Google OAuth not configured for integrations"}
		}
		tokenResp, err := s.googleIntegrationOAuthClient.RefreshAccessToken(ctx, integration.RefreshToken)
		if err != nil {
			s.logger.Error("failed to refresh access token", "error", err)
			return nil, &gmailClientError{status: http.StatusInternalServerError, message: "Failed to refresh Google access token"}
		}

		expiry := google.CalculateExpiry(tokenResp.ExpiresIn)
		integration, err = s.queries.UpdateGoogleIntegrationTokens(ctx, db.UpdateGoogleIntegrationTokensParams{
			ID:           integration.ID,
			AccessToken:  tokenResp.AccessToken,
			RefreshToken: tokenResp.RefreshToken,
			TokenExpiry:  pgtype.Timestamptz{Time: expiry, Valid: true},
		})
		if err != nil {
			s.logger.Error("failed to update integration tokens", "error", err)
			return nil, &gmailClientError{status: http.StatusInternalServerError, message: "Failed to update Google tokens"}
		}
	}

	return google.NewGmailClient(integration.AccessToken), nil
}

// resolveServiceAccountGmailClient resolves a service account by ID, verifies user
// access, refreshes the token if needed, and returns a ready-to-use GmailClient
// along with the service account email (for audit logging). It takes only a
// context and IDs so it can be used from non-HTTP (background) callers. On any
// failure it returns a *gmailClientError carrying the HTTP status + message that
// the HTTP wrappers expect.
func (s *Server) resolveServiceAccountGmailClient(ctx context.Context, serviceAccountID pgtype.UUID, userID pgtype.UUID) (*google.GmailClient, string, error) {
	// Verify user has access to this service account
	hasAccess, err := s.queries.CheckUserServiceAccountAccess(ctx, db.CheckUserServiceAccountAccessParams{
		ServiceAccountID: serviceAccountID,
		UserID:           userID,
	})
	if err != nil {
		s.logger.Error("failed to check service account access", "error", err)
		return nil, "", &gmailClientError{status: http.StatusInternalServerError, message: "Failed to verify service account access"}
	}
	if !hasAccess {
		return nil, "", &gmailClientError{status: http.StatusForbidden, message: "You do not have access to this service account"}
	}

	// Get service account
	account, err := s.queries.GetServiceAccountByID(ctx, serviceAccountID)
	if err != nil {
		return nil, "", &gmailClientError{status: http.StatusBadRequest, message: "Service account not found"}
	}

	if !account.IsActive {
		return nil, "", &gmailClientError{status: http.StatusBadRequest, message: "Service account is disabled"}
	}

	// Refresh token if expired
	if account.TokenExpiry.Valid && time.Now().After(account.TokenExpiry.Time) {
		if s.googleIntegrationOAuthClient == nil {
			return nil, "", &gmailClientError{status: http.StatusInternalServerError, message: "Google OAuth not configured"}
		}
		tokenResp, err := s.googleIntegrationOAuthClient.RefreshAccessToken(ctx, account.RefreshToken)
		if err != nil {
			s.logger.Error("failed to refresh service account token", "error", err, "email", account.Email)
			return nil, "", &gmailClientError{status: http.StatusInternalServerError, message: "Service account token expired and refresh failed. Please ask an admin to reconnect the account."}
		}

		expiry := google.CalculateExpiry(tokenResp.ExpiresIn)
		account, err = s.queries.UpdateServiceAccountTokens(ctx, db.UpdateServiceAccountTokensParams{
			ID:           account.ID,
			AccessToken:  tokenResp.AccessToken,
			TokenExpiry:  pgtype.Timestamptz{Time: expiry, Valid: true},
			RefreshToken: tokenResp.RefreshToken,
		})
		if err != nil {
			s.logger.Error("failed to update service account tokens", "error", err)
			return nil, "", &gmailClientError{status: http.StatusInternalServerError, message: "Failed to update service account tokens"}
		}
	}

	return google.NewGmailClient(account.AccessToken), account.Email, nil
}

// writeGmailClientError translates a resolver error into an HTTP error response,
// preserving the status + message carried by a *gmailClientError.
func (s *Server) writeGmailClientError(w http.ResponseWriter, err error) {
	var ge *gmailClientError
	if errors.As(err, &ge) {
		s.errorResponse(w, ge.status, ge.message)
		return
	}
	s.errorResponse(w, http.StatusInternalServerError, "Failed to resolve Gmail client")
}

// getGmailClientForUser resolves the current user's Google integration, refreshes
// the token if needed, and returns a ready-to-use GmailClient.  On any error it
// writes the appropriate HTTP error response and returns nil.
func (s *Server) getGmailClientForUser(w http.ResponseWriter, r *http.Request) *google.GmailClient {
	user := getUserFromContext(r.Context())
	client, err := s.resolveUserGmailClient(r.Context(), user.Email)
	if err != nil {
		s.writeGmailClientError(w, err)
		return nil
	}
	return client
}

// getGmailClientForServiceAccount resolves a service account by ID, verifies user access,
// refreshes the token if needed, and returns a ready-to-use GmailClient.
// Also returns the service account email for audit logging.
// On any error it writes the appropriate HTTP error response and returns nil.
func (s *Server) getGmailClientForServiceAccount(w http.ResponseWriter, r *http.Request, serviceAccountID pgtype.UUID, userID pgtype.UUID) (*google.GmailClient, string) {
	client, email, err := s.resolveServiceAccountGmailClient(r.Context(), serviceAccountID, userID)
	if err != nil {
		s.writeGmailClientError(w, err)
		return nil, ""
	}
	return client, email
}

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

// handleCreateBulkEmailCampaign creates a new bulk-email campaign and sends
// emails to every recipient.
//
//	@Summary		Create bulk email campaign
//	@Description	Creates a new bulk-email campaign and sends emails to every recipient
//	@Tags			bulk-email
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		CreateBulkEmailCampaignRequest	true	"Campaign creation request"
//	@Success		202		{object}	BulkEmailCampaignResponse
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid request body or validation error"
//	@Failure		401		{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		429		{object}	docs.ErrorResponse	"Daily send limit exceeded"
//	@Failure		500		{object}	docs.ErrorResponse	"Server error"
//	@Router			/bulk-email/campaigns [post]
func (s *Server) handleCreateBulkEmailCampaign(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req CreateBulkEmailCampaignRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.SubjectTemplate == "" || req.BodyTemplate == "" {
		s.errorResponse(w, http.StatusBadRequest, "subjectTemplate and bodyTemplate are required")
		return
	}
	if len(req.Recipients) == 0 {
		s.errorResponse(w, http.StatusBadRequest, "recipients must not be empty")
		return
	}

	req.Recipients = dedupeRecipients(req.Recipients)
	if len(req.Recipients) == 0 {
		s.errorResponse(w, http.StatusBadRequest, "recipients must contain at least one non-blank email")
		return
	}

	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	// Resolve DB user
	dbUser, err := s.queries.GetUserByEmail(ctx, user.Email)
	if err != nil {
		s.logger.Error("failed to get user by email", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to resolve user")
		return
	}

	// Resolve Gmail client - either from service account or user's personal integration
	var gmailClient *google.GmailClient
	var serviceAccountID pgtype.UUID
	var serviceAccountEmail string
	var senderEmail string

	if req.ServiceAccountID != nil && *req.ServiceAccountID != "" {
		// Use service account
		var err error
		serviceAccountID, err = parseUUID(*req.ServiceAccountID)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "Invalid service account ID")
			return
		}

		gmailClient, serviceAccountEmail = s.getGmailClientForServiceAccount(w, r, serviceAccountID, dbUser.ID)
		if gmailClient == nil {
			return // error already written
		}
		senderEmail = serviceAccountEmail
	} else {
		// Use user's personal Google integration
		gmailClient = s.getGmailClientForUser(w, r)
		if gmailClient == nil {
			return // error already written
		}
		senderEmail = user.Email
	}

	// Rate-limit check. Quota is reserved as the LAST fallible setup step, so
	// only the campaign/recipient inserts below need to refund on failure.
	settings, err := s.queries.GetBulkEmailSettings(ctx)
	if err != nil {
		s.logger.Error("failed to get bulk email settings", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get bulk email settings")
		return
	}

	todayStart := time.Now().UTC().Truncate(24 * time.Hour)
	if settings.CountResetAt.Valid && settings.CountResetAt.Time.Before(todayStart) {
		if err := s.queries.ResetBulkEmailDailyCount(ctx); err != nil {
			s.logger.Error("failed to reset daily send count", "error", err)
		}
		settings.DailySendCount = 0
	}

	if _, err := s.queries.ReserveBulkEmailQuota(ctx, int32(len(req.Recipients))); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusTooManyRequests,
				fmt.Sprintf("Daily send limit would be exceeded. Requested: %d", len(req.Recipients)))
			return
		}
		s.logger.Error("failed to reserve bulk email quota", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to reserve send quota")
		return
	}

	// Create campaign
	campaign, err := s.queries.CreateBulkEmailCampaign(ctx, db.CreateBulkEmailCampaignParams{
		UserID:           dbUser.ID,
		SubjectTemplate:  req.SubjectTemplate,
		BodyTemplate:     req.BodyTemplate,
		ViewID:           ptrToUUID(req.ViewID),
		Status:           bulkCampaignStatusSending,
		TotalRecipients:  int32(len(req.Recipients)),
		ServiceAccountID: serviceAccountID,
	})
	if err != nil {
		s.logger.Error("failed to create bulk email campaign", "error", err)
		// The campaign will never send; give the reservation back.
		s.refundQuotaWithRetry(context.WithoutCancel(ctx), int32(len(req.Recipients)))
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create campaign")
		return
	}

	// Create recipient rows
	inserted := 0
	for _, ri := range req.Recipients {
		_, err := s.queries.CreateBulkEmailRecipient(ctx, db.CreateBulkEmailRecipientParams{
			CampaignID:   campaign.ID,
			EndUserID:    ptrToUUID(ri.EndUserID),
			EmailAddress: ri.Email,
			Status:       bulkRecipientStatusPending,
		})
		if err != nil {
			s.logger.Error("failed to create bulk email recipient", "error", err, "email", ri.Email)
			continue
		}
		inserted++
	}
	// Recipients that never got a row will never send or be counted; give
	// their share of the reservation back.
	if shortfall := len(req.Recipients) - inserted; shortfall > 0 {
		s.refundQuotaWithRetry(context.WithoutCancel(ctx), int32(shortfall))
	}

	// Send asynchronously, detached from the request context so a client
	// disconnect or proxy timeout cannot abort the campaign.
	go s.runCampaign(context.Background(), campaign, gmailClient, senderEmail)

	// Build audit details including service account info
	auditDetails := map[string]interface{}{
		"totalRecipients": len(req.Recipients),
		"status":          "queued",
		"senderEmail":     senderEmail,
	}
	if serviceAccountEmail != "" {
		auditDetails["serviceAccountEmail"] = serviceAccountEmail
		auditDetails["usingServiceAccount"] = true
	} else {
		auditDetails["usingServiceAccount"] = false
	}

	// Audit log
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    user.Email,
		UserName:     user.Name,
		Action:       audit.ActionCreate,
		ResourceType: "bulk_email_campaign",
		ResourceID:   uuidToString(campaign.ID),
		ResourceName: req.SubjectTemplate,
		Details:      auditDetails,
		Request:      r,
	})

	// Create interaction record for the primary company
	if primaryCompanyID := s.findPrimaryCampaignCompany(ctx, campaign.ID); primaryCompanyID.Valid {
		now := time.Now()
		preview := req.BodyTemplate
		if len(preview) > 200 {
			preview = preview[:200] + "..."
		}
		metadata, _ := json.Marshal(map[string]interface{}{
			"campaignId":     uuidToString(campaign.ID),
			"recipientCount": len(req.Recipients),
		})
		_, interactionErr := s.queries.UpsertInteraction(ctx, db.UpsertInteractionParams{
			CompanyID:      primaryCompanyID,
			SourceType:     "bulk_email",
			SourceRecordID: campaign.ID,
			OccurredAt:     pgtype.Timestamptz{Time: now, Valid: true},
			Title:          pgtype.Text{String: "Bulk email: " + req.SubjectTemplate, Valid: true},
			Preview:        pgtype.Text{String: preview, Valid: true},
			Metadata:       metadata,
		})
		if interactionErr != nil {
			s.logger.Error("failed to create bulk email interaction", "error", interactionErr)
		}
	}

	// Fetch updated campaign + recipients for response
	updatedCampaign, err := s.queries.GetBulkEmailCampaign(ctx, campaign.ID)
	if err != nil {
		s.logger.Error("failed to fetch updated campaign", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Campaign created but failed to fetch result")
		return
	}

	recipients, err := s.queries.ListBulkEmailRecipientsByCampaign(ctx, campaign.ID)
	if err != nil {
		s.logger.Error("failed to list campaign recipients", "error", err)
	}

	resp := toAPICampaign(updatedCampaign)
	resp.Recipients = make([]BulkEmailRecipientResponse, 0, len(recipients))
	for _, rec := range recipients {
		resp.Recipients = append(resp.Recipients, toAPIRecipient(rec))
	}

	s.jsonResponse(w, http.StatusAccepted, resp)
}

// dedupeRecipients collapses recipients by case-insensitive, trimmed email,
// dropping blanks. Server-side safety net against double-sends.
func dedupeRecipients(in []BulkEmailRecipientInput) []BulkEmailRecipientInput {
	seen := make(map[string]bool, len(in))
	out := make([]BulkEmailRecipientInput, 0, len(in))
	for _, ri := range in {
		trimmed := strings.TrimSpace(ri.Email)
		key := normalizeEmail(ri.Email)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		ri.Email = trimmed
		out = append(out, ri)
	}
	return out
}

// handleListBulkEmailCampaigns returns a paginated list of campaigns.
//
//	@Summary		List bulk email campaigns
//	@Description	Returns a paginated list of bulk email campaigns
//	@Tags			bulk-email
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			limit	query		int	false	"Maximum number of campaigns to return (default 25)"
//	@Param			offset	query		int	false	"Number of campaigns to skip (default 0)"
//	@Success		200		{array}		BulkEmailCampaignResponse
//	@Failure		401		{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		500		{object}	docs.ErrorResponse	"Server error"
//	@Router			/bulk-email/campaigns [get]
func (s *Server) handleListBulkEmailCampaigns(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	limit := 25
	offset := 0

	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	campaigns, err := s.queries.ListBulkEmailCampaigns(ctx, db.ListBulkEmailCampaignsParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		s.logger.Error("failed to list bulk email campaigns", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list campaigns")
		return
	}

	result := make([]BulkEmailCampaignResponse, 0, len(campaigns))
	for _, c := range campaigns {
		result = append(result, toAPICampaign(c))
	}

	s.jsonResponse(w, http.StatusOK, result)
}

// handleGetBulkEmailCampaign returns a single campaign with its recipients.
//
//	@Summary		Get bulk email campaign
//	@Description	Returns a single campaign with its recipients
//	@Tags			bulk-email
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Campaign ID (UUID)"
//	@Success		200	{object}	BulkEmailCampaignResponse
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid campaign ID"
//	@Failure		401	{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		404	{object}	docs.ErrorResponse	"Campaign not found"
//	@Failure		500	{object}	docs.ErrorResponse	"Server error"
//	@Router			/bulk-email/campaigns/{id} [get]
func (s *Server) handleGetBulkEmailCampaign(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "Campaign ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid campaign ID")
		return
	}

	campaign, err := s.queries.GetBulkEmailCampaign(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Campaign not found")
		return
	}

	recipients, err := s.queries.ListBulkEmailRecipientsByCampaign(ctx, id)
	if err != nil {
		s.logger.Error("failed to list campaign recipients", "error", err)
	}

	resp := toAPICampaign(campaign)
	resp.Recipients = make([]BulkEmailRecipientResponse, 0, len(recipients))
	for _, rec := range recipients {
		resp.Recipients = append(resp.Recipients, toAPIRecipient(rec))
	}

	s.jsonResponse(w, http.StatusOK, resp)
}

// handleRetryBulkEmailCampaign retries sending to all failed recipients.
//
//	@Summary		Retry bulk email campaign
//	@Description	Retries sending emails to all failed recipients in a campaign
//	@Tags			bulk-email
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Campaign ID (UUID)"
//	@Success		202	{object}	BulkEmailCampaignResponse
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid campaign ID"
//	@Failure		401	{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		404	{object}	docs.ErrorResponse	"Campaign not found"
//	@Failure		500	{object}	docs.ErrorResponse	"Server error"
//	@Router			/bulk-email/campaigns/{id}/retry [post]
func (s *Server) handleRetryBulkEmailCampaign(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()

	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "Campaign ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid campaign ID")
		return
	}

	campaign, err := s.queries.GetBulkEmailCampaign(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Campaign not found")
		return
	}

	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	// Check rate limit
	settings, err := s.queries.GetBulkEmailSettings(ctx)
	if err != nil {
		s.logger.Error("failed to get bulk email settings", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get bulk email settings")
		return
	}

	todayStart := time.Now().UTC().Truncate(24 * time.Hour)
	if settings.CountResetAt.Valid && settings.CountResetAt.Time.Before(todayStart) {
		if err := s.queries.ResetBulkEmailDailyCount(ctx); err != nil {
			s.logger.Error("failed to reset daily send count", "error", err)
		}
		settings.DailySendCount = 0
	}

	// Count failed recipients to check against limit
	failedRecipients, err := s.queries.ListFailedBulkEmailRecipients(ctx, campaign.ID)
	if err != nil {
		s.logger.Error("failed to count failed recipients", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to count failed recipients")
		return
	}

	// Resolve the campaign's original sender (service account or user integration),
	// so retries send from the same address the campaign used. Resolve BEFORE
	// reserving quota or mutating recipient state so a sender failure doesn't
	// leak the reservation or leave recipients reset-but-not-sent.
	sender, senderEmail, err := s.rebuildCampaignSender(ctx, campaign)
	if err != nil {
		s.writeGmailClientError(w, err)
		return
	}

	if _, err := s.queries.ReserveBulkEmailQuota(ctx, int32(len(failedRecipients))); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusTooManyRequests,
				fmt.Sprintf("Daily send limit would be exceeded. Requested: %d", len(failedRecipients)))
			return
		}
		s.logger.Error("failed to reserve bulk email quota", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to reserve send quota")
		return
	}

	// Reset failed recipients to pending
	if err := s.queries.ResetFailedRecipientsToRetry(ctx, campaign.ID); err != nil {
		s.logger.Error("failed to reset failed recipients", "error", err)
		// Nothing was reset, so nothing will send; give the reservation back.
		s.refundQuotaWithRetry(context.WithoutCancel(ctx), int32(len(failedRecipients)))
		s.errorResponse(w, http.StatusInternalServerError, "Failed to reset failed recipients")
		return
	}

	// Mark the campaign as sending so a restart mid-retry is resumable, then
	// re-send asynchronously (runCampaign recomputes counts from recipient rows).
	if err := s.queries.UpdateBulkEmailCampaignCounts(ctx, db.UpdateBulkEmailCampaignCountsParams{
		ID:           campaign.ID,
		SuccessCount: campaign.SuccessCount,
		FailureCount: campaign.FailureCount,
		Status:       bulkCampaignStatusSending,
	}); err != nil {
		s.logger.Error("failed to mark campaign sending for retry", "error", err)
	}
	go s.runCampaign(context.Background(), campaign, sender, senderEmail)

	// Fetch updated campaign + recipients
	updatedCampaign, err := s.queries.GetBulkEmailCampaign(ctx, campaign.ID)
	if err != nil {
		s.logger.Error("failed to fetch updated campaign", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Retry completed but failed to fetch result")
		return
	}

	recipients, err := s.queries.ListBulkEmailRecipientsByCampaign(ctx, campaign.ID)
	if err != nil {
		s.logger.Error("failed to list campaign recipients", "error", err)
	}

	resp := toAPICampaign(updatedCampaign)
	resp.Recipients = make([]BulkEmailRecipientResponse, 0, len(recipients))
	for _, rec := range recipients {
		resp.Recipients = append(resp.Recipients, toAPIRecipient(rec))
	}

	s.jsonResponse(w, http.StatusAccepted, resp)
}

// handleListBulkEmailBounces returns bounced recipients across all campaigns.
//
//	@Summary		List bulk email bounces
//	@Description	Returns bounced recipients across all campaigns with pagination
//	@Tags			bulk-email
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			limit	query		int	false	"Maximum number of bounces to return (default 25)"
//	@Param			offset	query		int	false	"Number of bounces to skip (default 0)"
//	@Success		200		{array}		BulkEmailBounceResponse
//	@Failure		401		{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		500		{object}	docs.ErrorResponse	"Server error"
//	@Router			/bulk-email/bounces [get]
func (s *Server) handleListBulkEmailBounces(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()

	limit := 25
	offset := 0

	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	bounces, err := s.queries.ListBouncedBulkEmailRecipients(ctx, db.ListBouncedBulkEmailRecipientsParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		s.logger.Error("failed to list bounced recipients", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list bounces")
		return
	}

	result := make([]BulkEmailBounceResponse, 0, len(bounces))
	for _, b := range bounces {
		result = append(result, toAPIBounce(b))
	}

	s.jsonResponse(w, http.StatusOK, result)
}

// handleDismissBulkEmailBounce marks a bounced recipient as dismissed (sent).
//
//	@Summary		Dismiss bulk email bounce
//	@Description	Marks a bounced recipient as dismissed
//	@Tags			bulk-email
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Bounce recipient ID (UUID)"
//	@Success		200	{object}	docs.MessageResponse
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid bounce ID"
//	@Failure		401	{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		500	{object}	docs.ErrorResponse	"Server error"
//	@Router			/bulk-email/bounces/{id}/dismiss [post]
func (s *Server) handleDismissBulkEmailBounce(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()

	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "Bounce ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid bounce ID")
		return
	}

	if err := s.queries.DismissBulkEmailBounce(ctx, id); err != nil {
		s.logger.Error("failed to dismiss bounce", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to dismiss bounce")
		return
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{"message": "bounce dismissed"})
}

// handleGetBulkEmailSettings returns the current bulk-email settings.
//
//	@Summary		Get bulk email settings
//	@Description	Returns the current bulk-email rate limit settings
//	@Tags			bulk-email
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{object}	BulkEmailSettingsResponse
//	@Failure		401	{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		500	{object}	docs.ErrorResponse	"Server error"
//	@Router			/bulk-email/settings [get]
func (s *Server) handleGetBulkEmailSettings(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()

	settings, err := s.getBulkEmailSettingsWithReset(ctx)
	if err != nil {
		s.logger.Error("failed to get bulk email settings", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get bulk email settings")
		return
	}

	s.jsonResponse(w, http.StatusOK, toAPISettings(settings))
}

// handleGetBulkEmailQuota returns the current bulk-email quota for non-admin users.
//
//	@Summary		Get bulk email quota
//	@Description	Returns the current bulk-email daily limit and usage
//	@Tags			bulk-email
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{object}	BulkEmailQuotaResponse
//	@Failure		401	{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		500	{object}	docs.ErrorResponse	"Server error"
//	@Router			/bulk-email/quota [get]
func (s *Server) handleGetBulkEmailQuota(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if getUserFromContext(ctx) == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	settings, err := s.getBulkEmailSettingsWithReset(ctx)
	if err != nil {
		s.logger.Error("failed to get bulk email settings", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get bulk email settings")
		return
	}

	s.jsonResponse(w, http.StatusOK, toAPIQuota(settings))
}

// handleUpdateBulkEmailSettings updates the bulk-email daily send limit (admin only).
//
//	@Summary		Update bulk email settings
//	@Description	Updates the bulk-email daily send limit (admin only)
//	@Tags			bulk-email
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		UpdateBulkEmailSettingsRequest	true	"Settings update request"
//	@Success		200		{object}	BulkEmailSettingsResponse
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid request body or validation error"
//	@Failure		401		{object}	docs.ErrorResponse	"Not authenticated"
//	@Failure		403		{object}	docs.ErrorResponse	"Admin access required"
//	@Failure		500		{object}	docs.ErrorResponse	"Server error"
//	@Router			/bulk-email/settings [put]
func (s *Server) handleUpdateBulkEmailSettings(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()
	user := getUserFromContext(ctx)

	var req UpdateBulkEmailSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.DailySendLimit <= 0 {
		s.errorResponse(w, http.StatusBadRequest, "dailySendLimit must be greater than 0")
		return
	}

	// Get current settings to obtain the ID
	currentSettings, err := s.queries.GetBulkEmailSettings(ctx)
	if err != nil {
		s.logger.Error("failed to get current bulk email settings", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get current settings")
		return
	}

	updatedSettings, err := s.queries.UpdateBulkEmailSettings(ctx, db.UpdateBulkEmailSettingsParams{
		ID:             currentSettings.ID,
		DailySendLimit: int32(req.DailySendLimit),
	})
	if err != nil {
		s.logger.Error("failed to update bulk email settings", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update settings")
		return
	}

	// Audit log
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    user.Email,
		UserName:     user.Name,
		Action:       audit.ActionUpdate,
		ResourceType: "bulk_email_settings",
		ResourceID:   uuidToString(currentSettings.ID),
		Details: map[string]interface{}{
			"oldLimit": currentSettings.DailySendLimit,
			"newLimit": req.DailySendLimit,
		},
		Request: r,
	})

	s.jsonResponse(w, http.StatusOK, toAPISettings(updatedSettings))
}
