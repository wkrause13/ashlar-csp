package api

import (
	"testing"
)

func TestValidEntityType(t *testing.T) {
	tests := []struct {
		name       string
		entityType string
		want       bool
	}{
		{"companies is valid", "companies", true},
		{"end_users is valid", "end_users", true},
		{"opportunities is valid", "opportunities", true},
		{"assets is valid", "assets", true},
		{"tasks is valid", "tasks", true},
		{"invalid entity type", "invalid", false},
		{"empty string", "", false},
		{"contacts is not in map", "contacts", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ValidEntityType(tt.entityType)
			if got != tt.want {
				t.Errorf("ValidEntityType(%q) = %v, want %v", tt.entityType, got, tt.want)
			}
		})
	}
}

func TestGetTableName(t *testing.T) {
	tests := []struct {
		name       string
		entityType string
		want       string
	}{
		{"companies table name", "companies", "companies"},
		{"end_users table name", "end_users", "end_users"},
		{"opportunities table name", "opportunities", "opportunities"},
		{"assets table name", "assets", "assets"},
		{"tasks table name", "tasks", "tasks"},
		{"invalid entity type returns empty", "invalid", ""},
		{"empty string returns empty", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GetTableName(tt.entityType)
			if got != tt.want {
				t.Errorf("GetTableName(%q) = %q, want %q", tt.entityType, got, tt.want)
			}
		})
	}
}

func TestGetEntityMetadata(t *testing.T) {
	tests := []struct {
		name       string
		entityType string
		wantNil    bool
		minFields  int
		checkField string
	}{
		{
			name:       "companies metadata",
			entityType: "companies",
			wantNil:    false,
			minFields:  50,
			checkField: "name",
		},
		{
			name:       "end_users metadata",
			entityType: "end_users",
			wantNil:    false,
			minFields:  15,
			checkField: "email",
		},
		{
			name:       "opportunities metadata",
			entityType: "opportunities",
			wantNil:    false,
			minFields:  15,
			checkField: "stage_name",
		},
		{
			name:       "assets metadata",
			entityType: "assets",
			wantNil:    false,
			minFields:  15,
			checkField: "family_name",
		},
		{
			name:       "tasks metadata",
			entityType: "tasks",
			wantNil:    false,
			minFields:  15,
			checkField: "status",
		},
		{
			name:       "invalid entity type returns nil",
			entityType: "invalid",
			wantNil:    true,
		},
		{
			name:       "empty string returns nil",
			entityType: "",
			wantNil:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GetEntityMetadata(tt.entityType)

			if tt.wantNil {
				if got != nil {
					t.Errorf("GetEntityMetadata(%q) = %v, want nil", tt.entityType, got)
				}
				return
			}

			if got == nil {
				t.Fatalf("GetEntityMetadata(%q) returned nil, want non-nil", tt.entityType)
			}

			if len(got) < tt.minFields {
				t.Errorf("GetEntityMetadata(%q) returned %d fields, want at least %d", tt.entityType, len(got), tt.minFields)
			}

			if tt.checkField != "" {
				found := false
				for _, field := range got {
					if field.Name == tt.checkField {
						found = true
						if field.Label == "" {
							t.Errorf("field %q has empty label", tt.checkField)
						}
						if field.Type == "" {
							t.Errorf("field %q has empty type", tt.checkField)
						}
						if field.Operators == nil {
							t.Errorf("field %q has nil operators", tt.checkField)
						}
						break
					}
				}
				if !found {
					t.Errorf("GetEntityMetadata(%q) did not contain expected field %q", tt.entityType, tt.checkField)
				}
			}
		})
	}
}

func TestFieldMetadataTypes(t *testing.T) {
	// Test that all field types have appropriate operators
	metadata := GetEntityMetadata("companies")
	if metadata == nil {
		t.Fatal("companies metadata is nil")
	}

	for _, field := range metadata {
		if field.Operators == nil || len(field.Operators) == 0 {
			t.Errorf("field %q has no operators", field.Name)
		}

		// Verify filterable fields have operators
		if field.Filterable && len(field.Operators) == 0 {
			t.Errorf("filterable field %q has no operators", field.Name)
		}
	}
}

