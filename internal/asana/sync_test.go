package asana

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestTruncateForAsana(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "short string",
			input:    "hello",
			expected: "hello",
		},
		{
			name:     "exactly 52 characters",
			input:    "1234567890123456789012345678901234567890123456789012",
			expected: "1234567890123456789012345678901234567890123456789012",
		},
		{
			name:     "53 characters - should truncate",
			input:    "12345678901234567890123456789012345678901234567890123",
			expected: "1234567890123456789012345678901234567890123456789012",
		},
		{
			name:     "repeated characters - should return original (within limit)",
			input:    "abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyzabcdefghijkl",
			expected: "abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz",
		},
		{
			name:     "whitespace only",
			input:    "   ",
			expected: "",
		},
		{
			name:     "whitespace trimmed from short string",
			input:    "  hello  ",
			expected: "hello",
		},
		{
			name:     "whitespace trimmed from long string",
			input:    "  123456789012345678901234567890123456789012345678901234  ",
			expected: "1234567890123456789012345678901234567890123456789012",
		},
		{
			name:     "whitespace trimmed after truncation",
			input:    "  1234567890123456789012345678901234567890123456789012345  ",
			expected: "1234567890123456789012345678901234567890123456789012",
		},
		{
			name:     "unicode characters within limit",
			input:    "hello世界🌍",
			expected: "hello世界🌍",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := truncateForAsana(tt.input)
			if result != tt.expected {
				t.Errorf("truncateForAsana(%q) = %q, want %q", tt.input, result, tt.expected)
			}
			// Also verify result is <= 52 characters
			if len(result) > 52 {
				t.Errorf("truncateForAsana(%q) returned %d characters, want <= 52", tt.input, len(result))
			}
		})
	}
}

