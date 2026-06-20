package triggers

import (
	"encoding/json"
	"testing"
)

// TestLoopDetection tests the logic for detecting circular trigger dependencies
// This tests the algorithm that would be used in handleAnalyzeLoop
func TestLoopDetection(t *testing.T) {
	tests := []struct {
		name          string
		triggers      []testTrigger
		wantHasLoops  bool
		wantLoopCount int
		wantLoopTypes []string
	}{
		{
			name:          "no triggers",
			triggers:      []testTrigger{},
			wantHasLoops:  false,
			wantLoopCount: 0,
		},
		{
			name: "no field mutations - no loops possible",
			triggers: []testTrigger{
				{
					id:         "trigger-1",
					conditions: []testCondition{{condType: "field_equals", field: "status"}},
					actions:    []testAction{{actionType: "slack_message"}},
				},
			},
			wantHasLoops:  false,
			wantLoopCount: 0,
		},
		{
			name: "self-loop: trigger watches and mutates same field",
			triggers: []testTrigger{
				{
					id:         "trigger-1",
					conditions: []testCondition{{condType: "field_changed_to", field: "status"}},
					actions:    []testAction{{actionType: "field_mutation", field: "status"}},
				},
			},
			wantHasLoops:  true,
			wantLoopCount: 1,
			wantLoopTypes: []string{"self_loop"},
		},
		{
			name: "circular dependency: A mutates X, B watches X and mutates Y, A watches Y",
			triggers: []testTrigger{
				{
					id:         "trigger-A",
					conditions: []testCondition{{condType: "field_changed_to", field: "field_y"}},
					actions:    []testAction{{actionType: "field_mutation", field: "field_x"}},
				},
				{
					id:         "trigger-B",
					conditions: []testCondition{{condType: "field_changed_to", field: "field_x"}},
					actions:    []testAction{{actionType: "field_mutation", field: "field_y"}},
				},
			},
			wantHasLoops:  true,
			wantLoopCount: 2, // Both directions detected
			wantLoopTypes: []string{"circular_dependency"},
		},
		{
			name: "no loop: independent triggers",
			triggers: []testTrigger{
				{
					id:         "trigger-1",
					conditions: []testCondition{{condType: "field_changed_to", field: "status"}},
					actions:    []testAction{{actionType: "field_mutation", field: "priority"}},
				},
				{
					id:         "trigger-2",
					conditions: []testCondition{{condType: "field_changed_to", field: "tier"}},
					actions:    []testAction{{actionType: "field_mutation", field: "discount"}},
				},
			},
			wantHasLoops:  false,
			wantLoopCount: 0,
		},
		{
			name: "chain without loop: A->B->C (no back edge)",
			triggers: []testTrigger{
				{
					id:         "trigger-A",
					conditions: []testCondition{{condType: "field_equals", field: "source"}},
					actions:    []testAction{{actionType: "field_mutation", field: "step1"}},
				},
				{
					id:         "trigger-B",
					conditions: []testCondition{{condType: "field_changed_to", field: "step1"}},
					actions:    []testAction{{actionType: "field_mutation", field: "step2"}},
				},
				{
					id:         "trigger-C",
					conditions: []testCondition{{condType: "field_changed_to", field: "step2"}},
					actions:    []testAction{{actionType: "slack_message"}},
				},
			},
			wantHasLoops:  false,
			wantLoopCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			warnings := analyzeLoops(tt.triggers)
			hasLoops := len(warnings) > 0

			if hasLoops != tt.wantHasLoops {
				t.Errorf("hasLoops = %v, want %v", hasLoops, tt.wantHasLoops)
			}

			if len(warnings) != tt.wantLoopCount {
				t.Errorf("loop count = %d, want %d; warnings: %v", len(warnings), tt.wantLoopCount, warnings)
			}

			// Check loop types if specified
			for i, wantType := range tt.wantLoopTypes {
				if i >= len(warnings) {
					break
				}
				if warnings[i]["type"] != wantType {
					t.Errorf("warning[%d] type = %v, want %v", i, warnings[i]["type"], wantType)
				}
			}
		})
	}
}

type testTrigger struct {
	id         string
	conditions []testCondition
	actions    []testAction
}

type testCondition struct {
	condType string
	field    string
}

type testAction struct {
	actionType string
	field      string
}

// analyzeLoops implements the loop detection algorithm for testing
func analyzeLoops(triggers []testTrigger) []map[string]interface{} {
	// Map: field -> triggers that mutate this field
	fieldMutators := make(map[string][]string)
	// Map: field -> triggers that watch this field
	fieldWatchers := make(map[string][]string)

	for _, t := range triggers {
		for _, a := range t.actions {
			if a.actionType == "field_mutation" && a.field != "" {
				fieldMutators[a.field] = append(fieldMutators[a.field], t.id)
			}
		}

		for _, c := range t.conditions {
			if (c.condType == "field_changed_to" || c.condType == "field_changed_from") && c.field != "" {
				fieldWatchers[c.field] = append(fieldWatchers[c.field], t.id)
			}
		}
	}

	var warnings []map[string]interface{}
	visited := make(map[string]bool)

	for field, mutators := range fieldMutators {
		watchers := fieldWatchers[field]
		for _, mutatorID := range mutators {
			for _, watcherID := range watchers {
				if mutatorID == watcherID {
					// Self-loop
					key := mutatorID + "-self-" + field
					if !visited[key] {
						visited[key] = true
						warnings = append(warnings, map[string]interface{}{
							"type":      "self_loop",
							"triggerID": mutatorID,
							"field":     field,
						})
					}
				} else {
					// Check for circular dependency
					for watcherField, watcherMutators := range fieldMutators {
						for _, wm := range watcherMutators {
							if wm == watcherID {
								for _, mw := range fieldWatchers[watcherField] {
									if mw == mutatorID {
										key := mutatorID + "-" + watcherID + "-" + field + "-" + watcherField
										if !visited[key] {
											visited[key] = true
											warnings = append(warnings, map[string]interface{}{
												"type":     "circular_dependency",
												"triggerA": mutatorID,
												"triggerB": watcherID,
												"fieldA":   field,
												"fieldB":   watcherField,
											})
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}

	return warnings
}

func TestFieldMutationConfigParsing(t *testing.T) {
	tests := []struct {
		name      string
		config    string
		wantField string
	}{
		{
			name:      "valid config",
			config:    `{"field": "status", "value": "active"}`,
			wantField: "status",
		},
		{
			name:      "empty field",
			config:    `{"field": "", "value": "active"}`,
			wantField: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cfg struct {
				Field string `json:"field"`
			}
			if err := json.Unmarshal([]byte(tt.config), &cfg); err != nil {
				t.Fatalf("Failed to parse config: %v", err)
			}
			if cfg.Field != tt.wantField {
				t.Errorf("Field = %q, want %q", cfg.Field, tt.wantField)
			}
		})
	}
}
