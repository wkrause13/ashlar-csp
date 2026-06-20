// internal/api/environment_handlers.go
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/versioning"
)

// Ensure docs package is imported for Swagger annotations
var _ = docs.ErrorResponse{}

// ---------------------------------------------------------------------------
// Response types
// ---------------------------------------------------------------------------

// EnvironmentResponse represents an account environment in API responses
type EnvironmentResponse struct {
	ID                 string                            `json:"id"`
	CompanyID          string                            `json:"companyId"`
	Name               string                            `json:"name"`
	IsProduction       bool                              `json:"isProduction"`
	CloudProvider      *string                           `json:"cloudProvider,omitempty"`
	Platform           *string                           `json:"platform,omitempty"`
	KubernetesVersion  *string                           `json:"kubernetesVersion,omitempty"`
	NodeCount          *int                              `json:"nodeCount,omitempty"`
	MeshSize           *int                              `json:"meshSize,omitempty"`
	CallVolumeEstimate *string                           `json:"callVolumeEstimate,omitempty"`
	OpenshiftVersion   *string                           `json:"openshiftVersion,omitempty"`
	ServiceCount       *int                              `json:"serviceCount,omitempty"`
	DeploymentCount    *int                              `json:"deploymentCount,omitempty"`
	NamespaceCount     *int                              `json:"namespaceCount,omitempty"`
	WorkspaceCount     *int                              `json:"workspaceCount,omitempty"`
	Notes              *string                           `json:"notes,omitempty"`
	CreatedAt          string                            `json:"createdAt"`
	UpdatedAt          string                            `json:"updatedAt"`
	UpdatedBy          *EnvironmentUpdater               `json:"updatedBy,omitempty"`
	Products           []EnvironmentProductResponse      `json:"products"`
	Clusters           []EnvironmentClusterResponse      `json:"clusters"`
	Teams              []EnvironmentTeamResponse         `json:"teams"`
	FeatureUsage       []EnvironmentFeatureUsageResponse `json:"featureUsage"`
}

// EnvironmentUpdater represents who last updated an environment or product
type EnvironmentUpdater struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// EnvironmentProductResponse represents a product in an environment
type EnvironmentProductResponse struct {
	ID              string              `json:"id"`
	EnvironmentID   string              `json:"environmentId"`
	ProductName     string              `json:"productName"`
	ProductVersion  *string             `json:"productVersion,omitempty"`
	Distribution    *string             `json:"distribution,omitempty"`
	IsSoloProduct   bool                `json:"isSoloProduct"`
	Features        []string            `json:"features"`
	DataplaneMode   *string             `json:"dataplaneMode,omitempty"`
	MtlsMode        *string             `json:"mtlsMode,omitempty"`
	OutboundPolicy  *string             `json:"outboundPolicy,omitempty"`
	DNSCapture      *bool               `json:"dnsCapture,omitempty"`
	AmbientEnabled  *bool               `json:"ambientEnabled,omitempty"`
	TracingProvider *string             `json:"tracingProvider,omitempty"`
	SourceTicketID  *string             `json:"sourceTicketId,omitempty"`
	CreatedAt       string              `json:"createdAt"`
	UpdatedAt       string              `json:"updatedAt"`
	UpdatedBy       *EnvironmentUpdater `json:"updatedBy,omitempty"`
}

// EnvironmentFeatureUsageResponse represents a feature usage entry
type EnvironmentFeatureUsageResponse struct {
	ID             string  `json:"id"`
	EnvironmentID  string  `json:"environmentId"`
	Category       string  `json:"category"`
	FeatureName    string  `json:"featureName"`
	ResourceCount  int     `json:"resourceCount"`
	LastSeenAt     *string `json:"lastSeenAt,omitempty"`
	SourceTicketID *string `json:"sourceTicketId,omitempty"`
}

// EnvironmentClusterResponse represents a cluster in an environment
type EnvironmentClusterResponse struct {
	ID                 string   `json:"id"`
	EnvironmentID      string   `json:"environmentId"`
	Name               string   `json:"name"`
	Region             *string  `json:"region,omitempty"`
	KubernetesVersion  *string  `json:"kubernetesVersion,omitempty"`
	NodeCount          *int     `json:"nodeCount,omitempty"`
	Notes              *string  `json:"notes,omitempty"`
	CNI                *string  `json:"cni,omitempty"`
	CNIVersion         *string  `json:"cniVersion,omitempty"`
	ContainerRuntime   *string  `json:"containerRuntime,omitempty"`
	Architecture       *string  `json:"architecture,omitempty"`
	InstanceTypes      []string `json:"instanceTypes,omitempty"`
	ProxyCount         *int     `json:"proxyCount,omitempty"`
	SidecarCount       *int     `json:"sidecarCount,omitempty"`
	GatewayCount       *int     `json:"gatewayCount,omitempty"`
	ZtunnelCount       *int     `json:"ztunnelCount,omitempty"`
	APIServerURL       *string  `json:"apiServerUrl,omitempty"`
	SnapshotDate       *string  `json:"snapshotDate,omitempty"`
	SourceTicketID     *string  `json:"sourceTicketId,omitempty"`
	CPUCores           *int     `json:"cpuCores,omitempty"`
	MemoryGiB          *int     `json:"memoryGiB,omitempty"`
	PodCount           *int     `json:"podCount,omitempty"`
	NamespaceCount     *int     `json:"namespaceCount,omitempty"`
	CallVolumeEstimate *string  `json:"callVolumeEstimate,omitempty"`
	CreatedAt          string   `json:"createdAt"`
	UpdatedAt          string   `json:"updatedAt"`
}

