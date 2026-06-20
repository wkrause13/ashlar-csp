package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/db"
)

// Ensure docs package is imported for swagger annotations
var _ = docs.ErrorResponse{}

func inferCallerApp(r *http.Request) string {
	if r == nil {
		return "unknown"
	}
	for _, header := range []string{"X-Client-App", "X-App-Source", "X-Requested-By"} {
		if v := strings.TrimSpace(r.Header.Get(header)); v != "" {
			return v
		}
	}
	if v := strings.TrimSpace(r.Header.Get("Origin")); v != "" {
		return v
	}
	if v := strings.TrimSpace(r.Header.Get("Referer")); v != "" {
		return v
	}
	if v := strings.TrimSpace(r.Header.Get("User-Agent")); v != "" {
		return v
	}
	return "unknown"
}

func isNotFoundError(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}

// Company represents a company/account for the API
type Company struct {
	ID                           string                 `json:"id"`
	SourceID                     string                 `json:"sourceId"`
	Name                         *string                `json:"name"`
	Website                      *string                `json:"website"`
	Description                  *string                `json:"description"`
	IcpFireLabel                 *string                `json:"icpFireLabel"`
	IcpIntentLabel               *string                `json:"icpIntentLabel"`
	IcpEngagementLabel           *string                `json:"icpEngagementLabel"`
	PropensityType               *string                `json:"propensityType"`
	Churn                        *bool                  `json:"churn"`
	BusinessUseCases             *string                `json:"businessUseCases"`
	ClusterPoolSizeCores         *string                `json:"clusterPoolSizeCores"`
	CloudProviders               *string                `json:"cloudProviders"`
	ObservabilitySolutions       *string                `json:"observabilitySolutions"`
	ArchitectureNotesProfileLink *string                `json:"architectureNotesProfileLink"`
	CsComments                   *string                `json:"csComments"`
	CsTop30                      *bool                  `json:"csTop30"`
	SyncCadence                  *string                `json:"syncCadence"`
	CseOwner                     *string                `json:"cseOwner"`
	Region                       *string                `json:"region"`
	BillingState                 *string                `json:"billingState"`
	ImplementationOwnerRole      *string                `json:"implementationOwnerRole"`
	CorpSlackChannels            *string                `json:"corpSlackChannels"`
	PublicSlackChannels          *string                `json:"publicSlackChannels"`
	ProductsInProduction         *string                `json:"productsInProduction"`
	CsaOwner                     *string                `json:"csaOwner"`
	CsmOwner                     *string                `json:"csmOwner"`
	CsmOwnerExternalID           *string                `json:"csmOwnerExternalId"`
	OwnerEmail                   *string                `json:"ownerEmail"`
	FeaturesUtilized             *string                `json:"featuresUtilized"`
	SuccessPlanUrl               *string                `json:"successPlanUrl"`
	LogoUsage                    *string                `json:"logoUsage"`
	ReferenceAssetsStatus        *string                `json:"referenceAssetsStatus"`
	AssetNotes                   *string                `json:"assetNotes"`
	ProductionStatusNotes        *string                `json:"productionStatusNotes"`
	ProductionStatus             *string                `json:"productionStatus"`
	LifecyclePhase               *string                `json:"lifecyclePhase"`
	TerritoryName                *string                `json:"territoryName"`
	AccountRating                *string                `json:"accountRating"`
	LegalNotes                   *string                `json:"legalNotes"`
	CompanyDomains               *string                `json:"companyDomains"`
	TerritoryRegion              *string                `json:"territoryRegion"`
	GeoAreaPuddle                *string                `json:"geoAreaPuddle"`
	OwnerName                    *string                `json:"ownerName"`
	SfLastModified               *string                `json:"sfLastModified"`
	LocalLastModified            *string                `json:"localLastModified"`
	CreatedAt                    string                 `json:"createdAt"`
	UpdatedAt                    string                 `json:"updatedAt"`
	ClosedWonARR                 *float64               `json:"closedWonArr"`
	CsmHealthScore               *int                   `json:"csmHealthScore"`
	CsmRenewalNotes              *string                `json:"csmRenewalNotes"`
	EnhancedSupportPresent       *bool                  `json:"enhancedSupportPresent"`
	SfAccountType                *string                `json:"sfAccountType,omitempty"`
	CustomFields                 map[string]interface{} `json:"customFields"`
	AiExcluded                   *bool                  `json:"aiExcluded"`
	AiExclusionRestrictions      *string                `json:"aiExclusionRestrictions"`
}

