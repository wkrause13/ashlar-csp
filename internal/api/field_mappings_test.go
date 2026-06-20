package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"

	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/salesforce"
)

type mockFieldMappingQuerier struct {
	db.Querier
	GetFieldMappingsFn          func(ctx context.Context, objectName string) ([]db.FieldMapping, error)
	GetFieldMappingFn           func(ctx context.Context, arg db.GetFieldMappingParams) (db.FieldMapping, error)
	GetFieldMappingByIDFn       func(ctx context.Context, id pgtype.UUID) (db.FieldMapping, error)
	UpsertFieldMappingFn        func(ctx context.Context, arg db.UpsertFieldMappingParams) (db.FieldMapping, error)
	GetEffectiveFieldMappingsFn func(ctx context.Context, arg db.GetEffectiveFieldMappingsParams) ([]db.FieldMapping, error)
	DeleteFieldMappingFn        func(ctx context.Context, id pgtype.UUID) error
	CountCustomFieldMappingsFn  func(ctx context.Context, arg db.CountCustomFieldMappingsParams) (int64, error)
}

func (m *mockFieldMappingQuerier) GetFieldMappings(ctx context.Context, objectName string) ([]db.FieldMapping, error) {
	return m.GetFieldMappingsFn(ctx, objectName)
}

func (m *mockFieldMappingQuerier) GetFieldMapping(ctx context.Context, arg db.GetFieldMappingParams) (db.FieldMapping, error) {
	return m.GetFieldMappingFn(ctx, arg)
}

func (m *mockFieldMappingQuerier) GetFieldMappingByID(ctx context.Context, id pgtype.UUID) (db.FieldMapping, error) {
	return m.GetFieldMappingByIDFn(ctx, id)
}

func (m *mockFieldMappingQuerier) UpsertFieldMapping(ctx context.Context, arg db.UpsertFieldMappingParams) (db.FieldMapping, error) {
	return m.UpsertFieldMappingFn(ctx, arg)
}

func (m *mockFieldMappingQuerier) GetEffectiveFieldMappings(ctx context.Context, arg db.GetEffectiveFieldMappingsParams) ([]db.FieldMapping, error) {
	return m.GetEffectiveFieldMappingsFn(ctx, arg)
}

func (m *mockFieldMappingQuerier) DeleteFieldMapping(ctx context.Context, id pgtype.UUID) error {
	return m.DeleteFieldMappingFn(ctx, id)
}

func (m *mockFieldMappingQuerier) CountCustomFieldMappings(ctx context.Context, arg db.CountCustomFieldMappingsParams) (int64, error) {
	return m.CountCustomFieldMappingsFn(ctx, arg)
}

func (m *mockFieldMappingQuerier) CreateAuditLog(ctx context.Context, arg db.CreateAuditLogParams) (db.AuditLog, error) {
	return db.AuditLog{}, nil
}

type fakeSFClient struct {
	salesforce.SalesforceClient
	DescribeFn func(ctx context.Context, objectName string) (*salesforce.DescribeResponse, error)
}

func (f *fakeSFClient) Describe(ctx context.Context, objectName string) (*salesforce.DescribeResponse, error) {
	return f.DescribeFn(ctx, objectName)
}

