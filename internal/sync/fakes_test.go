package sync

import (
	"context"
	"errors"
	"sync"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/salesforce"
)

type fakeLock struct {
	mu           sync.Mutex
	calls        []string
	releaseCount int
	err          error
}

func (l *fakeLock) AcquireLock(ctx context.Context, objectName string) (func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, objectName)
	if l.err != nil {
		return nil, l.err
	}
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.releaseCount++
	}, nil
}

type fakeSyncTx struct {
	upsertSyncCursorArgs []db.UpsertSyncCursorParams
	upsertCompanyArgs    []db.UpsertCompanyParams
	upsertEndUserArgs    []db.UpsertEndUserParams

	upsertSyncCursorErr error
	upsertCompanyErr    error
}

func (t *fakeSyncTx) UpsertSyncCursor(ctx context.Context, arg db.UpsertSyncCursorParams) (db.SyncCursor, error) {
	t.upsertSyncCursorArgs = append(t.upsertSyncCursorArgs, arg)
	if t.upsertSyncCursorErr != nil {
		return db.SyncCursor{}, t.upsertSyncCursorErr
	}
	return db.SyncCursor{
		ObjectName:         arg.ObjectName,
		LastModifiedCursor: arg.LastModifiedCursor,
		LastSyncAt:         arg.LastSyncAt,
		RecordsSynced:      arg.RecordsSynced,
	}, nil
}

func (t *fakeSyncTx) UpsertCompany(ctx context.Context, arg db.UpsertCompanyParams) (db.Company, error) {
	t.upsertCompanyArgs = append(t.upsertCompanyArgs, arg)
	if t.upsertCompanyErr != nil {
		return db.Company{}, t.upsertCompanyErr
	}
	return db.Company{}, nil
}

func (t *fakeSyncTx) UpsertEndUser(ctx context.Context, arg db.UpsertEndUserParams) (db.EndUser, error) {
	t.upsertEndUserArgs = append(t.upsertEndUserArgs, arg)
	return db.EndUser{}, nil
}

func (t *fakeSyncTx) UpsertOpportunity(ctx context.Context, arg db.UpsertOpportunityParams) (db.Opportunity, error) {
	return db.Opportunity{}, nil
}

func (t *fakeSyncTx) UpsertOpportunityLineItem(ctx context.Context, arg db.UpsertOpportunityLineItemParams) (db.OpportunityLineItem, error) {
	return db.OpportunityLineItem{}, nil
}

func (t *fakeSyncTx) UpsertAsset(ctx context.Context, arg db.UpsertAssetParams) (db.Asset, error) {
	return db.Asset{}, nil
}

func (t *fakeSyncTx) UpsertUserFromSalesforce(ctx context.Context, arg db.UpsertUserFromSalesforceParams) (db.User, error) {
	return db.User{}, nil
}

func (t *fakeSyncTx) GetUserByEmail(ctx context.Context, lower string) (db.User, error) {
	return db.User{}, errors.New("not found")
}

type fakeStore struct {
	syncCursor db.SyncCursor

	receiveFields []db.FieldMapping
	sendFields    []db.FieldMapping
	companies     []db.Company

	companyBySourceID     map[string]db.Company
	opportunityBySourceID map[string]db.Opportunity

	clearLocalLastModifiedIDs []pgtype.UUID

	withinTxCalls int
	lastTx        *fakeSyncTx
	withinTxErr   error

	queries db.Querier

	latestMappingUpdate pgtype.Timestamptz
}

func (s *fakeStore) GetQuerier() db.Querier {
	if s.queries == nil {
		return &fakeQuerier{}
	}
	return s.queries
}

func (s *fakeStore) WithinTx(ctx context.Context, fn func(ctx context.Context, tx SyncTx) error) error {
	s.withinTxCalls++
	if s.withinTxErr != nil {
		return s.withinTxErr
	}
	tx := &fakeSyncTx{}
	s.lastTx = tx
	return fn(ctx, tx)
}

func (s *fakeStore) GetSyncCursor(ctx context.Context, objectName string) (db.SyncCursor, error) {
	return s.syncCursor, nil
}

func (s *fakeStore) GetReceiveFields(ctx context.Context, objectName string) ([]db.FieldMapping, error) {
	return s.receiveFields, nil
}

func (s *fakeStore) GetSendFields(ctx context.Context, objectName string) ([]db.FieldMapping, error) {
	return s.sendFields, nil
}

func (s *fakeStore) GetCompaniesWithLocalChanges(ctx context.Context) ([]db.Company, error) {
	return s.companies, nil
}

func (s *fakeStore) ClearLocalLastModified(ctx context.Context, id pgtype.UUID) error {
	s.clearLocalLastModifiedIDs = append(s.clearLocalLastModifiedIDs, id)
	return nil
}

