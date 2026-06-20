package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/salesforce"
)

// AccountFieldMapping maps Salesforce API field names to our database columns
// Update these API names after running `app salesforce describe Account`
// Note: Only includes fields that have data - use Admin UI to add custom mappings
var AccountFieldMapping = map[string]string{
	// Core fields
	"Id":               "source_id",
	"Name":             "name",
	"Website":          "website",
	"Description":      "description",
	"LastModifiedDate": "sf_last_modified",

	// ICP fields
	"ICP_FIRE_Label__c":       "icp_fire_label",
	"ICP_Intent_Label__c":     "icp_intent_label",
	"ICP_Recency__c":          "icp_recency",
	"ICP_Engagement_Label__c": "icp_engagement_label",
	"Propensity_Type__c":      "propensity_type",
	"solocs_churn__c":         "churn",

	// Technical fields
	"solocs_Business_Use_Case__c":       "business_use_cases",
	"solocs_Size_of_Cluster_Pool__c":    "cluster_pool_size_cores",
	"solocs_Cloud_Provider__c":          "cloud_providers",
	"solocs_Observability_Solutions__c": "observability_solutions",
	"solocs_Features_Utilized__c":       "features_utilized",

	// CS fields
	"solocs_Architecture_Notes_Profile_Link__c": "architecture_notes_profile_link",
	"solocs_CS_Comments__c":                     "cs_comments",
	"CS_Top_30__c":                              "cs_top_30",
	"solocs_Next_CS_Meeting_Date__c":            "next_cs_meeting_date",
	"solocs_Sync_Cadence__c":                    "sync_cadence",
	"CSE_Owner__c":                              "cse_owner",
	// Note: Region__c doesn't exist in Salesforce - use Territory_Region__c or GeoArea_Region__c instead
	"BillingState":                 "billing_state",
	"Implementation_Owner_Role__c": "implementation_owner_role",

	// Communication
	"Corp_Slack_Channels__c":   "corp_slack_channels",
	"Public_Slack_Channels__c": "public_slack_channels",

	// Product
	"solocs_Products_In_Production__c": "products_in_production",
	"CSA_Owner__c":                     "csa_owner",
	"CSM_Owner__c":                     "csm_owner",
	"CSM_Owner_External_ID__c":         "csm_owner_external_id",
	"Owner_Email__c":                   "owner_email",
	"Success_Plan_URL__c":              "success_plan_url",

	// Reference & Asset
	"Logo_Usage__c":                   "logo_usage",
	"Reference_Assets_Status__c":      "reference_assets_status",
	"Asset_Notes__c":                  "asset_notes",
	"Last_Reference_Status_Change__c": "last_reference_status_change",

	// Status
	"Production_Status_Notes__c": "production_status_notes",
	"Production_Status__c":       "production_status",
	// Note: Lifecycle_Phase__c does not exist in Salesforce - field is local-only or has different SF name

	// Territory
	"Territory_Name__c":      "territory_name",
	"Owner_Business_Area__c": "owner_business_area",
	"Rating":                 "account_rating",

	// Legal
	"Legal_Notes__c":              "legal_notes",
	"Legal_Notes_Last_Updated__c": "legal_notes_last_updated",

	// Other
	"Company_Domains__c":  "company_domains",
	"Territory_Region__c": "territory_region",
	"Geo_Area_Puddle__c":  "geo_area_puddle",

	// Support
	"Enhanced_support_Present__c": "enhanced_support_present",
}

// GetAccountFields returns the list of Salesforce API fields to query
func GetAccountFields() []string {
	fields := make([]string, 0, len(AccountFieldMapping))
	for sfField := range AccountFieldMapping {
		fields = append(fields, sfField)
	}
	return fields
}

type accountSyncer struct {
	engine *Engine
}

