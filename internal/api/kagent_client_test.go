package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// a2aSuccessResponse builds a JSON-RPC 2.0 A2A success response with text content.
func a2aSuccessResponse(id string, text string) map[string]any {
	return map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result": map[string]any{
			"artifacts": []any{
				map[string]any{
					"parts": []any{
						map[string]any{"kind": "text", "text": text},
					},
				},
			},
		},
	}
}

// parseA2ARequestBody reads the JSON-RPC request body and returns the parsed a2aRequest.
func parseA2ARequestBody(t *testing.T, r *http.Request) a2aRequest {
	t.Helper()
	body, _ := io.ReadAll(r.Body)
	var req a2aRequest
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal A2A request: %v", err)
	}
	return req
}

func TestKagentClientInvoke_A2AFormat(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("expected application/json, got %s", r.Header.Get("Content-Type"))
		}

		req := parseA2ARequestBody(t, r)
		if req.JSONRPC != "2.0" {
			t.Errorf("expected jsonrpc 2.0, got %q", req.JSONRPC)
		}
		if req.Method != "message/send" {
			t.Errorf("expected method message/send, got %q", req.Method)
		}
		if req.Params.Message.Role != "user" {
			t.Errorf("expected role user, got %q", req.Params.Message.Role)
		}
		if len(req.Params.Message.Parts) != 1 || req.Params.Message.Parts[0].Kind != "text" {
			t.Fatalf("expected 1 text part, got %+v", req.Params.Message.Parts)
		}
		if !strings.Contains(req.Params.Message.Parts[0].Text, "show at-risk accounts") {
			t.Errorf("expected message text to contain query, got %q", req.Params.Message.Parts[0].Text)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a2aSuccessResponse(req.ID, "Here are your at-risk accounts..."))
	}))
	defer server.Close()

	client := NewKagentClient(server.URL, "test-agent", slog.Default())
	resp, err := client.Invoke(context.Background(), KagentRequest{
		Message: "show at-risk accounts",
	})
	if err != nil {
		t.Fatalf("Invoke failed: %v", err)
	}
	if resp.Content != "Here are your at-risk accounts..." {
		t.Errorf("expected content 'Here are your at-risk accounts...', got %q", resp.Content)
	}
}

func TestKagentClientInvoke_CompanyContextInMessage(t *testing.T) {
	var receivedText string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := parseA2ARequestBody(t, r)
		receivedText = req.Params.Message.Parts[0].Text

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a2aSuccessResponse(req.ID, "ok"))
	}))
	defer server.Close()

	client := NewKagentClient(server.URL, "test-agent", slog.Default())
	_, err := client.Invoke(context.Background(), KagentRequest{
		Message:     "what's happening?",
		CompanyID:   "abc-123",
		CompanyName: "Acme Corp",
		UserID:      "user@solo.io",
		UserName:    "Test User",
	})
	if err != nil {
		t.Fatalf("Invoke failed: %v", err)
	}

	if !strings.Contains(receivedText, "company_id: abc-123") {
		t.Errorf("expected company_id in message, got %q", receivedText)
	}
	if !strings.Contains(receivedText, "company_name: Acme Corp") {
		t.Errorf("expected company_name in message, got %q", receivedText)
	}
	if !strings.Contains(receivedText, "user_id: user@solo.io") {
		t.Errorf("expected user_id in message, got %q", receivedText)
	}
	if !strings.Contains(receivedText, "what's happening?") {
		t.Errorf("expected original message in text, got %q", receivedText)
	}
}

func TestKagentClientInvoke_FallbackContentFields(t *testing.T) {
	tests := []struct {
		name     string
		response map[string]any
		expected string
	}{
		{
			name:     "content field",
			response: map[string]any{"content": "via content"},
			expected: "via content",
		},
		{
			name:     "message field",
			response: map[string]any{"message": "via message"},
			expected: "via message",
		},
		{
			name:     "output field",
			response: map[string]any{"output": "via output"},
			expected: "via output",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(tt.response)
			}))
			defer server.Close()

			client := NewKagentClient(server.URL, "test-agent", slog.Default())
			resp, err := client.Invoke(context.Background(), KagentRequest{Message: "test"})
			if err != nil {
				t.Fatalf("Invoke failed: %v", err)
			}
			if resp.Content != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, resp.Content)
			}
		})
	}
}

