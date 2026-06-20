package api

import (
	"net/http"
	"sort"
	"strings"
)

// FieldMetadata describes a field's properties for filtering and display
type FieldMetadata struct {
	Name       string   `json:"name"`
	Label      string   `json:"label"`
	Type       string   `json:"type"` // string, number, date, boolean, array, select
	Operators  []string `json:"operators"`
	Filterable bool     `json:"filterable"`
	Sortable   bool     `json:"sortable"`
	Options    []string `json:"options,omitempty"`   // For select type fields
	IsSpecial  bool     `json:"isSpecial,omitempty"` // Indicates this is a special filter that requires custom handling
}

// Operator sets by type
var (
	stringOperators      = []string{"eq", "neq", "contains", "not_contains", "starts_with", "ends_with", "is_empty", "is_not_empty"}
	numberOperators      = []string{"eq", "neq", "gt", "gte", "lt", "lte", "is_empty", "is_not_empty"}
	dateOperators        = []string{"eq", "neq", "gt", "gte", "lt", "lte", "is_empty", "is_not_empty"}
	boolOperators        = []string{"eq", "neq"}
	arrayOperators       = []string{"contains", "not_contains", "is_empty", "is_not_empty"}
	uuidOperators        = []string{"eq", "neq", "is_empty", "is_not_empty"}
	selectOperators      = []string{"eq", "neq"}
	multiselectOperators = []string{"any_of", "all_of", "none_of"}
)

