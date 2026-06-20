// Package mcp provides the MCP (Model Context Protocol) server implementation
// for exposing portfolio analysis tools to the kagent insights agent.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sort"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/solo-io/customer360/internal/ai"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/mcp/tools"
)

const (
	// ServerName is the MCP server implementation name
	ServerName = "portfolio-analyzer"
	// ServerVersion is the MCP server version
	ServerVersion = "1.0.0"
)

// Server represents the MCP server for portfolio analysis tools
type Server struct {
	mcpServer       *mcp.Server
	pool            *pgxpool.Pool
	queries         db.Querier
	embeddingClient EmbeddingService
	tokenVerifier   TokenVerifier
	logger          *slog.Logger
	// Tool handlers
	searchHandler  *tools.SearchInteractionsHandler
	authorResolver *AuthorIdentityResolver
	// Session context
	userID     string
	userName   string
	accountIDs []string
}

// EmbeddingService defines the interface for embedding operations
// This allows for easy testing and swapping implementations
type EmbeddingService interface {
	Embed(ctx context.Context, text string) (*ai.EmbeddingResult, error)
}

// ServerOption is a functional option for configuring the Server
type ServerOption func(*Server)

// WithEmbeddingClient sets the embedding client for semantic search
func WithEmbeddingClient(client EmbeddingService) ServerOption {
	return func(s *Server) {
		s.embeddingClient = client
	}
}

// WithLogger sets the logger for the server
func WithLogger(logger *slog.Logger) ServerOption {
	return func(s *Server) {
		s.logger = logger
	}
}

// WithTokenVerifier sets the bearer-token verifier used for authorship attribution.
func WithTokenVerifier(verifier TokenVerifier) ServerOption {
	return func(s *Server) {
		s.tokenVerifier = verifier
	}
}

// NewServer creates a new MCP server for portfolio analysis
func NewServer(pool *pgxpool.Pool, opts ...ServerOption) (*Server, error) {
	if pool == nil {
		return nil, fmt.Errorf("database pool is required")
	}

	s := &Server{
		pool:    pool,
		queries: db.New(pool),
		logger:  slog.Default(),
	}

	// Apply options
	for _, opt := range opts {
		opt(s)
	}

	// Create MCP server with implementation info
	mcpServer := mcp.NewServer(
		&mcp.Implementation{
			Name:    ServerName,
			Version: ServerVersion,
		},
		&mcp.ServerOptions{
			Logger: s.logger,
		},
	)

	s.mcpServer = mcpServer
	s.authorResolver = NewAuthorIdentityResolver(s.queries, s.tokenVerifier, s.logger)

	// Register tools (to be implemented in Phase 3)
	// Tools will be registered via RegisterTools method

	return s, nil
}

// RegisterTools registers all portfolio analysis tools with the MCP server
// This is called after server creation to add tool handlers
func (s *Server) RegisterTools() error {
	// Register get_portfolio_stats
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_portfolio_stats",
		Description: "Get statistics about the user's portfolio including total account count, total ARR, and health distribution (at_risk, needs_attention, healthy counts with ARR for each). Use this to answer questions about portfolio overview, health summary, or account counts.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"scope_account_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional list of account UUIDs to scope results to. Pass through from filter_account_ids in the user context."},
			},
		},
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:   true,
			IdempotentHint: true,
		},
	}, s.handleGetPortfolioStats)

	// Register filter_accounts
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "filter_accounts",
		Description: "Filter accounts by various criteria including health status (at_risk, needs_attention, healthy), ARR in dollars, renewal dates, activity recency, CSM ownership, territory/region, products (asset family), and opportunity details. Use for queries like 'show Sarah's accounts', 'my accounts', 'EMEA accounts', 'at-risk accounts over $100K ARR', 'accounts renewing in 30 days', 'unassigned accounts', 'silent accounts with no activity in 3 weeks', 'accounts using Gloo Gateway', 'accounts with Gloo Mesh', or 'accounts with opportunities in negotiation'.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"health_status":           map[string]any{"type": "string", "description": "Health status filter: at_risk, needs_attention, or healthy"},
				"arr_min":                 map[string]any{"type": "number", "description": "Minimum ARR in dollars"},
				"arr_max":                 map[string]any{"type": "number", "description": "Maximum ARR in dollars"},
				"renewal_days":            map[string]any{"type": "integer", "description": "Accounts renewing within this many days"},
				"renewal_start":           map[string]any{"type": "string", "description": "Renewal date range start (YYYY-MM-DD)"},
				"renewal_end":             map[string]any{"type": "string", "description": "Renewal date range end (YYYY-MM-DD)"},
				"inactive_days":           map[string]any{"type": "integer", "description": "Accounts with no activity for this many days"},
				"csm_owner":               map[string]any{"type": "string", "description": "CSM owner name to filter by"},
				"is_my_accounts":          map[string]any{"type": "boolean", "description": "Filter to current user's accounts only"},
				"region":                  map[string]any{"type": "string", "description": "Territory region filter"},
				"territory":               map[string]any{"type": "string", "description": "Territory filter"},
				"unassigned_only":         map[string]any{"type": "boolean", "description": "Filter to unassigned accounts only"},
				"products":                map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Filter by product family from assets (e.g., 'Gloo Mesh', 'Gloo Gateway', 'Gloo Network'). Matches asset family_name with partial, case-insensitive matching."},
				"opportunity_stages":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Filter by opportunity stage names (e.g., 'Closed Won', 'Negotiation', 'Proposal', 'Qualification'). Accounts must have at least one opportunity matching the specified stage(s)."},
				"opportunity_close_start": map[string]any{"type": "string", "description": "Opportunity close date range start (YYYY-MM-DD). Finds accounts with opportunities closing on or after this date."},
				"opportunity_close_end":   map[string]any{"type": "string", "description": "Opportunity close date range end (YYYY-MM-DD). Finds accounts with opportunities closing on or before this date."},
				"opportunity_arr_min":     map[string]any{"type": "number", "description": "Minimum opportunity ARR in dollars. Finds accounts with at least one opportunity with ARR >= this value."},
				"opportunity_arr_max":     map[string]any{"type": "number", "description": "Maximum opportunity ARR in dollars. Finds accounts with at least one opportunity with ARR <= this value."},
				"opportunity_term_start":  map[string]any{"type": "string", "description": "Opportunity term date range start (YYYY-MM-DD). Finds accounts with opportunities whose term overlaps on or after this date."},
				"opportunity_term_end":    map[string]any{"type": "string", "description": "Opportunity term date range end (YYYY-MM-DD). Finds accounts with opportunities whose term overlaps on or before this date."},
				"opportunity_name":        map[string]any{"type": "string", "description": "Search opportunity names with partial, case-insensitive matching (e.g., 'renewal', 'expansion')."},
				"limit":                   map[string]any{"type": "integer", "description": "Maximum number of accounts to return"},
				"display_results":         map[string]any{"type": "boolean", "description": "Whether to display results to user"},
				"scope_account_ids":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional list of account UUIDs to scope results to. Pass through from filter_account_ids in the user context."},
			},
		},
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:   true,
			IdempotentHint: true,
		},
	}, s.handleFilterAccounts)

	// Register search_portfolio_interactions
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "search_portfolio_interactions",
		Description: "Search for accounts that mentioned specific topics across all interactions (emails, calls, tickets, meetings, activity logs). Uses semantic search (vector similarity) to find conceptually related content, not just keyword matches. Use this for questions like 'which accounts mentioned X?', 'find accounts discussing Y', or 'who talked about Z?'. Each result's best match exposes matchSourceRecordId (for non-gmail source types) and matchConversationKey (for gmail_email) — pass these to attribute_goal_activity as source_record_id / conversation_key, NOT matchInteractionId, which is an internal interaction wrapper id and will not resolve to a real source record. Each result also includes additionalMatches: up to 2 alternative matches from DIFFERENT source_types on the same account so you can attribute non-dominant evidence (e.g. an email or zendesk_comment alongside the top gong_call). Each additionalMatches[] item carries its own sourceRecordId / conversationKey suitable for attribute_goal_activity.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query":             map[string]any{"type": "string", "description": "The search query - topic or phrase to search for"},
				"days_ago":          map[string]any{"type": "integer", "description": "Search interactions from the last N days"},
				"start_date":        map[string]any{"type": "string", "description": "Search start date (YYYY-MM-DD)"},
				"end_date":          map[string]any{"type": "string", "description": "Search end date (YYYY-MM-DD)"},
				"interaction_types": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Filter by source_type values: gmail_email, gong_call, zendesk_comment, calendar_event, activity_log"},
				"limit":             map[string]any{"type": "integer", "description": "Maximum number of results"},
				"display_results":   map[string]any{"type": "boolean", "description": "Whether to display results to user"},
				"scope_account_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional list of account UUIDs to scope results to. Pass through from filter_account_ids in the user context."},
			},
			"required": []string{"query"},
		},
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:   true,
			IdempotentHint: false,
		},
	}, s.handleSearchPortfolioInteractions)

	// Register select_accounts
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "select_accounts",
		Description: "Select a curated subset of accounts from the most recent semantic search results. Use this to show only the accounts that truly match the user's query after reviewing search_portfolio_interactions output. Pass an empty array when none of the recent search results are truly relevant.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"account_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "List of account IDs to select from search results"},
				"reason":      map[string]any{"type": "string", "description": "Brief explanation of why these accounts were selected"},
			},
			"required": []string{"account_ids"},
		},
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:   true,
			IdempotentHint: true,
		},
	}, s.handleSelectAccounts)

	// Register get_account_details
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_account_details",
		Description: "Get detailed information about specific accounts including company profile, open issues, recent interactions (last 5 with titles/dates), top 3 contacts by engagement, and sentiment summary (30-day average + trend). Use this for follow-up questions about specific accounts like 'tell me more about Acme', 'what's going on with TomTom', or 'summarize the situation at Company X'. Only call for 1-5 accounts max.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"account_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "List of account IDs to get details for (max 5)"},
			},
			"required": []string{"account_ids"},
		},
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:   true,
			IdempotentHint: true,
		},
	}, s.handleGetAccountDetails)

	// Register get_negative_interactions
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_negative_interactions",
		Description: "Find interactions with negative sentiment across accounts that may require attention. Use this for questions like 'were there any negative interactions this week?', 'show me unhappy customers', 'any concerning conversations?', or 'interactions that need attention'. Each result exposes sourceRecordId (for non-gmail source types) and conversationKey (for gmail_email) — pass these to attribute_goal_activity, NOT interactionId, which is an internal interaction wrapper id and will not resolve to a real source record. NOTE: this tool does not surface zendesk evidence because sentiment is not computed for zendesk_comment rows. For concerning zendesk evidence, call get_open_issues and filter to priority='urgent' or 'high' with status open/pending/hold; the returned id is a valid zendesk_ticket source_record_id for attribute_goal_activity.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"days_ago":          map[string]any{"type": "integer", "description": "Search interactions from the last N days (default: 7)"},
				"start_date":        map[string]any{"type": "string", "description": "Search start date (YYYY-MM-DD)"},
				"end_date":          map[string]any{"type": "string", "description": "Search end date (YYYY-MM-DD)"},
				"is_my_accounts":    map[string]any{"type": "boolean", "description": "Filter to current user's accounts only"},
				"limit":             map[string]any{"type": "integer", "description": "Maximum number of results (default: 20)"},
				"scope_account_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional list of account UUIDs to scope results to. Pass through from filter_account_ids in the user context."},
			},
		},
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:   true,
			IdempotentHint: true,
		},
	}, s.handleGetNegativeInteractions)

	// Register account-scoped tools
	if err := s.registerAccountTools(); err != nil {
		return err
	}

	s.logger.Info("tools registered", "count", 28)
	return nil
}

