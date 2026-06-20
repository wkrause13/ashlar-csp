package api

import (
	"encoding/json"
	"net/http"

	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/db"
)

// OpportunityLineItemResponse represents a line item for the API
type OpportunityLineItemResponse struct {
	ID                  string   `json:"id"`
	SourceID            string   `json:"sourceId"`
	OpportunityID       *string  `json:"opportunityId"`
	OpportunitySourceID *string  `json:"opportunitySourceId"`
	ProductSourceID     *string  `json:"productSourceId"`
	ProductCode         *string  `json:"productCode"`
	ProductName         *string  `json:"productName"`
	Quantity            *float64 `json:"quantity"`
	UnitPrice           *float64 `json:"unitPrice"`
	TotalPrice          *float64 `json:"totalPrice"`
	ListPrice           *float64 `json:"listPrice"`
	Description         *string  `json:"description"`
	ServiceDate         *string  `json:"serviceDate"`
	SortOrder           *int32   `json:"sortOrder"`
	// Custom fields
	SalesType       *string                `json:"salesType"`
	ArrAmount       *float64               `json:"arrAmount"`
	EndDate         *string                `json:"endDate"`
	ChurnDate       *string                `json:"churnDate"`
	UseStartDate    *string                `json:"useStartDate"`
	UseEndDate      *string                `json:"useEndDate"`
	FamilyName      *string                `json:"familyName"`
	ActiveArr       *float64               `json:"activeArr"`
	LicenseType     *string                `json:"licenseType"`
	Environment     *string                `json:"environment"`
	IsWon           *bool                  `json:"isWon"`
	IsServices      *bool                  `json:"isServices"`
	SpecialProduct  *bool                  `json:"specialProduct"`
	NonProd         *bool                  `json:"nonProd"`
	ContractYear    *float64               `json:"contractYear"`
	OfferedDiscount *float64               `json:"offeredDiscount"`
	CustomFields    map[string]interface{} `json:"customFields"`
}

// Opportunity represents an opportunity for the API
type Opportunity struct {
	ID               string                 `json:"id"`
	SourceID         string                 `json:"sourceId"`
	Name             *string                `json:"name"`
	StageName        *string                `json:"stageName"`
	Arr              *float64               `json:"arr"`
	TermStartDate    *string                `json:"termStartDate"`
	TermEndDate      *string                `json:"termEndDate"`
	CloseDate        *string                `json:"closeDate"`
	TermMonths       *float64               `json:"termMonths"`
	OwnerSourceID    *string                `json:"ownerSourceId"`
	IncrementalValue *float64               `json:"incrementalValue"`
	CustomFields     map[string]interface{} `json:"customFields"`
}

func toAPIOpportunity(o db.Opportunity) Opportunity {
	opp := Opportunity{
		ID:               uuidToString(o.ID),
		SourceID:         o.SourceID,
		Name:             textToPtr(o.Name),
		StageName:        textToPtr(o.StageName),
		Arr:              numericToFloat64Ptr(o.Arr),
		TermStartDate:    dateToStringPtr(o.TermStartDate),
		TermEndDate:      dateToStringPtr(o.TermEndDate),
		CloseDate:        dateToStringPtr(o.CloseDate),
		TermMonths:       numericToFloat64Ptr(o.TermMonths),
		OwnerSourceID:    textToPtr(o.OwnerSourceID),
		IncrementalValue: numericToFloat64Ptr(o.IncrementalValue),
	}

	if o.CustomFields != nil {
		var cf map[string]interface{}
		if err := json.Unmarshal(o.CustomFields, &cf); err == nil {
			opp.CustomFields = cf
		}
	}

	return opp
}

// handleGetOpportunity gets a single opportunity by ID
//
//	@Summary		Get opportunity by ID
//	@Description	Returns a single opportunity with all its details including custom fields
//	@Tags			opportunities
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Opportunity ID (UUID)"
//	@Success		200	{object}	Opportunity
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid opportunity ID format"
//	@Failure		404	{object}	docs.ErrorResponse	"Opportunity not found"
//	@Router			/opportunities/{id} [get]
func (s *Server) handleGetOpportunity(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid opportunity ID")
		return
	}

	opp, err := s.queries.GetOpportunityByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "opportunity not found")
		return
	}

	s.jsonResponse(w, http.StatusOK, toAPIOpportunity(opp))
}

// UpdateOpportunityRequest represents a request to update an opportunity
type UpdateOpportunityRequest struct {
	Name         *string                `json:"name,omitempty"`
	StageName    *string                `json:"stageName,omitempty"`
	Arr          *float64               `json:"arr,omitempty"`
	CustomFields map[string]interface{} `json:"customFields,omitempty"`
}

