package conditions

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/solo-io/customer360/internal/test"
	"github.com/solo-io/customer360/internal/triggers"
)

func TestFieldEqualsEvaluator_Evaluate(t *testing.T) {
	logger := test.TestLogger(t)
	evaluator := NewFieldEqualsEvaluator(logger)

	tests := []struct {
		name    string
		entity  triggers.Entity
		config  triggers.FieldEqualsConfig
		want    bool
		wantErr bool
	}{
		{
			name: "exact string match",
			entity: triggers.Entity{
				ID:   uuid.New(),
				Type: triggers.EntityTypeCompany,
				Data: map[string]interface{}{"status": "active"},
			},
			config: triggers.FieldEqualsConfig{Field: "status", Value: "active"},
			want:   true,
		},
		{
			name: "case insensitive match",
			entity: triggers.Entity{
				ID:   uuid.New(),
				Type: triggers.EntityTypeCompany,
				Data: map[string]interface{}{"status": "Active"},
			},
			config: triggers.FieldEqualsConfig{Field: "status", Value: "active"},
			want:   true,
		},
		{
			name: "no match",
			entity: triggers.Entity{
				ID:   uuid.New(),
				Type: triggers.EntityTypeCompany,
				Data: map[string]interface{}{"status": "inactive"},
			},
			config: triggers.FieldEqualsConfig{Field: "status", Value: "active"},
			want:   false,
		},
		{
			name: "field not found",
			entity: triggers.Entity{
				ID:   uuid.New(),
				Type: triggers.EntityTypeCompany,
				Data: map[string]interface{}{"other_field": "value"},
			},
			config: triggers.FieldEqualsConfig{Field: "status", Value: "active"},
			want:   false,
		},
		{
			name: "empty field name",
			entity: triggers.Entity{
				ID:   uuid.New(),
				Type: triggers.EntityTypeCompany,
				Data: map[string]interface{}{"status": "active"},
			},
			config: triggers.FieldEqualsConfig{Field: "", Value: "active"},
			want:   false,
		},
		{
			name: "numeric value comparison",
			entity: triggers.Entity{
				ID:   uuid.New(),
				Type: triggers.EntityTypeCompany,
				Data: map[string]interface{}{"count": 42},
			},
			config: triggers.FieldEqualsConfig{Field: "count", Value: "42"},
			want:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configBytes, err := json.Marshal(tt.config)
			if err != nil {
				t.Fatalf("Failed to marshal config: %v", err)
			}

			got, err := evaluator.Evaluate(context.Background(), tt.entity, configBytes)

			if (err != nil) != tt.wantErr {
				t.Errorf("Evaluate() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("Evaluate() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFieldEqualsEvaluator_InvalidConfig(t *testing.T) {
	logger := test.TestLogger(t)
	evaluator := NewFieldEqualsEvaluator(logger)

	entity := triggers.Entity{
		ID:   uuid.New(),
		Type: triggers.EntityTypeCompany,
		Data: map[string]interface{}{"status": "active"},
	}

	// Invalid JSON should return an error
	_, err := evaluator.Evaluate(context.Background(), entity, []byte("invalid json"))
	if err == nil {
		t.Error("Evaluate() should return error for invalid JSON config")
	}
}
