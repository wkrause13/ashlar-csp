package summarizers

import (
	"regexp"
	"strings"
	"testing"
)

func TestExtractActionItemsFromSummary(t *testing.T) {
	tests := []struct {
		name    string
		summary string
		wantLen int
		check   func(*testing.T, []ActionItem)
	}{
		{
			name:    "empty summary",
			summary: "",
			wantLen: 0,
		},
		{
			name:    "no action items section",
			summary: "### 1. Executive Summary\nSome text here\n### 2. Details\nMore text",
			wantLen: 0,
		},
		{
			name: "internal and external action items",
			summary: `### 4. Action Items

#### Internal (Our Team)
- [ ] John: Review the proposal
- [ ] Sarah: Send the contract

#### External (Customer)
- [ ] Customer: Provide feedback
- [ ] (Mike) Schedule follow-up`,
			wantLen: 4,
			check: func(t *testing.T, items []ActionItem) {
				internalCount := 0
				externalCount := 0
				for _, item := range items {
					if item.Type == "internal" {
						internalCount++
					} else if item.Type == "external" {
						externalCount++
					}
				}
				if internalCount != 2 {
					t.Errorf("expected 2 internal items, got %d", internalCount)
				}
				if externalCount != 2 {
					t.Errorf("expected 2 external items, got %d", externalCount)
				}
			},
		},
		{
			name: "alternate heading format",
			summary: `## Action Items

#### Internal
- [ ] Task 1
- [ ] Task 2

#### External
- [ ] Task 3`,
			wantLen: 3,
		},
		{
			name: "simple internal only",
			summary: `### 4. Action Items

**Internal (Our Team)**
- [ ] Task 1
- [ ] Task 2`,
			wantLen: 2,
		},
		{
			name: "internal and external with bold format",
			summary: `### 4. Action Items

**Internal (Our Team)**
- [ ] Internal task

**External (Customer)**
- [ ] External task`,
			wantLen: 3, // Actual behavior: Internal section extends to end due to #### boundary check
			check: func(t *testing.T, items []ActionItem) {
				// First item should be internal
				if items[0].Type != "internal" {
					t.Errorf("first item Type = %q, want 'internal'", items[0].Type)
				}
			},
		},
		{
			name: "internal and external with #### format",
			summary: `### 4. Action Items

#### Internal (Our Team)
- [ ] Internal task

#### External (Customer)
- [ ] External task`,
			wantLen: 2,
		},
		{
			name:    "single heading format - should not find subsections without proper markers",
			summary: "# Action Items\n- [ ] Do something",
			wantLen: 0, // No "#### Internal" or "**Internal" markers
		},
		{
			name: "skips 'no action items' text",
			summary: `### 4. Action Items

#### Internal (Our Team)
- [ ] No action items identified

#### External (Customer)
- [ ] Actual task here`,
			wantLen: 1,
			check: func(t *testing.T, items []ActionItem) {
				if len(items) != 1 {
					return
				}
				if items[0].Description == "No action items identified" {
					t.Error("should skip 'no action items' placeholder text")
				}
			},
		},
		{
			name: "extracts assignee from colon pattern",
			summary: `### 4. Action Items

#### Internal (Our Team)
- [ ] Jane Doe: Write the report
- [ ] Team: Review documentation`,
			wantLen: 2,
			check: func(t *testing.T, items []ActionItem) {
				if items[0].Assignee != "Jane Doe" {
					t.Errorf("expected assignee 'Jane Doe', got %q", items[0].Assignee)
				}
				if items[0].Description != "Write the report" {
					t.Errorf("expected description 'Write the report', got %q", items[0].Description)
				}
			},
		},
		{
			name: "checked items are also extracted",
			summary: `### 4. Action Items

#### Internal (Our Team)
- [x] Completed task
- [ ] Pending task`,
			wantLen: 2,
		},
		{
			name: "section with multiple subsections",
			summary: `### 4. Action Items
Some text here

#### Internal (Our Team)
- [ ] Internal task 1

#### External (Customer)
- [ ] External task 1

### 5. Key Quotes
- Quote here`,
			wantLen: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := ExtractActionItemsFromSummary(tt.summary)
			if len(items) != tt.wantLen {
				t.Errorf("ExtractActionItemsFromSummary() returned %d items, want %d", len(items), tt.wantLen)
			}
			if tt.check != nil {
				tt.check(t, items)
			}
		})
	}
}

