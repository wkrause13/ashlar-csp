package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/salesforce"
)

// Swagger type references for documentation
var _ docs.ErrorResponse

// FieldMapping represents a field mapping for the API
type FieldMapping struct {
	ID             string  `json:"id"`
	ObjectName     string  `json:"objectName"`
	SfFieldName    string  `json:"sfFieldName"`
	LocalFieldName string  `json:"localFieldName"`
	Direction      string  `json:"direction"`
	Description    *string `json:"description"`
	SfFieldType    *string `json:"sfFieldType"`
	LocalFieldType *string `json:"localFieldType"`
	IsRequired     bool    `json:"isRequired"`
	IsUpdateable   bool    `json:"isUpdateable"`
	CreatedAt      string  `json:"createdAt"`
	UpdatedAt      string  `json:"updatedAt"`
	CustomerID     *string `json:"customerId"`
	IsCustom       bool    `json:"isCustom"`
	IsActive       bool    `json:"isActive"`
	IsSearchable   bool    `json:"isSearchable"`
	IndexStatus    string  `json:"indexStatus"`
	IndexName      *string `json:"indexName"`
	LastIndexError *string `json:"lastIndexError"`
}

func toAPIFieldMapping(m db.FieldMapping) FieldMapping {
	fm := FieldMapping{
		ID:             uuidToString(m.ID),
		ObjectName:     m.ObjectName,
		SfFieldName:    m.SfFieldName,
		LocalFieldName: m.LocalFieldName,
		Direction:      m.Direction,
		IsRequired:     m.IsRequired.Bool,
		IsUpdateable:   m.IsUpdateable.Bool,
		IsCustom:       m.IsCustom,
		IsActive:       m.IsActive,
		IsSearchable:   m.IsSearchable,
		IndexStatus:    string(m.IndexStatus),
	}

	if m.CustomerID != "" {
		fm.CustomerID = &m.CustomerID
	}
	if m.Description.Valid {
		fm.Description = &m.Description.String
	}
	if m.SfFieldType.Valid {
		fm.SfFieldType = &m.SfFieldType.String
	}
	if m.LocalFieldType.Valid {
		fm.LocalFieldType = &m.LocalFieldType.String
	}
	if m.IndexName.Valid {
		fm.IndexName = &m.IndexName.String
	}
	if m.LastIndexError.Valid {
		fm.LastIndexError = &m.LastIndexError.String
	}
	if m.CreatedAt.Valid {
		fm.CreatedAt = m.CreatedAt.Time.Format(time.RFC3339)
	}
	if m.UpdatedAt.Valid {
		fm.UpdatedAt = m.UpdatedAt.Time.Format(time.RFC3339)
	}

	return fm
}

// handleListFields lists fields for an object
//
//	@Summary		List field mappings
//	@Description	Returns field mappings for a Salesforce object, optionally filtered by customer
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			object		query		string	false	"Salesforce object name (e.g., Account)"
//	@Param			customer_id	query		string	false	"Customer ID for customer-specific mappings"
//	@Param			effective	query		boolean	false	"If true, returns effective mappings (merged with defaults)"
//	@Success		200			{array}		FieldMapping
//	@Failure		500			{object}	docs.ErrorResponse
//	@Router			/admin/field-mappings [get]
func (s *Server) handleListFields(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Support both path value (legacy) and query param
	objectName := r.PathValue("object")
	if objectName == "" {
		objectName = r.URL.Query().Get("object")
	}

	customerID := r.URL.Query().Get("customer_id")
	effective := r.URL.Query().Get("effective") == "true"

	var mappings []db.FieldMapping
	var err error

	if effective {
		mappings, err = s.mappings.GetEffectiveMappings(ctx, objectName, customerID)
	} else {
		mappings, err = s.queries.GetFieldMappings(ctx, objectName)
		// Filter by customer_id if not effective
		var filtered []db.FieldMapping
		for _, m := range mappings {
			if customerID == "" || m.CustomerID == customerID {
				filtered = append(filtered, m)
			}
		}
		mappings = filtered
	}

	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to get field mappings")
		return
	}

	result := make([]FieldMapping, 0, len(mappings))
	for _, m := range mappings {
		result = append(result, toAPIFieldMapping(m))
	}

	s.jsonResponse(w, http.StatusOK, result)
}