func (s *accountSyncer) getSOQL(ctx context.Context, cursor time.Time) (string, error) {
	// Get effective mappings from cache
	mappings, err := s.engine.cache.LoadForObject(ctx, "Account", s.engine.tenantID)
	if err != nil {
		return "", fmt.Errorf("getting effective mappings: %w", err)
	}

	// Build field list from database mappings
	fieldSet := make(map[string]bool)
	// Always include these required fields
	fieldSet["Id"] = true
	fieldSet["Name"] = true
	fieldSet["LastModifiedDate"] = true
	fieldSet["Type"] = true
	fieldSet["IsDeleted"] = true // Include deletion status for soft delete handling
	// Required for domain-based matching (e.g., Gong call -> company linkage).
	fieldSet["Company_Domains__c"] = true
	// Include Owner relationship fields for owner_name and owner_user_id lookup
	fieldSet["Owner.Name"] = true
	fieldSet["Owner.Email"] = true
	fieldSet["OwnerId"] = true

	for _, f := range mappings {
		if f.Direction == "receive" || f.Direction == "bidirectional" {
			fieldSet[f.SfFieldName] = true
		}
	}

	fields := make([]string, 0, len(fieldSet))
	for f := range fieldSet {
		fields = append(fields, f)
	}

	// Pull all accounts (not just customers) so Account360 territory can resolve
	// both prospect and customer accounts to Customer360 companies by source_id.
	// queryAll behavior for deleted records is handled at the API client level.
	soql := fmt.Sprintf(
		"SELECT %s FROM Account WHERE LastModifiedDate > %s ORDER BY LastModifiedDate ASC",
		strings.Join(fields, ", "),
		cursor.Format("2006-01-02T15:04:05Z"),
	)
	return soql, nil
}

// parseOwnerField extracts a field from the Owner relationship object
func parseOwnerField(record map[string]interface{}, field string) *string {
	owner, ok := record["Owner"].(map[string]interface{})
	if !ok {
		return nil
	}
	val, ok := owner[field].(string)
	if !ok || val == "" {
		return nil
	}
	return &val
}

