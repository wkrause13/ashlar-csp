package ai

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestInsightsTools(t *testing.T) {
	tools := InsightsTools()

	if len(tools) == 0 {
		t.Fatal("InsightsTools() returned empty slice")
	}

	// Check get_portfolio_stats tool exists
	var foundPortfolioStats bool
	for _, tool := range tools {
		if tool.Name == "get_portfolio_stats" {
			foundPortfolioStats = true

			if tool.Description == "" {
				t.Error("get_portfolio_stats has empty description")
			}

			// Verify InputSchema is valid JSON
			var schema map[string]interface{}
			if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
				t.Errorf("get_portfolio_stats InputSchema is not valid JSON: %v", err)
			}

			// Check schema has required fields
			if schema["type"] != "object" {
				t.Errorf("get_portfolio_stats schema type = %v, want object", schema["type"])
			}
		}
	}

	if !foundPortfolioStats {
		t.Error("get_portfolio_stats tool not found in InsightsTools()")
	}

	// Check filter_accounts tool exists
	var foundFilterAccounts bool
	for _, tool := range tools {
		if tool.Name == "filter_accounts" {
			foundFilterAccounts = true

			if tool.Description == "" {
				t.Error("filter_accounts has empty description")
			}

			// Verify InputSchema is valid JSON
			var schema map[string]interface{}
			if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
				t.Errorf("filter_accounts InputSchema is not valid JSON: %v", err)
			}

			// Check schema has required fields
			if schema["type"] != "object" {
				t.Errorf("filter_accounts schema type = %v, want object", schema["type"])
			}

			// Check properties exist
			props, ok := schema["properties"].(map[string]interface{})
			if !ok {
				t.Error("filter_accounts schema properties missing or invalid")
			} else {
				// Verify health_status property exists
				if _, ok := props["health_status"]; !ok {
					t.Error("filter_accounts schema missing health_status property")
				}
				// Verify arr_min property exists
				if _, ok := props["arr_min"]; !ok {
					t.Error("filter_accounts schema missing arr_min property")
				}
				// Verify arr_max property exists
				if _, ok := props["arr_max"]; !ok {
					t.Error("filter_accounts schema missing arr_max property")
				}
				// Verify renewal_days property exists
				if _, ok := props["renewal_days"]; !ok {
					t.Error("filter_accounts schema missing renewal_days property")
				}
				// Verify inactive_days property exists
				if _, ok := props["inactive_days"]; !ok {
					t.Error("filter_accounts schema missing inactive_days property")
				}
			}
		}
	}

	if !foundFilterAccounts {
		t.Error("filter_accounts tool not found in InsightsTools()")
	}
}

func TestFilterAccountsTool(t *testing.T) {
	tools := InsightsTools()

	// Find filter_accounts tool
	var filterAccountsTool Tool
	foundFilterAccounts := false
	for i := range tools {
		if tools[i].Name == "filter_accounts" {
			filterAccountsTool = tools[i]
			foundFilterAccounts = true
			break
		}
	}

	if !foundFilterAccounts {
		t.Fatal("filter_accounts tool not found in InsightsTools()")
	}

	// Verify description contains key information
	desc := filterAccountsTool.Description
	if desc == "" {
		t.Error("filter_accounts has empty description")
	}

	// Check for health status values in description
	if !strings.Contains(desc, "at_risk") || !strings.Contains(desc, "needs_attention") || !strings.Contains(desc, "healthy") {
		t.Error("filter_accounts description should mention all health status values")
	}

	// Check for ARR description
	if !strings.Contains(desc, "ARR") || !strings.Contains(desc, "dollars") {
		t.Error("filter_accounts description should mention ARR in dollars")
	}

	// Verify InputSchema is valid JSON
	var schema map[string]interface{}
	if err := json.Unmarshal(filterAccountsTool.InputSchema, &schema); err != nil {
		t.Fatalf("filter_accounts InputSchema is not valid JSON: %v", err)
	}

	// Check schema has required fields
	if schema["type"] != "object" {
		t.Errorf("filter_accounts schema type = %v, want object", schema["type"])
	}

	props, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected properties to be an object")
	}

	// Verify health_status property
	healthStatus, ok := props["health_status"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected health_status property")
	}
	oneOf, ok := healthStatus["oneOf"].([]interface{})
	if !ok || len(oneOf) == 0 {
		t.Fatal("Expected health_status oneOf schema")
	}
	var hasString, hasArray bool
	for _, entry := range oneOf {
		schema, ok := entry.(map[string]interface{})
		if !ok {
			continue
		}
		switch schema["type"] {
		case "string":
			hasString = true
		case "array":
			hasArray = true
		}
	}
	if !hasString || !hasArray {
		t.Errorf("Expected health_status to allow both string and array types")
	}

	// Verify arr_min property
	arrMin, ok := props["arr_min"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected arr_min property")
	}
	if arrMin["type"] != "number" {
		t.Errorf("Expected arr_min type 'number', got %v", arrMin["type"])
	}

	// Verify arr_max property
	arrMax, ok := props["arr_max"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected arr_max property")
	}
	if arrMax["type"] != "number" {
		t.Errorf("Expected arr_max type 'number', got %v", arrMax["type"])
	}

	// Verify no required parameters (all filters are optional)
	required, ok := schema["required"].([]interface{})
	if ok && len(required) > 0 {
		t.Errorf("Expected no required parameters, got %v", required)
	}
}

