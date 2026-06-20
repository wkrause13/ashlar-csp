// Package main provides the entry point for the ADK insights agent binary.
// This agent uses Google's Agent Development Kit to process natural language
// queries about customer portfolios via MCP tools.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/agent"
)

const version = "1.0.0"

var logger *slog.Logger

func main() {
	// Initialize structured logger
	logLevel := slog.LevelInfo
	if os.Getenv("DEBUG") != "" {
		logLevel = slog.LevelDebug
	}
	logger = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: logLevel,
	}))
	slog.SetDefault(logger)

	rootCmd := &cobra.Command{
		Use:     "insights-agent",
		Short:   "ADK Insights Agent - Portfolio Analysis",
		Version: version,
		Long: `ADK Insights Agent processes natural language queries about customer portfolios.

It connects to an MCP server to access portfolio analysis tools:
  - get_portfolio_stats
  - filter_accounts
  - search_portfolio_interactions
  - select_accounts
  - get_account_details
  - get_negative_interactions

Environment Variables:
  VERTEX_PROJECT_ID    Google Cloud project for Vertex AI (required)
  DATABASE_URL         PostgreSQL connection string (for MCP server)
  MCP_SERVER_CMD       MCP server command (default: ./bin/mcp-server)
  DEBUG                Enable debug logging (any value)

Uses Application Default Credentials for GCP authentication.`,
	}

	// Serve command - runs the agent as a service
	serveCmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the agent service",
		RunE:  runServe,
	}
	serveCmd.Flags().String("mcp-command", "./bin/mcp-server", "MCP server command")
	serveCmd.Flags().StringSlice("mcp-args", []string{"serve"}, "MCP server arguments")
	serveCmd.Flags().String("mcp-url", "", "MCP server URL (alternative to command)")

	// Query command - single query execution
	queryCmd := &cobra.Command{
		Use:   "query [message]",
		Short: "Execute a single query",
		Args:  cobra.ExactArgs(1),
		RunE:  runQuery,
	}
	queryCmd.Flags().String("mcp-command", "./bin/mcp-server", "MCP server command")
	queryCmd.Flags().StringSlice("mcp-args", []string{"serve"}, "MCP server arguments")
	queryCmd.Flags().String("user-id", "", "User ID for 'my accounts' queries")
	queryCmd.Flags().String("user-name", "", "User name for 'my accounts' queries")

	// Chat command - interactive chat mode
	chatCmd := &cobra.Command{
		Use:   "chat",
		Short: "Start interactive chat mode",
		RunE:  runChat,
	}
	chatCmd.Flags().String("mcp-command", "./bin/mcp-server", "MCP server command")
	chatCmd.Flags().StringSlice("mcp-args", []string{"serve"}, "MCP server arguments")
	chatCmd.Flags().String("user-id", "", "User ID for 'my accounts' queries")
	chatCmd.Flags().String("user-name", "", "User name for 'my accounts' queries")

	rootCmd.AddCommand(serveCmd, queryCmd, chatCmd)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func runServe(cmd *cobra.Command, args []string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigCh
		logger.Info("received shutdown signal", "signal", sig)
		cancel()
	}()

	// Get MCP server configuration
	mcpCmd, _ := cmd.Flags().GetString("mcp-command")
	mcpArgs, _ := cmd.Flags().GetStringSlice("mcp-args")
	mcpURL, _ := cmd.Flags().GetString("mcp-url")

	// Validate configuration
	if mcpURL == "" && mcpCmd == "" {
		return fmt.Errorf("either --mcp-command or --mcp-url must be provided")
	}

	config := agent.AgentConfig{
		MCPServerCmd:  mcpCmd,
		MCPServerArgs: mcpArgs,
		MCPURL:        mcpURL,
		Logger:        logger,
	}

	// Create agent
	insightsAgent, err := agent.NewInsightsAgent(config)
	if err != nil {
		return fmt.Errorf("creating agent: %w", err)
	}
	defer insightsAgent.Close()

	logger.Info("insights agent started", "version", version)

	// Run in stdin/stdout mode for integration
	return runStdinLoop(ctx, insightsAgent)
}

