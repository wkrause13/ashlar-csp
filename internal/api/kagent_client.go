package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// KagentStreamEvent represents a parsed event from an A2A message/stream response.
type KagentStreamEvent struct {
	Type     string         // "tool_call", "tool_result", "content", "error", "done"
	ToolName string         // Tool name for tool_call/tool_result events
	Content  string         // Text content for content/error events
	Data     map[string]any // Tool result data for tool_result events (function response payload)
}

// KagentStreamCallback is called for each event during streaming.
type KagentStreamCallback func(event KagentStreamEvent)

// KagentClient calls kagent agents via the A2A protocol.
type KagentClient struct {
	controllerURL string
	agentName     string
	namespace     string
	httpClient    *http.Client
	logger        *slog.Logger
}

// KagentRequest is the request body for a kagent A2A invocation.
type KagentRequest struct {
	Message       string                        `json:"message"`
	History       []InsightsConversationMessage `json:"history,omitempty"`
	UserID        string                        `json:"user_id,omitempty"`
	UserName      string                        `json:"user_name,omitempty"`
	FilterContext *KagentFilterContext          `json:"filter_context,omitempty"`
	CompanyID     string                        `json:"company_id,omitempty"`
	CompanyName   string                        `json:"company_name,omitempty"`
	ContextID     string                        `json:"context_id,omitempty"`
}

// KagentFilterContext holds page-level filter state to pass to the kagent agent.
type KagentFilterContext struct {
	ViewName        string   `json:"view_name,omitempty"`
	AccountIDs      []string `json:"account_ids,omitempty"`
	TimeDescription string   `json:"time_description,omitempty"`
	StartTime       string   `json:"start_time,omitempty"`
	EndTime         string   `json:"end_time,omitempty"`
}

// KagentResponse is the parsed response from a kagent A2A invocation.
type KagentResponse struct {
	Content     string   `json:"content,omitempty"`
	Accounts    []any    `json:"accounts,omitempty"`
	ToolsCalled []string `json:"toolsCalled,omitempty"`
	Error       string   `json:"error,omitempty"`
	ContextID   string   `json:"context_id,omitempty"`
}

// a2aRequest is the JSON-RPC 2.0 envelope for A2A message/send.
type a2aRequest struct {
	JSONRPC string    `json:"jsonrpc"`
	Method  string    `json:"method"`
	ID      string    `json:"id"`
	Params  a2aParams `json:"params"`
}

// a2aParams is the params for A2A message/send.
type a2aParams struct {
	Message   a2aMessage `json:"message"`
	ContextID string     `json:"contextId,omitempty"`
}

// a2aMessage is an A2A protocol message.
type a2aMessage struct {
	Role  string    `json:"role"`
	Parts []a2aPart `json:"parts"`
}

// a2aPart is an A2A message part.
type a2aPart struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// NewKagentClient creates a new client for calling kagent agents via A2A.
func NewKagentClient(controllerURL, agentName string, logger *slog.Logger) *KagentClient {
	return &KagentClient{
		controllerURL: controllerURL,
		agentName:     agentName,
		namespace:     "kagent",
		httpClient: &http.Client{
			Timeout: 120 * time.Second,
		},
		logger: logger,
	}
}

// buildA2AMessage constructs the user message text from a KagentRequest,
// embedding company/user/date/filter context into the message for the Declarative agent.
func buildA2AMessage(req KagentRequest) string {
	msg := req.Message

	// Prepend context so the Declarative agent knows which account to query
	var prefix string

	// Always include today's date so the agent can interpret relative time expressions
	prefix += fmt.Sprintf("today: %s\n", time.Now().Format("2006-01-02"))

	if req.CompanyID != "" {
		prefix += fmt.Sprintf("company_id: %s\n", req.CompanyID)
	}
	if req.CompanyName != "" {
		prefix += fmt.Sprintf("company_name: %s\n", req.CompanyName)
	}
	if req.UserID != "" {
		prefix += fmt.Sprintf("user_id: %s\n", req.UserID)
	}
	if req.UserName != "" {
		prefix += fmt.Sprintf("user_name: %s\n", req.UserName)
	}

	// Include conversation history so the agent has context from previous turns.
	// contextId alone does not reliably provide multi-turn memory in kagent.
	if len(req.History) > 0 {
		prefix += "\n--- conversation history ---\n"
		for _, msg := range req.History {
			prefix += fmt.Sprintf("[%s]: %s\n", msg.Role, msg.Content)
		}
		prefix += "--- end history ---\n\n"
	}

	// Include filter context if present (view scope, time range)
	if req.FilterContext != nil {
		if req.FilterContext.ViewName != "" {
			prefix += fmt.Sprintf("filter_view: %s\n", req.FilterContext.ViewName)
		}
		if len(req.FilterContext.AccountIDs) > 0 {
			// Include actual account IDs so the agent can pass them as scope_account_ids
			// to portfolio tools (filter_accounts, search_portfolio_interactions, etc.)
			prefix += fmt.Sprintf("filter_account_ids: %s\n", strings.Join(req.FilterContext.AccountIDs, ","))
		}
		if req.FilterContext.TimeDescription != "" {
			prefix += fmt.Sprintf("filter_time: %s\n", req.FilterContext.TimeDescription)
		}
		if req.FilterContext.StartTime != "" {
			prefix += fmt.Sprintf("filter_start: %s\n", req.FilterContext.StartTime)
		}
		if req.FilterContext.EndTime != "" {
			prefix += fmt.Sprintf("filter_end: %s\n", req.FilterContext.EndTime)
		}
	}

	msg = prefix + "\n" + msg
	return msg
}

