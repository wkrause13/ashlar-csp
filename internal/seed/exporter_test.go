package seed

import (
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestBuildInsertSQL(t *testing.T) {
	tests := []struct {
		name     string
		table    string
		columns  []string
		rows     [][]any
		contains []string
	}{
		{
			name:    "single row",
			table:   "companies",
			columns: []string{"id", "name", "website"},
			rows: [][]any{
				{"abc-123", "Acme Corp", "https://acme.com"},
			},
			contains: []string{
				"INSERT INTO companies",
				"id, name, website",
				"'abc-123'",
				"'Acme Corp'",
				"ON CONFLICT DO NOTHING",
			},
		},
		{
			name:    "nil values become NULL",
			table:   "end_users",
			columns: []string{"id", "email", "phone"},
			rows: [][]any{
				{"user-1", "test@example.com", nil},
			},
			contains: []string{
				"INSERT INTO end_users",
				"NULL",
				"ON CONFLICT DO NOTHING",
			},
		},
		{
			name:    "multiple rows",
			table:   "tasks",
			columns: []string{"id", "status"},
			rows: [][]any{
				{"t1", "open"},
				{"t2", "closed"},
			},
			contains: []string{
				"INSERT INTO tasks",
				"'t1'",
				"'t2'",
				"ON CONFLICT DO NOTHING",
			},
		},
		{
			name:     "empty rows returns empty string",
			table:    "companies",
			columns:  []string{"id"},
			rows:     [][]any{},
			contains: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := buildInsertSQL(tt.table, tt.columns, tt.rows)
			if len(tt.rows) == 0 {
				if result != "" {
					t.Errorf("expected empty string for empty rows, got %q", result)
				}
				return
			}
			for _, s := range tt.contains {
				if !strings.Contains(result, s) {
					t.Errorf("expected SQL to contain %q, got:\n%s", s, result)
				}
			}
		})
	}
}

func TestFormatSQLValue(t *testing.T) {
	tests := []struct {
		name     string
		input    any
		expected string
	}{
		{"nil", nil, "NULL"},
		{"string", "hello", "'hello'"},
		{"string with quote", "it's", "'it''s'"},
		{"bool true", true, "true"},
		{"bool false", false, "false"},
		{"int", 42, "42"},
		{"int64", int64(100), "100"},
		{"float64", 3.14, "3.14"},
		{"time", time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC), "'2024-01-15 10:30:00-+00:00'"},
		{"map", map[string]any{"key": "val"}, `'{"key":"val"}'::jsonb`},
		{"empty map", map[string]any{}, "'{}'::jsonb"},
		{"slice", []any{"a", "b"}, `'["a","b"]'::jsonb`},
		{"bytes", []byte{0xde, 0xad}, "'\\xdead'"},
		{"uuid bytes", [16]byte{0x55, 0x0e, 0x84, 0x00, 0xe2, 0x9b, 0x41, 0xd4, 0xa7, 0x16, 0x44, 0x66, 0x55, 0x44, 0x00, 0x00}, "'550e8400-e29b-41d4-a716-446655440000'"},
		{"pgtype numeric int", pgtype.Numeric{Int: big.NewInt(25834), Exp: 0, InfinityModifier: pgtype.Finite, Valid: true}, "25834"},
		{"pgtype numeric scaled", pgtype.Numeric{Int: big.NewInt(20000000), Exp: -6, InfinityModifier: pgtype.Finite, Valid: true}, "20.000000"},
		{"string slice", []string{"tag1", "tag2"}, "ARRAY['tag1', 'tag2']::text[]"},
		{"empty string slice", []string{}, "ARRAY[]::text[]"},
		{"string slice with quote", []string{"it's", "fine"}, "ARRAY['it''s', 'fine']::text[]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatSQLValue(tt.input)
			// For time, check it starts with the expected date portion
			if tt.name == "time" {
				if !strings.Contains(result, "2024-01-15") {
					t.Errorf("formatSQLValue(%v) = %q, expected to contain '2024-01-15'", tt.input, result)
				}
				return
			}
			if result != tt.expected {
				t.Errorf("formatSQLValue(%v) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestSelectAccountIDs(t *testing.T) {
	query := buildAccountSelectionQuery(20)

	expectedParts := []string{
		"companies",
		"account_health_status",
		"health_status",
		"ROW_NUMBER",
		"LIMIT",
		"at_risk",
		"needs_attention",
		"healthy",
		"interactions",
		"COUNT",
	}

	for _, part := range expectedParts {
		if !strings.Contains(query, part) {
			t.Errorf("expected query to contain %q, got:\n%s", part, query)
		}
	}
}

func TestMakeIDPlaceholders(t *testing.T) {
	tests := []struct {
		name     string
		ids      []string
		expected string
	}{
		{
			name:     "single id",
			ids:      []string{"abc-123"},
			expected: "'abc-123'",
		},
		{
			name:     "multiple ids",
			ids:      []string{"id-1", "id-2", "id-3"},
			expected: "'id-1', 'id-2', 'id-3'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := makeIDPlaceholders(tt.ids)
			if result != tt.expected {
				t.Errorf("makeIDPlaceholders(%v) = %q, want %q", tt.ids, result, tt.expected)
			}
		})
	}
}

func TestIsValidUUID(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		{"valid uuid", "550e8400-e29b-41d4-a716-446655440000", true},
		{"valid uuid uppercase", "550E8400-E29B-41D4-A716-446655440000", true},
		{"empty string", "", false},
		{"not a uuid", "abc-123", false},
		{"sql injection attempt", "'); DROP TABLE companies; --", false},
		{"too short", "550e8400-e29b-41d4-a716", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isValidUUID(tt.input)
			if result != tt.expected {
				t.Errorf("isValidUUID(%q) = %v, want %v", tt.input, result, tt.expected)
			}
		})
	}
}

