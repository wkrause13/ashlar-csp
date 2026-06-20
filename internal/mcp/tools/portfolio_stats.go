package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// PortfolioStatsQuerier defines the database interface for portfolio stats
type PortfolioStatsQuerier interface {
	GetPortfolioSummary(ctx context.Context) (db.GetPortfolioSummaryRow, error)
	GetPortfolioSummaryByCompanies(ctx context.Context, companyIDs []pgtype.UUID) (db.GetPortfolioSummaryByCompaniesRow, error)
}

// PortfolioStatsHandler handles the get_portfolio_stats MCP tool
type PortfolioStatsHandler struct {
	queries PortfolioStatsQuerier
	logger  *slog.Logger
	// Scope filters (set by session context)
	accountIDs []string
	viewName   string
}

// NewPortfolioStatsHandler creates a new handler for portfolio stats
func NewPortfolioStatsHandler(queries PortfolioStatsQuerier, logger *slog.Logger) *PortfolioStatsHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &PortfolioStatsHandler{
		queries: queries,
		logger:  logger,
	}
}

// WithScope sets account scope for filtered queries
func (h *PortfolioStatsHandler) WithScope(accountIDs []string, viewName string) *PortfolioStatsHandler {
	h.accountIDs = accountIDs
	h.viewName = viewName
	return h
}

// Execute runs the get_portfolio_stats tool
// Input: optional PortfolioStatsInput with scope_account_ids
// Output: PortfolioStatsOutput with account counts, ARR, and health distribution
func (h *PortfolioStatsHandler) Execute(ctx context.Context, input any) (*ToolResult, error) {
	start := time.Now()
	h.logger.Info("executing get_portfolio_stats")

	// Create timeout context for database query
	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// Use input scope if provided (from agent tool call), otherwise fall back to handler-level scope
	accountIDs := h.accountIDs
	if statsInput, ok := input.(*PortfolioStatsInput); ok && statsInput != nil && len(statsInput.ScopeAccountIDs) > 0 {
		accountIDs = statsInput.ScopeAccountIDs
	}

	var output PortfolioStatsOutput

	if len(accountIDs) > 0 {
		// Convert string IDs to pgtype.UUID
		uuids, err := parseUUIDSlice(accountIDs)
		if err != nil {
			h.logger.Error("failed to parse account IDs", "error", err)
			return NewToolError(fmt.Sprintf("Failed to resolve account scope: %v", err)), nil
		}

		summary, err := h.queries.GetPortfolioSummaryByCompanies(queryCtx, uuids)
		if err != nil {
			h.logger.Error("failed to get portfolio summary by companies", "error", err, "duration", time.Since(start))
			return NewToolError(fmt.Sprintf("Failed to retrieve portfolio statistics: %v", err)), nil
		}

		output = PortfolioStatsOutput{
			TotalAccounts: int(summary.TotalAccounts),
			TotalARR:      numericToFloat64(summary.TotalArr),
			HealthDistribution: HealthDistribution{
				AtRisk: HealthBucket{
					Count: int(summary.AtRiskCount),
					ARR:   numericToFloat64(summary.AtRiskArr),
				},
				NeedsAttention: HealthBucket{
					Count: int(summary.NeedsAttentionCount),
					ARR:   numericToFloat64(summary.NeedsAttentionArr),
				},
				Healthy: HealthBucket{
					Count: int(summary.HealthyCount),
					ARR:   numericToFloat64(summary.HealthyArr),
				},
			},
		}

		// Add scope context
		if h.viewName != "" {
			output.Scope = fmt.Sprintf("Across your %d %s", len(accountIDs), h.viewName)
		} else {
			output.Scope = fmt.Sprintf("Across your %d filtered accounts", len(accountIDs))
		}
	} else {
		summary, err := h.queries.GetPortfolioSummary(queryCtx)
		if err != nil {
			h.logger.Error("failed to get portfolio summary", "error", err, "duration", time.Since(start))
			return NewToolError(fmt.Sprintf("Failed to retrieve portfolio statistics: %v", err)), nil
		}

		output = PortfolioStatsOutput{
			TotalAccounts: int(summary.TotalAccounts),
			TotalARR:      numericToFloat64(summary.TotalArr),
			HealthDistribution: HealthDistribution{
				AtRisk: HealthBucket{
					Count: int(summary.AtRiskCount),
					ARR:   numericToFloat64(summary.AtRiskArr),
				},
				NeedsAttention: HealthBucket{
					Count: int(summary.NeedsAttentionCount),
					ARR:   numericToFloat64(summary.NeedsAttentionArr),
				},
				Healthy: HealthBucket{
					Count: int(summary.HealthyCount),
					ARR:   numericToFloat64(summary.HealthyArr),
				},
			},
		}
	}

	h.logger.Info("get_portfolio_stats completed",
		"total_accounts", output.TotalAccounts,
		"total_arr", output.TotalARR,
		"duration", time.Since(start))

	return NewToolResult(&output), nil
}

// numericToFloat64 converts pgtype.Numeric to float64
func numericToFloat64(n pgtype.Numeric) float64 {
	if !n.Valid {
		return 0
	}
	f, _ := n.Float64Value()
	return f.Float64
}

// parseUUIDSlice converts string slice to pgtype.UUID slice
func parseUUIDSlice(ids []string) ([]pgtype.UUID, error) {
	result := make([]pgtype.UUID, 0, len(ids))
	for _, id := range ids {
		var uuid pgtype.UUID
		if err := uuid.Scan(id); err != nil {
			return nil, fmt.Errorf("invalid UUID %q: %w", id, err)
		}
		result = append(result, uuid)
	}
	return result, nil
}
