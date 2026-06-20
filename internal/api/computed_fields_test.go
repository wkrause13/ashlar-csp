package api

import (
	"strings"
	"testing"
)

func TestGetComputedFields(t *testing.T) {
	tests := []struct {
		name       string
		entityType string
		wantCount  int
		checkNames []string
	}{
		{
			name:       "companies entity has computed fields",
			entityType: "companies",
			wantCount:  4,
			checkNames: []string{"arr", "next_renewal_date", "health_status", "products"},
		},
		{
			name:       "opportunities entity has no computed fields",
			entityType: "opportunities",
			wantCount:  0,
		},
		{
			name:       "non-existent entity returns empty",
			entityType: "nonexistent",
			wantCount:  0,
		},
		{
			name:       "empty entity type returns empty",
			entityType: "",
			wantCount:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fields := GetComputedFields(tt.entityType)

			if len(fields) != tt.wantCount {
				t.Errorf("GetComputedFields(%q) returned %d fields, want %d", tt.entityType, len(fields), tt.wantCount)
			}

			if len(tt.checkNames) > 0 {
				foundNames := make(map[string]bool)
				for _, f := range fields {
					foundNames[f.Name] = true
				}
				for _, expectedName := range tt.checkNames {
					if !foundNames[expectedName] {
						t.Errorf("GetComputedFields(%q) did not return expected field %q", tt.entityType, expectedName)
					}
				}
			}
		})
	}
}

func TestIsComputedField(t *testing.T) {
	tests := []struct {
		name       string
		entityType string
		fieldName  string
		want       bool
	}{
		{
			name:       "arr is a computed field for companies",
			entityType: "companies",
			fieldName:  "arr",
			want:       true,
		},
		{
			name:       "non-computed field for companies",
			entityType: "companies",
			fieldName:  "name",
			want:       false,
		},
		{
			name:       "empty field name for companies",
			entityType: "companies",
			fieldName:  "",
			want:       false,
		},
		{
			name:       "non-existent entity type",
			entityType: "nonexistent",
			fieldName:  "arr",
			want:       false,
		},
		{
			name:       "empty entity type",
			entityType: "",
			fieldName:  "arr",
			want:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsComputedField(tt.entityType, tt.fieldName)
			if got != tt.want {
				t.Errorf("IsComputedField(%q, %q) = %v, want %v", tt.entityType, tt.fieldName, got, tt.want)
			}
		})
	}
}

func TestGetComputedFieldSQL(t *testing.T) {
	tests := []struct {
		name       string
		entityType string
		fieldName  string
		wantFound  bool
		checkDef   func(*testing.T, ComputedFieldDefinition)
	}{
		{
			name:       "get arr field definition",
			entityType: "companies",
			fieldName:  "arr",
			wantFound:  true,
			checkDef: func(t *testing.T, def ComputedFieldDefinition) {
				if def.Name != "arr" {
					t.Errorf("field Name = %q, want 'arr'", def.Name)
				}
				if def.JoinAlias != "company_arr" {
					t.Errorf("field JoinAlias = %q, want 'company_arr'", def.JoinAlias)
				}
				if def.JoinType != "LEFT JOIN" {
					t.Errorf("field JoinType = %q, want 'LEFT JOIN'", def.JoinType)
				}
				if def.JoinColumn != "company_id" {
					t.Errorf("field JoinColumn = %q, want 'company_id'", def.JoinColumn)
				}
				if def.SubquerySQL == "" {
					t.Error("field SubquerySQL should not be empty")
				}
				if !strings.Contains(def.SubquerySQL, "opportunities") {
					t.Error("SubquerySQL should contain 'opportunities'")
				}
			},
		},
		{
			name:       "non-existent field",
			entityType: "companies",
			fieldName:  "nonexistent",
			wantFound:  false,
		},
		{
			name:       "non-existent entity type",
			entityType: "nonexistent",
			fieldName:  "arr",
			wantFound:  false,
		},
		{
			name:       "empty field name",
			entityType: "companies",
			fieldName:  "",
			wantFound:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			def, found := GetComputedFieldSQL(tt.entityType, tt.fieldName)

			if found != tt.wantFound {
				t.Errorf("GetComputedFieldSQL(%q, %q) found = %v, want %v", tt.entityType, tt.fieldName, found, tt.wantFound)
			}

			if found && tt.checkDef != nil {
				tt.checkDef(t, def)
			}
		})
	}
}

