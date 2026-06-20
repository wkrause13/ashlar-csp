// internal/api/architecture_versions_handlers.go
package api

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/versioning"
)

// Ensure docs package is imported for swagger annotations.
var _ = docs.ErrorResponse{}

// VersionUser is the user attribution shown on a version.
type VersionUser struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ArchitectureDocVersionSummary is one row in the list endpoint — no content.
type ArchitectureDocVersionSummary struct {
	VersionNumber int          `json:"versionNumber"`
	Description   string       `json:"description,omitempty"`
	CreatedAt     string       `json:"createdAt"`
	CreatedBy     *VersionUser `json:"createdBy,omitempty"`
}

// ArchitectureDocVersionDetail extends Summary with content for preview.
type ArchitectureDocVersionDetail struct {
	ArchitectureDocVersionSummary
	Content string `json:"content"`
}

// handleListArchitectureDocVersions handles GET /api/companies/{id}/architecture-doc/versions
//
//	@Summary		List architecture document versions
//	@Description	Returns lightweight version summaries (no content) ordered newest first, capped at 200.
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string								true	"Company ID (UUID)"
//	@Success		200	{array}		ArchitectureDocVersionSummary		"Version summaries (newest first)"
//	@Failure		400	{object}	docs.ErrorResponse					"Invalid company ID"
//	@Failure		404	{object}	docs.ErrorResponse					"Architecture document not found"
//	@Router			/companies/{id}/architecture-doc/versions [get]
func (s *Server) handleListArchitectureDocVersions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyIDStr := r.PathValue("id")

	var companyID pgtype.UUID
	if err := companyID.Scan(companyIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
		return
	}

	docID, err := s.queries.GetArchitectureDocIDByCompany(ctx, companyID)
	if err != nil {
		// sqlc returns pgx.ErrNoRows when no row matches — surface as 404 to
		// mirror the existing GET /architecture-doc behavior.
		s.errorResponse(w, http.StatusNotFound, "Architecture document not found")
		return
	}

	rows, err := s.queries.ListArchitectureDocVersions(ctx, docID)
	if err != nil {
		s.logger.Error("failed to list architecture doc versions", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to load versions")
		return
	}

	out := make([]ArchitectureDocVersionSummary, len(rows))
	for i, row := range rows {
		out[i] = ArchitectureDocVersionSummary{
			VersionNumber: int(row.VersionNumber),
			CreatedAt:     row.CreatedAt.Time.Format(time.RFC3339),
		}
		if row.Description.Valid {
			out[i].Description = row.Description.String
		}
		if row.CreatedByUserID.Valid && row.CreatedByName.Valid {
			out[i].CreatedBy = &VersionUser{
				ID:   uuidToString(row.CreatedByUserID),
				Name: row.CreatedByName.String,
			}
		}
	}

	s.jsonResponse(w, http.StatusOK, out)
}

// handleGetArchitectureDocVersion handles GET /api/companies/{id}/architecture-doc/versions/{v}
//
//	@Summary		Get an architecture document version
//	@Description	Returns the full content of a specific architecture document version for preview.
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string								true	"Company ID (UUID)"
//	@Param			v	path		integer								true	"Version number (1-indexed)"
//	@Success		200	{object}	ArchitectureDocVersionDetail		"Architecture document version"
//	@Failure		400	{object}	docs.ErrorResponse					"Invalid company ID or version number"
//	@Failure		404	{object}	docs.ErrorResponse					"Document or version not found"
//	@Router			/companies/{id}/architecture-doc/versions/{v} [get]
func (s *Server) handleGetArchitectureDocVersion(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyIDStr := r.PathValue("id")
	versionStr := r.PathValue("v")

	var companyID pgtype.UUID
	if err := companyID.Scan(companyIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
		return
	}

	versionNum, err := strconv.Atoi(versionStr)
	if err != nil || versionNum < 1 {
		s.errorResponse(w, http.StatusBadRequest, "Invalid version number")
		return
	}

	docID, err := s.queries.GetArchitectureDocIDByCompany(ctx, companyID)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Architecture document not found")
		return
	}

	row, err := s.queries.GetArchitectureDocVersion(ctx, db.GetArchitectureDocVersionParams{
		ArchitectureDocID: docID,
		VersionNumber:     int32(versionNum),
	})
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Version not found")
		return
	}

	resp := ArchitectureDocVersionDetail{
		ArchitectureDocVersionSummary: ArchitectureDocVersionSummary{
			VersionNumber: int(row.VersionNumber),
			CreatedAt:     row.CreatedAt.Time.Format(time.RFC3339),
		},
		Content: row.Content,
	}
	if row.Description.Valid {
		resp.Description = row.Description.String
	}
	if row.CreatedByUserID.Valid && row.CreatedByName.Valid {
		resp.CreatedBy = &VersionUser{
			ID:   uuidToString(row.CreatedByUserID),
			Name: row.CreatedByName.String,
		}
	}

	s.jsonResponse(w, http.StatusOK, resp)
}

