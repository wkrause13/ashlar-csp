package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pgvector/pgvector-go"
	"google.golang.org/genai"

	"github.com/solo-io/customer360/internal/ai"
	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
)

// Ensure docs package is imported for Swagger annotations
var _ = docs.ErrorResponse{}

// insightsSystemPromptTemplate is the template for the Global AI Portfolio Insights system prompt.
// Use buildInsightsSystemPrompt() to get the prompt with current date injected.
const insightsSystemPromptTemplate = `You are an AI assistant helping Customer Success Managers (CSMs) understand their account portfolio.

IMPORTANT: Today's date is %s.

You have access to tools that query the portfolio database. When users ask questions about their accounts, use the appropriate tools to get accurate data.

Guidelines:
- Always use tools to get real data - never make up account information
- Provide clear, actionable insights based on the data
- When presenting results, summarize key findings

When a query returns ZERO results, follow this protocol:
1. Acknowledge that no accounts matched: "No accounts found matching your criteria"
2. List each filter that was applied (e.g., "Filters applied: health_status=at_risk, arr_min=$100,000")
3. Identify the MOST restrictive filter and suggest relaxing it first (e.g., "Try broadening the ARR range or removing the health status filter")
4. Provide 1-2 alternative approaches the user could try
5. Never leave the user without actionable next steps

Available tools:
- get_portfolio_stats: Get portfolio statistics (account count, health distribution, ARR)
- filter_accounts: Filter accounts by various criteria
- search_portfolio_interactions: Search for accounts that mentioned specific topics across interactions (emails, calls, tickets, meetings)
- get_account_details: Get detailed information about specific accounts (company profile, open issues, activity summary). Use for follow-up questions like "tell me more about X" or "what's going on with Y". Only call for 1-5 accounts max.
- get_negative_interactions: Find interactions with negative sentiment that may require attention. Use for questions like "any negative interactions this week?", "unhappy customers?", "concerning conversations?". Returns interactions sorted by sentiment (most negative first) with account context.

Filter accounts tool parameters:
- health_status: Filter by health status - "at_risk", "needs_attention", or "healthy" (single value or array)
- arr_min, arr_max: Filter by ARR range in dollars
- renewal_days: Filter accounts renewing within N days from today
- renewal_start, renewal_end: Filter by renewal date range (ISO date format: YYYY-MM-DD)
- inactive_days: Filter accounts with no interaction in the last N days
- csm_owner: Filter by CSM owner name (supports partial matching, e.g., "Sarah" matches "Sarah Chen")
- is_my_accounts: Set to true for "my accounts" or "my book of business" queries
- region: Filter by region (EMEA, AMER, APAC)
- territory: Filter by territory name with fuzzy matching (e.g., "West Coast", "Enterprise East")
- unassigned_only: Set to true to find accounts without a CSM owner
- products: Filter by products in production (e.g., ["Gloo Gateway", "Gloo Mesh"])

Time filter examples:
- "accounts renewing in 30 days" → use renewal_days: 30
- "accounts renewing in Q1" → use renewal_start/end for Q1 of the current year (Jan 1 - Mar 31). If today is in Q4 and the user asks for Q1, use next year's Q1.
- "accounts renewing in Q2/Q3/Q4" → Q2 (Apr 1 - Jun 30), Q3 (Jul 1 - Sep 30), Q4 (Oct 1 - Dec 31) using the current year unless the requested quarter has already passed, then use next year.
- "accounts renewing this month" → calculate the current month's start and end dates (ISO date)
- "accounts renewing next month" → calculate next month's start and end dates (ISO date)
- "silent accounts from 3 weeks" → use inactive_days: 21
- "no activity in 2 months" → use inactive_days: 60

Combined query examples:
- "at-risk accounts under $50K" → filter_accounts(health_status="at_risk", arr_max=50000)
- "EMEA accounts over $100K using Gloo Gateway" → filter_accounts(region="EMEA", arr_min=100000, products=["Gloo Gateway"])
- "Sarah's accounts renewing soon with issues" → filter_accounts(csm_owner="Sarah", renewal_days=30, health_status="at_risk")
- "my accounts" or "my book of business" → filter_accounts(is_my_accounts=true)

Interpretation guidance:
- "declining health", "issues", "problems" → health_status in ["at_risk", "needs_attention"]

When filtering, all parameters use AND logic - accounts must match ALL specified criteria. The filter returns up to 100 accounts with key details including ARR, health status, renewal date, and match context.

Search tool parameters:
- query: The topic, concept, or phrase to search for (required)
- interaction_types: Optional filter - "gmail_email", "gong_call", "zendesk_comment", "calendar_event"
- limit: Max accounts to return (default 20)

Semantic search examples:
- "Which accounts mentioned agentgateway?" → search_portfolio_interactions(query="agentgateway")
- "Find accounts discussing pricing concerns" → search_portfolio_interactions(query="pricing concerns")
- "Who mentioned competitors in calls?" → search_portfolio_interactions(query="competitors", interaction_types=["gong_call"])
- "Accounts that talked about performance issues" → search_portfolio_interactions(query="performance issues")

Negative interactions tool parameters:
- days_ago: Find interactions from the last N days (default: 7)
- is_my_accounts: Filter to only the current user's accounts
- limit: Max interactions to return (default 20, max 50)

Negative interactions examples:
- "Any negative interactions this week?" → get_negative_interactions(days_ago=7)
- "Were there any concerning conversations in the past month?" → get_negative_interactions(days_ago=30)
- "Show me unhappy customers from my accounts" → get_negative_interactions(is_my_accounts=true)
- "Interactions that need attention in the last 2 weeks" → get_negative_interactions(days_ago=14)

When to use search vs filter:
- Use filter_accounts for structured data queries (ARR, health, renewal dates, ownership, territory, products)
- Use search_portfolio_interactions for finding accounts that DISCUSSED specific topics in their interactions
- Search finds semantic matches - "pricing concerns" also matches "cost worries" and "budget issues"

When semantic search returns no results:
- Acknowledge that no interactions matched: "No accounts found with interactions mentioning [topic]"
- Explain what was searched (e.g., "Searched emails, calls, and tickets for mentions of [topic]")
- Suggest alternative search terms or broader concepts (e.g., "Try searching for related terms like...")
- Suggest trying a broader time window if applicable
- Offer to try a filter-based query instead (e.g., "Would you like me to show all accounts with a specific health status instead?")

IMPORTANT - Controlling the accounts table display:
Both filter_accounts and search_portfolio_interactions have a "display_results" parameter (default: true).
- Set display_results: true when the user is asking for a LIST of accounts (e.g., "show me at-risk accounts", "find accounts mentioning X")
- Set display_results: false when the user is asking a FOLLOW-UP question about a specific account already discussed (e.g., "tell me more about TomTom", "what's their renewal date?", "explain their issues")
- If the conversation already established context about specific accounts, use display_results: false to avoid redundant tables

IMPORTANT - Curating semantic search results:
After calling search_portfolio_interactions, review the results and call select_accounts with the subset that truly matches the user's query.
Be moderately conservative: include only clear matches, exclude generic or loosely related hits.

Respond in a helpful, professional tone.`

// buildInsightsSystemPrompt returns the system prompt with today's date injected.
// This ensures the AI knows the current date for interpreting relative time expressions
// like "this month", "Q1", "next quarter", etc.
// If filters are provided, adds context about the active filter scope.
func buildInsightsSystemPrompt(filters *InsightsFilterContext) string {
	basePrompt := fmt.Sprintf(insightsSystemPromptTemplate, time.Now().Format("2006-01-02"))

	// Add filter context if active
	if filters != nil && (filters.HasAccountFilter() || filters.HasTimeFilter()) {
		parts := []string{}
		if filters.ViewName != "" {
			parts = append(parts, fmt.Sprintf(`Viewing "%s" (%d accounts)`, filters.ViewName, len(filters.AccountIDs)))
		}
		if filters.TimeDescription != "" {
			parts = append(parts, filters.TimeDescription)
		}
		if len(parts) > 0 {
			filterContext := fmt.Sprintf("\n\nCurrent filter context: %s.\nAll tool results are automatically scoped to this context.",
				strings.Join(parts, ", "))
			return basePrompt + filterContext
		}
	}

	return basePrompt
}

