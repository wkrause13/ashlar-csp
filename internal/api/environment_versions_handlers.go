// internal/api/environment_versions_handlers.go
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

// EnvironmentVersionSummary mirrors ArchitectureDocVersionSummary — one row in
// the list endpoint, without the snapshot payload.
type EnvironmentVersionSummary struct {
	VersionNumber int          `json:"versionNumber"`
	Description   string       `json:"description,omitempty"`
	CreatedAt     string       `json:"createdAt"`
	CreatedBy     *VersionUser `json:"createdBy,omitempty"`
}

// EnvironmentVersionDetail extends Summary with the parsed snapshot, returned
// in the same shape as the live env endpoint so the frontend can reuse
// existing renderers for preview.
type EnvironmentVersionDetail struct {
	EnvironmentVersionSummary
	Environment EnvironmentResponse          `json:"environment"`
	Products    []EnvironmentProductResponse `json:"products"`
	Clusters    []EnvironmentClusterResponse `json:"clusters"`
}

// handleListEnvironmentVersions handles GET /api/environments/{id}/versions
//
//	@Summary		List environment versions
//	@Description	Returns lightweight version summaries (no snapshot payload) ordered newest first, capped at 200.
//	@Tags			environments
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string							true	"Environment ID (UUID)"
//	@Success		200	{array}		EnvironmentVersionSummary		"Version summaries (newest first)"
//	@Failure		400	{object}	docs.ErrorResponse				"Invalid environment ID"
//	@Failure		500	{object}	docs.ErrorResponse				"Failed to load versions"
//	@Router			/environments/{id}/versions [get]
func (s *Server) handleListEnvironmentVersions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	envIDStr := r.PathValue("id")

	var envID pgtype.UUID
	if err := envID.Scan(envIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid environment ID")
		return
	}

	rows, err := s.queries.ListEnvironmentVersions(ctx, envID)
	if err != nil {
		s.logger.Error("failed to list environment versions", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to load versions")
		return
	}

	out := make([]EnvironmentVersionSummary, len(rows))
	for i, row := range rows {
		out[i] = EnvironmentVersionSummary{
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

// handleGetEnvironmentVersion handles GET /api/environments/{id}/versions/{v}
//
//	@Summary		Get an environment version
//	@Description	Returns the full snapshot of a specific environment version (environment + products + clusters) in the same shape as the live environment endpoint, for preview.
//	@Tags			environments
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string							true	"Environment ID (UUID)"
//	@Param			v	path		integer							true	"Version number (1-indexed)"
//	@Success		200	{object}	EnvironmentVersionDetail		"Environment version snapshot"
//	@Failure		400	{object}	docs.ErrorResponse				"Invalid environment ID or version number"
//	@Failure		404	{object}	docs.ErrorResponse				"Version not found"
//	@Failure		500	{object}	docs.ErrorResponse				"Failed to parse version"
//	@Router			/environments/{id}/versions/{v} [get]
func (s *Server) handleGetEnvironmentVersion(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	envIDStr := r.PathValue("id")
	versionStr := r.PathValue("v")

	var envID pgtype.UUID
	if err := envID.Scan(envIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid environment ID")
		return
	}

	versionNum, err := strconv.Atoi(versionStr)
	if err != nil || versionNum < 1 {
		s.errorResponse(w, http.StatusBadRequest, "Invalid version number")
		return
	}

	row, err := s.queries.GetEnvironmentVersion(ctx, db.GetEnvironmentVersionParams{
		EnvironmentID: envID,
		VersionNumber: int32(versionNum),
	})
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Version not found")
		return
	}

	snap, err := versioning.ParseEnvironmentSnapshot(row.Snapshot)
	if err != nil {
		s.logger.Error("failed to parse environment snapshot", "error", err, "version", versionNum)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to parse version")
		return
	}

	// Build response using the same types as the live env endpoint so the
	// frontend can reuse its existing renderers.
	resp := EnvironmentVersionDetail{
		EnvironmentVersionSummary: EnvironmentVersionSummary{
			VersionNumber: int(row.VersionNumber),
			CreatedAt:     row.CreatedAt.Time.Format(time.RFC3339),
		},
		Environment: snapshotEnvironmentToResponse(snap.Environment),
		Products:    snapshotProductsToResponse(snap.Products),
		Clusters:    snapshotClustersToResponse(snap.Clusters),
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

// ---------------------------------------------------------------------------
// Snapshot → response conversion helpers
//
// These mirror the conversion functions in environment_handlers.go but accept
// the raw db row types stored in the snapshot. We keep them separate (rather
// than reusing toEnvironmentResponse / toProductResponse) because the live
// handlers operate on join-row types (ListEnvironmentsByCompanyRow,
// ListProductsByEnvironmentRow) that carry additional updated_by_name fields
// not present in the snapshot.
// ---------------------------------------------------------------------------

func snapshotEnvironmentToResponse(e db.AccountEnvironment) EnvironmentResponse {
	resp := EnvironmentResponse{
		ID:                 uuidToString(e.ID),
		CompanyID:          uuidToString(e.CompanyID),
		Name:               e.Name,
		IsProduction:       e.IsProduction,
		CloudProvider:      textToPtr(e.CloudProvider),
		Platform:           textToPtr(e.Platform),
		KubernetesVersion:  textToPtr(e.KubernetesVersion),
		NodeCount:          int4ToPtr(e.NodeCount),
		MeshSize:           int4ToPtr(e.MeshSize),
		CallVolumeEstimate: textToPtr(e.CallVolumeEstimate),
		OpenshiftVersion:   textToPtr(e.OpenshiftVersion),
		ServiceCount:       int4ToPtr(e.ServiceCount),
		DeploymentCount:    int4ToPtr(e.DeploymentCount),
		NamespaceCount:     int4ToPtr(e.NamespaceCount),
		WorkspaceCount:     int4ToPtr(e.WorkspaceCount),
		Notes:              textToPtr(e.Notes),
		CreatedAt:          e.CreatedAt.Time.Format(time.RFC3339),
		UpdatedAt:          e.UpdatedAt.Time.Format(time.RFC3339),
		// Snapshots don't carry teams or feature usage — surface empty lists
		// so the response shape matches the live endpoint exactly.
		Products:     []EnvironmentProductResponse{},
		Clusters:     []EnvironmentClusterResponse{},
		Teams:        []EnvironmentTeamResponse{},
		FeatureUsage: []EnvironmentFeatureUsageResponse{},
	}
	return resp
}

func snapshotProductsToResponse(ps []db.EnvironmentProduct) []EnvironmentProductResponse {
	out := make([]EnvironmentProductResponse, len(ps))
	for i, p := range ps {
		out[i] = EnvironmentProductResponse{
			ID:              uuidToString(p.ID),
			EnvironmentID:   uuidToString(p.EnvironmentID),
			ProductName:     p.ProductName,
			ProductVersion:  textToPtr(p.ProductVersion),
			Distribution:    textToPtr(p.Distribution),
			IsSoloProduct:   p.IsSoloProduct,
			Features:        p.Features,
			DataplaneMode:   textToPtr(p.DataplaneMode),
			MtlsMode:        textToPtr(p.MtlsMode),
			OutboundPolicy:  textToPtr(p.OutboundPolicy),
			DNSCapture:      boolToPtr(p.DnsCapture),
			AmbientEnabled:  boolToPtr(p.AmbientEnabled),
			TracingProvider: textToPtr(p.TracingProvider),
			SourceTicketID:  textToPtr(p.SourceTicketID),
			CreatedAt:       p.CreatedAt.Time.Format(time.RFC3339),
			UpdatedAt:       p.UpdatedAt.Time.Format(time.RFC3339),
		}
		if out[i].Features == nil {
			out[i].Features = []string{}
		}
	}
	return out
}

func snapshotClustersToResponse(cs []db.EnvironmentCluster) []EnvironmentClusterResponse {
	out := make([]EnvironmentClusterResponse, len(cs))
	for i, c := range cs {
		out[i] = toClusterResponse(c)
	}
	return out
}

// handleRevertEnvironmentVersion handles POST /api/environments/{id}/versions/{v}/revert
//
// Reverting to v{n} restores the environment row, its products, and its
// clusters to match the snapshot at v{n}, then creates a new version row with
// description "Reverted to v{n}" attributed to the reverting user. The
// reverted-from versions stay in history (linear).
//
// Implementation notes:
//
//   - The env row is updated via UpdateEnvironment, whose SQL uses COALESCE
//     over sqlc.narg params. That means a pgtype with Valid=false leaves the
//     existing column unchanged. As a consequence, a field that is currently
//     non-NULL but was NULL in the target snapshot will NOT be cleared by
//     this revert — it will keep its current value. Restoring a field to
//     NULL would require a dedicated reset query and is left as a known
//     limitation for now (callers can null-out fields explicitly via PUT).
//
//   - Products and clusters are restored losslessly via InsertProductSnapshot
//     / InsertClusterSnapshot, which take every persisted column (including
//     fields like dataplane_mode, mtls_mode, cni, etc. that the regular
//     CreateProduct / CreateCluster don't accept).
//
//     @Summary		Revert an environment to a previous version
//     @Description	Restores the environment, its products, and its clusters to the snapshot at version {v}, and creates a new version with description "Reverted to v{n}". History is preserved.
//     @Tags			environments
//     @Security		CookieAuth
//     @Security		APIKeyAuth
//     @Produce		json
//     @Param			id	path		string							true	"Environment ID (UUID)"
//     @Param			v	path		integer							true	"Version number to revert to (1-indexed)"
//     @Success		201	{object}	EnvironmentVersionSummary		"Summary of the newly-created version"
//     @Failure		400	{object}	docs.ErrorResponse				"Invalid environment ID or version number"
//     @Failure		404	{object}	docs.ErrorResponse				"Version not found"
//     @Failure		500	{object}	docs.ErrorResponse				"Failed to revert"
//     @Router			/environments/{id}/versions/{v}/revert [post]
func (s *Server) handleRevertEnvironmentVersion(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	envIDStr := r.PathValue("id")
	versionStr := r.PathValue("v")

	var envID pgtype.UUID
	if err := envID.Scan(envIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid environment ID")
		return
	}

	versionNum, err := strconv.Atoi(versionStr)
	if err != nil || versionNum < 1 {
		s.errorResponse(w, http.StatusBadRequest, "Invalid version number")
		return
	}

	userID := s.getCurrentUserID(ctx)

	// Load the target version before opening the tx — it's a small read and
	// failing fast on not-found avoids holding the snapshot lock.
	target, err := s.queries.GetEnvironmentVersion(ctx, db.GetEnvironmentVersionParams{
		EnvironmentID: envID,
		VersionNumber: int32(versionNum),
	})
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Version not found")
		return
	}

	snap, err := versioning.ParseEnvironmentSnapshot(target.Snapshot)
	if err != nil {
		s.logger.Error("failed to parse target snapshot", "error", err, "version", versionNum)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to revert")
		return
	}

	tx, err := s.txBeginner.Begin(ctx)
	if err != nil {
		s.logger.Error("failed to begin transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	defer tx.Rollback(ctx)
	qtx := s.queriesFor(tx)

	// 1. Update the env row to match the snapshot. UpdateEnvironment's SQL
	//    uses COALESCE(sqlc.narg('x'), x), so passing pgtype.Valid=false leaves
	//    the existing column value alone. For Text/Int4/Bool fields we forward
	//    the snapshot's pgtype value verbatim. Name and IsProduction are NOT
	//    NULL in the schema; we wrap them in a Valid=true pgtype so they
	//    always override.
	if _, err := qtx.UpdateEnvironment(ctx, db.UpdateEnvironmentParams{
		ID:                 envID,
		UpdatedByUserID:    userID,
		Name:               pgtype.Text{String: snap.Environment.Name, Valid: true},
		CloudProvider:      snap.Environment.CloudProvider,
		Platform:           snap.Environment.Platform,
		KubernetesVersion:  snap.Environment.KubernetesVersion,
		NodeCount:          snap.Environment.NodeCount,
		MeshSize:           snap.Environment.MeshSize,
		CallVolumeEstimate: snap.Environment.CallVolumeEstimate,
		Notes:              snap.Environment.Notes,
		IsProduction:       pgtype.Bool{Bool: snap.Environment.IsProduction, Valid: true},
		OpenshiftVersion:   snap.Environment.OpenshiftVersion,
	}); err != nil {
		s.logger.Error("failed to revert env row", "error", err, "environment_id", envIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to revert")
		return
	}

	// 2. Delete current products, then insert from the snapshot losslessly.
	if err := qtx.DeleteProductsByEnvironment(ctx, envID); err != nil {
		s.logger.Error("failed to delete products during revert", "error", err, "environment_id", envIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to revert")
		return
	}
	for _, p := range snap.Products {
		if _, err := qtx.InsertProductSnapshot(ctx, db.InsertProductSnapshotParams{
			ID:              p.ID,
			EnvironmentID:   envID,
			ProductName:     p.ProductName,
			ProductVersion:  p.ProductVersion,
			Distribution:    p.Distribution,
			IsSoloProduct:   p.IsSoloProduct,
			Features:        p.Features,
			CreatedAt:       p.CreatedAt,
			UpdatedAt:       p.UpdatedAt,
			UpdatedByUserID: userID,
			DataplaneMode:   p.DataplaneMode,
			MtlsMode:        p.MtlsMode,
			OutboundPolicy:  p.OutboundPolicy,
			DnsCapture:      p.DnsCapture,
			AmbientEnabled:  p.AmbientEnabled,
			TracingProvider: p.TracingProvider,
			SourceTicketID:  p.SourceTicketID,
		}); err != nil {
			s.logger.Error("failed to insert product during revert", "error", err, "product_id", uuidToString(p.ID))
			s.errorResponse(w, http.StatusInternalServerError, "Failed to revert")
			return
		}
	}

	// 3. Delete current clusters, then insert from the snapshot losslessly.
	if err := qtx.DeleteClustersByEnvironment(ctx, envID); err != nil {
		s.logger.Error("failed to delete clusters during revert", "error", err, "environment_id", envIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to revert")
		return
	}
	for _, c := range snap.Clusters {
		if _, err := qtx.InsertClusterSnapshot(ctx, db.InsertClusterSnapshotParams{
			ID:                 c.ID,
			EnvironmentID:      envID,
			Name:               c.Name,
			Region:             c.Region,
			KubernetesVersion:  c.KubernetesVersion,
			NodeCount:          c.NodeCount,
			Notes:              c.Notes,
			CreatedAt:          c.CreatedAt,
			UpdatedAt:          c.UpdatedAt,
			Cni:                c.Cni,
			CniVersion:         c.CniVersion,
			ContainerRuntime:   c.ContainerRuntime,
			Architecture:       c.Architecture,
			InstanceTypes:      c.InstanceTypes,
			ProxyCount:         c.ProxyCount,
			SidecarCount:       c.SidecarCount,
			GatewayCount:       c.GatewayCount,
			ZtunnelCount:       c.ZtunnelCount,
			ApiServerUrl:       c.ApiServerUrl,
			SnapshotDate:       c.SnapshotDate,
			SourceTicketID:     c.SourceTicketID,
			CpuCores:           c.CpuCores,
			MemoryGib:          c.MemoryGib,
			PodCount:           c.PodCount,
			NamespaceCount:     c.NamespaceCount,
			CallVolumeEstimate: c.CallVolumeEstimate,
		}); err != nil {
			s.logger.Error("failed to insert cluster during revert", "error", err, "cluster_id", uuidToString(c.ID))
			s.errorResponse(w, http.StatusInternalServerError, "Failed to revert")
			return
		}
	}

	// 4. Snapshot the reverted state with the revert annotation.
	description := fmt.Sprintf("Reverted to v%d", target.VersionNumber)
	newVersion, err := versioning.SnapshotEnvironment(ctx, qtx, envID, userID, description)
	if err != nil {
		s.logger.Error("failed to snapshot reverted env", "error", err, "environment_id", envIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to revert")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		s.logger.Error("failed to commit env revert", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to revert")
		return
	}

	resp := EnvironmentVersionSummary{
		VersionNumber: int(newVersion.VersionNumber),
		Description:   description,
		CreatedAt:     newVersion.CreatedAt.Time.Format(time.RFC3339),
	}

	// Best-effort: re-fetch the joined row so we can include the creator's
	// display name in the response. Failure here doesn't fail the revert.
	full, ferr := s.queries.GetEnvironmentVersion(ctx, db.GetEnvironmentVersionParams{
		EnvironmentID: envID,
		VersionNumber: newVersion.VersionNumber,
	})
	if ferr == nil && full.CreatedByUserID.Valid && full.CreatedByName.Valid {
		resp.CreatedBy = &VersionUser{
			ID:   uuidToString(full.CreatedByUserID),
			Name: full.CreatedByName.String,
		}
	}

	s.jsonResponse(w, http.StatusCreated, resp)
}
