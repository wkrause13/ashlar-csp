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

type opportunitySyncer struct {
	engine *Engine
}

func (s *opportunitySyncer) getSOQL(ctx context.Context, cursor time.Time) (string, error) {
	// Get effective mappings from cache
	mappings, err := s.engine.cache.LoadForObject(ctx, "Opportunity", s.engine.tenantID)
	if err != nil {
		return "", fmt.Errorf("getting effective mappings: %w", err)
	}

	// Build field list from database mappings
	fieldSet := make(map[string]bool)
	// Always include these required fields
	fieldSet["Id"] = true
	fieldSet["LastModifiedDate"] = true
	fieldSet["IsDeleted"] = true // Include deletion status for soft delete handling
	fieldSet["AccountId"] = true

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
		"SELECT %s FROM Opportunity WHERE LastModifiedDate > %s ORDER BY LastModifiedDate ASC",
		strings.Join(fields, ", "),
		cursor.Format("2006-01-02T15:04:05Z"),
	), nil
}

// upsertRecordTx is the transaction-aware version of upsertRecord
func (s *opportunitySyncer) upsertRecordTx(ctx context.Context, qtx SyncTx, record map[string]interface{}) error {
	sfID := salesforce.GetID(record)
	if sfID == "" {
		return fmt.Errorf("record missing Id")
	}

	accountID := salesforce.ParseStringValue(record, "AccountId")
	companyID, _ := s.engine.resolveCompanyID(ctx, accountID)

	// Use Average_ARR__c for ARR, fall back to Amount if not present
	arr := salesforce.ParseFloat(record, "Average_ARR__c")
	if arr == nil {
		arr = salesforce.ParseFloat(record, "Amount")
	}

	// Load mappings for partitioning
	mappings, err := s.engine.cache.LoadForObject(ctx, "Opportunity", s.engine.tenantID)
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

	params := db.UpsertOpportunityParams{
		Source:           "salesforce",
		SourceID:         sfID,
		SfLastModified:   toTimestamptz(salesforce.GetLastModifiedDate(record)),
		Raw:              recordToJSON(record),
		SfIsDeleted:      toBool(salesforce.ParseBool(record, "IsDeleted")),
		CompanyID:        companyID,
		CompanySourceID:  toText(salesforce.ParseString(record, "AccountId")),
		Name:             toText(salesforce.ParseString(record, "Name")),
		StageName:        toText(salesforce.ParseString(record, "StageName")),
		Arr:              toNumeric(arr),
		TermStartDate:    toDate(salesforce.ParseDate(record, "Term_Start_Date__c")),
		TermEndDate:      toDate(salesforce.ParseDate(record, "Term_End_Date__c")),
		CloseDate:        toDate(salesforce.ParseDate(record, "CloseDate")),
		TermMonths:       toNumeric(salesforce.ParseFloat(record, "Term_Months__c")),
		OwnerSourceID:    toText(salesforce.ParseString(record, "OwnerId")),
		IncrementalValue: toNumeric(salesforce.ParseFloat(record, "Incremental_Average_ARR__c")),
		CustomFields:     customFieldsJSON,
	}

	_, err = qtx.UpsertOpportunity(ctx, params)
	return err
}