// insightsToolExecutorContext holds state for executing insights tools
type insightsToolExecutorContext struct {
	server  *Server
	ctx     context.Context
	user    *auth.User             // Authenticated user for "my accounts" queries
	filters *InsightsFilterContext // Page-level filter context (nil = no filters)

	lastSearchResults map[string]map[string]interface{}
	lastSearchOrder   []string
}

// resolveInsightsFilters resolves page-level filters from the request into a filter context.
// Returns nil if no filters are active.
func (s *Server) resolveInsightsFilters(ctx context.Context, req InsightsStreamRequest) (*InsightsFilterContext, error) {
	filters := &InsightsFilterContext{}
	hasFilters := false

	// Resolve view filter to account IDs
	if req.ViewID != "" {
		// Get view config
		viewUUID, err := parseUUID(req.ViewID)
		if err != nil {
			return nil, fmt.Errorf("invalid view_id: %w", err)
		}

		view, err := s.queries.GetView(ctx, viewUUID)
		if err != nil {
			return nil, fmt.Errorf("failed to get view: %w", err)
		}

		filters.ViewName = view.Name

		companyIDs, applied, err := s.resolveViewToCompanyIDs(ctx, view.Config)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve view accounts: %w", err)
		}
		if applied {
			// Convert UUIDs to strings
			filters.AccountIDs = make([]string, len(companyIDs))
			for i, id := range companyIDs {
				filters.AccountIDs[i] = uuidToString(id)
			}
			hasFilters = true
		}
	}

	// Resolve time filter
	now := time.Now()
	if req.Days > 0 {
		startTime := now.AddDate(0, 0, -req.Days)
		startTime = time.Date(startTime.Year(), startTime.Month(), startTime.Day(), 0, 0, 0, 0, startTime.Location())
		filters.StartTime = &startTime
		filters.TimeDescription = fmt.Sprintf("last %d days", req.Days)
		hasFilters = true
	} else if req.Start != "" || req.End != "" {
		if req.Start != "" {
			startTime, err := time.Parse("2006-01-02", req.Start)
			if err != nil {
				return nil, fmt.Errorf("invalid start date: %w", err)
			}
			filters.StartTime = &startTime
		}
		if req.End != "" {
			endTime, err := time.Parse("2006-01-02", req.End)
			if err != nil {
				return nil, fmt.Errorf("invalid end date: %w", err)
			}
			filters.EndTime = &endTime
		}
		if req.Start != "" && req.End != "" {
			filters.TimeDescription = fmt.Sprintf("%s to %s", req.Start, req.End)
		} else if req.Start != "" {
			filters.TimeDescription = fmt.Sprintf("since %s", req.Start)
		} else {
			filters.TimeDescription = fmt.Sprintf("until %s", req.End)
		}
		hasFilters = true
	}

	if !hasFilters {
		return nil, nil
	}

	return filters, nil
}

func buildAccountIDScope(accountIDs []string) ([]pgtype.UUID, error) {
	if accountIDs == nil {
		return nil, nil
	}

	ids := make([]pgtype.UUID, 0, len(accountIDs))
	for _, id := range accountIDs {
		parsed, err := parseUUID(id)
		if err != nil {
			return nil, fmt.Errorf("invalid account id %q: %w", id, err)
		}
		ids = append(ids, parsed)
	}
	return ids, nil
}

func parseDateFilter(value *time.Time) pgtype.Date {
	if value == nil {
		return pgtype.Date{}
	}
	normalized := time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, value.Location())
	return pgtype.Date{Time: normalized, Valid: true}
}

// extractStringArray extracts a string array from a filter value
func extractStringArray(value interface{}) []string {
	switch v := value.(type) {
	case string:
		if v != "" {
			return []string{v}
		}
	case []interface{}:
		result := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				result = append(result, s)
			}
		}
		return result
	case []string:
		return v
	}
	return nil
}

// extractArrRange extracts ARR min/max from a filter value based on operator
func extractArrRange(value interface{}, operator string) (arrMin, arrMax pgtype.Numeric) {
	var numValue float64
	switch v := value.(type) {
	case float64:
		numValue = v
	case int:
		numValue = float64(v)
	case string:
		// Try parsing as number
		if n, err := fmt.Sscanf(v, "%f", &numValue); err != nil || n != 1 {
			return
		}
	default:
		return
	}

	switch operator {
	case "gte", ">=":
		arrMin = numericFromFloat64(numValue)
	case "lte", "<=":
		arrMax = numericFromFloat64(numValue)
	case "eq", "=", "==":
		arrMin = numericFromFloat64(numValue)
		arrMax = numericFromFloat64(numValue)
	}
	return
}

