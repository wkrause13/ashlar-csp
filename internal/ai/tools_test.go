package ai

import (
	"encoding/json"
	"testing"
)

func requireTool(t *testing.T, tools []Tool, name string) Tool {
	t.Helper()

	for _, tool := range tools {
		if tool.Name == name {
			return tool
		}
	}

	t.Fatalf("%s tool not found", name)
	return Tool{}
}

func TestCSMTools(t *testing.T) {
	tools := CSMTools()

	if len(tools) != 13 {
		t.Errorf("CSMTools() returned %d tools, want 13", len(tools))
	}

	expectedNames := []string{
		"get_account_info",
		"get_recent_activity",
		"search_interactions",
		"get_conversation_details",
		"get_contacts",
		"get_open_issues",
		"get_tasks",
		"list_account_goals",
		"create_account_goal",
		"attribute_goal_activity",
		"get_opportunities",
		"get_sentiment_trends",
		"get_architecture_doc",
	}

	for _, expectedName := range expectedNames {
		found := false
		for _, tool := range tools {
			if tool.Name == expectedName {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("CSMTools() missing tool: %s", expectedName)
		}
	}
}

func TestCSMTools_ToolNames(t *testing.T) {
	tools := CSMTools()

	for _, tool := range tools {
		if tool.Name == "" {
			t.Error("tool has empty Name")
		}
		if tool.Description == "" {
			t.Errorf("tool %s has empty Description", tool.Name)
		}
		if tool.InputSchema == nil {
			t.Errorf("tool %s has nil InputSchema", tool.Name)
		}
	}
}

func TestCSMTools_GetAccountInfo(t *testing.T) {
	tools := CSMTools()
	tool := requireTool(t, tools, "get_account_info")

	if tool.Name != "get_account_info" {
		t.Errorf("Name = %q, want 'get_account_info'", tool.Name)
	}

	// Verify InputSchema is valid JSON
	var schema map[string]interface{}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		t.Errorf("InputSchema is not valid JSON: %v", err)
	}

	// Verify schema structure
	if schema["type"] != "object" {
		t.Errorf("schema type = %v, want 'object'", schema["type"])
	}
}

func TestCSMTools_SearchInteractions(t *testing.T) {
	tools := CSMTools()
	tool := requireTool(t, tools, "search_interactions")

	// Verify description
	expectedDesc := "Search through customer interactions"
	if len(tool.Description) < len(expectedDesc) {
		t.Errorf("Description too short: %q", tool.Description)
	}

	// Verify InputSchema contains expected properties
	var schema map[string]interface{}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		t.Fatalf("InputSchema is not valid JSON: %v", err)
	}

	props, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("properties not found or not an object")
	}

	expectedProps := []string{"query", "source_types", "limit"}
	for _, prop := range expectedProps {
		if _, ok := props[prop]; !ok {
			t.Errorf("properties missing: %s", prop)
		}
	}
}

func TestCSMTools_GetContacts(t *testing.T) {
	tools := CSMTools()
	tool := requireTool(t, tools, "get_contacts")

	if tool.Name != "get_contacts" {
		t.Errorf("Name = %q, want 'get_contacts'", tool.Name)
	}

	// Verify InputSchema is valid JSON
	var schema map[string]interface{}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		t.Errorf("InputSchema is not valid JSON: %v", err)
	}
}

func TestCSMTools_GetRecentActivity(t *testing.T) {
	tools := CSMTools()
	tool := requireTool(t, tools, "get_recent_activity")

	// Verify InputSchema is valid JSON
	var schema map[string]interface{}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		t.Errorf("InputSchema is not valid JSON: %v", err)
	}

	// Verify schema has expected properties
	props, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("properties not found or not an object")
	}

	expectedProps := []string{"source_types", "limit"}
	for _, prop := range expectedProps {
		if _, ok := props[prop]; !ok {
			t.Errorf("properties missing: %s", prop)
		}
	}
}

func TestCSMTools_GetConversationDetails(t *testing.T) {
	tools := CSMTools()
	tool := requireTool(t, tools, "get_conversation_details")

	// Verify InputSchema is valid JSON
	var schema map[string]interface{}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		t.Errorf("InputSchema is not valid JSON: %v", err)
	}

	// Verify schema has expected properties
	props, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("properties not found or not an object")
	}

	expectedProps := []string{"source_type", "record_id"}
	for _, prop := range expectedProps {
		if _, ok := props[prop]; !ok {
			t.Errorf("properties missing: %s", prop)
		}
	}

	// Verify required fields
	required, ok := schema["required"].([]interface{})
	if !ok {
		t.Fatal("required field missing or not an array")
	}
	if len(required) != 2 {
		t.Errorf("expected 2 required fields, got %d", len(required))
	}
}

func TestCSMTools_GetOpenIssues(t *testing.T) {
	tools := CSMTools()
	tool := requireTool(t, tools, "get_open_issues")

	// Verify InputSchema is valid JSON
	var schema map[string]interface{}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		t.Errorf("InputSchema is not valid JSON: %v", err)
	}

	// Verify schema has expected properties
	props, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("properties not found or not an object")
	}

	expectedProps := []string{"limit", "include_closed"}
	for _, prop := range expectedProps {
		if _, ok := props[prop]; !ok {
			t.Errorf("properties missing: %s", prop)
		}
	}
}

func TestCSMTools_GetTasks(t *testing.T) {
	tools := CSMTools()

	found := false
	for _, tool := range tools {
		if tool.Name == "get_tasks" {
			found = true
			break
		}
	}

	if !found {
		t.Error("get_tasks tool not found")
	}
}

