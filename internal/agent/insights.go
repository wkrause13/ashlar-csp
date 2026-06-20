package agent

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/model/gemini"
	"google.golang.org/adk/tool"
	"google.golang.org/adk/tool/mcptoolset"
	"google.golang.org/genai"
)

// AgentConfig holds configuration for the insights agent
type AgentConfig struct {
	// MCPServerCmd is the command to run the MCP server (e.g., "./bin/mcp-server")
	MCPServerCmd string

	// MCPServerArgs are arguments to pass to the MCP server command
	MCPServerArgs []string

	// MCPURL is the URL for HTTP-based MCP server connection (alternative to Cmd)
	MCPURL string

	// ModelName is the Gemini model to use (defaults to "gemini-3.5-flash")
	ModelName string

	// Logger is the structured logger to use (defaults to slog.Default())
	Logger *slog.Logger

	// MaxIterations is the maximum number of tool call iterations (defaults to 10)
	MaxIterations int
}

// InsightsAgent wraps the ADK agent with MCP toolset for portfolio insights
type InsightsAgent struct {
	agent      agent.Agent
	mcpToolset tool.Toolset
	session    *Session
	runner     *Runner // Persistent runner with session history
	logger     *slog.Logger
	modelName  string
	maxIter    int
	mcpCmd     *exec.Cmd // Track MCP server process for cleanup
}

// QueryResponse represents the response from an agent query
type QueryResponse struct {
	// Content is the final text response from the agent
	Content string

	// ToolCalls is the list of tools that were called during processing
	ToolCalls []string

	// Iterations is the number of LLM iterations used
	Iterations int
}

// NewInsightsAgent creates a new insights agent with MCP toolset connection
func NewInsightsAgent(config AgentConfig) (*InsightsAgent, error) {
	// Set defaults
	if config.ModelName == "" {
		config.ModelName = "gemini-3.5-flash"
	}
	if config.Logger == nil {
		config.Logger = slog.Default()
	}
	if config.MaxIterations == 0 {
		config.MaxIterations = 10
	}

	ia := &InsightsAgent{
		session:   NewSession(),
		logger:    config.Logger,
		modelName: config.ModelName,
		maxIter:   config.MaxIterations,
	}

	// Create MCP toolset based on config
	var err error
	if config.MCPServerCmd != "" {
		ia.mcpToolset, ia.mcpCmd, err = createMCPToolsetStdio(config.MCPServerCmd, config.MCPServerArgs)
	} else if config.MCPURL != "" {
		ia.mcpToolset, err = createMCPToolsetHTTP(config.MCPURL)
	} else {
		return nil, fmt.Errorf("either MCPServerCmd or MCPURL must be provided")
	}

	if err != nil {
		return nil, fmt.Errorf("creating MCP toolset: %w", err)
	}

	ctx := context.Background()

	// Create Gemini model using Vertex AI (same as existing Customer360 AI)
	// Support both VERTEX_PROJECT_ID and GOOGLE_CLOUD_PROJECT for flexibility
	projectID := os.Getenv("VERTEX_PROJECT_ID")
	if projectID == "" {
		projectID = os.Getenv("GOOGLE_CLOUD_PROJECT")
	}
	if projectID == "" {
		ia.Close()
		return nil, fmt.Errorf("VERTEX_PROJECT_ID or GOOGLE_CLOUD_PROJECT environment variable is required")
	}

	clientConfig := &genai.ClientConfig{
		Backend:  genai.BackendVertexAI,
		Project:  projectID,
		Location: "global", // Gemini 3 models use global location
	}
	model, err := gemini.NewModel(ctx, config.ModelName, clientConfig)
	if err != nil {
		ia.Close()
		return nil, fmt.Errorf("creating Gemini model: %w", err)
	}

	// Create ADK agent with MCP toolset
	// Pass session so InstructionProvider can read filter context directly
	ia.agent, err = createADKAgent(model, []tool.Toolset{ia.mcpToolset}, ia.session)
	if err != nil {
		ia.Close()
		return nil, fmt.Errorf("creating ADK agent: %w", err)
	}

	ia.logger.Info("insights agent initialized",
		"model", config.ModelName,
		"mcp_cmd", config.MCPServerCmd,
	)

	return ia, nil
}

