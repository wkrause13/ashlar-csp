package api

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/auth"
)

// handleAIChatStreamKagent delegates the account chat stream request to a kagent agent
// via the A2A protocol, then translates the JSON response back to SSE events
// matching the same protocol as the built-in handler.
func (s *Server) handleAIChatStreamKagent(w http.ResponseWriter, r *http.Request, req AIChatRequest, companyID pgtype.UUID, companyName string) {
	ctx := r.Context()

	// Setup SSE writer
	sse, err := NewSSEWriter(w)
	if err != nil {
		s.logger.Error("SSE not supported", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Streaming not supported")
		return
	}

	// Get authenticated user
	var user *auth.User
	if u := getUserFromContext(ctx); u != nil {
		user = u
	}

	// Send thinking status
	if err := sse.SendEvent(SSEEvent{Type: "status", Status: "thinking"}); err != nil {
		s.logger.Error("failed to send thinking event", "error", err)
		return
	}

	// Build kagent request with company context
	kagentReq := KagentRequest{
		Message:     req.Message,
		CompanyID:   uuidToString(companyID),
		CompanyName: companyName,
		ContextID:   req.ContextID,
	}

	// Convert chat history to insights conversation format
	if len(req.History) > 0 {
		kagentReq.History = make([]InsightsConversationMessage, len(req.History))
		for i, msg := range req.History {
			kagentReq.History[i] = InsightsConversationMessage{
				Role:    msg.Role,
				Content: msg.Content,
			}
		}
	}

	if user != nil {
		kagentReq.UserID = user.Email
		kagentReq.UserName = user.Name
	}

	// Invoke kagent agent with streaming and timeout
	invokeCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()

	contentStreamed := false
	kagentResp, err := s.chatKagentClient.InvokeStream(invokeCtx, kagentReq, func(event KagentStreamEvent) {
		switch event.Type {
		case "tool_call":
			if event.ToolName != "" {
				sse.SendEvent(SSEEvent{Type: "status", Status: "calling_tool", Tool: event.ToolName})
			}
		case "tool_result":
			if event.ToolName != "" {
				sse.SendEvent(SSEEvent{Type: "status", Status: "tool_complete", Tool: event.ToolName})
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
		s.logger.Error("kagent chat invocation failed", "error", err, "agent", s.chatKagentClient.agentName)
		sse.SendStructuredError("AI assistant is temporarily unavailable. Please try again.", ErrorCodeAI)
		return
	}

	// Check for error in response
	if kagentResp.Error != "" {
		s.logger.Error("kagent chat returned error", "error", kagentResp.Error, "agent", s.chatKagentClient.agentName)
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

	s.logger.Info("kagent chat stream completed",
		"agent", s.chatKagentClient.agentName,
		"company_id", uuidToString(companyID),
		"company_name", companyName,
		"context_id", kagentResp.ContextID,
		"message_length", len(req.Message))
}