// upsertRecordTx is the transaction-aware version of upsertRecord
func (s *accountSyncer) upsertRecordTx(ctx context.Context, qtx SyncTx, record map[string]interface{}) error {
	sfID := salesforce.GetID(record)
	if sfID == "" {
		return fmt.Errorf("record missing Id")
	}

	// Extract owner info from relationship
	ownerName := parseOwnerField(record, "Name")
	ownerEmail := parseOwnerField(record, "Email")

	// Look up owner user by email to get user ID
	var ownerUserID pgtype.UUID
	if ownerEmail != nil && *ownerEmail != "" {
		user, err := qtx.GetUserByEmail(ctx, *ownerEmail)
		if err == nil {
			ownerUserID = user.ID
		}
		// If user not found, that's okay - they may not be synced yet
	}

	// Load mappings for partitioning

	mappings, err := s.engine.cache.LoadForObject(ctx, "Account", s.engine.tenantID)

	if err != nil {

		return fmt.Errorf("failed to load mappings: %w", err)

	}

	// Partition and normalize custom fields

	customFields, err := s.engine.mappings.PartitionFields(record, mappings)

	if err != nil {

		return fmt.Errorf("failed to partition fields: %w", err)

	}

	customFieldsJSON, err := json.Marshal(customFields)
	if err != nil {
		return fmt.Errorf("failed to marshal custom fields: %w", err)
	}

	params := db.UpsertCompanyParams{
		Source:         "salesforce",
		SourceID:       sfID,
		SfLastModified: toTimestamptz(salesforce.GetLastModifiedDate(record)),
		Raw:            recordToJSON(record),
		SfIsDeleted:    toBool(salesforce.ParseBool(record, "IsDeleted")),
		Name:           toText(salesforce.ParseString(record, "Name")),
		Website:        toText(salesforce.ParseString(record, "Website")),
		Description:    toText(salesforce.ParseString(record, "Description")),
		// ICP fields
		IcpFireLabel:       toText(salesforce.ParseString(record, "ICP_FIRE_Label__c")),
		IcpIntentLabel:     toText(salesforce.ParseString(record, "ICP_Intent_Label__c")),
		IcpRecency:         toNumeric(salesforce.ParseFloat(record, "ICP_Recency__c")),
		IcpEngagementLabel: toText(salesforce.ParseString(record, "ICP_Engagement_Label__c")),
		PropensityType:     toText(salesforce.ParseString(record, "Propensity_Type__c")),
		Churn:              toBool(salesforce.ParseBool(record, "solocs_churn__c")),
		// Technical fields
		BusinessUseCases:       toText(salesforce.ParseString(record, "solocs_Business_Use_Case__c")),
		ClusterPoolSizeCores:   toText(salesforce.ParseString(record, "solocs_Size_of_Cluster_Pool__c")),
		CloudProviders:         toText(salesforce.ParseString(record, "solocs_Cloud_Provider__c")),
		ObservabilitySolutions: toText(salesforce.ParseString(record, "solocs_Observability_Solutions__c")),
		FeaturesUtilized:       toText(salesforce.ParseString(record, "solocs_Features_Utilized__c")),
		// CS fields
		ArchitectureNotesProfileLink: toText(salesforce.ParseString(record, "solocs_Architecture_Notes_Profile_Link__c")),
		CsComments:                   toText(salesforce.ParseString(record, "solocs_CS_Comments__c")),
		CsTop30:                      toBool(salesforce.ParseBool(record, "CS_Top_30__c")),
		NextCsMeetingDate:            toDate(salesforce.ParseDate(record, "solocs_Next_CS_Meeting_Date__c")),
		SyncCadence:                  toText(salesforce.ParseString(record, "solocs_Sync_Cadence__c")),
		CseOwner:                     toText(salesforce.ParseString(record, "CSE_Owner__c")),
		// Region: not synced - Region__c doesn't exist in Salesforce
		BillingState:            toText(salesforce.ParseString(record, "BillingState")),
		ImplementationOwnerRole: toText(salesforce.ParseString(record, "Implementation_Owner_Role__c")),
		// Communication
		CorpSlackChannels:   toText(salesforce.ParseString(record, "Corp_Slack_Channels__c")),
		PublicSlackChannels: toText(salesforce.ParseString(record, "Public_Slack_Channels__c")),
		// Product
		ProductsInProduction: toText(salesforce.ParseString(record, "solocs_Products_In_Production__c")),
		CsaOwner:             toText(salesforce.ParseString(record, "CSA_Owner__c")),
		CsmOwner:             toText(salesforce.ParseString(record, "CSM_Owner__c")),
		CsmOwnerExternalID:   toText(salesforce.ParseString(record, "CSM_Owner_External_ID__c")),
		OwnerEmail:           toText(salesforce.ParseString(record, "Owner_Email__c")),
		SuccessPlanUrl:       toText(salesforce.ParseString(record, "Success_Plan_URL__c")),
		// Reference & Asset
		LogoUsage:                 toText(salesforce.ParseString(record, "Logo_Usage__c")),
		ReferenceAssetsStatus:     toText(salesforce.ParseString(record, "Reference_Assets_Status__c")),
		AssetNotes:                toText(salesforce.ParseString(record, "Asset_Notes__c")),
		LastReferenceStatusChange: toDate(salesforce.ParseDate(record, "Last_Reference_Status_Change__c")),
		// Status
		ProductionStatusNotes: toText(salesforce.ParseString(record, "Production_Status_Notes__c")),
		ProductionStatus:      toText(salesforce.ParseString(record, "Production_Status__c")),
		// Note: LifecyclePhase is local-only - Lifecycle_Phase__c doesn't exist in Salesforce
		// Territory
		TerritoryName:     toText(salesforce.ParseString(record, "Territory_Name__c")),
		OwnerBusinessArea: toNumeric(salesforce.ParseFloat(record, "Owner_Business_Area__c")),
		AccountRating:     toText(salesforce.ParseString(record, "Rating")),
		// Legal
		LegalNotes:            toText(salesforce.ParseString(record, "Legal_Notes__c")),
		LegalNotesLastUpdated: toDate(salesforce.ParseDate(record, "Legal_Notes_Last_Updated__c")),
		// Other
		CompanyDomains:  toText(salesforce.ParseString(record, "Company_Domains__c")),
		TerritoryRegion: toText(salesforce.ParseString(record, "Territory_Region__c")),
		GeoAreaPuddle:   toText(salesforce.ParseString(record, "Geo_Area_Puddle__c")),
		OwnerName:       toText(ownerName),
		OwnerUserID:     ownerUserID,
		CustomFields:    customFieldsJSON,
	}

	_, err = qtx.UpsertCompany(ctx, params)
	return err
}

// resolveCompanyID looks up a company ID by source_id
func (e *Engine) resolveCompanyID(ctx context.Context, sourceID string) (pgtype.UUID, error) {
	if sourceID == "" {
		return pgtype.UUID{Valid: false}, nil
	}

	company, err := e.store.GetCompanyBySourceID(ctx, db.GetCompanyBySourceIDParams{
		Source:   "salesforce",
		SourceID: sourceID,
	})
	if err != nil {
		return pgtype.UUID{Valid: false}, nil // Company not yet synced
	}

	return company.ID, nil
}