func TestBuildTableExports_CompanyAnonymizerNullsOwnerUserID(t *testing.T) {
	e := &Exporter{anon: NewAnonymizer()}
	exports := e.buildTableExports([]string{"550e8400-e29b-41d4-a716-446655440000"})

	var company tableExport
	for _, te := range exports {
		if te.table == "companies" {
			company = te
			break
		}
	}

	if company.anonymize == nil {
		t.Fatal("expected companies anonymizer to be configured")
	}

	input := [16]byte{0x55, 0x0e, 0x84, 0x00, 0xe2, 0x9b, 0x41, 0xd4, 0xa7, 0x16, 0x44, 0x66, 0x55, 0x44, 0x00, 0x00}
	result := company.anonymize("owner_user_id", input)

	if result != nil {
		t.Fatalf("expected owner_user_id to be nulled for seed portability, got %#v", result)
	}
}

func TestBuildTableExports_CompanyAnonymizerPreservesRawType(t *testing.T) {
	e := &Exporter{anon: NewAnonymizer()}
	exports := e.buildTableExports([]string{"550e8400-e29b-41d4-a716-446655440000"})

	var company tableExport
	for _, te := range exports {
		if te.table == "companies" {
			company = te
			break
		}
	}
	if company.anonymize == nil {
		t.Fatal("expected companies anonymizer to be configured")
	}

	// raw decodes to map[string]any when scanned generically by pgx.
	input := map[string]any{
		"Type":        "Customer",
		"Name":        "Acme Corp",     // PII-ish, must be dropped
		"BillingCity": "San Francisco", // PII-ish, must be dropped
	}
	result := company.anonymize("raw", input)

	out, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("expected raw to stay a JSON object, got %#v", result)
	}
	if out["Type"] != "Customer" {
		t.Errorf("expected Type discriminator preserved, got %#v", out["Type"])
	}
	if _, leaked := out["Name"]; leaked {
		t.Error("expected non-allowlisted key Name to be dropped from raw")
	}
	if _, leaked := out["BillingCity"]; leaked {
		t.Error("expected non-allowlisted key BillingCity to be dropped from raw")
	}
	if len(out) != 1 {
		t.Errorf("expected only the Type key to survive, got %d keys: %#v", len(out), out)
	}
}