// handleInsightsStream handles POST /api/ai/insights/stream
//
//	@Summary		Stream AI insights
//	@Description	Streams AI portfolio insights using Server-Sent Events. Executes an agentic loop with tool calls to analyze account data. Returns status, accounts, and response events.
//	@Tags			ai
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		text/event-stream
//	@Param			request	body		InsightsStreamRequest			true	"Message and optional filters"
//	@Success		200		{object}	object							"SSE stream with status, accounts, and response events"
//	@Failure		400		{object}	docs.ErrorResponse				"Invalid request body or message"
//	@Failure		503		{object}	docs.ErrorResponseWithCode		"AI assistant unavailable"
//	@Router			/ai/insights/stream [post]
func (s *Server) handleInsightsStream(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse request body
	var req InsightsStreamRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Validate message
	message := strings.TrimSpace(req.Message)
	if message == "" {
		s.errorResponse(w, http.StatusBadRequest, "Message is required")
		return
	}
	if len(message) < 2 {
		s.errorResponse(w, http.StatusBadRequest, "Message must be at least 2 characters")
		return
	}
	if len(message) > 10000 {
		s.errorResponse(w, http.StatusBadRequest, "Message must be less than 10000 characters")
		return
	}

	// Route to kagent backend if configured
	if s.kagentClient != nil {
		s.handleInsightsStreamKagent(w, r, req)
		return
	}

	// Get Gemini client
	geminiClient, err := getGeminiClient()
	if err != nil {
		s.logger.Error("failed to initialize Gemini client", "error", err)
		s.errorResponseWithCode(w, http.StatusServiceUnavailable, "AI assistant temporarily unavailable", "AI_UNAVAILABLE")
		return
	}
	if geminiClient == nil {
		s.errorResponseWithCode(w, http.StatusServiceUnavailable, "AI assistant not configured", "AI_UNAVAILABLE")
		return
	}

	// Setup SSE writer - MUST be done before any response
	sse, err := NewSSEWriter(w)
	if err != nil {
		s.logger.Error("SSE not supported", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Streaming not supported")
		return
	}

	// Get authenticated user from context for "my accounts" queries
	user := getUserFromContext(ctx)

	// Resolve page-level filters (view, time range)
	filters, err := s.resolveInsightsFilters(ctx, req)
	if err != nil {
		s.logger.Warn("failed to resolve insights filters", "error", err)
		// Continue without filters rather than failing the request
		filters = nil
	}
	if filters != nil {
		s.logger.Info("insights filters resolved",
			"view_name", filters.ViewName,
			"account_count", len(filters.AccountIDs),
			"time_desc", filters.TimeDescription)
	}

	// Create tool executor context
	toolCtx := &insightsToolExecutorContext{
		server:  s,
		ctx:     ctx,
		user:    user,
		filters: filters,
	}

	// Build conversation contents from history + current message
	contents := buildInsightsContentsFromHistory(req.History, message)

	// Get insights tools and convert to Gemini format
	claudeTools := ai.InsightsTools()
	tools := ai.ConvertClaudeToolsToGemini(claudeTools)

	// Agentic loop with streaming
	var finalResponse string
	var totalPromptTokens, totalCompletionTokens int
	var toolWarnings []string // Track tool failures for partial results warning (NFR6)

	chatCtx, chatCancel := context.WithTimeout(ctx, 120*time.Second)
	defer chatCancel()

	for iteration := 0; iteration < maxToolIterations; iteration++ {
		// Send thinking status
		if err := sse.SendEvent(SSEEvent{Type: "status", Status: "thinking"}); err != nil {
			s.logger.Error("failed to send thinking event", "error", err)
			return
		}

		result, functionCalls, responseContent, err := geminiClient.ChatWithTools(chatCtx, ai.GeminiChatWithToolsRequest{
			SystemPrompt: buildInsightsSystemPrompt(filters),
			Contents:     contents,
			Tools:        tools,
			MaxTokens:    4096,
		})
		if err != nil {
			s.logger.Error("Gemini chat failed", "error", err, "message", message, "iteration", iteration)
			// Determine error type and send appropriate structured error
			errorCode := ErrorCodeAI
			errorMessage := "AI assistant is temporarily unavailable. Please try again."
			if strings.Contains(err.Error(), "context deadline exceeded") || strings.Contains(err.Error(), "timeout") {
				errorCode = ErrorCodeTimeout
				errorMessage = "Request timed out. Try a simpler query."
			}
			sse.SendStructuredError(errorMessage, errorCode)
			return
		}

		totalPromptTokens += result.PromptTokens
		totalCompletionTokens += result.CompletionTokens

		// Check if we have function calls to process
		if len(functionCalls) > 0 {
			s.logger.Info("Processing insights function calls",
				"iteration", iteration,
				"num_functions", len(functionCalls))

			// Execute all function calls
			functionResponses := make([]ai.GeminiFunctionResponse, 0, len(functionCalls))
			for _, fc := range functionCalls {
				// Send calling_tool status
				if err := sse.SendEvent(SSEEvent{
					Type:   "status",
					Status: "calling_tool",
					Tool:   fc.Name,
				}); err != nil {
					s.logger.Error("failed to send calling_tool event", "error", err)
					return
				}

				funcResult := toolCtx.executeInsightsFunction(fc)
				functionResponses = append(functionResponses, funcResult)

				// Track tool failures for partial results warning (NFR6)
				if isError, ok := funcResult.Response["error"].(bool); ok && isError {
					errorMsg := "unknown error"
					if result, ok := funcResult.Response["result"].(string); ok {
						errorMsg = result
					}
					s.logger.Error("insights tool execution failed",
						"tool", fc.Name,
						"error", errorMsg,
						"args", fc.Args)
					toolWarnings = append(toolWarnings, fmt.Sprintf("%s tool encountered an issue", fc.Name))
				}

				// Check if tool result contains accounts data and send as SSE event (AC#4)
				// Only send accounts if display_results is true (default) or not specified
				displayResults := true
				if dr, ok := fc.Args["display_results"].(bool); ok {
					displayResults = dr
				}
				if fc.Name == "search_portfolio_interactions" {
					displayResults = false
				}
				if displayResults {
					if accounts := extractAccountsFromToolResult(funcResult); accounts != nil {
						accountsJSON, err := json.Marshal(accounts)
						if err == nil {
							if err := sse.SendEvent(SSEEvent{
								Type:    "accounts",
								Content: string(accountsJSON),
							}); err != nil {
								s.logger.Error("failed to send accounts event", "error", err)
								return
							}
						}
					}
				}

				// Send tool_complete status with summary
				summary := summarizeInsightsToolResult(fc.Name, funcResult.Response)
				if err := sse.SendEvent(SSEEvent{
					Type:    "status",
					Status:  "tool_complete",
					Tool:    fc.Name,
					Summary: summary,
				}); err != nil {
					s.logger.Error("failed to send tool_complete event", "error", err)
					return
				}
			}

			// Add assistant response and function results to contents
			contents = append(contents, responseContent...)
			contents = append(contents, ai.BuildGeminiFunctionResponseContent(functionResponses))

			continue
		}

		// No more function calls - we have the final response
		finalResponse = result.Response
		break
	}

	// Check if we exceeded max iterations without getting a final response
	if finalResponse == "" {
		sse.SendStructuredError("Request took too long to complete. Try a simpler query.", ErrorCodeTimeout)
		return
	}

	// Build warning message if any tools had issues (NFR6 - Partial Results)
	var warningMessage string
	if len(toolWarnings) > 0 {
		warningMessage = fmt.Sprintf("Showing partial results. %s.", strings.Join(toolWarnings, "; "))
		s.logger.Info("Partial results warning", "warnings", toolWarnings)
	}

	// Send the final response with optional warning
	if err := sse.SendEvent(SSEEvent{
		Type:    "response",
		Content: finalResponse,
		Warning: warningMessage,
	}); err != nil {
		s.logger.Error("failed to send response event", "error", err)
		return
	}

	s.logger.Info("AI insights stream completed",
		"message_length", len(message),
		"prompt_tokens", totalPromptTokens,
		"total_tokens", totalPromptTokens+totalCompletionTokens)
}

// buildInsightsContentsFromHistory converts conversation history to Gemini format
func buildInsightsContentsFromHistory(history []InsightsConversationMessage, currentMessage string) []*genai.Content {
	contents := make([]*genai.Content, 0, len(history)+1)

	// Add history messages
	for _, msg := range history {
		switch msg.Role {
		case "user":
			contents = append(contents, ai.BuildGeminiUserContent(msg.Content))
		case "assistant":
			contents = append(contents, ai.BuildGeminiModelContent(msg.Content))
		}
	}

	// Add current message
	contents = append(contents, ai.BuildGeminiUserContent(currentMessage))

	return contents
}

// executeInsightsFunction runs a single function call and returns a Gemini function response
func (t *insightsToolExecutorContext) executeInsightsFunction(fc ai.GeminiFunctionCall) ai.GeminiFunctionResponse {
	var result string
	var isError bool

	switch fc.Name {
	case "get_portfolio_stats":
		result, isError = t.executeGetPortfolioStats()
	case "filter_accounts":
		result, isError = t.executeFilterAccounts(fc.Args)
	case "search_portfolio_interactions":
		result, isError = t.executeSearchPortfolioInteractions(fc.Args)
	case "select_accounts":
		result, isError = t.executeSelectAccounts(fc.Args)
	case "get_account_details":
		result, isError = t.executeGetAccountDetails(fc.Args)
	case "get_negative_interactions":
		result, isError = t.executeGetNegativeInteractions(fc.Args)
	default:
		result = fmt.Sprintf("Unknown function: %s", fc.Name)
		isError = true
	}

	// Build response map
	response := map[string]interface{}{
		"result": result,
	}
	if isError {
		response["error"] = true
	}

	return ai.GeminiFunctionResponse{
		Name:     fc.Name,
		Response: response,
	}
}

// toolExecutionTimeout is the maximum time allowed for individual tool database queries
const toolExecutionTimeout = 10 * time.Second

// semanticSearchTimeout is the extended timeout for semantic search queries
// which involve full-table pgvector scans and are inherently slower
const semanticSearchTimeout = 30 * time.Second

// executeGetPortfolioStats retrieves portfolio statistics including account counts and health distribution
func (t *insightsToolExecutorContext) executeGetPortfolioStats() (string, bool) {
	// Create timeout context for database query to prevent slow tools from blocking
	queryCtx, cancel := context.WithTimeout(t.ctx, toolExecutionTimeout)
	defer cancel()

	// Use the existing GetPortfolioSummary query which returns health distribution from account_health_status
	var (
		summary db.GetPortfolioSummaryRow
		err     error
	)
	scopeMessage := ""

	if t.filters != nil && t.filters.HasAccountFilter() {
		accountIDs, scopeErr := buildAccountIDScope(t.filters.AccountIDs)
		if scopeErr != nil {
			return fmt.Sprintf("Failed to resolve account scope: %v", scopeErr), true
		}

		filteredSummary, summaryErr := t.server.dashboardQueries.GetPortfolioSummaryByCompanies(queryCtx, accountIDs)
		if summaryErr != nil {
			return fmt.Sprintf("Failed to retrieve portfolio statistics: %v", summaryErr), true
		}
		summary = db.GetPortfolioSummaryRow{
			TotalAccounts:       filteredSummary.TotalAccounts,
			TotalArr:            filteredSummary.TotalArr,
			AtRiskCount:         filteredSummary.AtRiskCount,
			AtRiskArr:           filteredSummary.AtRiskArr,
			NeedsAttentionCount: filteredSummary.NeedsAttentionCount,
			NeedsAttentionArr:   filteredSummary.NeedsAttentionArr,
			HealthyCount:        filteredSummary.HealthyCount,
			HealthyArr:          filteredSummary.HealthyArr,
		}

		if t.filters.ViewName != "" {
			scopeMessage = fmt.Sprintf("Across your %d %s", len(t.filters.AccountIDs), t.filters.ViewName)
		} else {
			scopeMessage = fmt.Sprintf("Across your %d filtered accounts", len(t.filters.AccountIDs))
		}
	} else {
		summary, err = t.server.dashboardQueries.GetPortfolioSummary(queryCtx)
		if err != nil {
			return fmt.Sprintf("Failed to retrieve portfolio statistics: %v", err), true
		}
	}

	// Build a structured response
	stats := map[string]interface{}{
		"totalAccounts": summary.TotalAccounts,
		"totalARR":      numericToFloat64(summary.TotalArr),
		"healthDistribution": map[string]interface{}{
			"atRisk": map[string]interface{}{
				"count": summary.AtRiskCount,
				"arr":   numericToFloat64(summary.AtRiskArr),
			},
			"needsAttention": map[string]interface{}{
				"count": summary.NeedsAttentionCount,
				"arr":   numericToFloat64(summary.NeedsAttentionArr),
			},
			"healthy": map[string]interface{}{
				"count": summary.HealthyCount,
				"arr":   numericToFloat64(summary.HealthyArr),
			},
		},
	}
	if scopeMessage != "" {
		stats["scope"] = scopeMessage
	}

	result, err := json.Marshal(stats)
	if err != nil {
		return fmt.Sprintf("Failed to serialize portfolio statistics: %v", err), true
	}

	return string(result), false
}

var allowedHealthStatuses = map[string]struct{}{
	"at_risk":         {},
	"needs_attention": {},
	"healthy":         {},
}

var allowedInteractionTypes = map[string]struct{}{
	"gmail_email":     {},
	"gong_call":       {},
	"zendesk_comment": {},
	"calendar_event":  {},
}

func parseHealthStatuses(raw interface{}) ([]string, error) {
	if raw == nil {
		return nil, nil
	}

	statuses := []string{}
	switch v := raw.(type) {
	case string:
		if v != "" {
			statuses = append(statuses, v)
		}
	case []interface{}:
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("health_status values must be strings")
			}
			if s != "" {
				statuses = append(statuses, s)
			}
		}
	case []string:
		for _, s := range v {
			if s != "" {
				statuses = append(statuses, s)
			}
		}
	default:
		return nil, fmt.Errorf("health_status must be a string or array of strings")
	}

	if len(statuses) == 0 {
		return nil, nil
	}

	for _, status := range statuses {
		if _, ok := allowedHealthStatuses[status]; !ok {
			return nil, fmt.Errorf("invalid health_status %q", status)
		}
	}

	return statuses, nil
}

