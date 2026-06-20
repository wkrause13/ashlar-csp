package tools

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
)

// formatUUID converts a pgtype.UUID to its string representation.
func formatUUID(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", id.Bytes[0:4], id.Bytes[4:6], id.Bytes[6:8], id.Bytes[8:10], id.Bytes[10:16])
}

// pgTextToString extracts the string value from a pgtype.Text, returning empty string if null.
func pgTextToString(t pgtype.Text) string {
	if t.Valid {
		return t.String
	}
	return ""
}

// pgTextToPtr returns a pointer to the string value of a pgtype.Text, or nil if null.
func pgTextToPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

// numericToFloat converts a pgtype.Numeric to float64, returning 0 if null.
func numericToFloat(n pgtype.Numeric) float64 {
	if !n.Valid {
		return 0
	}
	f, _ := n.Float64Value()
	return f.Float64
}

// truncateStr truncates a string to the specified maximum length, appending "..." if truncated.
func truncateStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}
