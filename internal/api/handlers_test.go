package api

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

func TestIsValidDirection(t *testing.T) {
	tests := []struct {
		name     string
		dir      string
		expected bool
	}{
		{"valid: receive", "receive", true},
		{"valid: send", "send", true},
		{"valid: bidirectional", "bidirectional", true},
		{"valid: none", "none", true},
		{"invalid: incoming", "incoming", false},
		{"invalid: outgoing", "outgoing", false},
		{"invalid: empty", "", false},
		{"invalid: Receive (case sensitive)", "Receive", false},
		{"invalid: RECEIVE (all caps)", "RECEIVE", false},
		{"invalid: random", "random", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isValidDirection(tt.dir)
			if result != tt.expected {
				t.Errorf("isValidDirection(%q) = %v, want %v", tt.dir, result, tt.expected)
			}
		})
	}
}

func TestUuidToString(t *testing.T) {
	tests := []struct {
		name     string
		u        pgtype.UUID
		expected string
	}{
		{
			name:     "invalid UUID",
			u:        pgtype.UUID{Valid: false},
			expected: "",
		},
		{
			name: "valid UUID",
			u: pgtype.UUID{
				Bytes: [16]byte{
					0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef,
					0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10,
				},
				Valid: true,
			},
			expected: "01234567-89ab-cdef-fedc-ba9876543210",
		},
		{
			name: "all zeros UUID",
			u: pgtype.UUID{
				Bytes: [16]byte{},
				Valid: true,
			},
			expected: "00000000-0000-0000-0000-000000000000",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := uuidToString(tt.u)
			if result != tt.expected {
				t.Errorf("uuidToString() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestToAPIFieldMapping(t *testing.T) {
	now := time.Now()
	description := "test description"
	sfFieldType := "string"
	localFieldType := "text"

	tests := []struct {
		name  string
		input db.FieldMapping
		check func(*testing.T, FieldMapping)
	}{
		{
			name: "all fields valid",
			input: db.FieldMapping{
				ID:             pgtype.UUID{Valid: true},
				ObjectName:     "Account",
				SfFieldName:    "Name",
				LocalFieldName: "account_name",
				Direction:      "receive",
				IsRequired:     pgtype.Bool{Bool: true, Valid: true},
				IsUpdateable:   pgtype.Bool{Bool: false, Valid: true},
				Description:    pgtype.Text{String: description, Valid: true},
				SfFieldType:    pgtype.Text{String: sfFieldType, Valid: true},
				LocalFieldType: pgtype.Text{String: localFieldType, Valid: true},
				CreatedAt:      pgtype.Timestamptz{Time: now, Valid: true},
				UpdatedAt:      pgtype.Timestamptz{Time: now, Valid: true},
			},
			check: func(t *testing.T, fm FieldMapping) {
				if fm.ObjectName != "Account" {
					t.Errorf("ObjectName = %q, want 'Account'", fm.ObjectName)
				}
				if !fm.IsRequired {
					t.Error("IsRequired should be true")
				}
				if fm.IsUpdateable {
					t.Error("IsUpdateable should be false")
				}
				if fm.Description == nil {
					t.Error("Description should not be nil")
				} else if *fm.Description != description {
					t.Errorf("Description = %q, want %q", *fm.Description, description)
				}
				if fm.SfFieldType == nil {
					t.Error("SfFieldType should not be nil")
				}
				if fm.LocalFieldType == nil {
					t.Error("LocalFieldType should not be nil")
				}
				if fm.CreatedAt == "" {
					t.Error("CreatedAt should not be empty")
				}
				if fm.UpdatedAt == "" {
					t.Error("UpdatedAt should not be empty")
				}
			},
		},
		{
			name: "minimal fields valid",
			input: db.FieldMapping{
				ID:             pgtype.UUID{Valid: true},
				ObjectName:     "Contact",
				SfFieldName:    "Email",
				LocalFieldName: "email_address",
				Direction:      "send",
				IsRequired:     pgtype.Bool{Bool: false, Valid: true},
				IsUpdateable:   pgtype.Bool{Bool: true, Valid: true},
				Description:    pgtype.Text{Valid: false},
				SfFieldType:    pgtype.Text{Valid: false},
				LocalFieldType: pgtype.Text{Valid: false},
				CreatedAt:      pgtype.Timestamptz{Valid: false},
				UpdatedAt:      pgtype.Timestamptz{Valid: false},
			},
			check: func(t *testing.T, fm FieldMapping) {
				if fm.ObjectName != "Contact" {
					t.Errorf("ObjectName = %q, want 'Contact'", fm.ObjectName)
				}
				if fm.IsRequired {
					t.Error("IsRequired should be false")
				}
				if !fm.IsUpdateable {
					t.Error("IsUpdateable should be true")
				}
				if fm.Description != nil {
					t.Error("Description should be nil")
				}
				if fm.SfFieldType != nil {
					t.Error("SfFieldType should be nil")
				}
				if fm.LocalFieldType != nil {
					t.Error("LocalFieldType should be nil")
				}
				if fm.CreatedAt != "" {
					t.Error("CreatedAt should be empty")
				}
				if fm.UpdatedAt != "" {
					t.Error("UpdatedAt should be empty")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := toAPIFieldMapping(tt.input)
			if tt.check != nil {
				tt.check(t, result)
			}
		})
	}
}

func TestObjectSummary(t *testing.T) {
	summary := ObjectSummary{
		Name:            "Account",
		FieldCount:      25,
		DirectionCounts: map[string]int64{"receive": 10, "send": 15},
	}

	if summary.Name != "Account" {
		t.Errorf("Name = %q, want 'Account'", summary.Name)
	}
	if summary.FieldCount != 25 {
		t.Errorf("FieldCount = %d, want 25", summary.FieldCount)
	}
	if len(summary.DirectionCounts) != 2 {
		t.Errorf("DirectionCounts length = %d, want 2", len(summary.DirectionCounts))
	}
}

func TestUpdateFieldRequest(t *testing.T) {
	direction := "send"
	description := "test description"

	req := UpdateFieldRequest{
		Direction:   &direction,
		Description: &description,
	}

	if req.Direction == nil {
		t.Error("Direction should not be nil")
	} else if *req.Direction != "send" {
		t.Errorf("Direction = %q, want 'send'", *req.Direction)
	}

	if req.Description == nil {
		t.Error("Description should not be nil")
	} else if *req.Description != "test description" {
		t.Errorf("Description = %q, want 'test description'", *req.Description)
	}
}

func TestDirectionRequest(t *testing.T) {
	req := DirectionRequest{
		Direction: "bidirectional",
	}

	if req.Direction != "bidirectional" {
		t.Errorf("Direction = %q, want 'bidirectional'", req.Direction)
	}
}

func TestDescriptionRequest(t *testing.T) {
	req := DescriptionRequest{
		Description: "field description",
	}

	if req.Description != "field description" {
		t.Errorf("Description = %q, want 'field description'", req.Description)
	}
}

func TestTextToPtr(t *testing.T) {
	tests := []struct {
		name     string
		input    pgtype.Text
		expected *string
	}{
		{
			name:     "valid text",
			input:    pgtype.Text{String: "hello", Valid: true},
			expected: func() *string { s := "hello"; return &s }(),
		},
		{
			name:     "invalid text",
			input:    pgtype.Text{Valid: false},
			expected: nil,
		},
		{
			name:     "empty string",
			input:    pgtype.Text{String: "", Valid: true},
			expected: func() *string { s := ""; return &s }(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := textToPtr(tt.input)
			if tt.expected == nil {
				if result != nil {
					t.Errorf("textToPtr() = %v, want nil", result)
				}
			} else if result == nil {
				t.Errorf("textToPtr() = nil, want %q", *tt.expected)
			} else if *result != *tt.expected {
				t.Errorf("textToPtr() = %q, want %q", *result, *tt.expected)
			}
		})
	}
}

func TestBoolToPtr(t *testing.T) {
	tests := []struct {
		name     string
		input    pgtype.Bool
		expected *bool
	}{
		{
			name:     "valid true",
			input:    pgtype.Bool{Bool: true, Valid: true},
			expected: func() *bool { b := true; return &b }(),
		},
		{
			name:     "valid false",
			input:    pgtype.Bool{Bool: false, Valid: true},
			expected: func() *bool { b := false; return &b }(),
		},
		{
			name:     "invalid bool",
			input:    pgtype.Bool{Valid: false},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := boolToPtr(tt.input)
			if tt.expected == nil {
				if result != nil {
					t.Errorf("boolToPtr() = %v, want nil", result)
				}
			} else if result == nil {
				t.Errorf("boolToPtr() = nil, want %v", *tt.expected)
			} else if *result != *tt.expected {
				t.Errorf("boolToPtr() = %v, want %v", *result, *tt.expected)
			}
		})
	}
}

func TestTimestampToPtr(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name  string
		input pgtype.Timestamptz
		check func(*testing.T, *string)
	}{
		{
			name:  "valid timestamp",
			input: pgtype.Timestamptz{Time: now, Valid: true},
			check: func(t *testing.T, result *string) {
				if result == nil {
					t.Error("timestampToPtr() = nil, want non-nil")
				}
			},
		},
		{
			name:  "invalid timestamp",
			input: pgtype.Timestamptz{Valid: false},
			check: func(t *testing.T, result *string) {
				if result != nil {
					t.Errorf("timestampToPtr() = %v, want nil", result)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := timestampToPtr(tt.input)
			if tt.check != nil {
				tt.check(t, result)
			}
		})
	}
}

func TestInt4ToPtr(t *testing.T) {
	tests := []struct {
		name     string
		input    pgtype.Int4
		expected *int
	}{
		{
			name:     "valid int",
			input:    pgtype.Int4{Int32: 42, Valid: true},
			expected: func() *int { i := 42; return &i }(),
		},
		{
			name:     "zero int",
			input:    pgtype.Int4{Int32: 0, Valid: true},
			expected: func() *int { i := 0; return &i }(),
		},
		{
			name:     "negative int",
			input:    pgtype.Int4{Int32: -10, Valid: true},
			expected: func() *int { i := -10; return &i }(),
		},
		{
			name:     "invalid int",
			input:    pgtype.Int4{Valid: false},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := int4ToPtr(tt.input)
			if tt.expected == nil {
				if result != nil {
					t.Errorf("int4ToPtr() = %v, want nil", result)
				}
			} else if result == nil {
				t.Errorf("int4ToPtr() = nil, want %v", *tt.expected)
			} else if *result != *tt.expected {
				t.Errorf("int4ToPtr() = %v, want %v", *result, *tt.expected)
			}
		})
	}
}

func TestNumericToFloat64Ptr(t *testing.T) {
	tests := []struct {
		name     string
		input    pgtype.Numeric
		expected *float64
	}{
		{
			name:     "valid numeric",
			input:    pgtype.Numeric{Valid: true},
			expected: func() *float64 { f := 0.0; return &f }(),
		},
		{
			name:     "invalid numeric",
			input:    pgtype.Numeric{Valid: false},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := numericToFloat64Ptr(tt.input)
			if tt.expected == nil {
				if result != nil {
					t.Errorf("numericToFloat64Ptr() = %v, want nil", result)
				}
			} else if result == nil {
				t.Errorf("numericToFloat64Ptr() = nil, want non-nil")
			}
		})
	}
}

func TestDateToStringPtr(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name  string
		input pgtype.Date
		check func(*testing.T, *string)
	}{
		{
			name:  "valid date",
			input: pgtype.Date{Time: now, Valid: true},
			check: func(t *testing.T, result *string) {
				if result == nil {
					t.Error("dateToStringPtr() = nil, want non-nil")
				} else {
					// Check format is YYYY-MM-DD
					if len(*result) != 10 {
						t.Errorf("dateToStringPtr() = %q, want format YYYY-MM-DD", *result)
					}
				}
			},
		},
		{
			name:  "invalid date",
			input: pgtype.Date{Valid: false},
			check: func(t *testing.T, result *string) {
				if result != nil {
					t.Errorf("dateToStringPtr() = %v, want nil", result)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := dateToStringPtr(tt.input)
			if tt.check != nil {
				tt.check(t, result)
			}
		})
	}
}

func TestInt4ToInt32Ptr(t *testing.T) {
	tests := []struct {
		name     string
		input    pgtype.Int4
		expected *int32
	}{
		{
			name:     "valid int",
			input:    pgtype.Int4{Int32: 42, Valid: true},
			expected: func() *int32 { i := int32(42); return &i }(),
		},
		{
			name:     "zero int",
			input:    pgtype.Int4{Int32: 0, Valid: true},
			expected: func() *int32 { i := int32(0); return &i }(),
		},
		{
			name:     "negative int",
			input:    pgtype.Int4{Int32: -10, Valid: true},
			expected: func() *int32 { i := int32(-10); return &i }(),
		},
		{
			name:     "invalid int",
			input:    pgtype.Int4{Valid: false},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := int4ToInt32Ptr(tt.input)
			if tt.expected == nil {
				if result != nil {
					t.Errorf("int4ToInt32Ptr() = %v, want nil", result)
				}
			} else if result == nil {
				t.Errorf("int4ToInt32Ptr() = nil, want %v", *tt.expected)
			} else if *result != *tt.expected {
				t.Errorf("int4ToInt32Ptr() = %v, want %v", *result, *tt.expected)
			}
		})
	}
}

func TestBoolPgtypeToPtr(t *testing.T) {
	tests := []struct {
		name     string
		input    pgtype.Bool
		expected *bool
	}{
		{
			name:     "valid true",
			input:    pgtype.Bool{Bool: true, Valid: true},
			expected: func() *bool { b := true; return &b }(),
		},
		{
			name:     "valid false",
			input:    pgtype.Bool{Bool: false, Valid: true},
			expected: func() *bool { b := false; return &b }(),
		},
		{
			name:     "invalid bool",
			input:    pgtype.Bool{Valid: false},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := boolPgtypeToPtr(tt.input)
			if tt.expected == nil {
				if result != nil {
					t.Errorf("boolPgtypeToPtr() = %v, want nil", result)
				}
			} else if result == nil {
				t.Errorf("boolPgtypeToPtr() = nil, want %v", *tt.expected)
			} else if *result != *tt.expected {
				t.Errorf("boolPgtypeToPtr() = %v, want %v", *result, *tt.expected)
			}
		})
	}
}

