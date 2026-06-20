package api

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestSSEEventMarshal(t *testing.T) {
	tests := []struct {
		name     string
		event    SSEEvent
		expected string
	}{
		{
			name:     "status thinking",
			event:    SSEEvent{Type: "status", Status: "thinking"},
			expected: `{"type":"status","status":"thinking"}`,
		},
		{
			name:     "status calling_tool",
			event:    SSEEvent{Type: "status", Status: "calling_tool", Tool: "get_recent_activity"},
			expected: `{"type":"status","status":"calling_tool","tool":"get_recent_activity"}`,
		},
		{
			name:     "response",
			event:    SSEEvent{Type: "response", Content: "Based on recent activity..."},
			expected: `{"type":"response","content":"Based on recent activity..."}`,
		},
		{
			name:     "error event",
			event:    SSEEvent{Type: "error", Content: "Something went wrong"},
			expected: `{"type":"error","content":"Something went wrong"}`,
		},
		{
			name:     "status tool_complete with summary",
			event:    SSEEvent{Type: "status", Status: "tool_complete", Tool: "get_recent_activity", Summary: "Found 12 interactions"},
			expected: `{"type":"status","status":"tool_complete","tool":"get_recent_activity","summary":"Found 12 interactions"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := json.Marshal(tt.event)
			if err != nil {
				t.Fatalf("failed to marshal: %v", err)
			}
			if string(data) != tt.expected {
				t.Errorf("got %s, want %s", string(data), tt.expected)
			}
		})
	}
}

func TestSSEWriterSendEvent(t *testing.T) {
	rr := httptest.NewRecorder()
	sse, err := NewSSEWriter(rr)
	if err != nil {
		t.Fatalf("NewSSEWriter failed: %v", err)
	}

	if ct := rr.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q, want text/event-stream", ct)
	}

	err = sse.SendEvent(SSEEvent{Type: "status", Status: "thinking"})
	if err != nil {
		t.Fatalf("SendEvent failed: %v", err)
	}

	want := `data: {"type":"status","status":"thinking"}` + "\n\n"
	if got := rr.Body.String(); got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}
