package api

import "time"

// InsightsStreamRequest is the request body for POST /api/ai/insights/stream
type InsightsStreamRequest struct {
	Message   string                        `json:"message"`
	History   []InsightsConversationMessage `json:"history,omitempty"`
	ContextID string                        `json:"context_id,omitempty"` // A2A session ID for multi-turn conversations
	// Filter context from page-level filters
	ViewID string `json:"view_id,omitempty"` // Saved view ID to filter by
	Days   int    `json:"days,omitempty"`    // Preset time window (7, 30, 60, 90, 120)
	Start  string `json:"start,omitempty"`   // Custom range start (YYYY-MM-DD)
	End    string `json:"end,omitempty"`     // Custom range end (YYYY-MM-DD)
}

// InsightsConversationMessage represents a message in the conversation history
type InsightsConversationMessage struct {
	Role    string `json:"role"` // "user" or "assistant"
	Content string `json:"content"`
}

// InsightsFilterContext holds resolved filter state for AI tool execution.
// Populated from view config and time parameters in the request.
type InsightsFilterContext struct {
	// AccountIDs restricts queries to these accounts (nil = all accounts)
	AccountIDs []string
	// StartTime filters interactions to those occurring after this time (nil = no start bound)
	StartTime *time.Time
	// EndTime filters interactions to those occurring before this time (nil = no end bound)
	EndTime *time.Time
	// ViewName is the human-readable name of the view for display (empty if no view)
	ViewName string
	// TimeDescription describes the time filter for display (e.g., "last 30 days")
	TimeDescription string
}

// HasAccountFilter returns true if the filter restricts to specific accounts
func (f *InsightsFilterContext) HasAccountFilter() bool {
	return f != nil && f.AccountIDs != nil
}

// HasTimeFilter returns true if the filter has a time range constraint
func (f *InsightsFilterContext) HasTimeFilter() bool {
	return f.StartTime != nil || f.EndTime != nil
}

// Description returns a human-readable description of active filters
func (f *InsightsFilterContext) Description() string {
	parts := []string{}
	if f.ViewName != "" {
		parts = append(parts, f.ViewName)
	}
	if f.TimeDescription != "" {
		parts = append(parts, f.TimeDescription)
	}
	if len(parts) == 0 {
		return ""
	}
	return "Viewing " + joinWithAnd(parts)
}

func joinWithAnd(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return parts[0] + " (" + parts[1] + ")"
}

// InsightsStreamAccount represents an account in the stream response
type InsightsStreamAccount struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	ARR                float64  `json:"arr,omitempty"`
	Health             string   `json:"health,omitempty"`             // "healthy", "needs_attention", "at_risk"
	RenewalDate        string   `json:"renewalDate,omitempty"`        // ISO date string
	MatchContext       string   `json:"matchContext,omitempty"`       // Human-readable filter description
	MatchCount         int      `json:"matchCount,omitempty"`         // Number of matching interactions (semantic search)
	TopSnippets        []string `json:"topSnippets,omitempty"`        // Contextual snippets from interactions (semantic search)
	MatchInteractionID string   `json:"matchInteractionId,omitempty"` // Interaction ID for top semantic match
	MatchSourceType    string   `json:"matchSourceType,omitempty"`    // Source type for top semantic match
	MatchStartMs       int64    `json:"matchStartMs,omitempty"`       // Start time in ms for call highlight
	ProductsOwned      []string `json:"productsOwned,omitempty"`      // Asset family names for the account
}
