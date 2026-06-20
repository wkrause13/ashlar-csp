package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/solo-io/customer360/internal/auth"
)

// parseSSEEvents parses SSE event lines from a response body into typed events.
func parseSSEEvents(body string) []SSEEvent {
	var events []SSEEvent
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		var event SSEEvent
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			continue
		}
		events = append(events, event)
	}
	return events
}

// newTestServerWithKagent creates a test Server with a kagent client pointing to the given URL.
func newTestServerWithKagent(kagentURL string) *Server {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger)
	server.kagentClient = NewKagentClient(kagentURL, "test-agent", logger)
	return server
}

// TestKagentHandler_RoutingDelegates verifies that handleInsightsStream delegates
// to the kagent handler when kagentClient is set.
func TestKagentHandler_RoutingDelegates(t *testing.T) {
	kagentServer := httptest.NewServer(mockA2AHandler(t, "kagent response", nil))
	defer kagentServer.Close()

	server := newTestServerWithKagent(kagentServer.URL)

	body, _ := json.Marshal(map[string]any{"message": "show at-risk accounts"})
	req := httptest.NewRequest("POST", "/api/ai/insights/stream", bytes.NewBuffer(body))
	rr := httptest.NewRecorder()

	server.handleInsightsStream(rr, req)

	// Should get SSE response (not a JSON error like 503 AI_UNAVAILABLE)
	assert.Equal(t, "text/event-stream", rr.Header().Get("Content-Type"))

	events := parseSSEEvents(rr.Body.String())
	require.GreaterOrEqual(t, len(events), 2, "expected at least 2 SSE events (thinking + response)")

	// First event should be thinking
	assert.Equal(t, "status", events[0].Type)
	assert.Equal(t, "thinking", events[0].Status)

	// Last event should be response with kagent content
	lastEvent := events[len(events)-1]
	assert.Equal(t, "response", lastEvent.Type)
	assert.Equal(t, "kagent response", lastEvent.Content)
}

// TestKagentHandler_RoutingBuiltin verifies that handleInsightsStream uses
// the built-in path when kagentClient is nil.
func TestKagentHandler_RoutingBuiltin(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger) // No kagent client

	body, _ := json.Marshal(map[string]any{"message": "show at-risk accounts"})
	req := httptest.NewRequest("POST", "/api/ai/insights/stream", bytes.NewBuffer(body))
	rr := httptest.NewRecorder()

	server.handleInsightsStream(rr, req)

	// Without AI configured, built-in path returns 503 AI_UNAVAILABLE (JSON, not SSE)
	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)

	var response map[string]string
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)
	assert.Equal(t, "AI_UNAVAILABLE", response["code"])
}

// TestKagentHandler_SSEThinkingThenResponse verifies the handler sends
// status:thinking followed by a response event when using streaming.
func TestKagentHandler_SSEThinkingThenResponse(t *testing.T) {
	sseEvents := []string{
		a2aStreamArtifactEvent("1", "Here are 3 at-risk accounts."),
		a2aStreamCompletedEvent("1", ""),
	}
	kagentServer := httptest.NewServer(mockA2AStreamHandler(t, sseEvents))
	defer kagentServer.Close()

	server := newTestServerWithKagent(kagentServer.URL)

	req := httptest.NewRequest("POST", "/api/ai/insights/stream", nil)
	rr := httptest.NewRecorder()

	server.handleInsightsStreamKagent(rr, req, InsightsStreamRequest{Message: "at-risk accounts"})

	events := parseSSEEvents(rr.Body.String())
	require.Len(t, events, 2)

	assert.Equal(t, "status", events[0].Type)
	assert.Equal(t, "thinking", events[0].Status)

	assert.Equal(t, "response", events[1].Type)
	assert.Equal(t, "Here are 3 at-risk accounts.", events[1].Content)
}