func (s *fakeStore) GetCompanyBySourceID(ctx context.Context, arg db.GetCompanyBySourceIDParams) (db.Company, error) {
	if s.companyBySourceID == nil {
		return db.Company{}, errors.New("not found")
	}
	company, ok := s.companyBySourceID[arg.SourceID]
	if !ok {
		return db.Company{}, errors.New("not found")
	}
	return company, nil
}

func (s *fakeStore) GetOpportunityBySourceID(ctx context.Context, arg db.GetOpportunityBySourceIDParams) (db.Opportunity, error) {
	if s.opportunityBySourceID == nil {
		return db.Opportunity{}, errors.New("not found")
	}
	opp, ok := s.opportunityBySourceID[arg.SourceID]
	if !ok {
		return db.Opportunity{}, errors.New("not found")
	}
	return opp, nil
}

func (s *fakeStore) GetLatestMappingUpdateForObject(ctx context.Context, objectName string) (pgtype.Timestamptz, error) {
	return s.latestMappingUpdate, nil
}

func (s *fakeStore) HasPendingLocalChanges(ctx context.Context, objectName string) (bool, error) {
	// Return true if there are companies in the fake store (simulates pending changes)
	return len(s.companies) > 0, nil
}

type sfUpdateCall struct {
	sobjectName string
	recordID    string
	fields      map[string]interface{}
}

type fakeSalesforceClient struct {
	queryCalls     []string
	queryAllCalls  []string
	queryMoreCalls []string
	updateCalls    []sfUpdateCall

	queryResp     *salesforce.QueryResponse
	queryAllResp  *salesforce.QueryResponse
	queryMoreResp map[string]*salesforce.QueryResponse
}

func (c *fakeSalesforceClient) Authenticate(ctx context.Context) error { return nil }
func (c *fakeSalesforceClient) IsAuthenticated() bool                  { return true }
func (c *fakeSalesforceClient) Describe(ctx context.Context, sobjectName string) (*salesforce.DescribeResponse, error) {
	return nil, nil
}
func (c *fakeSalesforceClient) DescribeGlobal(ctx context.Context) ([]salesforce.SObjectInfo, error) {
	return nil, nil
}
func (c *fakeSalesforceClient) GetInstanceURL() string { return "" }

func (c *fakeSalesforceClient) Query(ctx context.Context, soql string) (*salesforce.QueryResponse, error) {
	c.queryCalls = append(c.queryCalls, soql)
	if c.queryResp != nil {
		return c.queryResp, nil
	}
	return &salesforce.QueryResponse{Done: true}, nil
}

func (c *fakeSalesforceClient) QueryAll(ctx context.Context, soql string) (*salesforce.QueryResponse, error) {
	c.queryAllCalls = append(c.queryAllCalls, soql)
	if c.queryAllResp != nil {
		return c.queryAllResp, nil
	}
	return &salesforce.QueryResponse{Done: true}, nil
}

func (c *fakeSalesforceClient) QueryMore(ctx context.Context, nextRecordsURL string) (*salesforce.QueryResponse, error) {
	c.queryMoreCalls = append(c.queryMoreCalls, nextRecordsURL)
	if c.queryMoreResp != nil {
		if resp, ok := c.queryMoreResp[nextRecordsURL]; ok {
			return resp, nil
		}
	}
	return &salesforce.QueryResponse{Done: true}, nil
}

func (c *fakeSalesforceClient) UpdateRecord(ctx context.Context, sobjectName, recordID string, fields map[string]interface{}) error {
	c.updateCalls = append(c.updateCalls, sfUpdateCall{
		sobjectName: sobjectName,
		recordID:    recordID,
		fields:      fields,
	})
	return nil
}

func (c *fakeSalesforceClient) CreateRecord(ctx context.Context, sobjectName string, fields map[string]interface{}) (string, error) {
	return "mock-id-123", nil
}

type fakeQuerier struct {
	db.Querier
	GetEffectiveFieldMappingsFn func(ctx context.Context, arg db.GetEffectiveFieldMappingsParams) ([]db.FieldMapping, error)
}

func (q *fakeQuerier) GetEffectiveFieldMappings(ctx context.Context, arg db.GetEffectiveFieldMappingsParams) ([]db.FieldMapping, error) {
	if q.GetEffectiveFieldMappingsFn != nil {
		return q.GetEffectiveFieldMappingsFn(ctx, arg)
	}
	return nil, nil
}

func (q *fakeQuerier) CountCustomFieldMappings(ctx context.Context, arg db.CountCustomFieldMappingsParams) (int64, error) {
	return 0, nil
}

func (q *fakeQuerier) GetFieldMapping(ctx context.Context, arg db.GetFieldMappingParams) (db.FieldMapping, error) {
	return db.FieldMapping{}, nil
}

func (q *fakeQuerier) UpsertFieldMapping(ctx context.Context, arg db.UpsertFieldMappingParams) (db.FieldMapping, error) {
	return db.FieldMapping{}, nil
}
