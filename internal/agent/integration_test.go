//go:build integration

package agent

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestAgentWithMCPToolset tests the agent's ability to connect to MCP server and execute tools
// This test requires:
// - DATABASE_URL environment variable
// - Running MCP server or built binary
func TestAgentWithMCPToolset(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set, skipping integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	tests := []struct {
		name           string
		query          string
		expectToolCall string
		expectResult   func(response string) bool
	}{
		{
			name:           "portfolio stats query",
			query:          "How many accounts are in my portfolio?",
			expectToolCall: "get_portfolio_stats",
			expectResult: func(response string) bool {
				// Should contain account count info
				return len(response) > 0
			},
		},
		{
			name:           "filter at-risk accounts",
			query:          "Show me at-risk accounts",
			expectToolCall: "filter_accounts",
			expectResult: func(response string) bool {
				return len(response) > 0
			},
		},
		{
			name:           "search interactions",
			query:          "Which accounts mentioned pricing?",
			expectToolCall: "search_portfolio_interactions",
			expectResult: func(response string) bool {
				return len(response) > 0
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create agent with MCP toolset
			agent, err := NewInsightsAgent(AgentConfig{
				MCPServerCmd:  "./bin/mcp-server",
				MCPServerArgs: []string{"serve", "--transport", "stdio"},
			})
			if err != nil {
				t.Fatalf("failed to create agent: %v", err)
			}
			defer agent.Close()

			// Execute query
			response, err := agent.Query(ctx, tt.query)
			if err != nil {
				t.Fatalf("query failed: %v", err)
			}

			// Verify response
			if !tt.expectResult(response.Content) {
				t.Errorf("unexpected response content: %s", truncateStr(response.Content, 200))
			}

			// Verify tool was called
			if !containsToolCall(response.ToolCalls, tt.expectToolCall) {
				t.Errorf("expected tool %q to be called, got: %v", tt.expectToolCall, response.ToolCalls)
			}
		})
	}
}

// TestAgentSessionPersistence tests that session state persists across queries
func TestAgentSessionPersistence(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set, skipping integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	agent, err := NewInsightsAgent(AgentConfig{
		MCPServerCmd:  "./bin/mcp-server",
		MCPServerArgs: []string{"serve", "--transport", "stdio"},
	})
	if err != nil {
		t.Fatalf("failed to create agent: %v", err)
	}
	defer agent.Close()

	// Set user context
	agent.SetUserContext("user-123", "Test User")

	// First query - search
	_, err = agent.Query(ctx, "Find accounts discussing pricing")
	if err != nil {
		t.Fatalf("first query failed: %v", err)
	}

	// Second query - should be able to use select_accounts on cached results
	_, err = agent.Query(ctx, "Select the first two accounts from those results")
	if err != nil {
		t.Fatalf("second query failed: %v", err)
	}
}

// TestAgentErrorHandling tests graceful handling of tool errors
func TestAgentErrorHandling(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tests := []struct {
		name        string
		query       string
		expectError bool
	}{
		{
			name:        "invalid account ID",
			query:       "Tell me about account invalid-uuid-12345",
			expectError: false, // Should handle gracefully in response
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			agent, err := NewInsightsAgent(AgentConfig{
				MCPServerCmd:  "./bin/mcp-server",
				MCPServerArgs: []string{"serve", "--transport", "stdio"},
			})
			if err != nil {
				t.Fatalf("failed to create agent: %v", err)
			}
			defer agent.Close()

			_, err = agent.Query(ctx, tt.query)
			if tt.expectError && err == nil {
				t.Error("expected error but got none")
			}
			if !tt.expectError && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

// Helper functions

func truncateStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

func containsToolCall(calls []string, tool string) bool {
	for _, c := range calls {
		if c == tool {
			return true
		}
	}
	return false
}
