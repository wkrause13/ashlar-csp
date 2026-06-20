// Package contacts provides utilities for normalizing person/contact data
// pulled from heterogeneous sources (Gong participants, calendar attendees,
// email signatures) before it is written to Salesforce or end_users.
package contacts

import (
	"regexp"
	"strings"
)

// parenthetical strips bracketed suffixes like "(Vendor - CR Tres Rios)" that
// some upstream systems append to display names. Salesforce caps FirstName
// at 40 chars, so these vendor tags reliably blow past the limit.
var parenthetical = regexp.MustCompile(`\s*\([^)]*\)`)

// SplitName splits a raw display name into (firstName, lastName).
//
// Handles:
//   - "Last, First"          → ("First", "Last")
//   - "First Last"           → ("First", "Last")
//   - "First Middle Last"    → ("First Middle", "Last")
//   - "Solo"                 → ("", "Solo")  (single name → lastName, FirstName empty)
//   - parenthetical suffixes → stripped before splitting
//   - leading/trailing dots and whitespace → stripped
//
// Returns ("", "") for empty / whitespace-only input.
func SplitName(raw string) (firstName, lastName string) {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, ".")
	s = strings.TrimSpace(parenthetical.ReplaceAllString(s, ""))
	if s == "" {
		return "", ""
	}

	if last, first, ok := strings.Cut(s, ","); ok {
		return strings.TrimSpace(first), strings.TrimSpace(last)
	}

	parts := strings.Fields(s)
	switch len(parts) {
	case 0:
		return "", ""
	case 1:
		return "", parts[0]
	default:
		return strings.Join(parts[:len(parts)-1], " "), parts[len(parts)-1]
	}
}
