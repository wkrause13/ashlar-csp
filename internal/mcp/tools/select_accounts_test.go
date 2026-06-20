package tools

import (
	"context"
	"testing"
)

func TestSelectAccounts(t *testing.T) {
	// Setup test data - mock search results that would be cached
	cachedResults := map[string]SearchResult{
		"uuid-1": {
			AccountSummary: AccountSummary{
				ID:     "uuid-1",
				Name:   "Acme Corp",
				ARR:    100000,
				Health: "at_risk",
			},
			Score:      0.95,
			MatchCount: 5,
			Snippet:    "Pricing discussion...",
			SourceType: "email",
		},
		"uuid-2": {
			AccountSummary: AccountSummary{
				ID:     "uuid-2",
				Name:   "Beta Inc",
				ARR:    200000,
				Health: "healthy",
			},
			Score:      0.85,
			MatchCount: 3,
			Snippet:    "Feature request...",
			SourceType: "call",
		},
		"uuid-3": {
			AccountSummary: AccountSummary{
				ID:     "uuid-3",
				Name:   "Gamma LLC",
				ARR:    150000,
				Health: "needs_attention",
			},
			Score:      0.75,
			MatchCount: 2,
			Snippet:    "Support issue...",
			SourceType: "ticket",
		},
	}

	tests := []struct {
		name         string
		input        *SelectAccountsInput
		cachedSearch map[string]SearchResult
		wantCount    int
		wantNames    []string
		wantErr      bool
	}{
		{
			name:         "select single account",
			input:        &SelectAccountsInput{AccountIDs: []string{"uuid-1"}},
			cachedSearch: cachedResults,
			wantCount:    1,
			wantNames:    []string{"Acme Corp"},
			wantErr:      false,
		},
		{
			name:         "select multiple accounts",
			input:        &SelectAccountsInput{AccountIDs: []string{"uuid-1", "uuid-3"}},
			cachedSearch: cachedResults,
			wantCount:    2,
			wantNames:    []string{"Acme Corp", "Gamma LLC"},
			wantErr:      false,
		},
		{
			name:         "select all available accounts",
			input:        &SelectAccountsInput{AccountIDs: []string{"uuid-1", "uuid-2", "uuid-3"}},
			cachedSearch: cachedResults,
			wantCount:    3,
			wantNames:    []string{"Acme Corp", "Beta Inc", "Gamma LLC"},
			wantErr:      false,
		},
		{
			name:         "select with reason",
			input:        &SelectAccountsInput{AccountIDs: []string{"uuid-1"}, Reason: "High priority"},
			cachedSearch: cachedResults,
			wantCount:    1,
			wantNames:    []string{"Acme Corp"},
			wantErr:      false,
		},
		{
			name:         "select non-existent account is ignored",
			input:        &SelectAccountsInput{AccountIDs: []string{"uuid-1", "uuid-invalid"}},
			cachedSearch: cachedResults,
			wantCount:    1,
			wantNames:    []string{"Acme Corp"},
			wantErr:      false,
		},
		{
			name:         "empty account IDs",
			input:        &SelectAccountsInput{AccountIDs: []string{}},
			cachedSearch: cachedResults,
			wantCount:    0,
			wantErr:      false,
		},
		{
			name:         "nil input",
			input:        nil,
			cachedSearch: cachedResults,
			wantCount:    0,
			wantErr:      true,
		},
		{
			name:         "no cached search results",
			input:        &SelectAccountsInput{AccountIDs: []string{"uuid-1"}},
			cachedSearch: nil,
			wantCount:    0,
			wantErr:      true,
		},
		{
			name:         "empty cached search results",
			input:        &SelectAccountsInput{AccountIDs: []string{"uuid-1"}},
			cachedSearch: map[string]SearchResult{},
			wantCount:    0,
			wantErr:      true,
		},
		{
			name:         "duplicate account IDs are deduplicated",
			input:        &SelectAccountsInput{AccountIDs: []string{"uuid-1", "uuid-1", "uuid-1"}},
			cachedSearch: cachedResults,
			wantCount:    1,
			wantNames:    []string{"Acme Corp"},
			wantErr:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create handler with cached results
			handler := NewSelectAccountsHandler(tt.cachedSearch, nil)
			result, err := handler.Execute(context.Background(), tt.input)

			if tt.wantErr {
				if err == nil && (result == nil || !result.IsError) {
					t.Errorf("expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result == nil || result.Data == nil {
				t.Errorf("expected non-nil result data")
				return
			}

			output, ok := result.Data.(*SelectAccountsOutput)
			if !ok {
				t.Errorf("expected SelectAccountsOutput but got %T", result.Data)
				return
			}

			if output.TotalCount != tt.wantCount {
				t.Errorf("totalCount = %d, want %d", output.TotalCount, tt.wantCount)
			}

			if output.Accounts == nil {
				t.Errorf("expected accounts to be a non-nil slice")
			}

			// Verify account names if specified
			if len(tt.wantNames) > 0 {
				for i, wantName := range tt.wantNames {
					if i >= len(output.Accounts) {
						t.Errorf("missing account at index %d, want %s", i, wantName)
						continue
					}
					if output.Accounts[i].Name != wantName {
						t.Errorf("account[%d].name = %s, want %s", i, output.Accounts[i].Name, wantName)
					}
				}
			}
		})
	}
}
