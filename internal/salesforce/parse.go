package salesforce

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ParseString safely extracts a string from a Salesforce record field
func ParseString(record map[string]interface{}, key string) *string {
	v, ok := record[key]
	if !ok || v == nil {
		return nil
	}
	s := fmt.Sprintf("%v", v)
	return &s
}

// ParseStringValue extracts a string, returning empty string if nil
func ParseStringValue(record map[string]interface{}, key string) string {
	s := ParseString(record, key)
	if s == nil {
		return ""
	}
	return *s
}

// ParseFloat safely extracts a float from a Salesforce record field
func ParseFloat(record map[string]interface{}, key string) *float64 {
	v, ok := record[key]
	if !ok || v == nil {
		return nil
	}

	switch t := v.(type) {
	case float64:
		return &t
	case float32:
		f := float64(t)
		return &f
	case int:
		f := float64(t)
		return &f
	case int64:
		f := float64(t)
		return &f
	case string:
		if t == "" {
			return nil
		}
		f, err := strconv.ParseFloat(t, 64)
		if err != nil {
			return nil
		}
		return &f
	default:
		// Try to convert via string
		s := fmt.Sprintf("%v", v)
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil
		}
		return &f
	}
}

// ParseBool safely extracts a boolean from a Salesforce record field
func ParseBool(record map[string]interface{}, key string) *bool {
	v, ok := record[key]
	if !ok || v == nil {
		return nil
	}

	switch t := v.(type) {
	case bool:
		return &t
	case string:
		b := strings.ToLower(t) == "true" || t == "1"
		return &b
	case float64:
		b := t != 0
		return &b
	case int:
		b := t != 0
		return &b
	default:
		return nil
	}
}

// ParseBoolValue extracts a boolean, returning false if nil
func ParseBoolValue(record map[string]interface{}, key string) bool {
	b := ParseBool(record, key)
	if b == nil {
		return false
	}
	return *b
}

// SalesforceTimeFormats are the common timestamp formats used by Salesforce
var SalesforceTimeFormats = []string{
	"2006-01-02T15:04:05.000+0000",
	"2006-01-02T15:04:05.000Z",
	"2006-01-02T15:04:05.000-0700",
	"2006-01-02T15:04:05Z",
	"2006-01-02T15:04:05+0000",
	"2006-01-02T15:04:05-0700",
	"2006-01-02",
}

// ParseTime safely extracts a timestamp from a Salesforce record field
func ParseTime(record map[string]interface{}, key string) *time.Time {
	v, ok := record[key]
	if !ok || v == nil {
		return nil
	}

	s, ok := v.(string)
	if !ok {
		return nil
	}

	if s == "" {
		return nil
	}

	for _, format := range SalesforceTimeFormats {
		t, err := time.Parse(format, s)
		if err == nil {
			return &t
		}
	}

	return nil
}

// ParseDate safely extracts a date from a Salesforce record field (returns as time.Time at midnight UTC)
func ParseDate(record map[string]interface{}, key string) *time.Time {
	v, ok := record[key]
	if !ok || v == nil {
		return nil
	}

	s, ok := v.(string)
	if !ok {
		return nil
	}

	if s == "" {
		return nil
	}

	// Try date-only format first
	t, err := time.Parse("2006-01-02", s)
	if err == nil {
		return &t
	}

	// Fall back to full timestamp formats
	return ParseTime(record, key)
}

// GetID extracts the Salesforce Id field from a record
func GetID(record map[string]interface{}) string {
	return ParseStringValue(record, "Id")
}

// GetLastModifiedDate extracts the LastModifiedDate from a record
func GetLastModifiedDate(record map[string]interface{}) *time.Time {
	// Try LastModifiedDate first, then SystemModstamp
	t := ParseTime(record, "LastModifiedDate")
	if t == nil {
		t = ParseTime(record, "SystemModstamp")
	}
	return t
}