// EnvironmentTeamResponse represents a team linked to an environment
type EnvironmentTeamResponse struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Function     *string `json:"function,omitempty"`
	Relationship string  `json:"relationship"`
}

// ---------------------------------------------------------------------------
// Request types
// ---------------------------------------------------------------------------

// CreateEnvironmentRequest is the request body for creating an environment
type CreateEnvironmentRequest struct {
	Name               string  `json:"name"`
	IsProduction       bool    `json:"isProduction"`
	CloudProvider      *string `json:"cloudProvider,omitempty"`
	Platform           *string `json:"platform,omitempty"`
	KubernetesVersion  *string `json:"kubernetesVersion,omitempty"`
	NodeCount          *int32  `json:"nodeCount,omitempty"`
	MeshSize           *int32  `json:"meshSize,omitempty"`
	CallVolumeEstimate *string `json:"callVolumeEstimate,omitempty"`
	OpenshiftVersion   *string `json:"openshiftVersion,omitempty"`
	Notes              *string `json:"notes,omitempty"`
}

// UpdateEnvironmentRequest is the request body for updating an environment
type UpdateEnvironmentRequest struct {
	Name               *string `json:"name,omitempty"`
	IsProduction       *bool   `json:"isProduction,omitempty"`
	CloudProvider      *string `json:"cloudProvider,omitempty"`
	Platform           *string `json:"platform,omitempty"`
	KubernetesVersion  *string `json:"kubernetesVersion,omitempty"`
	NodeCount          *int32  `json:"nodeCount,omitempty"`
	MeshSize           *int32  `json:"meshSize,omitempty"`
	CallVolumeEstimate *string `json:"callVolumeEstimate,omitempty"`
	OpenshiftVersion   *string `json:"openshiftVersion,omitempty"`
	Notes              *string `json:"notes,omitempty"`
}

// CreateProductRequest is the request body for creating a product
type CreateProductRequest struct {
	ProductName    string   `json:"productName"`
	ProductVersion *string  `json:"productVersion,omitempty"`
	Distribution   *string  `json:"distribution,omitempty"`
	IsSoloProduct  bool     `json:"isSoloProduct"`
	Features       []string `json:"features"`
}

// UpdateProductRequest is the request body for updating a product
type UpdateProductRequest struct {
	ProductName    *string  `json:"productName,omitempty"`
	ProductVersion *string  `json:"productVersion,omitempty"`
	Distribution   *string  `json:"distribution,omitempty"`
	IsSoloProduct  *bool    `json:"isSoloProduct,omitempty"`
	Features       []string `json:"features,omitempty"`
}

// CreateClusterRequest is the request body for creating a cluster
type CreateClusterRequest struct {
	Name               string  `json:"name"`
	Region             *string `json:"region,omitempty"`
	KubernetesVersion  *string `json:"kubernetesVersion,omitempty"`
	NodeCount          *int32  `json:"nodeCount,omitempty"`
	Notes              *string `json:"notes,omitempty"`
	CPUCores           *int32  `json:"cpuCores,omitempty"`
	MemoryGiB          *int32  `json:"memoryGiB,omitempty"`
	PodCount           *int32  `json:"podCount,omitempty"`
	NamespaceCount     *int32  `json:"namespaceCount,omitempty"`
	CallVolumeEstimate *string `json:"callVolumeEstimate,omitempty"`
}

// UpdateClusterRequest is the request body for updating a cluster
type UpdateClusterRequest struct {
	Name               *string `json:"name,omitempty"`
	Region             *string `json:"region,omitempty"`
	KubernetesVersion  *string `json:"kubernetesVersion,omitempty"`
	NodeCount          *int32  `json:"nodeCount,omitempty"`
	Notes              *string `json:"notes,omitempty"`
	CPUCores           *int32  `json:"cpuCores,omitempty"`
	MemoryGiB          *int32  `json:"memoryGiB,omitempty"`
	PodCount           *int32  `json:"podCount,omitempty"`
	NamespaceCount     *int32  `json:"namespaceCount,omitempty"`
	CallVolumeEstimate *string `json:"callVolumeEstimate,omitempty"`
}

// ---------------------------------------------------------------------------
// Conversion helpers
// ---------------------------------------------------------------------------

func toEnvironmentResponse(env db.ListEnvironmentsByCompanyRow, products []EnvironmentProductResponse, clusters []EnvironmentClusterResponse, teams []EnvironmentTeamResponse, features []EnvironmentFeatureUsageResponse) EnvironmentResponse {
	resp := EnvironmentResponse{
		ID:                 uuidToString(env.ID),
		CompanyID:          uuidToString(env.CompanyID),
		Name:               env.Name,
		IsProduction:       env.IsProduction,
		CloudProvider:      textToPtr(env.CloudProvider),
		Platform:           textToPtr(env.Platform),
		KubernetesVersion:  textToPtr(env.KubernetesVersion),
		NodeCount:          int4ToPtr(env.NodeCount),
		MeshSize:           int4ToPtr(env.MeshSize),
		CallVolumeEstimate: textToPtr(env.CallVolumeEstimate),
		OpenshiftVersion:   textToPtr(env.OpenshiftVersion),
		ServiceCount:       int4ToPtr(env.ServiceCount),
		DeploymentCount:    int4ToPtr(env.DeploymentCount),
		NamespaceCount:     int4ToPtr(env.NamespaceCount),
		WorkspaceCount:     int4ToPtr(env.WorkspaceCount),
		Notes:              textToPtr(env.Notes),
		CreatedAt:          env.CreatedAt.Time.Format(time.RFC3339),
		UpdatedAt:          env.UpdatedAt.Time.Format(time.RFC3339),
		Products:           products,
		Clusters:           clusters,
		Teams:              teams,
		FeatureUsage:       features,
	}

	if env.UpdatedByUserID.Valid && env.UpdatedByName.Valid {
		resp.UpdatedBy = &EnvironmentUpdater{
			ID:   uuidToString(env.UpdatedByUserID),
			Name: env.UpdatedByName.String,
		}
	}

	return resp
}

