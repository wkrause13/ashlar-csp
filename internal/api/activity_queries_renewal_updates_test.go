package api

import (
	"strings"
	"testing"
)

func TestBuildActivityLogUnionSQL_RenewalUpdatesUseFixedLastActivityAt(t *testing.T) {
	sql := buildActivityLogUnionSQL("")
	needle := "WHEN a.custom_field_values->>'system_type' = 'renewal_update' THEN a.activity_date"
	if !strings.Contains(sql, needle) {
		t.Fatalf("expected SQL to contain %q, got:\n%s", needle, sql)
	}
}
