package triggers

import (
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// EntityID is an alias for uuid.UUID used by entities
type EntityID = uuid.UUID

// UUIDToPgtype converts a uuid.UUID to pgtype.UUID (exported version)
func UUIDToPgtype(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{
		Bytes: id,
		Valid: true,
	}
}

// UUIDToPgtypeOptional converts a *uuid.UUID to pgtype.UUID
func UUIDToPgtypeOptional(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{
		Bytes: *id,
		Valid: true,
	}
}

// uuidToPgtype converts a uuid.UUID to pgtype.UUID
func uuidToPgtype(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{
		Bytes: id,
		Valid: true,
	}
}

// uuidPtrToPgtype converts a *uuid.UUID to pgtype.UUID
func uuidPtrToPgtype(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{
		Bytes: *id,
		Valid: true,
	}
}

// pgtypeToUUID converts a pgtype.UUID to uuid.UUID
func pgtypeToUUID(id pgtype.UUID) uuid.UUID {
	if !id.Valid {
		return uuid.Nil
	}
	return id.Bytes
}

// pgtypeToUUIDPtr converts a pgtype.UUID to *uuid.UUID
func pgtypeToUUIDPtr(id pgtype.UUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	uid := uuid.UUID(id.Bytes)
	return &uid
}

// textToPgtype converts a string to pgtype.Text
func textToPgtype(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

// pgtypeToString converts a pgtype.Text to string
func pgtypeToString(t pgtype.Text) string {
	if !t.Valid {
		return ""
	}
	return t.String
}

// pgtypeToStringPtr converts a pgtype.Text to *string
func pgtypeToStringPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

// pgtypeNumericToFloat converts a pgtype.Numeric to float64
func pgtypeNumericToFloat(n pgtype.Numeric) float64 {
	if !n.Valid {
		return 0
	}
	f, _ := n.Float64Value()
	if !f.Valid {
		return 0
	}
	return f.Float64
}

// pgtypeDateToTime converts a pgtype.Date to time.Time
func pgtypeDateToTime(d pgtype.Date) (time.Time, bool) {
	if !d.Valid {
		return time.Time{}, false
	}
	return d.Time, true
}

// pgtypeTimestamptzToTime converts a pgtype.Timestamptz to time.Time
func pgtypeTimestamptzToTime(t pgtype.Timestamptz) (time.Time, bool) {
	if !t.Valid {
		return time.Time{}, false
	}
	return t.Time, true
}

// timeToPgtype converts a time.Time to pgtype.Timestamptz
func timeToPgtype(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{
		Time:  t,
		Valid: true,
	}
}