func toAPICompany(c db.Company, arr *float64) Company {
	company := Company{
		ID:                           uuidToString(c.ID),
		SourceID:                     c.SourceID,
		Name:                         textToPtr(c.Name),
		Website:                      textToPtr(c.Website),
		Description:                  textToPtr(c.Description),
		IcpFireLabel:                 textToPtr(c.IcpFireLabel),
		IcpIntentLabel:               textToPtr(c.IcpIntentLabel),
		IcpEngagementLabel:           textToPtr(c.IcpEngagementLabel),
		PropensityType:               textToPtr(c.PropensityType),
		Churn:                        boolToPtr(c.Churn),
		BusinessUseCases:             textToPtr(c.BusinessUseCases),
		ClusterPoolSizeCores:         textToPtr(c.ClusterPoolSizeCores),
		CloudProviders:               textToPtr(c.CloudProviders),
		ObservabilitySolutions:       textToPtr(c.ObservabilitySolutions),
		ArchitectureNotesProfileLink: textToPtr(c.ArchitectureNotesProfileLink),
		CsComments:                   textToPtr(c.CsComments),
		CsTop30:                      boolToPtr(c.CsTop30),
		SyncCadence:                  textToPtr(c.SyncCadence),
		CseOwner:                     textToPtr(c.CseOwner),
		Region:                       textToPtr(c.Region),
		BillingState:                 textToPtr(c.BillingState),
		ImplementationOwnerRole:      textToPtr(c.ImplementationOwnerRole),
		CorpSlackChannels:            textToPtr(c.CorpSlackChannels),
		PublicSlackChannels:          textToPtr(c.PublicSlackChannels),
		ProductsInProduction:         textToPtr(c.ProductsInProduction),
		CsaOwner:                     textToPtr(c.CsaOwner),
		CsmOwner:                     textToPtr(c.CsmOwner),
		CsmOwnerExternalID:           textToPtr(c.CsmOwnerExternalID),
		OwnerEmail:                   textToPtr(c.OwnerEmail),
		FeaturesUtilized:             textToPtr(c.FeaturesUtilized),
		SuccessPlanUrl:               textToPtr(c.SuccessPlanUrl),
		LogoUsage:                    textToPtr(c.LogoUsage),
		ReferenceAssetsStatus:        textToPtr(c.ReferenceAssetsStatus),
		AssetNotes:                   textToPtr(c.AssetNotes),
		ProductionStatusNotes:        textToPtr(c.ProductionStatusNotes),
		ProductionStatus:             textToPtr(c.ProductionStatus),
		LifecyclePhase:               textToPtr(c.LifecyclePhase),
		TerritoryName:                textToPtr(c.TerritoryName),
		AccountRating:                textToPtr(c.AccountRating),
		LegalNotes:                   textToPtr(c.LegalNotes),
		CompanyDomains:               textToPtr(c.CompanyDomains),
		TerritoryRegion:              textToPtr(c.TerritoryRegion),
		GeoAreaPuddle:                textToPtr(c.GeoAreaPuddle),
		OwnerName:                    textToPtr(c.OwnerName),
		SfLastModified:               timestampToPtr(c.SfLastModified),
		LocalLastModified:            timestampToPtr(c.LocalLastModified),
		ClosedWonARR:                 arr,
		CsmHealthScore:               int4ToPtr(c.CsmHealthScore),
		CsmRenewalNotes:              textToPtr(c.CsmRenewalNotes),
		AiExcluded:                   boolToPtr(c.AiExcluded),
		AiExclusionRestrictions:      textToPtr(c.AiExclusionRestrictions),
	}

	if c.CustomFields != nil {
		var cf map[string]interface{}
		if err := json.Unmarshal(c.CustomFields, &cf); err == nil {
			company.CustomFields = cf
		}
	}

	// Extract select Salesforce-only fields from raw JSON.
	if c.Raw != nil {
		var raw map[string]interface{}
		if err := json.Unmarshal(c.Raw, &raw); err == nil {
			if val, ok := raw["Type"]; ok {
				if typeVal, ok := val.(string); ok && typeVal != "" {
					company.SfAccountType = &typeVal
				}
			}
			if val, ok := raw["Enhanced_support_Present__c"]; ok {
				if boolVal, ok := val.(bool); ok {
					company.EnhancedSupportPresent = &boolVal
				}
			}
		}
	}

	if c.CreatedAt.Valid {
		company.CreatedAt = c.CreatedAt.Time.Format(time.RFC3339)
	}
	if c.UpdatedAt.Valid {
		company.UpdatedAt = c.UpdatedAt.Time.Format(time.RFC3339)
	}

	return company
}

