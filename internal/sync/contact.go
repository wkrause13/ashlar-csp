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

type contactSyncer struct {
	engine *Engine
}

func (s *contactSyncer) getSOQL(ctx context.Context, cursor time.Time) (string, error) {
	// Get effective mappings from cache
	mappings, err := s.engine.cache.LoadForObject(ctx, "Contact", s.engine.tenantID)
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
	// Required by archive-contact feature so we can detect SF-side archives
	// without depending on field_mappings being seeded for them.
	// Nurture_Status__c is the API name for the "Disposition" picklist.
	fieldSet["Lead_Status__c"] = true
	fieldSet["Nurture_Status__c"] = true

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
		"SELECT %s FROM Contact WHERE LastModifiedDate > %s AND Account.Type = 'Customer' ORDER BY LastModifiedDate ASC",
		strings.Join(fields, ", "),
		cursor.Format("2006-01-02T15:04:05Z"),
	), nil
}

// upsertRecordTx is the transaction-aware version of upsertRecord
func (s *contactSyncer) upsertRecordTx(ctx context.Context, qtx SyncTx, record map[string]interface{}) error {
	sfID := salesforce.GetID(record)
	if sfID == "" {
		return fmt.Errorf("record missing Id")
	}

	accountID := salesforce.ParseStringValue(record, "AccountId")
	companyID, _ := s.engine.resolveCompanyID(ctx, accountID)

	// Load mappings for partitioning
	mappings, err := s.engine.cache.LoadForObject(ctx, "Contact", s.engine.tenantID)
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

	params := db.UpsertEndUserParams{
		Source:                 "salesforce",
		SourceID:               sfID,
		SfLastModified:         toTimestamptz(salesforce.GetLastModifiedDate(record)),
		Raw:                    recordToJSON(record),
		SfIsDeleted:            toBool(salesforce.ParseBool(record, "IsDeleted")),
		CompanyID:              companyID,
		CompanySourceID:        toText(salesforce.ParseString(record, "AccountId")),
		FirstName:              toText(salesforce.ParseString(record, "FirstName")),
		LastName:               toText(salesforce.ParseString(record, "LastName")),
		Email:                  toText(salesforce.ParseString(record, "Email")),
		Phone:                  toText(salesforce.ParseString(record, "Phone")),
		Title:                  toText(salesforce.ParseString(record, "Title")),
		MailingCountry:         toText(salesforce.ParseString(record, "MailingCountry")),
		LeadStatus:             toText(salesforce.ParseString(record, "Lead_Status__c")),
		Disposition:            toText(salesforce.ParseString(record, "Nurture_Status__c")),
		GlooEdgeSupportContact: toBool(salesforce.ParseBool(record, "Support_Contact__c")),
		GlooMeshSupportContact: toBool(salesforce.ParseBool(record, "Gloo_Mesh_Support_Contact__c")),
		FipsSupportContact:     toBool(salesforce.ParseBool(record, "FIPS_Support_Contact__c")),
		CustomFields:           customFieldsJSON,
	}

	_, err = qtx.UpsertEndUser(ctx, params)
	return err
}
