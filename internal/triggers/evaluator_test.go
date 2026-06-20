package triggers

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/solo-io/customer360/internal/test"
)

func TestTreeEvaluator_EvaluateConditions(t *testing.T) {
	logger := test.TestLogger(t)

	tests := []struct {
		name       string
		conditions []Condition
		entity     Entity
		want       bool
		wantErr    bool
	}{
		{
			name:       "no conditions returns error",
			conditions: []Condition{},
			entity:     Entity{ID: uuid.New(), Type: EntityTypeCompany, Data: map[string]interface{}{}},
			wantErr:    true,
		},
		{
			name: "single matching condition",
			conditions: []Condition{
				{
					ID:     uuid.New(),
					Type:   ConditionTypeFieldEquals,
					Config: mustMarshalJSON(FieldEqualsConfig{Field: "status", Value: "active"}),
				},
			},
			entity: Entity{
				ID:   uuid.New(),
				Type: EntityTypeCompany,
				Data: map[string]interface{}{"status": "active"},
			},
			want: true,
		},
		{
			name: "single non-matching condition",
			conditions: []Condition{
				{
					ID:     uuid.New(),
					Type:   ConditionTypeFieldEquals,
					Config: mustMarshalJSON(FieldEqualsConfig{Field: "status", Value: "active"}),
				},
			},
			entity: Entity{
				ID:   uuid.New(),
				Type: EntityTypeCompany,
				Data: map[string]interface{}{"status": "inactive"},
			},
			want: false,
		},
		{
			name: "AND condition with all matching",
			conditions: []Condition{
				{
					ID:   uuid.New(),
					Type: ConditionTypeAnd,
					Children: []Condition{
						{
							ID:     uuid.New(),
							Type:   ConditionTypeFieldEquals,
							Config: mustMarshalJSON(FieldEqualsConfig{Field: "status", Value: "active"}),
						},
						{
							ID:     uuid.New(),
							Type:   ConditionTypeFieldEquals,
							Config: mustMarshalJSON(FieldEqualsConfig{Field: "tier", Value: "premium"}),
						},
					},
				},
			},
			entity: Entity{
				ID:   uuid.New(),
				Type: EntityTypeCompany,
				Data: map[string]interface{}{"status": "active", "tier": "premium"},
			},
			want: true,
		},
		{
			name: "AND condition with one not matching",
			conditions: []Condition{
				{
					ID:   uuid.New(),
					Type: ConditionTypeAnd,
					Children: []Condition{
						{
							ID:     uuid.New(),
							Type:   ConditionTypeFieldEquals,
							Config: mustMarshalJSON(FieldEqualsConfig{Field: "status", Value: "active"}),
						},
						{
							ID:     uuid.New(),
							Type:   ConditionTypeFieldEquals,
							Config: mustMarshalJSON(FieldEqualsConfig{Field: "tier", Value: "premium"}),
						},
					},
				},
			},
			entity: Entity{
				ID:   uuid.New(),
				Type: EntityTypeCompany,
				Data: map[string]interface{}{"status": "active", "tier": "basic"},
			},
			want: false,
		},
		{
			name: "OR condition with one matching",
			conditions: []Condition{
				{
					ID:   uuid.New(),
					Type: ConditionTypeOr,
					Children: []Condition{
						{
							ID:     uuid.New(),
							Type:   ConditionTypeFieldEquals,
							Config: mustMarshalJSON(FieldEqualsConfig{Field: "status", Value: "active"}),
						},
						{
							ID:     uuid.New(),
							Type:   ConditionTypeFieldEquals,
							Config: mustMarshalJSON(FieldEqualsConfig{Field: "tier", Value: "premium"}),
						},
					},
				},
			},
			entity: Entity{
				ID:   uuid.New(),
				Type: EntityTypeCompany,
				Data: map[string]interface{}{"status": "inactive", "tier": "premium"},
			},
			want: true,
		},
		{
			name: "OR condition with none matching",
			conditions: []Condition{
				{
					ID:   uuid.New(),
					Type: ConditionTypeOr,
					Children: []Condition{
						{
							ID:     uuid.New(),
							Type:   ConditionTypeFieldEquals,
							Config: mustMarshalJSON(FieldEqualsConfig{Field: "status", Value: "active"}),
						},
						{
							ID:     uuid.New(),
							Type:   ConditionTypeFieldEquals,
							Config: mustMarshalJSON(FieldEqualsConfig{Field: "tier", Value: "premium"}),
						},
					},
				},
			},
			entity: Entity{
				ID:   uuid.New(),
				Type: EntityTypeCompany,
				Data: map[string]interface{}{"status": "inactive", "tier": "basic"},
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registry := NewEvaluatorRegistry(logger)
			registry.Register(&testFieldEqualsEvaluator{})

			evaluator := NewTreeEvaluator(registry, logger)
			got, err := evaluator.EvaluateConditions(context.Background(), tt.conditions, tt.entity)

			if (err != nil) != tt.wantErr {
				t.Errorf("EvaluateConditions() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("EvaluateConditions() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEvaluatorRegistry(t *testing.T) {
	logger := test.TestLogger(t)

	t.Run("register and get evaluator", func(t *testing.T) {
		registry := NewEvaluatorRegistry(logger)
		evaluator := &testFieldEqualsEvaluator{}

		registry.Register(evaluator)

		got, ok := registry.Get(ConditionTypeFieldEquals)
		if !ok {
			t.Error("Get() returned false, want true")
		}
		if got != evaluator {
			t.Error("Get() returned wrong evaluator")
		}
	})

	t.Run("get non-existent evaluator", func(t *testing.T) {
		registry := NewEvaluatorRegistry(logger)

		_, ok := registry.Get(ConditionTypeFieldEquals)
		if ok {
			t.Error("Get() returned true for non-existent evaluator")
		}
	})
}

// testFieldEqualsEvaluator is a simple evaluator for testing
type testFieldEqualsEvaluator struct{}

func (e *testFieldEqualsEvaluator) Type() ConditionType {
	return ConditionTypeFieldEquals
}

func (e *testFieldEqualsEvaluator) Evaluate(ctx context.Context, entity Entity, config json.RawMessage) (bool, error) {
	var cfg FieldEqualsConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, err
	}

	fieldValue, ok := entity.Data[cfg.Field]
	if !ok {
		return false, nil
	}

	return fieldValue == cfg.Value, nil
}

func mustMarshalJSON(v interface{}) json.RawMessage {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}
