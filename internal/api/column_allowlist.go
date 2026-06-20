package api

import "fmt"

// entityColumnAllowlists defines valid columns per entity type for SELECT queries.
// This prevents SQL injection via column name manipulation in dynamic SELECT queries.
var entityColumnAllowlists = map[string]map[string]bool{
	"companies": {
		"id": true, "source_id": true, "name": true, "website": true,
		"description": true, "production_status": true, "lifecycle_phase": true,
		"region": true, "territory_name": true, "owner_name": true,
		"csm_owner": true, "created_at": true, "updated_at": true,
		"icp_fire_label": true, "icp_intent_label": true, "icp_engagement_label": true,
		"icp_recency": true, "propensity_type": true, "churn": true, "business_use_cases": true,
		"cs_comments": true, "cs_top_30": true, "sync_cadence": true,
		"cse_owner": true, "billing_state": true, "products_in_production": true,
		"csa_owner": true, "csm_owner_external_id": true, "owner_email": true,
		"features_utilized": true, "success_plan_url": true, "logo_usage": true,
		"reference_assets_status": true, "asset_notes": true, "account_rating": true,
		"legal_notes": true, "csm_renewal_notes": true, "company_domains": true, "territory_region": true,
		"geo_area_puddle": true, "csm_health_score": true, "custom_fields": true,
		"sf_last_modified": true, "local_last_modified": true, "sf_is_deleted": true,
		"api_services_count": true, "avg_throughput_rps": true, "peak_throughput_rps": true,
		"cluster_pool_size_cores": true, "cloud_providers": true, "observability_solutions": true,
		"prod_licenses_purchased": true, "prod_licenses_utilized": true,
		"architecture_notes_profile_link": true, "next_cs_meeting_date": true,
		"implementation_owner_role": true, "corp_slack_channels": true, "public_slack_channels": true,
		"spiff_pt1_status_date": true, "spiff_pt2_status_date": true,
		"last_reference_status_change": true, "production_status_notes": true,
		"owner_business_area": true, "legal_notes_last_updated": true,
		"arr": true, "next_renewal_date": true, "health_status": true,
		"ai_excluded": true, "ai_exclusion_restrictions": true,
	},
	"opportunities": {
		"id": true, "source_id": true, "name": true, "stage_name": true,
		"arr": true, "close_date": true, "term_start_date": true,
		"term_end_date": true, "term_months": true, "company_id": true,
		"company_source_id": true, "owner_source_id": true, "incremental_value": true,
		"created_at": true, "updated_at": true, "custom_fields": true,
		"sf_last_modified": true, "sf_is_deleted": true, "company_name": true,
	},
	"end_users": {
		"id": true, "source_id": true, "first_name": true, "last_name": true,
		"email": true, "phone": true, "title": true, "company_id": true,
		"company_source_id": true, "mailing_country": true, "disposition": true,
		"gloo_edge_support_contact": true, "gloo_mesh_support_contact": true,
		"fips_support_contact": true, "created_at": true, "updated_at": true,
		"custom_fields": true, "sf_last_modified": true, "sf_is_deleted": true,
		"company_name": true,
	},
	"assets": {
		"id": true, "source_id": true, "family_name": true,
		"production_status": true, "company_id": true, "company_source_id": true,
		"contracted_date": true, "production_mvp_date": true, "production_full_scale_date": true,
		"not_for_production": true, "non_production_days": true,
		"api_call_utilization": true, "api_calls_entitled_millions": true,
		"api_calls_utilized_millions": true, "cluster_utilization": true,
		"clusters_entitled": true, "clusters_utilized": true,
		"created_at": true, "updated_at": true, "custom_fields": true,
		"sf_last_modified": true, "sf_is_deleted": true, "company_name": true,
		"core_utilization": true, "cores_entitled": true, "cores_utilized": true,
		"license_utilization": true, "licenses_entitled": true, "licenses_utilized": true,
		"overall_utilization": true,
	},
	"tasks": {
		"id": true, "source_id": true, "action": true, "status": true,
		"due_date": true, "company_id": true, "company_source_id": true,
		"owner_source_id": true, "description": true, "date_done": true,
		"created_at": true, "updated_at": true, "company_name": true,
		"asana_created_date": true, "type": true, "archived": true,
		"task_or_event": true, "custom_fields": true,
	},
}