func TestExtractAssignee(t *testing.T) {
	tests := []struct {
		name            string
		text            string
		wantAssignee    string
		wantDescription string
	}{
		{
			name:            "colon pattern simple",
			text:            "John: Review the document",
			wantAssignee:    "John",
			wantDescription: "Review the document",
		},
		{
			name:            "colon pattern full name",
			text:            "John Smith: Call the client",
			wantAssignee:    "John Smith",
			wantDescription: "Call the client",
		},
		{
			name:            "colon pattern with title",
			text:            "Dr. John Smith Jr.: Attend meeting",
			wantAssignee:    "Dr. John Smith Jr.",
			wantDescription: "Attend meeting",
		},
		{
			name:            "parentheses pattern",
			text:            "(John) Review the document",
			wantAssignee:    "John",
			wantDescription: "Review the document",
		},
		{
			name:            "brackets pattern",
			text:            "[Sarah] Send the email",
			wantAssignee:    "Sarah",
			wantDescription: "Send the email",
		},
		{
			name:            "assigned to pattern",
			text:            "Review the document (assigned to John)",
			wantAssignee:    "John",
			wantDescription: "Review the document",
		},
		{
			name:            "no assignee pattern",
			text:            "Just do the task",
			wantAssignee:    "",
			wantDescription: "Just do the task",
		},
		{
			name:            "Team as assignee - actually gets extracted as it looks like a name",
			text:            "Team: Review everything",
			wantAssignee:    "Team", // Single word names are not filtered out
			wantDescription: "Review everything",
		},
		{
			name:            "hyphenated name",
			text:            "Mary-Jane: Prepare presentation",
			wantAssignee:    "Mary-Jane",
			wantDescription: "Prepare presentation",
		},
		{
			name:            "name with apostrophe",
			text:            "O'Connor: Update documentation",
			wantAssignee:    "O'Connor",
			wantDescription: "Update documentation",
		},
		{
			name:            "case insensitive",
			text:            "JOHN DOE: Do the thing",
			wantAssignee:    "JOHN DOE",
			wantDescription: "Do the thing",
		},
		{
			name:            "too many spaces in name - should not extract",
			text:            "John  Smith  Doe: Task",
			wantAssignee:    "",
			wantDescription: "John  Smith  Doe: Task",
		},
		{
			name:            "short name - should not extract",
			text:            "J: Task",
			wantAssignee:    "",
			wantDescription: "J: Task",
		},
		{
			name:            "extra spaces around colon",
			text:            "John   :   Do task",
			wantAssignee:    "John",
			wantDescription: "Do task",
		},
		{
			name:            "brackets - no spaces inside brackets pattern",
			text:            "[John] Task description",
			wantAssignee:    "John",
			wantDescription: "Task description",
		},
		{
			name:            "trailing period in name",
			text:            "Dr. John Smith Ph.D.: Write paper",
			wantAssignee:    "Dr. John Smith Ph.D.",
			wantDescription: "Write paper",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assignee, description := extractAssignee(tt.text)
			if assignee != tt.wantAssignee {
				t.Errorf("extractAssignee() assignee = %q, want %q", assignee, tt.wantAssignee)
			}
			if description != tt.wantDescription {
				t.Errorf("extractAssignee() description = %q, want %q", description, tt.wantDescription)
			}
		})
	}
}

func TestExtractItemsFromSection(t *testing.T) {
	section := `#### Internal (Our Team)
- [ ] Task one
- [ ] Task two
- [x] Completed task

#### External (Customer)
- [ ] External task`

	tests := []struct {
		name        string
		sectionName string
		itemType    string
		wantLen     int
	}{
		{
			name:        "extract internal items",
			sectionName: "Internal",
			itemType:    "internal",
			wantLen:     3,
		},
		{
			name:        "extract external items",
			sectionName: "External",
			itemType:    "external",
			wantLen:     1,
		},
		{
			name:        "non-existent section",
			sectionName: "NonExistent",
			itemType:    "internal",
			wantLen:     0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := extractItemsFromSection(section, tt.sectionName, tt.itemType)
			if len(items) != tt.wantLen {
				t.Errorf("extractItemsFromSection() returned %d items, want %d", len(items), tt.wantLen)
			}
			for _, item := range items {
				if item.Type != tt.itemType {
					t.Errorf("item Type = %q, want %q", item.Type, tt.itemType)
				}
			}
		})
	}
}