func TestCSMTools_ListAccountGoals(t *testing.T) {
	tools := CSMTools()
	tool := requireTool(t, tools, "list_account_goals")

	var schema map[string]interface{}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		t.Fatalf("InputSchema is not valid JSON: %v", err)
	}

	props, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("properties not found or not an object")
	}

	if _, ok := props["include_completed"]; !ok {
		t.Error("properties missing: include_completed")
	}
}

func TestCSMTools_CreateAccountGoal(t *testing.T) {
	tools := CSMTools()
	tool := requireTool(t, tools, "create_account_goal")

	var schema map[string]interface{}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		t.Fatalf("InputSchema is not valid JSON: %v", err)
	}

	props, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("properties not found or not an object")
	}

	expectedProps := []string{
		"title",
		"description",
		"goal_statement",
		"why_this_matters",
		"evidence_summary",
		"success_indicators",
		"priority",
		"status",
		"owner_user_id",
		"start_date",
		"target_date",
	}
	for _, prop := range expectedProps {
		if _, ok := props[prop]; !ok {
			t.Errorf("properties missing: %s", prop)
		}
	}

	required, ok := schema["required"].([]interface{})
	if !ok {
		t.Fatal("required field missing or not an array")
	}
	if len(required) != 1 || required[0] != "title" {
		t.Errorf("required = %v, want [title]", required)
	}
}

func TestCSMTools_AttributeGoalActivity(t *testing.T) {
	tools := CSMTools()
	tool := requireTool(t, tools, "attribute_goal_activity")

	var schema map[string]interface{}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		t.Fatalf("InputSchema is not valid JSON: %v", err)
	}

	props, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("properties not found or not an object")
	}

	expectedProps := []string{
		"source_type",
		"source_record_id",
		"conversation_key",
		"goal_attributions",
	}
	for _, prop := range expectedProps {
		if _, ok := props[prop]; !ok {
			t.Errorf("properties missing: %s", prop)
		}
	}

	required, ok := schema["required"].([]interface{})
	if !ok {
		t.Fatal("required field missing or not an array")
	}
	expectedRequired := []interface{}{"source_type", "goal_attributions"}
	if len(required) != len(expectedRequired) {
		t.Fatalf("required = %v, want %v", required, expectedRequired)
	}
	for i := range expectedRequired {
		if required[i] != expectedRequired[i] {
			t.Fatalf("required = %v, want %v", required, expectedRequired)
		}
	}
}

func TestCSMTools_GetOpportunities(t *testing.T) {
	tools := CSMTools()
	tool := requireTool(t, tools, "get_opportunities")

	// Verify InputSchema is valid JSON
	var schema map[string]interface{}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		t.Errorf("InputSchema is not valid JSON: %v", err)
	}

	// Verify schema has expected properties
	props, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("properties not found or not an object")
	}

	expectedProps := []string{"include_closed", "limit"}
	for _, prop := range expectedProps {
		if _, ok := props[prop]; !ok {
			t.Errorf("properties missing: %s", prop)
		}
	}
}

func TestTool_Struct(t *testing.T) {
	tool := Tool{
		Name:        "test_tool",
		Description: "A test tool",
		InputSchema: json.RawMessage(`{"type": "object"}`),
	}

	if tool.Name != "test_tool" {
		t.Errorf("Name = %q, want 'test_tool'", tool.Name)
	}
	if tool.Description != "A test tool" {
		t.Errorf("Description = %q, want 'A test tool'", tool.Description)
	}
}

func TestToolResult_Struct(t *testing.T) {
	result := ToolResult{
		ToolUseID: "tool-123",
		Content:   "Result content",
		IsError:   false,
	}

	if result.ToolUseID != "tool-123" {
		t.Errorf("ToolUseID = %q, want 'tool-123'", result.ToolUseID)
	}
	if result.Content != "Result content" {
		t.Errorf("Content = %q, want 'Result content'", result.Content)
	}
	if result.IsError {
		t.Error("IsError should be false")
	}
}

func TestToolResult_Error(t *testing.T) {
	result := ToolResult{
		ToolUseID: "tool-456",
		Content:   "Error message",
		IsError:   true,
	}

	if !result.IsError {
		t.Error("IsError should be true")
	}
}

func TestCSMTools_InputSchemasAreValid(t *testing.T) {
	tools := CSMTools()

	for _, tool := range tools {
		t.Run(tool.Name, func(t *testing.T) {
			var schema map[string]interface{}
			if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
				t.Errorf("InputSchema for %s is not valid JSON: %v", tool.Name, err)
			}

			// Check for required type field
			if schema["type"] != "object" {
				t.Errorf("InputSchema for %s should have type 'object', got %v", tool.Name, schema["type"])
			}
		})
	}
}

func TestCSMTools_InputSchemasHaveRequiredArray(t *testing.T) {
	tools := CSMTools()

	for _, tool := range tools {
		t.Run(tool.Name, func(t *testing.T) {
			var schema map[string]interface{}
			if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
				t.Fatalf("InputSchema is not valid JSON: %v", err)
			}

			// required field should exist and be an array
			required, ok := schema["required"]
			if !ok {
				t.Error("InputSchema missing 'required' field")
				return
			}

			if _, ok := required.([]interface{}); !ok {
				if _, ok := required.([]string); !ok {
					t.Errorf("'required' field should be an array, got %T", required)
				}
			}
		})
	}
}
