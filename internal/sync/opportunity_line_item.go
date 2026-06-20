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

type opportunityLineItemSyncer struct {
	engine *Engine
}

// All OpportunityLineItem fields to sync
func (s *opportunityLineItemSyncer) getSOQL(ctx context.Context, cursor time.Time) (string, error) {
	// Get effective mappings from cache
	mappings, err := s.engine.cache.LoadForObject(ctx, "OpportunityLineItem", s.engine.tenantID)
	if err != nil {
		return "", fmt.Errorf("getting effective mappings: %w", err)
	}

	// Build field list from database mappings
	fieldSet := make(map[string]bool)
	// Always include these required fields. Do not depend on admin mappings for
	// core columns we upsert directly.
	requiredFields := []string{
		"Id",
		"LastModifiedDate",
		"IsDeleted",
		"OpportunityId",
		"Product2Id",
		"ProductCode",
		"Name",
		"Quantity",
		"UnitPrice",
		"TotalPrice",
		"ListPrice",
		"Description",
		"ServiceDate",
		"SortOrder",
		"PricebookEntryId",
		"CreatedDate",
		"CreatedById",
		"LastModifiedById",
		"Sales_Type__c",
		"Book_Price_Backend__c",
		"Book_Price__c",
		"Contract_Year__c",
		"Offered_Discount__c",
		"Discounted_Price_Backend__c",
		"ARR_Amount__c",
		"End_Date__c",
		"Churn_Date__c",
		"Use_Start_Date__c",
		"Use_End_Date__c",
		"Finance_ARR_Overwrite__c",
		"ARR_Used__c",
		"Start_Date_Override__c",
		"isWon__c",
		"AccountId__c",
		"Opportunity_Close_Date__c",
		"Family_name__c",
		"ActiveARR__c",
		"arr2_Preexisting_ARR__c",
		"License_Add_on__c",
		"Special_Product__c",
		"License_Type__c",
		"License_is_Enterprise__c",
		"Non_Prod__c",
		"Flagged_Non_Recurrent__c",
		"Undiscounted_Price__c",
		"Environment__c",
		"Is_Services__c",
		"Prexisting_Quantity__c",
		"Line_Approval_Level_Required__c",
		"Preexisting_Buffer__c",
		"Product2.LastModifiedDate",
		"Opportunity.LastModifiedDate",
	}
	for _, f := range requiredFields {
		fieldSet[f] = true
	}

	for _, f := range mappings {
		if f.Direction == "receive" || f.Direction == "bidirectional" {
			fieldSet[f.SfFieldName] = true
		}
	}

	fields := make([]string, 0, len(fieldSet))
	for f := range fieldSet {
		fields = append(fields, f)
	}

	cursorLiteral := cursor.Format("2006-01-02T15:04:05Z")
	return fmt.Sprintf(
		"SELECT %s FROM OpportunityLineItem WHERE (LastModifiedDate > %s OR Product2.LastModifiedDate > %s OR Opportunity.LastModifiedDate > %s) ORDER BY LastModifiedDate ASC",
		strings.Join(fields, ", "),
		cursorLiteral,
		cursorLiteral,
		cursorLiteral,
	), nil
}