func TestKagentClientInvoke_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal error"))
	}))
	defer server.Close()

	client := NewKagentClient(server.URL, "test-agent", slog.Default())
	_, err := client.Invoke(context.Background(), KagentRequest{Message: "test"})
	if err == nil {
		t.Fatal("expected error for 500 response")
	}
	if !strings.Contains(err.Error(), "status 500") {
		t.Errorf("expected error to mention status 500, got: %v", err)
	}
}

func TestKagentClientInvoke_Timeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewKagentClient(server.URL, "test-agent", slog.Default())

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := client.Invoke(ctx, KagentRequest{Message: "test"})
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestKagentClientInvoke_URLConstruction(t *testing.T) {
	var receivedPath string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a2aSuccessResponse("1", "ok"))
	}))
	defer server.Close()

	client := NewKagentClient(server.URL, "my-agent", slog.Default())

	_, err := client.Invoke(context.Background(), KagentRequest{Message: "test"})
	if err != nil {
		t.Fatalf("Invoke failed: %v", err)
	}

	expected := "/api/a2a/kagent/my-agent/"
	if receivedPath != expected {
		t.Errorf("expected path %q, got %q", expected, receivedPath)
	}
}

func TestParseKagentA2AResponse_Artifacts(t *testing.T) {
	body, _ := json.Marshal(a2aSuccessResponse("1", "Hello from kagent"))
	resp := parseKagentA2AResponse(body)
	if resp.Content != "Hello from kagent" {
		t.Errorf("expected artifact text, got %q", resp.Content)
	}
}

func TestParseKagentA2AResponse_JSONRPCError(t *testing.T) {
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      "1",
		"error": map[string]any{
			"code":    -32600,
			"message": "Invalid Request",
			"data":    "missing field",
		},
	})
	resp := parseKagentA2AResponse(body)
	if resp.Error != "Invalid Request: missing field" {
		t.Errorf("expected JSON-RPC error, got %q", resp.Error)
	}
}

func TestParseKagentA2AResponse_InvalidJSON(t *testing.T) {
	resp := parseKagentA2AResponse([]byte("not json"))
	if resp.Content != "not json" {
		t.Errorf("expected raw body as content for invalid JSON, got %q", resp.Content)
	}
}

func TestBuildA2AMessage_WithContext(t *testing.T) {
	msg := buildA2AMessage(KagentRequest{
		Message:     "what's happening?",
		CompanyID:   "abc-123",
		CompanyName: "Acme Corp",
		UserID:      "sarah@solo.io",
	})

	if !strings.Contains(msg, "today: ") {
		t.Errorf("expected today date, got %q", msg)
	}
	if !strings.Contains(msg, "company_id: abc-123") {
		t.Errorf("expected company_id, got %q", msg)
	}
	if !strings.Contains(msg, "company_name: Acme Corp") {
		t.Errorf("expected company_name, got %q", msg)
	}
	if !strings.Contains(msg, "user_id: sarah@solo.io") {
		t.Errorf("expected user_id, got %q", msg)
	}
	if !strings.Contains(msg, "what's happening?") {
		t.Errorf("expected original message, got %q", msg)
	}
}

func TestBuildA2AMessage_WithoutContext(t *testing.T) {
	msg := buildA2AMessage(KagentRequest{
		Message: "hello",
	})
	// Should always include today's date even without other context
	if !strings.Contains(msg, "today: ") {
		t.Errorf("expected today date, got %q", msg)
	}
	if !strings.Contains(msg, "hello") {
		t.Errorf("expected original message, got %q", msg)
	}
}

