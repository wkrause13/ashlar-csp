package salesforce

import "strings"

// MapSFTypeToPostgres maps a Salesforce field type to the corresponding PostgreSQL type.
// This mapping is used for type coercion during sync and for informational display.
func MapSFTypeToPostgres(sfType string) string {
	switch strings.ToLower(sfType) {
	// String types -> text
	case "string", "textarea", "email", "phone", "url":
		return "text"
	// Picklist types -> text (stored as string values)
	case "picklist", "multipicklist":
		return "text"
	// Reference types -> text (Salesforce IDs)
	case "id", "reference":
		return "text"
	// Integer
	case "int", "integer":
		return "integer"
	// Decimal/floating point types -> numeric
	case "double", "currency", "percent":
		return "numeric"
	// Boolean
	case "boolean":
		return "boolean"
	// Date only
	case "date":
		return "date"
	// Date+time types -> timestamptz
	case "datetime", "time":
		return "timestamptz"
	// Complex types stored as text
	case "base64", "location", "address", "anytype":
		return "text"
	// Default fallback
	default:
		return "text"
	}
}