// Invoke calls the kagent agent via the A2A protocol and returns the parsed response.
func (c *KagentClient) Invoke(ctx context.Context, req KagentRequest) (*KagentResponse, error) {
	url := fmt.Sprintf("%s/api/a2a/%s/%s/", c.controllerURL, c.namespace, c.agentName)

	a2aReq := a2aRequest{
		JSONRPC: "2.0",
		Method:  "message/send",
		ID:      uuid.New().String(),
		Params: a2aParams{
			Message: a2aMessage{
				Role: "user",
				Parts: []a2aPart{
					{Kind: "text", Text: buildA2AMessage(req)},
				},
			},
			ContextID: req.ContextID,
		},
	}

	reqBody, err := json.Marshal(a2aReq)
	if err != nil {
		return nil, fmt.Errorf("marshaling request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	c.logger.Info("invoking kagent agent",
		"url", url,
		"agent", c.agentName,
		"message_length", len(req.Message))

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("kagent returned status %d: %s", resp.StatusCode, string(body))
	}

	return parseKagentA2AResponse(body), nil
}

// InvokeStream calls the kagent agent via the A2A message/stream protocol,
// emitting events via the callback as they arrive. Returns the final accumulated
// response. Falls back to JSON parsing if the response is not SSE.
func (c *KagentClient) InvokeStream(ctx context.Context, req KagentRequest, callback KagentStreamCallback) (*KagentResponse, error) {
	url := fmt.Sprintf("%s/api/a2a/%s/%s/", c.controllerURL, c.namespace, c.agentName)

	a2aReq := a2aRequest{
		JSONRPC: "2.0",
		Method:  "message/stream",
		ID:      uuid.New().String(),
		Params: a2aParams{
			Message: a2aMessage{
				Role: "user",
				Parts: []a2aPart{
					{Kind: "text", Text: buildA2AMessage(req)},
				},
			},
			ContextID: req.ContextID,
		},
	}

	reqBody, err := json.Marshal(a2aReq)
	if err != nil {
		return nil, fmt.Errorf("marshaling request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	c.logger.Info("invoking kagent agent (stream)",
		"url", url,
		"agent", c.agentName,
		"context_id", req.ContextID,
		"message_length", len(req.Message))

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	// If not SSE, fall back to JSON parsing (same as Invoke)
	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "text/event-stream") {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("reading response: %w", err)
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("kagent returned status %d: %s", resp.StatusCode, string(body))
		}
		return parseKagentA2AResponse(body), nil
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("kagent returned status %d: %s", resp.StatusCode, string(body))
	}

	return c.readSSEStream(resp.Body, callback)
}