func TestFieldMappingHandlers(t *testing.T) {
	adminUser := &auth.User{Email: "admin@example.com", Role: "admin"}

	setupServer := func(q db.Querier, sf salesforce.SalesforceClient) *Server {
		s := NewServer(nil, slog.Default(), WithQueries(q), WithSalesforceClient(sf))
		return s
	}

	t.Run("GET /api/admin/field-mappings - list platform fields", func(t *testing.T) {
		mock := &mockFieldMappingQuerier{
			GetFieldMappingsFn: func(ctx context.Context, objectName string) ([]db.FieldMapping, error) {
				return []db.FieldMapping{
					{SfFieldName: "Name", LocalFieldName: "name", CustomerID: ""},
					{SfFieldName: "Custom__c", LocalFieldName: "custom", CustomerID: "other"},
				}, nil
			},
		}
		server := setupServer(mock, nil)

		req := httptest.NewRequest("GET", "/api/admin/field-mappings?object=Account", nil)
		req = req.WithContext(context.WithValue(req.Context(), userContextKey, adminUser))
		w := httptest.NewRecorder()

		server.handleListFields(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp []FieldMapping
		err := json.Unmarshal(w.Body.Bytes(), &resp)
		assert.NoError(t, err)
		// When no customer_id filter is provided, all mappings are returned
		assert.Len(t, resp, 2)
		assert.Equal(t, "Name", resp[0].SfFieldName)
		assert.Equal(t, "Custom__c", resp[1].SfFieldName)
	})

	t.Run("POST /api/admin/field-mappings - create custom mapping", func(t *testing.T) {
		customerID := "cust-123"
		mock := &mockFieldMappingQuerier{
			CountCustomFieldMappingsFn: func(ctx context.Context, arg db.CountCustomFieldMappingsParams) (int64, error) {
				return 0, nil
			},
			GetFieldMappingFn: func(ctx context.Context, arg db.GetFieldMappingParams) (db.FieldMapping, error) {
				return db.FieldMapping{}, assert.AnError // Not found
			},
			UpsertFieldMappingFn: func(ctx context.Context, arg db.UpsertFieldMappingParams) (db.FieldMapping, error) {
				assert.True(t, arg.IsCustom)
				assert.Equal(t, customerID, arg.CustomerID)
				return db.FieldMapping{
					ID:             pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
					SfFieldName:    arg.SfFieldName,
					LocalFieldName: arg.LocalFieldName,
					CustomerID:     arg.CustomerID,
					IsCustom:       true,
				}, nil
			},
		}
		server := setupServer(mock, nil)

		reqBody, _ := json.Marshal(CreateFieldRequest{
			ObjectName:     "Account",
			SfFieldName:    "My_Field__c",
			LocalFieldName: "my_field",
			Direction:      "receive",
			CustomerID:     &customerID,
		})
		req := httptest.NewRequest("POST", "/api/admin/field-mappings", bytes.NewBuffer(reqBody))
		req = req.WithContext(context.WithValue(req.Context(), userContextKey, adminUser))
		w := httptest.NewRecorder()

		server.handleCreateField(w, req)

		assert.Equal(t, http.StatusCreated, w.Code)
		var resp FieldMapping
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, "My_Field__c", resp.SfFieldName)
		assert.True(t, resp.IsCustom)
		assert.Equal(t, customerID, *resp.CustomerID)
	})

	t.Run("GET /api/admin/sf-available-fields - discovery", func(t *testing.T) {
		mock := &mockFieldMappingQuerier{
			GetFieldMappingsFn: func(ctx context.Context, objectName string) ([]db.FieldMapping, error) {
				return []db.FieldMapping{
					{SfFieldName: "Name", CustomerID: ""},
				}, nil
			},
		}
		fakeSF := &fakeSFClient{
			DescribeFn: func(ctx context.Context, objectName string) (*salesforce.DescribeResponse, error) {
				return &salesforce.DescribeResponse{
					Fields: []salesforce.Field{
						{Name: "Name", Label: "Name", Type: "string"},
						{Name: "Industry", Label: "Industry", Type: "string", Custom: true},
					},
				}, nil
			},
		}
		server := setupServer(mock, fakeSF)

		req := httptest.NewRequest("GET", "/api/admin/sf-available-fields?object=Account", nil)
		req = req.WithContext(context.WithValue(req.Context(), userContextKey, adminUser))
		w := httptest.NewRecorder()

		server.handleListAvailableFields(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp []struct {
			Name string `json:"name"`
		}
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Len(t, resp, 1)
		assert.Equal(t, "Industry", resp[0].Name)
	})
}
