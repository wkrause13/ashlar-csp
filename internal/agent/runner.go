package agent

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/runner"
	"google.golang.org/adk/session"
	"google.golang.org/genai"
)

const (
	// DefaultAppName is the application name for session management
	DefaultAppName = "customer360-insights"
	// DefaultUserID is used when no user context is provided
	DefaultUserID = "default"
)

// Runner executes the insights agent with event loop handling.
// It maintains a persistent ADK session for multi-turn conversations.
type Runner struct {
	agent          agent.Agent
	agentSession   *Session
	logger         *slog.Logger
	maxIter        int
	sessionService session.Service
	adkRunner      *runner.Runner
	appName        string
	sessionID      string // Persisted across calls for conversation history
}

// NewRunner creates a new runner for the insights agent
func NewRunner(adkAgent agent.Agent, agentSession *Session, logger *slog.Logger, maxIter int) *Runner {
	return &Runner{
		agent:        adkAgent,
		agentSession: agentSession,
		logger:       logger,
		maxIter:      maxIter,
		appName:      DefaultAppName,
	}
}

// Run executes a query through the agent and returns the response.
// The ADK session is created on the first call and reused for subsequent calls,
// preserving conversation history across turns.
func (r *Runner) Run(ctx context.Context, query string) (*QueryResponse, error) {
	startTime := time.Now()

	// Track tool calls and iterations
	var toolCalls []string
	iterations := 0

	// Initialize session service if needed
	if r.sessionService == nil {
		r.sessionService = session.InMemoryService()
	}

	// Create or get session (use thread-safe getter to avoid data race)
	userID, _ := r.agentSession.GetUserContext()
	if userID == "" {
		userID = DefaultUserID
	}

	// Create session once and reuse across calls for multi-turn conversations
	if r.sessionID == "" {
		createResp, err := r.sessionService.Create(ctx, &session.CreateRequest{
			AppName: r.appName,
			UserID:  userID,
		})
		if err != nil {
			return nil, fmt.Errorf("creating session: %w", err)
		}
		r.sessionID = createResp.Session.ID()
		r.logger.Info("created new ADK session", "session_id", r.sessionID)
	}
	sessionID := r.sessionID

	// Initialize ADK runner if needed
	var err error
	if r.adkRunner == nil {
		r.adkRunner, err = runner.New(runner.Config{
			AppName:        r.appName,
			Agent:          r.agent,
			SessionService: r.sessionService,
		})
		if err != nil {
			return nil, fmt.Errorf("creating runner: %w", err)
		}
	}

	// Create user message
	userMsg := genai.NewContentFromText(query, genai.RoleUser)

	// Configure run
	runConfig := agent.RunConfig{
		StreamingMode: agent.StreamingModeNone,
	}

	// Execute the agent and collect events
	var responseContent string
	for event, err := range r.adkRunner.Run(ctx, userID, sessionID, userMsg, runConfig) {
		if err != nil {
			r.logger.Error("agent event error", "error", err, "iteration", iterations)
			continue
		}

		iterations++

		// Extract tool calls from function call events
		if event.LLMResponse.Content != nil {
			for _, part := range event.LLMResponse.Content.Parts {
				if part.FunctionCall != nil {
					toolCalls = append(toolCalls, part.FunctionCall.Name)
					r.logger.Info("tool called",
						"tool", part.FunctionCall.Name,
						"iteration", iterations,
					)
				}
				// Collect response text
				if part.Text != "" && !event.LLMResponse.Partial {
					responseContent = part.Text
				}
			}
		}
	}

	duration := time.Since(startTime)
	r.logger.Info("agent execution completed",
		"duration_ms", duration.Milliseconds(),
		"iterations", iterations,
		"tool_calls", len(toolCalls),
	)

	return &QueryResponse{
		Content:    responseContent,
		ToolCalls:  toolCalls,
		Iterations: iterations,
	}, nil
}