// registerAccountTools registers all account-level analysis tools
func (s *Server) registerAccountTools() error {
	// get_account_info
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_account_info",
		Description: "Get account overview including ARR, status, owners, products, and next renewal date.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id": map[string]any{"type": "string", "description": "The company UUID"},
			},
			"required": []string{"company_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, s.handleGetAccountInfo)

	// get_recent_activity
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_recent_activity",
		Description: "Get recent interactions timeline (emails, calls, meetings, tickets, activity logs) for an account with optional source_type filter. Each item includes sourceRecordId (for gong_call, calendar_event, zendesk_ticket, activity_log) and conversationKey (for gmail_email). When attributing an activity to a goal with attribute_goal_activity, pass sourceRecordId for non-gmail source types and conversationKey for gmail_email — do NOT pass the item's top-level id, which is an internal interaction wrapper id and will not resolve to a real source record. By default gmail calendar accept/decline/invitation/cancel notifications are excluded (they have no substantive content); pass exclude_calendar_noise=false to see them. For thorough reconnaissance of a single source type, call this tool once per source_type with limit up to 100.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id":             map[string]any{"type": "string", "description": "The company UUID"},
				"source_types":           map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Filter by source_type: gmail_email, gong_call, zendesk_ticket, calendar_event, activity_log"},
				"limit":                  map[string]any{"type": "integer", "description": "Maximum number of results (default 15, max 100)"},
				"exclude_calendar_noise": map[string]any{"type": "boolean", "description": "Exclude gmail calendar accept/decline/invitation/cancel notifications (default true)"},
			},
			"required": []string{"company_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, s.handleGetRecentActivity)

	// get_account_interactions (semantic search)
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_account_interactions",
		Description: "Semantic search through interaction content to find specific topics or discussions for an account. Each result exposes sourceRecordId (for non-gmail source types) and conversationKey (for gmail_email) — pass these to attribute_goal_activity as source_record_id / conversation_key when linking the matched interaction to a goal.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id":   map[string]any{"type": "string", "description": "The company UUID"},
				"query":        map[string]any{"type": "string", "description": "The search query"},
				"source_types": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Filter by source types"},
				"limit":        map[string]any{"type": "integer", "description": "Maximum number of results (default 10, max 20)"},
			},
			"required": []string{"company_id", "query"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: false},
	}, s.handleGetAccountInteractions)

	// get_contacts
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_contacts",
		Description: "Get contacts with engagement metrics (call counts, email counts, meeting counts) for an account.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id": map[string]any{"type": "string", "description": "The company UUID"},
				"limit":      map[string]any{"type": "integer", "description": "Maximum number of contacts (default 20)"},
			},
			"required": []string{"company_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, s.handleGetContacts)

	// get_open_issues
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_open_issues",
		Description: "Get consolidated open issues from Zendesk tickets and GitHub issues (mirrored from the Asana feature/bug board) for an account. Use this as the primary path for finding both concerning zendesk evidence AND open feature-request / bug evidence to attribute to goals — get_negative_interactions does not surface either of these (zendesk has no sentiment computed; github_issues are not in the interactions table). The returned id is a valid source_record_id for attribute_goal_activity in both cases: pass source_type=\"zendesk_ticket\" for sourceSystem=\"zendesk\" rows, and source_type=\"github_issue\" for sourceSystem=\"github\" rows. For zendesk, filter client-side by priority=\"urgent\" or \"high\" combined with status=\"open\"/\"pending\"/\"hold\" to find tickets most likely to indicate goal-impacting issues; for github, the title typically indicates whether the issue is a feature request or bug — both are valid evidence depending on the goal. Pass include_closed=true when reviewing historical incident patterns or the broader engineering-feedback trail (e.g. for stability/incident-pattern goals); default false returns only open issues.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id":     map[string]any{"type": "string", "description": "The company UUID"},
				"limit":          map[string]any{"type": "integer", "description": "Maximum number of issues (default 20)"},
				"include_closed": map[string]any{"type": "boolean", "description": "Also return solved/closed zendesk tickets and completed github_issues (default false)"},
			},
			"required": []string{"company_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, s.handleGetOpenIssues)

	// get_opportunities
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_opportunities",
		Description: "Get sales opportunities with line item details for an account.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id":     map[string]any{"type": "string", "description": "The company UUID"},
				"include_closed": map[string]any{"type": "boolean", "description": "Include closed opportunities (default false)"},
				"limit":          map[string]any{"type": "integer", "description": "Maximum number of opportunities (default 10)"},
			},
			"required": []string{"company_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, s.handleGetOpportunities)

	// get_tasks
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_tasks",
		Description: "Get pending tasks and action items for an account.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id":        map[string]any{"type": "string", "description": "The company UUID"},
				"include_completed": map[string]any{"type": "boolean", "description": "Include completed tasks (default false)"},
				"limit":             map[string]any{"type": "integer", "description": "Maximum number of tasks (default 20)"},
			},
			"required": []string{"company_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, s.handleGetTasks)

	// get_sentiment_trends
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_sentiment_trends",
		Description: "Get customer sentiment trends over time, including satisfaction scores and negative drivers.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id":      map[string]any{"type": "string", "description": "The company UUID"},
				"window_days":     map[string]any{"type": "integer", "description": "Number of days to look back (default 90, max 365)"},
				"granularity":     map[string]any{"type": "string", "description": "Time bucket granularity: day, week, or month (default week)"},
				"include_drivers": map[string]any{"type": "boolean", "description": "Include negative sentiment drivers (default true)"},
				"drivers_limit":   map[string]any{"type": "integer", "description": "Maximum negative drivers to return (default 5, max 10)"},
			},
			"required": []string{"company_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, s.handleGetSentimentTrends)

	// get_conversation_details
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_conversation_details",
		Description: "Get full details of a specific interaction by source_type and record_id.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id":  map[string]any{"type": "string", "description": "The company UUID"},
				"source_type": map[string]any{"type": "string", "description": "Interaction type: gmail_email, gong_call, zendesk_ticket, calendar_event"},
				"record_id":   map[string]any{"type": "string", "description": "The record UUID, or for zendesk_ticket the ticket number (e.g. '7766')"},
			},
			"required": []string{"company_id", "source_type", "record_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, s.handleGetConversationDetails)

	// get_architecture_doc
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_architecture_doc",
		Description: "Get the account's architecture documentation with technical setup, use cases, and key players.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id": map[string]any{"type": "string", "description": "The company UUID"},
			},
			"required": []string{"company_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, s.handleGetArchitectureDoc)

	// list_activity_types
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "list_activity_types",
		Description: "List the available activity log types, including descriptions, default content, and custom fields. Call this before creating an activity log so you can map the user's intent to a valid type.",
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, s.handleListActivityTypes)

	// create_activity_log
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "create_activity_log",
		Description: "Create an activity log for an account. Always call list_activity_types first, map the user's intent to a valid activity type, then create the log with the selected activity_type_id. Activity logs created via this tool are tagged createdByAgent='mcp' so humans can distinguish AI-authored call notes and summaries from ones entered manually.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id":          map[string]any{"type": "string", "description": "The company UUID"},
				"activity_type_id":    map[string]any{"type": "string", "description": "The activity type UUID selected from list_activity_types"},
				"subject":             map[string]any{"type": "string", "description": "Optional short subject line for the activity log"},
				"content":             map[string]any{"type": "string", "description": "Optional detailed markdown content for the activity log"},
				"activity_date":       map[string]any{"type": "string", "description": "Optional RFC3339 timestamp for when the activity occurred; defaults to now"},
				"custom_field_values": map[string]any{"type": "object", "description": "Optional custom field values keyed by field id"},
				"internal_attendees":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional list of internal user UUIDs"},
				"external_attendees":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional list of external contact UUIDs"},
			},
			"required": []string{"company_id", "activity_type_id"},
		},
	}, s.handleCreateActivityLog)

	// get_account_environments
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_account_environments",
		Description: "Get account environments with products, versions, clusters, and operational metrics.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id": map[string]any{"type": "string", "description": "The company UUID"},
			},
			"required": []string{"company_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, s.handleGetAccountEnvironments)

	// get_account_teams
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_account_teams",
		Description: "Get account teams with members and environment links.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id": map[string]any{"type": "string", "description": "The company UUID"},
			},
			"required": []string{"company_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, s.handleGetAccountTeams)

	// create_account_team
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "create_account_team",
		Description: "Create a new team for an account. Use this when the user wants to add or create a team under a specific company. Returns the created team with its ID.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id":  map[string]any{"type": "string", "description": "The company UUID"},
				"name":        map[string]any{"type": "string", "description": "The team name (required)"},
				"function":    map[string]any{"type": "string", "description": "Optional team function (e.g., 'Platform', 'Security', 'DevOps')"},
				"description": map[string]any{"type": "string", "description": "Optional description / evidence notes for the team"},
			},
			"required": []string{"company_id", "name"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: false},
	}, s.handleCreateAccountTeam)

	// add_account_team_member
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "add_account_team_member",
		Description: "Add a contact as a member of a team. Use the team_id from get_account_teams or create_account_team, and the contact_id from get_account_contacts. Optionally specify a role (e.g., 'lead').",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"team_id":    map[string]any{"type": "string", "description": "The team UUID"},
				"contact_id": map[string]any{"type": "string", "description": "The contact UUID"},
				"role":       map[string]any{"type": "string", "description": "Optional role for the member (e.g., 'lead')"},
			},
			"required": []string{"team_id", "contact_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: true},
	}, s.handleAddAccountTeamMember)

	// update_account_team
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "update_account_team",
		Description: "Update an existing team's name, function, or description. Pass only the fields you want to change; omitted fields are preserved.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"team_id":     map[string]any{"type": "string", "description": "The team UUID"},
				"name":        map[string]any{"type": "string", "description": "New team name"},
				"function":    map[string]any{"type": "string", "description": "New team function (e.g., 'Platform', 'Procurement')"},
				"description": map[string]any{"type": "string", "description": "New description / evidence notes"},
			},
			"required": []string{"team_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: true},
	}, s.handleUpdateAccountTeam)

	// remove_account_team_member
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "remove_account_team_member",
		Description: "Remove a contact from a team. Use when a person has left the role or the company.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"team_id":    map[string]any{"type": "string", "description": "The team UUID"},
				"contact_id": map[string]any{"type": "string", "description": "The contact UUID to remove"},
			},
			"required": []string{"team_id", "contact_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: true},
	}, s.handleRemoveAccountTeamMember)

	// archive_account_team
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "archive_account_team",
		Description: "Archive a team that no longer exists or is no longer active. Soft-delete: the record is preserved but excluded from team listings. Provide a reason in notes.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"team_id": map[string]any{"type": "string", "description": "The team UUID"},
				"reason":  map[string]any{"type": "string", "description": "Why the team is being archived (e.g., 'org dissolved in Q1 reorg')"},
			},
			"required": []string{"team_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: true},
	}, s.handleArchiveAccountTeam)

	// list_account_goals
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "list_account_goals",
		Description: "List account goals for a company, including structured fields (goal statement, why it matters, evidence summary, success indicators, priority). By default, completed goals are excluded. Each goal's createdByAgent and lastEditedByAgent indicate authorship: NULL means a human created/edited it directly in the UI, 'ai_chat' means the in-app AI chat, 'mcp' means an MCP-connected agent. Use these to distinguish AI-authored work from human-authored work.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id":        map[string]any{"type": "string", "description": "The company UUID"},
				"include_completed": map[string]any{"type": "boolean", "description": "Include goals with status 'complete' (default false)"},
			},
			"required": []string{"company_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, s.handleListAccountGoals)

	// get_account_goal
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_account_goal",
		Description: "Get a single account goal with its full structured fields and all linked activity attributions (rationale + evidence strength per link). Use after list_account_goals to drill into a specific goal. The goal and each activity attribution carry createdByAgent and lastEditedByAgent fields; NULL = human, 'ai_chat' = in-app AI chat, 'mcp' = an MCP-connected agent.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"goal_id": map[string]any{"type": "string", "description": "The account goal UUID"},
			},
			"required": []string{"goal_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, s.handleGetAccountGoal)

	// create_account_goal
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "create_account_goal",
		Description: "Create a new account goal with structured rationale (goal statement, why it matters, evidence summary, success indicators) and an optional priority. Defaults to status 'on_track' and priority 'medium'. The authenticated user becomes the owner unless owner_user_id is provided. Goals created via this tool are automatically tagged createdByAgent='mcp' so humans can later distinguish AI-authored goals from goals created in the UI.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id":         map[string]any{"type": "string", "description": "The company UUID"},
				"title":              map[string]any{"type": "string", "description": "Short outcome-oriented goal title (required)"},
				"goal_statement":     map[string]any{"type": "string", "description": "Optional outcome the customer should achieve"},
				"why_this_matters":   map[string]any{"type": "string", "description": "Optional business or customer-success rationale"},
				"evidence_summary":   map[string]any{"type": "string", "description": "Optional summary of calls, docs, or activity backing the goal"},
				"success_indicators": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional list of measurable indicators"},
				"priority":           map[string]any{"type": "string", "enum": []string{"low", "medium", "high"}, "description": "Goal priority (default medium)"},
				"status":             map[string]any{"type": "string", "enum": []string{"on_track", "at_risk", "off_track", "complete"}, "description": "Goal status (default on_track)"},
				"owner_user_id":      map[string]any{"type": "string", "description": "Optional owner user UUID; defaults to the authenticated user"},
				"start_date":         map[string]any{"type": "string", "description": "Optional start date (YYYY-MM-DD)"},
				"target_date":        map[string]any{"type": "string", "description": "Optional target date (YYYY-MM-DD)"},
			},
			"required": []string{"company_id", "title"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: false},
	}, s.handleCreateAccountGoal)

	// update_account_goal
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "update_account_goal",
		Description: "Update an existing account goal. Only fields you pass are changed; omitted fields are preserved. Pass null for goal_statement, why_this_matters, evidence_summary, start_date, or target_date to clear them. Every update through this tool sets lastEditedByAgent='mcp' on the goal so humans can see when an MCP agent last modified it (the original createdByAgent is preserved).",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"goal_id":            map[string]any{"type": "string", "description": "The account goal UUID"},
				"title":              map[string]any{"type": "string", "description": "New title"},
				"goal_statement":     map[string]any{"type": []string{"string", "null"}, "description": "New goal statement (null clears it)"},
				"why_this_matters":   map[string]any{"type": []string{"string", "null"}, "description": "New rationale (null clears it)"},
				"evidence_summary":   map[string]any{"type": []string{"string", "null"}, "description": "New evidence summary (null clears it)"},
				"success_indicators": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Replaces the full list of success indicators"},
				"priority":           map[string]any{"type": "string", "enum": []string{"low", "medium", "high"}, "description": "New priority"},
				"status":             map[string]any{"type": "string", "enum": []string{"on_track", "at_risk", "off_track", "complete"}, "description": "New status"},
				"owner_user_id":      map[string]any{"type": "string", "description": "New owner user UUID"},
				"start_date":         map[string]any{"type": []string{"string", "null"}, "description": "New start date (YYYY-MM-DD); null clears"},
				"target_date":        map[string]any{"type": []string{"string", "null"}, "description": "New target date (YYYY-MM-DD); null clears"},
			},
			"required": []string{"goal_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: true},
	}, s.handleUpdateAccountGoal)

	// delete_account_goal
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "delete_account_goal",
		Description: "Delete an account goal. Irreversible. Prefer update_account_goal to mark the goal 'complete' unless the goal was created in error.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"goal_id": map[string]any{"type": "string", "description": "The account goal UUID"},
			},
			"required": []string{"goal_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: true},
	}, s.handleDeleteAccountGoal)

	// create_task
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "create_task",
		Description: "Create a new task for an account. Defaults: status 'pending', priority 'medium'. The task is stored locally and will be synced to Asana by the background sync worker. The authenticated user becomes the default assignee and owner unless assignee_id or external_assignee is provided. Set either assignee_id (internal user UUID) or external_assignee (free-form name for non-Solo collaborators), not both.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id":        map[string]any{"type": "string", "description": "The company UUID this task belongs to"},
				"action":            map[string]any{"type": "string", "description": "Short task title / action (required)"},
				"description":       map[string]any{"type": "string", "description": "Optional longer-form description"},
				"status":            map[string]any{"type": "string", "enum": []string{"pending", "in_progress", "complete"}, "description": "Task status (default pending)"},
				"priority":          map[string]any{"type": "string", "enum": []string{"low", "medium", "high"}, "description": "Task priority (default medium)"},
				"due_date":          map[string]any{"type": "string", "description": "Optional due date (YYYY-MM-DD or RFC3339)"},
				"goal_id":           map[string]any{"type": "string", "description": "Optional account goal UUID to link this task to"},
				"assignee_id":       map[string]any{"type": "string", "description": "Optional internal user UUID; defaults to the authenticated user. Mutually exclusive with external_assignee."},
				"external_assignee": map[string]any{"type": "string", "description": "Optional free-form assignee name for non-Solo collaborators. Mutually exclusive with assignee_id."},
			},
			"required": []string{"company_id", "action"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: false},
	}, s.handleCreateTask)

	// update_task
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "update_task",
		Description: "Update an existing task. Only fields you pass are changed; omitted fields are preserved. Pass null for description, due_date, assignee_id, external_assignee, or goal_id to clear them. Setting assignee_id automatically clears external_assignee (and vice versa). Setting status to 'complete' stamps date_done. Updates set local_last_modified so changes are pushed to Asana by the sync worker.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"task_id":           map[string]any{"type": "string", "description": "The task UUID"},
				"action":            map[string]any{"type": "string", "description": "New task title / action"},
				"description":       map[string]any{"type": []string{"string", "null"}, "description": "New description (null clears it)"},
				"status":            map[string]any{"type": "string", "enum": []string{"pending", "in_progress", "complete"}, "description": "New status"},
				"priority":          map[string]any{"type": "string", "enum": []string{"low", "medium", "high"}, "description": "New priority"},
				"due_date":          map[string]any{"type": []string{"string", "null"}, "description": "New due date (YYYY-MM-DD or RFC3339); null clears"},
				"assignee_id":       map[string]any{"type": []string{"string", "null"}, "description": "New internal user UUID assignee; null clears. Setting this clears external_assignee."},
				"external_assignee": map[string]any{"type": []string{"string", "null"}, "description": "New external assignee name; null clears. Setting this clears assignee_id."},
				"goal_id":           map[string]any{"type": []string{"string", "null"}, "description": "New account goal UUID link; null clears"},
			},
			"required": []string{"task_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: true},
	}, s.handleUpdateTask)

	// delete_task
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "delete_task",
		Description: "Delete a task. Irreversible. Prefer update_task to mark the task 'complete' unless the task was created in error. If the task has been synced to Asana (asana_gid present), deleting here only removes the Customer360 row; the Asana task is unaffected.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"task_id": map[string]any{"type": "string", "description": "The task UUID"},
			},
			"required": []string{"task_id"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: true},
	}, s.handleDeleteTask)

	// attribute_goal_activity
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "attribute_goal_activity",
		Description: "Link one activity (gong call, gmail thread, calendar event, zendesk ticket, github issue / feature request, or activity log) to one or more account goals with a per-link rationale and evidence strength. Replaces existing attributions for the same activity. For source_record_id and conversation_key, always use the sourceRecordId / conversationKey fields returned by get_recent_activity (or equivalent); do NOT pass the top-level id from those tools — that is an internal interaction wrapper id and will produce orphaned attributions that cannot be resolved back to the source record. Use source_record_id for activity_log, gong_call, calendar_event, zendesk_ticket, and github_issue; use conversation_key for gmail_email. You may also pass source_type=zendesk_comment with the comment's source_record_id from a discovery tool; the server resolves the parent ticket and stores the link as zendesk_ticket. For github_issue, pass the id returned by get_open_issues (sourceSystem='github'). Links created via this tool are tagged createdByAgent='mcp'; list_account_goals and get_account_goal expose this so humans can distinguish agent-authored attributions from ones a user made in the UI. Important: this call replaces all attributions for the target activity, including any the user made manually — only include goals the activity genuinely supports.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company_id":       map[string]any{"type": "string", "description": "The company UUID"},
				"source_type":      map[string]any{"type": "string", "enum": []string{"activity_log", "gmail_email", "calendar_event", "gong_call", "zendesk_ticket", "zendesk_comment", "github_issue"}, "description": "The type of activity being attributed. zendesk_comment is auto-translated to zendesk_ticket via the parent ticket lookup; github_issue uses the github_issues row id."},
				"source_record_id": map[string]any{"type": "string", "description": "Activity record UUID (required for activity_log, calendar_event, gong_call, zendesk_ticket, zendesk_comment, github_issue)"},
				"conversation_key": map[string]any{"type": "string", "description": "Email thread key (required only for gmail_email)"},
				"goal_attributions": map[string]any{
					"type":        "array",
					"description": "Per-goal attribution with optional rationale and evidence_strength",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"goal_id":           map[string]any{"type": "string", "description": "Goal UUID to attribute to"},
							"rationale":         map[string]any{"type": "string", "description": "Short evidence-grounded reason this activity supports the goal"},
							"evidence_strength": map[string]any{"type": "string", "enum": []string{"low", "medium", "high"}, "description": "Optional confidence for this attribution (default medium)"},
						},
						"required": []string{"goal_id"},
					},
				},
			},
			"required": []string{"company_id", "source_type", "goal_attributions"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: true},
	}, s.handleAttributeGoalActivity)

	// record_escalation
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "record_escalation",
		Description: "Persist an escalation raised by the Hermes CSM-VP agent during a daily ticket triage or weekly cadence briefing. Call this once per escalated signal so Hermes can later review what it surfaced, learn from human verdicts via set_escalation_verdict, and calibrate Tier-1 / Tier-2 model recall. The 'id' is a short tag chosen by Hermes (e.g. '250518a') and must be unique. account_name is resolved to an account UUID server-side; if the name does not match a company, account_id is stored NULL (the row is still inserted). Pass dedup_within_seconds to suppress duplicate (account, signal_type) escalations within a recency window; the response will include duplicate=true and the prior row's id instead of inserting a new one.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"id":                   map[string]any{"type": "string", "description": "Short unique tag for this escalation, e.g. '250518a'"},
				"briefing_type":        map[string]any{"type": "string", "enum": []string{"daily-ticket-triage", "weekly-cadence-brief"}, "description": "The Hermes briefing that produced the escalation"},
				"briefing_date":        map[string]any{"type": "string", "description": "Optional ISO date (YYYY-MM-DD) of the briefing; defaults to today"},
				"signal_type":          map[string]any{"type": "string", "enum": []string{"churn_risk", "negative_sentiment", "dormant", "renewal_at_risk"}, "description": "What kind of signal triggered the escalation"},
				"signal_payload":       map[string]any{"type": "object", "description": "Free-form JSON capturing the evidence Hermes considered (ticket ids, sentiment scores, sources, etc.)"},
				"account_name":         map[string]any{"type": "string", "description": "Account display name; resolved to account_id server-side, NULL on miss"},
				"owning_csm":           map[string]any{"type": "string", "description": "Optional owning CSM (email or name) at time of escalation"},
				"tier1_model":          map[string]any{"type": "string", "description": "Model that produced the Tier-1 (cheap) classification, e.g. 'claude-haiku-4-5'"},
				"tier2_model":          map[string]any{"type": "string", "description": "Optional Tier-2 (deep) reviewer model, e.g. 'claude-sonnet-4-7'"},
				"tier2_summary":        map[string]any{"type": "string", "description": "Optional Tier-2 narrative summary justifying the escalation"},
				"dedup_within_seconds": map[string]any{"type": "integer", "description": "If > 0, suppresses the insert when an existing row with the same (account_id, signal_type) was escalated within this many seconds and has no verdict yet, OR has verdict='false_positive' within the last 14 days regardless of the seconds window. Returns the prior row with duplicate=true instead of inserting. Ignored when account_name does not resolve."},
			},
			"required": []string{"id", "briefing_type", "signal_type", "account_name", "tier1_model"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: false},
	}, s.handleRecordEscalation)

	// set_escalation_verdict
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "set_escalation_verdict",
		Description: "Attach a verdict to a previously recorded Hermes escalation so future runs can learn from it. Use 'valid' when the escalation correctly flagged a real risk, 'false_positive' when it was noise, 'useful' when it was worth surfacing even if the signal was weak, and 'mistimed' when the call was right but raised at the wrong moment. Returns the updated row; surfaces a not-found error if id is unknown.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"id":      map[string]any{"type": "string", "description": "The escalation id originally passed to record_escalation"},
				"verdict": map[string]any{"type": "string", "enum": []string{"valid", "false_positive", "useful", "mistimed"}, "description": "Verdict to record"},
				"comment": map[string]any{"type": "string", "description": "Optional human-readable comment explaining the verdict"},
			},
			"required": []string{"id", "verdict"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: true},
	}, s.handleSetEscalationVerdict)

	// list_recent_escalations
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "list_recent_escalations",
		Description: "List Hermes escalations recorded in the trailing window, newest first. Use this at the start of a new briefing to see what was escalated before and which calls a human marked valid / false_positive / useful / mistimed, so Tier-1 can calibrate. Set with_verdict_only=true to retrieve only the labeled calibration set.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"days":              map[string]any{"type": "integer", "description": "Trailing window in days (default 60, max 365)"},
				"with_verdict_only": map[string]any{"type": "boolean", "description": "If true, return only escalations with a non-null verdict"},
				"limit":             map[string]any{"type": "integer", "description": "Maximum rows to return (default 50, max 200)"},
			},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, s.handleListRecentEscalations)

	return nil
}

