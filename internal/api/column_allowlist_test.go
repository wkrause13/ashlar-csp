package api

import (
	"testing"
)

func TestIsAllowedEntityColumn(t *testing.T) {
	tests := []struct {
		name       string
		entityType string
		column     string
		expected   bool
	}{
		{"companies: id", "companies", "id", true},
		{"companies: name", "companies", "name", true},
		{"companies: csm_health_score", "companies", "csm_health_score", true},
		{"opportunities: stage_name", "opportunities", "stage_name", true},
		{"opportunities: arr", "opportunities", "arr", true},
		{"end_users: email", "end_users", "email", true},
		{"end_users: first_name", "end_users", "first_name", true},
		{"assets: family_name", "assets", "family_name", true},
		{"assets: production_status", "assets", "production_status", true},
		{"tasks: status", "tasks", "status", true},
		{"tasks: due_date", "tasks", "due_date", true},
		{"invalid entity", "bad_table", "name", false},
		{"sql injection semicolon", "companies", "id; DROP TABLE", false},
		{"sql injection quote", "companies", "id'--", false},
		{"sql injection double quote", "companies", "id\"--", false},
		{"sql injection dash", "companies", "id--comment", false},
		{"companies: invalid column", "companies", "not_real", false},
		{"opportunities: invalid column", "opportunities", "fake_column", false},
		{"end_users: invalid column", "end_users", "nonexistent", false},
		{"assets: invalid column", "assets", "bad_field", false},
		{"tasks: invalid column", "tasks", "invalid_col", false},
		{"empty column", "companies", "", false},
		{"empty entity type", "", "name", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsAllowedEntityColumn(tt.entityType, tt.column)
			if result != tt.expected {
				t.Errorf("IsAllowedEntityColumn(%q, %q) = %v, want %v",
					tt.entityType, tt.column, result, tt.expected)
			}
		})
	}
}

func TestIsAllowedCompanyColumn(t *testing.T) {
	tests := []struct {
		name     string
		column   string
		expected bool
	}{
		{"valid: name", "name", true},
		{"valid: description", "description", true},
		{"valid: cs_comments", "cs_comments", true},
		{"valid: cse_owner", "cse_owner", true},
		{"valid: sync_cadence", "sync_cadence", true},
		{"valid: production_status", "production_status", true},
		{"valid: lifecycle_phase", "lifecycle_phase", true},
		{"valid: cs_top_30", "cs_top_30", true},
		{"valid: csm_health_score", "csm_health_score", true},
		{"invalid: id", "id", false},
		{"invalid: source_id", "source_id", false},
		{"invalid: created_at", "created_at", false},
		{"invalid: updated_at", "updated_at", false},
		{"invalid: sql injection attempt", "name; DROP TABLE companies;--", false},
		{"invalid: empty", "", false},
		{"invalid: random", "not_a_real_column", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsAllowedCompanyColumn(tt.column)
			if result != tt.expected {
				t.Errorf("IsAllowedCompanyColumn(%q) = %v, want %v", tt.column, result, tt.expected)
			}
		})
	}
}

func TestValidateUpdateColumns(t *testing.T) {
	tests := []struct {
		name    string
		updates map[string]interface{}
		wantErr bool
	}{
		{
			name:    "valid columns",
			updates: map[string]interface{}{"name": "Acme", "description": "Test"},
			wantErr: false,
		},
		{
			name:    "valid: single column",
			updates: map[string]interface{}{"cs_comments": "Some notes"},
			wantErr: false,
		},
		{
			name:    "invalid: id column",
			updates: map[string]interface{}{"name": "Acme", "id": "123"},
			wantErr: true,
		},
		{
			name:    "invalid: source_id column",
			updates: map[string]interface{}{"source_id": "SF123"},
			wantErr: true,
		},
		{
			name:    "sql injection attempt",
			updates: map[string]interface{}{"name; DROP TABLE--": "bad"},
			wantErr: true,
		},
		{
			name:    "empty map",
			updates: map[string]interface{}{},
			wantErr: false,
		},
		{
			name:    "nil value is allowed",
			updates: map[string]interface{}{"description": nil},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateUpdateColumns(tt.updates)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateUpdateColumns() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
