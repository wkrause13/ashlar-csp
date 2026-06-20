package ai

import "encoding/json"

// InsightsTools returns the tool definitions for the Global AI Portfolio Insights
func InsightsTools() []Tool {
	return []Tool{
		{
			Name:        "get_portfolio_stats",
			Description: "Get statistics about the user's portfolio including total account count, total ARR, and health distribution (at_risk, needs_attention, healthy counts with ARR for each). Use this to answer questions about portfolio overview, health summary, or account counts.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {},
				"required": []
			}`),
		},
		{
			Name:        "filter_accounts",
			Description: "Filter accounts by various criteria including health status (at_risk, needs_attention, healthy), ARR in dollars, renewal dates, activity recency, CSM ownership, territory/region, and products. Use for queries like 'show Sarah's accounts', 'my accounts', 'EMEA accounts', 'at-risk accounts over $100K ARR', 'accounts renewing in 30 days', 'unassigned accounts', 'silent accounts with no activity in 3 weeks', or 'accounts using Gloo Gateway'. Combine multiple filters for targeted cohorts. Health status accepts single value or array.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"health_status": {
						"description": "Filter by health status (single value or array). Values: 'at_risk', 'needs_attention', or 'healthy'",
						"oneOf": [
							{
								"type": "string",
								"enum": ["at_risk", "needs_attention", "healthy"]
							},
							{
								"type": "array",
								"items": {
									"type": "string",
									"enum": ["at_risk", "needs_attention", "healthy"]
								}
							}
						]
					},
					"arr_min": {
						"type": "number",
						"description": "Minimum ARR in dollars (inclusive)"
					},
					"arr_max": {
						"type": "number",
						"description": "Maximum ARR in dollars (inclusive)"
					},
					"renewal_days": {
						"type": "integer",
						"description": "Filter accounts renewing within N days from today"
					},
					"renewal_start": {
						"type": "string",
						"format": "date",
						"description": "Start of renewal date range (ISO date format YYYY-MM-DD)"
					},
					"renewal_end": {
						"type": "string",
						"format": "date",
						"description": "End of renewal date range (ISO date format YYYY-MM-DD)"
					},
					"inactive_days": {
						"type": "integer",
						"description": "Filter accounts with no interaction in the last N days"
					},
					"csm_owner": {
						"type": "string",
						"description": "Filter by CSM owner name (supports partial matching, e.g., 'Sarah' matches 'Sarah Chen')"
					},
					"is_my_accounts": {
						"type": "boolean",
						"description": "Filter to show only the current user's accounts. Set to true for 'my accounts' queries."
					},
					"region": {
						"type": "string",
						"description": "Filter by region/territory_region (e.g., 'EMEA', 'AMER', 'APAC')"
					},
					"territory": {
						"type": "string",
						"description": "Filter by territory name or region with fuzzy matching (e.g., 'West Coast', 'Enterprise East')"
					},
					"unassigned_only": {
						"type": "boolean",
						"description": "Filter to show only accounts without a CSM owner assigned"
					},
					"products": {
						"type": "array",
						"items": { "type": "string" },
						"description": "Filter by products in production (partial match, case-insensitive). Examples: ['Gloo Gateway', 'Gloo Mesh']"
					},
					"limit": {
						"type": "integer",
						"default": 100,
						"description": "Maximum results to return"
					},
					"display_results": {
						"type": "boolean",
						"default": true,
						"description": "Whether to display the accounts table widget. Set to false for follow-up questions about specific accounts where showing a list is not helpful (e.g., 'tell me more about TomTom'). Default is true."
					}
				},
				"required": []
			}`),
		},
		{
			Name:        "search_portfolio_interactions",
			Description: "Search for accounts that mentioned specific topics across all interactions (emails, calls, tickets, meetings). Uses semantic search (vector similarity) to find conceptually related content, not just keyword matches. Use this for questions like 'which accounts mentioned X?', 'find accounts discussing Y', or 'who talked about Z?'. Returns accounts ranked by relevance with snippets showing matching content.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"query": {
						"type": "string",
						"description": "The topic or concept to search for across interactions. Can be a word, phrase, or concept (e.g., 'pricing concerns', 'agentgateway', 'competitor mentions')"
					},
					"days_ago": {
						"type": "integer",
						"description": "Optional: Only consider interactions from the last N days."
					},
					"start_date": {
						"type": "string",
						"format": "date",
						"description": "Optional: Start date (YYYY-MM-DD) for limiting interactions."
					},
					"end_date": {
						"type": "string",
						"format": "date",
						"description": "Optional: End date (YYYY-MM-DD) for limiting interactions."
					},
					"interaction_types": {
						"type": "array",
						"items": { "type": "string" },
						"description": "Optional: Filter to specific interaction types. Values: 'gmail_email', 'gong_call', 'zendesk_comment', 'calendar_event'. Omit for all types."
					},
					"source_types": {
						"type": "array",
						"items": { "type": "string" },
						"description": "Alias for interaction_types. Optional: Filter to specific interaction types."
					},
					"limit": {
						"type": "integer",
						"default": 20,
						"description": "Maximum number of accounts to return (default 20, max 50)"
					},
					"display_results": {
						"type": "boolean",
						"default": true,
						"description": "Whether to display the accounts table widget. Set to false for follow-up questions about specific accounts where showing a list is not helpful. Default is true."
					}
				},
				"required": ["query"]
			}`),
		},
		{
			Name:        "select_accounts",
			Description: "Select a curated subset of accounts from the most recent semantic search results. Use this to show only the accounts that truly match the user's query after reviewing search_portfolio_interactions output. Pass an empty array when none of the recent search results are truly relevant.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"account_ids": {
						"type": "array",
						"items": { "type": "string" },
						"description": "Account IDs to include in the results table, chosen from the most recent semantic search."
					},
					"reason": {
						"type": "string",
						"description": "Optional short note explaining why these accounts were selected."
					}
				},
				"required": ["account_ids"]
			}`),
		},
		{
			Name:        "get_account_details",
			Description: "Get detailed information about specific accounts including company profile, open issues, recent interactions (last 5 with titles/dates), top 3 contacts by engagement, and sentiment summary (30-day average + trend). Use this for follow-up questions about specific accounts like 'tell me more about Acme', 'what's going on with TomTom', or 'summarize the situation at Company X'. Only call for 1-5 accounts max.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"account_ids": {
						"type": "array",
						"items": { "type": "string" },
						"description": "Account IDs to get detailed information for. Maximum 5 accounts.",
						"maxItems": 5
					}
				},
				"required": ["account_ids"]
			}`),
		},
		{
			Name:        "get_negative_interactions",
			Description: "Find interactions with negative sentiment across accounts that may require attention. Use this for questions like 'were there any negative interactions this week?', 'show me unhappy customers', 'any concerning conversations?', or 'interactions that need attention'. Returns interactions sorted by sentiment (most negative first) with account context, sentiment scores, and key quotes.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"days_ago": {
						"type": "integer",
						"description": "Find negative interactions from the last N days. Common values: 7 (week), 14 (two weeks), 30 (month). If not specified, defaults to 7 days."
					},
					"start_date": {
						"type": "string",
						"format": "date",
						"description": "Optional: Start date for the search range (YYYY-MM-DD). Use with end_date for custom ranges."
					},
					"end_date": {
						"type": "string",
						"format": "date",
						"description": "Optional: End date for the search range (YYYY-MM-DD)."
					},
					"is_my_accounts": {
						"type": "boolean",
						"description": "Filter to only show negative interactions from the current user's accounts."
					},
					"limit": {
						"type": "integer",
						"default": 20,
						"description": "Maximum interactions to return (default 20, max 50)"
					}
				},
				"required": []
			}`),
		},
	}
}
