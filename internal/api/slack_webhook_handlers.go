package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// SlackWebhook represents a Slack webhook for the API
type SlackWebhook struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Description      *string `json:"description,omitempty"`
	DefaultChannel   *string `json:"defaultChannel,omitempty"`
	IsActive         bool    `json:"isActive"`
	LastUsedAt       *string `json:"lastUsedAt,omitempty"`
	LastErrorAt      *string `json:"lastErrorAt,omitempty"`
	LastErrorMessage *string `json:"lastErrorMessage,omitempty"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt"`
}

// CreateSlackWebhookRequest represents a request to create a Slack webhook
type CreateSlackWebhookRequest struct {
	Name           string  `json:"name"`
	Description    *string `json:"description,omitempty"`
	WebhookURL     string  `json:"webhookUrl"`
	DefaultChannel *string `json:"defaultChannel,omitempty"`
}

// UpdateSlackWebhookRequest represents a request to update a Slack webhook
type UpdateSlackWebhookRequest struct {
	Name           *string `json:"name,omitempty"`
	Description    *string `json:"description,omitempty"`
	WebhookURL     *string `json:"webhookUrl,omitempty"`
	DefaultChannel *string `json:"defaultChannel,omitempty"`
	IsActive       *bool   `json:"isActive,omitempty"`
}

func toAPISlackWebhook(w db.SlackWebhook) SlackWebhook {
	webhook := SlackWebhook{
		ID:             uuidToString(w.ID),
		Name:           w.Name,
		Description:    textToPtr(w.Description),
		DefaultChannel: textToPtr(w.DefaultChannel),
		IsActive:       w.IsActive,
	}
	if w.LastUsedAt.Valid {
		t := w.LastUsedAt.Time.Format(time.RFC3339)
		webhook.LastUsedAt = &t
	}
	if w.LastErrorAt.Valid {
		t := w.LastErrorAt.Time.Format(time.RFC3339)
		webhook.LastErrorAt = &t
	}
	if w.LastErrorMessage.Valid {
		webhook.LastErrorMessage = &w.LastErrorMessage.String
	}
	if w.CreatedAt.Valid {
		webhook.CreatedAt = w.CreatedAt.Time.Format(time.RFC3339)
	}
	if w.UpdatedAt.Valid {
		webhook.UpdatedAt = w.UpdatedAt.Time.Format(time.RFC3339)
	}
	return webhook
}

// handleListSlackWebhooks handles GET /api/slack-webhooks
//
//	@Summary		List Slack webhooks
//	@Description	Returns all configured Slack webhooks for sending notifications
//	@Tags			slack
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{array}		SlackWebhook
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/slack-webhooks [get]
func (s *Server) handleListSlackWebhooks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	webhooks, err := s.queries.ListSlackWebhooks(ctx)
	if err != nil {
		s.logger.Error("failed to list slack webhooks", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list webhooks")
		return
	}

	result := make([]SlackWebhook, len(webhooks))
	for i, wh := range webhooks {
		result[i] = toAPISlackWebhook(wh)
	}

	s.jsonResponse(w, http.StatusOK, result)
}

// handleGetSlackWebhook handles GET /api/slack-webhooks/{id}
//
//	@Summary		Get Slack webhook
//	@Description	Returns a specific Slack webhook by ID
//	@Tags			slack
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Webhook ID"
//	@Success		200	{object}	SlackWebhook
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Router			/slack-webhooks/{id} [get]
func (s *Server) handleGetSlackWebhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid webhook ID")
		return
	}

	webhook, err := s.queries.GetSlackWebhookByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Webhook not found")
		return
	}

	s.jsonResponse(w, http.StatusOK, toAPISlackWebhook(webhook))
}