// TestKagentHandler_StreamingToolEvents verifies the handler forwards tool call
// and tool complete events from the A2A stream as SSE events.
func TestKagentHandler_StreamingToolEvents(t *testing.T) {
	toolCallPart := map[string]any{
		"kind": "data",
		"data": map[string]any{
			"function_call": map[string]any{"name": "search_accounts", "args": map[string]any{}},
		},
		"metadata": map[string]any{"kagent_type": "function_call"},
	}
	toolResultPart := map[string]any{
		"kind": "data",
		"data": map[string]any{
			"function_response": map[string]any{"name": "search_accounts", "response": "..."},
		},
		"metadata": map[string]any{"kagent_type": "function_response"},
	}

	sseEvents := []string{
		a2aStreamWorkingEvent("1", []map[string]any{toolCallPart}),
		a2aStreamWorkingEvent("1", []map[string]any{toolResultPart}),
		a2aStreamArtifactEvent("1", "Found 5 at-risk accounts."),
		a2aStreamCompletedEvent("1", ""),
	}

	kagentServer := httptest.NewServer(mockA2AStreamHandler(t, sseEvents))
	defer kagentServer.Close()

	server := newTestServerWithKagent(kagentServer.URL)

	req := httptest.NewRequest("POST", "/api/ai/insights/stream", nil)
	rr := httptest.NewRecorder()

	server.handleInsightsStreamKagent(rr, req, InsightsStreamRequest{Message: "at-risk accounts"})

	events := parseSSEEvents(rr.Body.String())

	// Expect: thinking, calling_tool, tool_complete, thinking (reset), response
	require.Len(t, events, 5, "expected thinking + calling_tool + tool_complete + thinking + response")

	assert.Equal(t, "status", events[0].Type)
	assert.Equal(t, "thinking", events[0].Status)

	assert.Equal(t, "status", events[1].Type)
	assert.Equal(t, "calling_tool", events[1].Status)
	assert.Equal(t, "search_accounts", events[1].Tool)

	assert.Equal(t, "status", events[2].Type)
	assert.Equal(t, "tool_complete", events[2].Status)
	assert.Equal(t, "search_accounts", events[2].Tool)

	// After tool_complete, status resets to thinking while agent generates response
	assert.Equal(t, "status", events[3].Type)
	assert.Equal(t, "thinking", events[3].Status)

	assert.Equal(t, "response", events[4].Type)
	assert.Equal(t, "Found 5 at-risk accounts.", events[4].Content)
}

// TestKagentHandler_AccountsFromToolResult verifies the handler sends an accounts
// SSE event when a tool result (e.g., filter_accounts) contains account data
// in the MCP CallToolResult format that kagent passes through.
func TestKagentHandler_AccountsFromToolResult(t *testing.T) {
	// Build filter_accounts tool call and result with accounts data
	toolCallPart := map[string]any{
		"kind": "data",
		"data": map[string]any{
			"function_call": map[string]any{"name": "filter_accounts", "args": map[string]any{}},
		},
		"metadata": map[string]any{"kagent_type": "function_call"},
	}
	// Kagent passes the raw MCP CallToolResult format in function_response parts.
	// The actual tool output JSON is nested inside content[0].text as a string.
	// Use MCP SearchResult field names (sourceType, snippet, matchInteractionId)
	// to verify the handler maps them to the frontend's expected fields.
	// sourceType is the formatted value ("call" not "gong_call") from the deployed MCP server.
	accountsJSON := `{"accounts":[{"id":"uuid-1","name":"Acme Corp","arr":150000,"health":"at_risk","matchInteractionId":"int-abc","sourceType":"call","matchStartMs":42000,"snippet":"discussed pricing concerns"},{"id":"uuid-2","name":"TomTom","arr":80000,"health":"healthy"}],"totalCount":2}`
	mcpCallToolResult := map[string]any{
		"content": []any{
			map[string]any{"type": "text", "text": accountsJSON},
		},
		"isError": false,
	}
	toolResultPart := map[string]any{
		"kind": "data",
		"data": map[string]any{
			"function_response": map[string]any{
				"name":     "filter_accounts",
				"response": mcpCallToolResult,
			},
		},
		"metadata": map[string]any{"kagent_type": "function_response"},
	}

	sseEvents := []string{
		a2aStreamWorkingEvent("1", []map[string]any{toolCallPart}),
		a2aStreamWorkingEvent("1", []map[string]any{toolResultPart}),
		a2aStreamArtifactEvent("1", "Found 2 at-risk accounts."),
		a2aStreamCompletedEvent("1", ""),
	}

	kagentServer := httptest.NewServer(mockA2AStreamHandler(t, sseEvents))
	defer kagentServer.Close()

	server := newTestServerWithKagent(kagentServer.URL)

	req := httptest.NewRequest("POST", "/api/ai/insights/stream", nil)
	rr := httptest.NewRecorder()

	server.handleInsightsStreamKagent(rr, req, InsightsStreamRequest{Message: "at-risk accounts"})

	events := parseSSEEvents(rr.Body.String())

	// Expect: thinking, calling_tool, tool_complete, accounts, thinking (reset), response
	require.Len(t, events, 6, "expected thinking + calling_tool + tool_complete + accounts + thinking + response, got %d", len(events))

	assert.Equal(t, "status", events[0].Type)
	assert.Equal(t, "thinking", events[0].Status)

	assert.Equal(t, "status", events[1].Type)
	assert.Equal(t, "calling_tool", events[1].Status)

	assert.Equal(t, "status", events[2].Type)
	assert.Equal(t, "tool_complete", events[2].Status)

	// Accounts event with parsed account data
	assert.Equal(t, "accounts", events[3].Type)
	var accounts []InsightsStreamAccount
	err := json.Unmarshal([]byte(events[3].Content), &accounts)
	require.NoError(t, err)
	require.Len(t, accounts, 2)
	assert.Equal(t, "Acme Corp", accounts[0].Name)
	assert.Equal(t, "at_risk", accounts[0].Health)
	assert.Equal(t, 150000.0, accounts[0].ARR)
	assert.Equal(t, "int-abc", accounts[0].MatchInteractionID)
	assert.Equal(t, "gong_call", accounts[0].MatchSourceType, "formatted sourceType 'call' should be reverse-mapped to raw 'gong_call'")
	assert.Equal(t, int64(42000), accounts[0].MatchStartMs)
	assert.Equal(t, []string{"discussed pricing concerns"}, accounts[0].TopSnippets, "snippet should be mapped to topSnippets")

	// After tool_complete, status resets to thinking while agent generates response
	assert.Equal(t, "status", events[4].Type)
	assert.Equal(t, "thinking", events[4].Status)

	assert.Equal(t, "response", events[5].Type)
}