// Entity metadata definitions
var entityMetadata = map[string][]FieldMetadata{
	"companies": {
		{Name: "id", Label: "ID", Type: "uuid", Operators: uuidOperators, Filterable: true, Sortable: true},
		{Name: "source_id", Label: "Salesforce ID", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "sentiment_risk", Label: "Sentiment Analytics", Type: "select", Operators: selectOperators, Filterable: true, Sortable: false, IsSpecial: true},
		{Name: "name", Label: "Name", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "website", Label: "Website", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "description", Label: "Description", Type: "string", Operators: stringOperators, Filterable: true, Sortable: false},
		{Name: "icp_fire_label", Label: "ICP Fire Label", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "icp_intent_label", Label: "ICP Intent Label", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "icp_recency", Label: "ICP Recency", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "icp_engagement_label", Label: "ICP Engagement Label", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "propensity_type", Label: "Propensity Type", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "churn", Label: "Churn", Type: "boolean", Operators: boolOperators, Filterable: true, Sortable: true},
		{Name: "business_use_cases", Label: "Business Use Cases", Type: "array", Operators: arrayOperators, Filterable: true, Sortable: false},
		{Name: "api_services_count", Label: "API Services Count", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "avg_throughput_rps", Label: "Avg Throughput RPS", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "peak_throughput_rps", Label: "Peak Throughput RPS", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "cluster_pool_size_cores", Label: "Cluster Pool Size Cores", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "cloud_providers", Label: "Cloud Providers", Type: "array", Operators: arrayOperators, Filterable: true, Sortable: false},
		{Name: "observability_solutions", Label: "Observability Solutions", Type: "array", Operators: arrayOperators, Filterable: true, Sortable: false},
		{Name: "prod_licenses_purchased", Label: "Prod Licenses Purchased", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "prod_licenses_utilized", Label: "Prod Licenses Utilized", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "architecture_notes_profile_link", Label: "Architecture Notes Link", Type: "string", Operators: stringOperators, Filterable: true, Sortable: false},
		{Name: "cs_comments", Label: "CS Comments", Type: "string", Operators: stringOperators, Filterable: true, Sortable: false},
		{Name: "cs_top_30", Label: "CS Top 30", Type: "boolean", Operators: boolOperators, Filterable: true, Sortable: true},
		{Name: "next_cs_meeting_date", Label: "Next CS Meeting Date", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "sync_cadence", Label: "Sync Cadence", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "cse_owner", Label: "CSE Owner", Type: "multiselect", Operators: multiselectOperators, Filterable: true, Sortable: true, IsSpecial: true},
		{Name: "region", Label: "Region", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "billing_state", Label: "Billing State", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "implementation_owner_role", Label: "Implementation Owner Role", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "corp_slack_channels", Label: "Corp Slack Channels", Type: "string", Operators: stringOperators, Filterable: true, Sortable: false},
		{Name: "public_slack_channels", Label: "Public Slack Channels", Type: "string", Operators: stringOperators, Filterable: true, Sortable: false},
		{Name: "products_in_production", Label: "Products in Production", Type: "array", Operators: arrayOperators, Filterable: true, Sortable: false},
		{Name: "csa_owner", Label: "CSA Owner", Type: "multiselect", Operators: multiselectOperators, Filterable: true, Sortable: true, IsSpecial: true},
		{Name: "csm_owner", Label: "CSM Owner", Type: "multiselect", Operators: multiselectOperators, Filterable: true, Sortable: true, IsSpecial: true},
		{Name: "csm_owner_external_id", Label: "CSM Owner External ID", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "owner_email", Label: "Owner Email", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "owner_name", Label: "Owner Name", Type: "multiselect", Operators: multiselectOperators, Filterable: true, Sortable: true, IsSpecial: true},
		{Name: "features_utilized", Label: "Features Utilized", Type: "array", Operators: arrayOperators, Filterable: true, Sortable: false},
		{Name: "success_plan_url", Label: "Success Plan URL", Type: "string", Operators: stringOperators, Filterable: true, Sortable: false},
		{Name: "logo_usage", Label: "Logo Usage", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "reference_assets_status", Label: "Reference Assets Status", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "asset_notes", Label: "Asset Notes", Type: "string", Operators: stringOperators, Filterable: true, Sortable: false},
		{Name: "spiff_pt1_status_date", Label: "Spiff Pt1 Status Date", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "spiff_pt2_status_date", Label: "Spiff Pt2 Status Date", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "last_reference_status_change", Label: "Last Reference Status Change", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "production_status_notes", Label: "Production Status Notes", Type: "string", Operators: stringOperators, Filterable: true, Sortable: false},
		{Name: "production_status", Label: "Production Status", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "lifecycle_phase", Label: "Lifecycle Phase", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "territory_name", Label: "Territory Name", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "owner_business_area", Label: "Owner Business Area", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "account_rating", Label: "Account Rating", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "legal_notes", Label: "Legal Notes", Type: "string", Operators: stringOperators, Filterable: true, Sortable: false},
		{Name: "legal_notes_last_updated", Label: "Legal Notes Last Updated", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "csm_renewal_notes", Label: "CSM Renewal Notes", Type: "string", Operators: stringOperators, Filterable: true, Sortable: false},
		{Name: "company_domains", Label: "Company Domains", Type: "string", Operators: stringOperators, Filterable: true, Sortable: false},
		{Name: "territory_region", Label: "Territory Region", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "geo_area_puddle", Label: "Geo Area Puddle", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "created_at", Label: "Created At", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "updated_at", Label: "Updated At", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "arr", Label: "ARR", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "csm_health_score", Label: "CSM Health Score", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "health_status", Label: "Health Status", Type: "select", Operators: selectOperators, Filterable: true, Sortable: true, Options: []string{"at_risk", "needs_attention", "healthy"}},
		{Name: "next_renewal_date", Label: "Next Renewal Date", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "products", Label: "Products", Type: "multiselect", Operators: multiselectOperators, Filterable: true, Sortable: true, IsSpecial: true},
		{Name: "custom_fields", Label: "Custom Fields", Type: "string", Operators: stringOperators, Filterable: false, Sortable: false},
	},
	"end_users": {
		{Name: "id", Label: "ID", Type: "uuid", Operators: uuidOperators, Filterable: true, Sortable: true},
		{Name: "source_id", Label: "Salesforce ID", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "company_id", Label: "Company ID", Type: "uuid", Operators: uuidOperators, Filterable: true, Sortable: true},
		{Name: "company_name", Label: "Company Name", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "first_name", Label: "First Name", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "last_name", Label: "Last Name", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "email", Label: "Email", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "phone", Label: "Phone", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "title", Label: "Title", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "mailing_country", Label: "Mailing Country", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "disposition", Label: "Disposition", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "gloo_edge_support_contact", Label: "Gloo Gateway Support Contact", Type: "boolean", Operators: boolOperators, Filterable: true, Sortable: true},
		{Name: "gloo_mesh_support_contact", Label: "Gloo Mesh Support Contact", Type: "boolean", Operators: boolOperators, Filterable: true, Sortable: true},
		{Name: "fips_support_contact", Label: "FIPS Support Contact", Type: "boolean", Operators: boolOperators, Filterable: true, Sortable: true},
		{Name: "created_at", Label: "Created At", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "updated_at", Label: "Updated At", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "custom_fields", Label: "Custom Fields", Type: "string", Operators: stringOperators, Filterable: false, Sortable: false},
	},
	"opportunities": {
		{Name: "id", Label: "ID", Type: "uuid", Operators: uuidOperators, Filterable: false, Sortable: true},
		{Name: "source_id", Label: "Salesforce ID", Type: "string", Operators: stringOperators, Filterable: false, Sortable: true},
		{Name: "company_id", Label: "Company ID", Type: "uuid", Operators: uuidOperators, Filterable: false, Sortable: true},
		{Name: "company_name", Label: "Company Name", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "name", Label: "Name", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "stage_name", Label: "Stage", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "arr", Label: "ARR", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "term_start_date", Label: "Term Start Date", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "term_end_date", Label: "Term End Date", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "close_date", Label: "Close Date", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "term_months", Label: "Term Months", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "owner_source_id", Label: "Owner ID", Type: "string", Operators: stringOperators, Filterable: false, Sortable: true},
		{Name: "incremental_value", Label: "Incremental Value", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "created_at", Label: "Created At", Type: "date", Operators: dateOperators, Filterable: false, Sortable: true},
		{Name: "updated_at", Label: "Updated At", Type: "date", Operators: dateOperators, Filterable: false, Sortable: true},
		{Name: "custom_fields", Label: "Custom Fields", Type: "string", Operators: stringOperators, Filterable: false, Sortable: false},
	},
	"assets": {
		{Name: "id", Label: "ID", Type: "uuid", Operators: uuidOperators, Filterable: true, Sortable: true},
		{Name: "company_name", Label: "Company Name", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "source_id", Label: "Salesforce ID", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "company_id", Label: "Company ID", Type: "uuid", Operators: uuidOperators, Filterable: true, Sortable: true},
		{Name: "family_name", Label: "Family Name", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "contracted_date", Label: "Contracted Date", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "production_status", Label: "Production Status", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "production_mvp_date", Label: "Production MVP Date", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "production_full_scale_date", Label: "Production Full Scale Date", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "not_for_production", Label: "Not For Production", Type: "boolean", Operators: boolOperators, Filterable: true, Sortable: true},
		{Name: "non_production_days", Label: "Non Production Days", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "api_call_utilization", Label: "API Call Utilization", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "api_calls_entitled_millions", Label: "API Calls Entitled (M)", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "api_calls_utilized_millions", Label: "API Calls Utilized (M)", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "cluster_utilization", Label: "Cluster Utilization", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "clusters_entitled", Label: "Clusters Entitled", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "clusters_utilized", Label: "Clusters Utilized", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "core_utilization", Label: "Core Utilization", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "cores_entitled", Label: "Cores Entitled", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "cores_utilized", Label: "Cores Utilized", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "license_utilization", Label: "License Utilization", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "licenses_entitled", Label: "Licenses Entitled", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "licenses_utilized", Label: "Licenses Utilized", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "overall_utilization", Label: "Overall Utilization", Type: "number", Operators: numberOperators, Filterable: true, Sortable: true},
		{Name: "created_at", Label: "Created At", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "updated_at", Label: "Updated At", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "custom_fields", Label: "Custom Fields", Type: "string", Operators: stringOperators, Filterable: false, Sortable: false},
	},
	"tasks": {
		{Name: "id", Label: "ID", Type: "uuid", Operators: uuidOperators, Filterable: true, Sortable: true},
		{Name: "source_id", Label: "Salesforce ID", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "company_id", Label: "Company ID", Type: "uuid", Operators: uuidOperators, Filterable: true, Sortable: true},
		{Name: "company_name", Label: "Company Name", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "asana_created_date", Label: "Asana Created Date", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "description", Label: "Description", Type: "string", Operators: stringOperators, Filterable: true, Sortable: false},
		{Name: "owner_source_id", Label: "Owner Name", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "action", Label: "Name", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "status", Label: "Status", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "type", Label: "Type", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "archived", Label: "Archived", Type: "boolean", Operators: boolOperators, Filterable: true, Sortable: true},
		{Name: "due_date", Label: "Due Date", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "task_or_event", Label: "Task or Event", Type: "string", Operators: stringOperators, Filterable: true, Sortable: true},
		{Name: "date_done", Label: "Date Done", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "created_at", Label: "Created At", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "updated_at", Label: "Updated At", Type: "date", Operators: dateOperators, Filterable: true, Sortable: true},
		{Name: "custom_fields", Label: "Custom Fields", Type: "string", Operators: stringOperators, Filterable: false, Sortable: false},
	},
}

