package api

import (
	"encoding/json"
	"testing"
)

func TestIsRenewalUpdateCustomFieldValues(t *testing.T) {
	tcs := []struct {
		name string
		raw  json.RawMessage
		want bool
	}{
		{name: "nil", raw: nil, want: false},
		{name: "empty object", raw: json.RawMessage(`{}`), want: false},
		{name: "different system_type", raw: json.RawMessage(`{"system_type":"other"}`), want: false},
		{name: "renewal_update", raw: json.RawMessage(`{"system_type":"renewal_update"}`), want: true},
		{name: "invalid json", raw: json.RawMessage(`{not json`), want: false},
	}

	for _, tc := range tcs {
		t.Run(tc.name, func(t *testing.T) {
			if got := isRenewalUpdateCustomFieldValues(tc.raw); got != tc.want {
				t.Fatalf("isRenewalUpdateCustomFieldValues(%s)=%v, want %v", string(tc.raw), got, tc.want)
			}
		})
	}
}
