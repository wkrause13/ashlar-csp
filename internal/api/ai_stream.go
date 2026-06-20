package api

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// SSEEvent represents a Server-Sent Event for AI chat streaming
type SSEEvent struct {
	Type      string `json:"type"`                 // "status", "response", "accounts", "sources", "doc_citations", "session", or "error"
	Status    string `json:"status,omitempty"`     // "thinking", "calling_tool", "tool_complete"
	Tool      string `json:"tool,omitempty"`       // Tool name when status is calling_tool/tool_complete
	Summary   string `json:"summary,omitempty"`    // Result summary when status is tool_complete
	Content   string `json:"content,omitempty"`    // Final response content when type is "response"
	Warning   string `json:"warning,omitempty"`    // Warning message for partial results (NFR6)
	ContextID string `json:"context_id,omitempty"` // A2A session ID for multi-turn conversations (type "session")
}

// Structured error codes for SSE error events
const (
	ErrorCodeNetwork       = "NETWORK_ERROR"
	ErrorCodeAI            = "AI_ERROR"
	ErrorCodeTool          = "TOOL_ERROR"
	ErrorCodeTimeout       = "TIMEOUT"
	ErrorCodePartialResult = "PARTIAL_RESULTS"
)

// insightsErrorPayload represents a structured error event payload
type insightsErrorPayload struct {
	Message string `json:"message"`
	Code    string `json:"code"`
}

// SSEWriter wraps an http.ResponseWriter for SSE streaming
type SSEWriter struct {
	w       http.ResponseWriter
	flusher http.Flusher
}

// NewSSEWriter creates a new SSE writer and sets appropriate headers
func NewSSEWriter(w http.ResponseWriter) (*SSEWriter, error) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return nil, fmt.Errorf("streaming not supported")
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no") // Disable nginx buffering

	return &SSEWriter{w: w, flusher: flusher}, nil
}

// SendEvent sends an SSE event to the client
func (s *SSEWriter) SendEvent(event SSEEvent) error {
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshaling event: %w", err)
	}

	_, err = fmt.Fprintf(s.w, "data: %s\n\n", data)
	if err != nil {
		return fmt.Errorf("writing event: %w", err)
	}

	s.flusher.Flush()
	return nil
}

// SendRawJSON marshals an arbitrary value to JSON and sends it as an SSE data line.
// Use this for custom event types that don't fit the SSEEvent struct.
func (s *SSEWriter) SendRawJSON(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("marshaling raw event: %w", err)
	}

	_, err = fmt.Fprintf(s.w, "data: %s\n\n", data)
	if err != nil {
		return fmt.Errorf("writing raw event: %w", err)
	}

	s.flusher.Flush()
	return nil
}

// SendError sends an error event and closes the stream
func (s *SSEWriter) SendError(message string) error {
	return s.SendEvent(SSEEvent{
		Type:    "error",
		Content: message,
	})
}

// SendStructuredError sends a structured error event with code and message (Story 4.3)
// This provides better error handling by including an error code for frontend categorization
func (s *SSEWriter) SendStructuredError(message string, code string) error {
	payload := insightsErrorPayload{
		Message: message,
		Code:    code,
	}
	data, err := json.Marshal(payload)
	if err != nil {
		// Fall back to simple error if JSON marshaling fails
		return s.SendError(message)
	}
	return s.SendEvent(SSEEvent{
		Type:    "error",
		Content: string(data),
	})
}
