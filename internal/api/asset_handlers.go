package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/db"
)

// Asset represents an asset for the API
type Asset struct {
	ID                       string                 `json:"id"`
	SourceID                 string                 `json:"sourceId"`
	FamilyName               *string                `json:"familyName"`
	ContractedDate           *string                `json:"contractedDate"`
	ProductionStatus         *string                `json:"productionStatus"`
	ProductionMvpDate        *string                `json:"productionMvpDate"`
	ProductionFullScaleDate  *string                `json:"productionFullScaleDate"`
	NotForProduction         *bool                  `json:"notForProduction"`
	NonProductionDays        *float64               `json:"nonProductionDays"`
	ApiCallUtilization       *float64               `json:"apiCallUtilization"`
	ApiCallsEntitledMillions *float64               `json:"apiCallsEntitledMillions"`
	ApiCallsUtilizedMillions *float64               `json:"apiCallsUtilizedMillions"`
	ClusterUtilization       *float64               `json:"clusterUtilization"`
	ClustersEntitled         *float64               `json:"clustersEntitled"`
	ClustersUtilized         *float64               `json:"clustersUtilized"`
	SmallClusterUtilization  *float64               `json:"smallClusterUtilization"`
	SmallClustersEntitled    *float64               `json:"smallClustersEntitled"`
	SmallClustersUtilized    *float64               `json:"smallClustersUtilized"`
	CoreUtilization          *float64               `json:"coreUtilization"`
	CoresEntitled            *float64               `json:"coresEntitled"`
	CoresUtilized            *float64               `json:"coresUtilized"`
	HoursEntitled            *float64               `json:"hoursEntitled"`
	HoursUtilization         *float64               `json:"hoursUtilization"`
	HoursUtilized            *float64               `json:"hoursUtilized"`
	LicenseUtilization       *float64               `json:"licenseUtilization"`
	LicensesEntitled         *float64               `json:"licensesEntitled"`
	LicensesUtilized         *float64               `json:"licensesUtilized"`
	OverallUtilization       *float64               `json:"overallUtilization"`
	CreatedAt                string                 `json:"createdAt"`
	UpdatedAt                string                 `json:"updatedAt"`
	CustomFields             map[string]interface{} `json:"customFields"`
}

func toAPIAsset(a db.Asset) Asset {
	asset := Asset{
		ID:                       uuidToString(a.ID),
		SourceID:                 a.SourceID,
		FamilyName:               textToPtr(a.FamilyName),
		ContractedDate:           dateToStringPtr(a.ContractedDate),
		ProductionStatus:         textToPtr(a.ProductionStatus),
		ProductionMvpDate:        dateToStringPtr(a.ProductionMvpDate),
		ProductionFullScaleDate:  dateToStringPtr(a.ProductionFullScaleDate),
		NotForProduction:         boolToPtr(a.NotForProduction),
		NonProductionDays:        numericToFloat64Ptr(a.NonProductionDays),
		ApiCallUtilization:       numericToFloat64Ptr(a.ApiCallUtilization),
		ApiCallsEntitledMillions: numericToFloat64Ptr(a.ApiCallsEntitledMillions),
		ApiCallsUtilizedMillions: numericToFloat64Ptr(a.ApiCallsUtilizedMillions),
		ClusterUtilization:       numericToFloat64Ptr(a.ClusterUtilization),
		ClustersEntitled:         numericToFloat64Ptr(a.ClustersEntitled),
		ClustersUtilized:         numericToFloat64Ptr(a.ClustersUtilized),
		SmallClusterUtilization:  numericToFloat64Ptr(a.SmallClusterUtilization),
		SmallClustersEntitled:    numericToFloat64Ptr(a.SmallClustersEntitled),
		SmallClustersUtilized:    numericToFloat64Ptr(a.SmallClustersUtilized),
		CoreUtilization:          numericToFloat64Ptr(a.CoreUtilization),
		CoresEntitled:            numericToFloat64Ptr(a.CoresEntitled),
		CoresUtilized:            numericToFloat64Ptr(a.CoresUtilized),
		HoursEntitled:            numericToFloat64Ptr(a.HoursEntitled),
		HoursUtilization:         numericToFloat64Ptr(a.HoursUtilization),
		HoursUtilized:            numericToFloat64Ptr(a.HoursUtilized),
		LicenseUtilization:       numericToFloat64Ptr(a.LicenseUtilization),
		LicensesEntitled:         numericToFloat64Ptr(a.LicensesEntitled),
		LicensesUtilized:         numericToFloat64Ptr(a.LicensesUtilized),
		OverallUtilization:       numericToFloat64Ptr(a.OverallUtilization),
	}

	if a.CreatedAt.Valid {
		asset.CreatedAt = a.CreatedAt.Time.Format(time.RFC3339)
	}
	if a.UpdatedAt.Valid {
		asset.UpdatedAt = a.UpdatedAt.Time.Format(time.RFC3339)
	}

	if a.CustomFields != nil {
		var cf map[string]interface{}
		if err := json.Unmarshal(a.CustomFields, &cf); err == nil {
			asset.CustomFields = cf
		}
	}

	return asset
}

