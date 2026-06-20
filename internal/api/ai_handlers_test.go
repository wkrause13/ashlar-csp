package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/solo-io/customer360/internal/ai"
)

// TestHandleAISearch_Unavailable verifies that the search endpoint returns
// the correct error code when AI services are not configured/unavailable.
func TestHandleAISearch_Unavailable(t *testing.T) {
	// Create server without configuring AI (simulates unavailability)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger)

	requestBody := map[string]interface{}{
		"query": "test query",
		"limit": 5,
	}
	body, _ := json.Marshal(requestBody)

	req := httptest.NewRequest("POST", "/api/ai/search", bytes.NewBuffer(body))
	rr := httptest.NewRecorder()

	server.handleAISearch(rr, req)

	// Expect 503 Service Unavailable
	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)

	var response map[string]string
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)

	// Verify structured error for frontend handling (Story 5.4)
	assert.Equal(t, "AI_UNAVAILABLE", response["code"])
	assert.Contains(t, response["error"], "not configured")
}

// TestHandleAIChat_Unavailable verifies that the chat endpoint returns
// the correct error code when AI services are not configured/unavailable.
func TestHandleAIChat_Unavailable(t *testing.T) {
	// Create server without configuring AI
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger)

	requestBody := map[string]interface{}{
		"message": "hello",
		"companyContext": map[string]interface{}{
			"id":   "00000000-0000-0000-0000-000000000001",
			"name": "Test Account",
		},
	}
	body, _ := json.Marshal(requestBody)

	req := httptest.NewRequest("POST", "/api/ai/chat", bytes.NewBuffer(body))
	rr := httptest.NewRecorder()

	server.handleAIChat(rr, req)

	// Expect 503 Service Unavailable
	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)

	var response map[string]string
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)

	// Verify structured error for frontend handling (Story 5.4)
	assert.Equal(t, "AI_UNAVAILABLE", response["code"])
	assert.Contains(t, response["error"], "not configured")
}

// TestHandleAIChatStream_Unavailable verifies that the streaming chat endpoint
// returns the correct error code when AI services are not configured/unavailable.
func TestHandleAIChatStream_Unavailable(t *testing.T) {
	// Create server without configuring AI
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger)

	requestBody := map[string]interface{}{
		"message": "hello",
		"companyContext": map[string]interface{}{
			"id":   "00000000-0000-0000-0000-000000000001",
			"name": "Test Account",
		},
	}
	body, _ := json.Marshal(requestBody)

	req := httptest.NewRequest("POST", "/api/ai/chat/stream", bytes.NewBuffer(body))
	rr := httptest.NewRecorder()

	server.handleAIChatStream(rr, req)

	// Expect 503 Service Unavailable
	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)

	var response map[string]string
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)

	// Verify structured error for frontend handling (Story 5.4)
	assert.Equal(t, "AI_UNAVAILABLE", response["code"])
	assert.Contains(t, response["error"], "not configured")
}

type fakeToolLoopGeminiClient struct {
	requests []ai.GeminiChatWithToolsRequest
}

func (f *fakeToolLoopGeminiClient) ChatWithTools(ctx context.Context, req ai.GeminiChatWithToolsRequest) (*ai.ChatResult, []ai.GeminiFunctionCall, []*ai.GeminiContent, error) {
	f.requests = append(f.requests, req)

	if len(req.Tools) == 0 {
		return &ai.ChatResult{
			Response:         "Final answer from gathered tool results.",
			PromptTokens:     5,
			CompletionTokens: 2,
		}, nil, nil, nil
	}

	return &ai.ChatResult{
			PromptTokens:     10,
			CompletionTokens: 1,
		},
		[]ai.GeminiFunctionCall{
			{Name: "unknown_tool", Args: map[string]interface{}{}},
		},
		[]*ai.GeminiContent{ai.BuildGeminiModelContent("I need another tool.")},
		nil
}