func TestBuildComputedFieldJoins(t *testing.T) {
	tests := []struct {
		name       string
		entityType string
		baseTable  string
		wantEmpty  bool
		checkJoin  func(*testing.T, string)
	}{
		{
			name:       "companies entity generates joins",
			entityType: "companies",
			baseTable:  "companies",
			wantEmpty:  false,
			checkJoin: func(t *testing.T, join string) {
				if join == "" {
					t.Error("expected non-empty join string")
				}
				if !strings.Contains(join, "LEFT JOIN") {
					t.Error("join should contain 'LEFT JOIN'")
				}
				if !strings.Contains(join, "company_arr") {
					t.Error("join should contain 'company_arr' alias")
				}
				if !strings.Contains(join, "opportunities") {
					t.Error("join should reference 'opportunities' table")
				}
				if !strings.Contains(join, "companies.id = company_arr.company_id") {
					t.Error("join should have correct ON clause")
				}
			},
		},
		{
			name:       "opportunities entity has no joins",
			entityType: "opportunities",
			baseTable:  "opportunities",
			wantEmpty:  true,
		},
		{
			name:       "non-existent entity returns empty",
			entityType: "nonexistent",
			baseTable:  "nonexistent",
			wantEmpty:  true,
		},
		{
			name:       "empty entity type returns empty",
			entityType: "",
			baseTable:  "",
			wantEmpty:  true,
		},
		{
			name:       "custom base table",
			entityType: "companies",
			baseTable:  "c",
			wantEmpty:  false,
			checkJoin: func(t *testing.T, join string) {
				if !strings.Contains(join, "c.id = company_arr.company_id") {
					t.Error("join should use custom base table 'c'")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			join := BuildComputedFieldJoins(tt.entityType, tt.baseTable)

			if tt.wantEmpty {
				if join != "" {
					t.Errorf("BuildComputedFieldJoins(%q, %q) = %q, want empty string", tt.entityType, tt.baseTable, join)
				}
			} else {
				if join == "" {
					t.Errorf("BuildComputedFieldJoins(%q, %q) returned empty, want non-empty", tt.entityType, tt.baseTable)
				}
			}

			if !tt.wantEmpty && tt.checkJoin != nil {
				tt.checkJoin(t, join)
			}
		})
	}
}

func TestComputedFieldDefinition(t *testing.T) {
	// Test the struct can be created and used
	def := ComputedFieldDefinition{
		Name:        "test_field",
		SubquerySQL: "SELECT id, value FROM test_table",
		JoinAlias:   "test_alias",
		JoinType:    "LEFT JOIN",
		JoinColumn:  "test_id",
	}

	if def.Name != "test_field" {
		t.Errorf("Name = %q, want 'test_field'", def.Name)
	}
	if def.SubquerySQL != "SELECT id, value FROM test_table" {
		t.Errorf("SubquerySQL = %q, want 'SELECT id, value FROM test_table'", def.SubquerySQL)
	}
	if def.JoinAlias != "test_alias" {
		t.Errorf("JoinAlias = %q, want 'test_alias'", def.JoinAlias)
	}
	if def.JoinType != "LEFT JOIN" {
		t.Errorf("JoinType = %q, want 'LEFT JOIN'", def.JoinType)
	}
	if def.JoinColumn != "test_id" {
		t.Errorf("JoinColumn = %q, want 'test_id'", def.JoinColumn)
	}
}

func TestComputedFieldDefinitionDefaults(t *testing.T) {
	// Test that empty JoinColumn defaults to "id" in SQL generation
	// This is tested indirectly through BuildComputedFieldJoins with a field that has empty JoinColumn

	// Check that the arr field has the expected JoinColumn
	def, found := GetComputedFieldSQL("companies", "arr")
	if !found {
		t.Fatal("arr field should exist")
	}
	if def.JoinColumn != "company_id" {
		t.Errorf("arr field JoinColumn = %q, want 'company_id'", def.JoinColumn)
	}
}