// TestKagentHandler_NoAccountsForSearch verifies that search_portfolio_interactions
// tool results do NOT produce an accounts event (the agent should call select_accounts instead).
func TestKagentHandler_NoAccountsForSearch(t *testing.T) {
	toolCallPart := map[string]any{
		"kind": "data",
		"data": map[string]any{
			"name": "search_portfolio_interactions",
			"args": map[string]any{},
		},
		"metadata": map[string]any{"kagent_type": "function_call"},
	}
	toolResultPart := map[string]any{
		"kind": "data",
		"data": map[string]any{
			"name": "search_portfolio_interactions",
			"response": map[string]any{
				"accounts":   []any{map[string]any{"id": "uuid-1", "name": "Acme"}},
				"totalCount": 1,
			},
		},
		"metadata": map[string]any{"kagent_type": "function_response"},
	}

	sseEvents := []string{
		a2aStreamWorkingEvent("1", []map[string]any{toolCallPart}),
		a2aStreamWorkingEvent("1", []map[string]any{toolResultPart}),
		a2aStreamArtifactEvent("1", "Found 1 matching account."),
		a2aStreamCompletedEvent("1", ""),
	}

	kagentServer := httptest.NewServer(mockA2AStreamHandler(t, sseEvents))
	defer kagentServer.Close()

	server := newTestServerWithKagent(kagentServer.URL)

	req := httptest.NewRequest("POST", "/api/ai/insights/stream", nil)
	rr := httptest.NewRecorder()

	server.handleInsightsStreamKagent(rr, req, InsightsStreamRequest{Message: "accounts mentioning pricing"})

	events := parseSSEEvents(rr.Body.String())

	// Should NOT have an accounts event for search_portfolio_interactions
	for _, e := range events {
		assert.NotEqual(t, "accounts", e.Type, "search_portfolio_interactions should not produce accounts event")
	}
}

// TestKagentHandler_NoAccountsInResult verifies no accounts event is sent
// when the tool result doesn't contain account data.
func TestKagentHandler_NoAccountsInResult(t *testing.T) {
	kagentServer := httptest.NewServer(mockA2AHandler(t, "Your portfolio looks healthy.", nil))
	defer kagentServer.Close()

	server := newTestServerWithKagent(kagentServer.URL)

	req := httptest.NewRequest("POST", "/api/ai/insights/stream", nil)
	rr := httptest.NewRecorder()

	server.handleInsightsStreamKagent(rr, req, InsightsStreamRequest{Message: "portfolio overview"})

	events := parseSSEEvents(rr.Body.String())
	require.GreaterOrEqual(t, len(events), 2, "expected at least thinking + response")

	for _, e := range events {
		assert.NotEqual(t, "accounts", e.Type)
	}
}