func TestRunAccountChatToolLoop_ForcesFinalAnswerAfterToolLimit(t *testing.T) {
	client := &fakeToolLoopGeminiClient{}
	toolCtx := &toolExecutorContext{
		server: NewServer(nil, slog.New(slog.NewTextHandler(io.Discard, nil))),
	}

	result, err := runAccountChatToolLoop(context.Background(), client, toolCtx, accountChatLoopConfig{
		systemPrompt:  "You are helping with an account.",
		contents:      []*ai.GeminiContent{ai.BuildGeminiUserContent("Summarize the account.")},
		tools:         []ai.GeminiTool{{Name: "unknown_tool"}},
		maxIterations: 2,
		maxTokens:     4096,
	})

	assert.NoError(t, err)
	assert.Equal(t, "Final answer from gathered tool results.", result.finalResponse)
	assert.True(t, result.exhaustedToolIterations)
	assert.Len(t, client.requests, 3)
	assert.Len(t, client.requests[0].Tools, 1)
	assert.Len(t, client.requests[1].Tools, 1)
	assert.Empty(t, client.requests[2].Tools, "final pass should disable tools")
	assert.Contains(t, client.requests[2].SystemPrompt, "Do not call any more tools")
	assert.Equal(t, 25, result.totalPromptTokens)
	assert.Equal(t, 4, result.totalCompletionTokens)
}

type scriptedToolLoopGeminiClient struct {
	requests  []ai.GeminiChatWithToolsRequest
	responses []scriptedToolLoopGeminiResponse
}

type scriptedToolLoopGeminiResponse struct {
	result        *ai.ChatResult
	functionCalls []ai.GeminiFunctionCall
	content       []*ai.GeminiContent
	err           error
}

func (s *scriptedToolLoopGeminiClient) ChatWithTools(ctx context.Context, req ai.GeminiChatWithToolsRequest) (*ai.ChatResult, []ai.GeminiFunctionCall, []*ai.GeminiContent, error) {
	s.requests = append(s.requests, req)
	if len(s.requests) > len(s.responses) {
		return &ai.ChatResult{Response: "unexpected extra request"}, nil, nil, nil
	}

	resp := s.responses[len(s.requests)-1]
	return resp.result, resp.functionCalls, resp.content, resp.err
}

func TestRunAccountChatToolLoop_ForcesFinalAnswerAfterEmptyTerminalResponse(t *testing.T) {
	client := &scriptedToolLoopGeminiClient{
		responses: []scriptedToolLoopGeminiResponse{
			{
				result: &ai.ChatResult{
					PromptTokens:     10,
					CompletionTokens: 1,
				},
				functionCalls: []ai.GeminiFunctionCall{
					{Name: "unknown_tool", Args: map[string]interface{}{}},
				},
				content: []*ai.GeminiContent{ai.BuildGeminiModelContent("I need a tool.")},
			},
			{
				result: &ai.ChatResult{
					PromptTokens:     100,
					CompletionTokens: 4096,
					FinishReason:     "MAX_TOKENS",
				},
			},
			{
				result: &ai.ChatResult{
					Response:         "Final answer from gathered tool results.",
					PromptTokens:     25,
					CompletionTokens: 4,
					FinishReason:     "STOP",
				},
			},
		},
	}
	toolCtx := &toolExecutorContext{
		server: NewServer(nil, slog.New(slog.NewTextHandler(io.Discard, nil))),
	}

	result, err := runAccountChatToolLoop(context.Background(), client, toolCtx, accountChatLoopConfig{
		systemPrompt:  "You are helping with an account.",
		contents:      []*ai.GeminiContent{ai.BuildGeminiUserContent("Write an architecture summary.")},
		tools:         []ai.GeminiTool{{Name: "unknown_tool"}},
		maxIterations: 5,
		maxTokens:     4096,
	})

	require.NoError(t, err)
	assert.Equal(t, "Final answer from gathered tool results.", result.finalResponse)
	assert.False(t, result.exhaustedToolIterations)
	require.Len(t, client.requests, 3)
	assert.Len(t, client.requests[0].Tools, 1)
	assert.Len(t, client.requests[1].Tools, 1)
	assert.Empty(t, client.requests[2].Tools, "empty terminal response retry should disable tools")
	assert.Contains(t, client.requests[2].SystemPrompt, "previous model turn returned no text")
	assert.Equal(t, 135, result.totalPromptTokens)
	assert.Equal(t, 4101, result.totalCompletionTokens)
}
