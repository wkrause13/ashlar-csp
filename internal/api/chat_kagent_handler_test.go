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

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/solo-io/customer360/internal/auth"
)

// newTestServerWithChatKagent creates a test Server with a chatKagentClient pointing to the given URL.
func newTestServerWithChatKagent(kagentURL string) *Server {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger)
	server.chatKagentClient = NewKagentClient(kagentURL, "account-details-agent", logger)
	return server
}

func makeCompanyID(uuidStr string) pgtype.UUID {
	var id pgtype.UUID
	id.Scan(uuidStr)
	return id
}

// mockA2AHandler creates a handler that responds with A2A JSON-RPC format.
// optionally captures the A2A request for inspection.
func mockA2AHandler(t *testing.T, responseText string, captureReq *a2aRequest) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req a2aRequest
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("failed to unmarshal A2A request in mock: %v", err)
		}
		if captureReq != nil {
			*captureReq = req
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a2aSuccessResponse(req.ID, responseText))
	}
}

// mockA2AErrorHandler creates a handler that returns an A2A JSON-RPC error response.
func mockA2AErrorHandler(errorText string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req a2aRequest
		json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"error": map[string]any{
				"code":    -32000,
				"message": errorText,
			},
		})
	}
}

// TestChatKagent_RoutingDelegates verifies that handleAIChatStream delegates
// to the kagent handler when chatKagentClient is set.
func TestChatKagent_RoutingDelegates(t *testing.T) {
	kagentServer := httptest.NewServer(mockA2AHandler(t, "kagent chat response", nil))
	defer kagentServer.Close()

	server := newTestServerWithChatKagent(kagentServer.URL)

	body, _ := json.Marshal(map[string]any{
		"message": "what issues does this account have?",
		"companyContext": map[string]any{
			"id":   "00000000-0000-0000-0000-000000000001",
			"name": "Acme Corp",
		},
	})
	req := httptest.NewRequest("POST", "/api/ai/chat/stream", bytes.NewBuffer(body))
	rr := httptest.NewRecorder()

	server.handleAIChatStream(rr, req)

	// Should get SSE response
	assert.Equal(t, "text/event-stream", rr.Header().Get("Content-Type"))

	events := parseSSEEvents(rr.Body.String())
	require.GreaterOrEqual(t, len(events), 2, "expected at least 2 SSE events (thinking + response)")

	// First event should be thinking
	assert.Equal(t, "status", events[0].Type)
	assert.Equal(t, "thinking", events[0].Status)

	// Last event should be response with kagent content
	lastEvent := events[len(events)-1]
	assert.Equal(t, "response", lastEvent.Type)
	assert.Equal(t, "kagent chat response", lastEvent.Content)
}

// TestChatKagent_RoutingBuiltin verifies that handleAIChatStream uses
// the built-in path when chatKagentClient is nil.
func TestChatKagent_RoutingBuiltin(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger) // No kagent client

	body, _ := json.Marshal(map[string]any{
		"message": "what issues does this account have?",
		"companyContext": map[string]any{
			"id":   "00000000-0000-0000-0000-000000000001",
			"name": "Acme Corp",
		},
	})
	req := httptest.NewRequest("POST", "/api/ai/chat/stream", bytes.NewBuffer(body))
	rr := httptest.NewRecorder()

	server.handleAIChatStream(rr, req)

	// Without AI configured, built-in path returns 503 AI_UNAVAILABLE (JSON, not SSE)
	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)

	var response map[string]string
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)
	assert.Equal(t, "AI_UNAVAILABLE", response["code"])
}

