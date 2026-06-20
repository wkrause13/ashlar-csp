package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/salesforce"
)

type assetSyncer struct {
	engine *Engine
}

func (s *assetSyncer) getSOQL(ctx context.Context, cursor time.Time) (string, error) {
	// Get effective mappings from cache
	mappings, err := s.engine.cache.LoadForObject(ctx, "Asset", s.engine.tenantID)
	if err != nil {
		return "", fmt.Errorf("getting effective mappings: %w", err)
	}

	// Build field list from database mappings
	fieldSet := make(map[string]bool)
	// Always include these required fields
	fieldSet["Id"] = true
	fieldSet["LastModifiedDate"] = true
	fieldSet["IsDeleted"] = true // Include deletion status for soft delete handling
	fieldSet["Account__c"] = true

	for _, f := range mappings {
		if f.Direction == "receive" || f.Direction == "bidirectional" {
			fieldSet[f.SfFieldName] = true
		}
	}

	fields := make([]string, 0, len(fieldSet))
	for f := range fieldSet {
		fields = append(fields, f)
	}

	return fmt.Sprintf(
		"SELECT %s FROM solocs_Family_Asset__c WHERE LastModifiedDate > %s ORDER BY LastModifiedDate ASC",
		strings.Join(fields, ", "),
		cursor.Format("2006-01-02T15:04:05Z"),
	), nil
}

// upsertRecordTx is the transaction-aware version of upsertRecord
func (s *assetSyncer) upsertRecordTx(ctx context.Context, qtx SyncTx, record map[string]interface{}) error {
	sfID := salesforce.GetID(record)
	if sfID == "" {
		return fmt.Errorf("record missing Id")
	}

	// Map Account__c to AccountId logic
	accountID := salesforce.ParseStringValue(record, "Account__c")
	companyID, _ := s.engine.resolveCompanyID(ctx, accountID)

	// Load mappings for partitioning
	mappings, err := s.engine.cache.LoadForObject(ctx, "Asset", s.engine.tenantID)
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

	params := db.UpsertAssetParams{
		Source:                   "salesforce",
		SourceID:                 sfID,
		SfLastModified:           toTimestamptz(salesforce.GetLastModifiedDate(record)),
		Raw:                      recordToJSON(record),
		SfIsDeleted:              toBool(salesforce.ParseBool(record, "IsDeleted")),
		CompanyID:                companyID,
		CompanySourceID:          toText(salesforce.ParseString(record, "Account__c")),
		FamilyName:               toText(salesforce.ParseString(record, "Family_Name__c")),
		ContractedDate:           toDate(salesforce.ParseDate(record, "Contracted_Date__c")),
		ProductionStatus:         toText(salesforce.ParseString(record, "Production_Status__c")),
		ProductionMvpDate:        toDate(salesforce.ParseDate(record, "Production_MVP_or_Single_LOB_Date__c")),
		ProductionFullScaleDate:  toDate(salesforce.ParseDate(record, "Production_Full_Scale_Date__c")),
		NotForProduction:         toBool(salesforce.ParseBool(record, "Not_for_Production__c")),
		NonProductionDays:        toNumeric(salesforce.ParseFloat(record, "Non_Production_Days__c")),
		ApiCallUtilization:       toNumeric(salesforce.ParseFloat(record, "API_Call_Utilization__c")),
		ApiCallsEntitledMillions: toNumeric(salesforce.ParseFloat(record, "API_Calls_Entitled_Millions__c")),
		ApiCallsUtilizedMillions: toNumeric(salesforce.ParseFloat(record, "API_Calls_Utilized__c")),
		ClusterUtilization:       toNumeric(salesforce.ParseFloat(record, "Cluster_Utilization__c")),
		ClustersEntitled:         toNumeric(salesforce.ParseFloat(record, "Clusters_Entitled__c")),
		ClustersUtilized:         toNumeric(salesforce.ParseFloat(record, "Clusters_Utilized__c")),
		SmallClusterUtilization:  toNumeric(salesforce.ParseFloat(record, "Small_Cluster_Utilization__c")),
		SmallClustersEntitled:    toNumeric(salesforce.ParseFloat(record, "Small_Clusters_Entitled__c")),
		SmallClustersUtilized:    toNumeric(salesforce.ParseFloat(record, "Small_Clusters_Utilized__c")),
		CoreUtilization:          toNumeric(salesforce.ParseFloat(record, "Core_Utilization__c")),
		CoresEntitled:            toNumeric(salesforce.ParseFloat(record, "Cores_Entitled__c")),
		CoresUtilized:            toNumeric(salesforce.ParseFloat(record, "Cores_Utilized__c")),
		HoursEntitled:            toNumeric(salesforce.ParseFloat(record, "Hours_Entitled__c")),
		HoursUtilization:         toNumeric(salesforce.ParseFloat(record, "Hours_Utilization__c")),
		HoursUtilized:            toNumeric(salesforce.ParseFloat(record, "Hours_Utilized__c")),
		LicenseUtilization:       toNumeric(salesforce.ParseFloat(record, "License_Utilization__c")),
		LicensesEntitled:         toNumeric(salesforce.ParseFloat(record, "Licenses_Entitled__c")),
		LicensesUtilized:         toNumeric(salesforce.ParseFloat(record, "Licenses_Utilized__c")),
		OverallUtilization:       toNumeric(salesforce.ParseFloat(record, "Overall_Utilization__c")),
		CustomFields:             customFieldsJSON,
	}

	_, err = qtx.UpsertAsset(ctx, params)
	return err
}