func toProductResponse(p db.ListProductsByEnvironmentRow) EnvironmentProductResponse {
	resp := EnvironmentProductResponse{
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
	if resp.Features == nil {
		resp.Features = []string{}
	}

	if p.UpdatedByUserID.Valid && p.UpdatedByName.Valid {
		resp.UpdatedBy = &EnvironmentUpdater{
			ID:   uuidToString(p.UpdatedByUserID),
			Name: p.UpdatedByName.String,
		}
	}

	return resp
}

func toBatchProductResponse(p db.ListProductsByCompanyEnvironmentsRow) EnvironmentProductResponse {
	resp := EnvironmentProductResponse{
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
	if resp.Features == nil {
		resp.Features = []string{}
	}

	if p.UpdatedByUserID.Valid && p.UpdatedByName.Valid {
		resp.UpdatedBy = &EnvironmentUpdater{
			ID:   uuidToString(p.UpdatedByUserID),
			Name: p.UpdatedByName.String,
		}
	}

	return resp
}

func toClusterResponse(c db.EnvironmentCluster) EnvironmentClusterResponse {
	resp := EnvironmentClusterResponse{
		ID:                 uuidToString(c.ID),
		EnvironmentID:      uuidToString(c.EnvironmentID),
		Name:               c.Name,
		Region:             textToPtr(c.Region),
		KubernetesVersion:  textToPtr(c.KubernetesVersion),
		NodeCount:          int4ToPtr(c.NodeCount),
		Notes:              textToPtr(c.Notes),
		CNI:                textToPtr(c.Cni),
		CNIVersion:         textToPtr(c.CniVersion),
		ContainerRuntime:   textToPtr(c.ContainerRuntime),
		Architecture:       textToPtr(c.Architecture),
		InstanceTypes:      c.InstanceTypes,
		ProxyCount:         int4ToPtr(c.ProxyCount),
		SidecarCount:       int4ToPtr(c.SidecarCount),
		GatewayCount:       int4ToPtr(c.GatewayCount),
		ZtunnelCount:       int4ToPtr(c.ZtunnelCount),
		APIServerURL:       textToPtr(c.ApiServerUrl),
		SourceTicketID:     textToPtr(c.SourceTicketID),
		CPUCores:           int4ToPtr(c.CpuCores),
		MemoryGiB:          int4ToPtr(c.MemoryGib),
		PodCount:           int4ToPtr(c.PodCount),
		NamespaceCount:     int4ToPtr(c.NamespaceCount),
		CallVolumeEstimate: textToPtr(c.CallVolumeEstimate),
		CreatedAt:          c.CreatedAt.Time.Format(time.RFC3339),
		UpdatedAt:          c.UpdatedAt.Time.Format(time.RFC3339),
	}
	if c.SnapshotDate.Valid {
		d := c.SnapshotDate.Time.Format("2006-01-02")
		resp.SnapshotDate = &d
	}
	return resp
}

func toFeatureUsageResponse(f db.EnvironmentFeatureUsage) EnvironmentFeatureUsageResponse {
	resp := EnvironmentFeatureUsageResponse{
		ID:             uuidToString(f.ID),
		EnvironmentID:  uuidToString(f.EnvironmentID),
		Category:       f.Category,
		FeatureName:    f.FeatureName,
		ResourceCount:  int(f.ResourceCount),
		SourceTicketID: textToPtr(f.SourceTicketID),
	}
	if f.LastSeenAt.Valid {
		d := f.LastSeenAt.Time.Format("2006-01-02")
		resp.LastSeenAt = &d
	}
	return resp
}

func toTeamResponse(t db.ListTeamsByEnvironmentRow) EnvironmentTeamResponse {
	return EnvironmentTeamResponse{
		ID:           uuidToString(t.ID),
		Name:         t.Name,
		Function:     textToPtr(t.Function),
		Relationship: t.Relationship,
	}
}

func toBatchTeamResponse(t db.ListTeamsByCompanyEnvironmentsRow) EnvironmentTeamResponse {
	return EnvironmentTeamResponse{
		ID:           uuidToString(t.ID),
		Name:         t.Name,
		Function:     textToPtr(t.Function),
		Relationship: t.Relationship,
	}
}

// ---------------------------------------------------------------------------
// Ownership verification helpers
// ---------------------------------------------------------------------------

// verifyEnvironmentOwnership checks that an environment belongs to the expected company.
// Returns the company ID on success, or writes an error response and returns false.
func (s *Server) verifyEnvironmentOwnership(ctx context.Context, w http.ResponseWriter, envID pgtype.UUID) (pgtype.UUID, bool) {
	companyID, err := s.queries.GetEnvironmentCompanyID(ctx, envID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "Environment not found")
		} else {
			s.logger.Error("failed to verify environment ownership", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to verify environment")
		}
		return pgtype.UUID{}, false
	}
	return companyID, true
}

// verifyProductOwnership checks that a product belongs to a known company via its environment.
func (s *Server) verifyProductOwnership(ctx context.Context, w http.ResponseWriter, productID pgtype.UUID) (pgtype.UUID, bool) {
	companyID, err := s.queries.GetProductCompanyID(ctx, productID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "Product not found")
		} else {
			s.logger.Error("failed to verify product ownership", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to verify product")
		}
		return pgtype.UUID{}, false
	}
	return companyID, true
}

