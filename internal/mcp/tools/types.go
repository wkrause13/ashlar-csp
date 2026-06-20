// Package tools provides individual MCP tool handler implementations
// for portfolio analysis operations.
package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/ai"
	"github.com/solo-io/customer360/internal/db"
)

// EmbeddingService defines the interface for embedding operations
type EmbeddingService interface {
	Embed(ctx context.Context, text string) (*ai.EmbeddingResult, error)
}

// ToolContext provides shared dependencies for all tool handlers
type ToolContext struct {
	Pool            *pgxpool.Pool
	Queries         db.Querier
	EmbeddingClient EmbeddingService
	Logger          *slog.Logger
	// Session state for multi-turn conversations
	UserID            string
	UserName          string
	ViewID            string
	LastSearchResults map[string]SearchResult // Cached for select_accounts
}

// NewToolContext creates a new tool context with the given dependencies
func NewToolContext(pool *pgxpool.Pool, queries db.Querier, logger *slog.Logger) *ToolContext {
	return &ToolContext{
		Pool:              pool,
		Queries:           queries,
		Logger:            logger,
		LastSearchResults: make(map[string]SearchResult),
	}
}

// WithEmbedding adds an embedding client to the context
func (tc *ToolContext) WithEmbedding(client EmbeddingService) *ToolContext {
	tc.EmbeddingClient = client
	return tc
}

// WithUser sets the user context for "my accounts" queries
func (tc *ToolContext) WithUser(userID, userName string) *ToolContext {
	tc.UserID = userID
	tc.UserName = userName
	return tc
}

// WithView sets the active view filter
func (tc *ToolContext) WithView(viewID string) *ToolContext {
	tc.ViewID = viewID
	return tc
}

// ToolResult represents a generic tool execution result
type ToolResult struct {
	Data    any    `json:"data,omitempty"`
	Error   string `json:"error,omitempty"`
	IsError bool   `json:"isError,omitempty"`
}

// NewToolResult creates a successful tool result
func NewToolResult(data any) *ToolResult {
	return &ToolResult{Data: data}
}

// NewToolError creates an error tool result
func NewToolError(message string) *ToolResult {
	return &ToolResult{
		Error:   message,
		IsError: true,
	}
}

// --- Response Types (matching data-model.md) ---

// AccountSummary is the minimal account representation for list views
type AccountSummary struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	ARR           float64  `json:"arr"`
	Health        string   `json:"health"`
	RenewalDate   string   `json:"renewalDate,omitempty"`
	CSMOwner      string   `json:"csmOwner,omitempty"`
	MatchContext  string   `json:"matchContext,omitempty"`
	ProductsOwned []string `json:"productsOwned,omitempty"`
}

// AccountDetails is the extended account information for detailed queries
type AccountDetails struct {
	AccountSummary
	Website            string            `json:"website,omitempty"`
	Description        string            `json:"description,omitempty"`
	CSEOwner           string            `json:"cseOwner,omitempty"`
	ProductionStatus   string            `json:"productionStatus,omitempty"`
	LifecyclePhase     string            `json:"lifecyclePhase,omitempty"`
	ProductsInProd     string            `json:"productsInProduction,omitempty"`
	TerritoryRegion    string            `json:"territoryRegion,omitempty"`
	OpenIssues         OpenIssuesSummary `json:"openIssues"`
	Activity           ActivitySummary   `json:"activity"`
	RecentInteractions []InteractionInfo `json:"recentInteractions,omitempty"`
	TopContacts        []ContactSummary  `json:"topContacts,omitempty"`
	Sentiment          *SentimentSummary `json:"sentiment,omitempty"`
}

// OpenIssuesSummary contains issue counts by source
type OpenIssuesSummary struct {
	Zendesk int `json:"zendesk"`
	GitHub  int `json:"github"`
	Total   int `json:"total"`
}