// upsertRecordTx is the transaction-aware version of upsertRecord
func (s *opportunityLineItemSyncer) upsertRecordTx(ctx context.Context, qtx SyncTx, record map[string]interface{}) error {
	promoteOpportunityLineItemLastModified(record)

	sfID := salesforce.GetID(record)
	if sfID == "" {
		return fmt.Errorf("record missing Id")
	}

	opportunitySourceID := salesforce.ParseStringValue(record, "OpportunityId")
	opportunityID, _ := s.engine.resolveOpportunityID(ctx, opportunitySourceID)

	// Handle IsDeleted - default to false if nil
	isDeleted := false
	if del := salesforce.ParseBool(record, "IsDeleted"); del != nil {
		isDeleted = *del
	}

	// Load mappings for partitioning
	mappings, err := s.engine.cache.LoadForObject(ctx, "OpportunityLineItem", s.engine.tenantID)
	if err != nil {
		return fmt.Errorf("failed to load mappings: %w", err)
	}

	// Partition and normalize custom fields
	customFields, err := s.engine.mappings.PartitionFields(record, mappings)
	if err != nil {
		return fmt.Errorf("failed to partition fields: %w", err)
	}
	customFieldsJSON, _ := json.Marshal(customFields)

	params := db.UpsertOpportunityLineItemParams{
		Source:              "salesforce",
		SourceID:            sfID,
		SfLastModified:      toTimestamptz(salesforce.GetLastModifiedDate(record)),
		SfIsDeleted:         isDeleted,
		Raw:                 recordToJSON(record),
		OpportunityID:       opportunityID,
		OpportunitySourceID: toText(salesforce.ParseString(record, "OpportunityId")),
		// Standard fields
		ProductSourceID:  toText(salesforce.ParseString(record, "Product2Id")),
		ProductCode:      toText(salesforce.ParseString(record, "ProductCode")),
		ProductName:      toText(salesforce.ParseString(record, "Name")),
		Quantity:         toNumeric(salesforce.ParseFloat(record, "Quantity")),
		UnitPrice:        toNumeric(salesforce.ParseFloat(record, "UnitPrice")),
		TotalPrice:       toNumeric(salesforce.ParseFloat(record, "TotalPrice")),
		ListPrice:        toNumeric(salesforce.ParseFloat(record, "ListPrice")),
		Description:      toText(salesforce.ParseString(record, "Description")),
		ServiceDate:      toDate(salesforce.ParseDate(record, "ServiceDate")),
		SortOrder:        toInt32(salesforce.ParseFloat(record, "SortOrder")),
		PricebookEntryID: toText(salesforce.ParseString(record, "PricebookEntryId")),
		CreatedDate:      toTimestamptz(salesforce.ParseTime(record, "CreatedDate")),
		CreatedByID:      toText(salesforce.ParseString(record, "CreatedById")),
		LastModifiedByID: toText(salesforce.ParseString(record, "LastModifiedById")),
		// Custom fields
		SalesType:                 toText(salesforce.ParseString(record, "Sales_Type__c")),
		BookPriceBackend:          toNumeric(salesforce.ParseFloat(record, "Book_Price_Backend__c")),
		BookPriceArr:              toNumeric(salesforce.ParseFloat(record, "Book_Price__c")),
		ContractYear:              toNumeric(salesforce.ParseFloat(record, "Contract_Year__c")),
		OfferedDiscount:           toNumeric(salesforce.ParseFloat(record, "Offered_Discount__c")),
		OrderFormPrice:            toNumeric(salesforce.ParseFloat(record, "Discounted_Price_Backend__c")),
		ArrAmount:                 toNumeric(salesforce.ParseFloat(record, "ARR_Amount__c")),
		EndDate:                   toDate(salesforce.ParseDate(record, "End_Date__c")),
		ChurnDate:                 toDate(salesforce.ParseDate(record, "Churn_Date__c")),
		UseStartDate:              toDate(salesforce.ParseDate(record, "Use_Start_Date__c")),
		UseEndDate:                toDate(salesforce.ParseDate(record, "Use_End_Date__c")),
		FinanceArrOverride:        toNumeric(salesforce.ParseFloat(record, "Finance_ARR_Overwrite__c")),
		ArrUsed:                   toNumeric(salesforce.ParseFloat(record, "ARR_Used__c")),
		StartDateOverride:         toDate(salesforce.ParseDate(record, "Start_Date_Override__c")),
		IsWon:                     toBool(salesforce.ParseBool(record, "isWon__c")),
		AccountID:                 toText(salesforce.ParseString(record, "AccountId__c")),
		OpportunityCloseDate:      toDate(salesforce.ParseDate(record, "Opportunity_Close_Date__c")),
		FamilyName:                toText(salesforce.ParseString(record, "Family_name__c")),
		ActiveArr:                 toNumeric(salesforce.ParseFloat(record, "ActiveARR__c")),
		PreexistingArr:            toNumeric(salesforce.ParseFloat(record, "arr2_Preexisting_ARR__c")),
		LicenseAddOn:              toText(salesforce.ParseString(record, "License_Add_on__c")),
		SpecialProduct:            toBool(salesforce.ParseBool(record, "Special_Product__c")),
		LicenseType:               toText(salesforce.ParseString(record, "License_Type__c")),
		LicenseIsEnterprise:       toBool(salesforce.ParseBool(record, "License_is_Enterprise__c")),
		NonProd:                   toBool(salesforce.ParseBool(record, "Non_Prod__c")),
		FlaggedNonRecurrent:       toBool(salesforce.ParseBool(record, "Flagged_Non_Recurrent__c")),
		UndiscountedPrice:         toNumeric(salesforce.ParseFloat(record, "Undiscounted_Price__c")),
		Environment:               toText(salesforce.ParseString(record, "Environment__c")),
		IsServices:                toBool(salesforce.ParseBool(record, "Is_Services__c")),
		PreexistingQuantity:       toNumeric(salesforce.ParseFloat(record, "Prexisting_Quantity__c")),
		LineApprovalLevelRequired: toNumeric(salesforce.ParseFloat(record, "Line_Approval_Level_Required__c")),
		PreexistingBuffer:         toNumeric(salesforce.ParseFloat(record, "Preexisting_Buffer__c")),
		CustomFields:              customFieldsJSON,
	}

	_, err = qtx.UpsertOpportunityLineItem(ctx, params)
	return err
}

func promoteOpportunityLineItemLastModified(record map[string]interface{}) {
	maxLastModified := salesforce.GetLastModifiedDate(record)

	updateMax := func(candidate *time.Time) {
		if candidate == nil {
			return
		}
		if maxLastModified == nil || candidate.After(*maxLastModified) {
			maxLastModified = candidate
		}
	}

	updateMax(getNestedLastModifiedDate(record, "Product2"))
	updateMax(getNestedLastModifiedDate(record, "Opportunity"))

	if maxLastModified == nil {
		return
	}
	// Keep a Salesforce-compatible timestamp format for shared parser logic.
	record["LastModifiedDate"] = maxLastModified.Format("2006-01-02T15:04:05.000-0700")
}

func getNestedLastModifiedDate(record map[string]interface{}, key string) *time.Time {
	nestedRaw, ok := record[key]
	if !ok || nestedRaw == nil {
		return nil
	}

	nested, ok := nestedRaw.(map[string]interface{})
	if !ok {
		return nil
	}

	return salesforce.ParseTime(nested, "LastModifiedDate")
}