// readSSEStream reads an SSE stream from the response body, parses A2A events,
// and invokes the callback for each meaningful event.
//
// A2A streaming sends two event kinds:
//   - "status-update": contains status.state and status.message with tool call parts
//   - "artifact-update": contains artifact.parts with the final text content
func (c *KagentClient) readSSEStream(body io.Reader, callback KagentStreamCallback) (*KagentResponse, error) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 256*1024), 256*1024)

	result := &KagentResponse{}
	var toolsCalled []string

	for scanner.Scan() {
		line := scanner.Text()

		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimPrefix(line, "data:")
		data = strings.TrimLeft(data, " ")

		var rpcResp map[string]any
		if err := json.Unmarshal([]byte(data), &rpcResp); err != nil {
			continue
		}

		// Check for JSON-RPC error
		if errObj, ok := rpcResp["error"].(map[string]any); ok {
			errMsg := "unknown error"
			if msg, ok := errObj["message"].(string); ok {
				errMsg = msg
			}
			result.Error = errMsg
			if callback != nil {
				callback(KagentStreamEvent{Type: "error", Content: errMsg})
			}
			continue
		}

		resultObj, ok := rpcResp["result"].(map[string]any)
		if !ok {
			continue
		}

		// Extract contextId from the first event that carries it
		if result.ContextID == "" {
			if ctxID, ok := resultObj["contextId"].(string); ok && ctxID != "" {
				result.ContextID = ctxID
				c.logger.Info("extracted contextId from A2A stream", "context_id", ctxID)
			}
		}

		kind, _ := resultObj["kind"].(string)
		statusObj, _ := resultObj["status"].(map[string]any)
		state, _ := statusObj["state"].(string)

		c.logger.Info("A2A stream event",
			"kind", kind,
			"state", state,
			"has_contextId", resultObj["contextId"] != nil,
			"has_artifact", resultObj["artifact"] != nil,
			"has_artifacts", resultObj["artifacts"] != nil,
			"has_history", resultObj["history"] != nil,
			"result_keys", mapKeys(resultObj))

		switch kind {
		case "status-update":
			switch state {
			case "working":
				c.processWorkingState(resultObj, callback, &toolsCalled)
			case "completed":
				// Completed status-update may also carry artifacts (handle both paths)
				c.processArtifacts(resultObj, result, callback)
				if callback != nil {
					callback(KagentStreamEvent{Type: "done"})
				}
			case "failed":
				errMsg := extractErrorMessage(statusObj)
				c.logger.Error("agent task failed", "status", statusObj)
				result.Error = errMsg
				if callback != nil {
					callback(KagentStreamEvent{Type: "error", Content: errMsg})
				}
			}

		case "artifact-update":
			// Artifact events carry content in result.artifact.parts[]
			c.processArtifactUpdate(resultObj, result, callback)

		default:
			// Fallback: handle events without a kind field (older format)
			switch state {
			case "working":
				c.processWorkingState(resultObj, callback, &toolsCalled)
			case "completed":
				c.processArtifacts(resultObj, result, callback)
				if callback != nil {
					callback(KagentStreamEvent{Type: "done"})
				}
			case "failed":
				errMsg := extractErrorMessage(statusObj)
				c.logger.Error("agent task failed", "status", statusObj)
				result.Error = errMsg
				if callback != nil {
					callback(KagentStreamEvent{Type: "error", Content: errMsg})
				}
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading SSE stream: %w", err)
	}

	result.ToolsCalled = toolsCalled
	return result, nil
}

// processWorkingState extracts tool call/result events from a status-update
// with state "working". Tool calls are in status.message.parts[].
func (c *KagentClient) processWorkingState(resultObj map[string]any, callback KagentStreamCallback, toolsCalled *[]string) {
	statusObj, _ := resultObj["status"].(map[string]any)

	// Tool calls are in status.message.parts[]
	msgObj, _ := statusObj["message"].(map[string]any)
	if msgObj != nil {
		c.processToolParts(msgObj, callback, toolsCalled)
	}

	// Also check history[] for older A2A format
	history, _ := resultObj["history"].([]any)
	for _, msg := range history {
		msgMap, ok := msg.(map[string]any)
		if !ok {
			continue
		}
		c.processToolParts(msgMap, callback, toolsCalled)
	}
}

// processToolParts scans parts[] of a message for function_call/function_response data parts.
// When a function_response is encountered without a prior function_call for that tool,
// a synthetic tool_call event is emitted first so the frontend shows "Calling X..." status.
func (c *KagentClient) processToolParts(msgMap map[string]any, callback KagentStreamCallback, toolsCalled *[]string) {
	parts, _ := msgMap["parts"].([]any)
	for _, part := range parts {
		p, ok := part.(map[string]any)
		if !ok {
			continue
		}

		// Parts use "kind" or "type" depending on format
		partKind, _ := p["kind"].(string)
		if partKind == "" {
			partKind, _ = p["type"].(string)
		}
		if partKind != "data" {
			continue
		}

		metadata, _ := p["metadata"].(map[string]any)
		kagentType, _ := metadata["kagent_type"].(string)
		funcName := extractFunctionName(p)

		if funcName == "" && (kagentType == "function_call" || kagentType == "function_response") {
			// Log the part structure to diagnose name extraction
			partJSON, _ := json.Marshal(p)
			c.logger.Info("tool part with empty function name",
				"kagent_type", kagentType,
				"part", string(partJSON))
		}

		switch kagentType {
		case "function_call":
			if callback != nil {
				callback(KagentStreamEvent{Type: "tool_call", ToolName: funcName})
			}
			if funcName != "" {
				*toolsCalled = append(*toolsCalled, funcName)
			}
		case "function_response":
			responseData := extractFunctionResponseData(p)
			if responseData != nil {
				c.logger.Info("function_response data extracted",
					"tool", funcName,
					"data_keys", mapKeys(responseData))
			} else {
				// Log the raw part to understand the format
				partJSON, _ := json.Marshal(p)
				c.logger.Info("function_response data extraction returned nil",
					"tool", funcName,
					"raw_part", string(partJSON))
			}
			if callback != nil {
				// Emit synthetic tool_call if we haven't seen a function_call for this tool.
				// Some kagent agents only send function_response parts (no function_call),
				// so the frontend would never see "Calling X..." status without this.
				if funcName != "" && !sliceContains(*toolsCalled, funcName) {
					callback(KagentStreamEvent{Type: "tool_call", ToolName: funcName})
					*toolsCalled = append(*toolsCalled, funcName)
				}
				callback(KagentStreamEvent{
					Type:     "tool_result",
					ToolName: funcName,
					Data:     responseData,
				})
			}
		}
	}
}

// processArtifactUpdate extracts text content from an artifact-update event.
// The content is in result.artifact.parts[] (singular "artifact").
// Delegates to processArtifacts which emits content via callback for streaming.
func (c *KagentClient) processArtifactUpdate(resultObj map[string]any, result *KagentResponse, callback KagentStreamCallback) {
	c.processArtifacts(resultObj, result, callback)
}

// processArtifacts extracts text content from result.artifacts[] (plural, older format)
// or result.artifact (singular). Emits content via callback for streaming.
func (c *KagentClient) processArtifacts(resultObj map[string]any, result *KagentResponse, callback KagentStreamCallback) {
	// Try singular artifact first (status-update with embedded artifact)
	if artifact, ok := resultObj["artifact"].(map[string]any); ok {
		c.extractTextFromPartsWithCallback(artifact, result, callback)
	}

	// Try plural artifacts (older format)
	artifacts, _ := resultObj["artifacts"].([]any)
	for _, artifact := range artifacts {
		a, ok := artifact.(map[string]any)
		if !ok {
			continue
		}
		c.extractTextFromPartsWithCallback(a, result, callback)
	}
}

// extractTextFromPartsWithCallback extracts text from parts and emits via callback.
func (c *KagentClient) extractTextFromPartsWithCallback(artifact map[string]any, result *KagentResponse, callback KagentStreamCallback) {
	parts, _ := artifact["parts"].([]any)
	for _, part := range parts {
		p, ok := part.(map[string]any)
		if !ok {
			continue
		}
		if text, ok := p["text"].(string); ok && text != "" {
			if result.Content != "" {
				result.Content += "\n"
			}
			result.Content += text

			if callback != nil {
				callback(KagentStreamEvent{Type: "content", Content: text})
			}
		}
	}
}

// sliceContains checks if a string slice contains a given value.
func sliceContains(slice []string, val string) bool {
	for _, s := range slice {
		if s == val {
			return true
		}
	}
	return false
}

// mapKeys returns the keys of a map for diagnostic logging.
func mapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// extractFunctionName extracts the function name from a data part's function_call or function_response.
// Checks multiple paths since the name can appear in different locations depending on the A2A implementation.
// extractErrorMessage extracts a human-readable error from an A2A status object.
// It checks status.message (string), status.message.parts[].text, and status.error.
func extractErrorMessage(statusObj map[string]any) string {
	if statusObj == nil {
		return "agent task failed"
	}

	// Try status.error (string)
	if errStr, ok := statusObj["error"].(string); ok && errStr != "" {
		return errStr
	}

	// Try status.message as a string
	if msg, ok := statusObj["message"].(string); ok && msg != "" {
		return msg
	}

	// Try status.message as an object with parts[].text
	if msgObj, ok := statusObj["message"].(map[string]any); ok {
		if parts, ok := msgObj["parts"].([]any); ok {
			for _, p := range parts {
				if part, ok := p.(map[string]any); ok {
					if text, ok := part["text"].(string); ok && text != "" {
						return text
					}
				}
			}
		}
	}

	return "agent task failed"
}

func extractFunctionName(part map[string]any) string {
	// Try data.name directly (kagent puts name at top level of data)
	data, _ := part["data"].(map[string]any)
	if name, ok := data["name"].(string); ok {
		return name
	}

	// Try data.function_call.name / data.function_response.name
	if fc, ok := data["function_call"].(map[string]any); ok {
		if name, ok := fc["name"].(string); ok {
			return name
		}
		// Try data.function_call.id as fallback
		if id, ok := fc["id"].(string); ok {
			return id
		}
	}
	if fr, ok := data["function_response"].(map[string]any); ok {
		if name, ok := fr["name"].(string); ok {
			return name
		}
		if id, ok := fr["id"].(string); ok {
			return id
		}
	}

	// Try functionCall.name / functionResponse.name (camelCase variant)
	if fc, ok := data["functionCall"].(map[string]any); ok {
		if name, ok := fc["name"].(string); ok {
			return name
		}
	}
	if fr, ok := data["functionResponse"].(map[string]any); ok {
		if name, ok := fr["name"].(string); ok {
			return name
		}
	}

	// Try top-level name on the part itself
	if name, ok := part["name"].(string); ok {
		return name
	}

	return ""
}

// extractFunctionResponseData extracts the response payload from a function_response part.
// It handles multiple formats: data.response (object or JSON string) and
// data.function_response.response. Returns nil if no response data is found.
func extractFunctionResponseData(part map[string]any) map[string]any {
	data, _ := part["data"].(map[string]any)
	if data == nil {
		return nil
	}

	// Try data.response directly (kagent top-level format)
	if resp := extractResponseField(data); resp != nil {
		return resp
	}

	// Try data.function_response.response
	if fr, ok := data["function_response"].(map[string]any); ok {
		if resp := extractResponseField(fr); resp != nil {
			return resp
		}
	}

	// Try data.functionResponse.response (camelCase)
	if fr, ok := data["functionResponse"].(map[string]any); ok {
		if resp := extractResponseField(fr); resp != nil {
			return resp
		}
	}

	return nil
}

// extractResponseField extracts a "response" field that may be a map or a JSON string.
func extractResponseField(obj map[string]any) map[string]any {
	switch resp := obj["response"].(type) {
	case map[string]any:
		return resp
	case string:
		// Try to parse JSON string
		var parsed map[string]any
		if json.Unmarshal([]byte(resp), &parsed) == nil {
			return parsed
		}
	}
	return nil
}

// parseKagentA2AResponse parses a kagent A2A JSON-RPC response, extracting
// text content from the result artifacts.
func parseKagentA2AResponse(body []byte) *KagentResponse {
	result := &KagentResponse{}

	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		result.Content = string(body)
		return result
	}

	// Check for JSON-RPC error
	if errObj, ok := raw["error"].(map[string]any); ok {
		if msg, ok := errObj["message"].(string); ok {
			result.Error = msg
		}
		if data, ok := errObj["data"].(string); ok && result.Error != "" {
			result.Error += ": " + data
		}
		return result
	}

	// Extract contextId and content from A2A result
	if resultObj, ok := raw["result"].(map[string]any); ok {
		if ctxID, ok := resultObj["contextId"].(string); ok && ctxID != "" {
			result.ContextID = ctxID
		}

		if artifacts, ok := resultObj["artifacts"].([]any); ok {
			for _, artifact := range artifacts {
				if a, ok := artifact.(map[string]any); ok {
					if parts, ok := a["parts"].([]any); ok {
						for _, part := range parts {
							if p, ok := part.(map[string]any); ok {
								if text, ok := p["text"].(string); ok && text != "" {
									if result.Content != "" {
										result.Content += "\n"
									}
									result.Content += text
								}
							}
						}
					}
				}
			}
		}
	}

	// Fallback: try flat content/message/output fields
	if result.Content == "" {
		if content, ok := raw["content"].(string); ok && content != "" {
			result.Content = content
		} else if msg, ok := raw["message"].(string); ok && msg != "" {
			result.Content = msg
		} else if output, ok := raw["output"].(string); ok && output != "" {
			result.Content = output
		}
	}

	return result
}