// ActivitySummary contains recent activity metrics
type ActivitySummary struct {
	InteractionsLast30Days int    `json:"interactionsLast30Days"`
	LastInteractionDate    string `json:"lastInteractionDate,omitempty"`
	LastInteractionType    string `json:"lastInteractionType,omitempty"`
}

// InteractionInfo represents a single interaction summary
type InteractionInfo struct {
	ID      string `json:"id"`
	Title   string `json:"title,omitempty"`
	Type    string `json:"type"`
	Date    string `json:"date"`
	Preview string `json:"preview,omitempty"`
}

// ContactSummary represents a contact at an account
type ContactSummary struct {
	Name            string `json:"name"`
	Email           string `json:"email,omitempty"`
	Role            string `json:"role,omitempty"`
	EngagementScore int    `json:"engagementScore,omitempty"`
}

// SentimentSummary contains sentiment analysis results
type SentimentSummary struct {
	Avg30d float64 `json:"avg30d"`
	Trend  string  `json:"trend"` // "improving", "declining", "stable"
}

// SearchResult extends AccountSummary with semantic search context.
//
// MatchInteractionID is the interactions wrapper id (display only). To attribute
// the matched activity to a goal via attribute_goal_activity, use
// MatchSourceRecordID for non-gmail source types and MatchConversationKey for
// gmail_email — never MatchInteractionID.
//
// AdditionalMatches surfaces up to 2 alternative matches from DIFFERENT
// source_types so agents see non-dominant evidence alongside the best match.
// Each item carries its own sourceRecordId / conversationKey suitable for
// passing to attribute_goal_activity.
type SearchResult struct {
	AccountSummary
	Score                float64                 `json:"score"`
	MatchCount           int                     `json:"matchCount"`
	Snippet              string                  `json:"snippet"`
	SourceType           string                  `json:"sourceType"`
	MatchSourceType      string                  `json:"matchSourceType,omitempty"` // Raw DB source type (e.g. "gong_call") for frontend modal links
	MatchInteractionID   string                  `json:"matchInteractionId,omitempty"`
	MatchSourceRecordID  string                  `json:"matchSourceRecordId,omitempty"`
	MatchConversationKey string                  `json:"matchConversationKey,omitempty"`
	MatchStartMs         int                     `json:"matchStartMs,omitempty"`
	MatchDate            string                  `json:"matchDate,omitempty"`
	AdditionalMatches    []SearchAdditionalMatch `json:"additionalMatches,omitempty"`
}

// SearchAdditionalMatch is one alternative match from a different source_type
// for the same account, returned alongside the SearchResult's best match.
type SearchAdditionalMatch struct {
	SourceType      string  `json:"sourceType"`
	SourceRecordID  string  `json:"sourceRecordId,omitempty"`
	ConversationKey string  `json:"conversationKey,omitempty"`
	InteractionID   string  `json:"interactionId,omitempty"`
	Snippet         string  `json:"snippet,omitempty"`
	Title           string  `json:"title,omitempty"`
	Score           float64 `json:"score"`
	OccurredAt      string  `json:"occurredAt,omitempty"`
}

// NegativeInteraction represents an interaction requiring attention.
//
// InteractionID is the interactions wrapper id (display only). To attribute
// this interaction to a goal via attribute_goal_activity, use SourceRecordID
// for non-gmail source types and ConversationKey for gmail_email — never
// InteractionID.
type NegativeInteraction struct {
	InteractionID   string  `json:"interactionId"`
	SourceRecordID  string  `json:"sourceRecordId,omitempty"`
	ConversationKey string  `json:"conversationKey,omitempty"`
	CompanyID       string  `json:"companyId"`
	CompanyName     string  `json:"companyName"`
	SourceType      string  `json:"sourceType"`
	Sentiment       float64 `json:"sentiment"`
	HealthStatus    string  `json:"healthStatus,omitempty"`
	ARR             float64 `json:"arr,omitempty"`
	Title           string  `json:"title,omitempty"`
	Preview         string  `json:"preview,omitempty"`
	OccurredAt      string  `json:"occurredAt"`
	SentimentSource string  `json:"sentimentSource,omitempty"`
}