// handleUpdateOpportunity updates an opportunity (partial update)
//
//	@Summary		Update opportunity
//	@Description	Partially updates an opportunity. Supports updating custom fields with deep merge.
//	@Tags			opportunities
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Opportunity ID (UUID)"
//	@Param			request	body		UpdateOpportunityRequest	true	"Fields to update"
//	@Success		200		{object}	Opportunity
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid opportunity ID or request body"
//	@Failure		404		{object}	docs.ErrorResponse	"Opportunity not found"
//	@Failure		500		{object}	docs.ErrorResponse	"Failed to update custom fields"
//	@Router			/opportunities/{id} [patch]
func (s *Server) handleUpdateOpportunity(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid opportunity ID")
		return
	}

	var req UpdateOpportunityRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Get existing opportunity
	opp, err := s.queries.GetOpportunityByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "opportunity not found")
		return
	}

	// Execute custom field updates if any (deep merge)
	if req.CustomFields != nil {
		cfJSON, _ := json.Marshal(req.CustomFields)
		_, err = s.queries.UpdateOpportunityCustomFields(ctx, db.UpdateOpportunityCustomFieldsParams{
			ID:           uuid,
			CustomFields: cfJSON,
		})
		if err != nil {
			s.logger.Error("failed to update custom fields", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "failed to update custom fields")
			return
		}
	}

	// Fetch updated opportunity
	opp, err = s.queries.GetOpportunityByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch updated opportunity")
		return
	}

	// Audit log
	user := getUserFromContext(ctx)
	if user != nil {
		oppName := ""
		if opp.Name.Valid {
			oppName = opp.Name.String
		}
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionUpdate,
			ResourceType: "opportunity",
			ResourceID:   id,
			ResourceName: oppName,
			Details:      map[string]interface{}{"customFields": req.CustomFields},
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusOK, toAPIOpportunity(opp))
}