// handleGetAsset returns an asset by ID
//
//	@Summary		Get asset by ID
//	@Description	Returns a single asset with all its details including utilization metrics and custom fields
//	@Tags			assets
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Asset ID (UUID)"
//	@Success		200	{object}	Asset
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid asset ID format"
//	@Failure		404	{object}	docs.ErrorResponse	"Asset not found"
//	@Router			/assets/{id} [get]
func (s *Server) handleGetAsset(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid asset ID")
		return
	}

	asset, err := s.queries.GetAssetByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "asset not found")
		return
	}

	s.jsonResponse(w, http.StatusOK, toAPIAsset(asset))
}

// UpdateAssetRequest represents a request to update an asset
type UpdateAssetRequest struct {
	ProductionStatus        *string                `json:"productionStatus,omitempty"`
	ProductionMvpDate       *string                `json:"productionMvpDate,omitempty"`
	ProductionFullScaleDate *string                `json:"productionFullScaleDate,omitempty"`
	CustomFields            map[string]interface{} `json:"customFields,omitempty"`
}

// handleUpdateAsset updates an asset (partial update)
//
//	@Summary		Update asset
//	@Description	Partially updates an asset. Supports updating custom fields with deep merge.
//	@Tags			assets
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string				true	"Asset ID (UUID)"
//	@Param			request	body		UpdateAssetRequest	true	"Fields to update"
//	@Success		200		{object}	Asset
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid asset ID or request body"
//	@Failure		404		{object}	docs.ErrorResponse	"Asset not found"
//	@Failure		500		{object}	docs.ErrorResponse	"Failed to update custom fields"
//	@Router			/assets/{id} [patch]
func (s *Server) handleUpdateAsset(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid asset ID")
		return
	}

	var req UpdateAssetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Get existing asset
	asset, err := s.queries.GetAssetByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "asset not found")
		return
	}

	// Update production fields if any are provided
	if req.ProductionStatus != nil || req.ProductionMvpDate != nil || req.ProductionFullScaleDate != nil {
		params := db.UpdateAssetFieldsParams{ID: uuid}
		if req.ProductionStatus != nil {
			params.ProductionStatus = ptrToText(req.ProductionStatus)
		}
		if req.ProductionMvpDate != nil {
			t, err := time.Parse("2006-01-02", *req.ProductionMvpDate)
			if err != nil {
				s.errorResponse(w, http.StatusBadRequest, "invalid productionMvpDate format, expected YYYY-MM-DD")
				return
			}
			params.ProductionMvpDate = pgtype.Date{Time: t, Valid: true}
		}
		if req.ProductionFullScaleDate != nil {
			t, err := time.Parse("2006-01-02", *req.ProductionFullScaleDate)
			if err != nil {
				s.errorResponse(w, http.StatusBadRequest, "invalid productionFullScaleDate format, expected YYYY-MM-DD")
				return
			}
			params.ProductionFullScaleDate = pgtype.Date{Time: t, Valid: true}
		}
		if _, err := s.queries.UpdateAssetFields(ctx, params); err != nil {
			s.logger.Error("failed to update asset fields", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "failed to update asset fields")
			return
		}
	}

	// Execute custom field updates if any (deep merge)
	if req.CustomFields != nil {
		cfJSON, _ := json.Marshal(req.CustomFields)
		_, err = s.queries.UpdateAssetCustomFields(ctx, db.UpdateAssetCustomFieldsParams{
			ID:           uuid,
			CustomFields: cfJSON,
		})
		if err != nil {
			s.logger.Error("failed to update custom fields", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "failed to update custom fields")
			return
		}
	}

	// Fetch updated asset
	asset, err = s.queries.GetAssetByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch updated asset")
		return
	}

	// Audit log
	user := getUserFromContext(ctx)
	if user != nil {
		name := ""
		if asset.FamilyName.Valid {
			name = asset.FamilyName.String
		}
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionUpdate,
			ResourceType: "asset",
			ResourceID:   id,
			ResourceName: name,
			Details: map[string]interface{}{
				"productionStatus":        req.ProductionStatus,
				"productionMvpDate":       req.ProductionMvpDate,
				"productionFullScaleDate": req.ProductionFullScaleDate,
				"customFields":            req.CustomFields,
			},
			Request: r,
		})
	}

	s.jsonResponse(w, http.StatusOK, toAPIAsset(asset))
}
