package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// handleInsightsStreamKagent delegates the insights stream request to a kagent agent
// via the A2A message/stream protocol, streaming tool call events in real-time
// and translating the response to SSE events matching the built-in handler protocol.
func (s *Server) handleInsightsStreamKagent(w http.ResponseWriter, r *http.Request, req InsightsStreamRequest) {
	ctx := r.Context()

	// Setup SSE writer
	sse, err := NewSSEWriter(w)
	if err != nil {
		s.logger.Error("SSE not supported", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Streaming not supported")
		return
	}

	// Get authenticated user
	user := getUserFromContext(ctx)

	// Resolve page-level filters (view, time range) - same as built-in
	filters, err := s.resolveInsightsFilters(ctx, req)
	if err != nil {
		s.logger.Warn("failed to resolve insights filters for kagent", "error", err)
		filters = nil
	}

	// Send thinking status
	if err := sse.SendEvent(SSEEvent{Type: "status", Status: "thinking"}); err != nil {
		s.logger.Error("failed to send thinking event", "error", err)
		return
	}

	// Build kagent request
	kagentReq := KagentRequest{
		Message:   req.Message,
		History:   req.History,
		ContextID: req.ContextID,
	}
	if user != nil {
		kagentReq.UserID = user.Email
		kagentReq.UserName = user.Name
	}
	if filters != nil {
		kagentReq.FilterContext = &KagentFilterContext{
			ViewName:        filters.ViewName,
			AccountIDs:      filters.AccountIDs,
			TimeDescription: filters.TimeDescription,
		}
		if filters.StartTime != nil {
			kagentReq.FilterContext.StartTime = filters.StartTime.Format(time.RFC3339)
		}
		if filters.EndTime != nil {
			kagentReq.FilterContext.EndTime = filters.EndTime.Format(time.RFC3339)
		}
	}

	// Invoke kagent agent with streaming and timeout
	invokeCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()

	contentStreamed := false
	kagentResp, err := s.kagentClient.InvokeStream(invokeCtx, kagentReq, func(event KagentStreamEvent) {
		switch event.Type {
		case "tool_call":
			if event.ToolName != "" {
				sse.SendEvent(SSEEvent{Type: "status", Status: "calling_tool", Tool: event.ToolName})
			}
		case "tool_result":
			if event.ToolName != "" {
				sse.SendEvent(SSEEvent{Type: "status", Status: "tool_complete", Tool: event.ToolName})
			}

			// Extract accounts from tool result data for table widget display.
			// NOTE: we send "thinking" AFTER account extraction so the accounts
			// SSE event arrives while status is still "tool_complete".
			// Skip search_portfolio_interactions — the agent should call
			// select_accounts to curate results (same as embedded handler).
			if event.ToolName != "search_portfolio_interactions" && event.Data != nil {
				if accounts := extractAccountsFromA2AToolResult(event.Data); accounts != nil {
					s.logger.Info("sending accounts SSE event", "count", len(accounts))
					accountsJSON, err := json.Marshal(accounts)
					if err == nil {
						sse.SendEvent(SSEEvent{
							Type:    "accounts",
							Content: string(accountsJSON),
						})
					}
				}
			}

			// Reset to thinking so the UI doesn't stay on "Complete" while the
			// agent continues processing (e.g. generating the response text).
			sse.SendEvent(SSEEvent{Type: "status", Status: "thinking"})
		case "content":
			// Stream response text as it arrives from artifact-update events
			if event.Content != "" {
				sse.SendEvent(SSEEvent{Type: "response", Content: event.Content})
				contentStreamed = true
			}
		}
	})
	if err != nil {
		s.logger.Error("kagent invocation failed", "error", err, "agent", s.kagentClient.agentName)
		sse.SendStructuredError("AI assistant is temporarily unavailable. Please try again.", ErrorCodeAI)
		return
	}

	// Check for error in response
	if kagentResp.Error != "" {
		s.logger.Error("kagent returned error", "error", kagentResp.Error, "agent", s.kagentClient.agentName)
		sse.SendStructuredError(kagentResp.Error, ErrorCodeAI)
		return
	}

	// Send final response only if content wasn't already streamed via artifact events
	if !contentStreamed && kagentResp.Content != "" {
		if err := sse.SendEvent(SSEEvent{
			Type:    "response",
			Content: kagentResp.Content,
		}); err != nil {
			s.logger.Error("failed to send response event", "error", err)
			return
		}
	}

	// Send session event with contextId so the frontend can reuse it for multi-turn
	if kagentResp.ContextID != "" {
		sse.SendEvent(SSEEvent{Type: "session", ContextID: kagentResp.ContextID})
	}

	s.logger.Info("kagent insights stream completed",
		"agent", s.kagentClient.agentName,
		"context_id", kagentResp.ContextID,
		"message_length", len(req.Message))
}

// extractAccountsFromA2AToolResult extracts account data from an A2A function
// response payload. Kagent passes the raw MCP CallToolResult format:
//
//	{"content": [{"type": "text", "text": "{\"accounts\":[...]}"}], "isError": false, "structuredContent": {...}}
//
// The accounts JSON is inside content[0].text or in structuredContent.
func extractAccountsFromA2AToolResult(data map[string]any) []InsightsStreamAccount {
	// Try to get the tool output from the MCP CallToolResult format
	toolOutput := extractToolOutputFromMCPResult(data)
	if toolOutput == nil {
		return nil
	}

	accountsRaw, ok := toolOutput["accounts"]
	if !ok {
		return nil
	}

	accountsSlice, ok := accountsRaw.([]any)
	if !ok {
		return nil
	}

	accounts := make([]InsightsStreamAccount, 0, len(accountsSlice))
	for _, item := range accountsSlice {
		accountMap, ok := item.(map[string]any)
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
		if topSnippets, ok := accountMap["topSnippets"].([]any); ok {
			snippets := make([]string, 0, len(topSnippets))
			for _, snippet := range topSnippets {
				if s, ok := snippet.(string); ok {
					snippets = append(snippets, s)
				}
			}
			if len(snippets) > 0 {
				account.TopSnippets = snippets
			}
		} else if snippet, ok := accountMap["snippet"].(string); ok && snippet != "" {
			// MCP SearchResult uses "snippet" (singular); map to topSnippets array
			account.TopSnippets = []string{snippet}
		}
		if matchInteractionID, ok := accountMap["matchInteractionId"].(string); ok {
			account.MatchInteractionID = matchInteractionID
		}
		if matchSourceType, ok := accountMap["matchSourceType"].(string); ok {
			account.MatchSourceType = matchSourceType
		} else if sourceType, ok := accountMap["sourceType"].(string); ok {
			// MCP SearchResult uses formatted "sourceType" (e.g. "call", "email").
			// The frontend needs the raw DB value (e.g. "gong_call", "gmail_email").
			account.MatchSourceType = unfmtSourceType(sourceType)
		}
		if matchStartMs, ok := accountMap["matchStartMs"].(float64); ok {
			account.MatchStartMs = int64(matchStartMs)
		}
		if productsOwned, ok := accountMap["productsOwned"].([]any); ok {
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

		if account.ID != "" && account.Name != "" {
			accounts = append(accounts, account)
		}
	}

	if len(accounts) == 0 {
		return nil
	}

	return accounts
}

// extractToolOutputFromMCPResult extracts the actual tool output from the MCP
// CallToolResult format that kagent passes through in A2A function_response parts.
//
// The MCP SDK wraps tool handler output as:
//
//	{"content": [{"type": "text", "text": "{\"accounts\":[...]}"}], "isError": false, "structuredContent": {...}}
//
// This function extracts the parsed JSON from content[0].text or structuredContent.
func extractToolOutputFromMCPResult(data map[string]any) map[string]any {
	// Check if data is already the tool output (has "accounts" key directly).
	// This happens when extractFunctionResponseData unwraps the response field.
	if _, ok := data["accounts"]; ok {
		return data
	}

	// Try structuredContent first — it may contain the parsed output directly
	if sc, ok := data["structuredContent"].(map[string]any); ok && len(sc) > 0 {
		return sc
	}

	// Try content array — MCP SDK puts JSON in content[0].text
	contentRaw, ok := data["content"]
	if !ok {
		return nil
	}

	contentSlice, ok := contentRaw.([]any)
	if !ok || len(contentSlice) == 0 {
		return nil
	}

	// Find the first text content item
	for _, item := range contentSlice {
		contentItem, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if contentItem["type"] != "text" {
			continue
		}
		textStr, ok := contentItem["text"].(string)
		if !ok || textStr == "" {
			continue
		}
		// Parse the JSON string into a map
		var parsed map[string]any
		if err := json.Unmarshal([]byte(textStr), &parsed); err != nil {
			continue
		}
		return parsed
	}

	return nil
}

// unfmtSourceType reverses the MCP formatSourceType mapping, converting
// human-readable names back to raw DB source types that the frontend expects.
func unfmtSourceType(formatted string) string {
	switch formatted {
	case "email":
		return "gmail_email"
	case "call":
		return "gong_call"
	case "ticket":
		return "zendesk_comment"
	case "meeting":
		return "calendar_event"
	default:
		return formatted
	}
}