func runQuery(cmd *cobra.Command, args []string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		cancel()
	}()

	// Get configuration
	mcpCmd, _ := cmd.Flags().GetString("mcp-command")
	mcpArgs, _ := cmd.Flags().GetStringSlice("mcp-args")
	userID, _ := cmd.Flags().GetString("user-id")
	userName, _ := cmd.Flags().GetString("user-name")

	config := agent.AgentConfig{
		MCPServerCmd:  mcpCmd,
		MCPServerArgs: mcpArgs,
		Logger:        logger,
	}

	// Create agent
	insightsAgent, err := agent.NewInsightsAgent(config)
	if err != nil {
		return fmt.Errorf("creating agent: %w", err)
	}
	defer insightsAgent.Close()

	// Set user context if provided
	if userID != "" || userName != "" {
		insightsAgent.SetUserContext(userID, userName)
	}

	// Execute query
	query := args[0]
	response, err := insightsAgent.Query(ctx, query)
	if err != nil {
		return fmt.Errorf("query failed: %w", err)
	}

	// Output response
	fmt.Println(response.Content)

	return nil
}

func runChat(cmd *cobra.Command, args []string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		cancel()
	}()

	// Get configuration
	mcpCmd, _ := cmd.Flags().GetString("mcp-command")
	mcpArgs, _ := cmd.Flags().GetStringSlice("mcp-args")
	userID, _ := cmd.Flags().GetString("user-id")
	userName, _ := cmd.Flags().GetString("user-name")

	config := agent.AgentConfig{
		MCPServerCmd:  mcpCmd,
		MCPServerArgs: mcpArgs,
		Logger:        logger,
	}

	// Create agent
	insightsAgent, err := agent.NewInsightsAgent(config)
	if err != nil {
		return fmt.Errorf("creating agent: %w", err)
	}
	defer insightsAgent.Close()

	// Set user context if provided
	if userID != "" || userName != "" {
		insightsAgent.SetUserContext(userID, userName)
	}

	fmt.Println("Insights Agent Interactive Mode")
	fmt.Println("Type 'quit' or 'exit' to end the session")
	fmt.Println("----------------------------------------")

	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("\n> ")
		if !scanner.Scan() {
			break
		}

		query := strings.TrimSpace(scanner.Text())
		if query == "" {
			continue
		}

		if query == "quit" || query == "exit" {
			fmt.Println("Goodbye!")
			break
		}

		// Execute query
		response, err := insightsAgent.Query(ctx, query)
		if err != nil {
			fmt.Printf("Error: %v\n", err)
			continue
		}

		fmt.Printf("\n%s\n", response.Content)

		// Show tool usage for transparency
		if len(response.ToolCalls) > 0 {
			fmt.Printf("\n[Tools used: %s]\n", strings.Join(response.ToolCalls, ", "))
		}
	}

	return nil
}

func runStdinLoop(ctx context.Context, insightsAgent *agent.InsightsAgent) error {
	scanner := bufio.NewScanner(os.Stdin)

	for {
		select {
		case <-ctx.Done():
			return nil
		default:
			if !scanner.Scan() {
				if err := scanner.Err(); err != nil {
					return fmt.Errorf("reading stdin: %w", err)
				}
				return nil // EOF
			}

			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}

			// Parse JSON input
			var request struct {
				Message  string `json:"message"`
				UserID   string `json:"user_id,omitempty"`
				UserName string `json:"user_name,omitempty"`
			}

			if err := json.Unmarshal([]byte(line), &request); err != nil {
				// Treat as plain text query
				request.Message = line
			}

			// Set user context if provided
			if request.UserID != "" || request.UserName != "" {
				insightsAgent.SetUserContext(request.UserID, request.UserName)
			}

			// Execute query
			response, err := insightsAgent.Query(ctx, request.Message)
			if err != nil {
				// Output error as JSON
				errResp := map[string]any{
					"error":   err.Error(),
					"success": false,
				}
				errJSON, _ := json.Marshal(errResp)
				fmt.Println(string(errJSON))
				continue
			}

			// Output response as JSON
			respJSON, _ := json.Marshal(map[string]any{
				"content":    response.Content,
				"tool_calls": response.ToolCalls,
				"iterations": response.Iterations,
				"success":    true,
			})
			fmt.Println(string(respJSON))
		}
	}
}
