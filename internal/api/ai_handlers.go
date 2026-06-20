package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pgvector/pgvector-go"

	"github.com/solo-io/customer360/internal/ai"
	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/db"
)

// aiConfig holds AI-related configuration set at server startup
var (
	aiConfigMu         sync.RWMutex
	aiVertexProjectID  string
	aiEmbeddingClient  *ai.RetryableEmbeddingClient
	aiEmbeddingInitErr error
	aiEmbeddingOnce    sync.Once
	aiGeminiClient     *ai.RetryableGeminiClient
	aiGeminiInitErr    error
	aiGeminiOnce       sync.Once
)

// SetAIConfig configures AI-related settings for the API
func SetAIConfig(vertexProjectID string) {
	aiConfigMu.Lock()
	defer aiConfigMu.Unlock()
	aiVertexProjectID = vertexProjectID
}

// getEmbeddingClient returns a lazily-initialized embedding client
func getEmbeddingClient() (*ai.RetryableEmbeddingClient, error) {
	aiEmbeddingOnce.Do(func() {
		aiConfigMu.RLock()
		projectID := aiVertexProjectID
		aiConfigMu.RUnlock()

		if projectID == "" {
			aiEmbeddingInitErr = nil // Not configured, will return error on use
			return
		}

		// Create embedding client using background context
		// The client uses Application Default Credentials
		client, err := ai.NewRetryableEmbeddingClient(context.Background(), projectID)
		if err != nil {
			aiEmbeddingInitErr = err
			return
		}
		aiEmbeddingClient = client
	})

	if aiEmbeddingClient == nil {
		aiConfigMu.RLock()
		projectID := aiVertexProjectID
		aiConfigMu.RUnlock()

		if projectID == "" {
			return nil, nil // Not configured
		}
		return nil, aiEmbeddingInitErr
	}

	return aiEmbeddingClient, nil
}

// AISearchRequest represents a semantic search request
type AISearchRequest struct {
	Query       string   `json:"query"`
	CompanyID   *string  `json:"company_id,omitempty"`
	SourceTypes []string `json:"source_types,omitempty"`
	Since       *string  `json:"since,omitempty"`
	Limit       int      `json:"limit,omitempty"`
}

// AISearchResultChunk represents a single search result
type AISearchResultChunk struct {
	ID            int64   `json:"id"`
	InteractionID string  `json:"interaction_id"`
	CompanyID     string  `json:"company_id"`
	CompanyName   string  `json:"company_name"`
	SourceType    string  `json:"source_type"`
	OccurredAt    string  `json:"occurred_at"`
	ChunkIndex    int     `json:"chunk_index"`
	ChunkKind     string  `json:"chunk_kind"`
	StartMs       *int    `json:"start_ms,omitempty"`
	EndMs         *int    `json:"end_ms,omitempty"`
	Speaker       *string `json:"speaker,omitempty"`
	Title         *string `json:"title,omitempty"`
	Content       string  `json:"content"`
	Score         float32 `json:"score"`
}

// AISearchResponse represents the semantic search response
type AISearchResponse struct {
	Query      string                `json:"query"`
	Results    []AISearchResultChunk `json:"results"`
	TotalCount int                   `json:"totalCount"`
	SearchType string                `json:"searchType"` // "hybrid" or "vector"
	Limit      int                   `json:"limit"`
}

