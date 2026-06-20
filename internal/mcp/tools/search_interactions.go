package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pgvector/pgvector-go"

	"github.com/solo-io/customer360/internal/db"
)

// SearchInteractionsQuerier defines the database interface for search interactions
type SearchInteractionsQuerier interface {
	SearchPortfolioInteractions(ctx context.Context, params db.SearchPortfolioInteractionsParams) ([]db.SearchPortfolioInteractionsRow, error)
	SearchPortfolioInteractionsWithScope(ctx context.Context, params db.SearchPortfolioInteractionsWithScopeParams) ([]db.SearchPortfolioInteractionsWithScopeRow, error)
}

// SearchInteractionsHandler handles the search_portfolio_interactions MCP tool
type SearchInteractionsHandler struct {
	queries         SearchInteractionsQuerier
	embeddingClient EmbeddingService
	logger          *slog.Logger
	// Session context
	accountIDs []string   // Scope filter
	startTime  *time.Time // Time filter
	endTime    *time.Time // Time filter
	// Cache for select_accounts
	lastSearchResults map[string]SearchResult
}

// NewSearchInteractionsHandler creates a new handler for search interactions
func NewSearchInteractionsHandler(queries SearchInteractionsQuerier, embeddingClient EmbeddingService, logger *slog.Logger) *SearchInteractionsHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &SearchInteractionsHandler{
		queries:           queries,
		embeddingClient:   embeddingClient,
		logger:            logger,
		lastSearchResults: make(map[string]SearchResult),
	}
}

// SetScope sets account scope for filtered queries
func (h *SearchInteractionsHandler) SetScope(accountIDs []string) {
	h.accountIDs = accountIDs
}

// SetTimeFilter sets time filter for queries
func (h *SearchInteractionsHandler) SetTimeFilter(startTime, endTime *time.Time) {
	h.startTime = startTime
	h.endTime = endTime
}

// GetSearchCache returns the cached search results for use by select_accounts
func (h *SearchInteractionsHandler) GetSearchCache() map[string]SearchResult {
	return h.lastSearchResults
}