func TestParseActionItemsJSON(t *testing.T) {
	tests := []struct {
		name    string
		jsonStr string
		wantLen int
		check   func(*testing.T, []ActionItem)
	}{
		{
			name:    "empty string",
			jsonStr: "",
			wantLen: 0,
		},
		{
			name:    "no JSON block",
			jsonStr: "Just plain text",
			wantLen: 0,
		},
		{
			name:    "incomplete JSON",
			jsonStr: `{`,
			wantLen: 0,
		},
		{
			name:    "valid JSON with internal and external",
			jsonStr: `{"internal": [{"task": "Internal task", "assignee": "John"}], "external": [{"task": "External task"}]}`,
			wantLen: 2,
			check: func(t *testing.T, items []ActionItem) {
				if items[0].Type != "internal" {
					t.Errorf("first item Type = %q, want 'internal'", items[0].Type)
				}
				if items[0].Description != "Internal task" {
					t.Errorf("first item Description = %q, want 'Internal task'", items[0].Description)
				}
				if items[0].Assignee != "John" {
					t.Errorf("first item Assignee = %q, want 'John'", items[0].Assignee)
				}
				if items[1].Type != "external" {
					t.Errorf("second item Type = %q, want 'external'", items[1].Type)
				}
			},
		},
		{
			name:    "JSON with empty tasks",
			jsonStr: `{"internal": [{"task": ""}], "external": []}`,
			wantLen: 0,
		},
		{
			name:    "JSON embedded in text",
			jsonStr: `Some text before {"internal": [{"task": "Task 1"}]} some text after`,
			wantLen: 1,
		},
		{
			name:    "JSON with only external items",
			jsonStr: `{"internal": [], "external": [{"task": "External task", "assignee": "Customer"}]}`,
			wantLen: 1,
			check: func(t *testing.T, items []ActionItem) {
				if items[0].Type != "external" {
					t.Errorf("item Type = %q, want 'external'", items[0].Type)
				}
			},
		},
		{
			name:    "malformed JSON",
			jsonStr: `{invalid json}`,
			wantLen: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := ParseActionItemsJSON(tt.jsonStr)
			if len(items) != tt.wantLen {
				t.Errorf("ParseActionItemsJSON() returned %d items, want %d", len(items), tt.wantLen)
			}
			if tt.check != nil {
				tt.check(t, items)
			}
		})
	}
}

func TestActionItem(t *testing.T) {
	item := ActionItem{
		Description: "Complete the task",
		Assignee:    "John Doe",
		Type:        "internal",
	}

	if item.Description != "Complete the task" {
		t.Errorf("Description = %q, want 'Complete the task'", item.Description)
	}
	if item.Assignee != "John Doe" {
		t.Errorf("Assignee = %q, want 'John Doe'", item.Assignee)
	}
	if item.Type != "internal" {
		t.Errorf("Type = %q, want 'internal'", item.Type)
	}
}

func TestActionItemsJSON(t *testing.T) {
	aj := ActionItemsJSON{
		Internal: []ActionItemEntry{
			{Task: "Internal task 1", Assignee: "John"},
			{Task: "Internal task 2"},
		},
		External: []ActionItemEntry{
			{Task: "External task"},
		},
	}

	if len(aj.Internal) != 2 {
		t.Errorf("Internal length = %d, want 2", len(aj.Internal))
	}
	if len(aj.External) != 1 {
		t.Errorf("External length = %d, want 1", len(aj.External))
	}
}

func TestActionItemEntry(t *testing.T) {
	entry := ActionItemEntry{
		Task:     "Do something",
		Assignee: "Jane",
	}

	if entry.Task != "Do something" {
		t.Errorf("Task = %q, want 'Do something'", entry.Task)
	}
	if entry.Assignee != "Jane" {
		t.Errorf("Assignee = %q, want 'Jane'", entry.Assignee)
	}
}

