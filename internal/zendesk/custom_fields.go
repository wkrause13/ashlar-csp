package zendesk

import (
	"bytes"
	"encoding/json"
)

// MigrationRelatedFieldID is the Zendesk custom field id for the
// "migration related" checkbox set on support tickets.
const MigrationRelatedFieldID int64 = 49219970297108

// CustomField mirrors an entry in Zendesk's ticket custom_fields array.
// Value's shape depends on the field type (checkbox = bool, dropdown = string, etc.),
// so it's held as a raw message and decoded by typed helpers.
type CustomField struct {
	ID    int64           `json:"id"`
	Value json.RawMessage `json:"value"`
}

// extractCheckboxField returns the boolean value of a Zendesk checkbox field
// or nil when the field is missing, null, or not a boolean.
func extractCheckboxField(fields []CustomField, id int64) *bool {
	for _, f := range fields {
		if f.ID != id {
			continue
		}
		raw := bytes.TrimSpace(f.Value)
		if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
			return nil
		}
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			return nil
		}
		return &b
	}
	return nil
}