// Tool handler implementations

func (s *Server) handleGetPortfolioStats(ctx context.Context, req *mcp.CallToolRequest, input tools.PortfolioStatsInput) (*mcp.CallToolResult, tools.PortfolioStatsOutput, error) {
	handler := tools.NewPortfolioStatsHandler(s.queries, s.logger)
	if len(s.accountIDs) > 0 {
		handler.WithScope(s.accountIDs, "")
	}

	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.PortfolioStatsOutput{}, err
	}

	if result.IsError {
		return nil, tools.PortfolioStatsOutput{}, fmt.Errorf("%s", result.Error)
	}

	output, ok := result.Data.(*tools.PortfolioStatsOutput)
	if !ok {
		return nil, tools.PortfolioStatsOutput{}, fmt.Errorf("unexpected result type")
	}

	return nil, *output, nil
}

func (s *Server) handleFilterAccounts(ctx context.Context, req *mcp.CallToolRequest, input tools.FilterAccountsInput) (*mcp.CallToolResult, tools.FilterAccountsOutput, error) {
	handler := tools.NewFilterAccountsHandler(s.queries, s.logger)
	handler.SetUserContext(s.userID, s.userName)
	if len(s.accountIDs) > 0 {
		handler.SetScope(s.accountIDs)
	}

	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.FilterAccountsOutput{}, err
	}

	if result.IsError {
		return nil, tools.FilterAccountsOutput{}, fmt.Errorf("%s", result.Error)
	}

	output, ok := result.Data.(*tools.FilterAccountsOutput)
	if !ok {
		return nil, tools.FilterAccountsOutput{}, fmt.Errorf("unexpected result type")
	}

	return nil, *output, nil
}

