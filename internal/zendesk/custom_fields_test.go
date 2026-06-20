package zendesk

import (
	"encoding/json"
	"testing"
)

func TestExtractCheckboxField(t *testing.T) {
	tests := []struct {
		name     string
		fields   []CustomField
		id       int64
		wantNil  bool
		wantBool bool
	}{
		{
			name:    "field absent",
			fields:  []CustomField{{ID: 111, Value: json.RawMessage(`true`)}},
			id:      999,
			wantNil: true,
		},
		{
			name:     "checkbox true",
			fields:   []CustomField{{ID: 49219970297108, Value: json.RawMessage(`true`)}},
			id:       49219970297108,
			wantNil:  false,
			wantBool: true,
		},
		{
			name:     "checkbox false",
			fields:   []CustomField{{ID: 49219970297108, Value: json.RawMessage(`false`)}},
			id:       49219970297108,
			wantNil:  false,
			wantBool: false,
		},
		{
			name:    "checkbox null value",
			fields:  []CustomField{{ID: 49219970297108, Value: json.RawMessage(`null`)}},
			id:      49219970297108,
			wantNil: true,
		},
		{
			name:    "checkbox empty value",
			fields:  []CustomField{{ID: 49219970297108, Value: nil}},
			id:      49219970297108,
			wantNil: true,
		},
		{
			name: "match among many fields",
			fields: []CustomField{
				{ID: 111, Value: json.RawMessage(`"text"`)},
				{ID: 49219970297108, Value: json.RawMessage(`true`)},
				{ID: 222, Value: json.RawMessage(`false`)},
			},
			id:       49219970297108,
			wantNil:  false,
			wantBool: true,
		},
		{
			name:    "non-boolean value (string) treated as nil",
			fields:  []CustomField{{ID: 49219970297108, Value: json.RawMessage(`"oops"`)}},
			id:      49219970297108,
			wantNil: true,
		},
		{
			name:    "empty fields slice",
			fields:  nil,
			id:      49219970297108,
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractCheckboxField(tt.fields, tt.id)
			if tt.wantNil {
				if got != nil {
					t.Errorf("extractCheckboxField() = %v, want nil", *got)
				}
				return
			}
			if got == nil {
				t.Fatalf("extractCheckboxField() = nil, want %v", tt.wantBool)
			}
			if *got != tt.wantBool {
				t.Errorf("extractCheckboxField() = %v, want %v", *got, tt.wantBool)
			}
		})
	}
}