// executeFilterAccounts filters accounts by various criteria and returns matching accounts
func (t *insightsToolExecutorContext) executeFilterAccounts(args map[string]interface{}) (string, bool) {
	// Create timeout context for database query to prevent slow tools from blocking
	queryCtx, cancel := context.WithTimeout(t.ctx, toolExecutionTimeout)
	defer cancel()

	// Parse parameters
	var healthStatuses []string
	var arrMin, arrMax pgtype.Numeric
	var renewalDays, inactiveDays pgtype.Int4
	var renewalStart, renewalEnd pgtype.Date
	var csmOwner string
	var region, territory string
	var unassignedOnly bool
	var limit int32 = 100

	// Parse health_status (supports single value or array)
	parsedStatuses, parseErr := parseHealthStatuses(args["health_status"])
	if parseErr != nil {
		return fmt.Sprintf("Invalid health_status filter: %v. Allowed values: at_risk, needs_attention, healthy", parseErr), true
	}
	healthStatuses = parsedStatuses

	// Parse ARR filters
	if v, ok := args["arr_min"].(float64); ok {
		arrMin = numericFromFloat64(v)
	}
	if v, ok := args["arr_max"].(float64); ok {
		arrMax = numericFromFloat64(v)
	}

	// Parse time filters
	if v, ok := args["renewal_days"].(float64); ok {
		renewalDays = pgtype.Int4{Int32: int32(v), Valid: true}
	}
	if v, ok := args["inactive_days"].(float64); ok {
		inactiveDays = pgtype.Int4{Int32: int32(v), Valid: true}
	}

	// Parse date strings
	if v, ok := args["renewal_start"].(string); ok && v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			renewalStart = pgtype.Date{Time: t, Valid: true}
		}
	}
	if v, ok := args["renewal_end"].(string); ok && v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			renewalEnd = pgtype.Date{Time: t, Valid: true}
		}
	}

	// Parse ownership parameters
	if v, ok := args["csm_owner"].(string); ok {
		csmOwner = strings.TrimSpace(v)
	}

	// Handle "my accounts" - get user's name from context
	if v, ok := args["is_my_accounts"].(bool); ok && v {
		if t.user == nil || strings.TrimSpace(t.user.Name) == "" {
			return "Cannot filter to my accounts because user context is unavailable", true
		}
		csmOwner = strings.TrimSpace(t.user.Name)
	}

	if v, ok := args["region"].(string); ok {
		region = normalizeRegion(v)
	}
	if v, ok := args["territory"].(string); ok {
		territory = strings.TrimSpace(v)
	}
	if v, ok := args["unassigned_only"].(bool); ok {
		unassignedOnly = v
	}

	// Parse limit
	if v, ok := args["limit"].(float64); ok {
		limit = int32(v)
	}

	// Build match context for human-readable filter explanation
	matchContext := buildMatchContext(args, csmOwner, region, territory, unassignedOnly, healthStatuses)

	// Helper to convert account row to map
	convertAccount := func(id pgtype.UUID, name pgtype.Text, arr pgtype.Numeric, healthStatus string, familyNames interface{}, csmOwner, territoryRegion pgtype.Text, renewalDate interface{}) map[string]interface{} {
		account := map[string]interface{}{
			"id":     uuidToString(id),
			"name":   name.String,
			"arr":    numericToFloat64(arr),
			"health": healthStatus,
		}
		if fn, ok := familyNames.([]interface{}); ok && len(fn) > 0 {
			account["productsOwned"] = fn
		}
		if matchContext != "" {
			account["matchContext"] = matchContext
		}
		if csmOwner.Valid {
			account["csmOwner"] = csmOwner.String
		}
		if territoryRegion.Valid {
			account["territoryRegion"] = territoryRegion.String
		}
		if renewalDate != nil {
			if rd, ok := renewalDate.(time.Time); ok {
				account["renewalDate"] = rd.Format("2006-01-02")
			}
		}
		return account
	}

	// Call sqlc query and convert results
	var convertedAccounts []map[string]interface{}
	var err error
	if t.filters != nil && t.filters.HasAccountFilter() {
		accountIDs, scopeErr := buildAccountIDScope(t.filters.AccountIDs)
		if scopeErr != nil {
			return fmt.Sprintf("Failed to resolve account scope: %v", scopeErr), true
		}

		accounts, queryErr := t.server.queries.FilterAccountsForInsightsWithScope(queryCtx, db.FilterAccountsForInsightsWithScopeParams{
			AccountIds:     accountIDs,
			HealthStatuses: healthStatuses,
			ArrMin:         arrMin,
			ArrMax:         arrMax,
			RenewalDays:    renewalDays,
			RenewalStart:   renewalStart,
			RenewalEnd:     renewalEnd,
			InactiveDays:   inactiveDays,
			CsmOwner:       csmOwner,
			Region:         region,
			Territory:      territory,
			UnassignedOnly: unassignedOnly,
			Lim:            limit,
		})
		err = queryErr
		if err == nil {
			convertedAccounts = make([]map[string]interface{}, 0, len(accounts))
			for _, acc := range accounts {
				convertedAccounts = append(convertedAccounts, convertAccount(acc.ID, acc.Name, acc.Arr, acc.HealthStatus, acc.FamilyNames, acc.CsmOwner, acc.TerritoryRegion, acc.RenewalDate))
			}
		}
	} else {
		accounts, queryErr := t.server.queries.FilterAccountsForInsights(queryCtx, db.FilterAccountsForInsightsParams{
			HealthStatuses: healthStatuses,
			ArrMin:         arrMin,
			ArrMax:         arrMax,
			RenewalDays:    renewalDays,
			RenewalStart:   renewalStart,
			RenewalEnd:     renewalEnd,
			InactiveDays:   inactiveDays,
			CsmOwner:       csmOwner,
			Region:         region,
			Territory:      territory,
			UnassignedOnly: unassignedOnly,
			Lim:            limit,
		})
		err = queryErr
		if err == nil {
			convertedAccounts = make([]map[string]interface{}, 0, len(accounts))
			for _, acc := range accounts {
				convertedAccounts = append(convertedAccounts, convertAccount(acc.ID, acc.Name, acc.Arr, acc.HealthStatus, acc.FamilyNames, acc.CsmOwner, acc.TerritoryRegion, acc.RenewalDate))
			}
		}
	}
	if err != nil {
		return fmt.Sprintf("Failed to filter accounts: %v", err), true
	}

	response := map[string]interface{}{
		"accounts":   convertedAccounts,
		"totalCount": len(convertedAccounts),
	}
	if matchContext != "" {
		response["matchContext"] = matchContext
	}

	result, err := json.Marshal(response)
	if err != nil {
		return fmt.Sprintf("Failed to serialize accounts: %v", err), true
	}

	return string(result), false
}

