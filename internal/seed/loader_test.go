package seed

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSQLFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "seed.sql")
	content := "INSERT INTO companies (id, name) VALUES ('test-id', 'Test Corp') ON CONFLICT DO NOTHING;"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	sql, err := LoadSQLFile(path)
	if err != nil {
		t.Fatalf("LoadSQLFile failed: %v", err)
	}
	if sql != content {
		t.Errorf("content mismatch: got %q, want %q", sql, content)
	}
}

func TestLoadSQLFileNotFound(t *testing.T) {
	_, err := LoadSQLFile("/nonexistent/path/seed.sql")
	if err == nil {
		t.Error("expected error for nonexistent file")
	}
}

func TestSplitSQLStatements(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want []string
	}{
		{
			name: "two simple statements",
			sql:  "INSERT INTO a VALUES (1);\nINSERT INTO b VALUES (2);\n",
			want: []string{"INSERT INTO a VALUES (1);", "INSERT INTO b VALUES (2);"},
		},
		{
			name: "semicolon inside string literal does not split",
			sql:  "INSERT INTO a VALUES ('x;y');\nINSERT INTO b VALUES ('z');\n",
			want: []string{"INSERT INTO a VALUES ('x;y');", "INSERT INTO b VALUES ('z');"},
		},
		{
			name: "escaped quote then terminator",
			sql:  "INSERT INTO a VALUES ('O''Brien; Inc.');\nINSERT INTO b VALUES (2);\n",
			want: []string{"INSERT INTO a VALUES ('O''Brien; Inc.');", "INSERT INTO b VALUES (2);"},
		},
		{
			name: "newline inside string literal keeps one statement",
			sql:  "INSERT INTO a VALUES ('line1\nline2; still');\n",
			want: []string{"INSERT INTO a VALUES ('line1\nline2; still');"},
		},
		{
			name: "jsonb literal containing semicolon",
			sql:  "INSERT INTO a (raw) VALUES ('{\"note\":\"a;b\"}'::jsonb);\n",
			want: []string{"INSERT INTO a (raw) VALUES ('{\"note\":\"a;b\"}'::jsonb);"},
		},
		{
			name: "comment line between statements is ignored as a boundary",
			sql:  "-- Table: a (1 rows)\nINSERT INTO a VALUES (1);\n-- Table: b (1 rows)\nINSERT INTO b VALUES (2);\n",
			want: []string{"-- Table: a (1 rows)\nINSERT INTO a VALUES (1);", "-- Table: b (1 rows)\nINSERT INTO b VALUES (2);"},
		},
		{
			name: "trailing statement without final newline",
			sql:  "INSERT INTO a VALUES (1);\nINSERT INTO b VALUES (2)",
			want: []string{"INSERT INTO a VALUES (1);", "INSERT INTO b VALUES (2)"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := splitSQLStatements(tt.sql)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d statements %#v, want %d %#v", len(got), got, len(tt.want), tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("statement %d: got %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestLoadEmbeddedSQL(t *testing.T) {
	sql, err := LoadEmbeddedSQL()
	if err != nil {
		t.Fatalf("LoadEmbeddedSQL failed: %v", err)
	}
	if sql == "" {
		t.Fatal("expected embedded seed SQL to be non-empty")
	}
}
