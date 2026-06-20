package triggers

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestQueryBuilder_FieldEquals(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	config := json.RawMessage(`{"field": "lifecycle_phase", "value": "At Risk"}`)
	cond := Condition{
		Type:   ConditionTypeFieldEquals,
		Config: config,
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedFragment := "lifecycle_phase = $1"
	if fragment != expectedFragment {
		t.Errorf("got fragment %q, want %q", fragment, expectedFragment)
	}

	if len(params) != 1 || params[0] != "At Risk" {
		t.Errorf("got params %v, want [At Risk]", params)
	}
}

func TestQueryBuilder_FieldNotEquals(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	config := json.RawMessage(`{"field": "lifecycle_phase", "value": "Churned"}`)
	cond := Condition{
		Type:   ConditionTypeFieldNotEquals,
		Config: config,
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedFragment := "lifecycle_phase != $1"
	if fragment != expectedFragment {
		t.Errorf("got fragment %q, want %q", fragment, expectedFragment)
	}

	if len(params) != 1 || params[0] != "Churned" {
		t.Errorf("got params %v, want [Churned]", params)
	}
}

func TestQueryBuilder_FieldComparison(t *testing.T) {
	tests := []struct {
		name             string
		operator         string
		value            float64
		expectedOperator string
	}{
		{"greater than", "gt", 100, ">"},
		{"greater or equal", "gte", 50, ">="},
		{"less than", "lt", 75, "<"},
		{"less or equal", "lte", 25, "<="},
		{"equal", "eq", 42, "="},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			qb := NewQueryBuilder(EntityTypeCompany)
			config := json.RawMessage(fmt.Sprintf(`{"field":"csm_health_score","operator":"%s","value":%v}`, tt.operator, tt.value))
			cond := Condition{
				Type:   ConditionTypeFieldComparison,
				Config: config,
			}

			fragment, params, err := qb.BuildCondition(&cond, 1)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			expectedFragment := fmt.Sprintf("csm_health_score %s $1", tt.expectedOperator)
			if fragment != expectedFragment {
				t.Errorf("got fragment %q, want %q", fragment, expectedFragment)
			}

			if len(params) != 1 || params[0] != tt.value {
				t.Errorf("got params %v, want [%v]", params, tt.value)
			}
		})
	}
}

func TestQueryBuilder_FieldComparison_InvalidOperator(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)
	config := json.RawMessage(`{"field": "csm_health_score", "operator": "invalid", "value": 50}`)
	cond := Condition{
		Type:   ConditionTypeFieldComparison,
		Config: config,
	}

	_, _, err := qb.BuildCondition(&cond, 1)
	if err == nil {
		t.Error("expected error for invalid operator")
	}
	if !strings.Contains(err.Error(), "unsupported operator") {
		t.Errorf("expected 'unsupported operator' in error, got: %v", err)
	}
}

func TestQueryBuilder_FieldComparison_MissingField(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)
	config := json.RawMessage(`{"operator": "gt", "value": 50}`)
	cond := Condition{
		Type:   ConditionTypeFieldComparison,
		Config: config,
	}

	_, _, err := qb.BuildCondition(&cond, 1)
	if err == nil {
		t.Error("expected error for missing field")
	}
	if !strings.Contains(err.Error(), "field is required") {
		t.Errorf("expected 'field is required' in error, got: %v", err)
	}
}

func TestQueryBuilder_FieldComparison_InvalidFieldName(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)
	config := json.RawMessage(`{"field": "invalid;field", "operator": "gt", "value": 50}`)
	cond := Condition{
		Type:   ConditionTypeFieldComparison,
		Config: config,
	}

	_, _, err := qb.BuildCondition(&cond, 1)
	if err == nil {
		t.Error("expected error for invalid field name")
	}
	if !strings.Contains(err.Error(), "invalid field name") {
		t.Errorf("expected 'invalid field name' in error, got: %v", err)
	}
}