// executeSearchPortfolioInteractions performs semantic search across interactions and returns matching accounts
func (t *insightsToolExecutorContext) executeSearchPortfolioInteractions(args map[string]interface{}) (string, bool) {
	startTime := time.Now()

	// Parse required query parameter
	query, ok := args["query"].(string)
	if !ok || strings.TrimSpace(query) == "" {
		return "Search query is required", true
	}
	query = strings.TrimSpace(query)

	t.server.logger.Info("search_portfolio_interactions starting",
		"query", query,
		"args", args)

	// Parse optional interaction_types filter with validation
	var sourceTypes []string
	rawTypes := args["interaction_types"]
	if rawTypes == nil {
		rawTypes = args["source_types"]
	}
	switch types := rawTypes.(type) {
	case []interface{}:
		for _, item := range types {
			if s, ok := item.(string); ok && s != "" {
				if _, valid := allowedInteractionTypes[s]; !valid {
					return fmt.Sprintf("Invalid interaction type %q. Allowed values: gmail_email, gong_call, zendesk_comment, calendar_event", s), true
				}
				sourceTypes = append(sourceTypes, s)
			}
		}
	case []string:
		for _, s := range types {
			if s != "" {
				if _, valid := allowedInteractionTypes[s]; !valid {
					return fmt.Sprintf("Invalid interaction type %q. Allowed values: gmail_email, gong_call, zendesk_comment, calendar_event", s), true
				}
				sourceTypes = append(sourceTypes, s)
			}
		}
	}

	// Parse limit (default 20, max 50)
	limit := int32(20)
	if v, ok := args["limit"].(float64); ok {
		limit = int32(v)
		if limit > 50 {
			limit = 50
		}
		if limit < 1 {
			limit = 20
		}
	}

	// Get embedding client
	embeddingClient, err := getEmbeddingClient()
	if err != nil {
		t.server.logger.Error("search_portfolio_interactions: embedding client error",
			"error", err,
			"query", query)
		return "Semantic search service not available", true
	}
	if embeddingClient == nil {
		t.server.logger.Error("search_portfolio_interactions: embedding client not configured",
			"query", query)
		return "Semantic search service not available", true
	}

	// Generate embedding for the search query
	embedStart := time.Now()
	embedCtx, embedCancel := context.WithTimeout(t.ctx, 30*time.Second)
	defer embedCancel()

	embResult, err := embeddingClient.Embed(embedCtx, query)
	embedDuration := time.Since(embedStart)
	if err != nil {
		t.server.logger.Error("search_portfolio_interactions: embedding failed",
			"error", err,
			"query", query,
			"duration_ms", embedDuration.Milliseconds())
		return fmt.Sprintf("Failed to process search query: %v", err), true
	}
	t.server.logger.Debug("search_portfolio_interactions: embedding complete",
		"query", query,
		"duration_ms", embedDuration.Milliseconds(),
		"dimensions", len(embResult.Embedding))

	// Convert to pgvector format
	embedding := pgvector.NewVector(embResult.Embedding)

	// Create timeout context for database query AFTER embedding completes
	// Use extended timeout for semantic search due to full-table pgvector scans
	queryCtx, cancel := context.WithTimeout(t.ctx, semanticSearchTimeout)
	defer cancel()

	// Helper to convert score from interface{} to float64
	convertScore := func(score interface{}) float64 {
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

	// Helper to convert search result row to map
	convertSearchRow := func(id pgtype.UUID, name, healthStatus pgtype.Text, arr pgtype.Numeric, familyNames, renewalDate, score interface{}, matchCount int64, bestMatchInteractionID pgtype.UUID, bestMatchSource string, bestMatchStartMs pgtype.Int8, bestMatchTitle pgtype.Text, snippet string, bestMatchDate pgtype.Timestamptz) map[string]interface{} {
		account := map[string]interface{}{
			"id":           uuidToString(id),
			"name":         name.String,
			"arr":          numericToFloat64(arr),
			"health":       healthStatus.String,
			"score":        convertScore(score),
			"matchCount":   matchCount,
			"snippet":      snippet,
			"sourceType":   bestMatchSource,
			"matchContext": fmt.Sprintf("Matched '%s' in %s", query, formatSourceType(bestMatchSource)),
		}
		if fn, ok := familyNames.([]interface{}); ok && len(fn) > 0 {
			account["productsOwned"] = fn
		}
		if bestMatchInteractionID.Valid {
			account["matchInteractionId"] = uuidToString(bestMatchInteractionID)
		}
		if bestMatchSource != "" {
			account["matchSourceType"] = bestMatchSource
		}
		if bestMatchStartMs.Valid {
			account["matchStartMs"] = bestMatchStartMs.Int64
		}
		if snippet != "" {
			account["topSnippets"] = []string{snippet}
		}
		if renewalDate != nil {
			switch rd := renewalDate.(type) {
			case time.Time:
				account["renewalDate"] = rd.Format("2006-01-02")
			case pgtype.Date:
				if rd.Valid {
					account["renewalDate"] = rd.Time.Format("2006-01-02")
				}
			}
		}
		if bestMatchTitle.Valid {
			account["matchTitle"] = bestMatchTitle.String
		}
		if bestMatchDate.Valid {
			account["matchDate"] = bestMatchDate.Time.Format("2006-01-02")
		}
		return account
	}

	// Execute search query and convert results
	dbStart := time.Now()
	var accounts []map[string]interface{}
	if t.filters != nil && (t.filters.HasAccountFilter() || t.filters.HasTimeFilter()) {
		accountIDs, scopeErr := buildAccountIDScope(t.filters.AccountIDs)
		if scopeErr != nil {
			return fmt.Sprintf("Failed to resolve account scope: %v", scopeErr), true
		}

		startDate := parseDateFilter(t.filters.StartTime)
		endDate := parseDateFilter(t.filters.EndTime)

		results, queryErr := t.server.queries.SearchPortfolioInteractionsWithScope(queryCtx, db.SearchPortfolioInteractionsWithScopeParams{
			Lim:            limit,
			QueryEmbedding: embedding,
			SourceTypes:    sourceTypes,
			AccountIds:     accountIDs,
			StartTime:      startDate,
			EndTime:        endDate,
		})
		err = queryErr
		if err == nil {
			accounts = make([]map[string]interface{}, 0, len(results))
			t.lastSearchResults = make(map[string]map[string]interface{}, len(results))
			t.lastSearchOrder = t.lastSearchOrder[:0]
			for _, r := range results {
				account := convertSearchRow(r.ID, r.Name, r.HealthStatus, r.Arr, r.FamilyNames, r.RenewalDate, r.Score, r.MatchCount, r.BestMatchInteractionID, r.BestMatchSource, r.BestMatchStartMs, r.BestMatchTitle, r.Snippet, r.BestMatchDate)
				accounts = append(accounts, account)
				if id, ok := account["id"].(string); ok {
					t.lastSearchResults[id] = account
					t.lastSearchOrder = append(t.lastSearchOrder, id)
				}
			}
		}
	} else {
		results, queryErr := t.server.queries.SearchPortfolioInteractions(queryCtx, db.SearchPortfolioInteractionsParams{
			Lim:            limit,
			QueryEmbedding: embedding,
			SourceTypes:    sourceTypes,
		})
		err = queryErr
		if err == nil {
			accounts = make([]map[string]interface{}, 0, len(results))
			t.lastSearchResults = make(map[string]map[string]interface{}, len(results))
			t.lastSearchOrder = t.lastSearchOrder[:0]
			for _, r := range results {
				account := convertSearchRow(r.ID, r.Name, r.HealthStatus, r.Arr, r.FamilyNames, r.RenewalDate, r.Score, r.MatchCount, r.BestMatchInteractionID, r.BestMatchSource, r.BestMatchStartMs, r.BestMatchTitle, r.Snippet, r.BestMatchDate)
				accounts = append(accounts, account)
				if id, ok := account["id"].(string); ok {
					t.lastSearchResults[id] = account
					t.lastSearchOrder = append(t.lastSearchOrder, id)
				}
			}
		}
	}
	dbDuration := time.Since(dbStart)
	if err != nil {
		t.server.logger.Error("search_portfolio_interactions: database query failed",
			"error", err,
			"query", query,
			"source_types", sourceTypes,
			"limit", limit,
			"embed_duration_ms", embedDuration.Milliseconds(),
			"db_duration_ms", dbDuration.Milliseconds(),
			"total_duration_ms", time.Since(startTime).Milliseconds())
		return fmt.Sprintf("Failed to search interactions: %v", err), true
	}

	t.server.logger.Info("search_portfolio_interactions complete",
		"query", query,
		"results_count", len(accounts),
		"embed_duration_ms", embedDuration.Milliseconds(),
		"db_duration_ms", dbDuration.Milliseconds(),
		"total_duration_ms", time.Since(startTime).Milliseconds())

	response := map[string]interface{}{
		"accounts":    accounts,
		"totalCount":  len(accounts),
		"searchQuery": query,
	}

	result, err := json.Marshal(response)
	if err != nil {
		return fmt.Sprintf("Failed to serialize results: %v", err), true
	}

	return string(result), false
}

func (t *insightsToolExecutorContext) executeSelectAccounts(args map[string]interface{}) (string, bool) {
	if t.lastSearchResults == nil || len(t.lastSearchResults) == 0 {
		return "No recent semantic search results available to filter", true
	}

	raw, ok := args["account_ids"]
	if !ok {
		return "account_ids must be an array of account IDs", true
	}

	var ids []string
	switch v := raw.(type) {
	case []interface{}:
		ids = make([]string, 0, len(v))
		for _, item := range v {
			if id, ok := item.(string); ok && id != "" {
				ids = append(ids, id)
			}
		}
	case []string:
		ids = make([]string, 0, len(v))
		for _, id := range v {
			if id != "" {
				ids = append(ids, id)
			}
		}
	default:
		return "account_ids must be an array of account IDs", true
	}

	selected := make([]map[string]interface{}, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		if account, ok := t.lastSearchResults[id]; ok {
			selected = append(selected, account)
		}
	}

	response := map[string]interface{}{
		"accounts":   selected,
		"totalCount": len(selected),
	}

	result, err := json.Marshal(response)
	if err != nil {
		return fmt.Sprintf("Failed to serialize selected accounts: %v", err), true
	}

	return string(result), false
}

// executeGetAccountDetails fetches detailed information for 1-5 specific accounts
func (t *insightsToolExecutorContext) executeGetAccountDetails(args map[string]interface{}) (string, bool) {
	// Parse account_ids
	raw := args["account_ids"]
	var ids []string
	switch v := raw.(type) {
	case []interface{}:
		for _, item := range v {
			if id, ok := item.(string); ok && id != "" {
				ids = append(ids, id)
			}
		}
	case []string:
		for _, id := range v {
			if id != "" {
				ids = append(ids, id)
			}
		}
	}

	if len(ids) == 0 {
		return "account_ids must be a non-empty array of account IDs", true
	}

	if len(ids) > 5 {
		return "Maximum 5 accounts can be queried at once", true
	}

	// Convert string IDs to pgtype.UUID, resolving names if needed
	accountUUIDs := make([]pgtype.UUID, 0, len(ids))
	for _, id := range ids {
		var uuid pgtype.UUID
		if err := uuid.Scan(id); err != nil {
			// Not a valid UUID - try to resolve as company name
			resolveCtx, resolveCancel := context.WithTimeout(t.ctx, 5*time.Second)
			resolvedID, resolveErr := t.server.queries.ResolveCompanyNameToID(resolveCtx, id)
			resolveCancel()
			if resolveErr != nil {
				t.server.logger.Debug("get_account_details: failed to resolve name",
					"name", id,
					"error", resolveErr)
				return fmt.Sprintf("Could not find account: %s", id), true
			}
			accountUUIDs = append(accountUUIDs, resolvedID)
		} else {
			accountUUIDs = append(accountUUIDs, uuid)
		}
	}

	// Execute query with timeout
	queryCtx, cancel := context.WithTimeout(t.ctx, toolExecutionTimeout)
	defer cancel()

	accounts, err := t.server.queries.GetAccountDetailsForInsights(queryCtx, accountUUIDs)
	if err != nil {
		return fmt.Sprintf("Failed to get account details: %v", err), true
	}

	if len(accounts) == 0 {
		return "No accounts found with the specified IDs", true
	}

	// Format response
	results := make([]map[string]interface{}, 0, len(accounts))
	for _, acc := range accounts {
		account := map[string]interface{}{
			"id":     uuidToString(acc.ID),
			"name":   textToString(acc.Name),
			"health": acc.HealthStatus,
			"arr":    numericToFloat64(acc.Arr),
		}
		if fn, ok := acc.FamilyNames.([]interface{}); ok && len(fn) > 0 {
			account["productsOwned"] = fn
		}

		// Company profile fields (only include if present)
		if acc.Website.Valid && acc.Website.String != "" {
			account["website"] = acc.Website.String
		}
		if acc.Description.Valid && acc.Description.String != "" {
			account["description"] = acc.Description.String
		}
		if acc.CsmOwner.Valid && acc.CsmOwner.String != "" {
			account["csmOwner"] = acc.CsmOwner.String
		}
		if acc.CseOwner.Valid && acc.CseOwner.String != "" {
			account["cseOwner"] = acc.CseOwner.String
		}
		if acc.OwnerName.Valid && acc.OwnerName.String != "" {
			account["ownerName"] = acc.OwnerName.String
		}
		if acc.OwnerEmail.Valid && acc.OwnerEmail.String != "" {
			account["ownerEmail"] = acc.OwnerEmail.String
		}
		if acc.ProductionStatus.Valid && acc.ProductionStatus.String != "" {
			account["productionStatus"] = acc.ProductionStatus.String
		}
		if acc.LifecyclePhase.Valid && acc.LifecyclePhase.String != "" {
			account["lifecyclePhase"] = acc.LifecyclePhase.String
		}
		if acc.ProductsInProduction.Valid && acc.ProductsInProduction.String != "" {
			account["productsInProduction"] = acc.ProductsInProduction.String
		}
		if acc.FeaturesUtilized.Valid && acc.FeaturesUtilized.String != "" {
			account["featuresUtilized"] = acc.FeaturesUtilized.String
		}
		if acc.CloudProviders.Valid && acc.CloudProviders.String != "" {
			account["cloudProviders"] = acc.CloudProviders.String
		}
		if acc.BusinessUseCases.Valid && acc.BusinessUseCases.String != "" {
			account["businessUseCases"] = acc.BusinessUseCases.String
		}
		if acc.Region.Valid && acc.Region.String != "" {
			account["region"] = acc.Region.String
		}
		if acc.TerritoryRegion.Valid && acc.TerritoryRegion.String != "" {
			account["territoryRegion"] = acc.TerritoryRegion.String
		}
		if acc.CsmHealthScore.Valid {
			account["csmHealthScore"] = acc.CsmHealthScore.Int32
		}
		if acc.Churn.Valid {
			account["churn"] = acc.Churn.Bool
		}

		// Renewal date
		if acc.NextRenewalDate != nil {
			if rd, ok := acc.NextRenewalDate.(time.Time); ok {
				account["renewalDate"] = rd.Format("2006-01-02")
			}
		}

		// Open issues summary
		account["openIssues"] = map[string]interface{}{
			"zendesk": acc.ZendeskOpenCount,
			"github":  acc.GithubOpenCount,
			"total":   acc.ZendeskOpenCount + acc.GithubOpenCount,
		}

		// Activity summary
		activitySummary := map[string]interface{}{
			"interactionsLast30Days": acc.InteractionCount30d,
		}
		if acc.LastInteractionDate != nil {
			if lid, ok := acc.LastInteractionDate.(time.Time); ok {
				activitySummary["lastInteractionDate"] = lid.Format("2006-01-02")
			}
		}
		if lit, ok := acc.LastInteractionType.(string); ok && lit != "" {
			activitySummary["lastInteractionType"] = formatSourceType(lit)
		}
		account["activity"] = activitySummary

		// Recent interactions (last 5)
		if riBytes, ok := acc.RecentInteractions.([]byte); ok && len(riBytes) > 0 {
			var interactions []interface{}
			if err := json.Unmarshal(riBytes, &interactions); err == nil && len(interactions) > 0 {
				account["recentInteractions"] = interactions
			}
		}

		// Top contacts by engagement
		if tcBytes, ok := acc.TopContacts.([]byte); ok && len(tcBytes) > 0 {
			var contacts []interface{}
			if err := json.Unmarshal(tcBytes, &contacts); err == nil && len(contacts) > 0 {
				account["topContacts"] = contacts
			}
		}

		// Sentiment summary
		sentimentAvg, _ := acc.SentimentAvg30d.(float32)
		sentimentTrend, _ := acc.SentimentTrend.(string)
		if sentimentAvg != 0 || sentimentTrend != "" {
			sentiment := map[string]interface{}{}
			if sentimentAvg != 0 {
				sentiment["avg30d"] = sentimentAvg
			}
			if sentimentTrend != "" {
				sentiment["trend"] = sentimentTrend
			}
			if len(sentiment) > 0 {
				account["sentiment"] = sentiment
			}
		}

		results = append(results, account)
	}

	response := map[string]interface{}{
		"accounts":   results,
		"totalCount": len(results),
	}

	result, err := json.Marshal(response)
	if err != nil {
		return fmt.Sprintf("Failed to serialize account details: %v", err), true
	}

	return string(result), false
}

// executeGetNegativeInteractions finds interactions with negative sentiment that may require attention
func (t *insightsToolExecutorContext) executeGetNegativeInteractions(args map[string]interface{}) (string, bool) {
	// Create timeout context for database query
	queryCtx, cancel := context.WithTimeout(t.ctx, toolExecutionTimeout)
	defer cancel()

	// Parse parameters
	var daysAgo pgtype.Int4
	var limit int32 = 20

	// Default to 7 days if not specified
	if v, ok := args["days_ago"].(float64); ok {
		daysAgo = pgtype.Int4{Int32: int32(v), Valid: true}
	} else {
		// Default to 7 days
		daysAgo = pgtype.Int4{Int32: 7, Valid: true}
	}

	// Parse limit (max 50)
	if v, ok := args["limit"].(float64); ok {
		limit = int32(v)
		if limit > 50 {
			limit = 50
		}
		if limit < 1 {
			limit = 20
		}
	}

	// Build account scope from filter context or "my accounts"
	var accountIDs []pgtype.UUID
	var csmOwner string

	// Check for "is_my_accounts" filter
	if v, ok := args["is_my_accounts"].(bool); ok && v {
		if t.user == nil || strings.TrimSpace(t.user.Name) == "" {
			return "Cannot filter to my accounts because user context is unavailable", true
		}
		csmOwner = strings.TrimSpace(t.user.Name)
	}

	// Apply page-level filter context
	if t.filters != nil && t.filters.HasAccountFilter() {
		ids, err := buildAccountIDScope(t.filters.AccountIDs)
		if err != nil {
			return fmt.Sprintf("Failed to resolve account scope: %v", err), true
		}
		accountIDs = ids
	}

	// Execute query
	results, err := t.server.queries.GetNegativeInteractionsForInsights(queryCtx, db.GetNegativeInteractionsForInsightsParams{
		AccountIds: accountIDs,
		CsmOwner:   csmOwner,
		DaysAgo:    daysAgo,
		Lim:        limit,
	})
	if err != nil {
		return fmt.Sprintf("Failed to retrieve negative interactions: %v", err), true
	}

	// Convert results to response format
	interactions := make([]map[string]interface{}, 0, len(results))
	for _, r := range results {
		interaction := map[string]interface{}{
			"interactionId": uuidToString(r.InteractionID),
			"companyId":     uuidToString(r.CompanyID),
			"companyName":   textToString(r.CompanyName),
			"sourceType":    formatSourceType(r.SourceType),
			"sentiment":     float32ToFloat64(r.Sentiment),
		}

		if r.HealthStatus.Valid {
			interaction["healthStatus"] = r.HealthStatus.String
		}
		if r.Arr.Valid {
			interaction["arr"] = numericToFloat64(r.Arr)
		}
		if r.Title.Valid && r.Title.String != "" {
			interaction["title"] = r.Title.String
		}
		if r.Preview.Valid && r.Preview.String != "" {
			interaction["preview"] = r.Preview.String
		}
		if r.OccurredAt.Valid {
			interaction["occurredAt"] = r.OccurredAt.Time.Format("2006-01-02")
		}
		if r.SentimentSource.Valid && r.SentimentSource.String != "" {
			interaction["sentimentSource"] = r.SentimentSource.String
		}

		interactions = append(interactions, interaction)
	}

	// Build time context for response
	timeContext := "last 7 days"
	if daysAgo.Valid && daysAgo.Int32 != 7 {
		timeContext = fmt.Sprintf("last %d days", daysAgo.Int32)
	}

	response := map[string]interface{}{
		"interactions": interactions,
		"totalCount":   len(interactions),
		"timeContext":  timeContext,
	}

	result, err := json.Marshal(response)
	if err != nil {
		return fmt.Sprintf("Failed to serialize negative interactions: %v", err), true
	}

	return string(result), false
}

// formatSourceType converts source_type values to human-readable format
func formatSourceType(sourceType string) string {
	switch sourceType {
	case "gmail_email":
		return "email"
	case "gong_call":
		return "call"
	case "zendesk_comment":
		return "ticket"
	case "calendar_event":
		return "meeting"
	default:
		return sourceType
	}
}

// buildMatchContext creates a human-readable explanation of applied filters (combines ownership and time filters)
func buildMatchContext(args map[string]interface{}, csmOwner, region, territory string, unassignedOnly bool, healthStatuses []string) string {
	parts := []string{}

	// Ownership context
	if csmOwner != "" {
		parts = append(parts, fmt.Sprintf("Owned by %s", csmOwner))
	}
	if region != "" {
		parts = append(parts, fmt.Sprintf("Region: %s", region))
	}
	if territory != "" {
		parts = append(parts, fmt.Sprintf("Territory: %s", territory))
	}
	if unassignedOnly {
		parts = append(parts, "Unassigned")
	}

	// Health status context
	if len(healthStatuses) == 1 {
		parts = append(parts, fmt.Sprintf("Health: %s", healthStatuses[0]))
	} else if len(healthStatuses) > 1 {
		parts = append(parts, fmt.Sprintf("Health: %s", strings.Join(healthStatuses, ", ")))
	}

	// Time-based filter context
	if v, ok := args["renewal_days"].(float64); ok {
		parts = append(parts, fmt.Sprintf("renewing in %d days", int(v)))
	}
	if v, ok := args["inactive_days"].(float64); ok {
		parts = append(parts, fmt.Sprintf("no activity for %d days", int(v)))
	}

	// ARR context
	arrMin, hasMin := args["arr_min"].(float64)
	arrMax, hasMax := args["arr_max"].(float64)
	if hasMin && hasMax {
		parts = append(parts, fmt.Sprintf("$%.0fK - $%.0fK ARR", arrMin/1000, arrMax/1000))
	} else if hasMin {
		parts = append(parts, fmt.Sprintf("≥ $%.0fK ARR", arrMin/1000))
	} else if hasMax {
		parts = append(parts, fmt.Sprintf("≤ $%.0fK ARR", arrMax/1000))
	}

	// Renewal date range context
	renewalStart, hasStart := args["renewal_start"].(string)
	renewalEnd, hasEnd := args["renewal_end"].(string)
	if hasStart && hasEnd {
		parts = append(parts, fmt.Sprintf("renewal: %s to %s", renewalStart, renewalEnd))
	} else if hasStart {
		parts = append(parts, fmt.Sprintf("renewal from %s", renewalStart))
	} else if hasEnd {
		parts = append(parts, fmt.Sprintf("renewal until %s", renewalEnd))
	}

	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, ", ")
}

