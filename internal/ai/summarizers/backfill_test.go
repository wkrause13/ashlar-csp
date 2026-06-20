package summarizers

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

func TestCountParticipants(t *testing.T) {
	tests := []struct {
		name     string
		parties  []byte
		expected int
	}{
		{
			name:     "empty parties",
			parties:  []byte{},
			expected: 0,
		},
		{
			name:     "nil parties",
			parties:  nil,
			expected: 0,
		},
		{
			name:     "valid JSON with participants",
			parties:  []byte(`[{"email": "test@example.com"}, {"email": "user@example.com"}]`),
			expected: 2,
		},
		{
			name:     "single participant",
			parties:  []byte(`[{"email": "test@example.com"}]`),
			expected: 1,
		},
		{
			name:     "three participants",
			parties:  []byte(`[{}, {}, {}]`),
			expected: 3,
		},
		{
			name:     "invalid JSON",
			parties:  []byte(`not json`),
			expected: 0,
		},
		{
			name:     "empty JSON array",
			parties:  []byte(`[]`),
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := countParticipants(tt.parties)
			if result != tt.expected {
				t.Errorf("countParticipants() = %d, want %d", result, tt.expected)
			}
		})
	}
}

func TestFormatBriefAsFallback(t *testing.T) {
	tests := []struct {
		name  string
		brief string
		check func(*testing.T, string)
	}{
		{
			name:  "brief is included in summary",
			brief: "This was a sales call about Gloo Mesh",
			check: func(t *testing.T, result string) {
				if !strings.Contains(result, "This was a sales call about Gloo Mesh") {
					t.Error("brief should be in the result")
				}
			},
		},
		{
			name:  "result contains expected sections",
			brief: "test brief",
			check: func(t *testing.T, result string) {
				expectedSections := []string{
					"### 1. Executive Summary",
					"### 2. Team-Specific Insights",
					"### 3. Technical Deep Dive",
					"### 4. Action Items",
					"### 5. Key Quotes",
				}
				for _, section := range expectedSections {
					if !strings.Contains(result, section) {
						t.Errorf("result should contain section: %s", section)
					}
				}
			},
		},
		{
			name:  "contains note about Gong brief",
			brief: "test",
			check: func(t *testing.T, result string) {
				if !strings.Contains(result, "Gong's automated brief") {
					t.Error("result should mention Gong's automated brief")
				}
				if !strings.Contains(result, "Full AI analysis unavailable") {
					t.Error("result should mention AI analysis unavailable")
				}
			},
		},
		{
			name:  "empty brief",
			brief: "",
			check: func(t *testing.T, result string) {
				// Should still include the brief (even if empty)
				if !strings.Contains(result, "- **Key Takeaway:**") {
					t.Error("result should have Key Takeaway section")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatBriefAsFallback(tt.brief)
			if tt.check != nil {
				tt.check(t, result)
			}
			// Also verify result is not empty
			if result == "" {
				t.Error("formatBriefAsFallback should not return empty string")
			}
		})
	}
}

func TestMatchAssigneeToUser(t *testing.T) {
	validName := pgtype.Text{String: "John Doe", Valid: true}
	validFirstName := pgtype.Text{String: "John", Valid: true}
	validLastName := pgtype.Text{String: "Doe", Valid: true}
	validEmail := "john.doe@example.com"

	validName2 := pgtype.Text{String: "Jane Smith", Valid: true}
	validFirstName2 := pgtype.Text{String: "Jane", Valid: true}
	validLastName2 := pgtype.Text{String: "Smith", Valid: true}
	validEmail2 := "jane.smith@example.com"

	users := []db.ListInternalUserNamesRow{
		{
			Name:      validName,
			FirstName: validFirstName,
			LastName:  validLastName,
			Email:     validEmail,
		},
		{
			Name:      validName2,
			FirstName: validFirstName2,
			LastName:  validLastName2,
			Email:     validEmail2,
		},
	}

	tests := []struct {
		name         string
		assigneeName string
		users        []db.ListInternalUserNamesRow
		expected     string
	}{
		{
			name:         "exact match on full name",
			assigneeName: "John Doe",
			users:        users,
			expected:     validEmail,
		},
		{
			name:         "exact match on full name from first+last",
			assigneeName: "Jane Smith",
			users:        users,
			expected:     validEmail2,
		},
		{
			name:         "case insensitive match",
			assigneeName: "john doe",
			users:        users,
			expected:     validEmail,
		},
		{
			name:         "first name match",
			assigneeName: "John",
			users:        users,
			expected:     validEmail,
		},
		{
			name:         "no match",
			assigneeName: "Unknown Person",
			users:        users,
			expected:     "",
		},
		{
			name:         "empty assignee name",
			assigneeName: "",
			users:        users,
			expected:     "",
		},
		{
			name:         "empty users list",
			assigneeName: "John Doe",
			users:        []db.ListInternalUserNamesRow{},
			expected:     "",
		},
		{
			name:         "nil users list",
			assigneeName: "John Doe",
			users:        nil,
			expected:     "",
		},
		{
			name:         "contains match",
			assigneeName: "Doe",
			users:        users,
			expected:     validEmail,
		},
		{
			name:         "partial first name contains",
			assigneeName: "oh",
			users:        users,
			expected:     validEmail,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := matchAssigneeToUser(tt.assigneeName, tt.users)
			if result != tt.expected {
				t.Errorf("matchAssigneeToUser(%q, users) = %q, want %q", tt.assigneeName, result, tt.expected)
			}
		})
	}
}