func TestSearchPortfolioInteractionsTool(t *testing.T) {
	tools := InsightsTools()

	// Find search_portfolio_interactions tool
	var searchTool Tool
	foundSearchTool := false
	for i := range tools {
		if tools[i].Name == "search_portfolio_interactions" {
			searchTool = tools[i]
			foundSearchTool = true
			break
		}
	}

	if !foundSearchTool {
		t.Fatal("search_portfolio_interactions tool not found in InsightsTools()")
	}

	// Verify description contains key information
	desc := searchTool.Description
	if desc == "" {
		t.Error("search_portfolio_interactions has empty description")
	}

	// Check description mentions key concepts
	if !strings.Contains(desc, "semantic search") {
		t.Error("search_portfolio_interactions description should mention semantic search")
	}
	if !strings.Contains(desc, "interactions") {
		t.Error("search_portfolio_interactions description should mention interactions")
	}
	if !strings.Contains(desc, "snippet") {
		t.Error("search_portfolio_interactions description should mention snippets")
	}

	// Verify InputSchema is valid JSON
	var schema map[string]interface{}
	if err := json.Unmarshal(searchTool.InputSchema, &schema); err != nil {
		t.Fatalf("search_portfolio_interactions InputSchema is not valid JSON: %v", err)
	}

	// Check schema has required fields
	if schema["type"] != "object" {
		t.Errorf("search_portfolio_interactions schema type = %v, want object", schema["type"])
	}

	props, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected properties to be an object")
	}

	// Verify query property (required)
	query, ok := props["query"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected query property")
	}
	if query["type"] != "string" {
		t.Errorf("Expected query type 'string', got %v", query["type"])
	}

	// Verify days_ago property (time filtering)
	daysAgo, ok := props["days_ago"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected days_ago property")
	}
	if daysAgo["type"] != "integer" {
		t.Errorf("Expected days_ago type 'integer', got %v", daysAgo["type"])
	}

	// Verify start_date property
	startDate, ok := props["start_date"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected start_date property")
	}
	if startDate["type"] != "string" {
		t.Errorf("Expected start_date type 'string', got %v", startDate["type"])
	}
	if startDate["format"] != "date" {
		t.Errorf("Expected start_date format 'date', got %v", startDate["format"])
	}

	// Verify end_date property
	endDate, ok := props["end_date"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected end_date property")
	}
	if endDate["type"] != "string" {
		t.Errorf("Expected end_date type 'string', got %v", endDate["type"])
	}
	if endDate["format"] != "date" {
		t.Errorf("Expected end_date format 'date', got %v", endDate["format"])
	}

	// Verify source_types property
	sourceTypes, ok := props["source_types"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected source_types property")
	}
	if sourceTypes["type"] != "array" {
		t.Errorf("Expected source_types type 'array', got %v", sourceTypes["type"])
	}

	// Verify limit property
	limit, ok := props["limit"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected limit property")
	}
	if limit["type"] != "integer" {
		t.Errorf("Expected limit type 'integer', got %v", limit["type"])
	}

	// Verify query is required
	required, ok := schema["required"].([]interface{})
	if !ok {
		t.Fatal("Expected required to be an array")
	}
	var queryRequired bool
	for _, r := range required {
		if r == "query" {
			queryRequired = true
			break
		}
	}
	if !queryRequired {
		t.Error("Expected 'query' to be in required array")
	}
}

func TestInsightsToolsCanConvertToGemini(t *testing.T) {
	claudeTools := InsightsTools()
	geminiTools := ConvertClaudeToolsToGemini(claudeTools)

	if len(geminiTools) != len(claudeTools) {
		t.Errorf("Gemini tools count = %d, want %d", len(geminiTools), len(claudeTools))
	}

	for i, gt := range geminiTools {
		if gt.Name != claudeTools[i].Name {
			t.Errorf("Gemini tool[%d].Name = %q, want %q", i, gt.Name, claudeTools[i].Name)
		}
		if gt.Description != claudeTools[i].Description {
			t.Errorf("Gemini tool[%d].Description mismatch", i)
		}
	}
}