// createMCPToolsetStdio creates an MCP toolset using stdio transport to a subprocess
func createMCPToolsetStdio(cmd string, args []string) (tool.Toolset, *exec.Cmd, error) {
	// Build the command
	mcpCmd := exec.Command(cmd, args...)
	mcpCmd.Stderr = os.Stderr // Forward MCP server logs

	// Create CommandTransport for stdio communication
	transport := &mcp.CommandTransport{
		Command: mcpCmd,
	}

	// Create mcptoolset with transport
	toolset, err := mcptoolset.New(mcptoolset.Config{
		Transport: transport,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("creating mcptoolset: %w", err)
	}

	return toolset, mcpCmd, nil
}

// createMCPToolsetHTTP creates an MCP toolset using HTTP (SSE) transport
func createMCPToolsetHTTP(url string) (tool.Toolset, error) {
	transport := &mcp.SSEClientTransport{
		Endpoint: url,
	}

	toolset, err := mcptoolset.New(mcptoolset.Config{
		Transport: transport,
	})
	if err != nil {
		return nil, fmt.Errorf("creating mcptoolset: %w", err)
	}

	return toolset, nil
}

// createADKAgent creates the ADK agent with the given model and toolsets
func createADKAgent(llmModel model.LLM, toolsets []tool.Toolset, session *Session) (agent.Agent, error) {
	// Create agent with instruction provider for dynamic date injection
	agentConfig := llmagent.Config{
		Name:        "insights_agent",
		Description: "Customer portfolio insights analysis agent",
		Model:       llmModel,
		InstructionProvider: func(ctx agent.ReadonlyContext) (string, error) {
			// Get filter context directly from session (thread-safe via GetFilterContext)
			filters := session.GetFilterContext()
			return BuildInsightsInstructionNow(filters), nil
		},
		Toolsets: toolsets,
	}

	return llmagent.New(agentConfig)
}

// SetUserContext sets the user context for "my accounts" queries
func (ia *InsightsAgent) SetUserContext(userID, userName string) {
	ia.session.SetUserContext(userID, userName)
	ia.logger.Debug("user context set", "user_id", userID, "user_name", userName)
}

// SetView sets the active view filter
func (ia *InsightsAgent) SetView(viewID, viewName string) {
	ia.session.SetView(viewID, viewName)
	ia.logger.Debug("view filter set", "view_id", viewID, "view_name", viewName)
}

// SetFilterContext sets the page-level filter context
func (ia *InsightsAgent) SetFilterContext(ctx *FilterContext) {
	ia.session.SetFilterContext(ctx)
	ia.logger.Debug("filter context set",
		"view_name", ctx.ViewName,
		"account_count", len(ctx.AccountIDs),
		"time_desc", ctx.TimeDescription,
	)
}

// Query executes a natural language query and returns the response.
// The conversation session is preserved across calls for multi-turn conversations.
func (ia *InsightsAgent) Query(ctx context.Context, query string) (*QueryResponse, error) {
	ia.logger.Info("processing query", "query", truncateForLog(query, 100))

	// Lazily create the persistent runner on first call
	if ia.runner == nil {
		ia.runner = NewRunner(ia.agent, ia.session, ia.logger, ia.maxIter)
	}

	// Execute the query (session history is preserved in the runner)
	response, err := ia.runner.Run(ctx, query)
	if err != nil {
		ia.logger.Error("query failed", "error", err, "query", truncateForLog(query, 100))
		return nil, err
	}

	ia.logger.Info("query completed",
		"iterations", response.Iterations,
		"tools_called", len(response.ToolCalls),
		"response_length", len(response.Content),
	)

	return response, nil
}

// ResetSession clears the conversation history, starting a fresh session.
// Call this when the user explicitly clears the chat.
func (ia *InsightsAgent) ResetSession() {
	ia.runner = nil
	ia.session.ClearSearchCache()
	ia.logger.Info("session reset")
}

// Session returns the current session for state inspection
func (ia *InsightsAgent) Session() *Session {
	return ia.session
}

// Close releases resources used by the agent
func (ia *InsightsAgent) Close() error {
	ia.logger.Info("closing insights agent")

	// Kill MCP server process if running and wait to reap the zombie
	if ia.mcpCmd != nil && ia.mcpCmd.Process != nil {
		if err := ia.mcpCmd.Process.Kill(); err != nil {
			ia.logger.Warn("failed to kill MCP server process", "error", err)
		}
		// Wait releases OS resources and prevents zombie processes
		if err := ia.mcpCmd.Wait(); err != nil {
			// Wait returns an error if the process was killed, which is expected
			ia.logger.Debug("MCP server process wait completed", "error", err)
		}
	}

	return nil
}

// truncateForLog truncates a string for logging purposes
func truncateForLog(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