func TestMatchAssigneeToUser_EdgeCases(t *testing.T) {
	// Test with users that have missing name fields
	missingName := pgtype.Text{Valid: false}
	validName := pgtype.Text{String: "Alice", Valid: true}
	validEmail := "alice@example.com"

	users := []db.ListInternalUserNamesRow{
		{
			Name:  missingName,
			Email: validEmail,
		},
		{
			Name:  validName,
			Email: "alice2@example.com",
		},
	}

	// Should match Alice, not the user with missing name
	result := matchAssigneeToUser("Alice", users)
	if result != "alice2@example.com" {
		t.Errorf("expected alice2@example.com, got %q", result)
	}
}

func TestBackfillOptions_Defaults(t *testing.T) {
	opts := BackfillOptions{}

	// Verify default behavior
	if opts.BatchSize != 0 {
		t.Errorf("default BatchSize should be 0, got %d", opts.BatchSize)
	}
	if opts.OnlyMissing {
		t.Error("default OnlyMissing should be false")
	}
	if opts.CreateTasks {
		t.Error("default CreateTasks should be false")
	}
	if opts.TasksOnly {
		t.Error("default TasksOnly should be false")
	}
	if opts.LinkCalls {
		t.Error("default LinkCalls should be false")
	}
}

func TestBackfillResult(t *testing.T) {
	result := &BackfillResult{
		CallsProcessed:     100,
		SummariesGenerated: 95,
		TasksCreated:       30,
		CallsLinked:        50,
		Errors:             5,
		Skipped:            10,
	}

	if result.CallsProcessed != 100 {
		t.Errorf("CallsProcessed = %d, want 100", result.CallsProcessed)
	}
	if result.SummariesGenerated != 95 {
		t.Errorf("SummariesGenerated = %d, want 95", result.SummariesGenerated)
	}
	if result.TasksCreated != 30 {
		t.Errorf("TasksCreated = %d, want 30", result.TasksCreated)
	}
	if result.CallsLinked != 50 {
		t.Errorf("CallsLinked = %d, want 50", result.CallsLinked)
	}
	if result.Errors != 5 {
		t.Errorf("Errors = %d, want 5", result.Errors)
	}
	if result.Skipped != 10 {
		t.Errorf("Skipped = %d, want 10", result.Skipped)
	}
}

func TestBackfillResult_Empty(t *testing.T) {
	result := &BackfillResult{}

	if result.CallsProcessed != 0 {
		t.Errorf("CallsProcessed should be 0")
	}
	if result.SummariesGenerated != 0 {
		t.Errorf("SummariesGenerated should be 0")
	}
}