func TestBuildTableExports_InteractionChunksAnonymizerConvertsTextArrays(t *testing.T) {
	e := &Exporter{anon: NewAnonymizer()}
	exports := e.buildTableExports([]string{"550e8400-e29b-41d4-a716-446655440000"})

	var chunks tableExport
	for _, te := range exports {
		if te.table == "interaction_chunks" {
			chunks = te
			break
		}
	}

	if chunks.anonymize == nil {
		t.Fatal("expected interaction_chunks anonymizer to be configured")
	}

	for _, column := range []string{"topics", "churn_signals", "competitors_mentioned"} {
		result := chunks.anonymize(column, []any{"risk", "competitor"})

		texts, ok := result.([]string)
		if !ok {
			t.Fatalf("expected %s to convert []any to []string, got %T", column, result)
		}
		if len(texts) != 2 || texts[0] != "risk" || texts[1] != "competitor" {
			t.Fatalf("unexpected converted values for %s: %#v", column, texts)
		}

		empty := chunks.anonymize(column, []any{})
		emptyTexts, ok := empty.([]string)
		if !ok || len(emptyTexts) != 0 {
			t.Fatalf("expected empty []string for %s, got %#v", column, empty)
		}
	}
}

func TestBuildTableExports_ConvertsAllExportedTextArrayColumns(t *testing.T) {
	e := &Exporter{anon: NewAnonymizer()}
	exports := e.buildTableExports([]string{"550e8400-e29b-41d4-a716-446655440000"})

	exportByTable := make(map[string]tableExport, len(exports))
	for _, te := range exports {
		exportByTable[te.table] = te
	}

	cases := []struct {
		table  string
		column string
	}{
		{table: "interaction_chunks", column: "topics"},
		{table: "interaction_chunks", column: "churn_signals"},
		{table: "interaction_chunks", column: "competitors_mentioned"},
		{table: "zendesk_tickets", column: "tags"},
		{table: "tasks", column: "tags"},
		{table: "github_issues", column: "tags"},
		{table: "gong_calls", column: "highlights"},
	}

	for _, tc := range cases {
		t.Run(tc.table+"."+tc.column, func(t *testing.T) {
			te, ok := exportByTable[tc.table]
			if !ok || te.anonymize == nil {
				t.Fatalf("missing anonymizer for table %s", tc.table)
			}

			result := te.anonymize(tc.column, []any{"alpha", "beta"})
			texts, ok := result.([]string)
			if !ok {
				t.Fatalf("expected []string for %s.%s, got %T", tc.table, tc.column, result)
			}
			if len(texts) != 2 || texts[0] != "alpha" || texts[1] != "beta" {
				t.Fatalf("unexpected converted values for %s.%s: %#v", tc.table, tc.column, texts)
			}
		})
	}
}

func TestBuildTableExports_TasksAnonymizerNullsAssigneeID(t *testing.T) {
	e := &Exporter{anon: NewAnonymizer()}
	exports := e.buildTableExports([]string{"550e8400-e29b-41d4-a716-446655440000"})

	var tasks tableExport
	for _, te := range exports {
		if te.table == "tasks" {
			tasks = te
			break
		}
	}

	if tasks.anonymize == nil {
		t.Fatal("expected tasks anonymizer to be configured")
	}

	input := [16]byte{0x55, 0x0e, 0x84, 0x00, 0xe2, 0x9b, 0x41, 0xd4, 0xa7, 0x16, 0x44, 0x66, 0x55, 0x44, 0x00, 0x00}
	result := tasks.anonymize("assignee_id", input)

	if result != nil {
		t.Fatalf("expected assignee_id to be nulled for seed portability, got %#v", result)
	}
}