func TestBuildA2AMessage_WithFilterContext(t *testing.T) {
	msg := buildA2AMessage(KagentRequest{
		Message: "show at-risk accounts",
		FilterContext: &KagentFilterContext{
			ViewName:        "My Accounts",
			AccountIDs:      []string{"a", "b", "c"},
			TimeDescription: "Last 30 days",
			StartTime:       "2025-01-01T00:00:00Z",
			EndTime:         "2025-01-31T00:00:00Z",
		},
	})

	if !strings.Contains(msg, "filter_view: My Accounts") {
		t.Errorf("expected filter_view, got %q", msg)
	}
	if !strings.Contains(msg, "filter_account_ids: a,b,c") {
		t.Errorf("expected filter_account_ids, got %q", msg)
	}
	if !strings.Contains(msg, "filter_time: Last 30 days") {
		t.Errorf("expected filter_time, got %q", msg)
	}
	if !strings.Contains(msg, "filter_start: 2025-01-01T00:00:00Z") {
		t.Errorf("expected filter_start, got %q", msg)
	}
	if !strings.Contains(msg, "filter_end: 2025-01-31T00:00:00Z") {
		t.Errorf("expected filter_end, got %q", msg)
	}
}

// --- Streaming tests ---

// mockA2AStreamHandler creates an HTTP handler that returns SSE events.
func mockA2AStreamHandler(t *testing.T, events []string) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		// Verify it's a stream request
		req := parseA2ARequestBody(t, r)
		if req.Method != "message/stream" {
			t.Errorf("expected method message/stream, got %q", req.Method)
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("response writer does not support flushing")
		}
		for _, event := range events {
			fmt.Fprintf(w, "data: %s\n\n", event)
			flusher.Flush()
		}
	}
}

// a2aStreamWorkingEvent builds an A2A status-update SSE event with working state
// and tool call parts in status.message.parts[].
func a2aStreamWorkingEvent(id string, parts []map[string]any) string {
	// Convert []map[string]any to []any for JSON marshaling
	anyParts := make([]any, len(parts))
	for i, p := range parts {
		anyParts[i] = p
	}
	event := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result": map[string]any{
			"kind":   "status-update",
			"taskId": "task-1",
			"final":  false,
			"status": map[string]any{
				"state": "working",
				"message": map[string]any{
					"role":  "agent",
					"parts": anyParts,
				},
			},
		},
	}
	b, _ := json.Marshal(event)
	return string(b)
}

// a2aStreamArtifactEvent builds an A2A artifact-update SSE event with text content.
func a2aStreamArtifactEvent(id, text string) string {
	event := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result": map[string]any{
			"kind":   "artifact-update",
			"taskId": "task-1",
			"final":  true,
			"artifact": map[string]any{
				"parts": []any{
					map[string]any{"type": "text", "text": text},
				},
			},
		},
	}
	b, _ := json.Marshal(event)
	return string(b)
}

// a2aStreamCompletedEvent builds an A2A status-update SSE event with completed state.
func a2aStreamCompletedEvent(id, text string) string {
	event := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result": map[string]any{
			"kind":   "status-update",
			"taskId": "task-1",
			"final":  true,
			"status": map[string]any{
				"state": "completed",
			},
		},
	}
	b, _ := json.Marshal(event)
	// text parameter unused in this event — artifact carries the content
	_ = text
	return string(b)
}

// a2aStreamFailedEvent builds an A2A status-update SSE event with failed state.
func a2aStreamFailedEvent(id, message string) string {
	event := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result": map[string]any{
			"kind":   "status-update",
			"taskId": "task-1",
			"final":  true,
			"status": map[string]any{
				"state":   "failed",
				"message": message,
			},
		},
	}
	b, _ := json.Marshal(event)
	return string(b)
}

