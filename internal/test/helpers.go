package test

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/auth"
)

// TestTenantID is the tenant ID used in tests
const TestTenantID = "test-tenant"

// NewUUID creates a test UUID with the given bytes
func NewUUID(bytes [16]byte) pgtype.UUID {
	return pgtype.UUID{
		Bytes: bytes,
		Valid: true,
	}
}

// NewValidTimestamptz creates a valid pgtype.Timestamptz from a time.Time
func NewValidTimestamptz(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{
		Time:  t,
		Valid: true,
	}
}

// NewValidText creates a valid pgtype.Text from a string
func NewValidText(s string) pgtype.Text {
	return pgtype.Text{
		String: s,
		Valid:  s != "",
	}
}

// NewValidBool creates a valid pgtype.Bool
func NewValidBool(b bool) pgtype.Bool {
	return pgtype.Bool{
		Bool:  b,
		Valid: true,
	}
}

// NewValidInt4 creates a valid pgtype.Int4
func NewValidInt4(i int32) pgtype.Int4 {
	return pgtype.Int4{
		Int32: i,
		Valid: true,
	}
}

// Ptr returns a pointer to the given value
func Ptr[T any](v T) *T {
	return &v
}

// ParseTime parses a time string in RFC3339 format
func ParseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

// MustParseTime parses a time string and panics if invalid
func MustParseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

// TestLogger creates a new slog.Logger for testing, discarding output.
func TestLogger(t *testing.T) *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// NewAdminUser creates a mock admin user for testing
func NewAdminUser() *auth.User {
	return &auth.User{
		Email:   "admin@example.com",
		Name:    "Admin User",
		Picture: "http://example.com/admin.jpg",
		Role:    "admin",
	}
}

// NewNormalUser creates a mock normal user for testing
func NewNormalUser() *auth.User {
	return &auth.User{
		Email:   "user@example.com",
		Name:    "Normal User",
		Picture: "http://example.com/user.jpg",
		Role:    "user",
	}
}