// --- Tool Output Types ---

// PortfolioStatsOutput is the output for get_portfolio_stats
type PortfolioStatsOutput struct {
	TotalAccounts      int                `json:"totalAccounts"`
	TotalARR           float64            `json:"totalARR"`
	HealthDistribution HealthDistribution `json:"healthDistribution"`
	Scope              string             `json:"scope,omitempty"`
}

// HealthDistribution contains account/ARR counts by health status
type HealthDistribution struct {
	AtRisk         HealthBucket `json:"atRisk"`
	NeedsAttention HealthBucket `json:"needsAttention"`
	Healthy        HealthBucket `json:"healthy"`
}

// HealthBucket contains count and ARR for a health status
type HealthBucket struct {
	Count int     `json:"count"`
	ARR   float64 `json:"arr"`
}

// FilterAccountsOutput is the output for filter_accounts
type FilterAccountsOutput struct {
	Accounts     []AccountSummary `json:"accounts"`
	TotalCount   int              `json:"totalCount"`
	MatchContext string           `json:"matchContext,omitempty"`
}

// SearchInteractionsOutput is the output for search_portfolio_interactions
type SearchInteractionsOutput struct {
	Accounts    []SearchResult `json:"accounts"`
	TotalCount  int            `json:"totalCount"`
	SearchQuery string         `json:"searchQuery"`
}

// SelectAccountsOutput is the output for select_accounts
type SelectAccountsOutput struct {
	Accounts   []SearchResult `json:"accounts"`
	TotalCount int            `json:"totalCount"`
}

// AccountDetailsOutput is the output for get_account_details
type AccountDetailsOutput struct {
	Accounts   []AccountDetails `json:"accounts"`
	TotalCount int              `json:"totalCount"`
}

// NegativeInteractionsOutput is the output for get_negative_interactions
type NegativeInteractionsOutput struct {
	Interactions []NegativeInteraction `json:"interactions"`
	TotalCount   int                   `json:"totalCount"`
	TimeContext  string                `json:"timeContext"`
}

// --- Tool Input Types ---

// PortfolioStatsInput is the input for get_portfolio_stats
type PortfolioStatsInput struct {
	ScopeAccountIDs []string `json:"scope_account_ids,omitempty"`
}

// FilterAccountsInput is the input for filter_accounts
type FilterAccountsInput struct {
	HealthStatus    any      `json:"health_status,omitempty"` // string or []string - parsed by ParseHealthStatusAny
	ARRMin          *float64 `json:"arr_min,omitempty"`
	ARRMax          *float64 `json:"arr_max,omitempty"`
	RenewalDays     *int     `json:"renewal_days,omitempty"`
	RenewalStart    string   `json:"renewal_start,omitempty"`
	RenewalEnd      string   `json:"renewal_end,omitempty"`
	InactiveDays    *int     `json:"inactive_days,omitempty"`
	CSMOwner        string   `json:"csm_owner,omitempty"`
	IsMyAccounts    *bool    `json:"is_my_accounts,omitempty"`
	Region          string   `json:"region,omitempty"`
	Territory       string   `json:"territory,omitempty"`
	UnassignedOnly  *bool    `json:"unassigned_only,omitempty"`
	Products        []string `json:"products,omitempty"`
	Limit           *int     `json:"limit,omitempty"`
	DisplayResults  *bool    `json:"display_results,omitempty"`
	ScopeAccountIDs []string `json:"scope_account_ids,omitempty"`
	// Opportunity filters
	OpportunityStages     []string `json:"opportunity_stages,omitempty"`
	OpportunityCloseStart string   `json:"opportunity_close_start,omitempty"`
	OpportunityCloseEnd   string   `json:"opportunity_close_end,omitempty"`
	OpportunityARRMin     *float64 `json:"opportunity_arr_min,omitempty"`
	OpportunityARRMax     *float64 `json:"opportunity_arr_max,omitempty"`
	OpportunityTermStart  string   `json:"opportunity_term_start,omitempty"`
	OpportunityTermEnd    string   `json:"opportunity_term_end,omitempty"`
	OpportunityName       string   `json:"opportunity_name,omitempty"`
}