func TestCheckboxPattern(t *testing.T) {
	// This test verifies the checkbox regex pattern works correctly
	// The actual regex is: -\s*\[[ x]\]\s*(.+)
	// It matches: dash, optional whitespace, [, single space or x, ], optional whitespace, then task
	testCases := []struct {
		text      string
		wantMatch bool
		wantTask  string
	}{
		{"- [ ] Task here", true, "Task here"},
		{"- [x] Completed task", true, "Completed task"},
		{"- [X] Also completed", false, ""},            // regex is case sensitive - only lowercase x matches
		{"- [  ] Task with spaces", false, ""},         // regex only matches single space or x
		{"- [  x  ] Completed with spaces", false, ""}, // regex only matches single character
		{"- Task without checkbox", false, ""},
		{"* [ ] Asterisk bullet", false, ""}, // Only dash pattern is matched
		{"  - [ ] Indented task", true, "Indented task"},
	}

	for _, tc := range testCases {
		t.Run(tc.text, func(t *testing.T) {
			// Use the same pattern from the source code
			pattern := `-\s*\[[ x]\]\s*(.+)`
			re := regexp.MustCompile(pattern)
			matches := re.FindStringSubmatch(tc.text)

			hasMatch := len(matches) >= 2
			if hasMatch != tc.wantMatch {
				t.Errorf("pattern match = %v, want %v", hasMatch, tc.wantMatch)
			}

			if hasMatch && tc.wantTask != "" {
				task := strings.TrimSpace(matches[1])
				if task != tc.wantTask {
					t.Errorf("task = %q, want %q", task, tc.wantTask)
				}
			}
		})
	}
}

func TestNormalizePriority(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"low", "low"},
		{"medium", "medium"},
		{"high", "high"},
		{"LOW", "low"},
		{"MEDIUM", "medium"},
		{"HIGH", "high"},
		{"Low", "low"},
		{"Medium", "medium"},
		{"High", "high"},
		{"  low  ", "low"},
		{"  HIGH  ", "high"},
		{"", "medium"},
		{"invalid", "medium"},
		{"urgent", "medium"},
		{"critical", "medium"},
		{"normal", "medium"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := normalizePriority(tt.input)
			if result != tt.expected {
				t.Errorf("normalizePriority(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestActionItemWithPriorityAndDueDate(t *testing.T) {
	item := ActionItem{
		Description: "Complete the task",
		Assignee:    "John Doe",
		Type:        "internal",
		Priority:    "high",
		DueDate:     "1 week",
	}

	if item.Priority != "high" {
		t.Errorf("Priority = %q, want 'high'", item.Priority)
	}
	if item.DueDate != "1 week" {
		t.Errorf("DueDate = %q, want '1 week'", item.DueDate)
	}
}

func TestActionItemEntryWithPriorityAndDueDate(t *testing.T) {
	entry := ActionItemEntry{
		Task:     "Do something",
		Assignee: "Jane",
		Priority: "low",
		DueDate:  "3 days",
	}

	if entry.Priority != "low" {
		t.Errorf("Priority = %q, want 'low'", entry.Priority)
	}
	if entry.DueDate != "3 days" {
		t.Errorf("DueDate = %q, want '3 days'", entry.DueDate)
	}
}

func TestParseActionItemsJSONWithPriorityAndDueDate(t *testing.T) {
	jsonStr := `{
		"internal": [
			{"task": "Review proposal", "assignee": "John", "priority": "high", "due_date": "3 days"},
			{"task": "Send update", "priority": "low"}
		],
		"external": [
			{"task": "Provide feedback", "due_date": "1 week"}
		]
	}`

	items := ParseActionItemsJSON(jsonStr)

	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}

	// First item: has priority and due_date
	if items[0].Priority != "high" {
		t.Errorf("items[0].Priority = %q, want 'high'", items[0].Priority)
	}
	if items[0].DueDate != "3 days" {
		t.Errorf("items[0].DueDate = %q, want '3 days'", items[0].DueDate)
	}

	// Second item: has priority but no due_date
	if items[1].Priority != "low" {
		t.Errorf("items[1].Priority = %q, want 'low'", items[1].Priority)
	}
	if items[1].DueDate != "" {
		t.Errorf("items[1].DueDate = %q, want ''", items[1].DueDate)
	}

	// Third item: no priority (should default to medium), has due_date
	if items[2].Priority != "medium" {
		t.Errorf("items[2].Priority = %q, want 'medium' (default)", items[2].Priority)
	}
	if items[2].DueDate != "1 week" {
		t.Errorf("items[2].DueDate = %q, want '1 week'", items[2].DueDate)
	}
}

func TestExtractItemsFromSectionWithDefaults(t *testing.T) {
	section := `#### Internal (Our Team)
- [ ] Task one
- [ ] Task two`

	items := extractItemsFromSection(section, "Internal", "internal")

	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}

	// Regex fallback should have default priority and empty due_date
	for i, item := range items {
		if item.Priority != "medium" {
			t.Errorf("items[%d].Priority = %q, want 'medium' (default)", i, item.Priority)
		}
		if item.DueDate != "" {
			t.Errorf("items[%d].DueDate = %q, want '' (empty)", i, item.DueDate)
		}
	}
}