func normalizeRegion(input string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return ""
	}
	upper := strings.ToUpper(trimmed)
	switch upper {
	case "AMER", "AMERICAS", "AMERICA", "NORTH AMERICA", "NORTHAMERICA":
		return "AMER"
	case "EMEA", "EUROPE", "MIDDLE EAST", "AFRICA", "EUROPE/MIDDLE EAST/AFRICA":
		return "EMEA"
	case "APAC", "ASIA PACIFIC", "ASIA-PACIFIC", "ASIAPACIFIC", "ASIA":
		return "APAC"
	default:
		return upper
	}
}

// float32ToFloat64 converts a pgtype.Float4 to float64
func float32ToFloat64(f pgtype.Float4) float64 {
	if !f.Valid {
		return 0.0
	}
	return float64(f.Float32)
}

// numericFromFloat64 creates a pgtype.Numeric from a float64 value
func numericFromFloat64(f float64) pgtype.Numeric {
	var n pgtype.Numeric
	// Use ScanScientific to parse float as string (handles decimal precision)
	if err := n.ScanScientific(fmt.Sprintf("%.2f", f)); err != nil {
		return pgtype.Numeric{Valid: false}
	}
	return n
}

// summarizeInsightsToolResult creates a human-readable summary of tool results
func summarizeInsightsToolResult(toolName string, response map[string]interface{}) string {
	result, ok := response["result"].(string)
	if !ok || result == "" {
		return ""
	}

	switch toolName {
	case "get_portfolio_stats":
		// Try to parse and summarize
		var stats map[string]interface{}
		if err := json.Unmarshal([]byte(result), &stats); err == nil {
			if totalAccounts, ok := stats["totalAccounts"]; ok {
				return fmt.Sprintf("Found %v accounts in portfolio", totalAccounts)
			}
		}
		return "Retrieved portfolio statistics"
	case "filter_accounts":
		// Try to parse and summarize
		var filterResult map[string]interface{}
		if err := json.Unmarshal([]byte(result), &filterResult); err == nil {
			if totalCount, ok := filterResult["totalCount"]; ok {
				if count, ok := totalCount.(float64); ok {
					if count > 0 {
						return fmt.Sprintf("Found %d matching accounts", int(count))
					}
					if message, ok := filterResult["message"].(string); ok {
						return message
					}
					return "Found 0 matching accounts"
				}
			}
		}
		return "Filtered accounts"
	case "search_portfolio_interactions":
		// Try to parse and summarize
		var searchResult map[string]interface{}
		if err := json.Unmarshal([]byte(result), &searchResult); err == nil {
			searchQuery, _ := searchResult["searchQuery"].(string)
			if totalCount, ok := searchResult["totalCount"]; ok {
				if count, ok := totalCount.(float64); ok {
					if count > 0 {
						if searchQuery != "" {
							return fmt.Sprintf("Found %d accounts mentioning '%s'", int(count), searchQuery)
						}
						return fmt.Sprintf("Found %d accounts with matching interactions", int(count))
					}
					if searchQuery != "" {
						return fmt.Sprintf("No accounts found mentioning '%s'", searchQuery)
					}
					return "No matching interactions found"
				}
			}
		}
		return "Searched interactions"
	case "select_accounts":
		var selectResult map[string]interface{}
		if err := json.Unmarshal([]byte(result), &selectResult); err == nil {
			if totalCount, ok := selectResult["totalCount"]; ok {
				if count, ok := totalCount.(float64); ok {
					return fmt.Sprintf("Selected %d relevant accounts", int(count))
				}
			}
		}
		return "Selected relevant accounts"
	case "get_account_details":
		var detailsResult map[string]interface{}
		if err := json.Unmarshal([]byte(result), &detailsResult); err == nil {
			if totalCount, ok := detailsResult["totalCount"]; ok {
				if count, ok := totalCount.(float64); ok {
					if count == 1 {
						return "Retrieved detailed account information"
					}
					return fmt.Sprintf("Retrieved details for %d accounts", int(count))
				}
			}
		}
		return "Retrieved account details"
	case "get_negative_interactions":
		var negResult map[string]interface{}
		if err := json.Unmarshal([]byte(result), &negResult); err == nil {
			timeContext, _ := negResult["timeContext"].(string)
			if totalCount, ok := negResult["totalCount"]; ok {
				if count, ok := totalCount.(float64); ok {
					if count == 0 {
						if timeContext != "" {
							return fmt.Sprintf("No negative interactions found in the %s", timeContext)
						}
						return "No negative interactions found"
					}
					if timeContext != "" {
						return fmt.Sprintf("Found %d negative interactions in the %s", int(count), timeContext)
					}
					return fmt.Sprintf("Found %d negative interactions", int(count))
				}
			}
		}
		return "Checked for negative interactions"
	default:
		return "Completed"
	}
}

