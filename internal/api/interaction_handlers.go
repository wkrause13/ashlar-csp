package api

import (
	"encoding/json"
	"net/http"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/db"
)

// Ensure docs package is imported for Swagger annotations
var _ = docs.ErrorResponse{}

// SetInteractionPinnedRequest represents a request to pin/unpin an interaction
type SetInteractionPinnedRequest struct {
	IsPinned bool `json:"isPinned"`
}

// SetInteractionPinnedResponse represents the response after pinning/unpinning
type SetInteractionPinnedResponse struct {
	ID       string `json:"id"`
	IsPinned bool   `json:"isPinned"`
}

// handleSetInteractionPinned sets or unsets an interaction as pinned
//
//	@Summary		Set interaction pinned status
//	@Description	Pins or unpins an interaction for the account timeline
//	@Tags			interactions
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Interaction ID (UUID)"
//	@Param			request	body		SetInteractionPinnedRequest	true	"Pinned status"
//	@Success		200		{object}	SetInteractionPinnedResponse	"Updated pinned status"
//	@Failure		400		{object}	docs.ErrorResponse				"Invalid interaction ID or request body"
//	@Failure		500		{object}	docs.ErrorResponse				"Failed to update pinned status"
//	@Router			/interactions/{id}/pinned [patch]
func (s *Server) handleSetInteractionPinned(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	interactionID := r.PathValue("id")

	interactionUUID, err := parseUUID(interactionID)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid interaction ID")
		return
	}

	var req SetInteractionPinnedRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Update the pinned status
	err = s.queries.SetInteractionPinned(ctx, db.SetInteractionPinnedParams{
		ID:       interactionUUID,
		IsPinned: req.IsPinned,
	})
	if err != nil {
		s.logger.Error("failed to update interaction pinned status", "error", err, "id", interactionID)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update pinned status")
		return
	}

	s.jsonResponse(w, http.StatusOK, SetInteractionPinnedResponse{
		ID:       interactionID,
		IsPinned: req.IsPinned,
	})
}

// handleGetInteractionPinned gets the pinned status of an interaction
//
//	@Summary		Get interaction pinned status
//	@Description	Returns the pinned status of an interaction
//	@Tags			interactions
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string							true	"Interaction ID (UUID)"
//	@Success		200	{object}	SetInteractionPinnedResponse	"Pinned status"
//	@Failure		400	{object}	docs.ErrorResponse				"Invalid interaction ID"
//	@Failure		404	{object}	docs.ErrorResponse				"Interaction not found"
//	@Router			/interactions/{id}/pinned [get]
func (s *Server) handleGetInteractionPinned(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	interactionID := r.PathValue("id")

	interactionUUID, err := parseUUID(interactionID)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid interaction ID")
		return
	}

	isPinned, err := s.queries.GetInteractionPinnedStatus(ctx, interactionUUID)
	if err != nil {
		s.logger.Error("failed to get interaction pinned status", "error", err, "id", interactionID)
		s.errorResponse(w, http.StatusNotFound, "Interaction not found")
		return
	}

	s.jsonResponse(w, http.StatusOK, SetInteractionPinnedResponse{
		ID:       interactionID,
		IsPinned: isPinned,
	})
}
