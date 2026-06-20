package salesforce

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/solo-io/customer360/internal/db"
)

var ErrMappingLimitExceeded = errors.New("maximum number of custom field mappings (200) exceeded for this object")

type MappingService struct {
	q db.Querier
}

func NewMappingService(q db.Querier) *MappingService {
	return &MappingService{q: q}
}

func (s *MappingService) UpsertFieldMapping(ctx context.Context, arg db.UpsertFieldMappingParams) (db.FieldMapping, error) {
	// Auto-detect custom fields based on Salesforce naming convention (__c suffix)
	if strings.HasSuffix(arg.SfFieldName, "__c") {
		arg.IsCustom = true
	}

	// If it's a platform mapping or not a custom field, skip limit check
	if !arg.IsCustom {
		return s.q.UpsertFieldMapping(ctx, arg)
	}

	// Check if the mapping already exists (update)
	_, err := s.q.GetFieldMapping(ctx, db.GetFieldMappingParams{
		CustomerID:  arg.CustomerID,
		ObjectName:  arg.ObjectName,
		SfFieldName: arg.SfFieldName,
	})

	// If it exists, we can update it without checking the limit
	if err == nil {
		return s.q.UpsertFieldMapping(ctx, arg)
	}

	// It's a new custom mapping, check the limit
	count, err := s.q.CountCustomFieldMappings(ctx, db.CountCustomFieldMappingsParams{
		CustomerID: arg.CustomerID,
		ObjectName: arg.ObjectName,
	})
	if err != nil {
		return db.FieldMapping{}, fmt.Errorf("failed to count custom mappings: %w", err)
	}

	if count >= 200 {
		return db.FieldMapping{}, ErrMappingLimitExceeded
	}

	return s.q.UpsertFieldMapping(ctx, arg)
}

func (s *MappingService) GetEffectiveMappings(ctx context.Context, objectName, customerID string) ([]db.FieldMapping, error) {
	return s.q.GetEffectiveFieldMappings(ctx, db.GetEffectiveFieldMappingsParams{
		CustomerID: customerID,
		ObjectName: objectName,
	})
}

func (s *MappingService) PartitionFields(record map[string]interface{}, mappings []db.FieldMapping) (map[string]interface{}, error) {
	customFields := make(map[string]interface{})
	for _, mapping := range mappings {
		if !mapping.IsCustom {
			continue
		}

		val, ok := record[mapping.SfFieldName]
		if !ok || val == nil {
			continue
		}

		// Normalize type based on local_field_type
		normalized := s.NormalizeType(val, mapping.LocalFieldType.String)
		customFields[mapping.LocalFieldName] = normalized
	}
	return customFields, nil
}

func (s *MappingService) NormalizeType(val interface{}, localType string) interface{} {
	if val == nil {
		return nil
	}

	switch localType {
	case "numeric", "decimal", "double precision", "integer", "bigint":
		switch v := val.(type) {
		case float64:
			return v
		case int:
			return float64(v)
		case int64:
			return float64(v)
		case string:
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				return f
			}
		}
	case "boolean", "bool":
		switch v := val.(type) {
		case bool:
			return v
		case string:
			if b, err := strconv.ParseBool(v); err == nil {
				return b
			}
			if v == "1" {
				return true
			}
			if v == "0" {
				return false
			}
		case float64:
			return v != 0
		case int:
			return v != 0
		}
	case "text", "varchar", "uuid":
		return fmt.Sprintf("%v", val)
	}

	return val
}

func (s *MappingService) ReverseResolver(customFields map[string]interface{}, mappings []db.FieldMapping) map[string]interface{} {
	result := make(map[string]interface{})
	for localKey, val := range customFields {
		for _, m := range mappings {
			if m.LocalFieldName == localKey {
				// Only include fields that can be sent to Salesforce
				if m.Direction == "send" || m.Direction == "bidirectional" {
					result[m.SfFieldName] = val
				}
				break
			}
		}
	}
	return result
}
