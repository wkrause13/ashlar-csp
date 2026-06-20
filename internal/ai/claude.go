package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2/google"
)

const (
	// ClaudeSonnetModel is Claude Sonnet 4.5 on Vertex AI
	ClaudeSonnetModel = "claude-sonnet-4-5@20250929"
	// ClaudeOpusModel is Claude Opus 4.5 on Vertex AI
	ClaudeOpusModel = "claude-opus-4-5@20251101"
	// ClaudeModel is the default Claude model (Opus 4.5)
	ClaudeModel = ClaudeOpusModel
	// ClaudeLocation for the model endpoint
	ClaudeLocation = "us-east5"
	// AnthropicVersion required for Vertex AI
	AnthropicVersion = "vertex-2023-10-16"
)

// LLMClient defines the interface for interacting with an LLM (Claude, etc).
// This interface enables mocking for unit tests.
type LLMClient interface {
	// Chat sends a message to the LLM and returns the response
	Chat(ctx context.Context, systemPrompt string, messages []ChatMessage) (*ChatResult, error)
	// ChatWithTools sends a message with tool definitions and returns the response
	ChatWithTools(ctx context.Context, req ChatWithToolsRequest) (*ChatResult, []ClaudeContentPart, error)
}

// Ensure ClaudeClient implements LLMClient
var _ LLMClient = (*ClaudeClient)(nil)

// Ensure RetryableClaudeClient implements LLMClient
var _ LLMClient = (*RetryableClaudeClient)(nil)

// ClaudeClient interfaces with Vertex AI for Claude chat completions
type ClaudeClient struct {
	projectID  string
	location   string
	httpClient *http.Client
}

// NewClaudeClient creates a new Vertex AI Claude client
// Uses Application Default Credentials for authentication
func NewClaudeClient(ctx context.Context, projectID string) (*ClaudeClient, error) {
	client, err := google.DefaultClient(ctx, "https://www.googleapis.com/auth/cloud-platform")
	if err != nil {
		return nil, fmt.Errorf("creating authenticated client: %w", err)
	}

	// Add reasonable timeout to the HTTP client
	client.Timeout = 5 * time.Minute

	return &ClaudeClient{
		projectID:  projectID,
		location:   ClaudeLocation,
		httpClient: client,
	}, nil
}

// claudeRequest is the request format for Claude on Vertex AI
type claudeRequest struct {
	AnthropicVersion string          `json:"anthropic_version"`
	Messages         []ClaudeMessage `json:"messages"`
	System           string          `json:"system,omitempty"`
	MaxTokens        int             `json:"max_tokens"`
	Temperature      float32         `json:"temperature,omitempty"`
	Tools            []Tool          `json:"tools,omitempty"`
}

// ClaudeMessage represents a message in the conversation (exported for tool use)
type ClaudeMessage struct {
	Role    string               `json:"role"`
	Content claudeMessageContent `json:"content"`
}

// claudeMessageContent can be either a string or an array of content parts
type claudeMessageContent []ClaudeContentPart

// MarshalJSON handles serialization - simple strings become text content parts
func (c claudeMessageContent) MarshalJSON() ([]byte, error) {
	if len(c) == 1 && c[0].Type == "text" && c[0].ToolUseID == "" {
		// Simple text message
		return json.Marshal(c[0].Text)
	}
	// Array of content parts
	return json.Marshal([]ClaudeContentPart(c))
}

// claudeResponse is the response format from Claude on Vertex AI
type claudeResponse struct {
	ID           string              `json:"id"`
	Type         string              `json:"type"`
	Role         string              `json:"role"`
	Content      []ClaudeContentPart `json:"content"`
	Model        string              `json:"model"`
	StopReason   string              `json:"stop_reason"`
	StopSequence *string             `json:"stop_sequence"`
	Usage        claudeUsage         `json:"usage"`
	Error        *claudeError        `json:"error,omitempty"`
}

// ClaudeContentPart represents a part of a message (text, tool_use, or tool_result)
type ClaudeContentPart struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	// Tool use fields (when type is "tool_use")
	ToolUseID string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	// Tool result fields (when type is "tool_result")
	ToolResultID string `json:"tool_use_id,omitempty"`
	Content      string `json:"content,omitempty"`
	IsError      bool   `json:"is_error,omitempty"`
}

type claudeUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type claudeError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// ChatMessage represents a message in a conversation
type ChatMessage struct {
	Role    string // "user" or "assistant"
	Content string
}

// ToolCall represents a tool invocation from Claude
type ToolCall struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// ChatResult contains the response and metadata
type ChatResult struct {
	Response         string
	ToolCalls        []ToolCall // Non-empty when stop_reason is "tool_use"
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	ThoughtTokens    int
	FinishReason     string
}

// Chat sends a message to Claude and returns the response
func (c *ClaudeClient) Chat(ctx context.Context, systemPrompt string, messages []ChatMessage) (*ChatResult, error) {
	endpoint := fmt.Sprintf(
		"https://%s-aiplatform.googleapis.com/v1/projects/%s/locations/%s/publishers/anthropic/models/%s:rawPredict",
		c.location, c.projectID, c.location, ClaudeModel,
	)

	// Build request
	apiReq := claudeRequest{
		AnthropicVersion: AnthropicVersion,
		Messages:         make([]ClaudeMessage, 0, len(messages)),
		MaxTokens:        8192, // Increased for structured summaries
		Temperature:      0.7,
	}

	// Add system prompt if provided
	if systemPrompt != "" {
		apiReq.System = systemPrompt
	}

	// Add conversation messages
	for _, msg := range messages {
		apiReq.Messages = append(apiReq.Messages, ClaudeMessage{
			Role:    msg.Role,
			Content: []ClaudeContentPart{{Type: "text", Text: msg.Content}},
		})
	}

	jsonBody, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("marshaling request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(jsonBody))
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	startTime := time.Now()
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("sending request after %v: %w", time.Since(startTime).Round(time.Second), err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var claudeResp claudeResponse
	if err := json.Unmarshal(body, &claudeResp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	if claudeResp.Error != nil {
		return nil, fmt.Errorf("API error: %s (%s)", claudeResp.Error.Message, claudeResp.Error.Type)
	}

	// Extract text from content parts
	var responseBuilder strings.Builder
	for _, part := range claudeResp.Content {
		if part.Type == "text" {
			responseBuilder.WriteString(part.Text)
		}
	}

	result := &ChatResult{
		Response:         responseBuilder.String(),
		PromptTokens:     claudeResp.Usage.InputTokens,
		CompletionTokens: claudeResp.Usage.OutputTokens,
		TotalTokens:      claudeResp.Usage.InputTokens + claudeResp.Usage.OutputTokens,
		FinishReason:     claudeResp.StopReason,
	}

	return result, nil
}

// ChatWithToolsRequest contains all parameters for a tool-enabled chat
type ChatWithToolsRequest struct {
	SystemPrompt string
	Messages     []ClaudeMessage
	Tools        []Tool
	MaxTokens    int
}

// ChatWithTools sends a message to Claude with tool definitions and returns the response
// This is the low-level method that handles tool_use responses
func (c *ClaudeClient) ChatWithTools(ctx context.Context, req ChatWithToolsRequest) (*ChatResult, []ClaudeContentPart, error) {
	endpoint := fmt.Sprintf(
		"https://%s-aiplatform.googleapis.com/v1/projects/%s/locations/%s/publishers/anthropic/models/%s:rawPredict",
		c.location, c.projectID, c.location, ClaudeModel,
	)

	maxTokens := req.MaxTokens
	if maxTokens == 0 {
		maxTokens = 4096
	}

	// Build request
	apiReq := claudeRequest{
		AnthropicVersion: AnthropicVersion,
		Messages:         req.Messages,
		MaxTokens:        maxTokens,
		Temperature:      0.7,
		Tools:            req.Tools,
	}

	if req.SystemPrompt != "" {
		apiReq.System = req.SystemPrompt
	}

	jsonBody, err := json.Marshal(apiReq)
	if err != nil {
		return nil, nil, fmt.Errorf("marshaling request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(jsonBody))
	if err != nil {
		return nil, nil, fmt.Errorf("creating request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, nil, fmt.Errorf("sending request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var claudeResp claudeResponse
	if err := json.Unmarshal(body, &claudeResp); err != nil {
		return nil, nil, fmt.Errorf("parsing response: %w", err)
	}

	if claudeResp.Error != nil {
		return nil, nil, fmt.Errorf("API error: %s (%s)", claudeResp.Error.Message, claudeResp.Error.Type)
	}

	// Extract text and tool calls from content parts
	var responseBuilder strings.Builder
	var toolCalls []ToolCall

	for _, part := range claudeResp.Content {
		switch part.Type {
		case "text":
			responseBuilder.WriteString(part.Text)
		case "tool_use":
			toolCalls = append(toolCalls, ToolCall{
				ID:    part.ToolUseID,
				Name:  part.Name,
				Input: part.Input,
			})
		}
	}

	result := &ChatResult{
		Response:         responseBuilder.String(),
		ToolCalls:        toolCalls,
		PromptTokens:     claudeResp.Usage.InputTokens,
		CompletionTokens: claudeResp.Usage.OutputTokens,
		TotalTokens:      claudeResp.Usage.InputTokens + claudeResp.Usage.OutputTokens,
		FinishReason:     claudeResp.StopReason,
	}

	return result, claudeResp.Content, nil
}

// BuildToolResultMessage creates a user message containing tool results
func BuildToolResultMessage(results []ToolResult) ClaudeMessage {
	parts := make([]ClaudeContentPart, 0, len(results))
	for _, r := range results {
		parts = append(parts, ClaudeContentPart{
			Type:         "tool_result",
			ToolResultID: r.ToolUseID,
			Content:      r.Content,
			IsError:      r.IsError,
		})
	}
	return ClaudeMessage{
		Role:    "user",
		Content: parts,
	}
}

// BuildAssistantMessage creates an assistant message from raw content parts
func BuildAssistantMessage(content []ClaudeContentPart) ClaudeMessage {
	return ClaudeMessage{
		Role:    "assistant",
		Content: content,
	}
}

// BuildUserMessage creates a simple user text message
func BuildUserMessage(text string) ClaudeMessage {
	return ClaudeMessage{
		Role:    "user",
		Content: []ClaudeContentPart{{Type: "text", Text: text}},
	}
}

// RetryableClaudeClient wraps ClaudeClient with retry logic
type RetryableClaudeClient struct {
	client      *ClaudeClient
	maxRetries  int
	initialWait time.Duration
}

// NewRetryableClaudeClient creates a client with retry logic
func NewRetryableClaudeClient(ctx context.Context, projectID string) (*RetryableClaudeClient, error) {
	client, err := NewClaudeClient(ctx, projectID)
	if err != nil {
		return nil, err
	}

	return &RetryableClaudeClient{
		client:      client,
		maxRetries:  3,
		initialWait: 500 * time.Millisecond,
	}, nil
}

// Chat sends a message with automatic retries
func (r *RetryableClaudeClient) Chat(ctx context.Context, systemPrompt string, messages []ChatMessage) (*ChatResult, error) {
	var lastErr error
	wait := r.initialWait

	for attempt := 0; attempt < r.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
			wait *= 2
		}

		result, err := r.client.Chat(ctx, systemPrompt, messages)
		if err == nil {
			return result, nil
		}

		lastErr = err

		if !isRetryableClaudeError(err) {
			return nil, err
		}
	}

	return nil, fmt.Errorf("max retries exceeded: %w", lastErr)
}

// ChatWithTools sends a message with tools and automatic retries
func (r *RetryableClaudeClient) ChatWithTools(ctx context.Context, req ChatWithToolsRequest) (*ChatResult, []ClaudeContentPart, error) {
	var lastErr error
	wait := r.initialWait

	for attempt := 0; attempt < r.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			case <-time.After(wait):
			}
			wait *= 2
		}

		result, content, err := r.client.ChatWithTools(ctx, req)
		if err == nil {
			return result, content, nil
		}

		lastErr = err

		if !isRetryableClaudeError(err) {
			return nil, nil, err
		}
	}

	return nil, nil, fmt.Errorf("max retries exceeded: %w", lastErr)
}

// isRetryableClaudeError checks if an error should trigger a retry
func isRetryableClaudeError(err error) bool {
	errStr := strings.ToLower(err.Error())
	retryablePatterns := []string{
		"429", "500", "502", "503", "504",
		"rate limit", "quota", "throttl",
		"connection", "timeout", "unavailable",
		"overloaded",
	}
	for _, pattern := range retryablePatterns {
		if strings.Contains(errStr, pattern) {
			return true
		}
	}
	return false
}