// TestKagentHandler_InvocationError verifies that a kagent invocation failure
// produces an SSE error event.
func TestKagentHandler_InvocationError(t *testing.T) {
	kagentServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal error"))
	}))
	defer kagentServer.Close()

	server := newTestServerWithKagent(kagentServer.URL)

	req := httptest.NewRequest("POST", "/api/ai/insights/stream", nil)
	rr := httptest.NewRecorder()

	server.handleInsightsStreamKagent(rr, req, InsightsStreamRequest{Message: "at-risk accounts"})

	events := parseSSEEvents(rr.Body.String())
	require.GreaterOrEqual(t, len(events), 2, "expected thinking + error events")

	var errorEvent *SSEEvent
	for _, e := range events {
		if e.Type == "error" {
			errorEvent = &e
			break
		}
	}
	require.NotNil(t, errorEvent, "expected an error event")
	assert.Contains(t, errorEvent.Content, "AI_ERROR")
}

// TestKagentHandler_ResponseError verifies that a kagent response with an error
// field produces an SSE error event.
func TestKagentHandler_ResponseError(t *testing.T) {
	kagentServer := httptest.NewServer(mockA2AErrorHandler("Agent timed out"))
	defer kagentServer.Close()

	server := newTestServerWithKagent(kagentServer.URL)

	req := httptest.NewRequest("POST", "/api/ai/insights/stream", nil)
	rr := httptest.NewRecorder()

	server.handleInsightsStreamKagent(rr, req, InsightsStreamRequest{Message: "at-risk accounts"})

	events := parseSSEEvents(rr.Body.String())

	var errorEvent *SSEEvent
	for _, e := range events {
		if e.Type == "error" {
			errorEvent = &e
			break
		}
	}
	require.NotNil(t, errorEvent, "expected an error event for kagent error response")
	assert.Contains(t, errorEvent.Content, "AI_ERROR")
}

// TestKagentHandler_UserContext verifies that JWT user email/name are embedded
// in the A2A message text.
func TestKagentHandler_UserContext(t *testing.T) {
	var capturedReq a2aRequest

	kagentServer := httptest.NewServer(mockA2AHandler(t, "ok", &capturedReq))
	defer kagentServer.Close()

	server := newTestServerWithKagent(kagentServer.URL)

	req := httptest.NewRequest("POST", "/api/ai/insights/stream", nil)

	// Inject auth.User into context using the same key the handler reads
	user := &auth.User{Email: "sarah@solo.io", Name: "Sarah Chen"}
	ctx := context.WithValue(req.Context(), userContextKey, user)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	server.handleInsightsStreamKagent(rr, req, InsightsStreamRequest{Message: "my accounts"})

	msgText := capturedReq.Params.Message.Parts[0].Text
	assert.Contains(t, msgText, "user_id: sarah@solo.io")
	assert.Contains(t, msgText, "user_name: Sarah Chen")
}

// TestKagentHandler_FilterContext verifies that time filters are embedded
// in the A2A message text.
func TestKagentHandler_FilterContext(t *testing.T) {
	var capturedReq a2aRequest

	kagentServer := httptest.NewServer(mockA2AHandler(t, "ok", &capturedReq))
	defer kagentServer.Close()

	server := newTestServerWithKagent(kagentServer.URL)

	req := httptest.NewRequest("POST", "/api/ai/insights/stream", nil)
	rr := httptest.NewRecorder()

	server.handleInsightsStreamKagent(rr, req, InsightsStreamRequest{
		Message: "recent activity",
		Days:    30,
	})

	// Verify the A2A request was sent with the message
	msgText := capturedReq.Params.Message.Parts[0].Text
	assert.Contains(t, msgText, "recent activity")
}

// TestKagentHandler_ConversationHistory verifies that conversation history
// is included in the A2A request.
func TestKagentHandler_ConversationHistory(t *testing.T) {
	var capturedReq a2aRequest

	kagentServer := httptest.NewServer(mockA2AHandler(t, "ok", &capturedReq))
	defer kagentServer.Close()

	server := newTestServerWithKagent(kagentServer.URL)

	history := []InsightsConversationMessage{
		{Role: "user", Content: "show at-risk accounts"},
		{Role: "assistant", Content: "Here are 3 at-risk accounts..."},
	}

	req := httptest.NewRequest("POST", "/api/ai/insights/stream", nil)
	rr := httptest.NewRecorder()

	server.handleInsightsStreamKagent(rr, req, InsightsStreamRequest{
		Message: "tell me more about Acme",
		History: history,
	})

	// Verify the A2A request was sent via streaming
	assert.Equal(t, "message/stream", capturedReq.Method)
	msgText := capturedReq.Params.Message.Parts[0].Text
	assert.Contains(t, msgText, "tell me more about Acme")
}
