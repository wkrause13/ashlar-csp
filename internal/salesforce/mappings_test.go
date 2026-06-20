package salesforce

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"

	"github.com/solo-io/customer360/internal/db"
)

func TestMappingService_UpsertFieldMapping_Limit(t *testing.T) {
	ctx := context.Background()
	customerID := "customer-1"
	objectName := "Account"

	t.Run("creates new mapping when under limit", func(t *testing.T) {
		fake := &FakeQuerier{
			GetFieldMappingFn: func(ctx context.Context, arg db.GetFieldMappingParams) (db.FieldMapping, error) {
				return db.FieldMapping{}, errors.New("not found")
			},
			CountCustomFieldMappingsFn: func(ctx context.Context, arg db.CountCustomFieldMappingsParams) (int64, error) {
				return 199, nil
			},
			UpsertFieldMappingFn: func(ctx context.Context, arg db.UpsertFieldMappingParams) (db.FieldMapping, error) {
				return db.FieldMapping{SfFieldName: arg.SfFieldName}, nil
			},
		}
		service := NewMappingService(fake)

		arg := db.UpsertFieldMappingParams{
			CustomerID:  customerID,
			ObjectName:  objectName,
			SfFieldName: "Custom_Field__c",
			IsCustom:    true,
		}

		result, err := service.UpsertFieldMapping(ctx, arg)
		assert.NoError(t, err)
		assert.Equal(t, "Custom_Field__c", result.SfFieldName)
	})

	t.Run("fails to create new mapping when at limit", func(t *testing.T) {
		fake := &FakeQuerier{
			GetFieldMappingFn: func(ctx context.Context, arg db.GetFieldMappingParams) (db.FieldMapping, error) {
				return db.FieldMapping{}, errors.New("not found")
			},
			CountCustomFieldMappingsFn: func(ctx context.Context, arg db.CountCustomFieldMappingsParams) (int64, error) {
				return 200, nil
			},
		}
		service := NewMappingService(fake)

		arg := db.UpsertFieldMappingParams{
			CustomerID:  customerID,
			ObjectName:  objectName,
			SfFieldName: "New_Field__c",
			IsCustom:    true,
		}

		_, err := service.UpsertFieldMapping(ctx, arg)
		assert.ErrorIs(t, err, ErrMappingLimitExceeded)
	})

	t.Run("updates existing mapping even when at limit", func(t *testing.T) {
		fake := &FakeQuerier{
			GetFieldMappingFn: func(ctx context.Context, arg db.GetFieldMappingParams) (db.FieldMapping, error) {
				return db.FieldMapping{SfFieldName: arg.SfFieldName}, nil
			},
			UpsertFieldMappingFn: func(ctx context.Context, arg db.UpsertFieldMappingParams) (db.FieldMapping, error) {
				return db.FieldMapping{SfFieldName: arg.SfFieldName}, nil
			},
		}
		service := NewMappingService(fake)

		arg := db.UpsertFieldMappingParams{
			CustomerID:  customerID,
			ObjectName:  objectName,
			SfFieldName: "Existing_Field__c",
			IsCustom:    true,
		}

		result, err := service.UpsertFieldMapping(ctx, arg)
		assert.NoError(t, err)
		assert.Equal(t, "Existing_Field__c", result.SfFieldName)
	})

	t.Run("allows non-custom fields even when at limit", func(t *testing.T) {
		fake := &FakeQuerier{
			UpsertFieldMappingFn: func(ctx context.Context, arg db.UpsertFieldMappingParams) (db.FieldMapping, error) {
				return db.FieldMapping{SfFieldName: arg.SfFieldName}, nil
			},
		}
		service := NewMappingService(fake)

		arg := db.UpsertFieldMappingParams{
			CustomerID:  customerID,
			ObjectName:  objectName,
			SfFieldName: "Standard_Field",
			IsCustom:    false,
		}

		result, err := service.UpsertFieldMapping(ctx, arg)
		assert.NoError(t, err)
		assert.Equal(t, "Standard_Field", result.SfFieldName)
	})
}

func TestMappingService_PartitionFields(t *testing.T) {
	service := NewMappingService(nil)

	mappings := []db.FieldMapping{
		{SfFieldName: "Name", LocalFieldName: "name", IsCustom: false},
		{SfFieldName: "Custom_Field__c", LocalFieldName: "custom_field", IsCustom: true, LocalFieldType: pgtype.Text{String: "text", Valid: true}},
		{SfFieldName: "Score__c", LocalFieldName: "score", IsCustom: true, LocalFieldType: pgtype.Text{String: "numeric", Valid: true}},
		{SfFieldName: "Is_Active__c", LocalFieldName: "is_active", IsCustom: true, LocalFieldType: pgtype.Text{String: "boolean", Valid: true}},
	}

	record := map[string]interface{}{
		"Name":            "Acme",
		"Custom_Field__c": "Some value",
		"Score__c":        float64(95.5),
		"Is_Active__c":    true,
		"Extra_Field":     "ignored",
	}

	customFields, err := service.PartitionFields(record, mappings)
	assert.NoError(t, err)

	assert.Equal(t, "Some value", customFields["custom_field"])
	assert.Equal(t, float64(95.5), customFields["score"])
	assert.Equal(t, true, customFields["is_active"])
	assert.NotContains(t, customFields, "name")
	assert.NotContains(t, customFields, "Extra_Field")
}

func TestMappingService_NormalizeType(t *testing.T) {
	service := NewMappingService(nil)

	t.Run("numeric", func(t *testing.T) {
		assert.Equal(t, 123.45, service.NormalizeType("123.45", "numeric"))
		assert.Equal(t, 123.45, service.NormalizeType(123.45, "numeric"))
		assert.Equal(t, 123.0, service.NormalizeType(123, "numeric"))
	})

	t.Run("boolean", func(t *testing.T) {
		assert.Equal(t, true, service.NormalizeType(true, "boolean"))
		assert.Equal(t, true, service.NormalizeType("true", "boolean"))
		assert.Equal(t, true, service.NormalizeType("1", "boolean"))
		assert.Equal(t, false, service.NormalizeType("false", "boolean"))
	})

	t.Run("text", func(t *testing.T) {
		assert.Equal(t, "hello", service.NormalizeType("hello", "text"))
		assert.Equal(t, "123", service.NormalizeType(123, "text"))
	})
}

func TestMappingService_ReverseResolver(t *testing.T) {
	service := NewMappingService(nil)

	mappings := []db.FieldMapping{
		{SfFieldName: "Name", LocalFieldName: "name", Direction: "receive"},
		{SfFieldName: "Custom__c", LocalFieldName: "custom", Direction: "bidirectional"},
		{SfFieldName: "Inbound__c", LocalFieldName: "inbound", Direction: "receive"},
		{SfFieldName: "Outbound__c", LocalFieldName: "outbound", Direction: "send"},
	}

	customFields := map[string]interface{}{
		"custom":   "value1",
		"inbound":  "value2",
		"outbound": "value3",
		"unknown":  "value4",
	}

	sfFields := service.ReverseResolver(customFields, mappings)

	assert.Equal(t, "value1", sfFields["Custom__c"])
	assert.Equal(t, "value3", sfFields["Outbound__c"])
	assert.NotContains(t, sfFields, "Inbound__c") // Direction is receive only
	assert.NotContains(t, sfFields, "Name")       // Direction is receive only
	assert.NotContains(t, sfFields, "unknown")
}
