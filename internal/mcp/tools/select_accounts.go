package tools

import (
	"context"
	"log/slog"
	"time"
)

// SelectAccountsHandler handles the select_accounts MCP tool
// This tool filters the cached search results to a curated subset
type SelectAccountsHandler struct {
	logger *slog.Logger
	// Cached search results from the last search_portfolio_interactions call
	lastSearchResults map[string]SearchResult
}

// NewSelectAccountsHandler creates a new handler for select accounts
func NewSelectAccountsHandler(cachedResults map[string]SearchResult, logger *slog.Logger) *SelectAccountsHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &SelectAccountsHandler{
		logger:            logger,
		lastSearchResults: cachedResults,
	}
}

// SetSearchCache updates the cached search results
func (h *SelectAccountsHandler) SetSearchCache(results map[string]SearchResult) {
	h.lastSearchResults = results
}

// Execute runs the select_accounts tool
func (h *SelectAccountsHandler) Execute(ctx context.Context, input *SelectAccountsInput) (*ToolResult, error) {
	start := time.Now()

	if len(h.lastSearchResults) == 0 {
		return NewToolError("No recent semantic search results available to filter"), nil
	}

	if input == nil {
		return NewToolError("account_ids must be an array of account IDs"), nil
	}

	h.logger.Info("executing select_accounts",
		"account_ids", input.AccountIDs,
		"reason", input.Reason,
		"cached_count", len(h.lastSearchResults))

	// Select accounts from cached results, deduplicating
	selected := make([]SearchResult, 0, len(input.AccountIDs))
	seen := make(map[string]struct{}, len(input.AccountIDs))

	for _, id := range input.AccountIDs {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}

		if account, ok := h.lastSearchResults[id]; ok {
			selected = append(selected, account)
		}
	}

	// Ensure selected is never nil (JSON schema requires array, not null)
	if selected == nil {
		selected = []SearchResult{}
	}

	output := &SelectAccountsOutput{
		Accounts:   selected,
		TotalCount: len(selected),
	}

	h.logger.Info("select_accounts completed",
		"selected_count", output.TotalCount,
		"duration", time.Since(start))

	return NewToolResult(output), nil
}