// verifyClusterOwnership checks that a cluster belongs to a known company via its environment.
func (s *Server) verifyClusterOwnership(ctx context.Context, w http.ResponseWriter, clusterID pgtype.UUID) (pgtype.UUID, bool) {
	companyID, err := s.queries.GetClusterCompanyID(ctx, clusterID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "Cluster not found")
		} else {
			s.logger.Error("failed to verify cluster ownership", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to verify cluster")
		}
		return pgtype.UUID{}, false
	}
	return companyID, true
}

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

// handleListEnvironments handles GET /api/companies/{id}/environments
//
//	@Summary		List environments for a company
//	@Description	Returns all environments for a company with nested products, clusters, and linked teams
//	@Tags			environments
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string					true	"Company ID (UUID)"
//	@Success		200	{array}		EnvironmentResponse		"List of environments"
//	@Failure		400	{object}	docs.ErrorResponse		"Invalid company ID"
//	@Failure		500	{object}	docs.ErrorResponse		"Failed to list environments"
//	@Router			/companies/{id}/environments [get]
func (s *Server) handleListEnvironments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyIDStr := r.PathValue("id")

	var companyID pgtype.UUID
	if err := companyID.Scan(companyIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
		return
	}

	envs, err := s.queries.ListEnvironmentsByCompany(ctx, companyID)
	if err != nil {
		s.logger.Error("failed to list environments", "error", err, "company_id", companyIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list environments")
		return
	}

	if len(envs) == 0 {
		s.jsonResponse(w, http.StatusOK, []EnvironmentResponse{})
		return
	}

	// Collect all environment IDs for batch queries
	envIDs := make([]pgtype.UUID, len(envs))
	for i, env := range envs {
		envIDs[i] = env.ID
	}

	// Batch fetch all products, clusters, and teams
	allProducts, err := s.queries.ListProductsByCompanyEnvironments(ctx, envIDs)
	if err != nil {
		s.logger.Error("failed to batch list products", "error", err, "company_id", companyIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list environment products")
		return
	}

	allClusters, err := s.queries.ListClustersByCompanyEnvironments(ctx, envIDs)
	if err != nil {
		s.logger.Error("failed to batch list clusters", "error", err, "company_id", companyIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list environment clusters")
		return
	}

	allTeams, err := s.queries.ListTeamsByCompanyEnvironments(ctx, envIDs)
	if err != nil {
		s.logger.Error("failed to batch list teams", "error", err, "company_id", companyIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list environment teams")
		return
	}

	allFeatures, err := s.queries.ListFeatureUsageByCompanyEnvironments(ctx, envIDs)
	if err != nil {
		s.logger.Error("failed to batch list feature usage", "error", err, "company_id", companyIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list feature usage")
		return
	}

	// Group products by environment ID
	productsByEnv := make(map[pgtype.UUID][]EnvironmentProductResponse)
	for _, p := range allProducts {
		productsByEnv[p.EnvironmentID] = append(productsByEnv[p.EnvironmentID], toBatchProductResponse(p))
	}

	// Group clusters by environment ID
	clustersByEnv := make(map[pgtype.UUID][]EnvironmentClusterResponse)
	for _, c := range allClusters {
		clustersByEnv[c.EnvironmentID] = append(clustersByEnv[c.EnvironmentID], toClusterResponse(c))
	}

	// Group teams by environment ID
	teamsByEnv := make(map[pgtype.UUID][]EnvironmentTeamResponse)
	for _, t := range allTeams {
		teamsByEnv[t.EnvironmentID] = append(teamsByEnv[t.EnvironmentID], toBatchTeamResponse(t))
	}

	// Group feature usage by environment ID
	featuresByEnv := make(map[pgtype.UUID][]EnvironmentFeatureUsageResponse)
	for _, f := range allFeatures {
		featuresByEnv[f.EnvironmentID] = append(featuresByEnv[f.EnvironmentID], toFeatureUsageResponse(f))
	}

	// Build response
	response := make([]EnvironmentResponse, 0, len(envs))
	for _, env := range envs {
		products := productsByEnv[env.ID]
		if products == nil {
			products = []EnvironmentProductResponse{}
		}
		clusters := clustersByEnv[env.ID]
		if clusters == nil {
			clusters = []EnvironmentClusterResponse{}
		}
		teams := teamsByEnv[env.ID]
		if teams == nil {
			teams = []EnvironmentTeamResponse{}
		}
		features := featuresByEnv[env.ID]
		if features == nil {
			features = []EnvironmentFeatureUsageResponse{}
		}
		response = append(response, toEnvironmentResponse(env, products, clusters, teams, features))
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleCreateEnvironment handles POST /api/companies/{id}/environments
//
//	@Summary		Create an environment
//	@Description	Creates a new environment for a company
//	@Tags			environments
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Company ID (UUID)"
//	@Param			request	body		CreateEnvironmentRequest	true	"Environment details"
//	@Success		201		{object}	EnvironmentResponse			"Created environment"
//	@Failure		400		{object}	docs.ErrorResponse			"Invalid company ID or request body"
//	@Failure		500		{object}	docs.ErrorResponse			"Failed to create environment"
//	@Router			/companies/{id}/environments [post]
func (s *Server) handleCreateEnvironment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyIDStr := r.PathValue("id")

	var companyID pgtype.UUID
	if err := companyID.Scan(companyIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
		return
	}

	var req CreateEnvironmentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Name == "" {
		s.errorResponse(w, http.StatusBadRequest, "Name is required")
		return
	}

	userID := s.getCurrentUserID(ctx)

	tx, err := s.txBeginner.Begin(ctx)
	if err != nil {
		s.logger.Error("failed to begin transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create environment")
		return
	}
	defer tx.Rollback(ctx)
	qtx := s.queriesFor(tx)

	env, err := qtx.CreateEnvironment(ctx, db.CreateEnvironmentParams{
		CompanyID:          companyID,
		Name:               req.Name,
		CloudProvider:      ptrToText(req.CloudProvider),
		Platform:           ptrToText(req.Platform),
		KubernetesVersion:  ptrToText(req.KubernetesVersion),
		NodeCount:          ptrToInt4(req.NodeCount),
		MeshSize:           ptrToInt4(req.MeshSize),
		CallVolumeEstimate: ptrToText(req.CallVolumeEstimate),
		Notes:              ptrToText(req.Notes),
		UpdatedByUserID:    userID,
		IsProduction:       req.IsProduction,
		OpenshiftVersion:   ptrToText(req.OpenshiftVersion),
	})
	if err != nil {
		s.logger.Error("failed to create environment", "error", err, "company_id", companyIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create environment")
		return
	}

	if _, err := versioning.SnapshotEnvironment(ctx, qtx, env.ID, userID, ""); err != nil {
		s.logger.Error("failed to snapshot environment", "error", err, "environment_id", uuidToString(env.ID))
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create environment")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		s.logger.Error("failed to commit transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create environment")
		return
	}

	resp := EnvironmentResponse{
		ID:                 uuidToString(env.ID),
		CompanyID:          uuidToString(env.CompanyID),
		Name:               env.Name,
		IsProduction:       env.IsProduction,
		CloudProvider:      textToPtr(env.CloudProvider),
		Platform:           textToPtr(env.Platform),
		KubernetesVersion:  textToPtr(env.KubernetesVersion),
		NodeCount:          int4ToPtr(env.NodeCount),
		MeshSize:           int4ToPtr(env.MeshSize),
		CallVolumeEstimate: textToPtr(env.CallVolumeEstimate),
		OpenshiftVersion:   textToPtr(env.OpenshiftVersion),
		Notes:              textToPtr(env.Notes),
		CreatedAt:          env.CreatedAt.Time.Format(time.RFC3339),
		UpdatedAt:          env.UpdatedAt.Time.Format(time.RFC3339),
		Products:           []EnvironmentProductResponse{},
		Clusters:           []EnvironmentClusterResponse{},
		Teams:              []EnvironmentTeamResponse{},
		FeatureUsage:       []EnvironmentFeatureUsageResponse{},
	}

	s.jsonResponse(w, http.StatusCreated, resp)
}

// handleUpdateEnvironment handles PUT /api/environments/{id}
//
//	@Summary		Update an environment
//	@Description	Updates an existing environment
//	@Tags			environments
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Environment ID (UUID)"
//	@Param			request	body		UpdateEnvironmentRequest	true	"Updated environment fields"
//	@Success		200		{object}	EnvironmentResponse			"Updated environment"
//	@Failure		400		{object}	docs.ErrorResponse			"Invalid environment ID or request body"
//	@Failure		500		{object}	docs.ErrorResponse			"Failed to update environment"
//	@Router			/environments/{id} [put]
func (s *Server) handleUpdateEnvironment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	var envID pgtype.UUID
	if err := envID.Scan(idStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid environment ID")
		return
	}

	// Verify the environment exists
	if _, ok := s.verifyEnvironmentOwnership(ctx, w, envID); !ok {
		return
	}

	var req UpdateEnvironmentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	userID := s.getCurrentUserID(ctx)

	var isProd pgtype.Bool
	if req.IsProduction != nil {
		isProd = pgtype.Bool{Bool: *req.IsProduction, Valid: true}
	}

	tx, err := s.txBeginner.Begin(ctx)
	if err != nil {
		s.logger.Error("failed to begin transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update environment")
		return
	}
	defer tx.Rollback(ctx)
	qtx := s.queriesFor(tx)

	env, err := qtx.UpdateEnvironment(ctx, db.UpdateEnvironmentParams{
		ID:                 envID,
		UpdatedByUserID:    userID,
		Name:               ptrToText(req.Name),
		CloudProvider:      ptrToText(req.CloudProvider),
		Platform:           ptrToText(req.Platform),
		KubernetesVersion:  ptrToText(req.KubernetesVersion),
		NodeCount:          ptrToInt4(req.NodeCount),
		MeshSize:           ptrToInt4(req.MeshSize),
		CallVolumeEstimate: ptrToText(req.CallVolumeEstimate),
		OpenshiftVersion:   ptrToText(req.OpenshiftVersion),
		Notes:              ptrToText(req.Notes),
		IsProduction:       isProd,
	})
	if err != nil {
		s.logger.Error("failed to update environment", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update environment")
		return
	}

	if _, err := versioning.SnapshotEnvironment(ctx, qtx, envID, userID, ""); err != nil {
		s.logger.Error("failed to snapshot environment", "error", err, "environment_id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update environment")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		s.logger.Error("failed to commit transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update environment")
		return
	}

	resp := EnvironmentResponse{
		ID:                 uuidToString(env.ID),
		CompanyID:          uuidToString(env.CompanyID),
		Name:               env.Name,
		IsProduction:       env.IsProduction,
		CloudProvider:      textToPtr(env.CloudProvider),
		Platform:           textToPtr(env.Platform),
		KubernetesVersion:  textToPtr(env.KubernetesVersion),
		NodeCount:          int4ToPtr(env.NodeCount),
		MeshSize:           int4ToPtr(env.MeshSize),
		CallVolumeEstimate: textToPtr(env.CallVolumeEstimate),
		OpenshiftVersion:   textToPtr(env.OpenshiftVersion),
		Notes:              textToPtr(env.Notes),
		CreatedAt:          env.CreatedAt.Time.Format(time.RFC3339),
		UpdatedAt:          env.UpdatedAt.Time.Format(time.RFC3339),
		Products:           []EnvironmentProductResponse{},
		Clusters:           []EnvironmentClusterResponse{},
		Teams:              []EnvironmentTeamResponse{},
		FeatureUsage:       []EnvironmentFeatureUsageResponse{},
	}

	s.jsonResponse(w, http.StatusOK, resp)
}

// handleDeleteEnvironment handles DELETE /api/environments/{id}
//
//	@Summary		Delete an environment
//	@Description	Deletes an environment and all its products and clusters (via cascade)
//	@Tags			environments
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string				true	"Environment ID (UUID)"
//	@Success		200	{object}	object{message=string}	"Environment deleted"
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid environment ID"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to delete environment"
//	@Router			/environments/{id} [delete]
func (s *Server) handleDeleteEnvironment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	var envID pgtype.UUID
	if err := envID.Scan(idStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid environment ID")
		return
	}

	// Verify the environment exists
	if _, ok := s.verifyEnvironmentOwnership(ctx, w, envID); !ok {
		return
	}

	// No snapshot before delete: the version history table cascades on
	// account_environments delete, so any final snapshot would be removed
	// alongside the env itself.
	tx, err := s.txBeginner.Begin(ctx)
	if err != nil {
		s.logger.Error("failed to begin transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete environment")
		return
	}
	defer tx.Rollback(ctx)
	qtx := s.queriesFor(tx)

	if err := qtx.DeleteEnvironment(ctx, envID); err != nil {
		s.logger.Error("failed to delete environment", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete environment")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		s.logger.Error("failed to commit transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete environment")
		return
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{"message": "Environment deleted"})
}

// handleCreateProduct handles POST /api/environments/{id}/products
//
//	@Summary		Create a product in an environment
//	@Description	Adds a new product to an environment
//	@Tags			environments
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Environment ID (UUID)"
//	@Param			request	body		CreateProductRequest		true	"Product details"
//	@Success		201		{object}	EnvironmentProductResponse	"Created product"
//	@Failure		400		{object}	docs.ErrorResponse			"Invalid environment ID or request body"
//	@Failure		500		{object}	docs.ErrorResponse			"Failed to create product"
//	@Router			/environments/{id}/products [post]
func (s *Server) handleCreateProduct(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	envIDStr := r.PathValue("id")

	var envID pgtype.UUID
	if err := envID.Scan(envIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid environment ID")
		return
	}

	// Verify the environment exists
	if _, ok := s.verifyEnvironmentOwnership(ctx, w, envID); !ok {
		return
	}

	var req CreateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.ProductName == "" {
		s.errorResponse(w, http.StatusBadRequest, "Product name is required")
		return
	}

	userID := s.getCurrentUserID(ctx)

	features := req.Features
	if features == nil {
		features = []string{}
	}

	tx, err := s.txBeginner.Begin(ctx)
	if err != nil {
		s.logger.Error("failed to begin transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create product")
		return
	}
	defer tx.Rollback(ctx)
	qtx := s.queriesFor(tx)

	product, err := qtx.CreateProduct(ctx, db.CreateProductParams{
		EnvironmentID:   envID,
		ProductName:     req.ProductName,
		ProductVersion:  ptrToText(req.ProductVersion),
		Distribution:    ptrToText(req.Distribution),
		IsSoloProduct:   req.IsSoloProduct,
		Features:        features,
		UpdatedByUserID: userID,
	})
	if err != nil {
		s.logger.Error("failed to create product", "error", err, "environment_id", envIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create product")
		return
	}

	if _, err := versioning.SnapshotEnvironment(ctx, qtx, envID, userID, ""); err != nil {
		s.logger.Error("failed to snapshot environment", "error", err, "environment_id", envIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create product")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		s.logger.Error("failed to commit transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create product")
		return
	}

	resp := EnvironmentProductResponse{
		ID:             uuidToString(product.ID),
		EnvironmentID:  uuidToString(product.EnvironmentID),
		ProductName:    product.ProductName,
		ProductVersion: textToPtr(product.ProductVersion),
		Distribution:   textToPtr(product.Distribution),
		IsSoloProduct:  product.IsSoloProduct,
		Features:       product.Features,
		CreatedAt:      product.CreatedAt.Time.Format(time.RFC3339),
		UpdatedAt:      product.UpdatedAt.Time.Format(time.RFC3339),
	}
	if resp.Features == nil {
		resp.Features = []string{}
	}

	s.jsonResponse(w, http.StatusCreated, resp)
}

// handleUpdateProduct handles PUT /api/environment-products/{id}
//
//	@Summary		Update a product
//	@Description	Updates an existing product in an environment
//	@Tags			environments
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Product ID (UUID)"
//	@Param			request	body		UpdateProductRequest		true	"Updated product fields"
//	@Success		200		{object}	EnvironmentProductResponse	"Updated product"
//	@Failure		400		{object}	docs.ErrorResponse			"Invalid product ID or request body"
//	@Failure		500		{object}	docs.ErrorResponse			"Failed to update product"
//	@Router			/environment-products/{id} [put]
func (s *Server) handleUpdateProduct(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	var productID pgtype.UUID
	if err := productID.Scan(idStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid product ID")
		return
	}

	// Verify the product exists
	if _, ok := s.verifyProductOwnership(ctx, w, productID); !ok {
		return
	}

	var req UpdateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	userID := s.getCurrentUserID(ctx)

	params := db.UpdateProductParams{
		ID:              productID,
		UpdatedByUserID: userID,
		ProductName:     ptrToText(req.ProductName),
		ProductVersion:  ptrToText(req.ProductVersion),
		Distribution:    ptrToText(req.Distribution),
		Features:        req.Features,
	}

	if req.IsSoloProduct != nil {
		params.IsSoloProduct = pgtype.Bool{Bool: *req.IsSoloProduct, Valid: true}
	}

	tx, err := s.txBeginner.Begin(ctx)
	if err != nil {
		s.logger.Error("failed to begin transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update product")
		return
	}
	defer tx.Rollback(ctx)
	qtx := s.queriesFor(tx)

	envID, err := qtx.GetEnvironmentIDForProduct(ctx, productID)
	if err != nil {
		s.logger.Error("failed to look up environment for product", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update product")
		return
	}

	product, err := qtx.UpdateProduct(ctx, params)
	if err != nil {
		s.logger.Error("failed to update product", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update product")
		return
	}

	if _, err := versioning.SnapshotEnvironment(ctx, qtx, envID, userID, ""); err != nil {
		s.logger.Error("failed to snapshot environment", "error", err, "environment_id", uuidToString(envID))
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update product")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		s.logger.Error("failed to commit transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update product")
		return
	}

	resp := EnvironmentProductResponse{
		ID:             uuidToString(product.ID),
		EnvironmentID:  uuidToString(product.EnvironmentID),
		ProductName:    product.ProductName,
		ProductVersion: textToPtr(product.ProductVersion),
		Distribution:   textToPtr(product.Distribution),
		IsSoloProduct:  product.IsSoloProduct,
		Features:       product.Features,
		CreatedAt:      product.CreatedAt.Time.Format(time.RFC3339),
		UpdatedAt:      product.UpdatedAt.Time.Format(time.RFC3339),
	}
	if resp.Features == nil {
		resp.Features = []string{}
	}

	s.jsonResponse(w, http.StatusOK, resp)
}

// handleDeleteProduct handles DELETE /api/environment-products/{id}
//
//	@Summary		Delete a product
//	@Description	Deletes a product from an environment
//	@Tags			environments
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string				true	"Product ID (UUID)"
//	@Success		200	{object}	object{message=string}	"Product deleted"
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid product ID"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to delete product"
//	@Router			/environment-products/{id} [delete]
func (s *Server) handleDeleteProduct(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	var productID pgtype.UUID
	if err := productID.Scan(idStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid product ID")
		return
	}

	// Verify the product exists
	if _, ok := s.verifyProductOwnership(ctx, w, productID); !ok {
		return
	}

	userID := s.getCurrentUserID(ctx)

	tx, err := s.txBeginner.Begin(ctx)
	if err != nil {
		s.logger.Error("failed to begin transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete product")
		return
	}
	defer tx.Rollback(ctx)
	qtx := s.queriesFor(tx)

	envID, err := qtx.GetEnvironmentIDForProduct(ctx, productID)
	if err != nil {
		s.logger.Error("failed to look up environment for product", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete product")
		return
	}

	if err := qtx.DeleteProduct(ctx, productID); err != nil {
		s.logger.Error("failed to delete product", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete product")
		return
	}

	// Snapshot AFTER delete so the version reflects the new state (product
	// gone). The environment itself still exists, so its version history is
	// preserved.
	if _, err := versioning.SnapshotEnvironment(ctx, qtx, envID, userID, ""); err != nil {
		s.logger.Error("failed to snapshot environment", "error", err, "environment_id", uuidToString(envID))
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete product")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		s.logger.Error("failed to commit transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete product")
		return
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{"message": "Product deleted"})
}

// handleCreateCluster handles POST /api/environments/{id}/clusters
//
//	@Summary		Create a cluster in an environment
//	@Description	Adds a new cluster to an environment
//	@Tags			environments
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Environment ID (UUID)"
//	@Param			request	body		CreateClusterRequest		true	"Cluster details"
//	@Success		201		{object}	EnvironmentClusterResponse	"Created cluster"
//	@Failure		400		{object}	docs.ErrorResponse			"Invalid environment ID or request body"
//	@Failure		500		{object}	docs.ErrorResponse			"Failed to create cluster"
//	@Router			/environments/{id}/clusters [post]
func (s *Server) handleCreateCluster(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	envIDStr := r.PathValue("id")

	var envID pgtype.UUID
	if err := envID.Scan(envIDStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid environment ID")
		return
	}

	// Verify the environment exists
	if _, ok := s.verifyEnvironmentOwnership(ctx, w, envID); !ok {
		return
	}

	var req CreateClusterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Name == "" {
		s.errorResponse(w, http.StatusBadRequest, "Cluster name is required")
		return
	}

	userID := s.getCurrentUserID(ctx)

	tx, err := s.txBeginner.Begin(ctx)
	if err != nil {
		s.logger.Error("failed to begin transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create cluster")
		return
	}
	defer tx.Rollback(ctx)
	qtx := s.queriesFor(tx)

	cluster, err := qtx.CreateCluster(ctx, db.CreateClusterParams{
		EnvironmentID:      envID,
		Name:               req.Name,
		Region:             ptrToText(req.Region),
		KubernetesVersion:  ptrToText(req.KubernetesVersion),
		NodeCount:          ptrToInt4(req.NodeCount),
		Notes:              ptrToText(req.Notes),
		CpuCores:           ptrToInt4(req.CPUCores),
		MemoryGib:          ptrToInt4(req.MemoryGiB),
		PodCount:           ptrToInt4(req.PodCount),
		NamespaceCount:     ptrToInt4(req.NamespaceCount),
		CallVolumeEstimate: ptrToText(req.CallVolumeEstimate),
	})
	if err != nil {
		s.logger.Error("failed to create cluster", "error", err, "environment_id", envIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create cluster")
		return
	}

	if _, err := versioning.SnapshotEnvironment(ctx, qtx, envID, userID, ""); err != nil {
		s.logger.Error("failed to snapshot environment", "error", err, "environment_id", envIDStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create cluster")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		s.logger.Error("failed to commit transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create cluster")
		return
	}

	s.jsonResponse(w, http.StatusCreated, toClusterResponse(cluster))
}

// handleUpdateCluster handles PUT /api/environment-clusters/{id}
//
//	@Summary		Update a cluster
//	@Description	Updates an existing cluster in an environment
//	@Tags			environments
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Cluster ID (UUID)"
//	@Param			request	body		UpdateClusterRequest		true	"Updated cluster fields"
//	@Success		200		{object}	EnvironmentClusterResponse	"Updated cluster"
//	@Failure		400		{object}	docs.ErrorResponse			"Invalid cluster ID or request body"
//	@Failure		500		{object}	docs.ErrorResponse			"Failed to update cluster"
//	@Router			/environment-clusters/{id} [put]
func (s *Server) handleUpdateCluster(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	var clusterID pgtype.UUID
	if err := clusterID.Scan(idStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid cluster ID")
		return
	}

	// Verify the cluster exists
	if _, ok := s.verifyClusterOwnership(ctx, w, clusterID); !ok {
		return
	}

	var req UpdateClusterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	userID := s.getCurrentUserID(ctx)

	tx, err := s.txBeginner.Begin(ctx)
	if err != nil {
		s.logger.Error("failed to begin transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update cluster")
		return
	}
	defer tx.Rollback(ctx)
	qtx := s.queriesFor(tx)

	envID, err := qtx.GetEnvironmentIDForCluster(ctx, clusterID)
	if err != nil {
		s.logger.Error("failed to look up environment for cluster", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update cluster")
		return
	}

	cluster, err := qtx.UpdateCluster(ctx, db.UpdateClusterParams{
		ID:                 clusterID,
		Name:               ptrToText(req.Name),
		Region:             ptrToText(req.Region),
		KubernetesVersion:  ptrToText(req.KubernetesVersion),
		NodeCount:          ptrToInt4(req.NodeCount),
		Notes:              ptrToText(req.Notes),
		CpuCores:           ptrToInt4(req.CPUCores),
		MemoryGib:          ptrToInt4(req.MemoryGiB),
		PodCount:           ptrToInt4(req.PodCount),
		NamespaceCount:     ptrToInt4(req.NamespaceCount),
		CallVolumeEstimate: ptrToText(req.CallVolumeEstimate),
	})
	if err != nil {
		s.logger.Error("failed to update cluster", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update cluster")
		return
	}

	if _, err := versioning.SnapshotEnvironment(ctx, qtx, envID, userID, ""); err != nil {
		s.logger.Error("failed to snapshot environment", "error", err, "environment_id", uuidToString(envID))
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update cluster")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		s.logger.Error("failed to commit transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update cluster")
		return
	}

	s.jsonResponse(w, http.StatusOK, toClusterResponse(cluster))
}

// handleDeleteCluster handles DELETE /api/environment-clusters/{id}
//
//	@Summary		Delete a cluster
//	@Description	Deletes a cluster from an environment
//	@Tags			environments
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string				true	"Cluster ID (UUID)"
//	@Success		200	{object}	object{message=string}	"Cluster deleted"
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid cluster ID"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to delete cluster"
//	@Router			/environment-clusters/{id} [delete]
func (s *Server) handleDeleteCluster(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	var clusterID pgtype.UUID
	if err := clusterID.Scan(idStr); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid cluster ID")
		return
	}

	// Verify the cluster exists
	if _, ok := s.verifyClusterOwnership(ctx, w, clusterID); !ok {
		return
	}

	userID := s.getCurrentUserID(ctx)

	tx, err := s.txBeginner.Begin(ctx)
	if err != nil {
		s.logger.Error("failed to begin transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete cluster")
		return
	}
	defer tx.Rollback(ctx)
	qtx := s.queriesFor(tx)

	envID, err := qtx.GetEnvironmentIDForCluster(ctx, clusterID)
	if err != nil {
		s.logger.Error("failed to look up environment for cluster", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete cluster")
		return
	}

	if err := qtx.DeleteCluster(ctx, clusterID); err != nil {
		s.logger.Error("failed to delete cluster", "error", err, "id", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete cluster")
		return
	}

	// Snapshot AFTER delete so the version reflects the new state (cluster
	// gone). The environment itself still exists, so its version history is
	// preserved.
	if _, err := versioning.SnapshotEnvironment(ctx, qtx, envID, userID, ""); err != nil {
		s.logger.Error("failed to snapshot environment", "error", err, "environment_id", uuidToString(envID))
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete cluster")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		s.logger.Error("failed to commit transaction", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete cluster")
		return
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{"message": "Cluster deleted"})
}

// ---------------------------------------------------------------------------
// pgtype conversion helpers (local to this file)
// ---------------------------------------------------------------------------

func ptrToInt4(v *int32) pgtype.Int4 {
	if v == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: *v, Valid: true}
}