// handleRevertArchitectureDocVersion handles POST /api/companies/{id}/architecture-doc/versions/{v}/revert
//
// Reverting to v{n} replaces the live content with v{n}'s content and creates
// a new version (v{n+latest}) attributed to the reverting user with
// description "Reverted to v{n}". The reverted-from versions stay in history.
//
//	@Summary		Revert architecture document to a previous version
//	@Description	Replaces the live architecture doc with the content of version {v} and creates a new version with description "Reverted to v{n}". History is preserved.
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string								true	"Company ID (UUID)"
//	@Param			v	path		integer								true	"Version number to revert to (1-indexed)"
//	@Success		201	{object}	ArchitectureDocVersionSummary		"Summary of the newly-created version"
//	@Failure		400	{object}	docs.ErrorResponse					"Invalid company ID or version number"
//	@Failure		404	{object}	docs.ErrorResponse					"Document or version not found"
//	@Failure		500	{object}	docs.ErrorResponse					"Failed to revert"
//	@Router			/companies/{id}/architecture-doc/versions/{v}/revert [post]
func (s *Server) handleRevertArchitectureDocVersion(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyIDStr := r.PathValue("id")
	versionStr := r.PathValue("v")

	var companyID pgtype.UUID
	if err := companyID.Scan(companyIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
		return
	}

	versionNum, err := strconv.Atoi(versionStr)
	if err != nil || versionNum < 1 {
		s.errorResponse(w, http.StatusBadRequest, "Invalid version number")
		return
	}

	userID := s.getCurrentUserID(ctx)

	docID, err := s.queries.GetArchitectureDocIDByCompany(ctx, companyID)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Architecture document not found")
		return
	}

	// Load the target version BEFORE opening tx — it's a small read and
	// doesn't need to participate in the snapshot lock.
	target, err := s.queries.GetArchitectureDocVersion(ctx, db.GetArchitectureDocVersionParams{
		ArchitectureDocID: docID,
		VersionNumber:     int32(versionNum),
	})
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Version not found")
		return
	}

	// Run the revert atomically: upsert live content, snapshot, re-chunk.
	tx, err := s.txBeginner.Begin(ctx)
	if err != nil {
		s.logger.Error("failed to begin transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	defer tx.Rollback(ctx)
	qtx := s.queriesFor(tx)

	updated, err := qtx.UpsertArchitectureDoc(ctx, db.UpsertArchitectureDocParams{
		CompanyID:       companyID,
		Content:         target.Content,
		UpdatedByUserID: userID,
	})
	if err != nil {
		s.logger.Error("failed to revert architecture doc", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to revert")
		return
	}

	description := fmt.Sprintf("Reverted to v%d", target.VersionNumber)
	newVersion, err := versioning.SnapshotArchitectureDoc(ctx, qtx, updated.ID, updated.Content, userID, description)
	if err != nil {
		s.logger.Error("failed to snapshot reverted doc", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to revert")
		return
	}

	if err := s.reindexArchitectureDoc(ctx, qtx, companyID, updated.Content); err != nil {
		s.logger.Error("failed to reindex during revert", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to revert")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		s.logger.Error("failed to commit revert", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to revert")
		return
	}

	resp := ArchitectureDocVersionSummary{
		VersionNumber: int(newVersion.VersionNumber),
		Description:   description,
		CreatedAt:     newVersion.CreatedAt.Time.Format(time.RFC3339),
	}

	// Best-effort: re-fetch the joined row so we can include the creator's
	// display name in the response. Failure here doesn't fail the revert.
	full, ferr := s.queries.GetArchitectureDocVersion(ctx, db.GetArchitectureDocVersionParams{
		ArchitectureDocID: docID,
		VersionNumber:     newVersion.VersionNumber,
	})
	if ferr == nil && full.CreatedByUserID.Valid && full.CreatedByName.Valid {
		resp.CreatedBy = &VersionUser{
			ID:   uuidToString(full.CreatedByUserID),
			Name: full.CreatedByName.String,
		}
	}

	s.jsonResponse(w, http.StatusCreated, resp)
}