func TestKagentClientInvokeStream_ToolCallEvents(t *testing.T) {
	toolCallPart := map[string]any{
		"kind": "data",
		"data": map[string]any{
			"function_call": map[string]any{
				"name": "get_account_info",
				"args": map[string]any{"account_id": "123"},
			},
		},
		"metadata": map[string]any{"kagent_type": "function_call"},
	}
	toolResultPart := map[string]any{
		"kind": "data",
		"data": map[string]any{
			"function_response": map[string]any{
				"name":     "get_account_info",
				"response": "Account info...",
			},
		},
		"metadata": map[string]any{"kagent_type": "function_response"},
	}

	events := []string{
		a2aStreamWorkingEvent("1", []map[string]any{toolCallPart}),
		a2aStreamWorkingEvent("1", []map[string]any{toolResultPart}),
		a2aStreamArtifactEvent("1", "Here is the account info."),
		a2aStreamCompletedEvent("1", ""),
	}

	server := httptest.NewServer(mockA2AStreamHandler(t, events))
	defer server.Close()

	client := NewKagentClient(server.URL, "test-agent", slog.Default())

	var receivedEvents []KagentStreamEvent
	resp, err := client.InvokeStream(context.Background(), KagentRequest{Message: "get account info"}, func(event KagentStreamEvent) {
		receivedEvents = append(receivedEvents, event)
	})
	if err != nil {
		t.Fatalf("InvokeStream failed: %v", err)
	}

	// Verify final response
	if resp.Content != "Here is the account info." {
		t.Errorf("expected final content, got %q", resp.Content)
	}

	// Verify tools called
	if len(resp.ToolsCalled) != 1 || resp.ToolsCalled[0] != "get_account_info" {
		t.Errorf("expected ToolsCalled=[get_account_info], got %v", resp.ToolsCalled)
	}

	// Verify event sequence: tool_call, tool_result, content (from artifact), done (from completed)
	if len(receivedEvents) != 4 {
		t.Fatalf("expected 4 events, got %d: %+v", len(receivedEvents), receivedEvents)
	}
	if receivedEvents[0].Type != "tool_call" || receivedEvents[0].ToolName != "get_account_info" {
		t.Errorf("event[0]: expected tool_call/get_account_info, got %+v", receivedEvents[0])
	}
	if receivedEvents[1].Type != "tool_result" || receivedEvents[1].ToolName != "get_account_info" {
		t.Errorf("event[1]: expected tool_result/get_account_info, got %+v", receivedEvents[1])
	}
	if receivedEvents[2].Type != "content" || receivedEvents[2].Content != "Here is the account info." {
		t.Errorf("event[2]: expected content with text, got %+v", receivedEvents[2])
	}
	if receivedEvents[3].Type != "done" {
		t.Errorf("event[3]: expected done, got %+v", receivedEvents[3])
	}
}

func TestKagentClientInvokeStream_FinalContent(t *testing.T) {
	events := []string{
		a2aStreamArtifactEvent("1", "The answer is 42."),
		a2aStreamCompletedEvent("1", ""),
	}

	server := httptest.NewServer(mockA2AStreamHandler(t, events))
	defer server.Close()

	client := NewKagentClient(server.URL, "test-agent", slog.Default())

	resp, err := client.InvokeStream(context.Background(), KagentRequest{Message: "what is the answer?"}, nil)
	if err != nil {
		t.Fatalf("InvokeStream failed: %v", err)
	}
	if resp.Content != "The answer is 42." {
		t.Errorf("expected 'The answer is 42.', got %q", resp.Content)
	}
}

func TestKagentClientInvokeStream_ErrorState(t *testing.T) {
	events := []string{
		a2aStreamFailedEvent("1", "Agent ran out of tokens"),
	}

	server := httptest.NewServer(mockA2AStreamHandler(t, events))
	defer server.Close()

	client := NewKagentClient(server.URL, "test-agent", slog.Default())

	var receivedEvents []KagentStreamEvent
	resp, err := client.InvokeStream(context.Background(), KagentRequest{Message: "test"}, func(event KagentStreamEvent) {
		receivedEvents = append(receivedEvents, event)
	})
	if err != nil {
		t.Fatalf("InvokeStream failed: %v", err)
	}
	if resp.Error != "Agent ran out of tokens" {
		t.Errorf("expected error in response, got %q", resp.Error)
	}

	// Should have received an error event
	if len(receivedEvents) != 1 || receivedEvents[0].Type != "error" {
		t.Errorf("expected 1 error event, got %+v", receivedEvents)
	}
	if receivedEvents[0].Content != "Agent ran out of tokens" {
		t.Errorf("expected error content, got %q", receivedEvents[0].Content)
	}
}