// handleGetOpportunityLineItems returns line items for an opportunity
//
//	@Summary		Get opportunity line items
//	@Description	Returns all line items associated with an opportunity
//	@Tags			opportunities
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Opportunity ID (UUID)"
//	@Success		200	{array}		OpportunityLineItemResponse
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid opportunity ID format"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to fetch line items"
//	@Router			/opportunities/{id}/line-items [get]
func (s *Server) handleGetOpportunityLineItems(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid opportunity ID")
		return
	}

	// Fetch line items
	lineItems, err := s.queries.ListOpportunityLineItemsByOpportunity(ctx, uuid)
	if err != nil {
		s.logger.Error("failed to fetch opportunity line items", "error", err, "opportunityId", id)
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch line items")
		return
	}

	// Convert to API response
	response := make([]OpportunityLineItemResponse, len(lineItems))
	for i, item := range lineItems {
		oppID := uuidToStringPtr(item.OpportunityID)
		response[i] = OpportunityLineItemResponse{
			ID:                  uuidToString(item.ID),
			SourceID:            item.SourceID,
			OpportunityID:       oppID,
			OpportunitySourceID: textToPtr(item.OpportunitySourceID),
			ProductSourceID:     textToPtr(item.ProductSourceID),
			ProductCode:         textToPtr(item.ProductCode),
			ProductName:         textToPtr(item.ProductName),
			Quantity:            numericToFloat64Ptr(item.Quantity),
			UnitPrice:           numericToFloat64Ptr(item.UnitPrice),
			TotalPrice:          numericToFloat64Ptr(item.TotalPrice),
			ListPrice:           numericToFloat64Ptr(item.ListPrice),
			Description:         textToPtr(item.Description),
			ServiceDate:         dateToStringPtr(item.ServiceDate),
			SortOrder:           int4ToInt32Ptr(item.SortOrder),
			// Custom fields
			SalesType:       textToPtr(item.SalesType),
			ArrAmount:       numericToFloat64Ptr(item.ArrAmount),
			EndDate:         dateToStringPtr(item.EndDate),
			ChurnDate:       dateToStringPtr(item.ChurnDate),
			UseStartDate:    dateToStringPtr(item.UseStartDate),
			UseEndDate:      dateToStringPtr(item.UseEndDate),
			FamilyName:      textToPtr(item.FamilyName),
			ActiveArr:       numericToFloat64Ptr(item.ActiveArr),
			LicenseType:     textToPtr(item.LicenseType),
			Environment:     textToPtr(item.Environment),
			IsWon:           boolPgtypeToPtr(item.IsWon),
			IsServices:      boolPgtypeToPtr(item.IsServices),
			SpecialProduct:  boolPgtypeToPtr(item.SpecialProduct),
			NonProd:         boolPgtypeToPtr(item.NonProd),
			ContractYear:    numericToFloat64Ptr(item.ContractYear),
			OfferedDiscount: numericToFloat64Ptr(item.OfferedDiscount),
		}

		if item.CustomFields != nil {
			var cf map[string]interface{}
			if err := json.Unmarshal(item.CustomFields, &cf); err == nil {
				response[i].CustomFields = cf
			}
		}
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// UpdateOpportunityLineItemRequest represents a request to update a line item
type UpdateOpportunityLineItemRequest struct {
	CustomFields map[string]interface{} `json:"customFields,omitempty"`
}

// handleUpdateOpportunityLineItem updates a line item (partial update)
//
//	@Summary		Update opportunity line item
//	@Description	Partially updates an opportunity line item. Supports updating custom fields with deep merge.
//	@Tags			opportunities
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string								true	"Line item ID (UUID)"
//	@Param			request	body		UpdateOpportunityLineItemRequest	true	"Fields to update"
//	@Success		200		{object}	OpportunityLineItemResponse
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid line item ID or request body"
//	@Failure		404		{object}	docs.ErrorResponse	"Line item not found"
//	@Failure		500		{object}	docs.ErrorResponse	"Failed to update custom fields"
//	@Router			/opportunities/line-items/{id} [patch]
func (s *Server) handleUpdateOpportunityLineItem(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid line item ID")
		return
	}

	var req UpdateOpportunityLineItemRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Get existing line item
	item, err := s.queries.GetOpportunityLineItemByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "line item not found")
		return
	}

	// Execute custom field updates if any (deep merge)
	if req.CustomFields != nil {
		cfJSON, _ := json.Marshal(req.CustomFields)
		_, err = s.queries.UpdateOpportunityLineItemCustomFields(ctx, db.UpdateOpportunityLineItemCustomFieldsParams{
			ID:           uuid,
			CustomFields: cfJSON,
		})
		if err != nil {
			s.logger.Error("failed to update custom fields", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "failed to update custom fields")
			return
		}
	}

	// Fetch updated line item
	item, err = s.queries.GetOpportunityLineItemByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch updated line item")
		return
	}

	// Audit log
	user := getUserFromContext(ctx)
	if user != nil {
		name := ""
		if item.ProductName.Valid {
			name = item.ProductName.String
		}
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionUpdate,
			ResourceType: "opportunity_line_item",
			ResourceID:   id,
			ResourceName: name,
			Details:      map[string]interface{}{"customFields": req.CustomFields},
			Request:      r,
		})
	}

	// Return updated line item (reuse mapping logic from list)
	oppID := uuidToStringPtr(item.OpportunityID)
	response := OpportunityLineItemResponse{
		ID:                  uuidToString(item.ID),
		SourceID:            item.SourceID,
		OpportunityID:       oppID,
		OpportunitySourceID: textToPtr(item.OpportunitySourceID),
		ProductSourceID:     textToPtr(item.ProductSourceID),
		ProductCode:         textToPtr(item.ProductCode),
		ProductName:         textToPtr(item.ProductName),
		Quantity:            numericToFloat64Ptr(item.Quantity),
		UnitPrice:           numericToFloat64Ptr(item.UnitPrice),
		TotalPrice:          numericToFloat64Ptr(item.TotalPrice),
		ListPrice:           numericToFloat64Ptr(item.ListPrice),
		Description:         textToPtr(item.Description),
		ServiceDate:         dateToStringPtr(item.ServiceDate),
		SortOrder:           int4ToInt32Ptr(item.SortOrder),
		// Custom fields
		SalesType:       textToPtr(item.SalesType),
		ArrAmount:       numericToFloat64Ptr(item.ArrAmount),
		EndDate:         dateToStringPtr(item.EndDate),
		ChurnDate:       dateToStringPtr(item.ChurnDate),
		UseStartDate:    dateToStringPtr(item.UseStartDate),
		UseEndDate:      dateToStringPtr(item.UseEndDate),
		FamilyName:      textToPtr(item.FamilyName),
		ActiveArr:       numericToFloat64Ptr(item.ActiveArr),
		LicenseType:     textToPtr(item.LicenseType),
		Environment:     textToPtr(item.Environment),
		IsWon:           boolPgtypeToPtr(item.IsWon),
		IsServices:      boolPgtypeToPtr(item.IsServices),
		SpecialProduct:  boolPgtypeToPtr(item.SpecialProduct),
		NonProd:         boolPgtypeToPtr(item.NonProd),
		ContractYear:    numericToFloat64Ptr(item.ContractYear),
		OfferedDiscount: numericToFloat64Ptr(item.OfferedDiscount),
	}

	if item.CustomFields != nil {
		var cf map[string]interface{}
		if err := json.Unmarshal(item.CustomFields, &cf); err == nil {
			response.CustomFields = cf
		}
	}

	s.jsonResponse(w, http.StatusOK, response)
}
