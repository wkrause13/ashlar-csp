package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/api"
	"github.com/solo-io/customer360/internal/config"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/otel"
	"github.com/solo-io/customer360/internal/salesforce"
	"github.com/solo-io/customer360/internal/zendesk"
)

var (
	cfg    *config.Config
	logger *slog.Logger
	addr   string
)

func main() {
	logger = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	var err error
	cfg, err = config.Load()
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	rootCmd := &cobra.Command{
		Use:   "api",
		Short: "Customer360 API server",
	}

	serveCmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the API server",
		Run:   runServe,
	}
	serveCmd.Flags().StringVar(&addr, "addr", ":8080", "Address to listen on")
	rootCmd.AddCommand(serveCmd)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func runServe(cmd *cobra.Command, args []string) {
	ctx := context.Background()

	// Connect to database
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	// Initialize metrics
	metricsPort := cfg.OTELMetricsPort
	if metricsPort == "" {
		metricsPort = "9090"
	}
	_, err = otel.Init("customer360-api", ":"+metricsPort)
	if err != nil {
		logger.Warn("failed to initialize metrics", "error", err)
	} else {
		// Start metrics server in background
		go func() {
			if err := otel.StartMetricsServer(":" + metricsPort); err != nil && err != http.ErrServerClosed {
				logger.Error("metrics server error", "error", err)
			}
		}()
	}

	// Build server options
	var serverOpts []api.ServerOption

	// Initialize Salesforce client only if configured
	if cfg.UseSalesforceCLI() {
		logger.Info("Initializing Salesforce client using CLI", "org", cfg.SFOrgAlias)
		sfClient, err := salesforce.NewClientFromCLI(ctx, cfg.SFOrgAlias)
		if err != nil {
			logger.Warn("Salesforce CLI auth failed, field discovery will be unavailable", "error", err)
		} else {
			serverOpts = append(serverOpts, api.WithSalesforceClient(sfClient))
		}
	} else if cfg.SFClientID != "" && cfg.SFClientSecret != "" {
		logger.Info("Initializing Salesforce client using credentials")
		client := salesforce.NewClient(
			cfg.SFLoginURL,
			cfg.SFClientID,
			cfg.SFClientSecret,
			cfg.SFUsername,
			cfg.SFPassword,
			cfg.SFSecurityToken,
			cfg.SFAPIVersion,
		)

		// Authenticate in background
		go func() {
			if err := client.Authenticate(context.Background()); err != nil {
				logger.Error("failed to authenticate with Salesforce", "error", err)
			} else {
				logger.Info("authenticated with Salesforce")
			}
		}()
		serverOpts = append(serverOpts, api.WithSalesforceClient(client))
	} else {
		logger.Info("Salesforce not configured, field discovery will be unavailable")
	}

	// Initialize Google OAuth clients if configured
	if cfg.GoogleClientID != "" && cfg.GoogleClientSecret != "" {
		serverOpts = append(serverOpts, api.WithGoogleOAuth(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURI))
		logger.Info("Google OAuth configured", "redirect_uri", cfg.GoogleRedirectURI)

		integrationRedirectURI := cfg.GoogleIntegrationRedirectURI
		if integrationRedirectURI == "" || strings.Contains(integrationRedirectURI, "localhost") {
			if strings.HasSuffix(cfg.GoogleRedirectURI, "/login") {
				integrationRedirectURI = strings.TrimSuffix(cfg.GoogleRedirectURI, "/login") + "/settings"
			} else {
				integrationRedirectURI = cfg.GoogleRedirectURI
			}
		}
		serverOpts = append(serverOpts, api.WithGoogleIntegrationOAuth(cfg.GoogleClientID, cfg.GoogleClientSecret, integrationRedirectURI))
		logger.Info("Google OAuth integration configured", "redirect_uri", integrationRedirectURI)
	} else {
		logger.Warn("Google OAuth not configured - set GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET")
	}

	// Initialize authentication
	if cfg.DisableAuth {
		if cfg.AppEnv != "" {
			logger.Error("DISABLE_AUTH cannot be used in deployed environments", "app_env", cfg.AppEnv)
			os.Exit(1)
		}
		serverOpts = append(serverOpts, api.WithAuthDisabled(true))
		logger.Warn("Authentication disabled for local development")
	} else {
		if cfg.JWTSecret == "" {
			logger.Error("JWT_SECRET is required for authentication")
			os.Exit(1)
		}
		serverOpts = append(serverOpts, api.WithAuthConfig(api.AuthConfig{
			JWTSecret:          cfg.JWTSecret,
			AllowedEmailDomain: cfg.AllowedEmailDomain,
			CookieSecure:       cfg.CookieSecure,
		}))
		logger.Info("Authentication configured", "allowed_domain", cfg.AllowedEmailDomain, "cookie_secure", cfg.CookieSecure)
	}

	// Configure CORS
	if len(cfg.CORSAllowedOrigins) > 0 {
		serverOpts = append(serverOpts, api.WithCORSAllowedOrigins(cfg.CORSAllowedOrigins))
		logger.Info("CORS configured with allowlist", "origins", cfg.CORSAllowedOrigins)
	} else {
		logger.Warn("CORS configured to allow all origins - set CORS_ALLOWED_ORIGINS in production")
	}

	// Configure rate limiting
	if cfg.RateLimitRPS > 0 {
		serverOpts = append(serverOpts, api.WithRateLimiter(cfg.RateLimitRPS, cfg.RateLimitBurst))
		logger.Info("Rate limiting configured", "rps", cfg.RateLimitRPS, "burst", cfg.RateLimitBurst)
	} else {
		logger.Warn("Rate limiting disabled - set RATE_LIMIT_RPS in production")
	}

	// Configure AI features
	if cfg.VertexProjectID != "" {
		api.SetAIConfig(cfg.VertexProjectID)
		logger.Info("AI search configured", "project_id", cfg.VertexProjectID)
	} else {
		logger.Warn("AI search not configured - set VERTEX_PROJECT_ID")
	}

	// Configure insights backend
	if cfg.UseKagentInsights() {
		serverOpts = append(serverOpts, api.WithKagentInsights(cfg.KagentControllerURL, cfg.KagentAgentName))
		logger.Info("insights backend: kagent", "controller_url", cfg.KagentControllerURL, "agent_name", cfg.KagentAgentName)
	} else {
		logger.Info("insights backend: builtin")
	}

	// Configure chat backend (account details page)
	if cfg.UseKagentChat() {
		serverOpts = append(serverOpts, api.WithKagentChat(cfg.KagentControllerURL, cfg.ChatKagentAgentName))
		logger.Info("chat backend: kagent", "controller_url", cfg.KagentControllerURL, "agent_name", cfg.ChatKagentAgentName)
	} else {
		logger.Info("chat backend: builtin")
	}

	// Configure Slack Events API
	if cfg.SlackConfigured() {
		serverOpts = append(serverOpts, api.WithSlackConfig(cfg.SlackBotToken, cfg.SlackSigningSecret))
		logger.Info("Slack Events API configured")
	} else {
		logger.Info("Slack Events API not configured - set SLACK_BOT_TOKEN and SLACK_SIGNING_SECRET")
	}

	// Configure Swagger UI host/schemes for the served OpenAPI spec
	if cfg.SwaggerHost != "" || len(cfg.SwaggerSchemes) > 0 {
		serverOpts = append(serverOpts, api.WithSwaggerInfo(cfg.SwaggerHost, cfg.SwaggerSchemes))
		logger.Info("Swagger spec override", "host", cfg.SwaggerHost, "schemes", cfg.SwaggerSchemes)
	}

	// Configure Reproduction MCP client (for investigation tools via agentgateway)
	if cfg.ReproductionMCPURL != "" {
		reproClient := api.NewReproductionMCPClient(cfg.ReproductionMCPURL, logger)
		serverOpts = append(serverOpts, api.WithReproductionMCP(reproClient))
		logger.Info("Reproduction MCP client configured", "url", cfg.ReproductionMCPURL)
	} else {
		logger.Info("Reproduction MCP not configured - set REPRODUCTION_MCP_URL for investigation tools")
	}

	// Configure Zendesk attachment serving from GCS
	if cfg.ZendeskAttachmentBucket != "" {
		serverOpts = append(serverOpts, api.WithZendeskAttachmentBucket(cfg.ZendeskAttachmentBucket))
		logger.Info("Zendesk attachment serving enabled", "bucket", cfg.ZendeskAttachmentBucket)
	}

	// Account360 proxy to hivemind_web (optional)
	if cfg.HivemindWebBaseURL != "" && cfg.HivemindAPIKey != "" {
		serverOpts = append(serverOpts, api.WithHivemindProxy(cfg.HivemindWebBaseURL, cfg.HivemindAPIKey))
		logger.Info("Account360 proxy configured", "base_url", cfg.HivemindWebBaseURL)
	}

	// Configure Zendesk webhook receiver. We only build the processor +
	// DomainLookup when Zendesk credentials are fully configured — otherwise
	// the handler's nil-config branch returns 503 and we avoid an expensive
	// ListCompanyDomains call in dev/test environments. The webhook secret is
	// passed through unconditionally when creds exist: the handler will still
	// return 503 if the secret is empty, but the rest of the wiring is in
	// place so operators can rotate the secret by setting the env var and
	// restarting.
	if cfg.ZendeskConfigured() {
		zendeskQueries := db.New(pool)
		zendeskClient := zendesk.NewClient(cfg.ZendeskSubdomain, cfg.ZendeskEmail, cfg.ZendeskAPIToken)
		zendeskSyncer := zendesk.NewSyncer(zendeskClient, zendeskQueries, logger)

		lookup, lookupErr := zendesk.NewDomainLookup(ctx, zendeskQueries, logger)
		if lookupErr != nil {
			logger.Error("failed to build Zendesk domain lookup; webhook receiver disabled until restart", "error", lookupErr)
		} else {
			zendeskSyncer.SetDomainLookup(lookup)
			processor := zendesk.NewWebhookProcessor(zendeskSyncer)
			serverOpts = append(serverOpts,
				api.WithZendeskConfig(api.ZendeskConfig{WebhookSecret: cfg.ZendeskWebhookSecret}),
				api.WithZendeskProcessor(processor),
			)
			logger.Info("Zendesk webhook receiver wired",
				"domains_loaded", lookup.DomainCount(),
				"webhook_secret_configured", cfg.ZendeskWebhookSecret != "",
			)
		}
	} else {
		logger.Info("Zendesk credentials not configured - webhook receiver disabled")
	}

	// Create API server
	server := api.NewServer(pool, logger, serverOpts...)

	// Start background jobs
	server.StartBackgroundJobs(ctx)

	// Create HTTP server
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           server,
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Handle shutdown gracefully
	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan

		logger.Info("shutting down server...")
		// Shutdown metrics server first
		if otel.IsEnabled() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := otel.ShutdownMetricsServer(ctx); err != nil {
				logger.Error("metrics server shutdown error", "error", err)
			}
		}
		if err := httpServer.Shutdown(context.Background()); err != nil {
			logger.Error("server shutdown error", "error", err)
		}
	}()

	logger.Info("starting API server", "addr", addr)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("server error", "error", err)
		os.Exit(1)
	}
}