// TestKagentClientInvokeStream_SyntheticToolCall verifies that when the agent
// only sends function_response parts (no function_call), a synthetic tool_call
// event is emitted before the tool_result so the frontend sees "Calling X...".
func TestKagentClientInvokeStream_SyntheticToolCall(t *testing.T) {
	// Only function_response parts — no function_call
	toolResult1 := map[string]any{
		"kind": "data",
		"data": map[string]any{
			"function_response": map[string]any{
				"name":     "search_portfolio_interactions",
				"response": "Search results...",
			},
		},
		"metadata": map[string]any{"kagent_type": "function_response"},
	}
	toolResult2 := map[string]any{
		"kind": "data",
		"data": map[string]any{
			"function_response": map[string]any{
				"name":     "select_accounts",
				"response": `{"accounts": []}`,
			},
		},
		"metadata": map[string]any{"kagent_type": "function_response"},
	}

	events := []string{
		a2aStreamWorkingEvent("1", []map[string]any{toolResult1}),
		a2aStreamWorkingEvent("1", []map[string]any{toolResult2}),
		a2aStreamArtifactEvent("1", "Here is the analysis."),
		a2aStreamCompletedEvent("1", ""),
	}

	server := httptest.NewServer(mockA2AStreamHandler(t, events))
	defer server.Close()

	client := NewKagentClient(server.URL, "test-agent", slog.Default())

	var receivedEvents []KagentStreamEvent
	resp, err := client.InvokeStream(context.Background(), KagentRequest{Message: "analyze portfolio"}, func(event KagentStreamEvent) {
		receivedEvents = append(receivedEvents, event)
	})
	if err != nil {
		t.Fatalf("InvokeStream failed: %v", err)
	}

	if resp.Content != "Here is the analysis." {
		t.Errorf("expected final content, got %q", resp.Content)
	}

	// Verify both tools are in ToolsCalled
	if len(resp.ToolsCalled) != 2 {
		t.Fatalf("expected 2 tools called, got %v", resp.ToolsCalled)
	}

	// Verify event sequence: synthetic tool_call, tool_result, synthetic tool_call, tool_result, content, done
	expectedTypes := []string{"tool_call", "tool_result", "tool_call", "tool_result", "content", "done"}
	if len(receivedEvents) != len(expectedTypes) {
		t.Fatalf("expected %d events, got %d: %+v", len(expectedTypes), len(receivedEvents), receivedEvents)
	}
	for i, expected := range expectedTypes {
		if receivedEvents[i].Type != expected {
			t.Errorf("event[%d]: expected type %q, got %q", i, expected, receivedEvents[i].Type)
		}
	}

	// Verify tool names on the synthetic tool_call events
	if receivedEvents[0].ToolName != "search_portfolio_interactions" {
		t.Errorf("event[0]: expected tool name search_portfolio_interactions, got %q", receivedEvents[0].ToolName)
	}
	if receivedEvents[2].ToolName != "select_accounts" {
		t.Errorf("event[2]: expected tool name select_accounts, got %q", receivedEvents[2].ToolName)
	}
}

func TestKagentClientInvokeStream_NonSSEFallback(t *testing.T) {
	// Server returns JSON instead of SSE (agent doesn't support streaming)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := parseA2ARequestBody(t, r)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a2aSuccessResponse(req.ID, "Fallback response"))
	}))
	defer server.Close()

	client := NewKagentClient(server.URL, "test-agent", slog.Default())

	resp, err := client.InvokeStream(context.Background(), KagentRequest{Message: "test"}, nil)
	if err != nil {
		t.Fatalf("InvokeStream failed: %v", err)
	}
	if resp.Content != "Fallback response" {
		t.Errorf("expected fallback content, got %q", resp.Content)
	}
}

