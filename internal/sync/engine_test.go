package sync

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/salesforce"
)

func syncTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

func syncUUID(b byte) pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte{b}, Valid: true}
}

func syncText(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: true}
}

func syncTime(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}

func TestEngineSyncObject_Account_UpdatesCursorAndUsesLock(t *testing.T) {
	ctx := context.Background()
	logger := syncTestLogger()
	now := time.Date(2024, 7, 10, 12, 0, 0, 0, time.UTC)

	store := &fakeStore{
		receiveFields: []db.FieldMapping{},
	}
	lock := &fakeLock{}
	sf := &fakeSalesforceClient{
		queryAllResp: &salesforce.QueryResponse{
			Done: true,
			Records: []map[string]interface{}{
				{
					"Id":               "001000000000001",
					"LastModifiedDate": "2024-07-10T10:00:00Z",
					"Name":             "Acme",
				},
				{
					"Id":               "001000000000002",
					"LastModifiedDate": "2024-07-10T11:00:00Z",
					"Name":             "Beta",
				},
			},
		},
	}

	engine := NewEngineWithStore(sf, store, lock, logger, "test-tenant")
	engine.SetClock(func() time.Time { return now })

	if err := engine.SyncObject(ctx, "Account"); err != nil {
		t.Fatalf("SyncObject() error = %v", err)
	}

	if len(lock.calls) != 1 || lock.calls[0] != "sf_Account" {
		t.Fatalf("AcquireLock calls = %v, want [sf_Account]", lock.calls)
	}

	if len(sf.queryAllCalls) != 1 {
		t.Fatalf("QueryAll calls = %d, want 1", len(sf.queryAllCalls))
	}
	if len(sf.queryCalls) != 0 {
		t.Fatalf("Query calls = %d, want 0", len(sf.queryCalls))
	}

	if store.withinTxCalls != 1 {
		t.Fatalf("WithinTx calls = %d, want 1", store.withinTxCalls)
	}
	if store.lastTx == nil {
		t.Fatal("WithinTx did not capture tx")
	}

	if got := len(store.lastTx.upsertCompanyArgs); got != 2 {
		t.Fatalf("UpsertCompany calls = %d, want 2", got)
	}

	if got := len(store.lastTx.upsertSyncCursorArgs); got != 1 {
		t.Fatalf("UpsertSyncCursor calls = %d, want 1", got)
	}
	cursor := store.lastTx.upsertSyncCursorArgs[0]
	if cursor.ObjectName != "Account" {
		t.Fatalf("UpsertSyncCursor ObjectName = %q, want Account", cursor.ObjectName)
	}
	if !cursor.LastModifiedCursor.Valid || !cursor.LastModifiedCursor.Time.Equal(time.Date(2024, 7, 10, 11, 0, 0, 0, time.UTC)) {
		t.Fatalf("LastModifiedCursor = %v, want 2024-07-10T11:00:00Z", cursor.LastModifiedCursor.Time)
	}
	if !cursor.LastSyncAt.Valid || !cursor.LastSyncAt.Time.Equal(now) {
		t.Fatalf("LastSyncAt = %v, want %v", cursor.LastSyncAt.Time, now)
	}
	if cursor.RecordsSynced != 2 {
		t.Fatalf("RecordsSynced = %d, want 2", cursor.RecordsSynced)
	}
}

func TestEngineSyncObject_Account_SOQLIncludesAllAccounts(t *testing.T) {
	ctx := context.Background()
	logger := syncTestLogger()

	store := &fakeStore{
		receiveFields: []db.FieldMapping{},
	}
	lock := &fakeLock{}
	sf := &fakeSalesforceClient{
		queryAllResp: &salesforce.QueryResponse{
			Done:    true,
			Records: []map[string]interface{}{},
		},
	}

	engine := NewEngineWithStore(sf, store, lock, logger, "test-tenant")

	if err := engine.SyncObject(ctx, "Account"); err != nil {
		t.Fatalf("SyncObject() error = %v", err)
	}

	if len(sf.queryAllCalls) != 1 {
		t.Fatalf("QueryAll calls = %d, want 1", len(sf.queryAllCalls))
	}

	soql := sf.queryAllCalls[0]
	if !strings.Contains(soql, "FROM Account WHERE LastModifiedDate >") {
		t.Fatalf("SOQL = %q, want Account query without customer-only type filter", soql)
	}
	if strings.Contains(soql, "Type IN (") {
		t.Fatalf("SOQL = %q, did not expect customer-only type filter", soql)
	}
}