func (s *Server) handleSearchPortfolioInteractions(ctx context.Context, req *mcp.CallToolRequest, input tools.SearchInteractionsInput) (*mcp.CallToolResult, tools.SearchInteractionsOutput, error) {
	// Create handler if not exists
	if s.searchHandler == nil {
		s.searchHandler = tools.NewSearchInteractionsHandler(s.queries, s.embeddingClient, s.logger)
	}
	if len(s.accountIDs) > 0 {
		s.searchHandler.SetScope(s.accountIDs)
	}

	result, err := s.searchHandler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.SearchInteractionsOutput{}, err
	}

	if result.IsError {
		return nil, tools.SearchInteractionsOutput{}, fmt.Errorf("%s", result.Error)
	}

	output, ok := result.Data.(*tools.SearchInteractionsOutput)
	if !ok {
		return nil, tools.SearchInteractionsOutput{}, fmt.Errorf("unexpected result type")
	}

	return nil, *output, nil
}

func (s *Server) handleSelectAccounts(ctx context.Context, req *mcp.CallToolRequest, input tools.SelectAccountsInput) (*mcp.CallToolResult, tools.SelectAccountsOutput, error) {
	// Get cached search results from the search handler
	var cachedResults map[string]tools.SearchResult
	if s.searchHandler != nil {
		cachedResults = s.searchHandler.GetSearchCache()
	}

	handler := tools.NewSelectAccountsHandler(cachedResults, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.SelectAccountsOutput{}, err
	}

	if result.IsError {
		return nil, tools.SelectAccountsOutput{}, fmt.Errorf("%s", result.Error)
	}

	output, ok := result.Data.(*tools.SelectAccountsOutput)
	if !ok {
		return nil, tools.SelectAccountsOutput{}, fmt.Errorf("unexpected result type")
	}

	return nil, *output, nil
}