// CompanyListItem represents a company in a list (fewer fields for performance)
type CompanyListItem struct {
	ID               string   `json:"id"`
	SourceID         string   `json:"sourceId"`
	Name             *string  `json:"name"`
	ProductionStatus *string  `json:"productionStatus"`
	LifecyclePhase   *string  `json:"lifecyclePhase"`
	HasLocalChanges  bool     `json:"hasLocalChanges"`
	ClosedWonARR     *float64 `json:"closedWonArr"`
	SfAccountType    *string  `json:"sfAccountType,omitempty"`
}

type customerListRow struct {
	ID                pgtype.UUID
	SourceID          string
	Name              pgtype.Text
	ProductionStatus  pgtype.Text
	LifecyclePhase    pgtype.Text
	LocalLastModified pgtype.Timestamptz
	SfAccountType     pgtype.Text
}

func toAPICompanyListItem(c db.Company, arr *float64) CompanyListItem {
	item := CompanyListItem{
		ID:               uuidToString(c.ID),
		SourceID:         c.SourceID,
		Name:             textToPtr(c.Name),
		ProductionStatus: textToPtr(c.ProductionStatus),
		LifecyclePhase:   textToPtr(c.LifecyclePhase),
		HasLocalChanges:  c.LocalLastModified.Valid,
		ClosedWonARR:     arr,
	}
	if c.Raw != nil {
		var raw map[string]interface{}
		if err := json.Unmarshal(c.Raw, &raw); err == nil {
			if val, ok := raw["Type"]; ok {
				if typeVal, ok := val.(string); ok && typeVal != "" {
					item.SfAccountType = &typeVal
				}
			}
		}
	}
	return item
}