// handleGetField gets a specific field mapping by object and field name
//
//	@Summary		Get field mapping
//	@Description	Returns a specific field mapping by object and field name
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			object		path		string	true	"Salesforce object name"
//	@Param			field		path		string	true	"Salesforce field name"
//	@Param			customer_id	query		string	false	"Customer ID for customer-specific mappings"
//	@Success		200			{object}	FieldMapping
//	@Failure		404			{object}	docs.ErrorResponse
//	@Router			/objects/{object}/fields/{field} [get]
func (s *Server) handleGetField(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	objectName := r.PathValue("object")
	fieldName := r.PathValue("field")
	customerID := r.URL.Query().Get("customer_id")

	mapping, err := s.queries.GetFieldMapping(ctx, db.GetFieldMappingParams{
		CustomerID:  customerID,
		ObjectName:  objectName,
		SfFieldName: fieldName,
	})
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "field not found")
		return
	}

	s.jsonResponse(w, http.StatusOK, toAPIFieldMapping(mapping))
}

// handleGetFieldByID gets a specific field mapping by ID
//
//	@Summary		Get field mapping by ID
//	@Description	Returns a specific field mapping by its UUID
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Field mapping UUID"
//	@Success		200	{object}	FieldMapping
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Router			/admin/field-mappings/{id} [get]
func (s *Server) handleGetFieldByID(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")
	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid mapping ID")
		return
	}

	mapping, err := s.queries.GetFieldMappingByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "field mapping not found")
		return
	}

	s.jsonResponse(w, http.StatusOK, toAPIFieldMapping(mapping))
}

// CreateFieldRequest represents a request to create a field mapping
type CreateFieldRequest struct {
	ObjectName     string  `json:"objectName"` // Optional, can be in path
	SfFieldName    string  `json:"sfFieldName"`
	LocalFieldName string  `json:"localFieldName"`
	Direction      string  `json:"direction"`
	Description    *string `json:"description"`
	SfFieldType    *string `json:"sfFieldType"`
	LocalFieldType *string `json:"localFieldType"`
	IsRequired     bool    `json:"isRequired"`
	IsUpdateable   bool    `json:"isUpdateable"`
	CustomerID     *string `json:"customerId"`
	IsCustom       bool    `json:"isCustom"`
	IsSearchable   bool    `json:"isSearchable"`
}

// handleCreateField creates a new field mapping
//
//	@Summary		Create field mapping
//	@Description	Creates a new field mapping for a Salesforce object. Requires admin role.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		CreateFieldRequest	true	"Field mapping details"
//	@Success		201		{object}	FieldMapping
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		403		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/admin/field-mappings [post]
func (s *Server) handleCreateField(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()

	var req CreateFieldRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	objectName := r.PathValue("object")
	if objectName == "" {
		objectName = req.ObjectName
	}
	if objectName == "" {
		s.errorResponse(w, http.StatusBadRequest, "object name is required")
		return
	}

	if req.SfFieldName == "" || req.LocalFieldName == "" {
		s.errorResponse(w, http.StatusBadRequest, "sfFieldName and localFieldName are required")
		return
	}

	if !isValidDirection(req.Direction) {
		s.errorResponse(w, http.StatusBadRequest, "invalid direction")
		return
	}

	// Auto-populate field types from Salesforce if not provided
	if s.sfClient != nil && (req.SfFieldType == nil || req.LocalFieldType == nil) {
		descResp, err := s.sfClient.Describe(ctx, objectName)
		if err != nil {
			s.logger.Warn("failed to describe object for type auto-population",
				"object", objectName, "error", err)
		} else {
			for _, f := range descResp.Fields {
				if f.Name == req.SfFieldName {
					if req.SfFieldType == nil {
						req.SfFieldType = &f.Type
					}
					if req.LocalFieldType == nil {
						localType := salesforce.MapSFTypeToPostgres(f.Type)
						req.LocalFieldType = &localType
					}
					// Also populate updateable from SF metadata
					req.IsUpdateable = f.Updateable
					break
				}
			}
		}
	}

	user := getUserFromContext(ctx)

	// Use the authenticated user's tenant ID
	// Fall back to "solo-io" if not set (for backwards compatibility)
	customerIDVal := user.TenantID
	if customerIDVal == "" {
		customerIDVal = "solo-io"
	}
	// Allow explicit override via request if provided
	if req.CustomerID != nil && *req.CustomerID != "" {
		customerIDVal = *req.CustomerID
	}
	mapping, err := s.mappings.UpsertFieldMapping(ctx, db.UpsertFieldMappingParams{
		CustomerID:     customerIDVal,
		ObjectName:     objectName,
		SfFieldName:    req.SfFieldName,
		LocalFieldName: req.LocalFieldName,
		Direction:      req.Direction,
		SfFieldType:    ptrToText(req.SfFieldType),
		LocalFieldType: ptrToText(req.LocalFieldType),
		IsRequired:     pgtype.Bool{Bool: req.IsRequired, Valid: true},
		IsUpdateable:   pgtype.Bool{Bool: req.IsUpdateable, Valid: true},
		IsCustom:       req.IsCustom,
		IsActive:       true,
		IsSearchable:   req.IsSearchable,
		CreatedBy:      pgtype.Text{String: user.Email, Valid: true},
		UpdatedBy:      pgtype.Text{String: user.Email, Valid: true},
	})

	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, fmt.Sprintf("failed to create mapping: %v", err))
		return
	}

	s.cache.Invalidate(objectName, mapping.CustomerID)

	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    user.Email,
		UserName:     user.Name,
		Action:       audit.ActionCreate,
		ResourceType: audit.ResourceField,
		ResourceID:   uuidToString(mapping.ID),
		ResourceName: fmt.Sprintf("%s.%s", objectName, mapping.SfFieldName),
		Details:      map[string]interface{}{"mapping": mapping},
		Request:      r,
	})

	s.jsonResponse(w, http.StatusCreated, toAPIFieldMapping(mapping))
}