func TestFormatUUID(t *testing.T) {
	tests := []struct {
		name     string
		input    pgtype.UUID
		expected string
	}{
		{
			name:     "invalid UUID",
			input:    pgtype.UUID{Valid: false},
			expected: "",
		},
		{
			name:     "all zeros",
			input:    pgtype.UUID{Bytes: [16]byte{}, Valid: true},
			expected: "00000000-0000-0000-0000-000000000000",
		},
		{
			name:     "standard UUID",
			input:    pgtype.UUID{Bytes: [16]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef, 0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10}, Valid: true},
			expected: "01234567-89ab-cdef-fedc-ba9876543210",
		},
		{
			name:     "all FFs",
			input:    pgtype.UUID{Bytes: [16]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}, Valid: true},
			expected: "ffffffff-ffff-ffff-ffff-ffffffffffff",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatUUID(tt.input)
			if result != tt.expected {
				t.Errorf("formatUUID() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestNewClient(t *testing.T) {
	token := "test-token"
	workspaceID := "workspace-123"
	projectID := "project-456"

	client := NewClient(token, workspaceID, projectID)

	if client == nil {
		t.Fatal("NewClient returned nil")
		return
	}
	if client.token != token {
		t.Errorf("token = %q, want %q", client.token, token)
	}
	if client.workspaceID != workspaceID {
		t.Errorf("workspaceID = %q, want %q", client.workspaceID, workspaceID)
	}
	if client.projectID != projectID {
		t.Errorf("projectID = %q, want %q", client.projectID, projectID)
	}
	if client.httpClient == nil {
		t.Error("httpClient should not be nil")
	}
}

func TestClient_GetProjectID(t *testing.T) {
	projectID := "project-123"
	client := NewClient("", "", projectID)

	if client.GetProjectID() != projectID {
		t.Errorf("GetProjectID() = %q, want %q", client.GetProjectID(), projectID)
	}
}

func TestClient_GetWorkspaceID(t *testing.T) {
	workspaceID := "workspace-123"
	client := NewClient("", workspaceID, "")

	if client.GetWorkspaceID() != workspaceID {
		t.Errorf("GetWorkspaceID() = %q, want %q", client.GetWorkspaceID(), workspaceID)
	}
}

func TestUser(t *testing.T) {
	user := User{
		GID:  "user-123",
		Name: "Test User",
	}

	if user.GID != "user-123" {
		t.Errorf("GID = %q, want 'user-123'", user.GID)
	}
	if user.Name != "Test User" {
		t.Errorf("Name = %q, want 'Test User'", user.Name)
	}
}

func TestEnumOption(t *testing.T) {
	option := EnumOption{
		GID:   "enum-123",
		Name:  "Option Name",
		Color: "blue",
	}

	if option.GID != "enum-123" {
		t.Errorf("GID = %q, want 'enum-123'", option.GID)
	}
	if option.Name != "Option Name" {
		t.Errorf("Name = %q, want 'Option Name'", option.Name)
	}
	if option.Color != "blue" {
		t.Errorf("Color = %q, want 'blue'", option.Color)
	}
}

func TestTag(t *testing.T) {
	tag := Tag{
		GID:  "tag-123",
		Name: "Test Tag",
	}

	if tag.GID != "tag-123" {
		t.Errorf("GID = %q, want 'tag-123'", tag.GID)
	}
	if tag.Name != "Test Tag" {
		t.Errorf("Name = %q, want 'Test Tag'", tag.Name)
	}
}

func TestCustomFieldValue(t *testing.T) {
	cfv := CustomFieldValue{
		GID:          "cf-123",
		Name:         "Field Name",
		Type:         "text",
		Value:        "test value",
		DisplayValue: "Test Value",
	}

	if cfv.GID != "cf-123" {
		t.Errorf("GID = %q, want 'cf-123'", cfv.GID)
	}
	if cfv.Name != "Field Name" {
		t.Errorf("Name = %q, want 'Field Name'", cfv.Name)
	}
	if cfv.Type != "text" {
		t.Errorf("Type = %q, want 'text'", cfv.Type)
	}
	if cfv.Value != "test value" {
		t.Errorf("Value = %v, want 'test value'", cfv.Value)
	}
	if cfv.DisplayValue != "Test Value" {
		t.Errorf("DisplayValue = %q, want 'Test Value'", cfv.DisplayValue)
	}
}

func TestCustomField(t *testing.T) {
	numberValue := 42.5
	enumValue := &EnumOption{GID: "enum-1", Name: "Option 1", Color: "red"}

	cf := CustomField{
		GID:             "cf-123",
		Name:            "Test Field",
		Type:            "number",
		NumberValue:     &numberValue,
		EnumValue:       enumValue,
		TextValue:       "text value",
		DisplayValue:    "Display Value",
		ResourceSubtype: "number",
	}

	if cf.GID != "cf-123" {
		t.Errorf("GID = %q, want 'cf-123'", cf.GID)
	}
	if cf.NumberValue == nil {
		t.Error("NumberValue should not be nil")
	}
	if cf.EnumValue == nil {
		t.Error("EnumValue should not be nil")
	}
}

func TestGithubIssuesSyncResult(t *testing.T) {
	result := &GithubIssuesSyncResult{
		IssuesPulled:  100,
		IssuesLinked:  80,
		IssuesSkipped: 15,
		Errors:        5,
	}

	if result.IssuesPulled != 100 {
		t.Errorf("IssuesPulled = %d, want 100", result.IssuesPulled)
	}
	if result.IssuesLinked != 80 {
		t.Errorf("IssuesLinked = %d, want 80", result.IssuesLinked)
	}
	if result.IssuesSkipped != 15 {
		t.Errorf("IssuesSkipped = %d, want 15", result.IssuesSkipped)
	}
	if result.Errors != 5 {
		t.Errorf("Errors = %d, want 5", result.Errors)
	}
}

func TestGithubIssuesSyncResult_Empty(t *testing.T) {
	result := &GithubIssuesSyncResult{}

	if result.IssuesPulled != 0 {
		t.Errorf("IssuesPulled should be 0")
	}
	if result.IssuesLinked != 0 {
		t.Errorf("IssuesLinked should be 0")
	}
	if result.IssuesSkipped != 0 {
		t.Errorf("IssuesSkipped should be 0")
	}
	if result.Errors != 0 {
		t.Errorf("Errors should be 0")
	}
}

func TestNormalizeAsanaTaskStatus(t *testing.T) {
	tests := []struct {
		name      string
		completed bool
		want      string
	}{
		{name: "completed task", completed: true, want: "complete"},
		{name: "open task", completed: false, want: "pending"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeAsanaTaskStatus(tt.completed); got != tt.want {
				t.Errorf("normalizeAsanaTaskStatus(%v) = %q, want %q", tt.completed, got, tt.want)
			}
		})
	}
}

func TestIsTaskCompleteStatus(t *testing.T) {
	tests := []struct {
		name   string
		status string
		want   bool
	}{
		{name: "new complete status", status: "complete", want: true},
		{name: "legacy completed status", status: "completed", want: true},
		{name: "pending status", status: "pending", want: false},
		{name: "empty status", status: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isTaskCompleteStatus(tt.status); got != tt.want {
				t.Errorf("isTaskCompleteStatus(%q) = %v, want %v", tt.status, got, tt.want)
			}
		})
	}
}