// TestFilterAccountsToolSchema verifies the filter_accounts tool schema is valid
func TestFilterAccountsToolSchema(t *testing.T) {
	tools := InsightsTools()

	var filterAccountsTool Tool
	foundFilterAccountsTool := false
	for i := range tools {
		if tools[i].Name == "filter_accounts" {
			filterAccountsTool = tools[i]
			foundFilterAccountsTool = true
			break
		}
	}

	if !foundFilterAccountsTool {
		t.Fatal("filter_accounts tool not found")
	}

	// Verify schema is valid JSON
	var schema map[string]interface{}
	err := json.Unmarshal(filterAccountsTool.InputSchema, &schema)
	assert.NoError(t, err, "InputSchema should be valid JSON")

	// Check top-level structure
	assert.Equal(t, "object", schema["type"])

	// Check properties
	props, ok := schema["properties"].(map[string]interface{})
	assert.True(t, ok, "properties should be an object")

	// Test health_status property - uses oneOf schema for string or array
	healthStatus, ok := props["health_status"].(map[string]interface{})
	assert.True(t, ok, "health_status should exist")
	oneOf, ok := healthStatus["oneOf"].([]interface{})
	assert.True(t, ok, "health_status should have oneOf schema")
	assert.Len(t, oneOf, 2, "health_status oneOf should have 2 options (string and array)")

	// Test arr_min property
	arrMin, ok := props["arr_min"].(map[string]interface{})
	assert.True(t, ok, "arr_min should exist")
	assert.Equal(t, "number", arrMin["type"])

	// Test arr_max property
	arrMax, ok := props["arr_max"].(map[string]interface{})
	assert.True(t, ok, "arr_max should exist")
	assert.Equal(t, "number", arrMax["type"])

	// Test renewal_days property
	renewalDays, ok := props["renewal_days"].(map[string]interface{})
	assert.True(t, ok, "renewal_days should exist")
	assert.Equal(t, "integer", renewalDays["type"])

	// Test inactive_days property
	inactiveDays, ok := props["inactive_days"].(map[string]interface{})
	assert.True(t, ok, "inactive_days should exist")
	assert.Equal(t, "integer", inactiveDays["type"])

	// Test limit property
	limit, ok := props["limit"].(map[string]interface{})
	assert.True(t, ok, "limit should exist")
	assert.Equal(t, "integer", limit["type"])
	assert.Equal(t, float64(100), limit["default"], "limit default should be 100")

	// Test required array is empty
	required, ok := schema["required"].([]interface{})
	assert.True(t, ok, "required should exist")
	assert.Empty(t, required, "no parameters should be required")
}

func TestGetAccountDetailsTool(t *testing.T) {
	tools := InsightsTools()

	// Find get_account_details tool
	var tool *Tool
	for i := range tools {
		if tools[i].Name == "get_account_details" {
			tool = &tools[i]
			break
		}
	}

	assert.NotNil(t, tool, "get_account_details tool should exist")

	// Verify description exists and mentions key features
	assert.NotEmpty(t, tool.Description, "description should not be empty")
	assert.True(t, strings.Contains(tool.Description, "detailed information"), "description should mention detailed information")
	assert.True(t, strings.Contains(tool.Description, "1-5 accounts"), "description should mention 1-5 account limit")

	// Verify InputSchema is valid JSON
	var schema map[string]interface{}
	err := json.Unmarshal(tool.InputSchema, &schema)
	assert.NoError(t, err, "InputSchema should be valid JSON")

	// Verify schema structure
	assert.Equal(t, "object", schema["type"], "schema type should be object")

	// Test properties
	props, ok := schema["properties"].(map[string]interface{})
	assert.True(t, ok, "properties should exist")

	// Test account_ids property
	accountIds, ok := props["account_ids"].(map[string]interface{})
	assert.True(t, ok, "account_ids should exist")
	assert.Equal(t, "array", accountIds["type"], "account_ids should be array type")

	// Test that account_ids has items definition
	items, ok := accountIds["items"].(map[string]interface{})
	assert.True(t, ok, "account_ids items should exist")
	assert.Equal(t, "string", items["type"], "account_ids items should be string type")

	// Test required array includes account_ids
	required, ok := schema["required"].([]interface{})
	assert.True(t, ok, "required should exist")
	assert.Contains(t, required, "account_ids", "account_ids should be required")
}