func TestKagentClientInvokeStream_URLAndHeaders(t *testing.T) {
	var receivedPath string
	var receivedAccept string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		receivedAccept = r.Header.Get("Accept")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a2aSuccessResponse("1", "ok"))
	}))
	defer server.Close()

	client := NewKagentClient(server.URL, "my-agent", slog.Default())
	_, err := client.InvokeStream(context.Background(), KagentRequest{Message: "test"}, nil)
	if err != nil {
		t.Fatalf("InvokeStream failed: %v", err)
	}

	expectedPath := "/api/a2a/kagent/my-agent/"
	if receivedPath != expectedPath {
		t.Errorf("expected path %q, got %q", expectedPath, receivedPath)
	}
	if receivedAccept != "text/event-stream" {
		t.Errorf("expected Accept: text/event-stream, got %q", receivedAccept)
	}
}

// TestKagentClientInvokeStream_ContextID verifies that contextId is sent in the
// A2A request and extracted from the stream response.
func TestKagentClientInvokeStream_ContextID(t *testing.T) {
	var receivedContextID string

	// Build SSE events with contextId in the result
	workingEvent := map[string]any{
		"jsonrpc": "2.0",
		"id":      "1",
		"result": map[string]any{
			"kind":      "status-update",
			"taskId":    "task-1",
			"contextId": "session-abc-123",
			"status":    map[string]any{"state": "working"},
		},
	}
	completedEvent := map[string]any{
		"jsonrpc": "2.0",
		"id":      "1",
		"result": map[string]any{
			"kind":      "status-update",
			"taskId":    "task-1",
			"contextId": "session-abc-123",
			"final":     true,
			"status":    map[string]any{"state": "completed"},
			"artifacts": []any{
				map[string]any{
					"parts": []any{
						map[string]any{"type": "text", "text": "Response text."},
					},
				},
			},
		},
	}

	workingJSON, _ := json.Marshal(workingEvent)
	completedJSON, _ := json.Marshal(completedEvent)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := parseA2ARequestBody(t, r)
		// Capture the contextId from the request params
		receivedContextID = req.Params.ContextID

		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		fmt.Fprintf(w, "data: %s\n\n", workingJSON)
		flusher.Flush()
		fmt.Fprintf(w, "data: %s\n\n", completedJSON)
		flusher.Flush()
	}))
	defer server.Close()

	client := NewKagentClient(server.URL, "test-agent", slog.Default())

	// Send request WITH a contextId (simulating a follow-up message)
	resp, err := client.InvokeStream(context.Background(), KagentRequest{
		Message:   "follow-up question",
		ContextID: "session-abc-123",
	}, nil)
	if err != nil {
		t.Fatalf("InvokeStream failed: %v", err)
	}

	// Verify contextId was sent in the request
	if receivedContextID != "session-abc-123" {
		t.Errorf("expected contextId 'session-abc-123' in request, got %q", receivedContextID)
	}

	// Verify contextId was extracted from the response
	if resp.ContextID != "session-abc-123" {
		t.Errorf("expected contextId 'session-abc-123' in response, got %q", resp.ContextID)
	}

	// Verify content was still extracted
	if resp.Content != "Response text." {
		t.Errorf("expected content 'Response text.', got %q", resp.Content)
	}
}

// TestParseKagentA2AResponse_ContextID verifies contextId extraction from sync response.
func TestParseKagentA2AResponse_ContextID(t *testing.T) {
	body := `{
		"jsonrpc": "2.0",
		"id": "1",
		"result": {
			"contextId": "session-xyz-789",
			"artifacts": [{"parts": [{"type": "text", "text": "Hello."}]}]
		}
	}`
	resp := parseKagentA2AResponse([]byte(body))
	if resp.ContextID != "session-xyz-789" {
		t.Errorf("expected contextId 'session-xyz-789', got %q", resp.ContextID)
	}
	if resp.Content != "Hello." {
		t.Errorf("expected content 'Hello.', got %q", resp.Content)
	}
}