// handleAISearch performs semantic search on interaction chunks
//
//	@Summary		AI semantic search
//	@Description	Performs hybrid semantic search combining full-text search and vector similarity on interaction chunks
//	@Tags			ai
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		AISearchRequest		true	"Search parameters"
//	@Success		200		{object}	AISearchResponse
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		503		{object}	docs.ErrorResponseWithCode	"AI service unavailable"
//	@Router			/ai/search [post]
func (s *Server) handleAISearch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse request body
	var req AISearchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Validate query
	query := strings.TrimSpace(req.Query)
	if query == "" {
		s.errorResponse(w, http.StatusBadRequest, "Query is required")
		return
	}
	if len(query) < 2 {
		s.errorResponse(w, http.StatusBadRequest, "Query must be at least 2 characters")
		return
	}

	// Set default limit
	limit := req.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	// Get embedding client
	embeddingClient, err := getEmbeddingClient()
	if err != nil {
		s.logger.Error("failed to initialize embedding client", "error", err)
		s.errorResponseWithCode(w, http.StatusServiceUnavailable, "AI search temporarily unavailable", "AI_UNAVAILABLE")
		return
	}
	if embeddingClient == nil {
		s.errorResponseWithCode(w, http.StatusServiceUnavailable, "AI search not configured", "AI_UNAVAILABLE")
		return
	}

	// Generate embedding for query with timeout
	embedCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	embResult, err := embeddingClient.Embed(embedCtx, query)
	if err != nil {
		s.logger.Error("failed to embed query", "error", err, "query", query)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to process query")
		return
	}

	// Parse optional filters
	var companyID pgtype.UUID
	if req.CompanyID != nil && *req.CompanyID != "" {
		if err := companyID.Scan(*req.CompanyID); err != nil {
			s.errorResponse(w, http.StatusBadRequest, "Invalid company_id format")
			return
		}
	}

	var since pgtype.Timestamptz
	if req.Since != nil && *req.Since != "" {
		t, err := time.Parse(time.RFC3339, *req.Since)
		if err != nil {
			// Try date-only format
			t, err = time.Parse("2006-01-02", *req.Since)
			if err != nil {
				s.errorResponse(w, http.StatusBadRequest, "Invalid since date format (use RFC3339 or YYYY-MM-DD)")
				return
			}
		}
		since = pgtype.Timestamptz{Time: t, Valid: true}
	}

	// Execute hybrid search
	embedding := pgvector.NewVector(embResult.Embedding)

	results, err := s.queries.HybridSearchChunks(ctx, db.HybridSearchChunksParams{
		WebsearchToTsquery: query,
		Embedding:          embedding,
		Column3:            companyID,
		Column4:            req.SourceTypes,
		Column5:            since,
		Limit:              int32(limit),
	})
	if err != nil {
		s.logger.Error("hybrid search failed", "error", err, "query", query)
		s.errorResponse(w, http.StatusInternalServerError, "Search failed")
		return
	}

	s.logger.Info("AI search completed",
		"query", query,
		"results", len(results),
		"limit", limit)

	// Convert results to response format
	response := AISearchResponse{
		Query:      query,
		Results:    make([]AISearchResultChunk, 0, len(results)),
		TotalCount: len(results),
		SearchType: "hybrid",
		Limit:      limit,
	}

	for _, r := range results {
		chunk := AISearchResultChunk{
			ID:         r.ID,
			CompanyID:  uuidToString(r.CompanyID),
			SourceType: r.SourceType,
			ChunkIndex: int(r.ChunkIndex),
			ChunkKind:  r.ChunkKind,
			Content:    r.Content,
			Score:      r.Score,
		}

		if r.InteractionID.Valid {
			chunk.InteractionID = uuidToString(r.InteractionID)
		}
		if r.CompanyName.Valid {
			chunk.CompanyName = r.CompanyName.String
		}
		if r.OccurredAt.Valid {
			chunk.OccurredAt = r.OccurredAt.Time.Format(time.RFC3339)
		}
		if r.StartMs.Valid {
			ms := int(r.StartMs.Int64)
			chunk.StartMs = &ms
		}
		if r.EndMs.Valid {
			ms := int(r.EndMs.Int64)
			chunk.EndMs = &ms
		}
		if r.Speaker.Valid {
			chunk.Speaker = &r.Speaker.String
		}
		if r.Title.Valid {
			chunk.Title = &r.Title.String
		}

		response.Results = append(response.Results, chunk)
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// getGeminiClient returns a lazily-initialized Gemini client for AI chat
// Uses gemini-3-pro-preview model for better reasoning.
func getGeminiClient() (*ai.RetryableGeminiClient, error) {
	aiGeminiOnce.Do(func() {
		aiConfigMu.RLock()
		projectID := aiVertexProjectID
		aiConfigMu.RUnlock()

		if projectID == "" {
			aiGeminiInitErr = nil
			return
		}

		client, err := ai.NewRetryableGeminiClient(context.Background(), projectID, ai.GeminiProModel)
		if err != nil {
			aiGeminiInitErr = err
			return
		}
		aiGeminiClient = client
	})

	if aiGeminiClient == nil {
		aiConfigMu.RLock()
		projectID := aiVertexProjectID
		aiConfigMu.RUnlock()

		if projectID == "" {
			return nil, nil
		}
		return nil, aiGeminiInitErr
	}

	return aiGeminiClient, nil
}

// AIChatCompanyContext contains company data passed from the frontend
type AIChatCompanyContext struct {
	ID                   string   `json:"id"`
	Name                 *string  `json:"name"`
	ClosedWonARR         *float64 `json:"closedWonArr"`
	ProductionStatus     *string  `json:"productionStatus"`
	LifecyclePhase       *string  `json:"lifecyclePhase"`
	CSMOwner             *string  `json:"csmOwner"`
	OwnerName            *string  `json:"ownerName"`
	OwnerEmail           *string  `json:"ownerEmail"`
	CSEOwner             *string  `json:"cseOwner"`
	CSAOwner             *string  `json:"csaOwner"`
	Region               *string  `json:"region"`
	TerritoryRegion      *string  `json:"territoryRegion"`
	ProductsInProduction *string  `json:"productsInProduction"`
	FeaturesUtilized     *string  `json:"featuresUtilized"`
	CloudProviders       *string  `json:"cloudProviders"`
	BusinessUseCases     *string  `json:"businessUseCases"`
	SyncCadence          *string  `json:"syncCadence"`
	CSTop30              *bool    `json:"csTop30"`
	AccountRating        *string  `json:"accountRating"`
	ICPFireLabel         *string  `json:"icpFireLabel"`
	PropensityType       *string  `json:"propensityType"`
	Churn                *bool    `json:"churn"`
}

// AIChatHistoryMessage represents a message in the conversation history
type AIChatHistoryMessage struct {
	Role    string `json:"role"` // "user" or "assistant"
	Content string `json:"content"`
}

// AIChatRequest represents a chat request with optional context
// SurfaceContextInput represents the resource the user is viewing when they click "Ask AI"
type SurfaceContextInput struct {
	SourceType string `json:"sourceType"`
	RecordID   string `json:"recordId"`
	Title      string `json:"title"`
}

type AIChatRequest struct {
	Message        string                 `json:"message"`
	History        []AIChatHistoryMessage `json:"history,omitempty"`
	CompanyID      *string                `json:"companyId,omitempty"`
	CompanyContext *AIChatCompanyContext  `json:"companyContext,omitempty"`
	SourceTypes    []string               `json:"sourceTypes,omitempty"`
	Scope          *string                `json:"scope,omitempty"`      // "docs", "accounts", or "all"
	ContextID      string                 `json:"context_id,omitempty"` // A2A session ID for multi-turn conversations
	SurfaceContext *SurfaceContextInput   `json:"surfaceContext,omitempty"`
}

// AIChatSource represents a source used for the response
type AIChatSource struct {
	CompanyID      string  `json:"companyId"`
	CompanyName    string  `json:"companyName"`
	SourceType     string  `json:"sourceType"`
	SourceRecordID string  `json:"sourceRecordId"`
	OccurredAt     string  `json:"occurredAt"`
	Title          *string `json:"title,omitempty"`
	Content        string  `json:"content"`
}

// AIChatResponse represents the chat response
type AIChatResponse struct {
	Message      string         `json:"message"`
	Sources      []AIChatSource `json:"sources"`
	DocCitations []DocCitation  `json:"doc_citations,omitempty"` // For docs-scoped chat
	PromptTokens int            `json:"promptTokens"`
	TotalTokens  int            `json:"totalTokens"`
}

// buildContentsFromHistory converts conversation history to Gemini content format
// and appends the current message
func buildContentsFromHistory(history []AIChatHistoryMessage, currentMessage string) []*ai.GeminiContent {
	contents := make([]*ai.GeminiContent, 0, len(history)+1)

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

const chatSystemPromptWithTools = `You are a helpful Customer Success assistant for Solo.io. Your role is to help team members quickly find and understand customer information and interactions.

You are currently helping with the account: %s (ID: %s)

You have access to the following tools to gather information about this account. Use them as needed to answer questions:
- get_account_info: Get account overview including ARR, status, owners, products, and next renewal date
- get_recent_activity: Get recent interactions timeline (emails, calls, meetings, tickets) with optional source_type filter
- search_interactions: Semantic search through interaction content to find specific topics or discussions
- get_contacts: Get contacts with engagement metrics (call counts, email counts, meeting counts)
- get_open_issues: Get consolidated open issues from Zendesk tickets and GitHub issues
- get_opportunities: Get sales opportunities with line item details
- get_tasks: Get pending tasks and action items
- list_account_goals: Get the account goals, their status, dates, owners, and linked tasks
- create_account_goal: Create a new goal for the current account when the user explicitly asks for it
- attribute_goal_activity: Link an account activity item to one or more goals with a short rationale when the user asks to attribute activity
- get_sentiment_trends: Get customer sentiment trends over time, including satisfaction scores and negative drivers
- get_conversation_details: Get full details of a specific interaction by source_type and record_id
- get_architecture_doc: Get the account's architecture documentation with technical setup, use cases, and key players. Use this when you need deeper context about the customer's environment or business use cases. NOTE: Check the document's last_updated date - todos, planned work, and product versions may be stale, but use cases and key stakeholders should remain accurate.

When answering questions:
1. Use the appropriate tools to gather information before responding.
2. For general "what's happening" questions, start with get_recent_activity.
3. For specific topic searches, use search_interactions.
4. For support/issue questions, use get_open_issues which combines Zendesk and GitHub.
5. For renewal/sales questions, use get_opportunities (includes renewal dates).
6. For sentiment analysis, use get_sentiment_trends.
7. Use get_conversation_details to drill into specific interaction details when needed.
8. Use get_architecture_doc when you need richer context about the customer's technical environment, deployment architecture, use cases, or key stakeholders.
9. Use list_account_goals when the user asks about success plans, goals, milestones, or linked work.
10. Use create_account_goal only when the user explicitly asks to create a goal. Do not invent dates, owners, or status values that the user did not provide.
11. Use attribute_goal_activity only when the user explicitly asks to attribute/link activity to goals. Include a concise rationale grounded in the activity.
12. Synthesize information from multiple tools when helpful.

Format your responses in a clear, readable way. Use bullet points for lists when appropriate.`

// chatInvestigationPromptAddendum is appended to the system prompt when reproduction tools are available
const chatInvestigationPromptAddendum = `

## Investigation Mode

You also have access to reproduction tools that can create isolated kind clusters to reproduce customer issues.

### When to Research First
If the user asks a general question like "can this be reproduced?" or "investigate this ticket" without clear direction, first gather context:
1. Use get_open_issues and search_interactions to understand the issue.
2. Classify: Is it reproducible in a kind cluster (K8s-native components only)? If it needs external cloud services, provide a manual plan instead.
3. If reproduction is appropriate, use the reproduction tools to run and analyze it.

### Important
- Use query_environment ONLY after reproduction completes, to run additional commands against the live cluster.`

// maxToolIterations limits the agentic loop to prevent infinite loops
const maxToolIterations = 10

// handleAIChat handles AI chat requests
//
//	@Summary		AI chat
//	@Description	AI-powered chat using Gemini with tool-based data retrieval. Supports scopes: "docs" (documentation RAG), "accounts" (account-specific), "all" (combined).
//	@Tags			ai
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		AIChatRequest	true	"Chat request"
//	@Success		200		{object}	AIChatResponse
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid request"
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		503		{object}	docs.ErrorResponseWithCode	"AI service unavailable"
//	@Router			/ai/chat [post]
func (s *Server) handleAIChat(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse request body
	var req AIChatRequest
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

	// Validate and normalize scope
	scope := "accounts" // default scope for legacy behavior
	if req.Scope != nil && *req.Scope != "" {
		switch *req.Scope {
		case "docs", "accounts", "all":
			scope = *req.Scope
		default:
			s.errorResponse(w, http.StatusBadRequest, "Invalid scope. Must be 'docs', 'accounts', or 'all'")
			return
		}
	}

	// Handle docs-scoped chat (no company ID required)
	if scope == "docs" {
		s.handleDocsScopedChatRequest(w, r, message, req.History)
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

	// Parse company ID
	var companyID pgtype.UUID
	var companyName string = "Unknown Account"

	if req.CompanyContext != nil && req.CompanyContext.ID != "" {
		if err := companyID.Scan(req.CompanyContext.ID); err != nil {
			s.logger.Warn("invalid company ID in context", "error", err, "id", req.CompanyContext.ID)
		}
		if req.CompanyContext.Name != nil && *req.CompanyContext.Name != "" {
			companyName = *req.CompanyContext.Name
		}
	} else if req.CompanyID != nil && *req.CompanyID != "" {
		if err := companyID.Scan(*req.CompanyID); err != nil {
			s.errorResponse(w, http.StatusBadRequest, "Invalid company_id format")
			return
		}
		// Try to get company name
		company, err := s.queries.GetCompanyByID(ctx, companyID)
		if err == nil && company.Name.Valid {
			companyName = company.Name.String
		}
	}

	if !companyID.Valid {
		s.errorResponse(w, http.StatusBadRequest, "Company ID is required for AI chat")
		return
	}

	// Build system prompt
	systemPrompt := fmt.Sprintf(chatSystemPromptWithTools, companyName, uuidToString(companyID))

	// Append surface context if the user clicked "Ask AI" on a specific resource
	if req.SurfaceContext != nil {
		systemPrompt += fmt.Sprintf(`

## Active Resource Context
The user is viewing a specific resource:
- Source Type: %s
- Record ID: %s
- Title: %s

Before answering, use get_conversation_details with source_type="%s" and record_id="%s" to fetch full details.`,
			req.SurfaceContext.SourceType, req.SurfaceContext.RecordID, req.SurfaceContext.Title,
			req.SurfaceContext.SourceType, req.SurfaceContext.RecordID)
	}

	// Create tool executor context
	toolCtx := &toolExecutorContext{
		server:    s,
		ctx:       ctx,
		companyID: companyID,
		sources:   make([]AIChatSource, 0),
	}

	// Build initial contents from conversation history + current message
	contents := buildContentsFromHistory(req.History, message)

	// Get tools and convert to Gemini format
	claudeTools := ai.CSMTools()
	tools := ai.ConvertClaudeToolsToGemini(claudeTools)

	chatTimeout := 120 * time.Second
	if s.reproductionMCP != nil {
		chatTimeout = 12 * time.Minute
	}
	chatCtx, chatCancel := context.WithTimeout(ctx, chatTimeout)
	defer chatCancel()

	loopResult, err := runAccountChatToolLoop(chatCtx, geminiClient, toolCtx, accountChatLoopConfig{
		systemPrompt:  systemPrompt,
		contents:      contents,
		tools:         tools,
		maxIterations: maxToolIterations,
		maxTokens:     4096,
		message:       message,
	})
	if err != nil {
		s.logger.Error("Gemini chat failed", "error", err, "message", message)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to generate response")
		return
	}
	if loopResult.finalResponse == "" {
		s.logger.Error("Gemini chat returned empty final response",
			"message", message,
			"finish_reason", loopResult.lastFinishReason,
			"thought_tokens", loopResult.lastThoughtTokens,
			"prompt_tokens", loopResult.totalPromptTokens,
			"completion_tokens", loopResult.totalCompletionTokens)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to generate response")
		return
	}

	s.logger.Info("AI chat completed",
		"message_length", len(message),
		"sources_collected", len(toolCtx.sources),
		"prompt_tokens", loopResult.totalPromptTokens,
		"total_tokens", loopResult.totalPromptTokens+loopResult.totalCompletionTokens,
		"exhausted_tool_iterations", loopResult.exhaustedToolIterations)

	response := AIChatResponse{
		Message:      loopResult.finalResponse,
		Sources:      toolCtx.sources,
		PromptTokens: loopResult.totalPromptTokens,
		TotalTokens:  loopResult.totalPromptTokens + loopResult.totalCompletionTokens,
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// geminiFunctionNames extracts function names for logging
func geminiFunctionNames(calls []ai.GeminiFunctionCall) []string {
	names := make([]string, len(calls))
	for i, c := range calls {
		names[i] = c.Name
	}
	return names
}

type geminiToolChatClient interface {
	ChatWithTools(ctx context.Context, req ai.GeminiChatWithToolsRequest) (*ai.ChatResult, []ai.GeminiFunctionCall, []*ai.GeminiContent, error)
}

type accountChatLoopConfig struct {
	systemPrompt  string
	contents      []*ai.GeminiContent
	tools         []ai.GeminiTool
	maxIterations int
	maxTokens     int
	message       string
	sse           *SSEWriter
}

type accountChatLoopResult struct {
	finalResponse           string
	totalPromptTokens       int
	totalCompletionTokens   int
	lastFinishReason        string
	lastThoughtTokens       int
	exhaustedToolIterations bool
}

const accountChatFinalSynthesisPrompt = `

You have reached the internal tool-call limit for this turn. Do not call any more tools.
Write the best answer using the tool results already gathered. If some details are missing,
state what could not be verified and suggest the most useful follow-up question.`

const accountChatEmptyResponseSynthesisPrompt = `

The previous model turn returned no text after tool results. Do not call any more tools.
Write a concise, useful answer now using the tool results already gathered.`

func runAccountChatToolLoop(ctx context.Context, geminiClient geminiToolChatClient, toolCtx *toolExecutorContext, cfg accountChatLoopConfig) (accountChatLoopResult, error) {
	if cfg.maxIterations <= 0 {
		cfg.maxIterations = maxToolIterations
	}
	if cfg.maxTokens <= 0 {
		cfg.maxTokens = 4096
	}

	contents := append([]*ai.GeminiContent(nil), cfg.contents...)
	result := accountChatLoopResult{}
	usedTools := false

	forceFinalSynthesis := func(promptAddendum string) error {
		if cfg.sse != nil {
			if err := cfg.sse.SendEvent(SSEEvent{Type: "status", Status: "thinking"}); err != nil {
				return fmt.Errorf("sending final synthesis thinking event: %w", err)
			}
		}

		maxTokens := cfg.maxTokens
		if maxTokens < 8192 {
			maxTokens = 8192
		}
		chatResult, functionCalls, _, err := geminiClient.ChatWithTools(ctx, ai.GeminiChatWithToolsRequest{
			SystemPrompt: cfg.systemPrompt + promptAddendum,
			Contents:     contents,
			MaxTokens:    maxTokens,
		})
		if err != nil {
			return fmt.Errorf("chat with tools disabled: %w", err)
		}

		result.totalPromptTokens += chatResult.PromptTokens
		result.totalCompletionTokens += chatResult.CompletionTokens
		result.lastFinishReason = chatResult.FinishReason
		result.lastThoughtTokens = chatResult.ThoughtTokens
		result.finalResponse = strings.TrimSpace(chatResult.Response)

		if len(functionCalls) > 0 && toolCtx != nil && toolCtx.server != nil {
			toolCtx.server.logger.Warn("Gemini returned tool calls during forced final synthesis; ignoring",
				"functions", geminiFunctionNames(functionCalls))
		}
		return nil
	}

	for iteration := 0; iteration < cfg.maxIterations; iteration++ {
		if cfg.sse != nil {
			if err := cfg.sse.SendEvent(SSEEvent{Type: "status", Status: "thinking"}); err != nil {
				return result, fmt.Errorf("sending thinking event: %w", err)
			}
		}

		chatResult, functionCalls, responseContent, err := geminiClient.ChatWithTools(ctx, ai.GeminiChatWithToolsRequest{
			SystemPrompt: cfg.systemPrompt,
			Contents:     contents,
			Tools:        cfg.tools,
			MaxTokens:    cfg.maxTokens,
		})
		if err != nil {
			return result, fmt.Errorf("chat with tools at iteration %d: %w", iteration, err)
		}

		result.totalPromptTokens += chatResult.PromptTokens
		result.totalCompletionTokens += chatResult.CompletionTokens
		result.lastFinishReason = chatResult.FinishReason
		result.lastThoughtTokens = chatResult.ThoughtTokens

		if len(functionCalls) == 0 {
			result.finalResponse = strings.TrimSpace(chatResult.Response)
			if result.finalResponse == "" && usedTools && !isBlockedGeminiFinishReason(chatResult.FinishReason) {
				if toolCtx != nil && toolCtx.server != nil {
					toolCtx.server.logger.Warn("Gemini returned empty response after tool calls; forcing final synthesis",
						"iteration", iteration,
						"finish_reason", chatResult.FinishReason,
						"prompt_tokens", chatResult.PromptTokens,
						"completion_tokens", chatResult.CompletionTokens,
						"thought_tokens", chatResult.ThoughtTokens)
				}
				if err := forceFinalSynthesis(accountChatEmptyResponseSynthesisPrompt); err != nil {
					return result, fmt.Errorf("final synthesis after empty response: %w", err)
				}
			}
			return result, nil
		}
		usedTools = true

		if toolCtx != nil && toolCtx.server != nil {
			toolCtx.server.logger.Info("Processing function calls",
				"iteration", iteration,
				"num_functions", len(functionCalls),
				"functions", geminiFunctionNames(functionCalls))
		}

		functionResponses := make([]ai.GeminiFunctionResponse, 0, len(functionCalls))
		for _, fc := range functionCalls {
			if cfg.sse != nil {
				if err := cfg.sse.SendEvent(SSEEvent{
					Type:   "status",
					Status: "calling_tool",
					Tool:   fc.Name,
				}); err != nil {
					return result, fmt.Errorf("sending calling_tool event: %w", err)
				}
			}

			funcResult := toolCtx.executeGeminiFunction(fc)
			functionResponses = append(functionResponses, funcResult)

			if cfg.sse != nil {
				if err := cfg.sse.SendEvent(SSEEvent{
					Type:    "status",
					Status:  "tool_complete",
					Tool:    fc.Name,
					Summary: summarizeToolResult(fc.Name, funcResult.Response),
				}); err != nil {
					return result, fmt.Errorf("sending tool_complete event: %w", err)
				}
			}
		}

		contents = append(contents, responseContent...)
		contents = append(contents, ai.BuildGeminiFunctionResponseContent(functionResponses))
	}

	result.exhaustedToolIterations = true
	if toolCtx != nil && toolCtx.server != nil {
		toolCtx.server.logger.Warn("AI chat exhausted tool iterations; forcing final synthesis",
			"message", cfg.message,
			"max_iterations", cfg.maxIterations)
	}
	if err := forceFinalSynthesis(accountChatFinalSynthesisPrompt); err != nil {
		return result, fmt.Errorf("final synthesis after tool limit: %w", err)
	}

	return result, nil
}

func isBlockedGeminiFinishReason(reason string) bool {
	switch strings.ToUpper(reason) {
	case "SAFETY", "PROHIBITED_CONTENT", "BLOCKLIST", "SPII", "RECITATION", "LANGUAGE", "IMAGE_SAFETY", "IMAGE_PROHIBITED_CONTENT", "IMAGE_RECITATION":
		return true
	default:
		return false
	}
}

// toolExecutorContext holds state for tool execution within a chat session
type toolExecutorContext struct {
	server    *Server
	ctx       context.Context
	companyID pgtype.UUID
	sources   []AIChatSource // Collected from search_interactions
	sse       *SSEWriter     // Non-nil in streaming handler, used for investigation progress events
}

// executeGeminiFunction runs a single function call and returns a Gemini function response
func (t *toolExecutorContext) executeGeminiFunction(fc ai.GeminiFunctionCall) ai.GeminiFunctionResponse {
	var result string
	var isError bool

	// Convert Args map to json.RawMessage for tool execution
	argsJSON, _ := json.Marshal(fc.Args)

	switch fc.Name {
	case "get_account_info":
		result, isError = t.executeGetAccountInfo()
	case "get_recent_activity":
		result, isError = t.executeGetRecentActivity(argsJSON)
	case "search_interactions":
		result, isError = t.executeSearchInteractions(argsJSON)
	case "get_contacts":
		result, isError = t.executeGetContacts(argsJSON)
	case "get_open_issues":
		result, isError = t.executeGetOpenIssues(argsJSON)
	case "get_opportunities":
		result, isError = t.executeGetOpportunities(argsJSON)
	case "get_tasks":
		result, isError = t.executeGetTasks(argsJSON)
	case "list_account_goals":
		result, isError = t.executeListAccountGoals(argsJSON)
	case "create_account_goal":
		result, isError = t.executeCreateAccountGoal(argsJSON)
	case "attribute_goal_activity":
		result, isError = t.executeAttributeGoalActivity(argsJSON)
	case "get_sentiment_trends":
		result, isError = t.executeGetSentimentTrends(argsJSON)
	case "get_conversation_details":
		result, isError = t.executeGetConversationDetails(argsJSON)
	case "get_architecture_doc":
		result, isError = t.executeGetArchitectureDoc()
	case "list_playbooks", "reproduce_issue", "get_results", "query_environment", "manage_environment":
		result, isError = t.executeReproductionTool(fc.Name, fc.Args)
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

// executeGetAccountInfo retrieves detailed account information
func (t *toolExecutorContext) executeGetAccountInfo() (string, bool) {
	company, err := t.server.queries.GetCompanyWithNextRenewal(t.ctx, t.companyID)
	if err != nil {
		return fmt.Sprintf("Failed to retrieve account info: %v", err), true
	}

	// Build a structured response
	info := map[string]interface{}{
		"id":   uuidToString(company.ID),
		"name": textToString(company.Name),
	}

	// Fetch ARR from opportunities
	arr, err := t.server.queries.GetActiveARRByCompany(t.ctx, t.companyID)
	if err == nil && arr.Valid {
		info["arr"] = numericToFloat64(arr)
	}

	// Include next renewal date if available
	if company.NextRenewalDate != nil {
		if t, ok := company.NextRenewalDate.(time.Time); ok {
			info["nextRenewalDate"] = t.Format("2006-01-02")
		}
	}

	if company.ProductionStatus.Valid {
		info["productionStatus"] = company.ProductionStatus.String
	}
	if company.LifecyclePhase.Valid {
		info["lifecyclePhase"] = company.LifecyclePhase.String
	}
	if company.CsmOwner.Valid {
		info["csmOwner"] = company.CsmOwner.String
	}
	if company.OwnerName.Valid {
		info["accountOwner"] = company.OwnerName.String
	}
	if company.OwnerEmail.Valid {
		info["ownerEmail"] = company.OwnerEmail.String
	}
	if company.CseOwner.Valid {
		info["cseOwner"] = company.CseOwner.String
	}
	if company.CsaOwner.Valid {
		info["csaOwner"] = company.CsaOwner.String
	}
	if company.Region.Valid {
		info["region"] = company.Region.String
	}
	if company.TerritoryRegion.Valid {
		info["territoryRegion"] = company.TerritoryRegion.String
	}
	if company.ProductsInProduction.Valid {
		info["productsInProduction"] = company.ProductsInProduction.String
	}
	if company.FeaturesUtilized.Valid {
		info["featuresUtilized"] = company.FeaturesUtilized.String
	}
	if company.CloudProviders.Valid {
		info["cloudProviders"] = company.CloudProviders.String
	}
	if company.BusinessUseCases.Valid {
		info["businessUseCases"] = company.BusinessUseCases.String
	}
	if company.SyncCadence.Valid {
		info["syncCadence"] = company.SyncCadence.String
	}
	if company.CsTop30.Valid {
		info["csTop30"] = company.CsTop30.Bool
	}
	if company.AccountRating.Valid {
		info["accountRating"] = company.AccountRating.String
	}
	if company.IcpFireLabel.Valid {
		info["icpFireLabel"] = company.IcpFireLabel.String
	}
	if company.PropensityType.Valid {
		info["propensityType"] = company.PropensityType.String
	}
	if company.Churn.Valid {
		info["churn"] = company.Churn.Bool
	}

	jsonBytes, err := json.Marshal(info)
	if err != nil {
		return fmt.Sprintf("Failed to format account info: %v", err), true
	}

	return string(jsonBytes), false
}

// searchInteractionsInput defines the input schema for search_interactions
type searchInteractionsInput struct {
	Query       string   `json:"query"`
	SourceTypes []string `json:"source_types,omitempty"`
	Limit       int      `json:"limit,omitempty"`
}

// executeSearchInteractions performs semantic search over interactions
func (t *toolExecutorContext) executeSearchInteractions(input json.RawMessage) (string, bool) {
	var params searchInteractionsInput
	if err := json.Unmarshal(input, &params); err != nil {
		return fmt.Sprintf("Invalid input: %v", err), true
	}

	if params.Query == "" {
		return "Query is required", true
	}

	limit := params.Limit
	if limit <= 0 {
		limit = 10
	}
	if limit > 20 {
		limit = 20
	}

	// Get embedding for the query
	embeddingClient, err := getEmbeddingClient()
	if err != nil || embeddingClient == nil {
		return "Embedding service not available", true
	}

	// Use a timeout for the embed call
	embedCtx, cancel := context.WithTimeout(t.ctx, 30*time.Second)
	defer cancel()

	embResult, err := embeddingClient.Embed(embedCtx, params.Query)
	if err != nil {
		return fmt.Sprintf("Failed to process query: %v", err), true
	}

	embedding := pgvector.NewVector(embResult.Embedding)
	results, err := t.server.queries.HybridSearchChunks(t.ctx, db.HybridSearchChunksParams{
		WebsearchToTsquery: params.Query,
		Embedding:          embedding,
		Column3:            t.companyID,
		Column4:            params.SourceTypes,
		Column5:            pgtype.Timestamptz{},
		Limit:              int32(limit),
	})
	if err != nil {
		return fmt.Sprintf("Search failed: %v", err), true
	}

	if len(results) == 0 {
		return "No matching interactions found.", false
	}

	// Build response and collect sources
	var output []map[string]interface{}
	for _, r := range results {
		item := map[string]interface{}{
			"sourceType": r.SourceType,
			"content":    r.Content,
		}
		if r.Title.Valid {
			item["title"] = r.Title.String
		}
		if r.OccurredAt.Valid {
			item["date"] = r.OccurredAt.Time.Format("2006-01-02")
		}
		if r.CompanyName.Valid {
			item["company"] = r.CompanyName.String
		}
		output = append(output, item)

		// Collect source for response
		source := AIChatSource{
			CompanyID:      uuidToString(r.CompanyID),
			SourceType:     r.SourceType,
			SourceRecordID: uuidToString(r.SourceRecordID),
			Content:        truncateString(r.Content, 200),
		}
		if r.CompanyName.Valid {
			source.CompanyName = r.CompanyName.String
		}
		if r.OccurredAt.Valid {
			source.OccurredAt = r.OccurredAt.Time.Format(time.RFC3339)
		}
		if r.Title.Valid {
			source.Title = &r.Title.String
		}
		t.sources = append(t.sources, source)
	}

	jsonBytes, err := json.Marshal(output)
	if err != nil {
		return fmt.Sprintf("Failed to format results: %v", err), true
	}

	return string(jsonBytes), false
}

// contactsInput defines input for get_contacts
type contactsInput struct {
	Limit int `json:"limit,omitempty"`
}

// executeGetContacts retrieves contacts for the company
func (t *toolExecutorContext) executeGetContacts(input json.RawMessage) (string, bool) {
	var params contactsInput
	if err := json.Unmarshal(input, &params); err != nil {
		params.Limit = 20
	}
	if params.Limit <= 0 {
		params.Limit = 20
	}

	contacts, err := t.server.queries.ListEndUsersByCompanyWithActivityCounts(t.ctx, db.ListEndUsersByCompanyWithActivityCountsParams{
		CompanyID: t.companyID,
		Limit:     int32(params.Limit),
	})
	if err != nil {
		return fmt.Sprintf("Failed to retrieve contacts: %v", err), true
	}

	if len(contacts) == 0 {
		return "No contacts found for this account.", false
	}

	var output []map[string]interface{}
	for _, c := range contacts {
		contact := map[string]interface{}{
			"id":                 uuidToString(c.ID),
			"email":              textToPtr(c.Email),
			"firstName":          textToPtr(c.FirstName),
			"lastName":           textToPtr(c.LastName),
			"title":              textToPtr(c.Title),
			"gongCallCount":      c.GongCallCount,
			"emailCount":         c.EmailCount,
			"calendarEventCount": c.CalendarEventCount,
			"totalActivityCount": c.TotalActivityCount,
		}
		output = append(output, contact)
	}

	jsonBytes, err := json.Marshal(output)
	if err != nil {
		return fmt.Sprintf("Failed to format contacts: %v", err), true
	}

	return string(jsonBytes), false
}

// tasksInput defines input for get_tasks
type tasksInput struct {
	IncludeCompleted bool `json:"include_completed,omitempty"`
	Limit            int  `json:"limit,omitempty"`
}

type listAccountGoalsInput struct {
	IncludeCompleted bool `json:"include_completed,omitempty"`
}

type createAccountGoalInput struct {
	Title             string   `json:"title"`
	Description       *string  `json:"description,omitempty"`
	GoalStatement     *string  `json:"goal_statement,omitempty"`
	WhyThisMatters    *string  `json:"why_this_matters,omitempty"`
	EvidenceSummary   *string  `json:"evidence_summary,omitempty"`
	SuccessIndicators []string `json:"success_indicators,omitempty"`
	Priority          *string  `json:"priority,omitempty"`
	Status            *string  `json:"status,omitempty"`
	OwnerUserID       *string  `json:"owner_user_id,omitempty"`
	StartDate         *string  `json:"start_date,omitempty"`
	TargetDate        *string  `json:"target_date,omitempty"`
}

type attributeGoalActivityInput struct {
	SourceType       string                         `json:"source_type"`
	SourceRecordID   *string                        `json:"source_record_id,omitempty"`
	ConversationKey  *string                        `json:"conversation_key,omitempty"`
	GoalAttributions []attributeGoalAttributionItem `json:"goal_attributions"`
}

type attributeGoalAttributionItem struct {
	GoalID           string  `json:"goal_id"`
	Rationale        *string `json:"rationale,omitempty"`
	EvidenceStrength *string `json:"evidence_strength,omitempty"`
}

func (t *toolExecutorContext) executeListAccountGoals(input json.RawMessage) (string, bool) {
	var params listAccountGoalsInput
	_ = json.Unmarshal(input, &params)

	goals, err := t.server.queries.ListCompanyGoals(t.ctx, t.companyID)
	if err != nil {
		return fmt.Sprintf("Failed to retrieve account goals: %v", err), true
	}

	tasksByGoalID, err := t.server.listGoalTasksByCompany(t.ctx, t.companyID)
	if err != nil {
		return fmt.Sprintf("Failed to retrieve goal tasks: %v", err), true
	}
	activitiesByGoalID, err := t.server.listGoalActivitiesByCompany(t.ctx, t.companyID)
	if err != nil {
		return fmt.Sprintf("Failed to retrieve goal activities: %v", err), true
	}

	response := make([]GoalResponse, 0, len(goals))
	for _, goal := range goals {
		if !params.IncludeCompleted && goal.Status == "complete" {
			continue
		}
		goalID := uuidToString(goal.ID)
		response = append(response, goalResponseFromList(goal, tasksByGoalID[goalID], activitiesByGoalID[goalID]))
	}

	jsonBytes, err := json.Marshal(response)
	if err != nil {
		return fmt.Sprintf("Failed to format account goals: %v", err), true
	}

	return string(jsonBytes), false
}

// executeGetTasks retrieves tasks for the company
func (t *toolExecutorContext) executeGetTasks(input json.RawMessage) (string, bool) {
	var params tasksInput
	if err := json.Unmarshal(input, &params); err != nil {
		params.Limit = 20
	}
	if params.Limit <= 0 {
		params.Limit = 20
	}

	tasks, err := t.server.queries.ListTasksByCompanyWithDetails(t.ctx, db.ListTasksByCompanyWithDetailsParams{
		CompanyID: t.companyID,
		Limit:     int32(params.Limit),
		Offset:    0,
	})
	if err != nil {
		return fmt.Sprintf("Failed to retrieve tasks: %v", err), true
	}

	// Filter out completed if not requested
	var filtered []db.ListTasksByCompanyWithDetailsRow
	for _, task := range tasks {
		if !params.IncludeCompleted && task.Status.Valid && task.Status.String == "completed" {
			continue
		}
		filtered = append(filtered, task)
	}

	if len(filtered) == 0 {
		return "No tasks found for this account.", false
	}

	var output []map[string]interface{}
	for _, task := range filtered {
		item := map[string]interface{}{
			"id": uuidToString(task.ID),
		}
		if task.Action.Valid {
			item["title"] = task.Action.String
		}
		if task.Status.Valid {
			item["status"] = task.Status.String
		}
		if task.Priority.Valid {
			item["priority"] = task.Priority.String
		}
		if task.DueDate.Valid {
			item["dueDate"] = task.DueDate.Time.Format("2006-01-02")
		}
		if task.Description.Valid {
			item["description"] = truncateString(task.Description.String, 200)
		}
		output = append(output, item)
	}

	jsonBytes, err := json.Marshal(output)
	if err != nil {
		return fmt.Sprintf("Failed to format tasks: %v", err), true
	}

	return string(jsonBytes), false
}

func (t *toolExecutorContext) executeCreateAccountGoal(input json.RawMessage) (string, bool) {
	var params createAccountGoalInput
	if err := json.Unmarshal(input, &params); err != nil {
		return fmt.Sprintf("Failed to parse create_account_goal input: %v", err), true
	}

	title := strings.TrimSpace(params.Title)
	if title == "" {
		return "title is required", true
	}

	status := "on_track"
	if params.Status != nil && strings.TrimSpace(*params.Status) != "" {
		status = strings.TrimSpace(*params.Status)
	}
	if !isValidGoalStatus(status) {
		return "invalid status", true
	}

	priority, err := normalizeGoalPriority(params.Priority)
	if err != nil {
		return "invalid priority", true
	}
	successIndicators, err := marshalSuccessIndicators(params.SuccessIndicators)
	if err != nil {
		return "invalid success_indicators", true
	}

	ownerUserID, err := t.server.resolveGoalOwnerID(t.ctx, params.OwnerUserID)
	if err != nil {
		return fmt.Sprintf("Failed to resolve goal owner: %v", err), true
	}

	createParams := db.CreateAccountGoalParams{
		CompanyID:         t.companyID,
		Title:             title,
		GoalStatement:     optionalGoalText(params.GoalStatement),
		WhyThisMatters:    optionalGoalText(params.WhyThisMatters),
		EvidenceSummary:   optionalGoalText(params.EvidenceSummary),
		SuccessIndicators: successIndicators,
		Priority:          priority,
		Status:            status,
		OwnerUserID:       ownerUserID,
		CreatedByAgent:    agentText(agentMarkerAIChat),
	}

	if params.Description != nil && strings.TrimSpace(*params.Description) != "" {
		createParams.Description = pgtype.Text{String: strings.TrimSpace(*params.Description), Valid: true}
	}
	if params.StartDate != nil && strings.TrimSpace(*params.StartDate) != "" {
		startDate, err := parseGoalDate(strings.TrimSpace(*params.StartDate))
		if err != nil {
			return "invalid start_date", true
		}
		createParams.StartDate = startDate
	}
	if params.TargetDate != nil && strings.TrimSpace(*params.TargetDate) != "" {
		targetDate, err := parseGoalDate(strings.TrimSpace(*params.TargetDate))
		if err != nil {
			return "invalid target_date", true
		}
		createParams.TargetDate = targetDate
	}

	goal, err := t.server.queries.CreateAccountGoal(t.ctx, createParams)
	if err != nil {
		return fmt.Sprintf("Failed to create account goal: %v", err), true
	}

	if user := getUserFromContext(t.ctx); user != nil {
		t.server.auditLogger.LogAsync(t.ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionCreate,
			ResourceType: audit.ResourceGoal,
			ResourceID:   uuidToString(goal.ID),
			ResourceName: goal.Title,
			Details: map[string]interface{}{
				"companyId": uuidToString(goal.CompanyID),
				"status":    goal.Status,
				"title":     goal.Title,
				"source":    "ai_chat",
			},
		})
	}

	jsonBytes, err := json.Marshal(goalResponseFromCreate(goal, []TaskResponse{}, []GoalActivityResponse{}))
	if err != nil {
		return fmt.Sprintf("Failed to format created goal: %v", err), true
	}

	return string(jsonBytes), false
}

func (t *toolExecutorContext) executeAttributeGoalActivity(input json.RawMessage) (string, bool) {
	var params attributeGoalActivityInput
	if err := json.Unmarshal(input, &params); err != nil {
		return fmt.Sprintf("Failed to parse attribute_goal_activity input: %v", err), true
	}

	target, err := parseGoalActivityLinkTarget(params.SourceType, params.SourceRecordID, params.ConversationKey)
	if err != nil {
		return "invalid goal activity target", true
	}

	attributionRequests := make([]GoalAttributionRequest, 0, len(params.GoalAttributions))
	for _, attribution := range params.GoalAttributions {
		attributionRequests = append(attributionRequests, GoalAttributionRequest{
			GoalID:           attribution.GoalID,
			Rationale:        attribution.Rationale,
			EvidenceStrength: attribution.EvidenceStrength,
		})
	}

	var linkedGoals []ActivityGoalResponse
	err = t.server.withWriteQuerier(t.ctx, func(queries db.Querier) error {
		resolvedGoals, attributions, err := t.server.resolveGoalActivityAttributions(t.ctx, queries, t.companyID, attributionRequests, currentUserIDForGoalActivityLink(t.ctx, queries))
		if err != nil {
			return err
		}
		if err := t.server.replaceGoalLinksForTarget(t.ctx, queries, t.companyID, target, attributions, agentMarkerAIChat); err != nil {
			return err
		}
		linkedGoals = resolvedGoals
		return nil
	})
	if err != nil {
		if errors.Is(err, errInvalidActivityLogGoals) {
			return "invalid goal_attributions", true
		}
		return fmt.Sprintf("Failed to attribute activity to goals: %v", err), true
	}

	if linkedGoals == nil {
		linkedGoals = []ActivityGoalResponse{}
	}

	jsonBytes, err := json.Marshal(GoalActivityLinksResponse{Goals: linkedGoals})
	if err != nil {
		return fmt.Sprintf("Failed to format goal attributions: %v", err), true
	}

	return string(jsonBytes), false
}

// sentimentTrendsInput defines input for get_sentiment_trends
type sentimentTrendsInput struct {
	WindowDays     int    `json:"window_days,omitempty"`
	Granularity    string `json:"granularity,omitempty"`
	IncludeDrivers *bool  `json:"include_drivers,omitempty"`
	DriversLimit   int    `json:"drivers_limit,omitempty"`
}

// executeGetSentimentTrends retrieves sentiment trends for the company
func (t *toolExecutorContext) executeGetSentimentTrends(input json.RawMessage) (string, bool) {
	var params sentimentTrendsInput
	if err := json.Unmarshal(input, &params); err != nil {
		// Use defaults
		params.WindowDays = 90
		params.Granularity = "week"
		params.DriversLimit = 5
	}

	// Apply defaults and limits
	if params.WindowDays <= 0 {
		params.WindowDays = 90
	}
	if params.WindowDays > 365 {
		params.WindowDays = 365
	}

	if params.Granularity == "" {
		params.Granularity = "week"
	}
	switch params.Granularity {
	case "day", "daily":
		params.Granularity = "day"
	case "month", "monthly":
		params.Granularity = "month"
	default:
		params.Granularity = "week"
	}

	includeDrivers := true
	if params.IncludeDrivers != nil {
		includeDrivers = *params.IncludeDrivers
	}

	if params.DriversLimit <= 0 {
		params.DriversLimit = 5
	}
	if params.DriversLimit > 10 {
		params.DriversLimit = 10
	}

	// Get time series data
	timeseries, err := t.server.queries.GetSentimentTimeSeries(t.ctx, db.GetSentimentTimeSeriesParams{
		CompanyID: t.companyID,
		Column2:   pgtype.Text{String: strconv.Itoa(params.WindowDays), Valid: true},
		Column3:   nil, // All source types
		DateTrunc: params.Granularity,
	})
	if err != nil {
		return fmt.Sprintf("Failed to retrieve sentiment data: %v", err), true
	}

	// Build response
	response := map[string]interface{}{}

	// Format timeseries
	if len(timeseries) == 0 {
		response["message"] = "No sentiment data available for this account in the specified time window."
		response["timeseries"] = []interface{}{}
	} else {
		buckets := make([]map[string]interface{}, len(timeseries))
		for i, ts := range timeseries {
			totalInteractions := ts.AccountInteractionCount + ts.SupportInteractionCount
			confidence := "high"
			if totalInteractions < 3 {
				confidence = "low"
			} else if totalInteractions < 10 {
				confidence = "medium"
			}

			buckets[i] = map[string]interface{}{
				"period":                  ts.Bucket.Time.Format("2006-01-02"),
				"avgAccountSentiment":     ts.AvgAccountSentiment,
				"avgSupportSentiment":     ts.AvgSupportSentiment,
				"negativeRate":            ts.NegRate,
				"positiveRate":            ts.PosRate,
				"neutralRate":             ts.NeuRate,
				"accountInteractionCount": ts.AccountInteractionCount,
				"supportInteractionCount": ts.SupportInteractionCount,
				"confidence":              confidence,
			}
		}
		response["timeseries"] = buckets

		// Calculate overall stats using Account Sentiment
		var totalAccountInteractions int32
		var weightedSum float32
		for _, ts := range timeseries {
			totalAccountInteractions += ts.AccountInteractionCount
			weightedSum += ts.AvgAccountSentiment * float32(ts.AccountInteractionCount)
		}
		if totalAccountInteractions > 0 {
			response["overallAvgAccountSentiment"] = weightedSum / float32(totalAccountInteractions)
			response["totalAccountInteractions"] = totalAccountInteractions
		}
	}

	// Get drivers if requested
	if includeDrivers {
		topNeg, err := t.server.queries.GetTopNegativeInteractions(t.ctx, db.GetTopNegativeInteractionsParams{
			CompanyID: t.companyID,
			Column2:   pgtype.Text{String: strconv.Itoa(params.WindowDays), Valid: true},
			Column3:   nil, // All source types
			Limit:     int32(params.DriversLimit),
			Column5:   "",  // no contact email filter
			Column6:   nil, // no severity filter
			Column7:   nil, // no affect filter
		})
		if err != nil {
			// Log but don't fail
			t.server.logger.Warn("failed to get sentiment drivers", "error", err)
		} else if len(topNeg) > 0 {
			drivers := make([]map[string]interface{}, len(topNeg))
			for i, neg := range topNeg {
				driver := map[string]interface{}{
					"date":       neg.OccurredAt.Time.Format("2006-01-02"),
					"sourceType": neg.SourceType,
					"score":      neg.InteractionScore,
				}
				if neg.Quote.Valid && neg.Quote.String != "" {
					driver["quote"] = neg.Quote.String
				}
				drivers[i] = driver
			}
			response["negativeDrivers"] = drivers
		}
	}

	// Get coverage stats
	coverageStats, err := t.server.queries.GetSentimentCoverageStats(t.ctx, db.GetSentimentCoverageStatsParams{
		CompanyID: t.companyID,
		Column2:   pgtype.Text{String: strconv.Itoa(params.WindowDays), Valid: true},
		Column3:   nil,
	})
	if err == nil {
		response["coverage"] = map[string]interface{}{
			"totalInteractions": coverageStats.TotalInteractions,
			"withSentiment":     coverageStats.WithSentiment,
			"missingSentiment":  coverageStats.MissingSentiment,
			"coveragePercent":   float64(coverageStats.WithSentiment) / float64(max(coverageStats.TotalInteractions, 1)) * 100,
		}
	}

	jsonBytes, err := json.Marshal(response)
	if err != nil {
		return fmt.Sprintf("Failed to format sentiment data: %v", err), true
	}

	return string(jsonBytes), false
}

// recentActivityInput defines input for get_recent_activity
type recentActivityInput struct {
	SourceTypes []string `json:"source_types,omitempty"`
	Limit       int      `json:"limit,omitempty"`
}

// executeGetRecentActivity retrieves recent interactions timeline
func (t *toolExecutorContext) executeGetRecentActivity(input json.RawMessage) (string, bool) {
	var params recentActivityInput
	if err := json.Unmarshal(input, &params); err != nil {
		params.Limit = 15
	}
	if params.Limit <= 0 {
		params.Limit = 15
	}
	if params.Limit > 30 {
		params.Limit = 30
	}

	activities, err := t.server.queries.GetRecentActivityByCompany(t.ctx, db.GetRecentActivityByCompanyParams{
		CompanyID: t.companyID,
		Column2:   params.SourceTypes,
		Limit:     int32(params.Limit),
	})
	if err != nil {
		return fmt.Sprintf("Failed to retrieve recent activity: %v", err), true
	}

	if len(activities) == 0 {
		return "No recent activity found for this account.", false
	}

	var output []map[string]interface{}
	for _, a := range activities {
		item := map[string]interface{}{
			"id":         uuidToString(a.ID),
			"sourceType": a.SourceType,
		}
		if a.OccurredAt.Valid {
			item["date"] = a.OccurredAt.Time.Format("2006-01-02 15:04")
		}
		if a.Title.Valid {
			item["title"] = a.Title.String
		}
		if a.Preview.Valid {
			item["preview"] = truncateString(a.Preview.String, 150)
		}
		output = append(output, item)
	}

	jsonBytes, err := json.Marshal(output)
	if err != nil {
		return fmt.Sprintf("Failed to format activity: %v", err), true
	}

	return string(jsonBytes), false
}

// openIssuesInput defines input for get_open_issues
type openIssuesInput struct {
	Limit         int  `json:"limit,omitempty"`
	IncludeClosed bool `json:"include_closed,omitempty"`
}

// executeGetOpenIssues retrieves consolidated issues from Zendesk and GitHub
func (t *toolExecutorContext) executeGetOpenIssues(input json.RawMessage) (string, bool) {
	var params openIssuesInput
	if err := json.Unmarshal(input, &params); err != nil {
		params.Limit = 20
	}
	if params.Limit <= 0 {
		params.Limit = 20
	}

	issues, err := t.server.queries.GetOpenIssuesByCompany(t.ctx, db.GetOpenIssuesByCompanyParams{
		CompanyID: t.companyID,
		Limit:     int32(params.Limit),
	})
	if err != nil {
		return fmt.Sprintf("Failed to retrieve issues: %v", err), true
	}

	if len(issues) == 0 {
		return "No open issues found for this account.", false
	}

	var output []map[string]interface{}
	for _, issue := range issues {
		item := map[string]interface{}{
			"id":           issue.ID,
			"title":        textToString(issue.Title),
			"status":       issue.Status,
			"sourceSystem": issue.SourceSystem,
		}
		if issue.Priority.Valid {
			item["priority"] = issue.Priority.String
		}
		if issue.ReporterName.Valid {
			item["reporterName"] = issue.ReporterName.String
		}
		if issue.AssigneeName.Valid {
			item["assigneeName"] = issue.AssigneeName.String
		}
		if issue.CreatedAt.Valid {
			item["createdAt"] = issue.CreatedAt.Time.Format("2006-01-02")
		}
		output = append(output, item)
	}

	jsonBytes, err := json.Marshal(output)
	if err != nil {
		return fmt.Sprintf("Failed to format issues: %v", err), true
	}

	return string(jsonBytes), false
}

// opportunitiesInput defines input for get_opportunities
type opportunitiesInput struct {
	IncludeClosed bool `json:"include_closed,omitempty"`
	Limit         int  `json:"limit,omitempty"`
}

// executeGetOpportunities retrieves opportunities with line items
func (t *toolExecutorContext) executeGetOpportunities(input json.RawMessage) (string, bool) {
	var params opportunitiesInput
	if err := json.Unmarshal(input, &params); err != nil {
		params.Limit = 10
	}
	if params.Limit <= 0 {
		params.Limit = 10
	}

	opps, err := t.server.queries.GetOpportunitiesWithLineItemsByCompany(t.ctx, db.GetOpportunitiesWithLineItemsByCompanyParams{
		CompanyID: t.companyID,
		Column2:   params.IncludeClosed,
		Limit:     int32(params.Limit),
	})
	if err != nil {
		return fmt.Sprintf("Failed to retrieve opportunities: %v", err), true
	}

	if len(opps) == 0 {
		return "No opportunities found for this account.", false
	}

	var output []map[string]interface{}
	for _, opp := range opps {
		item := map[string]interface{}{
			"id":    uuidToString(opp.ID),
			"name":  textToString(opp.Name),
			"stage": textToString(opp.StageName),
		}
		if opp.Arr.Valid {
			item["arr"] = numericToFloat64(opp.Arr)
		}
		if opp.CloseDate.Valid {
			item["closeDate"] = opp.CloseDate.Time.Format("2006-01-02")
		}
		if opp.TermStartDate.Valid {
			item["termStartDate"] = opp.TermStartDate.Time.Format("2006-01-02")
		}
		if opp.TermEndDate.Valid {
			item["termEndDate"] = opp.TermEndDate.Time.Format("2006-01-02")
		}
		if len(opp.LineItems) > 0 {
			var lineItems []interface{}
			if err := json.Unmarshal(opp.LineItems, &lineItems); err == nil {
				item["lineItems"] = lineItems
			}
		}
		output = append(output, item)
	}

	jsonBytes, err := json.Marshal(output)
	if err != nil {
		return fmt.Sprintf("Failed to format opportunities: %v", err), true
	}

	return string(jsonBytes), false
}

// conversationDetailsInput defines input for get_conversation_details
type conversationDetailsInput struct {
	SourceType string `json:"source_type"`
	RecordID   string `json:"record_id"`
}

// executeGetConversationDetails retrieves full details of a specific interaction
func (t *toolExecutorContext) executeGetConversationDetails(input json.RawMessage) (string, bool) {
	var params conversationDetailsInput
	if err := json.Unmarshal(input, &params); err != nil {
		return "Invalid input: source_type and record_id are required", true
	}

	if params.SourceType == "" || params.RecordID == "" {
		return "source_type and record_id are required", true
	}

	var recordUUID pgtype.UUID
	if err := recordUUID.Scan(params.RecordID); err != nil {
		return "Invalid record_id format", true
	}

	var result map[string]interface{}

	switch params.SourceType {
	case "gmail_email":
		email, err := t.server.queries.GetGmailEmailByID(t.ctx, recordUUID)
		if err != nil {
			return fmt.Sprintf("Email not found: %v", err), true
		}
		result = map[string]interface{}{
			"type":    "email",
			"from":    email.FromAddress,
			"subject": textToPtr(email.Subject),
			"body":    textToPtr(email.BodyText),
		}
		if email.ReceivedAt.Valid {
			result["date"] = email.ReceivedAt.Time.Format("2006-01-02 15:04")
		}

	case "zendesk_ticket":
		ticket, err := t.server.queries.GetTicketByID(t.ctx, recordUUID)
		if err != nil {
			return fmt.Sprintf("Ticket not found: %v", err), true
		}
		result = map[string]interface{}{
			"type":          "ticket",
			"ticketId":      ticket.TicketID,
			"subject":       textToPtr(ticket.Subject),
			"description":   textToPtr(ticket.Description),
			"status":        ticket.Status,
			"priority":      textToPtr(ticket.Priority),
			"requesterName": textToPtr(ticket.RequesterName),
			"assigneeName":  textToPtr(ticket.AssigneeName),
		}

	case "gong_call":
		call, err := t.server.queries.GetGongCallByID(t.ctx, recordUUID)
		if err != nil {
			return fmt.Sprintf("Call not found: %v", err), true
		}
		result = map[string]interface{}{
			"type":  "call",
			"title": textToString(call.Title),
			"brief": textToPtr(call.Brief),
		}
		if call.StartedAt.Valid {
			result["date"] = call.StartedAt.Time.Format("2006-01-02 15:04")
		}
		if call.DurationSeconds.Valid {
			result["durationSec"] = call.DurationSeconds.Int32
		}
		if call.Direction.Valid {
			result["direction"] = call.Direction.String
		}
		if len(call.Highlights) > 0 {
			result["highlights"] = call.Highlights
		}
		if call.AiSummary.Valid {
			result["aiSummary"] = call.AiSummary.String
		}
		if call.PrimaryUserName.Valid {
			result["hostName"] = call.PrimaryUserName.String
		}
		if len(call.Outline) > 0 {
			var outline interface{}
			if json.Unmarshal(call.Outline, &outline) == nil {
				result["outline"] = outline
			}
		}
		if len(call.ActionItems) > 0 {
			var actionItems interface{}
			if json.Unmarshal(call.ActionItems, &actionItems) == nil {
				result["actionItems"] = actionItems
			}
		}
		if len(call.Parties) > 0 {
			var parties interface{}
			if json.Unmarshal(call.Parties, &parties) == nil {
				result["parties"] = parties
			}
		}
		if len(call.Transcript) > 0 {
			var transcript interface{}
			if json.Unmarshal(call.Transcript, &transcript) == nil {
				result["transcript"] = transcript
			}
		}

	case "calendar_event":
		event, err := t.server.queries.GetCalendarEventByID(t.ctx, recordUUID)
		if err != nil {
			return fmt.Sprintf("Event not found: %v", err), true
		}
		result = map[string]interface{}{
			"type":        "meeting",
			"title":       textToPtr(event.Title),
			"description": textToPtr(event.Description),
			"location":    textToPtr(event.Location),
		}
		if event.StartTime.Valid {
			result["startTime"] = event.StartTime.Time.Format("2006-01-02 15:04")
		}
		if event.EndTime.Valid {
			result["endTime"] = event.EndTime.Time.Format("2006-01-02 15:04")
		}

	case "activity_log":
		logEntry, err := t.server.queries.GetActivityLogByID(t.ctx, recordUUID)
		if err != nil {
			return fmt.Sprintf("Activity log not found: %v", err), true
		}
		result = map[string]interface{}{
			"type":             "activity_log",
			"subject":          textToPtr(logEntry.Subject),
			"content":          textToPtr(logEntry.Content),
			"activityTypeName": textToPtr(logEntry.ActivityTypeName),
		}
		if logEntry.ActivityDate.Valid {
			result["activityDate"] = logEntry.ActivityDate.Time.Format("2006-01-02 15:04")
		}
		if logEntry.CreatedByEmail.Valid {
			result["createdBy"] = logEntry.CreatedByEmail.String
		}

	default:
		return fmt.Sprintf("Unsupported source_type: %s", params.SourceType), true
	}

	jsonBytes, err := json.Marshal(result)
	if err != nil {
		return fmt.Sprintf("Failed to format result: %v", err), true
	}

	return string(jsonBytes), false
}

// truncateString truncates a string to the specified length with ellipsis
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

// AISourceResponse represents a source record
type AISourceResponse struct {
	ID          string                 `json:"id"`
	Type        string                 `json:"type"`
	Title       string                 `json:"title"`
	Description *string                `json:"description,omitempty"`
	Timestamp   string                 `json:"timestamp"`
	ContactName *string                `json:"contactName,omitempty"`
	UserName    *string                `json:"userName,omitempty"`
	Metadata    map[string]interface{} `json:"metadata"`
}

// handleGetAISource handles GET /api/ai/source/{sourceType}/{sourceRecordId}
// Fetches the full source record for display in the UI
//
//	@Summary		Get AI source record
//	@Description	Fetches the full source record (email, call, ticket, etc.) for an AI search result
//	@Tags			ai
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			sourceType		path		string	true	"Source type (e.g., gong_call, email, zendesk_ticket)"
//	@Param			sourceRecordId	path		string	true	"Source record UUID"
//	@Success		200				{object}	AISourceResponse
//	@Failure		400				{object}	docs.ErrorResponse
//	@Failure		401				{object}	docs.ErrorResponse
//	@Failure		404				{object}	docs.ErrorResponse
//	@Router			/ai/source/{sourceType}/{sourceRecordId} [get]
func (s *Server) handleGetAISource(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sourceType := r.PathValue("sourceType")
	sourceRecordID := r.PathValue("sourceRecordId")

	if sourceType == "" || sourceRecordID == "" {
		s.errorResponse(w, http.StatusBadRequest, "sourceType and sourceRecordId are required")
		return
	}

	// Parse UUID
	var recordUUID pgtype.UUID
	if err := recordUUID.Scan(sourceRecordID); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid sourceRecordId format")
		return
	}

	var response AISourceResponse

	switch sourceType {
	case "gong_call":
		call, err := s.queries.GetGongCallByID(ctx, recordUUID)
		if err != nil {
			s.logger.Error("failed to fetch gong call", "error", err, "id", sourceRecordID)
			s.errorResponse(w, http.StatusNotFound, "Source not found")
			return
		}

		response = AISourceResponse{
			ID:    uuidToString(call.ID),
			Type:  "call",
			Title: textToString(call.Title),
			Metadata: map[string]interface{}{
				"gongCallId":  call.GongCallID,
				"durationSec": int32ToPtr(call.DurationSeconds),
				"direction":   textToPtr(call.Direction),
				"scope":       textToPtr(call.Scope),
				"url":         textToPtr(call.Url),
			},
		}
		if call.Brief.Valid {
			response.Description = &call.Brief.String
		}
		if call.StartedAt.Valid {
			response.Timestamp = call.StartedAt.Time.Format(time.RFC3339)
		}
		if call.PrimaryUserName.Valid {
			response.UserName = &call.PrimaryUserName.String
		}
		// Add highlights if available
		if len(call.Highlights) > 0 {
			response.Metadata["highlights"] = call.Highlights
		}
		// Parse outline if available
		if len(call.Outline) > 0 {
			var outline interface{}
			if err := json.Unmarshal(call.Outline, &outline); err == nil {
				response.Metadata["outline"] = outline
			}
		}
		// Parse action items if available
		if len(call.ActionItems) > 0 {
			var actionItems interface{}
			if err := json.Unmarshal(call.ActionItems, &actionItems); err == nil {
				response.Metadata["actionItems"] = actionItems
			}
		}
		// Parse parties if available
		if len(call.Parties) > 0 {
			var parties interface{}
			if err := json.Unmarshal(call.Parties, &parties); err == nil {
				response.Metadata["parties"] = parties
			}
		}
		// Parse transcript if available
		if len(call.Transcript) > 0 {
			var transcript interface{}
			if err := json.Unmarshal(call.Transcript, &transcript); err == nil {
				response.Metadata["transcript"] = transcript
			}
		}

	case "gmail_email":
		email, err := s.queries.GetGmailEmailByID(ctx, recordUUID)
		if err != nil {
			s.logger.Error("failed to fetch email", "error", err, "id", sourceRecordID)
			s.errorResponse(w, http.StatusNotFound, "Source not found")
			return
		}

		title := "(No subject)"
		if email.Subject.Valid && email.Subject.String != "" {
			title = email.Subject.String
		}

		response = AISourceResponse{
			ID:          uuidToString(email.ID),
			Type:        "email",
			Title:       title,
			ContactName: &email.FromAddress,
			Metadata: map[string]interface{}{
				"from":     email.FromAddress,
				"to":       email.ToAddresses,
				"cc":       email.CcAddresses,
				"bodyText": textToPtr(email.BodyText),
				"bodyHtml": textToPtr(email.BodyHtml),
			},
		}
		if email.Snippet.Valid {
			response.Description = &email.Snippet.String
		}
		if email.ReceivedAt.Valid {
			response.Timestamp = email.ReceivedAt.Time.Format(time.RFC3339)
		}

		// Fetch participants
		participants, err := s.queries.ListParticipantsByEmail(ctx, email.ID)
		if err == nil && len(participants) > 0 {
			var participantsData []map[string]interface{}
			for _, p := range participants {
				participant := map[string]interface{}{
					"email":           p.Email,
					"name":            textToPtr(p.Name),
					"participantType": p.ParticipantType,
				}
				if p.EndUserID.Valid {
					participant["endUserId"] = uuidToString(p.EndUserID)
				}
				participantsData = append(participantsData, participant)
			}
			response.Metadata["participants"] = participantsData
		}

	case "calendar_event":
		event, err := s.queries.GetCalendarEventByID(ctx, recordUUID)
		if err != nil {
			s.logger.Error("failed to fetch calendar event", "error", err, "id", sourceRecordID)
			s.errorResponse(w, http.StatusNotFound, "Source not found")
			return
		}

		title := "(Untitled event)"
		if event.Title.Valid && event.Title.String != "" {
			title = event.Title.String
		}

		response = AISourceResponse{
			ID:    uuidToString(event.ID),
			Type:  "meeting",
			Title: title,
			Metadata: map[string]interface{}{
				"location":    textToPtr(event.Location),
				"htmlLink":    textToPtr(event.HtmlLink),
				"hangoutLink": textToPtr(event.HangoutLink),
			},
		}
		if event.Description.Valid {
			response.Description = &event.Description.String
		}
		if event.StartTime.Valid {
			response.Timestamp = event.StartTime.Time.Format(time.RFC3339)
			response.Metadata["startTime"] = event.StartTime.Time.Format(time.RFC3339)
		}
		if event.EndTime.Valid {
			response.Metadata["endTime"] = event.EndTime.Time.Format(time.RFC3339)
		}
		if event.OrganizerEmail.Valid {
			response.UserName = &event.OrganizerEmail.String
			response.Metadata["organizerEmail"] = event.OrganizerEmail.String
		}
		if event.OrganizerDisplayName.Valid {
			response.Metadata["organizerDisplayName"] = event.OrganizerDisplayName.String
		}

		// Parse attendees if available
		if len(event.Attendees) > 0 {
			var attendees interface{}
			if err := json.Unmarshal(event.Attendees, &attendees); err == nil {
				response.Metadata["attendees"] = attendees
			}
		}

	case "zendesk_comment":
		// For zendesk comments, we need to fetch the ticket
		// The source_record_id points to the comment, so we need to find the ticket
		comment, err := s.queries.GetCommentByID(ctx, recordUUID)
		if err != nil {
			s.logger.Error("failed to fetch zendesk comment", "error", err, "id", sourceRecordID)
			s.errorResponse(w, http.StatusNotFound, "Source not found")
			return
		}

		// Fetch the ticket
		ticket, err := s.queries.GetTicketByID(ctx, comment.TicketID)
		if err != nil {
			s.logger.Error("failed to fetch zendesk ticket", "error", err, "ticketId", uuidToString(comment.TicketID))
			s.errorResponse(w, http.StatusNotFound, "Ticket not found")
			return
		}

		response = AISourceResponse{
			ID:    uuidToString(ticket.ID),
			Type:  "ticket",
			Title: textToString(ticket.Subject),
			Metadata: map[string]interface{}{
				"ticketId":       ticket.TicketID,
				"status":         ticket.Status,
				"priority":       textToPtr(ticket.Priority),
				"url":            textToPtr(ticket.Url),
				"requesterEmail": textToPtr(ticket.RequesterEmail),
				"requesterName":  textToPtr(ticket.RequesterName),
				"assigneeName":   textToPtr(ticket.AssigneeName),
				"tags":           ticket.Tags,
			},
		}
		if ticket.Description.Valid {
			response.Description = &ticket.Description.String
		}
		if ticket.ZendeskCreatedAt.Valid {
			response.Timestamp = ticket.ZendeskCreatedAt.Time.Format(time.RFC3339)
		}

	case "activity_log":
		log, err := s.queries.GetActivityLogByID(ctx, recordUUID)
		if err != nil {
			s.logger.Error("failed to fetch activity log", "error", err, "id", sourceRecordID)
			s.errorResponse(w, http.StatusNotFound, "Source not found")
			return
		}

		title := "(Untitled)"
		if log.Subject.Valid && log.Subject.String != "" {
			title = log.Subject.String
		}

		response = AISourceResponse{
			ID:    uuidToString(log.ID),
			Type:  "note",
			Title: title,
			Metadata: map[string]interface{}{
				"activityTypeName":  textToPtr(log.ActivityTypeName),
				"activityTypeIcon":  textToPtr(log.ActivityTypeIcon),
				"activityTypeColor": textToPtr(log.ActivityTypeColor),
			},
		}
		if log.Content.Valid {
			response.Description = &log.Content.String
		}
		if log.ActivityDate.Valid {
			response.Timestamp = log.ActivityDate.Time.Format(time.RFC3339)
		}
		if log.CreatedByEmail.Valid {
			response.UserName = &log.CreatedByEmail.String
		}

	default:
		s.errorResponse(w, http.StatusBadRequest, "Unsupported source type: "+sourceType)
		return
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// int32ToPtr converts a pgtype.Int4 to *int32
func int32ToPtr(i pgtype.Int4) *int32 {
	if i.Valid {
		return &i.Int32
	}
	return nil
}

// handleAIChatStream handles POST /api/ai/chat/stream
// Uses SSE to stream progress events during the agentic loop
//
//	@Summary		AI chat (streaming)
//	@Description	AI-powered chat with streaming response via Server-Sent Events (SSE). Sends progress events during the agentic loop.
//	@Tags			ai
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		text/event-stream
//	@Param			request	body	AIChatRequest	true	"Chat request"
//	@Success		200		"SSE stream with progress events and final response"
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		503		{object}	docs.ErrorResponseWithCode	"AI service unavailable"
//	@Router			/ai/chat/stream [post]
func (s *Server) handleAIChatStream(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse request body (same validation as handleAIChat)
	var req AIChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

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

	// Validate and normalize scope (default to accounts for legacy behavior)
	scope := "accounts"
	if req.Scope != nil && *req.Scope != "" {
		switch *req.Scope {
		case "docs", "accounts", "all":
			scope = *req.Scope
		default:
			s.errorResponse(w, http.StatusBadRequest, "Invalid scope. Must be 'docs', 'accounts', or 'all'")
			return
		}
	}

	// Handle docs-scoped chat streaming (no company ID required)
	if scope == "docs" {
		s.handleDocsScopedChatStream(w, r, message, req.History)
		return
	}

	// Parse company ID (same as handleAIChat)
	var companyID pgtype.UUID
	var companyName string = "Unknown Account"

	if req.CompanyContext != nil && req.CompanyContext.ID != "" {
		if err := companyID.Scan(req.CompanyContext.ID); err != nil {
			s.logger.Warn("invalid company ID in context", "error", err, "id", req.CompanyContext.ID)
		}
		if req.CompanyContext.Name != nil && *req.CompanyContext.Name != "" {
			companyName = *req.CompanyContext.Name
		}
	} else if req.CompanyID != nil && *req.CompanyID != "" {
		if err := companyID.Scan(*req.CompanyID); err != nil {
			s.errorResponse(w, http.StatusBadRequest, "Invalid company_id format")
			return
		}
		company, err := s.queries.GetCompanyByID(ctx, companyID)
		if err == nil && company.Name.Valid {
			companyName = company.Name.String
		}
	}

	if !companyID.Valid {
		s.errorResponse(w, http.StatusBadRequest, "Company ID is required for AI chat")
		return
	}

	// Route to kagent chat backend if configured
	if s.chatKagentClient != nil {
		s.handleAIChatStreamKagent(w, r, req, companyID, companyName)
		return
	}

	// Get Gemini client (only needed for built-in path)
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

	// Setup SSE writer
	sse, err := NewSSEWriter(w)
	if err != nil {
		s.logger.Error("SSE not supported", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Streaming not supported")
		return
	}

	// Build system prompt
	systemPrompt := fmt.Sprintf(chatSystemPromptWithTools, companyName, uuidToString(companyID))

	// Add investigation mode prompt if reproduction MCP is available
	if s.reproductionMCP != nil {
		systemPrompt += chatInvestigationPromptAddendum
	}

	// Append surface context if the user clicked "Ask AI" on a specific resource
	if req.SurfaceContext != nil {
		systemPrompt += fmt.Sprintf(`

## Active Resource Context
The user is viewing a specific resource:
- Source Type: %s
- Record ID: %s
- Title: %s

Before answering, use get_conversation_details with source_type="%s" and record_id="%s" to fetch full details.`,
			req.SurfaceContext.SourceType, req.SurfaceContext.RecordID, req.SurfaceContext.Title,
			req.SurfaceContext.SourceType, req.SurfaceContext.RecordID)
	}

	// Create tool executor context
	toolCtx := &toolExecutorContext{
		server:    s,
		ctx:       ctx,
		companyID: companyID,
		sources:   make([]AIChatSource, 0),
		sse:       sse,
	}

	// Build initial contents from conversation history + current message
	contents := buildContentsFromHistory(req.History, message)

	// Get tools (CSM tools + reproduction tools if available)
	claudeTools := ai.CSMTools()
	if s.reproductionMCP != nil {
		claudeTools = append(claudeTools, ai.ReproductionTools()...)
	}
	tools := ai.ConvertClaudeToolsToGemini(claudeTools)

	chatTimeout := 120 * time.Second
	if s.reproductionMCP != nil {
		chatTimeout = 12 * time.Minute
	}
	chatCtx, chatCancel := context.WithTimeout(ctx, chatTimeout)
	defer chatCancel()

	loopResult, err := runAccountChatToolLoop(chatCtx, geminiClient, toolCtx, accountChatLoopConfig{
		systemPrompt:  systemPrompt,
		contents:      contents,
		tools:         tools,
		maxIterations: maxToolIterations,
		maxTokens:     4096,
		message:       message,
		sse:           sse,
	})
	if err != nil {
		s.logger.Error("Gemini chat failed", "error", err, "message", message)
		sse.SendError("Failed to generate response")
		return
	}
	if loopResult.finalResponse == "" {
		s.logger.Error("Gemini chat returned empty final response",
			"message", message,
			"finish_reason", loopResult.lastFinishReason,
			"thought_tokens", loopResult.lastThoughtTokens,
			"prompt_tokens", loopResult.totalPromptTokens,
			"completion_tokens", loopResult.totalCompletionTokens)
		sse.SendError("Failed to generate response")
		return
	}

	// Send the final response
	if err := sse.SendEvent(SSEEvent{
		Type:    "response",
		Content: loopResult.finalResponse,
	}); err != nil {
		s.logger.Error("failed to send response event", "error", err)
		return
	}

	// Send sources if any
	if len(toolCtx.sources) > 0 {
		sourcesJSON, _ := json.Marshal(toolCtx.sources)
		if err := sse.SendEvent(SSEEvent{
			Type:    "sources",
			Content: string(sourcesJSON),
		}); err != nil {
			s.logger.Error("failed to send sources event", "error", err)
		}
	}

	s.logger.Info("AI chat stream completed",
		"message_length", len(message),
		"sources_collected", len(toolCtx.sources),
		"prompt_tokens", loopResult.totalPromptTokens,
		"total_tokens", loopResult.totalPromptTokens+loopResult.totalCompletionTokens,
		"exhausted_tool_iterations", loopResult.exhaustedToolIterations)
}

// summarizeToolResult creates a human-readable summary of tool results
func summarizeToolResult(toolName string, response map[string]interface{}) string {
	result, ok := response["result"].(string)
	if !ok || result == "" {
		return ""
	}

	// Try to parse as JSON array to count items
	var items []interface{}
	if err := json.Unmarshal([]byte(result), &items); err == nil {
		count := len(items)
		switch toolName {
		case "get_recent_activity":
			return fmt.Sprintf("Found %d recent activities", count)
		case "search_interactions":
			return fmt.Sprintf("Found %d matching interactions", count)
		case "get_contacts":
			return fmt.Sprintf("Found %d contacts", count)
		case "get_open_issues":
			return fmt.Sprintf("Found %d open issues", count)
		case "get_opportunities":
			return fmt.Sprintf("Found %d opportunities", count)
		case "get_tasks":
			return fmt.Sprintf("Found %d tasks", count)
		case "list_account_goals":
			return fmt.Sprintf("Found %d goals", count)
		default:
			return fmt.Sprintf("Found %d items", count)
		}
	}

	// For non-array results
	switch toolName {
	case "get_account_info":
		return "Retrieved account information"
	case "create_account_goal":
		return "Created account goal"
	case "attribute_goal_activity":
		return "Attributed activity to goals"
	case "get_sentiment_trends":
		return "Retrieved sentiment trends"
	case "get_conversation_details":
		return "Retrieved conversation details"
	default:
		return "Completed"
	}
}

// getArchitectureDocContent retrieves the architecture doc content for a company
// Returns empty string if no document exists
func (s *Server) getArchitectureDocContent(ctx context.Context, companyID pgtype.UUID) string {
	doc, err := s.queries.GetArchitectureDoc(ctx, companyID)
	if err != nil {
		return ""
	}
	return doc.Content
}

// executeGetArchitectureDoc retrieves the architecture documentation for the account
func (t *toolExecutorContext) executeGetArchitectureDoc() (string, bool) {
	doc, err := t.server.queries.GetArchitectureDoc(t.ctx, t.companyID)
	if err != nil {
		return "No architecture documentation available for this account.", false
	}

	if doc.Content == "" {
		return "Architecture document exists but has no content.", false
	}

	// Include the last updated timestamp if available
	result := map[string]interface{}{
		"content": doc.Content,
	}
	if doc.UpdatedAt.Valid {
		result["last_updated"] = doc.UpdatedAt.Time.Format("2006-01-02")
	}

	jsonBytes, err := json.Marshal(result)
	if err != nil {
		return doc.Content, false
	}
	return string(jsonBytes), false
}

// reproduceIssueResponse is the parsed result from the reproduce_issue MCP tool.
type reproduceIssueResponse struct {
	JobID          string   `json:"job_id"`
	Status         string   `json:"status"`
	EstimatedSteps []string `json:"estimated_steps"`
}

// getResultsResponse is the parsed result from the get_results MCP tool.
type getResultsResponse struct {
	Status               string          `json:"status"`
	CurrentStep          string          `json:"current_step,omitempty"`
	Logs                 json.RawMessage `json:"logs,omitempty"`
	Artifacts            json.RawMessage `json:"artifacts,omitempty"`
	DurationSeconds      int             `json:"duration_seconds,omitempty"`
	Conclusion           string          `json:"conclusion,omitempty"`
	BundleURL            string          `json:"bundle_url,omitempty"`
	EnvironmentStatus    string          `json:"environment_status"`
	EnvironmentExpiresAt string          `json:"environment_expires_at,omitempty"`
}

// pollStepLog is used to parse individual log entries from get_results.
type pollStepLog struct {
	StepNumber int    `json:"StepNumber"`
	Command    string `json:"Command"`
	Output     string `json:"Output"`
	Status     string `json:"Status"`
}

// investigationStatusSSE is the SSE event sent during reproduction polling.
type investigationStatusSSE struct {
	Type           string               `json:"type"` // "investigation_status"
	Status         string               `json:"status"`
	CurrentStep    string               `json:"currentStep,omitempty"`
	ElapsedSeconds int                  `json:"elapsedSeconds,omitempty"`
	StepsCompleted int                  `json:"stepsCompleted,omitempty"`
	TotalSteps     int                  `json:"totalSteps,omitempty"`
	CompletedSteps []completedStepEntry `json:"completedSteps,omitempty"`
}

// completedStepEntry is a summary of a completed step for the frontend.
type completedStepEntry struct {
	Step    int    `json:"step"`
	Command string `json:"command"`
	Status  string `json:"status"` // "success" or "error"
}

// investigationResultSSE is the SSE event sent when reproduction completes.
type investigationResultSSE struct {
	Type                 string          `json:"type"` // "investigation_result"
	Conclusion           string          `json:"conclusion"`
	Summary              string          `json:"summary,omitempty"`
	Logs                 json.RawMessage `json:"logs,omitempty"`
	BundleURL            string          `json:"bundleUrl,omitempty"`
	EnvironmentExpiresAt string          `json:"environmentExpiresAt,omitempty"`
}

// executeReproductionTool forwards a tool call to the remote reproduction MCP server.
// For reproduce_issue, it polls get_results and streams SSE progress events.
func (t *toolExecutorContext) executeReproductionTool(name string, args map[string]any) (string, bool) {
	if t.server.reproductionMCP == nil {
		return "Reproduction tools are not available.", true
	}

	// For tools other than reproduce_issue, delegate directly.
	if name != "reproduce_issue" {
		return t.server.reproductionMCP.CallTool(t.ctx, name, args)
	}

	return t.executeReproduceWithPolling(args)
}

// executeReproduceWithPolling calls reproduce_issue, then polls get_results
// until the job reaches a terminal state, streaming SSE progress events.
func (t *toolExecutorContext) executeReproduceWithPolling(args map[string]any) (string, bool) {
	// Step 1: Call reproduce_issue
	resultJSON, isErr := t.server.reproductionMCP.CallTool(t.ctx, "reproduce_issue", args)
	if isErr {
		return resultJSON, true
	}

	var reproResult reproduceIssueResponse
	if err := json.Unmarshal([]byte(resultJSON), &reproResult); err != nil {
		t.server.logger.Error("failed to parse reproduce_issue response", "error", err, "raw", resultJSON)
		return resultJSON, false // Return raw result to Gemini if we can't parse
	}

	if reproResult.JobID == "" {
		return resultJSON, false // No job ID means the tool responded directly
	}

	totalSteps := len(reproResult.EstimatedSteps)

	// Step 2: Send initial pending status via SSE with the first estimated step
	initialStep := "Preparing environment"
	if totalSteps > 0 {
		initialStep = reproResult.EstimatedSteps[0]
	}
	t.sendInvestigationStatus("pending", initialStep, 0, 0, totalSteps, nil)

	// Step 3: Poll get_results every 5 seconds
	// Match the poll timeout to the server's timeout (default 10 min) + buffer
	const pollInterval = 5 * time.Second
	serverTimeout := 10 // default
	if tm, ok := args["timeout_minutes"]; ok {
		if tmInt, ok := tm.(float64); ok && int(tmInt) > serverTimeout {
			serverTimeout = int(tmInt)
		}
	}
	maxPollTime := time.Duration(serverTimeout)*time.Minute + 1*time.Minute // +1 min buffer

	startTime := time.Now()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	var lastResult string

	for {
		select {
		case <-t.ctx.Done():
			t.sendInvestigationStatus("failed", "Request canceled", int(time.Since(startTime).Seconds()), 0, totalSteps, nil)
			t.sendInvestigationResult("error", "Investigation was canceled", nil, "", "")
			return `{"status":"canceled","error":"Request canceled"}`, true
		case <-ticker.C:
			elapsed := time.Since(startTime)
			if elapsed > maxPollTime {
				t.server.logger.Warn("reproduction polling timed out", "job_id", reproResult.JobID)
				t.sendInvestigationStatus("failed", "Timed out", int(elapsed.Seconds()), 0, totalSteps, nil)
				t.sendInvestigationResult("error", fmt.Sprintf("Reproduction job did not complete within %d minutes", serverTimeout+1), nil, "", "")
				return fmt.Sprintf(`{"status":"timeout","error":"Reproduction job did not complete within %d minutes"}`, serverTimeout+1), true
			}

			pollResult, pollErr := t.server.reproductionMCP.CallTool(t.ctx, "get_results", map[string]any{
				"job_id": reproResult.JobID,
			})

			if pollErr {
				// Transient error — log and keep polling
				t.server.logger.Warn("get_results poll error, retrying", "job_id", reproResult.JobID, "error", pollResult)
				continue
			}

			lastResult = pollResult

			var gr getResultsResponse
			if err := json.Unmarshal([]byte(pollResult), &gr); err != nil {
				t.server.logger.Error("failed to parse get_results response", "error", err, "raw", pollResult)
				continue
			}

			elapsedSecs := int(elapsed.Seconds())

			// Parse completed steps from logs
			var parsedLogs []pollStepLog
			var completedSteps []completedStepEntry
			stepsCompleted := 0
			if gr.Logs != nil {
				if err := json.Unmarshal(gr.Logs, &parsedLogs); err == nil {
					stepsCompleted = len(parsedLogs)
					for _, l := range parsedLogs {
						completedSteps = append(completedSteps, completedStepEntry{
							Step:    l.StepNumber,
							Command: l.Command,
							Status:  l.Status,
						})
					}
				}
			}

			// Build a descriptive currentStep message
			currentStep := gr.CurrentStep
			if currentStep != "" && totalSteps > 0 {
				currentStep = fmt.Sprintf("Step %d of %d: %s", stepsCompleted+1, totalSteps, gr.CurrentStep)
			} else if currentStep == "" && stepsCompleted < totalSteps && stepsCompleted < len(reproResult.EstimatedSteps) {
				// Use estimated step name if server hasn't set current_step yet
				currentStep = fmt.Sprintf("Step %d of %d: %s", stepsCompleted+1, totalSteps, reproResult.EstimatedSteps[stepsCompleted])
			}

			switch gr.Status {
			case "completed", "failed":
				// Send final status
				finalStep := "Complete"
				if gr.Status == "failed" {
					finalStep = "Failed"
				}
				t.sendInvestigationStatus(gr.Status, finalStep, elapsedSecs, stepsCompleted, totalSteps, completedSteps)

				// Build and send result event
				summary := gr.Conclusion
				if gr.Conclusion == "reproduced" {
					summary = "Issue was successfully reproduced"
				} else if gr.Conclusion == "not_reproduced" {
					summary = "Issue could not be reproduced"
				} else if gr.Conclusion == "error" {
					summary = "Reproduction encountered an error"
				}

				t.sendInvestigationResult(gr.Conclusion, summary, gr.Logs, gr.BundleURL, gr.EnvironmentExpiresAt)

				return lastResult, false

			default:
				// pending or running — send progress with step details
				t.sendInvestigationStatus(gr.Status, currentStep, elapsedSecs, stepsCompleted, totalSteps, completedSteps)
			}
		}
	}
}

// sendInvestigationStatus sends an investigation_status SSE event if streaming.
func (t *toolExecutorContext) sendInvestigationStatus(status, currentStep string, elapsedSecs, stepsCompleted, totalSteps int, completedSteps []completedStepEntry) {
	if t.sse == nil {
		return
	}
	event := investigationStatusSSE{
		Type:           "investigation_status",
		Status:         status,
		CurrentStep:    currentStep,
		ElapsedSeconds: elapsedSecs,
		StepsCompleted: stepsCompleted,
		TotalSteps:     totalSteps,
		CompletedSteps: completedSteps,
	}
	if err := t.sse.SendRawJSON(event); err != nil {
		t.server.logger.Error("failed to send investigation_status event", "error", err)
	}
}

// sendInvestigationResult sends an investigation_result SSE event if streaming.
func (t *toolExecutorContext) sendInvestigationResult(conclusion, summary string, logs json.RawMessage, bundleURL, envExpiresAt string) {
	if t.sse == nil {
		return
	}
	event := investigationResultSSE{
		Type:                 "investigation_result",
		Conclusion:           conclusion,
		Summary:              summary,
		Logs:                 logs,
		BundleURL:            bundleURL,
		EnvironmentExpiresAt: envExpiresAt,
	}
	if err := t.sse.SendRawJSON(event); err != nil {
		t.server.logger.Error("failed to send investigation_result event", "error", err)
	}
}