// handleCreateSlackWebhook handles POST /api/slack-webhooks
//
//	@Summary		Create Slack webhook
//	@Description	Creates a new Slack webhook configuration. Requires admin privileges.
//	@Tags			slack
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		CreateSlackWebhookRequest	true	"Webhook configuration"
//	@Success		201		{object}	SlackWebhook
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		403		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/slack-webhooks [post]
func (s *Server) handleCreateSlackWebhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Require admin for webhook management
	if !s.requireAdmin(w, r) {
		return
	}

	var req CreateSlackWebhookRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Name == "" {
		s.errorResponse(w, http.StatusBadRequest, "Name is required")
		return
	}
	if req.WebhookURL == "" {
		s.errorResponse(w, http.StatusBadRequest, "Webhook URL is required")
		return
	}

	// Get current user ID
	userID := s.getCurrentUserID(ctx)

	webhook, err := s.queries.CreateSlackWebhook(ctx, db.CreateSlackWebhookParams{
		Name:            req.Name,
		Description:     ptrToText(req.Description),
		WebhookUrl:      req.WebhookURL,
		DefaultChannel:  ptrToText(req.DefaultChannel),
		IsActive:        true,
		CreatedByUserID: userID,
	})
	if err != nil {
		s.logger.Error("failed to create slack webhook", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create webhook")
		return
	}

	s.jsonResponse(w, http.StatusCreated, toAPISlackWebhook(webhook))
}

// handleUpdateSlackWebhook handles PUT /api/slack-webhooks/{id}
//
//	@Summary		Update Slack webhook
//	@Description	Updates an existing Slack webhook configuration. Requires admin privileges.
//	@Tags			slack
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Webhook ID"
//	@Param			request	body		UpdateSlackWebhookRequest	true	"Updated webhook configuration"
//	@Success		200		{object}	SlackWebhook
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		403		{object}	docs.ErrorResponse
//	@Failure		404		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/slack-webhooks/{id} [put]
func (s *Server) handleUpdateSlackWebhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Require admin for webhook management
	if !s.requireAdmin(w, r) {
		return
	}

	idStr := r.PathValue("id")
	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid webhook ID")
		return
	}

	// Get existing webhook
	existing, err := s.queries.GetSlackWebhookByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Webhook not found")
		return
	}

	var req UpdateSlackWebhookRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Apply updates
	name := existing.Name
	if req.Name != nil {
		name = *req.Name
	}
	description := existing.Description
	if req.Description != nil {
		description = ptrToText(req.Description)
	}
	webhookURL := existing.WebhookUrl
	if req.WebhookURL != nil {
		webhookURL = *req.WebhookURL
	}
	defaultChannel := existing.DefaultChannel
	if req.DefaultChannel != nil {
		defaultChannel = ptrToText(req.DefaultChannel)
	}
	isActive := existing.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	webhook, err := s.queries.UpdateSlackWebhook(ctx, db.UpdateSlackWebhookParams{
		ID:             id,
		Name:           name,
		Description:    description,
		WebhookUrl:     webhookURL,
		DefaultChannel: defaultChannel,
		IsActive:       isActive,
	})
	if err != nil {
		s.logger.Error("failed to update slack webhook", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update webhook")
		return
	}

	s.jsonResponse(w, http.StatusOK, toAPISlackWebhook(webhook))
}

// handleGetSlackWebhookUsage handles GET /api/slack-webhooks/{id}/usage
//
//	@Summary		Get Slack webhook usage
//	@Description	Returns which triggers are using this Slack webhook
//	@Tags			slack
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Webhook ID"
//	@Success		200	{object}	object{triggers=[]object{id=string,name=string},count=int}
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/slack-webhooks/{id}/usage [get]
func (s *Server) handleGetSlackWebhookUsage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	idStr := r.PathValue("id")
	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid webhook ID")
		return
	}

	// Verify webhook exists
	_, err = s.queries.GetSlackWebhookByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Webhook not found")
		return
	}

	// Find triggers using this webhook by ID
	triggers, err := s.queries.GetTriggersUsingSlackWebhook(ctx, id)
	if err != nil {
		s.logger.Error("failed to get triggers using webhook", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to check webhook usage")
		return
	}

	result := make([]map[string]string, len(triggers))
	for i, t := range triggers {
		result[i] = map[string]string{
			"id":   uuidToString(t.ID),
			"name": t.Name,
		}
	}

	s.jsonResponse(w, http.StatusOK, map[string]interface{}{
		"triggers": result,
		"count":    len(triggers),
	})
}