// listCustomerAndExCustomerCompanies returns companies whose Salesforce Account
// Type is "Customer" or "Ex-Customer". Customers are sorted first so Ex-Customer
// rows appear at the bottom of the accounts list and search results.
func (s *Server) listCustomerAndExCustomerCompanies(ctx context.Context, limit int, offset int, search string) ([]CompanyListItem, int64, error) {
	const countBase = `
SELECT COUNT(*)
FROM companies
WHERE LOWER(TRIM(COALESCE(raw->>'Type', ''))) IN ('customer', 'ex-customer')
`
	const listBase = `
SELECT id, source_id, name, production_status, lifecycle_phase, local_last_modified, raw->>'Type' AS sf_account_type
FROM companies
WHERE LOWER(TRIM(COALESCE(raw->>'Type', ''))) IN ('customer', 'ex-customer')
`
	const orderClause = ` ORDER BY
  CASE WHEN LOWER(TRIM(COALESCE(raw->>'Type', ''))) = 'customer' THEN 0 ELSE 1 END,
  name`

	var (
		countSQL string
		listSQL  string
		args     []any
	)
	if strings.TrimSpace(search) != "" {
		countSQL = countBase + "AND (name ILIKE '%' || $1 || '%' OR source_id ILIKE '%' || $1 || '%')"
		listSQL = listBase + "AND (name ILIKE '%' || $1 || '%' OR source_id ILIKE '%' || $1 || '%')" + orderClause + " LIMIT $2 OFFSET $3"
		args = []any{search, limit, offset}
	} else {
		countSQL = countBase
		listSQL = listBase + orderClause + " LIMIT $1 OFFSET $2"
		args = []any{limit, offset}
	}

	var total int64
	if strings.TrimSpace(search) != "" {
		if err := s.pool.QueryRow(ctx, countSQL, search).Scan(&total); err != nil {
			return nil, 0, err
		}
	} else {
		if err := s.pool.QueryRow(ctx, countSQL).Scan(&total); err != nil {
			return nil, 0, err
		}
	}

	rows, err := s.pool.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	// Get ARR for all companies (active Closed Won opportunities)
	arrData, err := s.queries.GetAllCompaniesActiveARR(ctx)
	if err != nil {
		s.logger.Error("failed to get ARR data", "error", err)
		arrData = nil
	}
	arrByCompany := make(map[string]float64, len(arrData))
	for _, arr := range arrData {
		companyID := uuidToString(arr.CompanyID)
		if f, ferr := arr.TotalArr.Float64Value(); ferr == nil && f.Valid {
			arrByCompany[companyID] = f.Float64
		}
	}

	result := make([]CompanyListItem, 0, limit)
	for rows.Next() {
		var r customerListRow
		if err := rows.Scan(&r.ID, &r.SourceID, &r.Name, &r.ProductionStatus, &r.LifecyclePhase, &r.LocalLastModified, &r.SfAccountType); err != nil {
			return nil, 0, err
		}
		companyID := uuidToString(r.ID)
		var arrPtr *float64
		if arr, ok := arrByCompany[companyID]; ok {
			arrPtr = &arr
		}
		result = append(result, CompanyListItem{
			ID:               companyID,
			SourceID:         r.SourceID,
			Name:             textToPtr(r.Name),
			ProductionStatus: textToPtr(r.ProductionStatus),
			LifecyclePhase:   textToPtr(r.LifecyclePhase),
			HasLocalChanges:  r.LocalLastModified.Valid,
			ClosedWonARR:     arrPtr,
			SfAccountType:    textToPtr(r.SfAccountType),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return result, total, nil
}

// handleListCompanies returns a paginated list of companies
//
//	@Summary		List companies
//	@Description	Returns a paginated list of companies with optional search. Use the search parameter to filter by company name.
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			limit	query		int		false	"Page size (max 100)"	default(50)
//	@Param			offset	query		int		false	"Page offset"			default(0)
//	@Param			search	query		string	false	"Search term for company name"
//	@Success		200		{object}	object{companies=[]CompanyListItem,total=int64,limit=int,offset=int}
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/companies [get]
func (s *Server) handleListCompanies(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse pagination params
	limit, offset := ParsePagination(r, DefaultPaginationConfig())
	search := r.URL.Query().Get("search")
	includeNonCustomers := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("include_non_customers")), "true")

	// Default customer surfaces to Customer + Ex-Customer records to avoid
	// changing existing app behavior while Account360 uses dedicated broad-link
	// endpoints. Ex-Customer rows are returned but sorted to the bottom.
	if !includeNonCustomers {
		result, total, err := s.listCustomerAndExCustomerCompanies(ctx, limit, offset, search)
		if err != nil {
			s.errorResponse(w, http.StatusInternalServerError, "failed to list companies")
			return
		}
		s.jsonResponse(w, http.StatusOK, map[string]interface{}{
			"companies": result,
			"total":     total,
			"limit":     limit,
			"offset":    offset,
		})
		return
	}

	var companies []db.Company
	var total int64
	var err error

	if search != "" {
		// Use search queries
		searchText := pgtype.Text{String: search, Valid: true}
		companies, err = s.queries.SearchCompanies(ctx, db.SearchCompaniesParams{
			Column1: searchText,
			Limit:   int32(limit),
			Offset:  int32(offset),
		})
		if err != nil {
			s.errorResponse(w, http.StatusInternalServerError, "failed to search companies")
			return
		}
		total, err = s.queries.CountCompaniesSearch(ctx, searchText)
		if err != nil {
			total = 0
		}
	} else {
		// Use regular list queries
		companies, err = s.queries.ListCompanies(ctx, db.ListCompaniesParams{
			Limit:  int32(limit),
			Offset: int32(offset),
		})
		if err != nil {
			s.errorResponse(w, http.StatusInternalServerError, "failed to list companies")
			return
		}
		total, err = s.queries.CountCompanies(ctx)
		if err != nil {
			total = 0
		}
	}

	// Get ARR for all companies (active Closed Won opportunities)
	arrData, err := s.queries.GetAllCompaniesActiveARR(ctx)
	if err != nil {
		s.logger.Error("failed to get ARR data", "error", err)
		arrData = nil
	}

	// Build ARR lookup map
	arrByCompany := make(map[string]float64)
	for _, arr := range arrData {
		companyID := uuidToString(arr.CompanyID)
		if f, err := arr.TotalArr.Float64Value(); err == nil && f.Valid {
			arrByCompany[companyID] = f.Float64
		}
	}

	result := make([]CompanyListItem, 0, len(companies))
	for _, c := range companies {
		companyID := uuidToString(c.ID)
		var arrPtr *float64
		if arr, ok := arrByCompany[companyID]; ok {
			arrPtr = &arr
		}
		result = append(result, toAPICompanyListItem(c, arrPtr))
	}

	s.jsonResponse(w, http.StatusOK, map[string]interface{}{
		"companies": result,
		"total":     total,
		"limit":     limit,
		"offset":    offset,
	})
}

// handleGetCompany returns a single company by ID
//
//	@Summary		Get company
//	@Description	Returns detailed information for a specific company including all fields and ARR
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Company UUID"
//	@Success		200	{object}	Company
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid company ID"
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse	"Company not found"
//	@Router			/companies/{id} [get]
func (s *Server) handleGetCompany(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid company ID")
		return
	}

	company, err := s.queries.GetCompanyByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "company not found")
		return
	}

	// Fetch ARR for this company
	var arrPtr *float64
	arrNumeric, err := s.queries.GetActiveARRByCompany(ctx, uuid)
	if err == nil {
		if f, err := arrNumeric.Float64Value(); err == nil && f.Valid {
			arrPtr = &f.Float64
		}
	}

	s.jsonResponse(w, http.StatusOK, toAPICompany(company, arrPtr))
}