func TestEnginePushAccounts_UpdatesAndClears(t *testing.T) {
	ctx := context.Background()
	logger := syncTestLogger()
	now := time.Date(2024, 7, 10, 12, 0, 0, 0, time.UTC)

	store := &fakeStore{
		companies: []db.Company{
			{
				ID:                syncUUID(9),
				SourceID:          "001000000000123",
				Name:              syncText("Acme"),
				LocalLastModified: syncTime(now),
				SfLastModified:    syncTime(now),
			},
		},
		queries: &fakeQuerier{
			GetEffectiveFieldMappingsFn: func(ctx context.Context, arg db.GetEffectiveFieldMappingsParams) ([]db.FieldMapping, error) {
				return []db.FieldMapping{
					{LocalFieldName: "name", SfFieldName: "Name", Direction: "send", IsCustom: false},
				}, nil
			},
		},
	}
	lock := &fakeLock{}
	sf := &fakeSalesforceClient{
		queryResp: &salesforce.QueryResponse{
			Done: true,
			Records: []map[string]interface{}{
				{"LastModifiedDate": "2024-07-10T11:59:50Z"},
			},
		},
	}

	engine := NewEngineWithStore(sf, store, lock, logger, "test-tenant")

	if err := engine.PushToSalesforce(ctx, "Account"); err != nil {
		t.Fatalf("PushToSalesforce() error = %v", err)
	}

	if len(lock.calls) != 1 || lock.calls[0] != "sf_Account" {
		t.Fatalf("AcquireLock calls = %v, want [sf_Account]", lock.calls)
	}

	if len(sf.updateCalls) != 1 {
		t.Fatalf("UpdateRecord calls = %d, want 1", len(sf.updateCalls))
	}
	update := sf.updateCalls[0]
	if update.sobjectName != "Account" || update.recordID != "001000000000123" {
		t.Fatalf("UpdateRecord target = %s/%s, want Account/001000000000123", update.sobjectName, update.recordID)
	}
	if got := update.fields["Name"]; got != "Acme" {
		t.Fatalf("UpdateRecord fields[Name] = %v, want Acme", got)
	}

	if len(store.clearLocalLastModifiedIDs) != 1 {
		t.Fatalf("ClearLocalLastModified calls = %d, want 1", len(store.clearLocalLastModifiedIDs))
	}
}

func TestEngineSyncObject_OpportunityLineItem_QueryIncludesRelatedLastModifiedFilters(t *testing.T) {
	ctx := context.Background()
	logger := syncTestLogger()

	cursor := time.Date(2026, 3, 3, 18, 44, 4, 0, time.UTC)
	store := &fakeStore{
		syncCursor: db.SyncCursor{
			ObjectName:         "OpportunityLineItem",
			LastModifiedCursor: syncTime(cursor),
		},
		receiveFields: []db.FieldMapping{},
	}
	lock := &fakeLock{}
	sf := &fakeSalesforceClient{
		queryAllResp: &salesforce.QueryResponse{
			Done:    true,
			Records: []map[string]interface{}{},
		},
	}

	engine := NewEngineWithStore(sf, store, lock, logger, "test-tenant")
	if err := engine.SyncObject(ctx, "OpportunityLineItem"); err != nil {
		t.Fatalf("SyncObject() error = %v", err)
	}

	if len(sf.queryAllCalls) != 1 {
		t.Fatalf("QueryAll calls = %d, want 1", len(sf.queryAllCalls))
	}

	soql := sf.queryAllCalls[0]
	for _, want := range []string{
		"Name",
		"Family_name__c",
		"Sales_Type__c",
		"License_Type__c",
		"Product2Id",
		"Product2.LastModifiedDate",
		"Opportunity.LastModifiedDate",
		"WHERE (LastModifiedDate >",
		"OR Product2.LastModifiedDate >",
		"OR Opportunity.LastModifiedDate >",
	} {
		if !strings.Contains(soql, want) {
			t.Fatalf("SOQL %q missing expected fragment %q", soql, want)
		}
	}
}

func TestEngineSyncObject_OpportunityLineItem_CursorUsesRelatedLastModified(t *testing.T) {
	ctx := context.Background()
	logger := syncTestLogger()
	now := time.Date(2026, 3, 3, 21, 0, 0, 0, time.UTC)

	store := &fakeStore{
		receiveFields: []db.FieldMapping{},
	}
	lock := &fakeLock{}
	sf := &fakeSalesforceClient{
		queryAllResp: &salesforce.QueryResponse{
			Done: true,
			Records: []map[string]interface{}{
				{
					"Id":               "00kRl00000hF9gXIAS",
					"OpportunityId":    "006Rl00000PfOcgIAF",
					"IsDeleted":        false,
					"LastModifiedDate": "2025-10-20T16:12:30.000+0000",
					"Product2": map[string]interface{}{
						"LastModifiedDate": "2026-03-03T20:40:30.000+0000",
					},
					"Opportunity": map[string]interface{}{
						"LastModifiedDate": "2026-03-03T19:00:00.000+0000",
					},
				},
			},
		},
	}

	engine := NewEngineWithStore(sf, store, lock, logger, "test-tenant")
	engine.SetClock(func() time.Time { return now })

	if err := engine.SyncObject(ctx, "OpportunityLineItem"); err != nil {
		t.Fatalf("SyncObject() error = %v", err)
	}

	if store.lastTx == nil {
		t.Fatal("WithinTx did not capture tx")
	}
	if got := len(store.lastTx.upsertSyncCursorArgs); got != 1 {
		t.Fatalf("UpsertSyncCursor calls = %d, want 1", got)
	}

	cursor := store.lastTx.upsertSyncCursorArgs[0].LastModifiedCursor
	if !cursor.Valid {
		t.Fatal("LastModifiedCursor should be valid")
	}
	want := time.Date(2026, 3, 3, 20, 40, 30, 0, time.UTC)
	if !cursor.Time.Equal(want) {
		t.Fatalf("LastModifiedCursor = %v, want %v", cursor.Time, want)
	}
}
