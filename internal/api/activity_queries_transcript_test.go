package api

import (
	"strings"
	"testing"
)

func TestBuildActivityLogUnionSQL_TranscriptDescriptionUsesShortSummary(t *testing.T) {
	sql := buildActivityLogUnionSQL("")

	if !strings.Contains(sql, "LEFT JOIN activity_log_transcripts alt ON alt.activity_log_id = a.id") {
		t.Fatalf("expected transcript join in SQL, got:\n%s", sql)
	}

	needle := "WHEN COALESCE(at.system_type, a.custom_field_values->>'system_type') = 'transcript'"
	if !strings.Contains(sql, needle) {
		t.Fatalf("expected SQL to contain %q, got:\n%s", needle, sql)
	}

	if !strings.Contains(sql, "THEN COALESCE(NULLIF(alt.short_summary, ''), a.content)") {
		t.Fatalf("expected transcript short summary fallback in SQL, got:\n%s", sql)
	}
}