// handleGetCompanyBySourceID returns a single company by source and source_id (e.g. source=salesforce, source_id=SFDC Account Id).
// Used by Account360 to resolve an account id (SFDC) to a Customer360 company so we can show operational data (activities, contacts, etc.).
//
//	@Summary		Get company by source ID
//	@Description	Returns a company by source and source_id (e.g. Salesforce Account Id). Used for Account360 ↔ Customer360 linking.
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			source		query		string	true	"Source (e.g. salesforce)"
//	@Param			source_id	query		string	true	"External ID (e.g. SFDC Account Id)"
//	@Success		200			{object}	Company
//	@Failure		400			{object}	docs.ErrorResponse	"Missing source or source_id"
//	@Failure		401			{object}	docs.ErrorResponse
//	@Failure		404			{object}	docs.ErrorResponse	"Company not found"
//	@Router			/companies/by-source-id [get]
func (s *Server) handleGetCompanyBySourceID(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	source := r.URL.Query().Get("source")
	sourceID := strings.TrimSpace(r.URL.Query().Get("source_id"))
	if source == "" || sourceID == "" {
		s.errorResponse(w, http.StatusBadRequest, "query parameters source and source_id are required")
		return
	}
	sourceIDLen := len(sourceID)
	caller := inferCallerApp(r)
	if source == "salesforce" && sourceIDLen != 18 {
		s.logger.Warn("non-canonical salesforce source_id lookup",
			"source_id_len", sourceIDLen,
			"source_id", sourceID,
			"caller", caller,
			"path", r.URL.Path,
		)
	}
	company, matchType, err := s.resolveCompanyBySourceIDFlexible(ctx, source, sourceID)
	if err != nil {
		if isNotFoundError(err) {
			s.errorResponse(w, http.StatusNotFound, "company not found")
			return
		}
		s.logger.Error("get company by source id failed",
			"source", source,
			"source_id", sourceID,
			"caller", caller,
			"error", err,
		)
		s.errorResponse(w, http.StatusInternalServerError, "failed to look up company")
		return
	}
	if matchType == "prefix" {
		s.logger.Info("salesforce source_id matched via prefix fallback",
			"requested_source_id", sourceID,
			"matched_source_id", company.SourceID,
			"caller", caller,
		)
	}
	var arrPtr *float64
	arrNumeric, err := s.queries.GetActiveARRByCompany(ctx, company.ID)
	if err == nil {
		if f, err := arrNumeric.Float64Value(); err == nil && f.Valid {
			arrPtr = &f.Float64
		}
	}
	s.jsonResponse(w, http.StatusOK, toAPICompany(company, arrPtr))
}