func (s *Server) handleGetAccountDetails(ctx context.Context, req *mcp.CallToolRequest, input tools.AccountDetailsInput) (*mcp.CallToolResult, tools.AccountDetailsOutput, error) {
	handler := tools.NewAccountDetailsHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.AccountDetailsOutput{}, err
	}

	if result.IsError {
		return nil, tools.AccountDetailsOutput{}, fmt.Errorf("%s", result.Error)
	}

	output, ok := result.Data.(*tools.AccountDetailsOutput)
	if !ok {
		return nil, tools.AccountDetailsOutput{}, fmt.Errorf("unexpected result type")
	}

	return nil, *output, nil
}

func (s *Server) handleGetNegativeInteractions(ctx context.Context, req *mcp.CallToolRequest, input tools.NegativeInteractionsInput) (*mcp.CallToolResult, tools.NegativeInteractionsOutput, error) {
	handler := tools.NewNegativeInteractionsHandler(s.queries, s.logger)
	handler.SetUserContext(s.userID, s.userName)
	if len(s.accountIDs) > 0 {
		handler.SetScope(s.accountIDs)
	}

	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.NegativeInteractionsOutput{}, err
	}

	if result.IsError {
		return nil, tools.NegativeInteractionsOutput{}, fmt.Errorf("%s", result.Error)
	}

	output, ok := result.Data.(*tools.NegativeInteractionsOutput)
	if !ok {
		return nil, tools.NegativeInteractionsOutput{}, fmt.Errorf("unexpected result type")
	}

	return nil, *output, nil
}

