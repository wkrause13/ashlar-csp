package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/triggers"
)

// AgentHandler defines the interface for executing an agent
// Implementations of this interface perform the actual agent work
type AgentHandler interface {
	// Name returns the agent's unique identifier
	Name() string

	// Execute runs the agent with the given parameters and entity context
	Execute(ctx context.Context, entity triggers.Entity, params map[string]interface{}) (*AgentResult, error)

	// Description returns a human-readable description of what the agent does
	Description() string
}

// AgentResult represents the result of an agent execution
type AgentResult struct {
	Success      bool                   `json:"success"`
	Message      string                 `json:"message,omitempty"`
	OutputData   map[string]interface{} `json:"output_data,omitempty"`
	DurationMs   int64                  `json:"duration_ms"`
	ErrorMessage string                 `json:"error_message,omitempty"`
}

// AgentRegistry manages available agents
type AgentRegistry struct {
	agents map[string]AgentHandler
	logger *slog.Logger
}

// NewAgentRegistry creates a new agent registry
func NewAgentRegistry(logger *slog.Logger) *AgentRegistry {
	return &AgentRegistry{
		agents: make(map[string]AgentHandler),
		logger: logger,
	}
}

// Register adds an agent handler to the registry
func (r *AgentRegistry) Register(handler AgentHandler) {
	r.agents[handler.Name()] = handler
	r.logger.Info("registered agent", "name", handler.Name())
}

// Get retrieves an agent handler by name
func (r *AgentRegistry) Get(name string) (AgentHandler, bool) {
	handler, ok := r.agents[name]
	return handler, ok
}

// List returns all registered agent names
func (r *AgentRegistry) List() []string {
	names := make([]string, 0, len(r.agents))
	for name := range r.agents {
		names = append(names, name)
	}
	return names
}

// AgentExecutor executes agent invocation actions
type AgentExecutor struct {
	queries  db.Querier
	registry *AgentRegistry
	logger   *slog.Logger
}

// NewAgentExecutor creates a new agent executor
func NewAgentExecutor(queries db.Querier, registry *AgentRegistry, logger *slog.Logger) *AgentExecutor {
	return &AgentExecutor{
		queries:  queries,
		registry: registry,
		logger:   logger,
	}
}

// Type returns the action type
func (e *AgentExecutor) Type() triggers.ActionType {
	return triggers.ActionTypeAgentInvocation
}

// Execute invokes an agent
func (e *AgentExecutor) Execute(
	ctx context.Context,
	trigger *triggers.Trigger,
	entity triggers.Entity,
	action triggers.Action,
) (*triggers.ActionResult, error) {
	var cfg triggers.AgentInvocationConfig
	if err := json.Unmarshal(action.Config, &cfg); err != nil {
		return nil, fmt.Errorf("parsing agent_invocation config: %w", err)
	}

	if cfg.AgentName == "" {
		return nil, fmt.Errorf("agent_name is required for agent_invocation action")
	}

	// Look up the agent handler
	handler, ok := e.registry.Get(cfg.AgentName)
	if !ok {
		return &triggers.ActionResult{
			ActionType:   triggers.ActionTypeAgentInvocation,
			Status:       triggers.ExecutionStatusFailed,
			ErrorMessage: fmt.Sprintf("agent not found: %s", cfg.AgentName),
		}, nil
	}

	e.logger.Info("invoking agent",
		"triggerID", trigger.ID,
		"triggerName", trigger.Name,
		"agentName", cfg.AgentName,
		"entityID", entity.ID,
	)

	// Execute the agent
	startTime := time.Now()
	result, err := handler.Execute(ctx, entity, cfg.Parameters)
	duration := time.Since(startTime)

	if err != nil {
		e.logger.Error("agent execution failed",
			"agentName", cfg.AgentName,
			"entityID", entity.ID,
			"error", err,
			"duration", duration,
		)
		return &triggers.ActionResult{
			ActionType:   triggers.ActionTypeAgentInvocation,
			Status:       triggers.ExecutionStatusFailed,
			ErrorMessage: err.Error(),
			Response: map[string]interface{}{
				"agent_name":  cfg.AgentName,
				"duration_ms": duration.Milliseconds(),
			},
		}, nil
	}

	if result == nil {
		result = &AgentResult{
			Success:    true,
			Message:    "Agent completed",
			DurationMs: duration.Milliseconds(),
		}
	}

	e.logger.Info("agent execution completed",
		"agentName", cfg.AgentName,
		"entityID", entity.ID,
		"success", result.Success,
		"duration", duration,
	)

	status := triggers.ExecutionStatusSuccess
	if !result.Success {
		status = triggers.ExecutionStatusFailed
	}

	return &triggers.ActionResult{
		ActionType:   triggers.ActionTypeAgentInvocation,
		Status:       status,
		ErrorMessage: result.ErrorMessage,
		Response: map[string]interface{}{
			"agent_name":  cfg.AgentName,
			"success":     result.Success,
			"message":     result.Message,
			"output_data": result.OutputData,
			"duration_ms": result.DurationMs,
		},
	}, nil
}

// NoOpAgentHandler is a placeholder agent that does nothing
// Used for testing and when actual agent implementation is not yet available
type NoOpAgentHandler struct {
	name        string
	description string
}

// NewNoOpAgentHandler creates a new no-op agent handler
func NewNoOpAgentHandler(name, description string) *NoOpAgentHandler {
	return &NoOpAgentHandler{
		name:        name,
		description: description,
	}
}

// Name returns the agent's name
func (h *NoOpAgentHandler) Name() string {
	return h.name
}

// Description returns the agent's description
func (h *NoOpAgentHandler) Description() string {
	return h.description
}

// Execute does nothing and returns success
func (h *NoOpAgentHandler) Execute(ctx context.Context, entity triggers.Entity, params map[string]interface{}) (*AgentResult, error) {
	return &AgentResult{
		Success:    true,
		Message:    fmt.Sprintf("NoOp agent '%s' executed (placeholder)", h.name),
		DurationMs: 0,
		OutputData: map[string]interface{}{
			"entity_id":   entity.ID.String(),
			"entity_type": string(entity.Type),
			"params":      params,
		},
	}, nil
}

// RegisterDefaultAgents registers placeholder agents for the system
func RegisterDefaultAgents(registry *AgentRegistry) {
	// These are placeholder agents - actual implementations would be added separately
	registry.Register(NewNoOpAgentHandler(
		"renewal_outreach",
		"Drafts personalized renewal outreach emails",
	))
	registry.Register(NewNoOpAgentHandler(
		"risk_assessment",
		"Analyzes account risk factors and generates recommendations",
	))
	registry.Register(NewNoOpAgentHandler(
		"health_check",
		"Performs automated health check analysis",
	))
}
