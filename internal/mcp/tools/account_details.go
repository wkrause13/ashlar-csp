package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// AccountDetailsQuerier defines the database interface for account details
type AccountDetailsQuerier interface {
	GetAccountDetailsForInsights(ctx context.Context, accountIDs []pgtype.UUID) ([]db.GetAccountDetailsForInsightsRow, error)
	ResolveCompanyNameToID(ctx context.Context, name string) (pgtype.UUID, error)
}

// AccountDetailsHandler handles the get_account_details MCP tool
type AccountDetailsHandler struct {
	queries AccountDetailsQuerier
	logger  *slog.Logger
}

// NewAccountDetailsHandler creates a new handler for account details
func NewAccountDetailsHandler(queries AccountDetailsQuerier, logger *slog.Logger) *AccountDetailsHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AccountDetailsHandler{
		queries: queries,
		logger:  logger,
	}
}

// Execute runs the get_account_details tool
func (h *AccountDetailsHandler) Execute(ctx context.Context, input *AccountDetailsInput) (*ToolResult, error) {
	start := time.Now()

	if input == nil || len(input.AccountIDs) == 0 {
		return NewToolError("account_ids must be a non-empty array of account IDs"), nil
	}

	if len(input.AccountIDs) > 5 {
		return NewToolError("Maximum 5 accounts can be queried at once"), nil
	}

	h.logger.Info("executing get_account_details", "account_ids", input.AccountIDs)

	// Convert string IDs to pgtype.UUID, resolving names if needed
	accountUUIDs := make([]pgtype.UUID, 0, len(input.AccountIDs))
	for _, id := range input.AccountIDs {
		var uuid pgtype.UUID
		if err := uuid.Scan(id); err != nil {
			// Not a valid UUID - try to resolve as company name
			resolveCtx, resolveCancel := context.WithTimeout(ctx, 5*time.Second)
			resolvedID, resolveErr := h.queries.ResolveCompanyNameToID(resolveCtx, id)
			resolveCancel()
			if resolveErr != nil {
				h.logger.Debug("failed to resolve company name",
					"name", id,
					"error", resolveErr)
				return NewToolError(fmt.Sprintf("Could not find account: %s", id)), nil
			}
			accountUUIDs = append(accountUUIDs, resolvedID)
		} else {
			accountUUIDs = append(accountUUIDs, uuid)
		}
	}

	// Create timeout context for database query
	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	results, err := h.queries.GetAccountDetailsForInsights(queryCtx, accountUUIDs)
	if err != nil {
		h.logger.Error("failed to get account details", "error", err, "duration", time.Since(start))
		return NewToolError(fmt.Sprintf("Failed to get account details: %v", err)), nil
	}

	if len(results) == 0 {
		return NewToolError("No accounts found with the specified IDs"), nil
	}

	// Convert results
	accounts := make([]AccountDetails, 0, len(results))
	for _, row := range results {
		account := AccountDetails{
			AccountSummary: AccountSummary{
				ID:     uuidToString(row.ID),
				Name:   row.Name.String,
				Health: row.HealthStatus,
				ARR:    numericToFloat64(row.Arr),
			},
			OpenIssues: OpenIssuesSummary{
				Zendesk: int(row.ZendeskOpenCount),
				GitHub:  int(row.GithubOpenCount),
				Total:   int(row.ZendeskOpenCount + row.GithubOpenCount),
			},
			Activity: ActivitySummary{
				InteractionsLast30Days: int(row.InteractionCount30d),
			},
		}

		// Optional fields
		if row.Website.Valid && row.Website.String != "" {
			account.Website = row.Website.String
		}
		if row.Description.Valid && row.Description.String != "" {
			account.Description = row.Description.String
		}
		if row.CsmOwner.Valid && row.CsmOwner.String != "" {
			account.CSMOwner = row.CsmOwner.String
		}
		if row.CseOwner.Valid && row.CseOwner.String != "" {
			account.CSEOwner = row.CseOwner.String
		}
		if row.ProductionStatus.Valid && row.ProductionStatus.String != "" {
			account.ProductionStatus = row.ProductionStatus.String
		}
		if row.LifecyclePhase.Valid && row.LifecyclePhase.String != "" {
			account.LifecyclePhase = row.LifecyclePhase.String
		}
		if row.ProductsInProduction.Valid && row.ProductsInProduction.String != "" {
			account.ProductsInProd = row.ProductsInProduction.String
		}
		if row.TerritoryRegion.Valid && row.TerritoryRegion.String != "" {
			account.TerritoryRegion = row.TerritoryRegion.String
		}

		// Renewal date
		if row.NextRenewalDate != nil {
			if rd, ok := row.NextRenewalDate.(time.Time); ok {
				account.RenewalDate = rd.Format("2006-01-02")
			}
		}

		// Last interaction info
		if row.LastInteractionDate != nil {
			if lid, ok := row.LastInteractionDate.(time.Time); ok {
				account.Activity.LastInteractionDate = lid.Format("2006-01-02")
			}
		}
		if lit, ok := row.LastInteractionType.(string); ok && lit != "" {
			account.Activity.LastInteractionType = formatSourceType(lit)
		}

		// Recent interactions (parsed from JSON)
		if riBytes, ok := row.RecentInteractions.([]byte); ok && len(riBytes) > 0 {
			var interactions []InteractionInfo
			if json.Unmarshal(riBytes, &interactions) == nil && len(interactions) > 0 {
				account.RecentInteractions = interactions
			}
		}

		// Top contacts (parsed from JSON)
		if tcBytes, ok := row.TopContacts.([]byte); ok && len(tcBytes) > 0 {
			var contacts []ContactSummary
			if json.Unmarshal(tcBytes, &contacts) == nil && len(contacts) > 0 {
				account.TopContacts = contacts
			}
		}

		// Sentiment summary
		sentimentAvg, _ := row.SentimentAvg30d.(float32)
		sentimentTrend, _ := row.SentimentTrend.(string)
		if sentimentAvg != 0 || sentimentTrend != "" {
			sentiment := &SentimentSummary{}
			if sentimentAvg != 0 {
				sentiment.Avg30d = float64(sentimentAvg)
			}
			if sentimentTrend != "" {
				sentiment.Trend = sentimentTrend
			}
			account.Sentiment = sentiment
		}

		accounts = append(accounts, account)
	}

	// Ensure accounts is never nil (JSON schema requires array, not null)
	if accounts == nil {
		accounts = []AccountDetails{}
	}

	output := &AccountDetailsOutput{
		Accounts:   accounts,
		TotalCount: len(accounts),
	}

	h.logger.Info("get_account_details completed",
		"count", output.TotalCount,
		"duration", time.Since(start))

	return NewToolResult(output), nil
}
