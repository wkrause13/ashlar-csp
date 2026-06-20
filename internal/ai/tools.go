package ai

import "encoding/json"

// Tool represents a Claude tool definition
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
}

// ToolResult represents the result of a tool execution
type ToolResult struct {
	ToolUseID string `json:"tool_use_id"`
	Content   string `json:"content"`
	IsError   bool   `json:"is_error,omitempty"`
}

// CSMTools returns the tool definitions for the CSM assistant
func CSMTools() []Tool {
	return []Tool{
		{
			Name:        "get_account_info",
			Description: "Get detailed information about the current account/company including ARR, production status, lifecycle phase, owners, products, next renewal date, and other key metrics. Use this to answer questions about account details, ownership, status, or configuration.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {},
				"required": []
			}`),
		},
		{
			Name:        "get_recent_activity",
			Description: "Get a chronological timeline of recent interactions with this account (calls, emails, meetings, tickets, notes). Use this to quickly understand what's been happening without needing a specific search query. Ideal for account prep before calls.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"source_types": {
						"type": "array",
						"items": {
							"type": "string",
							"enum": ["gong_call", "gmail_email", "calendar_event", "zendesk_comment", "activity_log"]
						},
						"description": "Optional: filter by specific interaction types"
					},
					"limit": {
						"type": "integer",
						"description": "Maximum number of interactions to return (default: 15, max: 30)",
						"default": 15
					}
				},
				"required": []
			}`),
		},
		{
			Name:        "search_interactions",
			Description: "Search through customer interactions including emails, calls, meetings, and support tickets using semantic search. Use this to find specific conversations, topics, or historical context about customer communications.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"query": {
						"type": "string",
						"description": "The search query to find relevant interactions. Be specific about what you're looking for."
					},
					"source_types": {
						"type": "array",
						"items": {
							"type": "string",
							"enum": ["gong_call", "gmail_email", "calendar_event", "zendesk_comment", "activity_log"]
						},
						"description": "Optional: filter by specific interaction types"
					},
					"limit": {
						"type": "integer",
						"description": "Maximum number of results to return (default: 10, max: 20)",
						"default": 10
					}
				},
				"required": ["query"]
			}`),
		},
		{
			Name:        "get_conversation_details",
			Description: "Get the full details of a specific interaction including complete email threads, full call transcripts, all ticket comments, or meeting notes. Use this after finding something via search or recent activity to dive deeper.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"source_type": {
						"type": "string",
						"enum": ["gmail_email", "zendesk_ticket", "gong_call", "calendar_event", "activity_log"],
						"description": "The type of interaction to retrieve"
					},
					"record_id": {
						"type": "string",
						"description": "The unique ID of the record to retrieve"
					}
				},
				"required": ["source_type", "record_id"]
			}`),
		},
		{
			Name:        "get_contacts",
			Description: "Get the list of contacts associated with this account, including their activity counts (calls, emails, meetings). Use this to understand who the key stakeholders are and their engagement levels.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"limit": {
						"type": "integer",
						"description": "Maximum number of contacts to return (default: 20)",
						"default": 20
					}
				},
				"required": []
			}`),
		},
		{
			Name:        "get_open_issues",
			Description: "Get all open issues for this account from both Zendesk (support tickets) and GitHub (technical issues/feature requests). Returns a unified view sorted by priority. Use this to understand current problems and blockers.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"limit": {
						"type": "integer",
						"description": "Maximum number of issues to return (default: 20)",
						"default": 20
					},
					"include_closed": {
						"type": "boolean",
						"description": "Whether to include resolved/closed issues (default: false)",
						"default": false
					}
				},
				"required": []
			}`),
		},
		{
			Name:        "get_tasks",
			Description: "Get the list of tasks associated with this account, including their status, priority, due dates, and assignees. Use this to understand pending work and action items.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"include_completed": {
						"type": "boolean",
						"description": "Whether to include completed tasks (default: false)",
						"default": false
					},
					"limit": {
						"type": "integer",
						"description": "Maximum number of tasks to return (default: 20)",
						"default": 20
					}
				},
				"required": []
			}`),
		},
		{
			Name:        "list_account_goals",
			Description: "Get the account goals for this customer, including current status, owners, dates, and linked tasks. Use this to understand the current success plan and how work is tied to goals.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"include_completed": {
						"type": "boolean",
						"description": "Whether to include completed goals (default: false)",
						"default": false
					}
				},
				"required": []
			}`),
		},
		{
			Name:        "create_account_goal",
			Description: "Create a new goal for this account. Use this only when the user explicitly asks to add or create a goal for the current customer.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"title": {
						"type": "string",
						"description": "Goal title"
					},
					"description": {
						"type": "string",
						"description": "Optional goal description"
					},
					"goal_statement": {
						"type": "string",
						"description": "Optional outcome-oriented goal statement specific to the account"
					},
					"why_this_matters": {
						"type": "string",
						"description": "Optional customer success rationale explaining why this goal matters"
					},
					"evidence_summary": {
						"type": "string",
						"description": "Optional short summary of account evidence supporting the goal"
					},
					"success_indicators": {
						"type": "array",
						"items": { "type": "string" },
						"description": "Optional indicators the CSM can use to assess progress"
					},
					"priority": {
						"type": "string",
						"enum": ["low", "medium", "high"],
						"description": "Optional priority for this goal (default: medium)"
					},
					"status": {
						"type": "string",
						"enum": ["on_track", "at_risk", "off_track", "complete"],
						"description": "Optional goal status (default: on_track)"
					},
					"owner_user_id": {
						"type": "string",
						"description": "Optional owner user ID. If omitted, defaults to the authenticated user."
					},
					"start_date": {
						"type": "string",
						"description": "Optional start date in YYYY-MM-DD format"
					},
					"target_date": {
						"type": "string",
						"description": "Optional target date in YYYY-MM-DD format"
					}
				},
				"required": ["title"]
			}`),
		},
		{
			Name:        "attribute_goal_activity",
			Description: "Link an account activity item to one or more account goals with a short rationale. Use this only when the user explicitly asks to attribute or link specific activity to goals.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"source_type": {
						"type": "string",
						"enum": ["activity_log", "gmail_email", "calendar_event", "gong_call", "zendesk_ticket"],
						"description": "The type of activity to attribute"
					},
					"source_record_id": {
						"type": "string",
						"description": "The activity record ID. Required for activity_log, calendar_event, gong_call, and zendesk_ticket. Do not use for gmail_email threads."
					},
					"conversation_key": {
						"type": "string",
						"description": "The email thread/conversation key. Required only for gmail_email."
					},
					"goal_attributions": {
						"type": "array",
						"description": "Goals to link to the activity, with rationale for each attribution",
						"items": {
							"type": "object",
							"properties": {
								"goal_id": {
									"type": "string",
									"description": "Goal ID to attribute the activity to"
								},
								"rationale": {
									"type": "string",
									"description": "Short evidence-grounded reason why this activity relates to the goal"
								},
								"evidence_strength": {
									"type": "string",
									"enum": ["low", "medium", "high"],
									"description": "Optional confidence level for this attribution (default: medium)"
								}
							},
							"required": ["goal_id"]
						}
					}
				},
				"required": ["source_type", "goal_attributions"]
			}`),
		},
		{
			Name:        "get_opportunities",
			Description: "Get the full commercial pipeline for this account including all opportunities with their stages, amounts, close dates, and line items (products). Use this for detailed commercial context beyond just renewal dates.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"include_closed": {
						"type": "boolean",
						"description": "Whether to include closed won/lost opportunities (default: false)",
						"default": false
					},
					"limit": {
						"type": "integer",
						"description": "Maximum number of opportunities to return (default: 10)",
						"default": 10
					}
				},
				"required": []
			}`),
		},
		{
			Name:        "get_sentiment_trends",
			Description: "Get customer sentiment trends over time for this account, including average sentiment scores, positive/negative/neutral ratios, and the top negative interactions (drivers) that may need attention. Use this to understand customer satisfaction trends and identify potential issues.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"window_days": {
						"type": "integer",
						"description": "Number of days to analyze (default: 90, max: 365)",
						"default": 90
					},
					"granularity": {
						"type": "string",
						"enum": ["day", "week", "month"],
						"description": "Time bucket granularity for the trend data (default: week)",
						"default": "week"
					},
					"include_drivers": {
						"type": "boolean",
						"description": "Whether to include top negative interactions that drove sentiment down (default: true)",
						"default": true
					},
					"drivers_limit": {
						"type": "integer",
						"description": "Maximum number of negative drivers to return (default: 5, max: 10)",
						"default": 5
					}
				},
				"required": []
			}`),
		},
		{
			Name:        "get_architecture_doc",
			Description: "Get the account's architecture documentation which contains detailed information about the customer's technical setup, use cases, key players, and deployment architecture. Use this when you need a richer understanding of the customer's environment, technical context, or business use cases. IMPORTANT: Consider the document's date when interpreting content - items like todos, planned work, and product versions may be stale, while use cases and key stakeholder information should remain accurate.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {},
				"required": []
			}`),
		},
	}
}

// ReproductionTools returns tool definitions for reproduction/investigation capabilities.
// These match the tools exposed by the reproduction MCP server.
func ReproductionTools() []Tool {
	return []Tool{
		{
			Name:        "list_playbooks",
			Description: "List available reproduction playbooks for Solo.io products. Optionally filter by product. Use this first to discover what scenarios can be reproduced and what product versions are cached.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"product": {
						"type": "string",
						"description": "Filter playbooks by product name (e.g., gloo-gateway, istio)"
					}
				}
			}`),
		},
		{
			Name:        "reproduce_issue",
			Description: "Start a reproduction of a customer issue in a kind cluster. Returns a job ID to track progress. Always call list_playbooks first to find matching playbooks and available versions.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"product": {
						"type": "string",
						"description": "Solo.io product name (e.g., gloo-gateway, istio, gloo-mesh)"
					},
					"version": {
						"type": "string",
						"description": "Product version to install (e.g., 1.17.0, 2.0.0)"
					},
					"playbook_id": {
						"type": "string",
						"description": "Optional playbook ID to use for setup (e.g., istio/traffic-management)"
					},
					"description": {
						"type": "string",
						"description": "Description of the issue to reproduce"
					},
					"custom_steps": {
						"type": "array",
						"items": {"type": "string"},
						"description": "Optional custom commands to execute after playbook setup"
					},
					"timeout_minutes": {
						"type": "integer",
						"description": "Optional timeout in minutes (default: 10, max: 30)"
					}
				},
				"required": ["product", "version", "description"]
			}`),
		},
		{
			Name:        "get_results",
			Description: "Get the current status and results of a reproduction job. Use this to poll for completion after calling reproduce_issue.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"job_id": {
						"type": "string",
						"description": "The job ID returned by reproduce_issue"
					}
				},
				"required": ["job_id"]
			}`),
		},
		{
			Name:        "query_environment",
			Description: "Run a command against an active reproduction environment to inspect state, view logs, or test connectivity.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"job_id": {
						"type": "string",
						"description": "The job ID of the reproduction environment"
					},
					"action": {
						"type": "string",
						"enum": ["exec", "logs", "get", "curl"],
						"description": "The type of command to run: exec (kubectl exec), logs (kubectl logs), get (kubectl get), curl (curl a URL)"
					},
					"target": {
						"type": "string",
						"description": "The target for the command (e.g., pod name, resource type, URL)"
					},
					"args": {
						"type": "string",
						"description": "Optional additional arguments for the command"
					}
				},
				"required": ["job_id", "action", "target"]
			}`),
		},
		{
			Name:        "manage_environment",
			Description: "Extend or teardown a reproduction environment. Use extend to add 2 hours of lifetime, or teardown to delete the cluster.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"job_id": {
						"type": "string",
						"description": "The job ID of the reproduction environment"
					},
					"action": {
						"type": "string",
						"enum": ["extend", "teardown"],
						"description": "Action to perform: extend (add 2 hours) or teardown (delete the cluster)"
					}
				},
				"required": ["job_id", "action"]
			}`),
		},
	}
}
