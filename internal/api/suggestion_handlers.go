// internal/api/suggestion_handlers.go
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/db"
)

// Ensure docs package is imported for Swagger annotations
var _ = docs.ErrorResponse{}

// ---------------------------------------------------------------------------
// Response types
// ---------------------------------------------------------------------------

// SuggestionResponse represents a suggestion in API responses
type SuggestionResponse struct {
	ID              string              `json:"id"`
	CompanyID       string              `json:"companyId"`
	SuggestionType  string              `json:"suggestionType"`
	TargetID        string              `json:"targetId"`
	ProposedData    json.RawMessage     `json:"proposedData"`
	Reasoning       string              `json:"reasoning"`
	SourceType      *string             `json:"sourceType,omitempty"`
	SourceID        *string             `json:"sourceId,omitempty"`
	Confidence      float32             `json:"confidence"`
	Status          string              `json:"status"`
	DismissedReason *string             `json:"dismissedReason,omitempty"`
	ReviewedBy      *SuggestionReviewer `json:"reviewedBy,omitempty"`
	ReviewedAt      *string             `json:"reviewedAt,omitempty"`
	CreatedAt       string              `json:"createdAt"`
}

// SuggestionReviewer represents who reviewed a suggestion
type SuggestionReviewer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SuggestionCountResponse represents a suggestion count
type SuggestionCountResponse struct {
	Count int64 `json:"count"`
}

// ---------------------------------------------------------------------------
// Request types
// ---------------------------------------------------------------------------

// DismissSuggestionRequest is the request body for dismissing a suggestion
type DismissSuggestionRequest struct {
	Reason *string `json:"reason,omitempty"`
}

// ---------------------------------------------------------------------------
// Conversion helpers
// ---------------------------------------------------------------------------

func toSuggestionResponse(row db.ListPendingSuggestionsByCompanyRow) SuggestionResponse {
	resp := SuggestionResponse{
		ID:              uuidToString(row.ID),
		CompanyID:       uuidToString(row.CompanyID),
		SuggestionType:  row.SuggestionType,
		TargetID:        uuidToString(row.TargetID),
		ProposedData:    json.RawMessage(row.ProposedData),
		Reasoning:       row.Reasoning,
		SourceType:      textToPtr(row.SourceType),
		SourceID:        uuidToPtr(row.SourceID),
		Confidence:      row.Confidence,
		Status:          row.Status,
		DismissedReason: textToPtr(row.DismissedReason),
		CreatedAt:       row.CreatedAt.Time.Format(time.RFC3339),
	}

	if row.ReviewedAt.Valid {
		t := row.ReviewedAt.Time.Format(time.RFC3339)
		resp.ReviewedAt = &t
	}

	if row.ReviewedByUserID.Valid && row.ReviewedByName.Valid {
		resp.ReviewedBy = &SuggestionReviewer{
			ID:   uuidToString(row.ReviewedByUserID),
			Name: row.ReviewedByName.String,
		}
	}

	return resp
}

func getSuggestionRowToResponse(row db.GetSuggestionRow) SuggestionResponse {
	resp := SuggestionResponse{
		ID:              uuidToString(row.ID),
		CompanyID:       uuidToString(row.CompanyID),
		SuggestionType:  row.SuggestionType,
		TargetID:        uuidToString(row.TargetID),
		ProposedData:    json.RawMessage(row.ProposedData),
		Reasoning:       row.Reasoning,
		SourceType:      textToPtr(row.SourceType),
		SourceID:        uuidToPtr(row.SourceID),
		Confidence:      row.Confidence,
		Status:          row.Status,
		DismissedReason: textToPtr(row.DismissedReason),
		CreatedAt:       row.CreatedAt.Time.Format(time.RFC3339),
	}

	if row.ReviewedAt.Valid {
		t := row.ReviewedAt.Time.Format(time.RFC3339)
		resp.ReviewedAt = &t
	}

	if row.ReviewedByUserID.Valid && row.ReviewedByName.Valid {
		resp.ReviewedBy = &SuggestionReviewer{
			ID:   uuidToString(row.ReviewedByUserID),
			Name: row.ReviewedByName.String,
		}
	}

	return resp
}

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