// handleDeleteSlackWebhook handles DELETE /api/slack-webhooks/{id}
//
//	@Summary		Delete Slack webhook
//	@Description	Deletes a Slack webhook. Returns 409 if webhook is in use by triggers. Use force=true to also remove Slack actions from impacted triggers. Requires admin privileges.
//	@Tags			slack
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id		path	string	true	"Webhook ID"
//	@Param			force	query	bool	false	"Force delete and remove webhook from triggers"
//	@Success		204		"Webhook deleted"
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		403		{object}	docs.ErrorResponse
//	@Failure		404		{object}	docs.ErrorResponse
//	@Failure		409		{object}	object{error=string,triggers=[]object{id=string,name=string},count=int}
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/slack-webhooks/{id} [delete]
func (s *Server) handleDeleteSlackWebhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Require admin for webhook management
	if !s.requireAdmin(w, r) {
		return
	}

	idStr := r.PathValue("id")
	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid webhook ID")
		return
	}

	// Verify webhook exists
	_, err = s.queries.GetSlackWebhookByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Webhook not found")
		return
	}

	// Check for triggers using this webhook by ID
	triggers, err := s.queries.GetTriggersUsingSlackWebhook(ctx, id)
	if err != nil {
		s.logger.Error("failed to check webhook usage", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to check webhook usage")
		return
	}

	// If force=true, delete the actions first
	forceDelete := r.URL.Query().Get("force") == "true"

	if len(triggers) > 0 && !forceDelete {
		// Return 409 Conflict with the list of impacted triggers
		result := make([]map[string]string, len(triggers))
		for i, t := range triggers {
			result[i] = map[string]string{
				"id":   uuidToString(t.ID),
				"name": t.Name,
			}
		}
		s.jsonResponse(w, http.StatusConflict, map[string]interface{}{
			"error":    "Webhook is in use by triggers",
			"triggers": result,
			"count":    len(triggers),
		})
		return
	}

	// If there are triggers and force=true, remove the actions first
	if len(triggers) > 0 && forceDelete {
		if err := s.queries.DeleteSlackActionsForWebhook(ctx, id); err != nil {
			s.logger.Error("failed to delete slack actions for webhook", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to remove webhook from triggers")
			return
		}
		s.logger.Info("removed slack actions for webhook", "webhookID", uuidToString(id), "trigger_count", len(triggers))
	}

	// Delete the webhook
	if err := s.queries.DeleteSlackWebhook(ctx, id); err != nil {
		s.logger.Error("failed to delete slack webhook", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete webhook")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// handleTestSlackWebhook handles POST /api/slack-webhooks/{id}/test
//
//	@Summary		Test Slack webhook
//	@Description	Sends a test message to the Slack webhook to verify it is configured correctly
//	@Tags			slack
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Webhook ID"
//	@Success		200	{object}	object{success=bool,message=string}
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Router			/slack-webhooks/{id}/test [post]
func (s *Server) handleTestSlackWebhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	idStr := r.PathValue("id")
	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid webhook ID")
		return
	}

	webhook, err := s.queries.GetSlackWebhookByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Webhook not found")
		return
	}

	// Send test message to Slack
	testResult, testErr := sendSlackTestMessage(ctx, webhook.WebhookUrl, webhook.DefaultChannel)
	if testErr != nil {
		// Record the error
		_ = s.queries.UpdateSlackWebhookError(ctx, db.UpdateSlackWebhookErrorParams{
			ID:               id,
			LastErrorMessage: pgtype.Text{String: testErr.Error(), Valid: true},
		})
		s.errorResponse(w, http.StatusBadRequest, "Webhook test failed: "+testErr.Error())
		return
	}

	// Clear any previous errors and update last used
	_ = s.queries.ClearSlackWebhookError(ctx, id)
	_ = s.queries.UpdateSlackWebhookLastUsed(ctx, id)

	s.jsonResponse(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"message": testResult,
	})
}

// sendSlackTestMessage sends a test message to Slack webhook
func sendSlackTestMessage(ctx context.Context, webhookURL string, channel pgtype.Text) (string, error) {
	payload := map[string]interface{}{
		"text": ":white_check_mark: *Customer360 Webhook Test*\n\nThis is a test message from Customer360. Your webhook is configured correctly!",
	}

	// Override channel if specified
	if channel.Valid && channel.String != "" {
		payload["channel"] = channel.String
	}

	jsonPayload, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("failed to marshal payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(jsonPayload))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("slack returned %d: %s", resp.StatusCode, string(body))
	}

	return "Test message sent successfully", nil
}