func TestStringOperators(t *testing.T) {
	expected := []string{"eq", "neq", "contains", "not_contains", "starts_with", "ends_with", "is_empty", "is_not_empty"}
	if len(stringOperators) != len(expected) {
		t.Errorf("stringOperators has %d items, want %d", len(stringOperators), len(expected))
	}
	for _, op := range expected {
		found := false
		for _, actual := range stringOperators {
			if actual == op {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("stringOperators missing expected operator %q", op)
		}
	}
}

func TestNumberOperators(t *testing.T) {
	expected := []string{"eq", "neq", "gt", "gte", "lt", "lte", "is_empty", "is_not_empty"}
	if len(numberOperators) != len(expected) {
		t.Errorf("numberOperators has %d items, want %d", len(numberOperators), len(expected))
	}
}

func TestDateOperators(t *testing.T) {
	expected := []string{"eq", "neq", "gt", "gte", "lt", "lte", "is_empty", "is_not_empty"}
	if len(dateOperators) != len(expected) {
		t.Errorf("dateOperators has %d items, want %d", len(dateOperators), len(expected))
	}
}

func TestBoolOperators(t *testing.T) {
	expected := []string{"eq", "neq"}
	if len(boolOperators) != len(expected) {
		t.Errorf("boolOperators has %d items, want %d", len(boolOperators), len(expected))
	}
	for _, op := range expected {
		found := false
		for _, actual := range boolOperators {
			if actual == op {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("boolOperators missing expected operator %q", op)
		}
	}
}

func TestArrayOperators(t *testing.T) {
	expected := []string{"contains", "not_contains", "is_empty", "is_not_empty"}
	if len(arrayOperators) != len(expected) {
		t.Errorf("arrayOperators has %d items, want %d", len(arrayOperators), len(expected))
	}
}

func TestUuidOperators(t *testing.T) {
	expected := []string{"eq", "neq", "is_empty", "is_not_empty"}
	if len(uuidOperators) != len(expected) {
		t.Errorf("uuidOperators has %d items, want %d", len(uuidOperators), len(expected))
	}
}

func TestSelectOperators(t *testing.T) {
	expected := []string{"eq", "neq"}
	if len(selectOperators) != len(expected) {
		t.Errorf("selectOperators has %d items, want %d", len(selectOperators), len(expected))
	}
}

func TestCompaniesMetadataSpecificFields(t *testing.T) {
	metadata := GetEntityMetadata("companies")
	if metadata == nil {
		t.Fatal("companies metadata is nil")
	}

	// Check some key fields exist with correct properties
	testCases := []struct {
		name         string
		fieldName    string
		checkLabel   string
		checkType    string
		filterable   bool
		sortable     bool
		checkOptions bool
	}{
		{
			name:       "id field",
			fieldName:  "id",
			checkLabel: "ID",
			checkType:  "uuid",
			filterable: true,
			sortable:   true,
		},
		{
			name:       "name field",
			fieldName:  "name",
			checkLabel: "Name",
			checkType:  "string",
			filterable: true,
			sortable:   true,
		},
		{
			name:       "products field",
			fieldName:  "products",
			checkLabel: "Products",
			checkType:  "multiselect",
			filterable: true,
			sortable:   true,
			// Options are fetched dynamically from /filter-options/products, not embedded in metadata
		},
		{
			name:       "churn field",
			fieldName:  "churn",
			checkLabel: "Churn",
			checkType:  "boolean",
			filterable: true,
			sortable:   true,
		},
		{
			name:       "arr field",
			fieldName:  "arr",
			checkLabel: "ARR",
			checkType:  "number",
			filterable: true,
			sortable:   true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var foundField FieldMetadata
			found := false
			for i := range metadata {
				if metadata[i].Name == tc.fieldName {
					foundField = metadata[i]
					found = true
					break
				}
			}

			if !found {
				t.Fatalf("field %q not found in metadata", tc.fieldName)
			}

			if foundField.Label != tc.checkLabel {
				t.Errorf("field %q label = %q, want %q", tc.fieldName, foundField.Label, tc.checkLabel)
			}

			if foundField.Type != tc.checkType {
				t.Errorf("field %q type = %q, want %q", tc.fieldName, foundField.Type, tc.checkType)
			}

			if foundField.Filterable != tc.filterable {
				t.Errorf("field %q filterable = %v, want %v", tc.fieldName, foundField.Filterable, tc.filterable)
			}

			if foundField.Sortable != tc.sortable {
				t.Errorf("field %q sortable = %v, want %v", tc.fieldName, foundField.Sortable, tc.sortable)
			}

			if tc.checkOptions {
				if foundField.Options == nil || len(foundField.Options) == 0 {
					t.Errorf("field %q should have options", tc.fieldName)
				}
			}
		})
	}
}

func TestSpecialFieldsHaveIsSpecialFlag(t *testing.T) {
	metadata := GetEntityMetadata("companies")
	if metadata == nil {
		t.Fatal("companies metadata is nil")
	}

	// Verify special fields exist and are marked correctly
	specialFieldsFound := make(map[string]bool)
	for _, field := range metadata {
		if field.IsSpecial {
			specialFieldsFound[field.Name] = true
			t.Logf("field %q is marked as special", field.Name)
		}
	}

	// Check products field is marked as special in companies
	if !specialFieldsFound["products"] {
		t.Error("products field should be marked as IsSpecial in companies")
	}

	// Check sentiment_risk is marked as special
	if !specialFieldsFound["sentiment_risk"] {
		t.Error("sentiment_risk field should be marked as IsSpecial in companies")
	}

	// Check csm_owner is marked as special (for multiselect)
	if !specialFieldsFound["csm_owner"] {
		t.Error("csm_owner field should be marked as IsSpecial in companies")
	}

	// Verify no product field exists anymore (replaced by products)
	for _, entityType := range []string{"companies", "end_users", "opportunities", "assets", "tasks"} {
		t.Run(entityType+"_no_product_field", func(t *testing.T) {
			metadata := GetEntityMetadata(entityType)
			if metadata == nil {
				return
			}

			for _, field := range metadata {
				if field.Name == "product" {
					t.Errorf("%s should not have a 'product' field (use 'products' or 'family_name' instead)", entityType)
					return
				}
			}
		})
	}
}