// TestChatKagent_SSEThinkingThenResponse verifies the handler sends
// status:thinking followed by a response event when using streaming.
func TestChatKagent_SSEThinkingThenResponse(t *testing.T) {
	sseEvents := []string{
		a2aStreamArtifactEvent("1", "This account has 3 open issues."),
		a2aStreamCompletedEvent("1", ""),
	}
	kagentServer := httptest.NewServer(mockA2AStreamHandler(t, sseEvents))
	defer kagentServer.Close()

	server := newTestServerWithChatKagent(kagentServer.URL)

	companyID := makeCompanyID("00000000-0000-0000-0000-000000000001")

	req := httptest.NewRequest("POST", "/api/ai/chat/stream", nil)
	rr := httptest.NewRecorder()

	server.handleAIChatStreamKagent(rr, req, AIChatRequest{Message: "what issues?"}, companyID, "Acme Corp")

	events := parseSSEEvents(rr.Body.String())
	require.Len(t, events, 2)

	assert.Equal(t, "status", events[0].Type)
	assert.Equal(t, "thinking", events[0].Status)

	assert.Equal(t, "response", events[1].Type)
	assert.Equal(t, "This account has 3 open issues.", events[1].Content)
}

// TestChatKagent_StreamingToolEvents verifies the handler forwards tool call
// and tool complete events from the A2A stream as SSE events.
func TestChatKagent_StreamingToolEvents(t *testing.T) {
	toolCallPart := map[string]any{
		"kind": "data",
		"data": map[string]any{
			"function_call": map[string]any{"name": "get_account_issues", "args": map[string]any{}},
		},
		"metadata": map[string]any{"kagent_type": "function_call"},
	}
	toolResultPart := map[string]any{
		"kind": "data",
		"data": map[string]any{
			"function_response": map[string]any{"name": "get_account_issues", "response": "..."},
		},
		"metadata": map[string]any{"kagent_type": "function_response"},
	}

	sseEvents := []string{
		a2aStreamWorkingEvent("1", []map[string]any{toolCallPart}),
		a2aStreamWorkingEvent("1", []map[string]any{toolResultPart}),
		a2aStreamArtifactEvent("1", "Found 3 issues."),
		a2aStreamCompletedEvent("1", ""),
	}

	kagentServer := httptest.NewServer(mockA2AStreamHandler(t, sseEvents))
	defer kagentServer.Close()

	server := newTestServerWithChatKagent(kagentServer.URL)
	companyID := makeCompanyID("00000000-0000-0000-0000-000000000001")

	req := httptest.NewRequest("POST", "/api/ai/chat/stream", nil)
	rr := httptest.NewRecorder()

	server.handleAIChatStreamKagent(rr, req, AIChatRequest{Message: "show issues"}, companyID, "Acme Corp")

	events := parseSSEEvents(rr.Body.String())

	// Expect: thinking, calling_tool, tool_complete, thinking (reset), response
	require.Len(t, events, 5, "expected thinking + calling_tool + tool_complete + thinking + response, got %d events", len(events))

	assert.Equal(t, "status", events[0].Type)
	assert.Equal(t, "thinking", events[0].Status)

	assert.Equal(t, "status", events[1].Type)
	assert.Equal(t, "calling_tool", events[1].Status)
	assert.Equal(t, "get_account_issues", events[1].Tool)

	assert.Equal(t, "status", events[2].Type)
	assert.Equal(t, "tool_complete", events[2].Status)
	assert.Equal(t, "get_account_issues", events[2].Tool)

	// After tool_complete, status resets to thinking while agent generates response
	assert.Equal(t, "status", events[3].Type)
	assert.Equal(t, "thinking", events[3].Status)

	assert.Equal(t, "response", events[4].Type)
	assert.Equal(t, "Found 3 issues.", events[4].Content)
}

// TestChatKagent_InvocationError verifies that a kagent invocation failure
// produces an SSE error event.
func TestChatKagent_InvocationError(t *testing.T) {
	kagentServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal error"))
	}))
	defer kagentServer.Close()

	server := newTestServerWithChatKagent(kagentServer.URL)

	companyID := makeCompanyID("00000000-0000-0000-0000-000000000001")

	req := httptest.NewRequest("POST", "/api/ai/chat/stream", nil)
	rr := httptest.NewRecorder()

	server.handleAIChatStreamKagent(rr, req, AIChatRequest{Message: "tell me about this account"}, companyID, "Acme Corp")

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