// Entity type to table name mapping
var entityTableMap = map[string]string{
	"companies":     "companies",
	"end_users":     "end_users",
	"opportunities": "opportunities",
	"assets":        "assets",
	"tasks":         "tasks",
}

// ValidEntityType checks if the entity type is valid
func ValidEntityType(entityType string) bool {
	_, ok := entityTableMap[entityType]
	return ok
}

// GetTableName returns the table name for an entity type
func GetTableName(entityType string) string {
	return entityTableMap[entityType]
}

// GetEntityMetadata returns metadata for an entity type, sorted alphabetically by label
func GetEntityMetadata(entityType string) []FieldMetadata {
	original := entityMetadata[entityType]
	if original == nil {
		return nil
	}

	// Create a copy to avoid modifying the original slice
	sorted := make([]FieldMetadata, len(original))
	copy(sorted, original)

	// Sort alphabetically by label (case-insensitive)
	sort.Slice(sorted, func(i, j int) bool {
		return strings.ToLower(sorted[i].Label) < strings.ToLower(sorted[j].Label)
	})

	return sorted
}

// handleEntityMetadata returns field metadata for an entity type
//
//	@Summary		Get entity metadata
//	@Description	Returns field metadata for an entity type including field names, labels, types, available operators, and filter/sort capabilities
//	@Tags			entities
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			type	path		string				true	"Entity type (companies, end_users, opportunities, assets, tasks)"
//	@Success		200		{array}		FieldMetadata
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid entity type"
//	@Failure		401		{object}	docs.ErrorResponse	"Unauthorized"
//	@Failure		404		{object}	docs.ErrorResponse	"No metadata found for entity type"
//	@Router			/entities/{type}/metadata [get]
func (s *Server) handleEntityMetadata(w http.ResponseWriter, r *http.Request) {
	entityType := r.PathValue("type")

	if !ValidEntityType(entityType) {
		s.errorResponse(w, http.StatusBadRequest, "invalid entity type")
		return
	}

	metadata := GetEntityMetadata(entityType)
	if metadata == nil {
		s.errorResponse(w, http.StatusNotFound, "no metadata found for entity type")
		return
	}

	s.jsonResponse(w, http.StatusOK, metadata)
}
