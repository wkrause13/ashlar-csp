package agent

import (
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// TestBuildInsightsInstruction tests system prompt generation with various filters
func TestBuildInsightsInstruction(t *testing.T) {
	// Freeze time for deterministic tests
	testDate := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		filters  *FilterContext
		contains []string
	}{
		{
			name:    "no filters - base prompt only",
			filters: nil,
			contains: []string{
				"AI assistant helping Customer Success Managers",
				"Today's date is 2026-01-15",
				"get_portfolio_stats",
				"filter_accounts",
				"search_portfolio_interactions",
			},
		},
		{
			name: "with view filter",
			filters: &FilterContext{
				ViewName:   "At Risk Accounts",
				AccountIDs: []string{"uuid1", "uuid2", "uuid3"},
			},
			contains: []string{
				"Today's date is 2026-01-15",
				"At Risk Accounts",
				"3 accounts",
			},
		},
		{
			name: "with time filter",
			filters: &FilterContext{
				TimeDescription: "last 30 days",
			},
			contains: []string{
				"Today's date is 2026-01-15",
				"last 30 days",
			},
		},
		{
			name: "with both filters",
			filters: &FilterContext{
				ViewName:        "Enterprise Accounts",
				AccountIDs:      []string{"a", "b"},
				TimeDescription: "Q4 2025",
			},
			contains: []string{
				"Enterprise Accounts",
				"2 accounts",
				"Q4 2025",
				"scoped to this context",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := BuildInsightsInstruction(testDate, tt.filters)

			for _, expected := range tt.contains {
				if !strings.Contains(result, expected) {
					t.Errorf("expected prompt to contain %q, but it didn't.\nPrompt snippet: %s...",
						expected, truncate(result, 500))
				}
			}
		})
	}
}

func TestNewInsightsAgentDefaultsToStableGeminiFlash(t *testing.T) {
	t.Setenv("VERTEX_PROJECT_ID", "customer-success-386314")

	agent, err := NewInsightsAgent(AgentConfig{
		MCPURL: "http://127.0.0.1:1/sse",
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatalf("NewInsightsAgent() error = %v", err)
	}
	t.Cleanup(func() {
		if err := agent.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})

	if agent.modelName != "gemini-3.5-flash" {
		t.Fatalf("default modelName = %q, want %q", agent.modelName, "gemini-3.5-flash")
	}
}

// TestFilterContextHasFilters tests filter context detection
func TestFilterContextHasFilters(t *testing.T) {
	tests := []struct {
		name              string
		filters           *FilterContext
		wantAccountFilter bool
		wantTimeFilter    bool
	}{
		{
			name:              "nil filter",
			filters:           nil,
			wantAccountFilter: false,
			wantTimeFilter:    false,
		},
		{
			name:              "empty filter",
			filters:           &FilterContext{},
			wantAccountFilter: false,
			wantTimeFilter:    false,
		},
		{
			name: "with account IDs",
			filters: &FilterContext{
				AccountIDs: []string{"id1", "id2"},
			},
			wantAccountFilter: true,
			wantTimeFilter:    false,
		},
		{
			name: "with time description",
			filters: &FilterContext{
				TimeDescription: "last 7 days",
			},
			wantAccountFilter: false,
			wantTimeFilter:    true,
		},
		{
			name: "with start time",
			filters: &FilterContext{
				StartTime: timePtr(time.Now()),
			},
			wantAccountFilter: false,
			wantTimeFilter:    true,
		},
		{
			name: "with both",
			filters: &FilterContext{
				AccountIDs:      []string{"id1"},
				TimeDescription: "last 30 days",
			},
			wantAccountFilter: true,
			wantTimeFilter:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotAccount := tt.filters.HasAccountFilter()
			gotTime := tt.filters.HasTimeFilter()

			if gotAccount != tt.wantAccountFilter {
				t.Errorf("HasAccountFilter() = %v, want %v", gotAccount, tt.wantAccountFilter)
			}
			if gotTime != tt.wantTimeFilter {
				t.Errorf("HasTimeFilter() = %v, want %v", gotTime, tt.wantTimeFilter)
			}
		})
	}
}

// TestSessionStateManagement tests session state operations
func TestSessionStateManagement(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(*Session)
		assertions func(*testing.T, *Session)
	}{
		{
			name: "new session has empty state",
			setup: func(s *Session) {
				// No setup - use defaults
			},
			assertions: func(t *testing.T, s *Session) {
				if s.UserID != "" {
					t.Errorf("expected empty UserID, got %q", s.UserID)
				}
				if s.UserName != "" {
					t.Errorf("expected empty UserName, got %q", s.UserName)
				}
				if len(s.LastSearchResults) != 0 {
					t.Errorf("expected empty LastSearchResults, got %d items", len(s.LastSearchResults))
				}
			},
		},
		{
			name: "set user context",
			setup: func(s *Session) {
				s.SetUserContext("user-123", "John Doe")
			},
			assertions: func(t *testing.T, s *Session) {
				if s.UserID != "user-123" {
					t.Errorf("UserID = %q, want %q", s.UserID, "user-123")
				}
				if s.UserName != "John Doe" {
					t.Errorf("UserName = %q, want %q", s.UserName, "John Doe")
				}
			},
		},
		{
			name: "cache search results",
			setup: func(s *Session) {
				s.CacheSearchResult("acc1", map[string]any{"name": "Account 1", "score": 0.95})
				s.CacheSearchResult("acc2", map[string]any{"name": "Account 2", "score": 0.85})
			},
			assertions: func(t *testing.T, s *Session) {
				if len(s.LastSearchResults) != 2 {
					t.Errorf("expected 2 cached results, got %d", len(s.LastSearchResults))
				}
				result, ok := s.GetCachedResult("acc1")
				if !ok {
					t.Error("expected to find acc1 in cache")
				}
				if name, _ := result["name"].(string); name != "Account 1" {
					t.Errorf("cached name = %q, want %q", name, "Account 1")
				}
			},
		},
		{
			name: "clear search cache",
			setup: func(s *Session) {
				s.CacheSearchResult("acc1", map[string]any{"name": "Test"})
				s.ClearSearchCache()
			},
			assertions: func(t *testing.T, s *Session) {
				if len(s.LastSearchResults) != 0 {
					t.Errorf("expected empty cache after clear, got %d items", len(s.LastSearchResults))
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			session := NewSession()
			tt.setup(session)
			tt.assertions(t, session)
		})
	}
}

// Helper functions

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

func timePtr(t time.Time) *time.Time {
	return &t
}