func TestUuidToStringPtr(t *testing.T) {
	tests := []struct {
		name     string
		input    pgtype.UUID
		expected *string
	}{
		{
			name: "valid UUID",
			input: pgtype.UUID{
				Bytes: [16]byte{
					0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef,
					0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10,
				},
				Valid: true,
			},
			expected: func() *string { s := "01234567-89ab-cdef-fedc-ba9876543210"; return &s }(),
		},
		{
			name:     "invalid UUID",
			input:    pgtype.UUID{Valid: false},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := uuidToStringPtr(tt.input)
			if tt.expected == nil {
				if result != nil {
					t.Errorf("uuidToStringPtr() = %v, want nil", result)
				}
			} else if result == nil {
				t.Errorf("uuidToStringPtr() = nil, want %q", *tt.expected)
			} else if *result != *tt.expected {
				t.Errorf("uuidToStringPtr() = %q, want %q", *result, *tt.expected)
			}
		})
	}
}

func TestUuidToPtr(t *testing.T) {
	tests := []struct {
		name     string
		input    pgtype.UUID
		expected *string
	}{
		{
			name: "valid UUID",
			input: pgtype.UUID{
				Bytes: [16]byte{
					0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef,
					0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10,
				},
				Valid: true,
			},
			expected: func() *string { s := "01234567-89ab-cdef-fedc-ba9876543210"; return &s }(),
		},
		{
			name:     "invalid UUID",
			input:    pgtype.UUID{Valid: false},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := uuidToPtr(tt.input)
			if tt.expected == nil {
				if result != nil {
					t.Errorf("uuidToPtr() = %v, want nil", result)
				}
			} else if result == nil {
				t.Errorf("uuidToPtr() = nil, want %q", *tt.expected)
			} else if *result != *tt.expected {
				t.Errorf("uuidToPtr() = %q, want %q", *result, *tt.expected)
			}
		})
	}
}

func TestPtrToText(t *testing.T) {
	tests := []struct {
		name     string
		input    *string
		expected pgtype.Text
	}{
		{
			name:     "valid string pointer",
			input:    func() *string { s := "hello"; return &s }(),
			expected: pgtype.Text{String: "hello", Valid: true},
		},
		{
			name:     "nil pointer",
			input:    nil,
			expected: pgtype.Text{Valid: false},
		},
		{
			name:     "empty string pointer",
			input:    func() *string { s := ""; return &s }(),
			expected: pgtype.Text{String: "", Valid: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ptrToText(tt.input)
			if result.Valid != tt.expected.Valid {
				t.Errorf("ptrToText() Valid = %v, want %v", result.Valid, tt.expected.Valid)
			}
			if result.Valid && result.String != tt.expected.String {
				t.Errorf("ptrToText() String = %q, want %q", result.String, tt.expected.String)
			}
		})
	}
}