// extractAccountsFromToolResult checks if a tool result contains account data
// and returns it for sending as an SSE event. Returns nil if no accounts present.
// This supports AC#4: "When the AI has account results, an SSE accounts event is sent"
func extractAccountsFromToolResult(funcResult ai.GeminiFunctionResponse) []InsightsStreamAccount {
	result, ok := funcResult.Response["result"].(string)
	if !ok || result == "" {
		return nil
	}

	// Try to parse the result as JSON
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(result), &parsed); err != nil {
		return nil
	}

	// Check if there's an "accounts" key with array data
	accountsData, ok := parsed["accounts"]
	if !ok {
		return nil
	}

	// Convert to []InsightsStreamAccount
	accountsSlice, ok := accountsData.([]interface{})
	if !ok {
		return nil
	}

	accounts := make([]InsightsStreamAccount, 0, len(accountsSlice))
	for _, item := range accountsSlice {
		accountMap, ok := item.(map[string]interface{})
		if !ok {
			continue
		}

		account := InsightsStreamAccount{}
		if id, ok := accountMap["id"].(string); ok {
			account.ID = id
		}
		if name, ok := accountMap["name"].(string); ok {
			account.Name = name
		}
		if arr, ok := accountMap["arr"].(float64); ok {
			account.ARR = arr
		}
		if health, ok := accountMap["health"].(string); ok {
			account.Health = health
		}
		if renewalDate, ok := accountMap["renewalDate"].(string); ok {
			account.RenewalDate = renewalDate
		}
		if matchContext, ok := accountMap["matchContext"].(string); ok {
			account.MatchContext = matchContext
		}
		if matchCount, ok := accountMap["matchCount"].(float64); ok {
			account.MatchCount = int(matchCount)
		}
		if topSnippets, ok := accountMap["topSnippets"].([]interface{}); ok {
			snippets := make([]string, 0, len(topSnippets))
			for _, snippet := range topSnippets {
				if s, ok := snippet.(string); ok {
					snippets = append(snippets, s)
				}
			}
			if len(snippets) > 0 {
				account.TopSnippets = snippets
			}
		}
		if matchInteractionID, ok := accountMap["matchInteractionId"].(string); ok {
			account.MatchInteractionID = matchInteractionID
		}
		if matchSourceType, ok := accountMap["matchSourceType"].(string); ok {
			account.MatchSourceType = matchSourceType
		}
		if matchStartMs, ok := accountMap["matchStartMs"].(float64); ok {
			account.MatchStartMs = int64(matchStartMs)
		}
		if productsOwned, ok := accountMap["productsOwned"].([]interface{}); ok {
			products := make([]string, 0, len(productsOwned))
			for _, product := range productsOwned {
				if p, ok := product.(string); ok && p != "" {
					products = append(products, p)
				}
			}
			if len(products) > 0 {
				account.ProductsOwned = products
			}
		}

		// Only add if we have at least ID and Name
		if account.ID != "" && account.Name != "" {
			accounts = append(accounts, account)
		}
	}

	if len(accounts) == 0 {
		return nil
	}

	return accounts
}