func TestParseRelativeDueDate(t *testing.T) {
	refDate := time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		dueDate   string
		refDate   time.Time
		wantValid bool
		wantDate  time.Time
	}{
		{
			name:      "3 days",
			dueDate:   "3 days",
			refDate:   refDate,
			wantValid: true,
			wantDate:  time.Date(2025, 1, 18, 10, 0, 0, 0, time.UTC),
		},
		{
			name:      "1 day",
			dueDate:   "1 day",
			refDate:   refDate,
			wantValid: true,
			wantDate:  time.Date(2025, 1, 16, 10, 0, 0, 0, time.UTC),
		},
		{
			name:      "1 week",
			dueDate:   "1 week",
			refDate:   refDate,
			wantValid: true,
			wantDate:  time.Date(2025, 1, 22, 10, 0, 0, 0, time.UTC),
		},
		{
			name:      "2 weeks",
			dueDate:   "2 weeks",
			refDate:   refDate,
			wantValid: true,
			wantDate:  time.Date(2025, 1, 29, 10, 0, 0, 0, time.UTC),
		},
		{
			name:      "1 month",
			dueDate:   "1 month",
			refDate:   refDate,
			wantValid: true,
			wantDate:  time.Date(2025, 2, 15, 10, 0, 0, 0, time.UTC),
		},
		{
			name:      "2 months",
			dueDate:   "2 months",
			refDate:   refDate,
			wantValid: true,
			wantDate:  time.Date(2025, 3, 15, 10, 0, 0, 0, time.UTC),
		},
		{
			name:      "case insensitive - DAYS",
			dueDate:   "5 DAYS",
			refDate:   refDate,
			wantValid: true,
			wantDate:  time.Date(2025, 1, 20, 10, 0, 0, 0, time.UTC),
		},
		{
			name:      "case insensitive - Week",
			dueDate:   "1 Week",
			refDate:   refDate,
			wantValid: true,
			wantDate:  time.Date(2025, 1, 22, 10, 0, 0, 0, time.UTC),
		},
		{
			name:      "with extra whitespace",
			dueDate:   "  3 days  ",
			refDate:   refDate,
			wantValid: true,
			wantDate:  time.Date(2025, 1, 18, 10, 0, 0, 0, time.UTC),
		},
		{
			name:      "empty string",
			dueDate:   "",
			refDate:   refDate,
			wantValid: false,
		},
		{
			name:      "invalid format - tomorrow",
			dueDate:   "tomorrow",
			refDate:   refDate,
			wantValid: false,
		},
		{
			name:      "invalid format - next week",
			dueDate:   "next week",
			refDate:   refDate,
			wantValid: false,
		},
		{
			name:      "invalid format - end of month",
			dueDate:   "end of month",
			refDate:   refDate,
			wantValid: false,
		},
		{
			name:      "invalid format - ASAP",
			dueDate:   "ASAP",
			refDate:   refDate,
			wantValid: false,
		},
		{
			name:      "invalid format - just number",
			dueDate:   "5",
			refDate:   refDate,
			wantValid: false,
		},
		{
			name:      "invalid format - just unit",
			dueDate:   "days",
			refDate:   refDate,
			wantValid: false,
		},
		{
			name:      "invalid format - negative number",
			dueDate:   "-3 days",
			refDate:   refDate,
			wantValid: false,
		},
		{
			name:      "zero days",
			dueDate:   "0 days",
			refDate:   refDate,
			wantValid: true,
			wantDate:  refDate,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseRelativeDueDate(tt.dueDate, tt.refDate)

			if result.Valid != tt.wantValid {
				t.Errorf("parseRelativeDueDate(%q).Valid = %v, want %v", tt.dueDate, result.Valid, tt.wantValid)
			}

			if tt.wantValid && !result.Time.Equal(tt.wantDate) {
				t.Errorf("parseRelativeDueDate(%q).Time = %v, want %v", tt.dueDate, result.Time, tt.wantDate)
			}
		})
	}
}
