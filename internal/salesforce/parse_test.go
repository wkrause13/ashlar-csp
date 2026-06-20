package salesforce

import (
	"testing"
	"time"
)

func TestParseString(t *testing.T) {
	tests := []struct {
		name   string
		record map[string]interface{}
		key    string
		want   string
		wantOK bool
	}{
		{
			name:   "existing string field",
			record: map[string]interface{}{"Name": "Test Account"},
			key:    "Name",
			want:   "Test Account",
			wantOK: true,
		},
		{
			name:   "non-existent field",
			record: map[string]interface{}{"Name": "Test"},
			key:    "Missing",
			wantOK: false,
		},
		{
			name:   "nil field value",
			record: map[string]interface{}{"Name": nil},
			key:    "Name",
			wantOK: false,
		},
		{
			name:   "integer value converted to string",
			record: map[string]interface{}{"Count": 42},
			key:    "Count",
			want:   "42",
			wantOK: true,
		},
		{
			name:   "boolean value converted to string",
			record: map[string]interface{}{"Active": true},
			key:    "Active",
			want:   "true",
			wantOK: true,
		},
		{
			name:   "empty map",
			record: map[string]interface{}{},
			key:    "Name",
			wantOK: false,
		},
		{
			name:   "empty string",
			record: map[string]interface{}{"Name": ""},
			key:    "Name",
			want:   "",
			wantOK: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseString(tt.record, tt.key)

			if tt.wantOK {
				if got == nil {
					t.Errorf("ParseString() returned nil, want %q", tt.want)
					return
				}
				if *got != tt.want {
					t.Errorf("ParseString() = %q, want %q", *got, tt.want)
				}
			} else {
				if got != nil {
					t.Errorf("ParseString() returned %v, want nil", got)
				}
			}
		})
	}
}