// RunStreaming executes a query with streaming response (for real-time UI)
func (r *Runner) RunStreaming(ctx context.Context, query string, onEvent func(event StreamEvent)) error {
	startTime := time.Now()

	// Emit thinking event
	onEvent(StreamEvent{Type: EventTypeStatus, Status: "thinking"})

	// Track tool calls and iterations
	var toolCalls []string
	iterations := 0

	// Initialize session service if needed
	if r.sessionService == nil {
		r.sessionService = session.InMemoryService()
	}

	// Create or get session (use thread-safe getter to avoid data race)
	userID, _ := r.agentSession.GetUserContext()
	if userID == "" {
		userID = DefaultUserID
	}

	// Create session once and reuse across calls for multi-turn conversations
	if r.sessionID == "" {
		createResp, err := r.sessionService.Create(ctx, &session.CreateRequest{
			AppName: r.appName,
			UserID:  userID,
		})
		if err != nil {
			onEvent(StreamEvent{
				Type:  EventTypeError,
				Error: fmt.Sprintf("Failed to create session: %v", err),
			})
			return err
		}
		r.sessionID = createResp.Session.ID()
		r.logger.Info("created new ADK session (streaming)", "session_id", r.sessionID)
	}
	sessionID := r.sessionID

	// Initialize ADK runner if needed
	var err error
	if r.adkRunner == nil {
		r.adkRunner, err = runner.New(runner.Config{
			AppName:        r.appName,
			Agent:          r.agent,
			SessionService: r.sessionService,
		})
		if err != nil {
			onEvent(StreamEvent{
				Type:  EventTypeError,
				Error: fmt.Sprintf("Failed to create runner: %v", err),
			})
			return err
		}
	}

	// Create user message
	userMsg := genai.NewContentFromText(query, genai.RoleUser)

	// Configure run with streaming
	runConfig := agent.RunConfig{
		StreamingMode: agent.StreamingModeSSE,
	}

	// Execute the agent and emit events
	var responseContent string
	for event, err := range r.adkRunner.Run(ctx, userID, sessionID, userMsg, runConfig) {
		if err != nil {
			onEvent(StreamEvent{
				Type:  EventTypeError,
				Error: fmt.Sprintf("Agent error: %v", err),
			})
			continue
		}

		iterations++

		// Process event content
		if event.LLMResponse.Content != nil {
			for _, part := range event.LLMResponse.Content.Parts {
				// Emit tool call events
				if part.FunctionCall != nil {
					toolCalls = append(toolCalls, part.FunctionCall.Name)
					onEvent(StreamEvent{
						Type:   EventTypeStatus,
						Status: "calling_tool",
						Tool:   part.FunctionCall.Name,
					})
				}

				// Emit tool result events
				if part.FunctionResponse != nil {
					onEvent(StreamEvent{
						Type:   EventTypeStatus,
						Status: "tool_complete",
						Tool:   part.FunctionResponse.Name,
					})

					// Check for accounts data
					if accounts := extractAccountsFromResult(part.FunctionResponse.Response); accounts != nil {
						onEvent(StreamEvent{
							Type:     EventTypeAccounts,
							Accounts: accounts,
						})
					}
				}

				// Collect response text
				if part.Text != "" {
					if event.LLMResponse.Partial {
						// Stream partial text
						onEvent(StreamEvent{
							Type:    EventTypeResponse,
							Content: part.Text,
						})
					} else {
						responseContent = part.Text
					}
				}
			}
		}
	}

	duration := time.Since(startTime)
	r.logger.Info("streaming execution completed",
		"duration_ms", duration.Milliseconds(),
		"iterations", iterations,
		"tool_calls", len(toolCalls),
	)

	// Emit final response if not streamed
	if responseContent != "" {
		onEvent(StreamEvent{
			Type:    EventTypeResponse,
			Content: responseContent,
		})
	}

	return nil
}

// StreamEvent represents an event during streaming execution
type StreamEvent struct {
	// Type is the event type
	Type EventType

	// Status is the current status (for status events)
	Status string

	// Tool is the tool name (for tool events)
	Tool string

	// Content is the text content (for response events)
	Content string

	// Accounts is the accounts data (for accounts events)
	Accounts []map[string]any

	// Error is the error message (for error events)
	Error string
}

// EventType represents the type of stream event
type EventType string

const (
	// EventTypeStatus indicates a status update
	EventTypeStatus EventType = "status"

	// EventTypeAccounts indicates accounts data
	EventTypeAccounts EventType = "accounts"

	// EventTypeResponse indicates the final response
	EventTypeResponse EventType = "response"

	// EventTypeError indicates an error
	EventTypeError EventType = "error"
)

// extractAccountsFromResult extracts accounts data from a tool result
func extractAccountsFromResult(result any) []map[string]any {
	if result == nil {
		return nil
	}

	// Try to extract accounts from various result formats
	switch r := result.(type) {
	case map[string]any:
		if accounts, ok := r["accounts"].([]map[string]any); ok {
			return accounts
		}
		if accounts, ok := r["accounts"].([]any); ok {
			return convertToMapSlice(accounts)
		}
	}

	return nil
}

// convertToMapSlice converts []any to []map[string]any
func convertToMapSlice(slice []any) []map[string]any {
	result := make([]map[string]any, 0, len(slice))
	for _, item := range slice {
		if m, ok := item.(map[string]any); ok {
			result = append(result, m)
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}