// UpdateCompanyRequest represents a request to update a company
type UpdateCompanyRequest struct {
	CseOwner                     *string `json:"cseOwner,omitempty"`
	CsComments                   *string `json:"csComments,omitempty"`
	SyncCadence                  *string `json:"syncCadence,omitempty"`
	ProductionStatus             *string `json:"productionStatus,omitempty"`
	ProductionStatusNotes        *string `json:"productionStatusNotes,omitempty"`
	LifecyclePhase               *string `json:"lifecyclePhase,omitempty"`
	CsTop30                      *bool   `json:"csTop30,omitempty"`
	ArchitectureNotesProfileLink *string `json:"architectureNotesProfileLink,omitempty"`
	SuccessPlanUrl               *string `json:"successPlanUrl,omitempty"`
	AssetNotes                   *string `json:"assetNotes,omitempty"`
	LegalNotes                   *string `json:"legalNotes,omitempty"`
	CsmRenewalNotes              *string `json:"csmRenewalNotes,omitempty"`
	CsmHealthScore               *int    `json:"csmHealthScore,omitempty"`
	CsmChurnExpected             *string `json:"csmChurnExpected,omitempty"`
	CsmExpansionExpected         *bool   `json:"csmExpansionExpected,omitempty"`
	CsmCommercialResponsibility  *string `json:"csmCommercialResponsibility,omitempty"`
	// Technical fields (bidirectional sync)
	CloudProviders         *string                `json:"cloudProviders,omitempty"`
	FeaturesUtilized       *string                `json:"featuresUtilized,omitempty"`
	BusinessUseCases       *string                `json:"businessUseCases,omitempty"`
	ObservabilitySolutions *string                `json:"observabilitySolutions,omitempty"`
	CustomFields           map[string]interface{} `json:"customFields,omitempty"`
	// AI exclusion fields (admin-only)
	AiExcluded              *bool   `json:"aiExcluded,omitempty"`
	AiExclusionRestrictions *string `json:"aiExclusionRestrictions,omitempty"`
}

// handleUpdateCompany updates company fields (partial update)
//
//	@Summary		Update company
//	@Description	Performs a partial update on a company. Only provided fields are updated.
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string					true	"Company UUID"
//	@Param			request	body		UpdateCompanyRequest	true	"Fields to update"
//	@Success		200		{object}	Company
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid request"
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		404		{object}	docs.ErrorResponse	"Company not found"
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/companies/{id} [patch]
func (s *Server) handleUpdateCompany(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid company ID")
		return
	}

	var req UpdateCompanyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Get existing company
	company, err := s.queries.GetCompanyByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "company not found")
		return
	}

	// Build dynamic update query
	// For simplicity, we'll use raw SQL for partial updates
	updates := make(map[string]interface{})

	if req.CseOwner != nil {
		updates["cse_owner"] = *req.CseOwner
	}
	if req.CsComments != nil {
		updates["cs_comments"] = *req.CsComments
	}
	if req.SyncCadence != nil {
		updates["sync_cadence"] = *req.SyncCadence
	}
	if req.ProductionStatus != nil {
		updates["production_status"] = *req.ProductionStatus
	}
	if req.ProductionStatusNotes != nil {
		updates["production_status_notes"] = *req.ProductionStatusNotes
	}
	if req.LifecyclePhase != nil {
		updates["lifecycle_phase"] = *req.LifecyclePhase
	}
	if req.CsTop30 != nil {
		updates["cs_top_30"] = *req.CsTop30
	}
	if req.ArchitectureNotesProfileLink != nil {
		updates["architecture_notes_profile_link"] = *req.ArchitectureNotesProfileLink
	}
	if req.SuccessPlanUrl != nil {
		updates["success_plan_url"] = *req.SuccessPlanUrl
	}
	if req.AssetNotes != nil {
		updates["asset_notes"] = *req.AssetNotes
	}
	if req.LegalNotes != nil {
		updates["legal_notes"] = *req.LegalNotes
	}
	if req.CsmRenewalNotes != nil {
		updates["csm_renewal_notes"] = *req.CsmRenewalNotes
	}
	if req.CsmHealthScore != nil {
		updates["csm_health_score"] = *req.CsmHealthScore
	}
	if req.CsmChurnExpected != nil {
		// Validate enum value
		val := *req.CsmChurnExpected
		if val != "" && val != "full" && val != "partial" {
			s.errorResponse(w, http.StatusBadRequest, "csmChurnExpected must be 'full', 'partial', or empty")
			return
		}
		if val == "" {
			updates["csm_churn_expected"] = nil
		} else {
			updates["csm_churn_expected"] = val
		}
	}
	if req.CsmExpansionExpected != nil {
		updates["csm_expansion_expected"] = *req.CsmExpansionExpected
	}
	if req.CsmCommercialResponsibility != nil {
		// Validate enum value
		val := *req.CsmCommercialResponsibility
		if val != "" && val != "cs" && val != "sales" {
			s.errorResponse(w, http.StatusBadRequest, "csmCommercialResponsibility must be 'cs', 'sales', or empty")
			return
		}
		if val == "" {
			updates["csm_commercial_responsibility"] = nil
		} else {
			updates["csm_commercial_responsibility"] = val
		}
	}
	// Technical fields (bidirectional sync)
	if req.CloudProviders != nil {
		updates["cloud_providers"] = *req.CloudProviders
	}
	if req.FeaturesUtilized != nil {
		updates["features_utilized"] = *req.FeaturesUtilized
	}
	if req.BusinessUseCases != nil {
		updates["business_use_cases"] = *req.BusinessUseCases
	}
	if req.ObservabilitySolutions != nil {
		updates["observability_solutions"] = *req.ObservabilitySolutions
	}

	// AI exclusion fields (admin-only)
	if req.AiExcluded != nil || req.AiExclusionRestrictions != nil {
		user := getUserFromContext(ctx)
		if user == nil || !user.IsAdmin() {
			s.errorResponse(w, http.StatusForbidden, "Admin access required to modify AI exclusion settings")
			return
		}
		if req.AiExcluded != nil {
			updates["ai_excluded"] = *req.AiExcluded
		}
		if req.AiExclusionRestrictions != nil {
			updates["ai_exclusion_restrictions"] = *req.AiExclusionRestrictions
		}
	}

	if len(updates) == 0 && req.CustomFields == nil {
		s.jsonResponse(w, http.StatusOK, toAPICompany(company, nil))
		return
	}

	// Execute standard field updates if any
	if len(updates) > 0 {
		if err := s.updateCompanyFields(ctx, uuid, updates); err != nil {
			s.logger.Error("failed to update company", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "failed to update company")
			return
		}
	}

	// Execute custom field updates if any (deep merge)
	if req.CustomFields != nil {
		cfJSON, _ := json.Marshal(req.CustomFields)
		_, err = s.queries.UpdateCompanyCustomFields(ctx, db.UpdateCompanyCustomFieldsParams{
			ID:           uuid,
			CustomFields: cfJSON,
		})
		if err != nil {
			s.logger.Error("failed to update custom fields", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "failed to update custom fields")
			return
		}
	}

	// Fetch updated company
	company, err = s.queries.GetCompanyByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch updated company")
		return
	}

	// Audit log for company update
	user := getUserFromContext(ctx)
	if user != nil {
		companyName := ""
		if company.Name.Valid {
			companyName = company.Name.String
		}

		details := map[string]interface{}{"updates": updates}
		if req.CustomFields != nil {
			details["customFields"] = req.CustomFields
		}

		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionUpdate,
			ResourceType: audit.ResourceCompany,
			ResourceID:   id,
			ResourceName: companyName,
			Details:      details,
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusOK, toAPICompany(company, nil))
}

