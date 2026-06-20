package api

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/solo-io/customer360/internal/slack"
)

// SlackConfig holds Slack-related configuration for the API server
type SlackConfig struct {
	BotToken      string
	SigningSecret string
}

// handleSlackEvents handles POST /api/slack/events
//
//	@Summary		Slack Events API receiver
//	@Description	Receives Slack Events API deliveries (messages, reactions, url_verification challenges). Public endpoint — authenticated via Slack signing-secret HMAC headers, not cookie/API key. Responds 200 immediately and processes events asynchronously.
//	@Tags			slack
//	@Accept			json
//	@Produce		json
//	@Param			X-Slack-Signature			header	string	true	"Slack signing-secret HMAC signature (v0=...)"
//	@Param			X-Slack-Request-Timestamp	header	string	true	"Unix timestamp of the request used in signature verification"
//	@Success		200	{string}	string				"Event acknowledged (or url_verification challenge echo)"
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid JSON"
//	@Failure		401	{object}	docs.ErrorResponse	"Invalid signature"
//	@Failure		503	{object}	docs.ErrorResponse	"Slack integration not configured"
//	@Router			/slack/events [post]
func (s *Server) handleSlackEvents(w http.ResponseWriter, r *http.Request) {
	// Check if Slack is configured
	if s.slackConfig == nil || s.slackConfig.SigningSecret == "" {
		s.logger.Warn("Slack events received but Slack is not configured")
		s.errorResponse(w, http.StatusServiceUnavailable, "Slack integration not configured")
		return
	}

	// Verify signature
	body, err := slack.VerifySignature(r, s.slackConfig.SigningSecret)
	if err != nil {
		s.logger.Warn("Slack signature verification failed", "error", err)
		s.errorResponse(w, http.StatusUnauthorized, "Invalid signature")
		return
	}

	// Parse event wrapper
	var wrapper slack.EventWrapper
	if err := json.Unmarshal(body, &wrapper); err != nil {
		s.logger.Error("failed to parse Slack event", "error", err)
		s.errorResponse(w, http.StatusBadRequest, "Invalid JSON")
		return
	}

	// Handle URL verification challenge
	if wrapper.Type == "url_verification" {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte(wrapper.Challenge))
		return
	}

	// Acknowledge immediately (must respond within 3 seconds)
	w.WriteHeader(http.StatusOK)

	// Process event asynchronously
	if wrapper.Type == "event_callback" {
		go s.processSlackEvent(wrapper.Event)
	}
}

// processSlackEvent processes a Slack event asynchronously
func (s *Server) processSlackEvent(event slack.Event) {
	// Create background context since we're in a goroutine
	ctx := context.Background()

	if s.slackConfig == nil || s.slackConfig.BotToken == "" {
		s.logger.Error("Slack bot token not configured")
		return
	}

	client := slack.NewClient(s.slackConfig.BotToken)
	processor := slack.NewProcessor(client, s.queries, s.logger)

	switch event.Type {
	case "message":
		// Skip message subtypes we don't want to process
		switch event.Subtype {
		case "message_changed", "message_deleted", "channel_join", "channel_leave", "bot_message":
			return
		}
		// Also skip if no user (additional safety for bot messages)
		if event.User == "" {
			return
		}
		if err := processor.ProcessMessageEvent(ctx, event); err != nil {
			s.logger.Error("failed to process message event", "error", err)
		}

	case "reaction_added":
		if err := processor.ProcessReactionEvent(ctx, event); err != nil {
			s.logger.Error("failed to process reaction event", "error", err)
		}
	}
}