// UpdateFieldRequest represents a request to update a field mapping
type UpdateFieldRequest struct {
	Direction    *string `json:"direction,omitempty"`
	Description  *string `json:"description,omitempty"`
	IsSearchable *bool   `json:"isSearchable,omitempty"`
	IsActive     *bool   `json:"isActive,omitempty"`
}

// handleUpdateFieldByID updates a field mapping by ID
//
//	@Summary		Update field mapping
//	@Description	Updates an existing field mapping by ID. Requires admin role.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string				true	"Field mapping UUID"
//	@Param			request	body		UpdateFieldRequest	true	"Fields to update"
//	@Success		200		{object}	FieldMapping
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		403		{object}	docs.ErrorResponse
//	@Failure		404		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/admin/field-mappings/{id} [put]
func (s *Server) handleUpdateFieldByID(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()
	idStr := r.PathValue("id")
	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid mapping ID")
		return
	}

	var req UpdateFieldRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	existing, err := s.queries.GetFieldMappingByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "field mapping not found")
		return
	}

	user := getUserFromContext(ctx)
	params := db.UpsertFieldMappingParams{
		CustomerID:     existing.CustomerID,
		ObjectName:     existing.ObjectName,
		SfFieldName:    existing.SfFieldName,
		LocalFieldName: existing.LocalFieldName,
		Direction:      existing.Direction,
		SfFieldType:    existing.SfFieldType,
		LocalFieldType: existing.LocalFieldType,
		IsRequired:     existing.IsRequired,
		IsUpdateable:   existing.IsUpdateable,
		IsCustom:       existing.IsCustom,
		IsActive:       existing.IsActive,
		IsSearchable:   existing.IsSearchable,
		UpdatedBy:      pgtype.Text{String: user.Email, Valid: true},
	}

	if req.Direction != nil {
		if !isValidDirection(*req.Direction) {
			s.errorResponse(w, http.StatusBadRequest, "invalid direction")
			return
		}
		params.Direction = *req.Direction
	}
	if req.IsActive != nil {
		params.IsActive = *req.IsActive
	}
	if req.IsSearchable != nil {
		params.IsSearchable = *req.IsSearchable
	}

	updated, err := s.mappings.UpsertFieldMapping(ctx, params)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to update mapping")
		return
	}

	s.cache.Invalidate(updated.ObjectName, updated.CustomerID)

	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    user.Email,
		UserName:     user.Name,
		Action:       audit.ActionUpdate,
		ResourceType: audit.ResourceField,
		ResourceID:   uuidToString(updated.ID),
		ResourceName: fmt.Sprintf("%s.%s", updated.ObjectName, updated.SfFieldName),
		Details:      map[string]interface{}{"old": existing, "new": updated},
		Request:      r,
	})

	s.jsonResponse(w, http.StatusOK, toAPIFieldMapping(updated))
}