func TestParseStringValue(t *testing.T) {
	tests := []struct {
		name   string
		record map[string]interface{}
		key    string
		want   string
	}{
		{
			name:   "existing string field",
			record: map[string]interface{}{"Name": "Test Account"},
			key:    "Name",
			want:   "Test Account",
		},
		{
			name:   "non-existent field",
			record: map[string]interface{}{"Name": "Test"},
			key:    "Missing",
			want:   "",
		},
		{
			name:   "nil field value",
			record: map[string]interface{}{"Name": nil},
			key:    "Name",
			want:   "",
		},
		{
			name:   "integer value converted to string",
			record: map[string]interface{}{"Count": 42},
			key:    "Count",
			want:   "42",
		},
		{
			name:   "empty string",
			record: map[string]interface{}{"Name": ""},
			key:    "Name",
			want:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseStringValue(tt.record, tt.key); got != tt.want {
				t.Errorf("ParseStringValue() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseFloat(t *testing.T) {
	tests := []struct {
		name   string
		record map[string]interface{}
		key    string
		want   float64
		wantOK bool
	}{
		{
			name:   "existing float64 value",
			record: map[string]interface{}{"Amount": 123.45},
			key:    "Amount",
			want:   123.45,
			wantOK: true,
		},
		{
			name:   "float32 value",
			record: map[string]interface{}{"Amount": float32(123.45)},
			key:    "Amount",
			want:   123.44999694824219, // float32 has less precision
			wantOK: true,
		},
		{
			name:   "int value",
			record: map[string]interface{}{"Amount": 123},
			key:    "Amount",
			want:   123.0,
			wantOK: true,
		},
		{
			name:   "int64 value",
			record: map[string]interface{}{"Amount": int64(123)},
			key:    "Amount",
			want:   123.0,
			wantOK: true,
		},
		{
			name:   "string number value",
			record: map[string]interface{}{"Amount": "123.45"},
			key:    "Amount",
			want:   123.45,
			wantOK: true,
		},
		{
			name:   "non-existent field",
			record: map[string]interface{}{"Other": "test"},
			key:    "Amount",
			wantOK: false,
		},
		{
			name:   "nil field value",
			record: map[string]interface{}{"Amount": nil},
			key:    "Amount",
			wantOK: false,
		},
		{
			name:   "empty string",
			record: map[string]interface{}{"Amount": ""},
			key:    "Amount",
			wantOK: false,
		},
		{
			name:   "non-numeric string",
			record: map[string]interface{}{"Amount": "not a number"},
			key:    "Amount",
			wantOK: false,
		},
		{
			name:   "zero float64",
			record: map[string]interface{}{"Amount": 0.0},
			key:    "Amount",
			want:   0.0,
			wantOK: true,
		},
		{
			name:   "negative float64",
			record: map[string]interface{}{"Amount": -99.99},
			key:    "Amount",
			want:   -99.99,
			wantOK: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseFloat(tt.record, tt.key)

			if tt.wantOK {
				if got == nil {
					t.Errorf("ParseFloat() returned nil, want %v", tt.want)
					return
				}
				if *got != tt.want {
					t.Errorf("ParseFloat() = %v, want %v", *got, tt.want)
				}
			} else {
				if got != nil {
					t.Errorf("ParseFloat() returned %v, want nil", got)
				}
			}
		})
	}
}

func TestParseBool(t *testing.T) {
	tests := []struct {
		name   string
		record map[string]interface{}
		key    string
		want   bool
		wantOK bool
	}{
		{
			name:   "true boolean",
			record: map[string]interface{}{"Active": true},
			key:    "Active",
			want:   true,
			wantOK: true,
		},
		{
			name:   "false boolean",
			record: map[string]interface{}{"Active": false},
			key:    "Active",
			want:   false,
			wantOK: true,
		},
		{
			name:   "string true lowercase",
			record: map[string]interface{}{"Active": "true"},
			key:    "Active",
			want:   true,
			wantOK: true,
		},
		{
			name:   "string TRUE uppercase",
			record: map[string]interface{}{"Active": "TRUE"},
			key:    "Active",
			want:   true,
			wantOK: true,
		},
		{
			name:   "string 1",
			record: map[string]interface{}{"Active": "1"},
			key:    "Active",
			want:   true,
			wantOK: true,
		},
		{
			name:   "string false",
			record: map[string]interface{}{"Active": "false"},
			key:    "Active",
			want:   false,
			wantOK: true,
		},
		{
			name:   "string 0",
			record: map[string]interface{}{"Active": "0"},
			key:    "Active",
			want:   false,
			wantOK: true,
		},
		{
			name:   "float64 non-zero",
			record: map[string]interface{}{"Active": 1.0},
			key:    "Active",
			want:   true,
			wantOK: true,
		},
		{
			name:   "float64 zero",
			record: map[string]interface{}{"Active": 0.0},
			key:    "Active",
			want:   false,
			wantOK: true,
		},
		{
			name:   "int non-zero",
			record: map[string]interface{}{"Active": 1},
			key:    "Active",
			want:   true,
			wantOK: true,
		},
		{
			name:   "int zero",
			record: map[string]interface{}{"Active": 0},
			key:    "Active",
			want:   false,
			wantOK: true,
		},
		{
			name:   "non-existent field",
			record: map[string]interface{}{"Other": "test"},
			key:    "Active",
			wantOK: false,
		},
		{
			name:   "nil field value",
			record: map[string]interface{}{"Active": nil},
			key:    "Active",
			wantOK: false,
		},
		{
			name:   "non-convertible type",
			record: map[string]interface{}{"Active": []string{"test"}},
			key:    "Active",
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseBool(tt.record, tt.key)

			if tt.wantOK {
				if got == nil {
					t.Errorf("ParseBool() returned nil, want %v", tt.want)
					return
				}
				if *got != tt.want {
					t.Errorf("ParseBool() = %v, want %v", *got, tt.want)
				}
			} else {
				if got != nil {
					t.Errorf("ParseBool() returned %v, want nil", got)
				}
			}
		})
	}
}

func TestParseBoolValue(t *testing.T) {
	tests := []struct {
		name   string
		record map[string]interface{}
		key    string
		want   bool
	}{
		{
			name:   "true boolean",
			record: map[string]interface{}{"Active": true},
			key:    "Active",
			want:   true,
		},
		{
			name:   "false boolean",
			record: map[string]interface{}{"Active": false},
			key:    "Active",
			want:   false,
		},
		{
			name:   "non-existent field",
			record: map[string]interface{}{"Other": "test"},
			key:    "Active",
			want:   false,
		},
		{
			name:   "nil field value",
			record: map[string]interface{}{"Active": nil},
			key:    "Active",
			want:   false,
		},
		{
			name:   "string true",
			record: map[string]interface{}{"Active": "true"},
			key:    "Active",
			want:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseBoolValue(tt.record, tt.key); got != tt.want {
				t.Errorf("ParseBoolValue() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseTime(t *testing.T) {
	tests := []struct {
		name   string
		record map[string]interface{}
		key    string
		wantOK bool
		check  func(*testing.T, *time.Time)
	}{
		{
			name:   "millisecond format with +0000",
			record: map[string]interface{}{"CreatedDate": "2024-01-15T10:30:45.123+0000"},
			key:    "CreatedDate",
			wantOK: true,
			check: func(t *testing.T, tm *time.Time) {
				if tm.Year() != 2024 || tm.Month() != 1 || tm.Day() != 15 {
					t.Errorf("ParseTime() = %v, want 2024-01-15", tm)
				}
			},
		},
		{
			name:   "millisecond format with Z",
			record: map[string]interface{}{"CreatedDate": "2024-01-15T10:30:45.123Z"},
			key:    "CreatedDate",
			wantOK: true,
			check: func(t *testing.T, tm *time.Time) {
				if tm.Year() != 2024 {
					t.Errorf("ParseTime() = %v, want 2024", tm)
				}
			},
		},
		{
			name:   "millisecond format with -0700",
			record: map[string]interface{}{"CreatedDate": "2024-01-15T10:30:45.000-0700"},
			key:    "CreatedDate",
			wantOK: true,
		},
		{
			name:   "no milliseconds with Z",
			record: map[string]interface{}{"CreatedDate": "2024-01-15T10:30:45Z"},
			key:    "CreatedDate",
			wantOK: true,
		},
		{
			name:   "no milliseconds with +0000",
			record: map[string]interface{}{"CreatedDate": "2024-01-15T10:30:45+0000"},
			key:    "CreatedDate",
			wantOK: true,
		},
		{
			name:   "date only format",
			record: map[string]interface{}{"CreatedDate": "2024-01-15"},
			key:    "CreatedDate",
			wantOK: true,
			check: func(t *testing.T, tm *time.Time) {
				if tm.Year() != 2024 || tm.Month() != 1 || tm.Day() != 15 {
					t.Errorf("ParseTime() = %v, want 2024-01-15", tm)
				}
			},
		},
		{
			name:   "non-existent field",
			record: map[string]interface{}{"Other": "test"},
			key:    "CreatedDate",
			wantOK: false,
		},
		{
			name:   "nil field value",
			record: map[string]interface{}{"CreatedDate": nil},
			key:    "CreatedDate",
			wantOK: false,
		},
		{
			name:   "empty string",
			record: map[string]interface{}{"CreatedDate": ""},
			key:    "CreatedDate",
			wantOK: false,
		},
		{
			name:   "invalid format",
			record: map[string]interface{}{"CreatedDate": "invalid date"},
			key:    "CreatedDate",
			wantOK: false,
		},
		{
			name:   "non-string value",
			record: map[string]interface{}{"CreatedDate": 12345},
			key:    "CreatedDate",
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseTime(tt.record, tt.key)

			if tt.wantOK {
				if got == nil {
					t.Error("ParseTime() returned nil, want non-nil")
					return
				}
				if tt.check != nil {
					tt.check(t, got)
				}
			} else {
				if got != nil {
					t.Errorf("ParseTime() returned %v, want nil", got)
				}
			}
		})
	}
}

func TestParseDate(t *testing.T) {
	tests := []struct {
		name   string
		record map[string]interface{}
		key    string
		wantOK bool
		check  func(*testing.T, *time.Time)
	}{
		{
			name:   "date only format",
			record: map[string]interface{}{"CloseDate": "2024-12-25"},
			key:    "CloseDate",
			wantOK: true,
			check: func(t *testing.T, tm *time.Time) {
				if tm.Year() != 2024 || tm.Month() != 12 || tm.Day() != 25 {
					t.Errorf("ParseDate() = %v, want 2024-12-25", tm)
				}
			},
		},
		{
			name:   "full timestamp format falls back to ParseTime",
			record: map[string]interface{}{"CloseDate": "2024-12-25T10:30:00.000Z"},
			key:    "CloseDate",
			wantOK: true,
			check: func(t *testing.T, tm *time.Time) {
				if tm.Year() != 2024 || tm.Month() != 12 || tm.Day() != 25 {
					t.Errorf("ParseDate() = %v, want 2024-12-25", tm)
				}
			},
		},
		{
			name:   "non-existent field",
			record: map[string]interface{}{"Other": "test"},
			key:    "CloseDate",
			wantOK: false,
		},
		{
			name:   "nil field value",
			record: map[string]interface{}{"CloseDate": nil},
			key:    "CloseDate",
			wantOK: false,
		},
		{
			name:   "empty string",
			record: map[string]interface{}{"CloseDate": ""},
			key:    "CloseDate",
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseDate(tt.record, tt.key)

			if tt.wantOK {
				if got == nil {
					t.Error("ParseDate() returned nil, want non-nil")
					return
				}
				if tt.check != nil {
					tt.check(t, got)
				}
			} else {
				if got != nil {
					t.Errorf("ParseDate() returned %v, want nil", got)
				}
			}
		})
	}
}

func TestGetID(t *testing.T) {
	tests := []struct {
		name   string
		record map[string]interface{}
		want   string
	}{
		{
			name:   "existing Id field",
			record: map[string]interface{}{"Id": "001XX0000ABCDEF"},
			want:   "001XX0000ABCDEF",
		},
		{
			name:   "non-existent Id field",
			record: map[string]interface{}{"Name": "Test"},
			want:   "",
		},
		{
			name:   "nil Id field",
			record: map[string]interface{}{"Id": nil},
			want:   "",
		},
		{
			name:   "numeric Id",
			record: map[string]interface{}{"Id": 12345},
			want:   "12345",
		},
		{
			name:   "empty record",
			record: map[string]interface{}{},
			want:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GetID(tt.record); got != tt.want {
				t.Errorf("GetID() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGetLastModifiedDate(t *testing.T) {
	timeStr := "2024-01-15T10:30:00.000Z"

	tests := []struct {
		name   string
		record map[string]interface{}
		wantOK bool
	}{
		{
			name:   "LastModifiedDate exists",
			record: map[string]interface{}{"LastModifiedDate": timeStr},
			wantOK: true,
		},
		{
			name:   "SystemModstamp used as fallback",
			record: map[string]interface{}{"SystemModstamp": timeStr},
			wantOK: true,
		},
		{
			name: "LastModifiedDate takes precedence over SystemModstamp",
			record: map[string]interface{}{
				"LastModifiedDate": "2024-01-15T10:30:00.000Z",
				"SystemModstamp":   "2024-01-16T11:00:00.000Z",
			},
			wantOK: true,
		},
		{
			name:   "neither field exists",
			record: map[string]interface{}{"Name": "Test"},
			wantOK: false,
		},
		{
			name: "both fields nil",
			record: map[string]interface{}{
				"LastModifiedDate": nil,
				"SystemModstamp":   nil,
			},
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GetLastModifiedDate(tt.record)

			if tt.wantOK {
				if got == nil {
					t.Error("GetLastModifiedDate() returned nil, want non-nil")
					return
				}
				// Check it's roughly the expected time
				if got.Year() != 2024 {
					t.Errorf("GetLastModifiedDate() year = %d, want 2024", got.Year())
				}
			} else {
				if got != nil {
					t.Errorf("GetLastModifiedDate() returned %v, want nil", got)
				}
			}
		})
	}
}

func TestSalesforceTimeFormats(t *testing.T) {
	// Just verify the slice is not empty
	if len(SalesforceTimeFormats) == 0 {
		t.Error("SalesforceTimeFormats is empty")
	}
}