func TestQueryBuilder_TimeBeforeDate(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	config := json.RawMessage(`{"field": "next_renewal_date", "days": 30}`)
	cond := Condition{
		Type:   ConditionTypeTimeBeforeDate,
		Config: config,
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// time_before_date: field is within N days from now (field <= NOW() + INTERVAL 'N days')
	// AND field > NOW() (hasn't passed yet)
	expectedFragment := "(next_renewal_date <= NOW() + INTERVAL '30 days' AND next_renewal_date > NOW())"
	if fragment != expectedFragment {
		t.Errorf("got fragment %q, want %q", fragment, expectedFragment)
	}

	if len(params) != 0 {
		t.Errorf("expected no params for time_before_date, got %v", params)
	}
}

func TestQueryBuilder_TimeAfterDate(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	config := json.RawMessage(`{"field": "last_contact_date", "days": 90}`)
	cond := Condition{
		Type:   ConditionTypeTimeAfterDate,
		Config: config,
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// time_after_date: field was more than N days ago (field <= NOW() - INTERVAL 'N days')
	expectedFragment := "last_contact_date <= NOW() - INTERVAL '90 days'"
	if fragment != expectedFragment {
		t.Errorf("got fragment %q, want %q", fragment, expectedFragment)
	}

	if len(params) != 0 {
		t.Errorf("expected no params for time_after_date, got %v", params)
	}
}

func TestQueryBuilder_TimeInStage(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	config := json.RawMessage(`{"stage_field": "lifecycle_phase", "stage_value": "Onboarding", "days_threshold": 45}`)
	cond := Condition{
		Type:   ConditionTypeTimeInStage,
		Config: config,
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// time_in_stage: stage equals value AND updated_at is more than N days ago
	expectedFragment := "(lifecycle_phase = $1 AND updated_at <= NOW() - INTERVAL '45 days')"
	if fragment != expectedFragment {
		t.Errorf("got fragment %q, want %q", fragment, expectedFragment)
	}

	if len(params) != 1 || params[0] != "Onboarding" {
		t.Errorf("got params %v, want [Onboarding]", params)
	}
}

func TestQueryBuilder_TimeBeforeDate_NegativeDays(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	config := json.RawMessage(`{"field": "next_renewal_date", "days": -30}`)
	cond := Condition{
		Type:   ConditionTypeTimeBeforeDate,
		Config: config,
	}

	_, _, err := qb.BuildCondition(&cond, 1)
	if err == nil {
		t.Fatal("expected error for negative days")
	}

	expectedErr := "time_before_date: days must be non-negative, got -30"
	if err.Error() != expectedErr {
		t.Errorf("got error %q, want %q", err.Error(), expectedErr)
	}
}

func TestQueryBuilder_TimeAfterDate_NegativeDays(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	config := json.RawMessage(`{"field": "contract_start_date", "days": -15}`)
	cond := Condition{
		Type:   ConditionTypeTimeAfterDate,
		Config: config,
	}

	_, _, err := qb.BuildCondition(&cond, 1)
	if err == nil {
		t.Fatal("expected error for negative days")
	}

	expectedErr := "time_after_date: days must be non-negative, got -15"
	if err.Error() != expectedErr {
		t.Errorf("got error %q, want %q", err.Error(), expectedErr)
	}
}

func TestQueryBuilder_TimeInStage_NegativeDays(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	config := json.RawMessage(`{"stage_field": "lifecycle_phase", "stage_value": "Onboarding", "days_threshold": -7}`)
	cond := Condition{
		Type:   ConditionTypeTimeInStage,
		Config: config,
	}

	_, _, err := qb.BuildCondition(&cond, 1)
	if err == nil {
		t.Fatal("expected error for negative days_threshold")
	}

	expectedErr := "time_in_stage: days_threshold must be non-negative, got -7"
	if err.Error() != expectedErr {
		t.Errorf("got error %q, want %q", err.Error(), expectedErr)
	}
}

func TestQueryBuilder_AndCondition(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	cond := Condition{
		Type: ConditionTypeAnd,
		Children: []Condition{
			{
				Type:   ConditionTypeFieldEquals,
				Config: json.RawMessage(`{"field": "lifecycle_phase", "value": "At Risk"}`),
			},
			{
				Type:   ConditionTypeTimeBeforeDate,
				Config: json.RawMessage(`{"field": "next_renewal_date", "days": 30}`),
			},
		},
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := "(lifecycle_phase = $1 AND (next_renewal_date <= NOW() + INTERVAL '30 days' AND next_renewal_date > NOW()))"
	if fragment != expected {
		t.Errorf("got %q, want %q", fragment, expected)
	}

	if len(params) != 1 || params[0] != "At Risk" {
		t.Errorf("got params %v, want [At Risk]", params)
	}
}

func TestQueryBuilder_OrCondition(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	cond := Condition{
		Type: ConditionTypeOr,
		Children: []Condition{
			{
				Type:   ConditionTypeFieldEquals,
				Config: json.RawMessage(`{"field": "lifecycle_phase", "value": "At Risk"}`),
			},
			{
				Type:   ConditionTypeFieldEquals,
				Config: json.RawMessage(`{"field": "lifecycle_phase", "value": "Churned"}`),
			},
		},
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := "(lifecycle_phase = $1 OR lifecycle_phase = $2)"
	if fragment != expected {
		t.Errorf("got %q, want %q", fragment, expected)
	}

	if len(params) != 2 || params[0] != "At Risk" || params[1] != "Churned" {
		t.Errorf("got params %v, want [At Risk, Churned]", params)
	}
}

func TestQueryBuilder_NestedConditions(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	// (A AND B) OR C
	cond := Condition{
		Type: ConditionTypeOr,
		Children: []Condition{
			{
				Type: ConditionTypeAnd,
				Children: []Condition{
					{
						Type:   ConditionTypeFieldEquals,
						Config: json.RawMessage(`{"field": "lifecycle_phase", "value": "Active"}`),
					},
					{
						Type:   ConditionTypeFieldEquals,
						Config: json.RawMessage(`{"field": "region", "value": "EMEA"}`),
					},
				},
			},
			{
				Type:   ConditionTypeFieldEquals,
				Config: json.RawMessage(`{"field": "cs_top_30", "value": true}`),
			},
		},
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := "((lifecycle_phase = $1 AND region = $2) OR cs_top_30 = $3)"
	if fragment != expected {
		t.Errorf("got %q, want %q", fragment, expected)
	}

	if len(params) != 3 {
		t.Errorf("expected 3 params, got %d: %v", len(params), params)
	}
}

func TestQueryBuilder_SentimentThreshold(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	config := json.RawMessage(`{"operator": "lte", "value": -0.5}`)
	cond := Condition{
		Type:   ConditionTypeSentimentThreshold,
		Config: config,
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should generate a subquery joining to interactions table
	if !strings.Contains(fragment, "EXISTS") {
		t.Errorf("expected EXISTS subquery, got %q", fragment)
	}
	if !strings.Contains(fragment, "interactions") {
		t.Errorf("expected interactions table reference, got %q", fragment)
	}
	if !strings.Contains(fragment, "sentiment") {
		t.Errorf("expected sentiment field reference, got %q", fragment)
	}
	// Params should contain the threshold value
	if len(params) != 1 {
		t.Errorf("expected 1 param, got %d", len(params))
	}
}

func TestQueryBuilder_SeverityThreshold(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	config := json.RawMessage(`{"operator": "gte", "value": 0.8}`)
	cond := Condition{
		Type:   ConditionTypeSeverityThreshold,
		Config: config,
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should generate a subquery querying interaction_chunks for severity_score
	if !strings.Contains(fragment, "EXISTS") {
		t.Errorf("expected EXISTS subquery, got %q", fragment)
	}
	if !strings.Contains(fragment, "interaction_chunks") {
		t.Errorf("expected interaction_chunks table reference, got %q", fragment)
	}
	if !strings.Contains(fragment, "severity_score") {
		t.Errorf("expected severity_score field reference, got %q", fragment)
	}
	// Params should contain the threshold value
	if len(params) != 1 {
		t.Errorf("expected 1 param, got %d", len(params))
	}
}

func TestQueryBuilder_AffectThreshold(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	config := json.RawMessage(`{"operator": "gte", "value": 0.7}`)
	cond := Condition{
		Type:   ConditionTypeAffectThreshold,
		Config: config,
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should generate a subquery querying interaction_chunks for affect_strength
	if !strings.Contains(fragment, "EXISTS") {
		t.Errorf("expected EXISTS subquery, got %q", fragment)
	}
	if !strings.Contains(fragment, "interaction_chunks") {
		t.Errorf("expected interaction_chunks table reference, got %q", fragment)
	}
	if !strings.Contains(fragment, "affect_strength") {
		t.Errorf("expected affect_strength field reference, got %q", fragment)
	}
	// Params should contain the threshold value
	if len(params) != 1 {
		t.Errorf("expected 1 param, got %d", len(params))
	}
}

func TestQueryBuilder_BuildQuery_Company(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	cond := Condition{
		Type:   ConditionTypeFieldEquals,
		Config: json.RawMessage(`{"field": "lifecycle_phase", "value": "At Risk"}`),
	}

	query, params, err := qb.BuildQuery(&cond, "trigger-uuid")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Check for SELECT clause
	if !strings.Contains(query, "SELECT c.* FROM companies c") {
		t.Errorf("query missing SELECT: %s", query)
	}

	// Check for condition in WHERE clause
	if !strings.Contains(query, "lifecycle_phase = $1") {
		t.Errorf("query missing condition: %s", query)
	}

	// Check for deleted_at IS NULL filter
	if !strings.Contains(query, "deleted_at IS NULL") {
		t.Errorf("query missing deleted_at filter: %s", query)
	}

	// Params should include condition value
	if len(params) != 1 {
		t.Errorf("expected 1 param, got %d: %v", len(params), params)
	}
	if params[0] != "At Risk" {
		t.Errorf("expected param to be 'At Risk', got %v", params[0])
	}
}

func TestBuildQuery_DoesNotExcludePreviouslyMatchedEntities(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	cond := Condition{
		Type:   ConditionTypeFieldEquals,
		Config: json.RawMessage(`{"field": "lifecycle_phase", "value": "At Risk"}`),
	}

	query, _, err := qb.BuildQuery(&cond, "trigger-uuid")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Contains(query, "trigger_entity_state") {
		t.Fatalf("expected query to omit state exclusion, got: %s", query)
	}
}

func TestQueryBuilder_BuildQuery_Opportunity(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeOpportunity)

	cond := Condition{
		Type:   ConditionTypeFieldEquals,
		Config: json.RawMessage(`{"field": "stage_name", "value": "Negotiation"}`),
	}

	query, params, err := qb.BuildQuery(&cond, "trigger-uuid")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Check for SELECT clause with opportunities table
	if !strings.Contains(query, "SELECT o.* FROM opportunities o") {
		t.Errorf("query missing SELECT from opportunities: %s", query)
	}

	// Check for condition
	if !strings.Contains(query, "stage_name = $1") {
		t.Errorf("query missing condition: %s", query)
	}

	if len(params) != 1 {
		t.Errorf("expected 1 param, got %d", len(params))
	}
}

func TestQueryBuilder_BuildQuery_Interaction(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeInteraction)

	cond := Condition{
		Type:   ConditionTypeFieldEquals,
		Config: json.RawMessage(`{"field": "source_type", "value": "zendesk"}`),
	}

	query, params, err := qb.BuildQuery(&cond, "trigger-uuid")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Check for SELECT clause with interactions table
	if !strings.Contains(query, "SELECT i.* FROM interactions i") {
		t.Errorf("query missing SELECT from interactions: %s", query)
	}

	// Check for interaction-specific filters (no deleted_at, has sentiment and time window)
	if strings.Contains(query, "deleted_at IS NULL") {
		t.Errorf("interaction query should NOT have deleted_at filter: %s", query)
	}
	if !strings.Contains(query, "i.sentiment IS NOT NULL") {
		t.Errorf("interaction query should have sentiment IS NOT NULL filter: %s", query)
	}
	if !strings.Contains(query, "i.occurred_at >= NOW()") {
		t.Errorf("interaction query should have time window filter: %s", query)
	}

	if len(params) != 1 {
		t.Errorf("expected 1 param, got %d", len(params))
	}
}

func TestQueryBuilder_SentimentThreshold_Interaction(t *testing.T) {
	// For interaction triggers, sentiment conditions should query the row directly
	qb := NewQueryBuilder(EntityTypeInteraction)

	cond := Condition{
		Type:   ConditionTypeSentimentThreshold,
		Config: json.RawMessage(`{"operator": "lt", "value": -0.5}`),
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should be direct column comparison with NULL check, not EXISTS subquery
	if strings.Contains(fragment, "EXISTS") {
		t.Errorf("interaction sentiment should use direct comparison, not EXISTS: %s", fragment)
	}
	if !strings.Contains(fragment, "sentiment IS NOT NULL") {
		t.Errorf("expected NULL check, got: %s", fragment)
	}
	if !strings.Contains(fragment, "sentiment < $1") {
		t.Errorf("expected direct sentiment comparison, got: %s", fragment)
	}
	if len(params) != 1 || params[0] != -0.5 {
		t.Errorf("expected params [-0.5], got %v", params)
	}
}

func TestQueryBuilder_SeverityThreshold_Interaction(t *testing.T) {
	// For interaction triggers, severity conditions check interaction_chunks via EXISTS
	qb := NewQueryBuilder(EntityTypeInteraction)

	cond := Condition{
		Type:   ConditionTypeSeverityThreshold,
		Config: json.RawMessage(`{"operator": "gte", "value": 0.8}`),
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should use EXISTS subquery on interaction_chunks
	if !strings.Contains(fragment, "EXISTS") {
		t.Errorf("expected EXISTS subquery, got: %s", fragment)
	}
	if !strings.Contains(fragment, "interaction_chunks") {
		t.Errorf("expected interaction_chunks table reference, got: %s", fragment)
	}
	if !strings.Contains(fragment, "severity_score IS NOT NULL") {
		t.Errorf("expected NULL check on severity_score, got: %s", fragment)
	}
	if !strings.Contains(fragment, "severity_score >= $1") {
		t.Errorf("expected severity_score comparison, got: %s", fragment)
	}
	if len(params) != 1 || params[0] != 0.8 {
		t.Errorf("expected params [0.8], got %v", params)
	}
}

func TestQueryBuilder_AffectThreshold_Interaction(t *testing.T) {
	// For interaction triggers, affect conditions check interaction_chunks via EXISTS
	qb := NewQueryBuilder(EntityTypeInteraction)

	cond := Condition{
		Type:   ConditionTypeAffectThreshold,
		Config: json.RawMessage(`{"operator": "gt", "value": 0.7}`),
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should use EXISTS subquery on interaction_chunks
	if !strings.Contains(fragment, "EXISTS") {
		t.Errorf("expected EXISTS subquery, got: %s", fragment)
	}
	if !strings.Contains(fragment, "interaction_chunks") {
		t.Errorf("expected interaction_chunks table reference, got: %s", fragment)
	}
	if !strings.Contains(fragment, "affect_strength IS NOT NULL") {
		t.Errorf("expected NULL check on affect_strength, got: %s", fragment)
	}
	if !strings.Contains(fragment, "affect_strength > $1") {
		t.Errorf("expected affect_strength comparison, got: %s", fragment)
	}
	if len(params) != 1 || params[0] != 0.7 {
		t.Errorf("expected params [0.7], got %v", params)
	}
}

func TestQueryBuilder_InvalidConditionType(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	cond := Condition{
		Type:   ConditionType("invalid_type"),
		Config: json.RawMessage(`{}`),
	}

	_, _, err := qb.BuildCondition(&cond, 1)
	if err == nil {
		t.Error("expected error for invalid condition type")
	}
}

func TestQueryBuilder_EmptyAndCondition(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	cond := Condition{
		Type:     ConditionTypeAnd,
		Children: []Condition{},
	}

	_, _, err := qb.BuildCondition(&cond, 1)
	if err == nil {
		t.Error("expected error for empty AND condition")
	}
}

func TestQueryBuilder_EmptyOrCondition(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	cond := Condition{
		Type:     ConditionTypeOr,
		Children: []Condition{},
	}

	_, _, err := qb.BuildCondition(&cond, 1)
	if err == nil {
		t.Error("expected error for empty OR condition")
	}
}

func TestQueryBuilder_FieldWithNumericValue(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	config := json.RawMessage(`{"field": "csm_health_score", "value": 3}`)
	cond := Condition{
		Type:   ConditionTypeFieldEquals,
		Config: config,
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedFragment := "csm_health_score = $1"
	if fragment != expectedFragment {
		t.Errorf("got fragment %q, want %q", fragment, expectedFragment)
	}

	// JSON unmarshals numbers as float64
	if len(params) != 1 {
		t.Errorf("expected 1 param, got %d", len(params))
	}
}

func TestQueryBuilder_FieldWithBoolValue(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	config := json.RawMessage(`{"field": "cs_top_30", "value": true}`)
	cond := Condition{
		Type:   ConditionTypeFieldEquals,
		Config: config,
	}

	fragment, params, err := qb.BuildCondition(&cond, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedFragment := "cs_top_30 = $1"
	if fragment != expectedFragment {
		t.Errorf("got fragment %q, want %q", fragment, expectedFragment)
	}

	if len(params) != 1 || params[0] != true {
		t.Errorf("got params %v, want [true]", params)
	}
}

func TestQueryBuilder_ParamOffset(t *testing.T) {
	qb := NewQueryBuilder(EntityTypeCompany)

	config := json.RawMessage(`{"field": "lifecycle_phase", "value": "At Risk"}`)
	cond := Condition{
		Type:   ConditionTypeFieldEquals,
		Config: config,
	}

	// Start with offset 5
	fragment, params, err := qb.BuildCondition(&cond, 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedFragment := "lifecycle_phase = $5"
	if fragment != expectedFragment {
		t.Errorf("got fragment %q, want %q", fragment, expectedFragment)
	}

	if len(params) != 1 {
		t.Errorf("expected 1 param, got %d", len(params))
	}
}

func TestQueryBuilder_ThresholdOperators(t *testing.T) {
	tests := []struct {
		name     string
		operator string
		expected string
	}{
		{"less than or equal", "lte", "<="},
		{"greater than or equal", "gte", ">="},
		{"less than", "lt", "<"},
		{"greater than", "gt", ">"},
		{"equal", "eq", "="},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			qb := NewQueryBuilder(EntityTypeCompany)

			config := json.RawMessage(`{"operator": "` + tt.operator + `", "value": 0.5}`)
			cond := Condition{
				Type:   ConditionTypeSentimentThreshold,
				Config: config,
			}

			fragment, _, err := qb.BuildCondition(&cond, 1)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !strings.Contains(fragment, tt.expected) {
				t.Errorf("expected operator %s in fragment, got %q", tt.expected, fragment)
			}
		})
	}
}

func TestQueryBuilder_InvalidFieldName(t *testing.T) {
	tests := []struct {
		name        string
		condType    ConditionType
		config      string
		shouldError bool
	}{
		{"valid field_equals", ConditionTypeFieldEquals, `{"field": "lifecycle_phase", "value": "test"}`, false},
		{"valid field with underscore", ConditionTypeFieldEquals, `{"field": "csm_health_score", "value": 1}`, false},
		{"invalid field with semicolon", ConditionTypeFieldEquals, `{"field": "id; DROP TABLE", "value": "test"}`, true},
		{"invalid field with spaces", ConditionTypeFieldEquals, `{"field": "field name", "value": "test"}`, true},
		{"invalid field with quotes", ConditionTypeFieldEquals, `{"field": "field\"name", "value": "test"}`, true},
		{"invalid field starts with number", ConditionTypeFieldEquals, `{"field": "123field", "value": "test"}`, true},
		{"valid time_before_date", ConditionTypeTimeBeforeDate, `{"field": "next_renewal_date", "days": 30}`, false},
		{"invalid time_before_date", ConditionTypeTimeBeforeDate, `{"field": "next_renewal; --", "days": 30}`, true},
		{"valid time_in_stage", ConditionTypeTimeInStage, `{"stage_field": "lifecycle_phase", "stage_value": "At Risk", "days_threshold": 7}`, false},
		{"invalid time_in_stage", ConditionTypeTimeInStage, `{"stage_field": "stage; DROP", "stage_value": "At Risk", "days_threshold": 7}`, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			qb := NewQueryBuilder(EntityTypeCompany)
			cond := Condition{
				Type:   tt.condType,
				Config: json.RawMessage(tt.config),
			}

			_, _, err := qb.BuildCondition(&cond, 1)
			if tt.shouldError && err == nil {
				t.Error("expected error for invalid field name, got nil")
			}
			if !tt.shouldError && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}