// handleUpdateField updates a field mapping (legacy)
//
//	@Summary		Update field mapping (legacy)
//	@Description	Updates a field mapping by object and field name. Requires admin role. Deprecated: use PUT /admin/field-mappings/{id} instead.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			object		path		string				true	"Salesforce object name"
//	@Param			field		path		string				true	"Salesforce field name"
//	@Param			customer_id	query		string				false	"Customer ID for customer-specific mappings"
//	@Param			request		body		UpdateFieldRequest	true	"Fields to update"
//	@Success		200			{object}	FieldMapping
//	@Failure		400			{object}	docs.ErrorResponse
//	@Failure		401			{object}	docs.ErrorResponse
//	@Failure		403			{object}	docs.ErrorResponse
//	@Failure		404			{object}	docs.ErrorResponse
//	@Failure		500			{object}	docs.ErrorResponse
//	@Router			/objects/{object}/fields/{field} [put]
func (s *Server) handleUpdateField(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()
	objectName := r.PathValue("object")
	fieldName := r.PathValue("field")
	customerID := r.URL.Query().Get("customer_id")

	var req UpdateFieldRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	existing, err := s.queries.GetFieldMapping(ctx, db.GetFieldMappingParams{
		CustomerID:  customerID,
		ObjectName:  objectName,
		SfFieldName: fieldName,
	})
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "field not found")
		return
	}

	// Delegate to UpdateFieldByID logic
	reqID := uuidToString(existing.ID)
	r.SetPathValue("id", reqID)
	s.handleUpdateFieldByID(w, r)
}

// handleDeleteFieldByID deletes a field mapping by ID
//
//	@Summary		Delete field mapping
//	@Description	Deletes a field mapping by ID. Requires admin role.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Param			id	path	string	true	"Field mapping UUID"
//	@Success		204	"No content"
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		403	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/admin/field-mappings/{id} [delete]
func (s *Server) handleDeleteFieldByID(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()
	idStr := r.PathValue("id")
	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid mapping ID")
		return
	}

	mapping, err := s.queries.GetFieldMappingByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "field mapping not found")
		return
	}

	if err := s.queries.DeleteFieldMapping(ctx, mapping.ID); err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to delete mapping")
		return
	}

	s.cache.Invalidate(mapping.ObjectName, mapping.CustomerID)

	user := getUserFromContext(ctx)
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    user.Email,
		UserName:     user.Name,
		Action:       audit.ActionDelete,
		ResourceType: audit.ResourceField,
		ResourceID:   idStr,
		ResourceName: fmt.Sprintf("%s.%s", mapping.ObjectName, mapping.SfFieldName),
		Request:      r,
	})

	w.WriteHeader(http.StatusNoContent)
}

// handleDeleteField deletes a field mapping (legacy)
//
//	@Summary		Delete field mapping (legacy)
//	@Description	Deletes a field mapping by object and field name. Requires admin role. Deprecated: use DELETE /admin/field-mappings/{id} instead.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Param			object		path	string	true	"Salesforce object name"
//	@Param			field		path	string	true	"Salesforce field name"
//	@Param			customer_id	query	string	false	"Customer ID for customer-specific mappings"
//	@Success		204			"No content"
//	@Failure		401			{object}	docs.ErrorResponse
//	@Failure		403			{object}	docs.ErrorResponse
//	@Failure		404			{object}	docs.ErrorResponse
//	@Failure		500			{object}	docs.ErrorResponse
//	@Router			/objects/{object}/fields/{field} [delete]
func (s *Server) handleDeleteField(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()
	objectName := r.PathValue("object")
	fieldName := r.PathValue("field")
	customerID := r.URL.Query().Get("customer_id")

	mapping, err := s.queries.GetFieldMapping(ctx, db.GetFieldMappingParams{
		CustomerID:  customerID,
		ObjectName:  objectName,
		SfFieldName: fieldName,
	})
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "field not found")
		return
	}

	r.SetPathValue("id", uuidToString(mapping.ID))
	s.handleDeleteFieldByID(w, r)
}