// SearchInteractionsInput is the input for search_portfolio_interactions
type SearchInteractionsInput struct {
	Query            string   `json:"query"`
	DaysAgo          *int     `json:"days_ago,omitempty"`
	StartDate        string   `json:"start_date,omitempty"`
	EndDate          string   `json:"end_date,omitempty"`
	InteractionTypes []string `json:"interaction_types,omitempty"`
	Limit            *int     `json:"limit,omitempty"`
	DisplayResults   *bool    `json:"display_results,omitempty"`
	ScopeAccountIDs  []string `json:"scope_account_ids,omitempty"`
}

// SelectAccountsInput is the input for select_accounts
type SelectAccountsInput struct {
	AccountIDs []string `json:"account_ids"`
	Reason     string   `json:"reason,omitempty"`
}

// AccountDetailsInput is the input for get_account_details
type AccountDetailsInput struct {
	AccountIDs []string `json:"account_ids"`
}

// NegativeInteractionsInput is the input for get_negative_interactions
type NegativeInteractionsInput struct {
	DaysAgo         *int     `json:"days_ago,omitempty"`
	StartDate       string   `json:"start_date,omitempty"`
	EndDate         string   `json:"end_date,omitempty"`
	IsMyAccounts    *bool    `json:"is_my_accounts,omitempty"`
	Limit           *int     `json:"limit,omitempty"`
	ScopeAccountIDs []string `json:"scope_account_ids,omitempty"`
}

// --- Helper Functions ---

// DefaultLimit returns the default limit if not specified
func DefaultLimit(limit *int, defaultVal int) int {
	if limit == nil {
		return defaultVal
	}
	return *limit
}

// MaxLimit enforces a maximum limit
func MaxLimit(limit, max int) int {
	if limit > max {
		return max
	}
	return limit
}

// ParseHealthStatusAny parses health_status from any type (string or []string)
// This handles both LLM sending "at_risk" or ["at_risk", "needs_attention"]
func ParseHealthStatusAny(input any) []string {
	if input == nil {
		return nil
	}

	// Handle string input
	if s, ok := input.(string); ok {
		if s == "" {
			return nil
		}
		return []string{s}
	}

	// Handle []string input
	if arr, ok := input.([]string); ok {
		return arr
	}

	// Handle []interface{} (common from JSON unmarshaling)
	if arr, ok := input.([]interface{}); ok {
		result := make([]string, 0, len(arr))
		for _, v := range arr {
			if s, ok := v.(string); ok {
				result = append(result, s)
			}
		}
		if len(result) == 0 {
			return nil
		}
		return result
	}

	return nil
}

// FormatTimeContext creates a human-readable time context string
func FormatTimeContext(days int, startDate, endDate string) string {
	if startDate != "" && endDate != "" {
		return "from " + startDate + " to " + endDate
	}
	if startDate != "" {
		return "since " + startDate
	}
	if endDate != "" {
		return "until " + endDate
	}
	if days == 1 {
		return "last 24 hours"
	}
	if days == 7 {
		return "last 7 days"
	}
	if days == 14 {
		return "last 2 weeks"
	}
	if days == 30 {
		return "last 30 days"
	}
	return fmt.Sprintf("last %d days", days)
}

// FormatDate formats a time.Time as ISO date string
func FormatDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02")
}

// FormatDateTime formats a time.Time as ISO datetime string
func FormatDateTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}