// handleListSuggestions handles GET /api/companies/{id}/suggestions
//
//	@Summary		List pending suggestions for a company
//	@Description	Returns pending suggestions for a company, optionally filtered by type
//	@Tags			suggestions
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id		path		string					true	"Company ID (UUID)"
//	@Param			type	query		string					false	"Filter by suggestion type"
//	@Success		200		{array}		SuggestionResponse		"List of pending suggestions"
//	@Failure		400		{object}	docs.ErrorResponse		"Invalid company ID"
//	@Failure		500		{object}	docs.ErrorResponse		"Failed to list suggestions"
//	@Router			/companies/{id}/suggestions [get]
func (s *Server) handleListSuggestions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyIDStr := r.PathValue("id")

	var companyID pgtype.UUID
	if err := companyID.Scan(companyIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
		return
	}

	suggestions, err := s.queries.ListPendingSuggestionsByCompany(ctx, companyID)
	if err != nil {
		s.logger.Error("failed to list suggestions", "error", err, "company_id", companyIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list suggestions")
		return
	}

	// Filter by type if query param is present
	typeFilter := r.URL.Query().Get("type")

	response := make([]SuggestionResponse, 0, len(suggestions))
	for _, sug := range suggestions {
		if typeFilter != "" && sug.SuggestionType != typeFilter {
			continue
		}
		response = append(response, toSuggestionResponse(sug))
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleCountSuggestions handles GET /api/companies/{id}/suggestions/count
//
//	@Summary		Count pending suggestions for a company
//	@Description	Returns the count of pending suggestions for a company
//	@Tags			suggestions
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string						true	"Company ID (UUID)"
//	@Success		200	{object}	SuggestionCountResponse		"Pending suggestion count"
//	@Failure		400	{object}	docs.ErrorResponse			"Invalid company ID"
//	@Failure		500	{object}	docs.ErrorResponse			"Failed to count suggestions"
//	@Router			/companies/{id}/suggestions/count [get]
func (s *Server) handleCountSuggestions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyIDStr := r.PathValue("id")

	var companyID pgtype.UUID
	if err := companyID.Scan(companyIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
		return
	}

	count, err := s.queries.CountPendingSuggestionsByCompany(ctx, companyID)
	if err != nil {
		s.logger.Error("failed to count suggestions", "error", err, "company_id", companyIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to count suggestions")
		return
	}

	s.jsonResponse(w, http.StatusOK, SuggestionCountResponse{Count: count})
}

// handleApproveSuggestion handles PUT /api/suggestions/{id}/approve
//
//	@Summary		Approve a suggestion
//	@Description	Approves a pending suggestion and auto-dismisses competing suggestions for the same target
//	@Tags			suggestions
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string				true	"Suggestion ID (UUID)"
//	@Success		200	{object}	SuggestionResponse	"Approved suggestion"
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid suggestion ID or suggestion is not pending"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to approve suggestion"
//	@Router			/suggestions/{id}/approve [put]
func (s *Server) handleApproveSuggestion(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	var suggestionID pgtype.UUID
	if err := suggestionID.Scan(idStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid suggestion ID")
		return
	}

	// Get the suggestion to verify it's pending
	suggestion, err := s.queries.GetSuggestion(ctx, suggestionID)
	if err != nil {
		s.logger.Error("failed to get suggestion", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusNotFound, "Suggestion not found")
		return
	}

	if suggestion.Status != "pending" {
		s.errorResponse(w, http.StatusBadRequest, "Suggestion is not pending")
		return
	}

	userID := s.getCurrentUserID(ctx)

	// Use a transaction to approve and dismiss competitors atomically
	tx, err := s.txBeginner.Begin(ctx)
	if err != nil {
		s.logger.Error("failed to begin transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	defer tx.Rollback(ctx)

	qtx := s.queriesFor(tx)

	// Apply the proposed changes based on suggestion type
	if err := s.applySuggestion(ctx, qtx, suggestion, userID); err != nil {
		s.logger.Error("failed to apply suggestion", "error", err, "id", idStr, "type", suggestion.SuggestionType)
		s.errorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to apply suggestion: %v", err))
		return
	}

	// Approve the suggestion
	_, err = qtx.ApproveSuggestion(ctx, db.ApproveSuggestionParams{
		ID:               suggestionID,
		ReviewedByUserID: userID,
	})
	if err != nil {
		s.logger.Error("failed to approve suggestion", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to approve suggestion")
		return
	}

	// Auto-dismiss competing suggestions (same target_id, different id)
	err = qtx.DismissCompetingSuggestions(ctx, db.DismissCompetingSuggestionsParams{
		TargetID:         suggestion.TargetID,
		ID:               suggestionID,
		ReviewedByUserID: userID,
	})
	if err != nil {
		s.logger.Error("failed to dismiss competing suggestions", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to dismiss competing suggestions")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		s.logger.Error("failed to commit transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to approve suggestion")
		return
	}

	// Re-fetch to get the full response with reviewer name
	approved, err := s.queries.GetSuggestion(ctx, suggestionID)
	if err != nil {
		s.logger.Error("failed to re-fetch approved suggestion", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Suggestion approved but failed to fetch result")
		return
	}

	s.jsonResponse(w, http.StatusOK, getSuggestionRowToResponse(approved))
}

// handleDismissSuggestion handles PUT /api/suggestions/{id}/dismiss
//
//	@Summary		Dismiss a suggestion
//	@Description	Dismisses a pending suggestion with an optional reason
//	@Tags			suggestions
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Suggestion ID (UUID)"
//	@Param			request	body		DismissSuggestionRequest	false	"Dismiss reason"
//	@Success		200		{object}	SuggestionResponse			"Dismissed suggestion"
//	@Failure		400		{object}	docs.ErrorResponse			"Invalid suggestion ID or suggestion is not pending"
//	@Failure		500		{object}	docs.ErrorResponse			"Failed to dismiss suggestion"
//	@Router			/suggestions/{id}/dismiss [put]
func (s *Server) handleDismissSuggestion(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	var suggestionID pgtype.UUID
	if err := suggestionID.Scan(idStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid suggestion ID")
		return
	}

	// Get the suggestion to verify it's pending
	suggestion, err := s.queries.GetSuggestion(ctx, suggestionID)
	if err != nil {
		s.logger.Error("failed to get suggestion", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusNotFound, "Suggestion not found")
		return
	}

	if suggestion.Status != "pending" {
		s.errorResponse(w, http.StatusBadRequest, "Suggestion is not pending")
		return
	}

	// Parse optional request body
	var req DismissSuggestionRequest
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
			return
		}
	}

	userID := s.getCurrentUserID(ctx)

	var dismissedReason pgtype.Text
	if req.Reason != nil && *req.Reason != "" {
		dismissedReason = pgtype.Text{String: *req.Reason, Valid: true}
	}

	_, err = s.queries.DismissSuggestion(ctx, db.DismissSuggestionParams{
		ID:               suggestionID,
		ReviewedByUserID: userID,
		DismissedReason:  dismissedReason,
	})
	if err != nil {
		s.logger.Error("failed to dismiss suggestion", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to dismiss suggestion")
		return
	}

	// Re-fetch to get the full response with reviewer name
	dismissed, err := s.queries.GetSuggestion(ctx, suggestionID)
	if err != nil {
		s.logger.Error("failed to re-fetch dismissed suggestion", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Suggestion dismissed but failed to fetch result")
		return
	}

	s.jsonResponse(w, http.StatusOK, getSuggestionRowToResponse(dismissed))
}

// ---------------------------------------------------------------------------
// Suggestion application logic
// ---------------------------------------------------------------------------

// applySuggestion applies the proposed changes from a suggestion to the actual
// entities. It runs within the caller's transaction.
func (s *Server) applySuggestion(ctx context.Context, qtx db.Querier, suggestion db.GetSuggestionRow, userID pgtype.UUID) error {
	var proposed map[string]interface{}
	if err := json.Unmarshal(suggestion.ProposedData, &proposed); err != nil {
		return fmt.Errorf("parsing proposed data: %w", err)
	}

	switch suggestion.SuggestionType {
	case "create_environment":
		return s.applyCreateEnvironment(ctx, qtx, suggestion.CompanyID, proposed, userID)
	case "update_environment":
		return s.applyUpdateEnvironment(ctx, qtx, suggestion.TargetID, proposed, userID)
	case "create_product":
		return s.applyCreateProduct(ctx, qtx, suggestion.TargetID, proposed, userID)
	case "update_product":
		return s.applyUpdateProduct(ctx, qtx, suggestion.TargetID, proposed, userID)
	case "create_team":
		return s.applyCreateTeam(ctx, qtx, suggestion.CompanyID, proposed, userID)
	case "update_team":
		return s.applyUpdateTeam(ctx, qtx, suggestion.TargetID, proposed, userID)
	default:
		s.logger.Warn("unknown suggestion type, skipping apply", "type", suggestion.SuggestionType)
		return nil
	}
}

func proposedString(proposed map[string]interface{}, key string) pgtype.Text {
	if v, ok := proposed[key]; ok {
		if s, ok := v.(string); ok && s != "" {
			return pgtype.Text{String: s, Valid: true}
		}
	}
	return pgtype.Text{}
}

func (s *Server) applyCreateEnvironment(ctx context.Context, qtx db.Querier, companyID pgtype.UUID, proposed map[string]interface{}, userID pgtype.UUID) error {
	name, _ := proposed["name"].(string)
	if name == "" {
		name = "New Environment"
	}

	_, err := qtx.CreateEnvironment(ctx, db.CreateEnvironmentParams{
		CompanyID:         companyID,
		Name:              name,
		CloudProvider:     proposedString(proposed, "cloud_provider"),
		Platform:          proposedString(proposed, "platform"),
		KubernetesVersion: proposedString(proposed, "kubernetes_version"),
		Notes:             proposedString(proposed, "notes"),
		UpdatedByUserID:   userID,
	})
	return err
}

func (s *Server) applyUpdateEnvironment(ctx context.Context, qtx db.Querier, targetID pgtype.UUID, proposed map[string]interface{}, userID pgtype.UUID) error {
	_, err := qtx.UpdateEnvironment(ctx, db.UpdateEnvironmentParams{
		ID:                targetID,
		UpdatedByUserID:   userID,
		Name:              proposedString(proposed, "name"),
		CloudProvider:     proposedString(proposed, "cloud_provider"),
		Platform:          proposedString(proposed, "platform"),
		KubernetesVersion: proposedString(proposed, "kubernetes_version"),
		Notes:             proposedString(proposed, "notes"),
	})
	return err
}

func (s *Server) applyCreateProduct(ctx context.Context, qtx db.Querier, envID pgtype.UUID, proposed map[string]interface{}, userID pgtype.UUID) error {
	productName, _ := proposed["product_name"].(string)
	if productName == "" {
		return fmt.Errorf("product_name is required in proposed data")
	}

	_, err := qtx.CreateProduct(ctx, db.CreateProductParams{
		EnvironmentID:   envID,
		ProductName:     productName,
		ProductVersion:  proposedString(proposed, "product_version"),
		Distribution:    proposedString(proposed, "distribution"),
		Features:        []string{},
		UpdatedByUserID: userID,
	})
	return err
}

func (s *Server) applyUpdateProduct(ctx context.Context, qtx db.Querier, targetID pgtype.UUID, proposed map[string]interface{}, userID pgtype.UUID) error {
	_, err := qtx.UpdateProduct(ctx, db.UpdateProductParams{
		ID:              targetID,
		UpdatedByUserID: userID,
		ProductName:     proposedString(proposed, "product_name"),
		ProductVersion:  proposedString(proposed, "product_version"),
		Distribution:    proposedString(proposed, "distribution"),
	})
	return err
}

func (s *Server) applyCreateTeam(ctx context.Context, qtx db.Querier, companyID pgtype.UUID, proposed map[string]interface{}, userID pgtype.UUID) error {
	name, _ := proposed["name"].(string)
	if name == "" {
		name = "New Team"
	}

	_, err := qtx.CreateTeam(ctx, db.CreateTeamParams{
		CompanyID:       companyID,
		Name:            name,
		Function:        proposedString(proposed, "function"),
		Description:     proposedString(proposed, "description"),
		UpdatedByUserID: userID,
	})
	return err
}

func (s *Server) applyUpdateTeam(ctx context.Context, qtx db.Querier, targetID pgtype.UUID, proposed map[string]interface{}, userID pgtype.UUID) error {
	_, err := qtx.UpdateTeam(ctx, db.UpdateTeamParams{
		ID:              targetID,
		UpdatedByUserID: userID,
		Name:            proposedString(proposed, "name"),
		Function:        proposedString(proposed, "function"),
		Description:     proposedString(proposed, "description"),
	})
	return err
}