// handleUpdateFieldDirection (legacy wrapper)
func (s *Server) handleUpdateFieldDirection(w http.ResponseWriter, r *http.Request) {
	s.handleUpdateField(w, r)
}

// handleUpdateFieldDescription (legacy wrapper)
func (s *Server) handleUpdateFieldDescription(w http.ResponseWriter, r *http.Request) {
	s.handleUpdateField(w, r)
}

// handleListAvailableFields lists fields available in Salesforce but not yet mapped
//
//	@Summary		List available Salesforce fields
//	@Description	Returns fields available in Salesforce that are not yet mapped. Requires admin role.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			object	query		string	true	"Salesforce object name (e.g., Account)"
//	@Success		200		{array}		object{name=string,label=string,type=string,custom=boolean}
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		403		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/admin/sf-available-fields [get]
func (s *Server) handleListAvailableFields(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	objectName := r.URL.Query().Get("object")
	if objectName == "" {
		s.errorResponse(w, http.StatusBadRequest, "object parameter is required")
		return
	}

	// Use legacy discover implementation
	s.handleDiscoverFields(w, r)
}

// handleDiscoverFields fetches Salesforce object metadata and returns unmapped fields
//
//	@Summary		Discover unmapped Salesforce fields
//	@Description	Fetches Salesforce object metadata and returns fields that are not yet mapped. Requires admin role.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			object	path		string	true	"Salesforce object name"
//	@Success		200		{array}		object{name=string,label=string,type=string,custom=boolean}
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		403		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/objects/{object}/discover [get]
func (s *Server) handleDiscoverFields(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	if s.sfClient == nil {
		s.errorResponse(w, http.StatusServiceUnavailable, "Salesforce not configured - field discovery is unavailable")
		return
	}

	objectName := r.PathValue("object")
	if objectName == "" {
		objectName = r.URL.Query().Get("object")
	}

	sfDescribe, err := s.sfClient.Describe(r.Context(), objectName)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, fmt.Sprintf("failed to describe Salesforce object: %v", err))
		return
	}

	mappedFields, err := s.queries.GetFieldMappings(r.Context(), objectName)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, fmt.Sprintf("failed to get existing field mappings: %v", err))
		return
	}

	mappedSfFieldNames := make(map[string]struct{})
	for _, m := range mappedFields {
		// Only consider it "mapped" if it's for the same customer or is a platform default
		// For simplicity, we just check platform defaults here
		if m.CustomerID == "" {
			mappedSfFieldNames[m.SfFieldName] = struct{}{}
		}
	}

	type DiscoveredField struct {
		Name         string `json:"name"`
		Label        string `json:"label"`
		Type         string `json:"type"`
		IsCustom     bool   `json:"isCustom"`
		IsUpdateable bool   `json:"isUpdateable"`
	}

	var unmapped []DiscoveredField
	for _, sfField := range sfDescribe.Fields {
		if _, exists := mappedSfFieldNames[sfField.Name]; !exists {
			unmapped = append(unmapped, DiscoveredField{
				Name:         sfField.Name,
				Label:        sfField.Label,
				Type:         sfField.Type,
				IsCustom:     sfField.Custom,
				IsUpdateable: sfField.Updateable,
			})
		}
	}

	s.jsonResponse(w, http.StatusOK, unmapped)
}

// _listObjectFieldsRoute is a documentation stub for GET /objects/{object}/fields. The actual handler is handleListFields.
//
//	@Summary		List fields for an object
//	@Description	Returns field mappings for a Salesforce object via the /objects/{object}/fields alias. Optionally filtered by customer or merged with platform defaults via the effective flag.
//	@Tags			entities
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			object		path		string	true	"Salesforce object name (e.g., Account)"
//	@Param			customer_id	query		string	false	"Customer ID for customer-specific mappings"
//	@Param			effective	query		boolean	false	"If true, returns effective mappings (merged with defaults)"
//	@Success		200			{array}		FieldMapping
//	@Failure		500			{object}	docs.ErrorResponse
//	@Router			/objects/{object}/fields [get]
func (s *Server) _listObjectFieldsRoute(_ http.ResponseWriter, _ *http.Request) {}