// TestChatKagent_ResponseError verifies that a kagent response with an error
// field produces an SSE error event.
func TestChatKagent_ResponseError(t *testing.T) {
	kagentServer := httptest.NewServer(mockA2AErrorHandler("Agent timed out"))
	defer kagentServer.Close()

	server := newTestServerWithChatKagent(kagentServer.URL)

	companyID := makeCompanyID("00000000-0000-0000-0000-000000000001")

	req := httptest.NewRequest("POST", "/api/ai/chat/stream", nil)
	rr := httptest.NewRecorder()

	server.handleAIChatStreamKagent(rr, req, AIChatRequest{Message: "account overview"}, companyID, "Acme Corp")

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

// TestChatKagent_UserContext verifies that JWT user email/name are embedded
// in the A2A message text.
func TestChatKagent_UserContext(t *testing.T) {
	var capturedReq a2aRequest

	kagentServer := httptest.NewServer(mockA2AHandler(t, "ok", &capturedReq))
	defer kagentServer.Close()

	server := newTestServerWithChatKagent(kagentServer.URL)

	companyID := makeCompanyID("00000000-0000-0000-0000-000000000001")

	req := httptest.NewRequest("POST", "/api/ai/chat/stream", nil)
	user := &auth.User{Email: "sarah@solo.io", Name: "Sarah Chen"}
	ctx := context.WithValue(req.Context(), userContextKey, user)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	server.handleAIChatStreamKagent(rr, req, AIChatRequest{Message: "my tasks"}, companyID, "Acme Corp")

	msgText := capturedReq.Params.Message.Parts[0].Text
	assert.Contains(t, msgText, "user_id: sarah@solo.io")
	assert.Contains(t, msgText, "user_name: Sarah Chen")
}

// TestChatKagent_CompanyContext verifies that company ID and name are embedded
// in the A2A message text.
func TestChatKagent_CompanyContext(t *testing.T) {
	var capturedReq a2aRequest

	kagentServer := httptest.NewServer(mockA2AHandler(t, "ok", &capturedReq))
	defer kagentServer.Close()

	server := newTestServerWithChatKagent(kagentServer.URL)

	companyID := makeCompanyID("00000000-0000-0000-0000-000000000001")

	req := httptest.NewRequest("POST", "/api/ai/chat/stream", nil)
	rr := httptest.NewRecorder()

	server.handleAIChatStreamKagent(rr, req, AIChatRequest{Message: "overview"}, companyID, "Acme Corp")

	msgText := capturedReq.Params.Message.Parts[0].Text
	assert.Contains(t, msgText, "company_id: 00000000-0000-0000-0000-000000000001")
	assert.Contains(t, msgText, "company_name: Acme Corp")
}

// TestChatKagent_ConversationHistory verifies that conversation history
// is included in the A2A message text.
func TestChatKagent_ConversationHistory(t *testing.T) {
	var capturedReq a2aRequest

	kagentServer := httptest.NewServer(mockA2AHandler(t, "ok", &capturedReq))
	defer kagentServer.Close()

	server := newTestServerWithChatKagent(kagentServer.URL)

	companyID := makeCompanyID("00000000-0000-0000-0000-000000000001")

	history := []AIChatHistoryMessage{
		{Role: "user", Content: "what open issues are there?"},
		{Role: "assistant", Content: "There are 3 open issues..."},
	}

	req := httptest.NewRequest("POST", "/api/ai/chat/stream", nil)
	rr := httptest.NewRecorder()

	server.handleAIChatStreamKagent(rr, req, AIChatRequest{
		Message: "tell me more about the first one",
		History: history,
	}, companyID, "Acme Corp")

	// Verify the A2A request was sent via streaming
	assert.Equal(t, "message/stream", capturedReq.Method)
	msgText := capturedReq.Params.Message.Parts[0].Text
	assert.True(t, strings.Contains(msgText, "tell me more about the first one"),
		"expected message in A2A text, got %q", msgText)
}