// IsAllowedEntityColumn checks if a column is valid for the given entity type.
// Returns false for unknown entity types, unknown columns, or columns containing
// SQL special characters (;, ', ", -).
func IsAllowedEntityColumn(entityType, column string) bool {
	if column == "" {
		return false
	}
	allowlist, ok := entityColumnAllowlists[entityType]
	if !ok {
		return false
	}
	// Reject any column containing special SQL characters
	for _, c := range column {
		if c == ';' || c == '\'' || c == '"' || c == '-' {
			return false
		}
	}
	return allowlist[column]
}

// companyUpdatableColumns is the allowlist of columns that can be updated via API.
// This prevents SQL injection via column name manipulation in dynamic UPDATE queries.
var companyUpdatableColumns = map[string]bool{
	// Core fields
	"name":        true,
	"website":     true,
	"description": true,

	// ICP fields
	"icp_fire_label":       true,
	"icp_intent_label":     true,
	"icp_recency":          true,
	"icp_engagement_label": true,
	"propensity_type":      true,
	"churn":                true,

	// Business fields
	"business_use_cases":      true,
	"api_services_count":      true,
	"avg_throughput_rps":      true,
	"peak_throughput_rps":     true,
	"cluster_pool_size_cores": true,
	"cloud_providers":         true,
	"observability_solutions": true,
	"prod_licenses_purchased": true,
	"prod_licenses_utilized":  true,

	// CS fields
	"architecture_notes_profile_link": true,
	"cs_comments":                     true,
	"cs_top_30":                       true,
	"next_cs_meeting_date":            true,
	"sync_cadence":                    true,
	"cse_owner":                       true,
	"region":                          true,
	"billing_state":                   true,
	"implementation_owner_role":       true,

	// Communication
	"corp_slack_channels":   true,
	"public_slack_channels": true,

	// Product
	"products_in_production": true,
	"csa_owner":              true,
	"csm_owner":              true,
	"csm_owner_external_id":  true,
	"owner_email":            true,
	"features_utilized":      true,
	"success_plan_url":       true,

	// Reference
	"logo_usage":                   true,
	"reference_assets_status":      true,
	"asset_notes":                  true,
	"spiff_pt1_status_date":        true,
	"spiff_pt2_status_date":        true,
	"last_reference_status_change": true,

	// Status
	"production_status_notes": true,
	"production_status":       true,
	"lifecycle_phase":         true,

	// Territory
	"territory_name":      true,
	"owner_business_area": true,
	"account_rating":      true,

	// Legal
	"legal_notes":              true,
	"legal_notes_last_updated": true,

	// CSM
	"csm_renewal_notes":             true,
	"csm_churn_expected":            true,
	"csm_expansion_expected":        true,
	"csm_commercial_responsibility": true,

	// Other
	"company_domains":     true,
	"territory_region":    true,
	"geo_area_puddle":     true,
	"owner_name":          true,
	"csm_health_score":    true,
	"custom_fields":       true,
	"local_last_modified": true,

	// AI exclusion (admin-only)
	"ai_excluded":               true,
	"ai_exclusion_restrictions": true,
}

// IsAllowedCompanyColumn checks if a column name is in the update allowlist
func IsAllowedCompanyColumn(column string) bool {
	return companyUpdatableColumns[column]
}

// ValidateUpdateColumns validates that all columns in the map are in the allowlist.
// Returns an error if any column is not allowed.
func ValidateUpdateColumns(updates map[string]interface{}) error {
	for col := range updates {
		if !IsAllowedCompanyColumn(col) {
			return fmt.Errorf("column %q is not updatable", col)
		}
	}
	return nil
}