// Execute runs the search_portfolio_interactions tool
func (h *SearchInteractionsHandler) Execute(ctx context.Context, input *SearchInteractionsInput) (*ToolResult, error) {
	startTime := time.Now()

	if input == nil || strings.TrimSpace(input.Query) == "" {
		return NewToolError("Search query is required"), nil
	}

	query := strings.TrimSpace(input.Query)
	h.logger.Info("executing search_portfolio_interactions",
		"query", query,
		"interaction_types", input.InteractionTypes)

	// Validate interaction types
	if len(input.InteractionTypes) > 0 {
		allowed := map[string]bool{
			"gmail_email":     true,
			"gong_call":       true,
			"zendesk_comment": true,
			"calendar_event":  true,
			"activity_log":    true,
		}
		for _, t := range input.InteractionTypes {
			if !allowed[t] {
				return NewToolError(fmt.Sprintf("Invalid interaction type %q. Allowed values: gmail_email, gong_call, zendesk_comment, calendar_event, activity_log", t)), nil
			}
		}
	}

	// Parse limit (default 20, max 50)
	limit := DefaultLimit(input.Limit, 20)
	limit = MaxLimit(limit, 50)

	// Check embedding client
	if h.embeddingClient == nil {
		h.logger.Error("embedding client not configured")
		return NewToolError("Semantic search service not available"), nil
	}

	// Generate embedding for the search query
	embedCtx, embedCancel := context.WithTimeout(ctx, 30*time.Second)
	embResult, err := h.embeddingClient.Embed(embedCtx, query)
	embedCancel()
	embedDuration := time.Since(startTime)

	if err != nil {
		h.logger.Error("embedding failed",
			"error", err,
			"query", query,
			"duration_ms", embedDuration.Milliseconds())
		return NewToolError(fmt.Sprintf("Failed to process search query: %v", err)), nil
	}

	h.logger.Debug("embedding complete",
		"query", query,
		"duration_ms", embedDuration.Milliseconds(),
		"dimensions", len(embResult.Embedding))

	// Convert to pgvector format
	embedding := pgvector.NewVector(embResult.Embedding)

	// Create timeout context for database query
	// Use extended timeout for semantic search due to full-table pgvector scans
	queryCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	// Use input scope if provided (from agent tool call), otherwise fall back to handler-level scope
	accountIDs := h.accountIDs
	if len(input.ScopeAccountIDs) > 0 {
		accountIDs = input.ScopeAccountIDs
	}

	var accounts []SearchResult
	dbStart := time.Now()

	if len(accountIDs) > 0 || h.startTime != nil || h.endTime != nil {
		// Scoped query
		var uuids []pgtype.UUID
		if len(accountIDs) > 0 {
			var parseErr error
			uuids, parseErr = parseUUIDSlice(accountIDs)
			if parseErr != nil {
				return NewToolError(fmt.Sprintf("Failed to resolve account scope: %v", parseErr)), nil
			}
		}

		startDate := parseDateFilter(h.startTime)
		endDate := parseDateFilter(h.endTime)

		results, queryErr := h.queries.SearchPortfolioInteractionsWithScope(queryCtx, db.SearchPortfolioInteractionsWithScopeParams{
			Lim:            int32(limit),
			QueryEmbedding: embedding,
			SourceTypes:    input.InteractionTypes,
			AccountIds:     uuids,
			StartTime:      startDate,
			EndTime:        endDate,
		})
		if queryErr != nil {
			h.logger.Error("search query failed", "error", queryErr, "duration", time.Since(dbStart))
			return NewToolError(fmt.Sprintf("Failed to search interactions: %v", queryErr)), nil
		}
		accounts = convertSearchResultsWithScope(results, query)
	} else {
		// Unscoped query
		results, queryErr := h.queries.SearchPortfolioInteractions(queryCtx, db.SearchPortfolioInteractionsParams{
			Lim:            int32(limit),
			QueryEmbedding: embedding,
			SourceTypes:    input.InteractionTypes,
		})
		if queryErr != nil {
			h.logger.Error("search query failed", "error", queryErr, "duration", time.Since(dbStart))
			return NewToolError(fmt.Sprintf("Failed to search interactions: %v", queryErr)), nil
		}
		accounts = convertSearchResults(results, query)
	}

	dbDuration := time.Since(dbStart)

	// Cache results for select_accounts
	h.lastSearchResults = make(map[string]SearchResult, len(accounts))
	for _, account := range accounts {
		h.lastSearchResults[account.ID] = account
	}

	// Ensure accounts is never nil (JSON schema requires array, not null)
	if accounts == nil {
		accounts = []SearchResult{}
	}

	output := &SearchInteractionsOutput{
		Accounts:    accounts,
		TotalCount:  len(accounts),
		SearchQuery: query,
	}

	h.logger.Info("search_portfolio_interactions completed",
		"query", query,
		"results_count", output.TotalCount,
		"embed_duration_ms", embedDuration.Milliseconds(),
		"db_duration_ms", dbDuration.Milliseconds(),
		"total_duration_ms", time.Since(startTime).Milliseconds())

	return NewToolResult(output), nil
}

func convertSearchResults(rows []db.SearchPortfolioInteractionsRow, query string) []SearchResult {
	accounts := make([]SearchResult, 0, len(rows))
	for _, r := range rows {
		account := SearchResult{
			AccountSummary: AccountSummary{
				ID:           uuidToString(r.ID),
				Name:         r.Name.String,
				ARR:          numericToFloat64(r.Arr),
				Health:       r.HealthStatus.String,
				MatchContext: fmt.Sprintf("Matched '%s' in %s", query, formatSourceType(r.BestMatchSource)),
			},
			Score:           convertScore(r.Score),
			MatchCount:      int(r.MatchCount),
			Snippet:         r.Snippet,
			SourceType:      formatSourceType(r.BestMatchSource),
			MatchSourceType: r.BestMatchSource, // Raw DB value for frontend modal links
		}
		if r.BestMatchInteractionID.Valid {
			account.MatchInteractionID = uuidToString(r.BestMatchInteractionID)
		}
		if r.BestMatchSourceRecordID.Valid {
			account.MatchSourceRecordID = uuidToString(r.BestMatchSourceRecordID)
		}
		if r.BestMatchConversationKey.Valid {
			account.MatchConversationKey = r.BestMatchConversationKey.String
		}
		if r.BestMatchStartMs.Valid {
			account.MatchStartMs = int(r.BestMatchStartMs.Int64)
		}
		if r.BestMatchDate.Valid {
			account.MatchDate = r.BestMatchDate.Time.Format("2006-01-02")
		}
		if r.RenewalDate != nil {
			switch rd := r.RenewalDate.(type) {
			case time.Time:
				account.RenewalDate = rd.Format("2006-01-02")
			case pgtype.Date:
				if rd.Valid {
					account.RenewalDate = rd.Time.Format("2006-01-02")
				}
			}
		}
		if products := parseFamilyNames(r.FamilyNames); len(products) > 0 {
			account.ProductsOwned = products
		}
		account.AdditionalMatches = parseAdditionalMatches(r.AdditionalMatches)
		accounts = append(accounts, account)
	}
	return accounts
}

