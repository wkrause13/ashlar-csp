// Package main provides the entry point for the MCP server binary.
// The MCP server exposes portfolio analysis tools via the Model Context Protocol
// for consumption by the kagent insights agent.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	mcpserver "github.com/solo-io/customer360/internal/mcp"
)

const version = "1.0.0"

var logger *slog.Logger

func main() {
	logger = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	rootCmd := &cobra.Command{
		Use:     "mcp-server",
		Short:   "MCP Server - Portfolio Analysis Tools",
		Version: version,
		Long: `MCP Server exposes six portfolio analysis tools via the Model Context Protocol:
  - get_portfolio_stats
  - filter_accounts
  - search_portfolio_interactions
  - select_accounts
  - get_account_details
  - get_negative_interactions

Environment Variables:
  DATABASE_URL           PostgreSQL connection string (required)
  VERTEX_PROJECT_ID      Google Cloud project for embeddings (optional)
  MCP_OIDC_ISSUER_URL    OIDC issuer used to attribute MCP write actions
  MCP_OIDC_AUDIENCE      Expected audience for MCP bearer tokens`,
	}

	serveCmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the MCP server",
		Long: `Start the MCP server with the specified transport.

Transports:
  stdio  - Standard input/output (default, for local agent integration)
  http   - HTTP/SSE transport (for Kubernetes deployment)

Examples:
  mcp-server serve                           # stdio transport
  mcp-server serve --transport http --port 8090  # HTTP on port 8090`,
		RunE: runServe,
	}
	serveCmd.Flags().String("transport", "stdio", "Transport type: stdio or http")
	serveCmd.Flags().Int("port", 8090, "Port for HTTP transport")

	healthCmd := &cobra.Command{
		Use:   "health",
		Short: "Check database connectivity",
		RunE:  runHealthCheck,
	}

	rootCmd.AddCommand(serveCmd)
	rootCmd.AddCommand(healthCmd)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func runServe(cmd *cobra.Command, args []string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Get transport configuration
	transport, _ := cmd.Flags().GetString("transport")
	port, _ := cmd.Flags().GetInt("port")

	// Create database pool first (before signal handler to avoid goroutine leak)
	logger.Info("connecting to database")
	pool, err := mcpserver.NewDatabasePool(ctx)
	if err != nil {
		return fmt.Errorf("database connection: %w", err)
	}
	defer pool.Close()

	// Handle shutdown signals (after successful database connection)
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigCh
		logger.Info("received shutdown signal", "signal", sig)
		cancel()
	}()

	// Optionally create embedding client
	var embeddingOpt mcpserver.ServerOption
	embeddingClient, err := mcpserver.NewEmbeddingClient(ctx)
	if err != nil {
		logger.Warn("embedding client not available, semantic search disabled", "error", err)
	} else {
		embeddingOpt = mcpserver.WithEmbeddingClient(embeddingClient)
		logger.Info("embedding client initialized")
	}

	// Create MCP server
	opts := []mcpserver.ServerOption{
		mcpserver.WithLogger(logger),
	}
	if embeddingOpt != nil {
		opts = append(opts, embeddingOpt)
	}
	tokenVerifier, err := mcpserver.NewOIDCTokenVerifier(ctx, os.Getenv("MCP_OIDC_ISSUER_URL"), os.Getenv("MCP_OIDC_AUDIENCE"))
	if err != nil {
		return fmt.Errorf("creating MCP OIDC token verifier: %w", err)
	}
	if tokenVerifier != nil {
		opts = append(opts, mcpserver.WithTokenVerifier(tokenVerifier))
		logger.Info("MCP OIDC token verifier initialized")
	} else {
		logger.Info("MCP OIDC token verifier disabled; falling back to session attribution only")
	}

	server, err := mcpserver.NewServer(pool, opts...)
	if err != nil {
		return fmt.Errorf("creating server: %w", err)
	}
	defer server.Close()

	// Run the server with selected transport
	switch transport {
	case "http":
		addr := fmt.Sprintf(":%d", port)
		return server.ServeHTTP(ctx, addr)
	case "stdio":
		return server.ServeStdio(ctx)
	default:
		return fmt.Errorf("unknown transport: %s (use 'stdio' or 'http')", transport)
	}
}

func runHealthCheck(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	// Check database connection
	pool, err := mcpserver.NewDatabasePool(ctx)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer pool.Close()

	health := mcpserver.CheckHealth(ctx, pool)
	if !health.Connected {
		return fmt.Errorf("database not connected: %s", health.Error)
	}

	logger.Info("health check passed",
		"connected", health.Connected,
		"latency", health.Latency,
		"activeConns", health.ActiveConns,
		"idleConns", health.IdleConns,
	)

	fmt.Println("OK")
	return nil
}
