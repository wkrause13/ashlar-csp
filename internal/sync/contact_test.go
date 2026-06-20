package sync

import (
	"context"
	"strings"
	"testing"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/salesforce"
)

func TestEngineSyncObject_Contact_MapsArchiveFields(t *testing.T) {
	ctx := context.Background()
	logger := syncTestLogger()

	store := &fakeStore{
		receiveFields: []db.FieldMapping{},
	}
	lock := &fakeLock{}
	sf := &fakeSalesforceClient{
		queryAllResp: &salesforce.QueryResponse{
			Done: true,
			Records: []map[string]interface{}{
				{
					"Id":               "003000000000001",
					"LastModifiedDate": "2024-07-10T10:00:00Z",
					"AccountId":        "001000000000001",
					"FirstName":        "Alice",
					"LastName":         "Archived",
					"Email":            "alice@example.com",
					// LeadSource must NOT land in lead_status — that was the old bug.
					"LeadSource":        "Web",
					"Lead_Status__c":    "Invalid",
					"Nurture_Status__c": "No longer at company",
				},
				{
					"Id":               "003000000000002",
					"LastModifiedDate": "2024-07-10T10:05:00Z",
					"AccountId":        "001000000000001",
					"FirstName":        "Bob",
					"LastName":         "Active",
					"Email":            "bob@example.com",
					"LeadSource":       "Phone Inquiry",
					// Lead_Status__c / Nurture_Status__c absent — both should be NULL locally.
				},
			},
		},
	}

	engine := NewEngineWithStore(sf, store, lock, logger, "test-tenant")

	if err := engine.SyncObject(ctx, "Contact"); err != nil {
		t.Fatalf("SyncObject() error = %v", err)
	}

	if store.lastTx == nil {
		t.Fatal("WithinTx did not capture tx")
	}
	if got := len(store.lastTx.upsertEndUserArgs); got != 2 {
		t.Fatalf("UpsertEndUser calls = %d, want 2", got)
	}

	archived := store.lastTx.upsertEndUserArgs[0]
	if archived.SourceID != "003000000000001" {
		t.Fatalf("first row SourceID = %q, want 003000000000001", archived.SourceID)
	}
	if !archived.LeadStatus.Valid || archived.LeadStatus.String != "Invalid" {
		t.Fatalf("lead_status = %+v, want Invalid (must come from Lead_Status__c, not LeadSource)", archived.LeadStatus)
	}
	if !archived.Disposition.Valid || archived.Disposition.String != "No longer at company" {
		t.Fatalf("disposition = %+v, want 'No longer at company'", archived.Disposition)
	}

	active := store.lastTx.upsertEndUserArgs[1]
	if active.SourceID != "003000000000002" {
		t.Fatalf("second row SourceID = %q, want 003000000000002", active.SourceID)
	}
	if active.LeadStatus.Valid {
		t.Fatalf("lead_status = %+v, want NULL when Lead_Status__c absent (LeadSource must not leak in)", active.LeadStatus)
	}
	if active.Disposition.Valid {
		t.Fatalf("disposition = %+v, want NULL when Nurture_Status__c absent", active.Disposition)
	}
}

func TestEngineSyncObject_Contact_SOQLAlwaysIncludesArchiveFields(t *testing.T) {
	ctx := context.Background()
	logger := syncTestLogger()

	store := &fakeStore{
		receiveFields: []db.FieldMapping{},
	}
	lock := &fakeLock{}
	sf := &fakeSalesforceClient{
		queryAllResp: &salesforce.QueryResponse{Done: true, Records: []map[string]interface{}{}},
	}

	engine := NewEngineWithStore(sf, store, lock, logger, "test-tenant")

	if err := engine.SyncObject(ctx, "Contact"); err != nil {
		t.Fatalf("SyncObject() error = %v", err)
	}
	if len(sf.queryAllCalls) != 1 {
		t.Fatalf("QueryAll calls = %d, want 1", len(sf.queryAllCalls))
	}

	soql := sf.queryAllCalls[0]
	for _, required := range []string{"Lead_Status__c", "Nurture_Status__c"} {
		if !strings.Contains(soql, required) {
			t.Fatalf("SOQL missing %s; got %q", required, soql)
		}
	}
}
