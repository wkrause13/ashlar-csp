// Package pgutil provides utilities for converting between Go types and pgtype types.
package pgutil

import (
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// =============================================================================
// FROM pgtype TO Go types (for API responses)
// =============================================================================

// UUIDToString converts a pgtype.UUID to a formatted string.
// Returns empty string if the UUID is not valid.
func UUIDToString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", u.Bytes[0:4], u.Bytes[4:6], u.Bytes[6:8], u.Bytes[8:10], u.Bytes[10:16])
}

// UUIDToPtr converts a pgtype.UUID to a *string.
// Returns nil if the UUID is not valid.
func UUIDToPtr(u pgtype.UUID) *string {
	if !u.Valid {
		return nil
	}
	s := UUIDToString(u)
	return &s
}

// TextToPtr converts a pgtype.Text to a *string.
// Returns nil if the Text is not valid.
func TextToPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

// BoolToPtr converts a pgtype.Bool to a *bool.
// Returns nil if the Bool is not valid.
func BoolToPtr(b pgtype.Bool) *bool {
	if !b.Valid {
		return nil
	}
	return &b.Bool
}

// DateToStringPtr converts a pgtype.Date to a *string in YYYY-MM-DD format.
// Returns nil if the Date is not valid.
func DateToStringPtr(d pgtype.Date) *string {
	if !d.Valid {
		return nil
	}
	s := d.Time.Format("2006-01-02")
	return &s
}

// TimestampToPtr converts a pgtype.Timestamptz to a *string in RFC3339 format.
// Returns nil if the Timestamp is not valid.
func TimestampToPtr(t pgtype.Timestamptz) *string {
	if !t.Valid {
		return nil
	}
	s := t.Time.Format(time.RFC3339)
	return &s
}

// Int4ToPtr converts a pgtype.Int4 to a *int.
// Returns nil if the Int4 is not valid.
func Int4ToPtr(i pgtype.Int4) *int {
	if !i.Valid {
		return nil
	}
	v := int(i.Int32)
	return &v
}

// Int4ToInt32Ptr converts a pgtype.Int4 to a *int32.
// Returns nil if the Int4 is not valid.
func Int4ToInt32Ptr(i pgtype.Int4) *int32 {
	if !i.Valid {
		return nil
	}
	return &i.Int32
}

// NumericToFloat64Ptr converts a pgtype.Numeric to a *float64.
// Returns nil if the Numeric is not valid.
func NumericToFloat64Ptr(n pgtype.Numeric) *float64 {
	if !n.Valid {
		return nil
	}
	f, _ := n.Float64Value()
	return &f.Float64
}

// =============================================================================
// FROM Go types TO pgtype (for database inserts)
// =============================================================================

// ToText converts a *string to a pgtype.Text.
// Returns an invalid Text if the pointer is nil.
func ToText(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{Valid: false}
	}
	return pgtype.Text{String: *s, Valid: true}
}

// ToBool converts a *bool to a pgtype.Bool.
// Returns an invalid Bool if the pointer is nil.
func ToBool(b *bool) pgtype.Bool {
	if b == nil {
		return pgtype.Bool{Valid: false}
	}
	return pgtype.Bool{Bool: *b, Valid: true}
}

// ToTimestamptz converts a *time.Time to a pgtype.Timestamptz.
// Returns an invalid Timestamptz if the pointer is nil.
func ToTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{Valid: false}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

// ToDate converts a *time.Time to a pgtype.Date.
// Returns an invalid Date if the pointer is nil.
func ToDate(t *time.Time) pgtype.Date {
	if t == nil {
		return pgtype.Date{Valid: false}
	}
	return pgtype.Date{Time: *t, Valid: true}
}

// ToNumeric converts a *float64 to a pgtype.Numeric.
// Returns an invalid Numeric if the pointer is nil.
func ToNumeric(f *float64) pgtype.Numeric {
	if f == nil {
		return pgtype.Numeric{Valid: false}
	}
	var n pgtype.Numeric
	_ = n.Scan(fmt.Sprintf("%f", *f))
	return n
}

// ToInt4 converts a *float64 to a pgtype.Int4.
// This is useful for Salesforce which returns integers as floats.
// Returns an invalid Int4 if the pointer is nil.
func ToInt4(f *float64) pgtype.Int4 {
	if f == nil {
		return pgtype.Int4{Valid: false}
	}
	return pgtype.Int4{Int32: int32(*f), Valid: true}
}
