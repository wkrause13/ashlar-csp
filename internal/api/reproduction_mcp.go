package api

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ReproductionMCPClient wraps an MCP SSE client connection to a remote
// reproduction server (e.g., via agentgateway). It lazily connects on first
// use and caches the tool list.
type ReproductionMCPClient struct {
	endpoint string
	logger   *slog.Logger

	mu      sync.Mutex
	session *mcp.ClientSession
	tools   []*mcp.Tool // cached from server
}

// NewReproductionMCPClient creates a new client for the given MCP endpoint URL.
func NewReproductionMCPClient(endpoint string, logger *slog.Logger) *ReproductionMCPClient {
	return &ReproductionMCPClient{
		endpoint: endpoint,
		logger:   logger,
	}
}

// connect establishes the MCP session if not already connected.
func (c *ReproductionMCPClient) connect(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.session != nil {
		return nil
	}

	transport := &mcp.SSEClientTransport{
		Endpoint: c.endpoint,
	}

	client := mcp.NewClient(
		&mcp.Implementation{
			Name:    "customer360-api",
			Version: "1.0.0",
		},
		nil,
	)

	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return fmt.Errorf("connecting to reproduction MCP server: %w", err)
	}

	c.session = session
	c.logger.Info("reproduction MCP session established", "endpoint", c.endpoint)

	return nil
}

// Tools returns the reproduction tools available from the remote server.
// Lazily connects and discovers tools on first call, caches thereafter.
func (c *ReproductionMCPClient) Tools(ctx context.Context) ([]*mcp.Tool, error) {
	c.mu.Lock()
	if c.tools != nil {
		tools := c.tools
		c.mu.Unlock()
		return tools, nil
	}
	c.mu.Unlock()

	if err := c.connect(ctx); err != nil {
		return nil, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	result, err := c.session.ListTools(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("listing reproduction tools: %w", err)
	}

	c.tools = result.Tools
	c.logger.Info("reproduction tools discovered", "count", len(c.tools))
	for _, t := range c.tools {
		c.logger.Debug("reproduction tool", "name", t.Name, "description", t.Description)
	}

	return c.tools, nil
}

// CallTool invokes a tool on the remote reproduction MCP server.
// If the session is stale (e.g., SSE connection dropped), it reconnects and retries once.
func (c *ReproductionMCPClient) CallTool(ctx context.Context, name string, args map[string]any) (string, bool) {
	if err := c.connect(ctx); err != nil {
		return fmt.Sprintf("Reproduction server unavailable: %v", err), true
	}

	result, isErr := c.callToolOnce(ctx, name, args)
	if isErr && result != "" && c.isConnectionError(result) {
		c.logger.Info("reproduction MCP session stale, reconnecting", "tool", name)
		c.resetSession()
		if err := c.connect(ctx); err != nil {
			return fmt.Sprintf("Reproduction server unavailable after reconnect: %v", err), true
		}
		return c.callToolOnce(ctx, name, args)
	}
	return result, isErr
}

// callToolOnce performs a single tool call attempt.
func (c *ReproductionMCPClient) callToolOnce(ctx context.Context, name string, args map[string]any) (string, bool) {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()

	// Set a timeout for tool calls (reproduction can take a while)
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	result, err := session.CallTool(callCtx, &mcp.CallToolParams{
		Name:      name,
		Arguments: args,
	})
	if err != nil {
		c.logger.Error("reproduction tool call failed", "tool", name, "error", err)
		return fmt.Sprintf("Tool call failed: %v", err), true
	}

	if result.IsError {
		// Extract error text from content
		for _, content := range result.Content {
			if tc, ok := content.(*mcp.TextContent); ok {
				return tc.Text, true
			}
		}
		return "Tool returned an error", true
	}

	// Extract text result from content
	for _, content := range result.Content {
		if tc, ok := content.(*mcp.TextContent); ok {
			return tc.Text, false
		}
	}

	return "{}", false
}

// isConnectionError checks if an error message indicates a stale/closed session.
func (c *ReproductionMCPClient) isConnectionError(errMsg string) bool {
	return strings.Contains(errMsg, "connection closed") ||
		strings.Contains(errMsg, "EOF") ||
		strings.Contains(errMsg, "client is closing")
}

// resetSession clears the cached session so the next connect() creates a fresh one.
func (c *ReproductionMCPClient) resetSession() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != nil {
		c.session.Close()
	}
	c.session = nil
}

// Connected returns true if the MCP session is established.
func (c *ReproductionMCPClient) Connected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.session != nil
}

// Close shuts down the MCP session.
func (c *ReproductionMCPClient) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != nil {
		c.session.Close()
	}
	c.session = nil
	c.tools = nil
}