// updateCompanyFields performs a dynamic partial update
func (s *Server) updateCompanyFields(ctx context.Context, id pgtype.UUID, updates map[string]interface{}) error {
	// Validate all columns are in allowlist to prevent SQL injection
	if err := ValidateUpdateColumns(updates); err != nil {
		return fmt.Errorf("invalid update: %w", err)
	}

	// Check if any fields that sync to Salesforce are being updated
	// Local-only fields (AI exclusion) shouldn't trigger the unsync'd state
	localOnlyFields := map[string]bool{
		"ai_excluded":               true,
		"ai_exclusion_restrictions": true,
	}

	hasSyncableChanges := false
	for field := range updates {
		if !localOnlyFields[field] {
			hasSyncableChanges = true
			break
		}
	}

	// Build the SET clause dynamically
	query := "UPDATE companies SET "
	args := []interface{}{}
	i := 1

	for field, value := range updates {
		if i > 1 {
			query += ", "
		}
		query += field + " = $" + strconv.Itoa(i)
		args = append(args, value)
		i++
	}

	// Only set local_last_modified if there are changes that need to sync to Salesforce
	// Local-only fields like AI exclusion should not trigger the "Unsync'd" state
	if hasSyncableChanges {
		query += ", local_last_modified = NOW()"
	}

	query += " WHERE id = $" + strconv.Itoa(i)
	args = append(args, id)

	_, err := s.pool.Exec(ctx, query, args...)
	return err
}

// parseUUID parses a UUID string into pgtype.UUID
func parseUUID(s string) (pgtype.UUID, error) {
	var uuid pgtype.UUID
	err := uuid.Scan(s)
	return uuid, err
}