// Account-scoped tool handler implementations

func (s *Server) handleGetAccountInfo(ctx context.Context, req *mcp.CallToolRequest, input tools.AcctInfoInput) (*mcp.CallToolResult, tools.AcctInfoOutput, error) {
	handler := tools.NewAcctInfoHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.AcctInfoOutput{}, err
	}
	if result.IsError {
		return nil, tools.AcctInfoOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.AcctInfoOutput)
	if !ok {
		return nil, tools.AcctInfoOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleGetRecentActivity(ctx context.Context, req *mcp.CallToolRequest, input tools.AcctRecentActivityInput) (*mcp.CallToolResult, tools.AcctRecentActivityOutput, error) {
	handler := tools.NewAcctRecentActivityHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.AcctRecentActivityOutput{}, err
	}
	if result.IsError {
		return nil, tools.AcctRecentActivityOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.AcctRecentActivityOutput)
	if !ok {
		return nil, tools.AcctRecentActivityOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleGetAccountInteractions(ctx context.Context, req *mcp.CallToolRequest, input tools.AcctSearchInput) (*mcp.CallToolResult, tools.AcctSearchOutput, error) {
	handler := tools.NewAcctSearchHandler(s.queries, s.embeddingClient, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.AcctSearchOutput{}, err
	}
	if result.IsError {
		return nil, tools.AcctSearchOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.AcctSearchOutput)
	if !ok {
		return nil, tools.AcctSearchOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleGetContacts(ctx context.Context, req *mcp.CallToolRequest, input tools.AcctContactsInput) (*mcp.CallToolResult, tools.AcctContactsOutput, error) {
	handler := tools.NewAcctContactsHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.AcctContactsOutput{}, err
	}
	if result.IsError {
		return nil, tools.AcctContactsOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.AcctContactsOutput)
	if !ok {
		return nil, tools.AcctContactsOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleGetOpenIssues(ctx context.Context, req *mcp.CallToolRequest, input tools.AcctIssuesInput) (*mcp.CallToolResult, tools.AcctIssuesOutput, error) {
	handler := tools.NewAcctIssuesHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.AcctIssuesOutput{}, err
	}
	if result.IsError {
		return nil, tools.AcctIssuesOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.AcctIssuesOutput)
	if !ok {
		return nil, tools.AcctIssuesOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleGetOpportunities(ctx context.Context, req *mcp.CallToolRequest, input tools.AcctOpportunitiesInput) (*mcp.CallToolResult, tools.AcctOpportunitiesOutput, error) {
	handler := tools.NewAcctOpportunitiesHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.AcctOpportunitiesOutput{}, err
	}
	if result.IsError {
		return nil, tools.AcctOpportunitiesOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.AcctOpportunitiesOutput)
	if !ok {
		return nil, tools.AcctOpportunitiesOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleGetTasks(ctx context.Context, req *mcp.CallToolRequest, input tools.AcctTasksInput) (*mcp.CallToolResult, tools.AcctTasksOutput, error) {
	handler := tools.NewAcctTasksHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.AcctTasksOutput{}, err
	}
	if result.IsError {
		return nil, tools.AcctTasksOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.AcctTasksOutput)
	if !ok {
		return nil, tools.AcctTasksOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleGetSentimentTrends(ctx context.Context, req *mcp.CallToolRequest, input tools.AcctSentimentInput) (*mcp.CallToolResult, map[string]any, error) {
	handler := tools.NewAcctSentimentHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, nil, err
	}
	if result.IsError {
		return nil, nil, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("unexpected result type")
	}
	return nil, output, nil
}

func (s *Server) handleGetConversationDetails(ctx context.Context, req *mcp.CallToolRequest, input tools.AcctConversationInput) (*mcp.CallToolResult, map[string]any, error) {
	handler := tools.NewAcctConversationHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, nil, err
	}
	if result.IsError {
		return nil, nil, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("unexpected result type")
	}
	return nil, output, nil
}

func (s *Server) handleGetArchitectureDoc(ctx context.Context, req *mcp.CallToolRequest, input tools.AcctArchitectureInput) (*mcp.CallToolResult, tools.AcctArchitectureOutput, error) {
	handler := tools.NewAcctArchitectureHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.AcctArchitectureOutput{}, err
	}
	if result.IsError {
		return nil, tools.AcctArchitectureOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.AcctArchitectureOutput)
	if !ok {
		return nil, tools.AcctArchitectureOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleListActivityTypes(ctx context.Context, req *mcp.CallToolRequest, input tools.ActivityTypesInput) (*mcp.CallToolResult, tools.ActivityTypesOutput, error) {
	handler := tools.NewActivityTypesHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.ActivityTypesOutput{}, err
	}
	if result.IsError {
		return nil, tools.ActivityTypesOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.ActivityTypesOutput)
	if !ok {
		return nil, tools.ActivityTypesOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleCreateActivityLog(ctx context.Context, req *mcp.CallToolRequest, input tools.CreateActivityLogInput) (*mcp.CallToolResult, tools.CreateActivityLogOutput, error) {
	handler := tools.NewCreateActivityLogHandler(s.queries, s.logger)
	hasCtxAuth := authorizationHeaderFromContext(ctx) != ""
	hasExtraAuth := req != nil && req.Extra != nil && req.Extra.Header.Get("Authorization") != ""
	headerKeys := requestHeaderKeys(nil)
	hasTokenInfo := false
	if req != nil && req.Extra != nil {
		headerKeys = requestHeaderKeys(req.Extra.Header)
		hasTokenInfo = req.Extra.TokenInfo != nil
	}
	if s.authorResolver != nil {
		if req != nil && req.Extra != nil && authorizationHeaderFromContext(ctx) == "" {
			if authHeader := req.Extra.Header.Get("Authorization"); authHeader != "" {
				ctx = contextWithAuthorizationHeader(ctx, authHeader)
			}
		}
		identity := s.authorResolver.Resolve(ctx, s.userID, s.userName)
		if identity == nil {
			s.logger.Warn(
				"create_activity_log did not resolve an author identity",
				"company_id", input.CompanyID,
				"has_ctx_auth", hasCtxAuth,
				"has_extra_auth", hasExtraAuth,
				"has_token_info", hasTokenInfo,
				"session_user_id_present", s.userID != "",
				"session_user_name_present", s.userName != "",
				"extra_header_keys", headerKeys,
			)
		} else {
			s.logger.Info(
				"create_activity_log resolved author identity",
				"company_id", input.CompanyID,
				"attribution_source", identity.AttributionSource,
				"resolved_email", identity.Email,
				"has_user_id", identity.User.ID.Valid,
				"has_ctx_auth", hasCtxAuth,
				"has_extra_auth", hasExtraAuth,
				"has_token_info", hasTokenInfo,
			)
		}
		if identity != nil {
			handler.SetAuthor(&tools.ActivityLogAuthor{
				UserID:            identity.User.ID,
				Email:             identity.Email,
				Name:              identity.Name,
				AttributionSource: identity.AttributionSource,
			})
		}
	}
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.CreateActivityLogOutput{}, err
	}
	if result.IsError {
		return nil, tools.CreateActivityLogOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.CreateActivityLogOutput)
	if !ok {
		return nil, tools.CreateActivityLogOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func requestHeaderKeys(header http.Header) []string {
	if len(header) == 0 {
		return nil
	}

	keys := make([]string, 0, len(header))
	for key := range header {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (s *Server) handleGetAccountEnvironments(ctx context.Context, req *mcp.CallToolRequest, input tools.AcctEnvironmentsInput) (*mcp.CallToolResult, tools.AcctEnvironmentsOutput, error) {
	handler := tools.NewAcctEnvironmentsHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.AcctEnvironmentsOutput{}, err
	}
	if result.IsError {
		return nil, tools.AcctEnvironmentsOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.AcctEnvironmentsOutput)
	if !ok {
		return nil, tools.AcctEnvironmentsOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleGetAccountTeams(ctx context.Context, req *mcp.CallToolRequest, input tools.AcctTeamsInput) (*mcp.CallToolResult, tools.AcctTeamsOutput, error) {
	handler := tools.NewAcctTeamsHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.AcctTeamsOutput{}, err
	}
	if result.IsError {
		return nil, tools.AcctTeamsOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.AcctTeamsOutput)
	if !ok {
		return nil, tools.AcctTeamsOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleCreateAccountTeam(ctx context.Context, req *mcp.CallToolRequest, input tools.CreateTeamInput) (*mcp.CallToolResult, tools.CreateTeamOutput, error) {
	handler := tools.NewCreateTeamHandler(s.queries, s.logger)
	if s.authorResolver != nil {
		if req != nil && req.Extra != nil && authorizationHeaderFromContext(ctx) == "" {
			if authHeader := req.Extra.Header.Get("Authorization"); authHeader != "" {
				ctx = contextWithAuthorizationHeader(ctx, authHeader)
			}
		}
		identity := s.authorResolver.Resolve(ctx, s.userID, s.userName)
		if identity != nil && identity.User.ID.Valid {
			handler.SetUserID(identity.User.ID)
		}
	}
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.CreateTeamOutput{}, err
	}
	if result.IsError {
		return nil, tools.CreateTeamOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.CreateTeamOutput)
	if !ok {
		return nil, tools.CreateTeamOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleAddAccountTeamMember(ctx context.Context, req *mcp.CallToolRequest, input tools.AddTeamMemberInput) (*mcp.CallToolResult, tools.AddTeamMemberOutput, error) {
	handler := tools.NewAddTeamMemberHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.AddTeamMemberOutput{}, err
	}
	if result.IsError {
		return nil, tools.AddTeamMemberOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.AddTeamMemberOutput)
	if !ok {
		return nil, tools.AddTeamMemberOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleUpdateAccountTeam(ctx context.Context, req *mcp.CallToolRequest, input tools.UpdateTeamInput) (*mcp.CallToolResult, tools.UpdateTeamOutput, error) {
	handler := tools.NewUpdateTeamHandler(s.queries, s.logger)
	if s.authorResolver != nil {
		if req != nil && req.Extra != nil && authorizationHeaderFromContext(ctx) == "" {
			if authHeader := req.Extra.Header.Get("Authorization"); authHeader != "" {
				ctx = contextWithAuthorizationHeader(ctx, authHeader)
			}
		}
		identity := s.authorResolver.Resolve(ctx, s.userID, s.userName)
		if identity != nil && identity.User.ID.Valid {
			handler.SetUserID(identity.User.ID)
		}
	}
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.UpdateTeamOutput{}, err
	}
	if result.IsError {
		return nil, tools.UpdateTeamOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.UpdateTeamOutput)
	if !ok {
		return nil, tools.UpdateTeamOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleRemoveAccountTeamMember(ctx context.Context, req *mcp.CallToolRequest, input tools.RemoveTeamMemberInput) (*mcp.CallToolResult, tools.RemoveTeamMemberOutput, error) {
	handler := tools.NewRemoveTeamMemberHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.RemoveTeamMemberOutput{}, err
	}
	if result.IsError {
		return nil, tools.RemoveTeamMemberOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.RemoveTeamMemberOutput)
	if !ok {
		return nil, tools.RemoveTeamMemberOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleArchiveAccountTeam(ctx context.Context, req *mcp.CallToolRequest, input tools.ArchiveTeamInput) (*mcp.CallToolResult, tools.ArchiveTeamOutput, error) {
	handler := tools.NewArchiveTeamHandler(s.queries, s.logger)
	if s.authorResolver != nil {
		if req != nil && req.Extra != nil && authorizationHeaderFromContext(ctx) == "" {
			if authHeader := req.Extra.Header.Get("Authorization"); authHeader != "" {
				ctx = contextWithAuthorizationHeader(ctx, authHeader)
			}
		}
		identity := s.authorResolver.Resolve(ctx, s.userID, s.userName)
		if identity != nil && identity.User.ID.Valid {
			handler.SetUserID(identity.User.ID)
		}
	}
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.ArchiveTeamOutput{}, err
	}
	if result.IsError {
		return nil, tools.ArchiveTeamOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.ArchiveTeamOutput)
	if !ok {
		return nil, tools.ArchiveTeamOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleListAccountGoals(ctx context.Context, req *mcp.CallToolRequest, input tools.ListGoalsInput) (*mcp.CallToolResult, tools.ListGoalsOutput, error) {
	handler := tools.NewListGoalsHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.ListGoalsOutput{}, err
	}
	if result.IsError {
		return nil, tools.ListGoalsOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.ListGoalsOutput)
	if !ok {
		return nil, tools.ListGoalsOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleGetAccountGoal(ctx context.Context, req *mcp.CallToolRequest, input tools.GetGoalInput) (*mcp.CallToolResult, tools.GetGoalOutput, error) {
	handler := tools.NewGetGoalHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.GetGoalOutput{}, err
	}
	if result.IsError {
		return nil, tools.GetGoalOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.GetGoalOutput)
	if !ok {
		return nil, tools.GetGoalOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleCreateAccountGoal(ctx context.Context, req *mcp.CallToolRequest, input tools.CreateGoalInput) (*mcp.CallToolResult, tools.CreateGoalOutput, error) {
	handler := tools.NewCreateGoalHandler(s.queries, s.logger)
	ctx = s.applyIdentityToGoalHandler(ctx, req, handler.SetUserID)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.CreateGoalOutput{}, err
	}
	if result.IsError {
		return nil, tools.CreateGoalOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.CreateGoalOutput)
	if !ok {
		return nil, tools.CreateGoalOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleUpdateAccountGoal(ctx context.Context, req *mcp.CallToolRequest, input tools.UpdateGoalInput) (*mcp.CallToolResult, tools.UpdateGoalOutput, error) {
	handler := tools.NewUpdateGoalHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.UpdateGoalOutput{}, err
	}
	if result.IsError {
		return nil, tools.UpdateGoalOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.UpdateGoalOutput)
	if !ok {
		return nil, tools.UpdateGoalOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleDeleteAccountGoal(ctx context.Context, req *mcp.CallToolRequest, input tools.DeleteGoalInput) (*mcp.CallToolResult, tools.DeleteGoalOutput, error) {
	handler := tools.NewDeleteGoalHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.DeleteGoalOutput{}, err
	}
	if result.IsError {
		return nil, tools.DeleteGoalOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.DeleteGoalOutput)
	if !ok {
		return nil, tools.DeleteGoalOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleAttributeGoalActivity(ctx context.Context, req *mcp.CallToolRequest, input tools.AttributeGoalActivityInput) (*mcp.CallToolResult, tools.AttributeGoalActivityOutput, error) {
	handler := tools.NewAttributeGoalActivityHandler(s.queries, s.logger)
	ctx = s.applyIdentityToGoalHandler(ctx, req, handler.SetUserID)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.AttributeGoalActivityOutput{}, err
	}
	if result.IsError {
		return nil, tools.AttributeGoalActivityOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.AttributeGoalActivityOutput)
	if !ok {
		return nil, tools.AttributeGoalActivityOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleCreateTask(ctx context.Context, req *mcp.CallToolRequest, input tools.CreateTaskInput) (*mcp.CallToolResult, tools.CreateTaskOutput, error) {
	handler := tools.NewCreateTaskHandler(s.queries, s.logger)
	ctx = s.applyIdentityToTaskHandler(ctx, req, handler.SetUserContext)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.CreateTaskOutput{}, err
	}
	if result.IsError {
		return nil, tools.CreateTaskOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.CreateTaskOutput)
	if !ok {
		return nil, tools.CreateTaskOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleUpdateTask(ctx context.Context, req *mcp.CallToolRequest, input tools.UpdateTaskInput) (*mcp.CallToolResult, tools.UpdateTaskOutput, error) {
	handler := tools.NewUpdateTaskHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.UpdateTaskOutput{}, err
	}
	if result.IsError {
		return nil, tools.UpdateTaskOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.UpdateTaskOutput)
	if !ok {
		return nil, tools.UpdateTaskOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleDeleteTask(ctx context.Context, req *mcp.CallToolRequest, input tools.DeleteTaskInput) (*mcp.CallToolResult, tools.DeleteTaskOutput, error) {
	handler := tools.NewDeleteTaskHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.DeleteTaskOutput{}, err
	}
	if result.IsError {
		return nil, tools.DeleteTaskOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.DeleteTaskOutput)
	if !ok {
		return nil, tools.DeleteTaskOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleRecordEscalation(ctx context.Context, req *mcp.CallToolRequest, input tools.RecordEscalationInput) (*mcp.CallToolResult, tools.EscalationOutput, error) {
	handler := tools.NewRecordEscalationHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.EscalationOutput{}, err
	}
	if result.IsError {
		return nil, tools.EscalationOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.EscalationOutput)
	if !ok {
		return nil, tools.EscalationOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleSetEscalationVerdict(ctx context.Context, req *mcp.CallToolRequest, input tools.SetEscalationVerdictInput) (*mcp.CallToolResult, tools.EscalationOutput, error) {
	handler := tools.NewSetEscalationVerdictHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.EscalationOutput{}, err
	}
	if result.IsError {
		return nil, tools.EscalationOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.EscalationOutput)
	if !ok {
		return nil, tools.EscalationOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

func (s *Server) handleListRecentEscalations(ctx context.Context, req *mcp.CallToolRequest, input tools.ListRecentEscalationsInput) (*mcp.CallToolResult, tools.ListRecentEscalationsOutput, error) {
	handler := tools.NewListRecentEscalationsHandler(s.queries, s.logger)
	result, err := handler.Execute(ctx, &input)
	if err != nil {
		return nil, tools.ListRecentEscalationsOutput{}, err
	}
	if result.IsError {
		return nil, tools.ListRecentEscalationsOutput{}, fmt.Errorf("%s", result.Error)
	}
	output, ok := result.Data.(*tools.ListRecentEscalationsOutput)
	if !ok {
		return nil, tools.ListRecentEscalationsOutput{}, fmt.Errorf("unexpected result type")
	}
	return nil, *output, nil
}

// applyIdentityToTaskHandler resolves the calling user and passes their UUID and
// email to a task handler. The UUID becomes the default assignee_id; the email
// becomes the owner_source_id used for "My Tasks" filtering.
func (s *Server) applyIdentityToTaskHandler(ctx context.Context, req *mcp.CallToolRequest, setUserContext func(pgtype.UUID, string)) context.Context {
	if s.authorResolver == nil {
		return ctx
	}
	if req != nil && req.Extra != nil && authorizationHeaderFromContext(ctx) == "" {
		if authHeader := req.Extra.Header.Get("Authorization"); authHeader != "" {
			ctx = contextWithAuthorizationHeader(ctx, authHeader)
		}
	}
	identity := s.authorResolver.Resolve(ctx, s.userID, s.userName)
	if identity == nil {
		return ctx
	}
	var userID pgtype.UUID
	if identity.User.ID.Valid {
		userID = identity.User.ID
	}
	setUserContext(userID, identity.Email)
	return ctx
}

// applyIdentityToGoalHandler resolves the calling user and, if valid, passes their
// UUID to a handler's SetUserID callback. Mirrors the team-handler identity pattern.
func (s *Server) applyIdentityToGoalHandler(ctx context.Context, req *mcp.CallToolRequest, setUserID func(pgtype.UUID)) context.Context {
	if s.authorResolver == nil {
		return ctx
	}
	if req != nil && req.Extra != nil && authorizationHeaderFromContext(ctx) == "" {
		if authHeader := req.Extra.Header.Get("Authorization"); authHeader != "" {
			ctx = contextWithAuthorizationHeader(ctx, authHeader)
		}
	}
	identity := s.authorResolver.Resolve(ctx, s.userID, s.userName)
	if identity != nil && identity.User.ID.Valid {
		setUserID(identity.User.ID)
	}
	return ctx
}

// SetUserContext sets the user context for "my accounts" queries
func (s *Server) SetUserContext(userID, userName string) {
	s.userID = userID
	s.userName = userName
}

// SetScope sets account scope for filtered queries
func (s *Server) SetScope(accountIDs []string) {
	s.accountIDs = accountIDs
}

// Queries returns the database queries interface for tool handlers
func (s *Server) Queries() db.Querier {
	return s.queries
}

// Pool returns the database connection pool
func (s *Server) Pool() *pgxpool.Pool {
	return s.pool
}

// EmbeddingClient returns the embedding service for semantic search
func (s *Server) EmbeddingClient() EmbeddingService {
	return s.embeddingClient
}

// Logger returns the server's logger
func (s *Server) Logger() *slog.Logger {
	return s.logger
}

// MCPServer returns the underlying MCP server instance
func (s *Server) MCPServer() *mcp.Server {
	return s.mcpServer
}

// ServeStdio starts the MCP server using stdio transport
// This is the primary mode for development and agent integration
func (s *Server) ServeStdio(ctx context.Context) error {
	s.logger.Info("starting MCP server", "transport", "stdio", "name", ServerName, "version", ServerVersion)

	// Register tools before serving
	if err := s.RegisterTools(); err != nil {
		return fmt.Errorf("registering tools: %w", err)
	}

	// Run with stdio transport
	// The mcp-go SDK's Run() exits after each session, so we loop to handle
	// multiple sessions (required for agentgateway which keeps the process alive)
	for {
		select {
		case <-ctx.Done():
			s.logger.Info("context canceled, stopping stdio server")
			return ctx.Err()
		default:
			s.logger.Info("server run start")
			if err := s.mcpServer.Run(ctx, &mcp.StdioTransport{}); err != nil {
				// Context cancellation is expected on shutdown
				if ctx.Err() != nil {
					return nil
				}
				s.logger.Error("server run error", "error", err)
				return err
			}
			s.logger.Info("server session ended, waiting for next session")
		}
	}
}

// ServeHTTP starts the MCP server using HTTP/SSE transport
// This mode is used for Kubernetes deployment where the server runs as a service
func (s *Server) ServeHTTP(ctx context.Context, addr string) error {
	s.logger.Info("starting MCP server", "transport", "http", "addr", addr, "name", ServerName, "version", ServerVersion)

	// Register tools before serving
	if err := s.RegisterTools(); err != nil {
		return fmt.Errorf("registering tools: %w", err)
	}

	server := &http.Server{
		Addr:    addr,
		Handler: s.newHTTPMux(),
	}

	// Handle graceful shutdown
	go func() {
		<-ctx.Done()
		s.logger.Info("shutting down HTTP server")
		server.Shutdown(context.Background())
	}()

	s.logger.Info("HTTP server listening", "addr", addr)
	if err := server.ListenAndServe(); err != http.ErrServerClosed {
		return fmt.Errorf("HTTP server error: %w", err)
	}
	return nil
}

func (s *Server) newHTTPMux() *http.ServeMux {
	// Streamable HTTP is the primary public MCP endpoint used by Claude/Desktop clients.
	streamableHandler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return s.mcpServer
	}, nil)

	// SSE remains available for internal/legacy integrations.
	sseHandler := mcp.NewSSEHandler(func(r *http.Request) *mcp.Server {
		return s.mcpServer
	}, nil)

	mux := http.NewServeMux()

	// Health check endpoint for Kubernetes probes.
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		health := CheckHealth(r.Context(), s.pool)
		w.Header().Set("Content-Type", "application/json")
		if !health.Connected {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		json.NewEncoder(w).Encode(health)
	})

	// Current public MCP transport endpoint.
	authAwareStreamableHandler := withAuthorizationContext(streamableHandler)
	mux.Handle("/mcp/", authAwareStreamableHandler)
	mux.Handle("/mcp", authAwareStreamableHandler)

	// Legacy SSE endpoint kept for the existing kagent RemoteMCPServer config.
	authAwareSSEHandler := withAuthorizationContext(sseHandler)
	mux.Handle("/sse/", http.StripPrefix("/sse", authAwareSSEHandler))
	mux.Handle("/sse", authAwareSSEHandler)

	// Root remains available for compatibility and local debugging.
	mux.Handle("/", authAwareSSEHandler)

	return mux
}

// Close gracefully shuts down the server
func (s *Server) Close() error {
	s.logger.Info("shutting down MCP server")
	// Pool cleanup is handled by the caller (main.go)
	return nil
}