func convertSearchResultsWithScope(rows []db.SearchPortfolioInteractionsWithScopeRow, query string) []SearchResult {
	accounts := make([]SearchResult, 0, len(rows))
	for _, r := range rows {
		account := SearchResult{
			AccountSummary: AccountSummary{
				ID:           uuidToString(r.ID),
				Name:         r.Name.String,
				ARR:          numericToFloat64(r.Arr),
				Health:       r.HealthStatus.String,
				MatchContext: fmt.Sprintf("Matched '%s' in %s", query, formatSourceType(r.BestMatchSource)),
			},
			Score:           convertScore(r.Score),
			MatchCount:      int(r.MatchCount),
			Snippet:         r.Snippet,
			SourceType:      formatSourceType(r.BestMatchSource),
			MatchSourceType: r.BestMatchSource, // Raw DB value for frontend modal links
		}
		if r.BestMatchInteractionID.Valid {
			account.MatchInteractionID = uuidToString(r.BestMatchInteractionID)
		}
		if r.BestMatchSourceRecordID.Valid {
			account.MatchSourceRecordID = uuidToString(r.BestMatchSourceRecordID)
		}
		if r.BestMatchConversationKey.Valid {
			account.MatchConversationKey = r.BestMatchConversationKey.String
		}
		if r.BestMatchStartMs.Valid {
			account.MatchStartMs = int(r.BestMatchStartMs.Int64)
		}
		if r.BestMatchDate.Valid {
			account.MatchDate = r.BestMatchDate.Time.Format("2006-01-02")
		}
		if r.RenewalDate != nil {
			switch rd := r.RenewalDate.(type) {
			case time.Time:
				account.RenewalDate = rd.Format("2006-01-02")
			case pgtype.Date:
				if rd.Valid {
					account.RenewalDate = rd.Time.Format("2006-01-02")
				}
			}
		}
		if products := parseFamilyNames(r.FamilyNames); len(products) > 0 {
			account.ProductsOwned = products
		}
		account.AdditionalMatches = parseAdditionalMatches(r.AdditionalMatches)
		accounts = append(accounts, account)
	}
	return accounts
}

// parseAdditionalMatches decodes the jsonb_agg payload from
// SearchPortfolio* into a typed slice. Nil/empty input yields nil so the
// outer struct's omitempty drops the field from the JSON response.
func parseAdditionalMatches(raw []byte) []SearchAdditionalMatch {
	if len(raw) == 0 {
		return nil
	}
	var rawMatches []struct {
		SourceType      string  `json:"sourceType"`
		InteractionID   string  `json:"interactionId"`
		SourceRecordID  *string `json:"sourceRecordId"`
		ConversationKey *string `json:"conversationKey"`
		Snippet         string  `json:"snippet"`
		Title           *string `json:"title"`
		Score           float64 `json:"score"`
		OccurredAt      *string `json:"occurredAt"`
	}
	if err := json.Unmarshal(raw, &rawMatches); err != nil || len(rawMatches) == 0 {
		return nil
	}
	out := make([]SearchAdditionalMatch, 0, len(rawMatches))
	for _, m := range rawMatches {
		match := SearchAdditionalMatch{
			SourceType:    m.SourceType,
			InteractionID: m.InteractionID,
			Snippet:       m.Snippet,
			Score:         m.Score,
		}
		if m.SourceRecordID != nil {
			match.SourceRecordID = *m.SourceRecordID
		}
		if m.ConversationKey != nil {
			match.ConversationKey = *m.ConversationKey
		}
		if m.Title != nil {
			match.Title = *m.Title
		}
		if m.OccurredAt != nil {
			// Postgres jsonb encodes timestamptz as ISO 8601; pass through
			// as a date-only string for consistency with MatchDate.
			if t, err := time.Parse(time.RFC3339, *m.OccurredAt); err == nil {
				match.OccurredAt = t.Format("2006-01-02")
			} else {
				match.OccurredAt = *m.OccurredAt
			}
		}
		out = append(out, match)
	}
	return out
}

func convertScore(score interface{}) float64 {
	switch s := score.(type) {
	case float64:
		return s
	case float32:
		return float64(s)
	case int64:
		return float64(s)
	case pgtype.Float4:
		if s.Valid {
			return float64(s.Float32)
		}
	case pgtype.Float8:
		if s.Valid {
			return s.Float64
		}
	}
	return 0.0
}

func parseDateFilter(t *time.Time) pgtype.Date {
	if t == nil {
		return pgtype.Date{}
	}
	normalized := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	return pgtype.Date{Time: normalized, Valid: true}
}
