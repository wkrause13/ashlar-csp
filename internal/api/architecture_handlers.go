// internal/api/architecture_handlers.go
package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/versioning"
)

// Ensure docs package is imported for Swagger annotations
var _ = docs.ErrorResponse{}

// ArchitectureDoc represents the API response for architecture documents
type ArchitectureDoc struct {
	ID        string                  `json:"id"`
	CompanyID string                  `json:"companyId"`
	Content   string                  `json:"content"`
	UpdatedAt string                  `json:"updatedAt"`
	UpdatedBy *ArchitectureDocUpdater `json:"updatedBy,omitempty"`
}

// ArchitectureDocUpdater represents who last updated the document
type ArchitectureDocUpdater struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// UpdateArchitectureDocRequest is the request body for PUT
type UpdateArchitectureDocRequest struct {
	Content string `json:"content"`
}

// handleGetArchitectureDoc handles GET /api/companies/{id}/architecture-doc
//
//	@Summary		Get architecture document
//	@Description	Returns the architecture document for a company
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string				true	"Company ID (UUID)"
//	@Success		200	{object}	ArchitectureDoc		"Architecture document"
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid company ID"
//	@Failure		404	{object}	docs.ErrorResponse	"Architecture document not found"
//	@Router			/companies/{id}/architecture-doc [get]
func (s *Server) handleGetArchitectureDoc(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyIDStr := r.PathValue("id")

	var companyID pgtype.UUID
	if err := companyID.Scan(companyIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
		return
	}

	doc, err := s.queries.GetArchitectureDoc(ctx, companyID)
	if err != nil {
		// Return 404 if not found
		s.errorResponse(w, http.StatusNotFound, "Architecture document not found")
		return
	}

	response := ArchitectureDoc{
		ID:        uuidToString(doc.ID),
		CompanyID: uuidToString(doc.CompanyID),
		Content:   doc.Content,
		UpdatedAt: doc.UpdatedAt.Time.Format(time.RFC3339),
	}

	if doc.UpdatedByUserID.Valid && doc.UpdatedByName.Valid {
		response.UpdatedBy = &ArchitectureDocUpdater{
			ID:   uuidToString(doc.UpdatedByUserID),
			Name: doc.UpdatedByName.String,
		}
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleUpdateArchitectureDoc handles PUT /api/companies/{id}/architecture-doc
//
//	@Summary		Update architecture document
//	@Description	Creates or updates the architecture document for a company. Also creates searchable chunks for AI features.
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string							true	"Company ID (UUID)"
//	@Param			request	body		UpdateArchitectureDocRequest	true	"Document content"
//	@Success		200		{object}	ArchitectureDoc					"Updated architecture document"
//	@Failure		400		{object}	docs.ErrorResponse				"Invalid company ID or request body"
//	@Failure		500		{object}	docs.ErrorResponse				"Failed to save document"
//	@Router			/companies/{id}/architecture-doc [put]
func (s *Server) handleUpdateArchitectureDoc(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyIDStr := r.PathValue("id")

	var companyID pgtype.UUID
	if err := companyID.Scan(companyIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
		return
	}

	// Get user ID from context
	userID := s.getCurrentUserID(ctx)

	// Parse request body
	var req UpdateArchitectureDocRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Start transaction
	tx, err := s.txBeginner.Begin(ctx)
	if err != nil {
		s.logger.Error("failed to begin transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	defer tx.Rollback(ctx)

	qtx := s.queriesFor(tx)

	// Upsert the document
	doc, err := qtx.UpsertArchitectureDoc(ctx, db.UpsertArchitectureDocParams{
		CompanyID:       companyID,
		Content:         req.Content,
		UpdatedByUserID: userID,
	})
	if err != nil {
		s.logger.Error("failed to upsert architecture doc", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to save document")
		return
	}

	// Snapshot the doc into the version history table before re-chunking.
	if _, err := versioning.SnapshotArchitectureDoc(ctx, qtx, doc.ID, doc.Content, userID, ""); err != nil {
		s.logger.Error("failed to snapshot architecture doc", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to save document")
		return
	}

	// Re-derive chunks from the new content. Centralized in
	// reindexArchitectureDoc so revert can share the same logic.
	if err := s.reindexArchitectureDoc(ctx, qtx, companyID, req.Content); err != nil {
		s.logger.Error("failed to reindex architecture doc", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to index document")
		return
	}

	// Commit transaction
	if err := tx.Commit(ctx); err != nil {
		s.logger.Error("failed to commit transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to save document")
		return
	}

	response := ArchitectureDoc{
		ID:        uuidToString(doc.ID),
		CompanyID: uuidToString(doc.CompanyID),
		Content:   doc.Content,
		UpdatedAt: doc.UpdatedAt.Time.Format(time.RFC3339),
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// reindexArchitectureDoc deletes existing arch-doc chunks for the company and
// re-derives them from content. Must be called inside an active tx via qtx.
//
// NOTE: We must delete-before-insert because architecture doc chunks have NULL
// interaction_id, and PostgreSQL treats NULL as distinct in unique constraints.
// The ON CONFLICT (interaction_id, chunk_index) clause won't deduplicate NULLs,
// so we delete within the same transaction to prevent duplicate chunks.
func (s *Server) reindexArchitectureDoc(ctx context.Context, qtx db.Querier, companyID pgtype.UUID, content string) error {
	if err := qtx.DeleteArchitectureDocChunks(ctx, companyID); err != nil {
		return fmt.Errorf("delete chunks: %w", err)
	}
	stripped := stripBase64Images(content)
	chunks := chunkArchitectureDoc(stripped)
	s.logger.Info("chunking architecture doc",
		"original_size", len(content),
		"stripped_size", len(stripped),
		"num_chunks", len(chunks))
	for i, chunk := range chunks {
		hash := sha256.Sum256([]byte(chunk))
		if _, err := qtx.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
			InteractionID: pgtype.UUID{}, // NULL - architecture docs don't have parent interactions
			CompanyID:     companyID,
			SourceType:    "architecture_doc",
			OccurredAt:    pgtype.Timestamptz{Time: time.Now(), Valid: true},
			ChunkIndex:    int32(i),
			ChunkKind:     "section",
			Content:       chunk,
			ContentHash:   hash[:],
			Metadata:      []byte("{}"),
			Segments:      []byte("[]"),
		}); err != nil {
			return fmt.Errorf("upsert chunk %d: %w", i, err)
		}
	}
	return nil
}
