package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/ai"
	"github.com/solo-io/customer360/internal/ai/summarizers"
	"github.com/solo-io/customer360/internal/ai/transcriptlogs"
	"github.com/solo-io/customer360/internal/bugreport"
	"github.com/solo-io/customer360/internal/config"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/docs"
	"github.com/solo-io/customer360/internal/otel"
	"github.com/solo-io/customer360/internal/snapshot"
)

var (
	cfg    *config.Config
	logger *slog.Logger
)

// connectWithRetry attempts to connect to the database with exponential backoff.
// This handles the case where the database isn't immediately available on startup
// (e.g., waiting for Cloud SQL Proxy to be ready in Kubernetes).
func connectWithRetry(ctx context.Context, databaseURL string, maxAttempts int, initialWait time.Duration) (*pgxpool.Pool, error) {
	var pool *pgxpool.Pool
	var lastErr error
	wait := initialWait

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		pool, lastErr = pgxpool.New(ctx, databaseURL)
		if lastErr == nil {
			// Verify the connection is actually working
			if err := pool.Ping(ctx); err != nil {
				pool.Close()
				lastErr = err
			} else {
				if attempt > 1 {
					logger.Info("database connection established", "attempt", attempt)
				}
				return pool, nil
			}
		}

		// Check if the error is a connection error worth retrying
		if !isConnectionError(lastErr) {
			return nil, lastErr
		}

		// Don't sleep after the last attempt
		if attempt == maxAttempts {
			break
		}

		logger.Warn("database connection failed, retrying...",
			"attempt", attempt,
			"maxAttempts", maxAttempts,
			"nextRetryIn", wait,
			"error", lastErr)

		// Wait with exponential backoff
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}

		// Calculate next wait time with exponential backoff (max 30 seconds)
		wait = wait * 2
		if wait > 30*time.Second {
			wait = 30 * time.Second
		}
	}

	return nil, fmt.Errorf("failed to connect to database after %d attempts: %w", maxAttempts, lastErr)
}

// isConnectionError checks if an error is a transient connection error worth retrying
func isConnectionError(err error) bool {
	if err == nil {
		return false
	}

	errStr := strings.ToLower(err.Error())
	connectionPatterns := []string{
		"connection refused",
		"connection reset",
		"no such host",
		"network is unreachable",
		"i/o timeout",
		"dial tcp",
		"connect: connection",
		"temporary failure",
	}

	for _, pattern := range connectionPatterns {
		if strings.Contains(errStr, pattern) {
			return true
		}
	}

	return false
}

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
		Use:   "ai-worker",
		Short: "Customer360 AI processing worker",
	}

	// Embed command
	embedCmd := &cobra.Command{
		Use:   "embed",
		Short: "Generate embeddings for interaction chunks",
		Run:   runEmbed,
	}
	embedCmd.Flags().Int("workers", 5, "Number of concurrent workers")
	embedCmd.Flags().Bool("watch", false, "Continuously watch for new jobs")
	embedCmd.Flags().Duration("interval", 10*time.Second, "Poll interval when watching")
	rootCmd.AddCommand(embedCmd)

	// Summarize command
	summarizeCmd := &cobra.Command{
		Use:   "summarize",
		Short: "Generate AI summaries for Gong call transcripts",
		Run:   runSummarize,
	}
	summarizeCmd.Flags().Int("batch-size", 50, "Batch size for processing")
	summarizeCmd.Flags().Bool("force", false, "Regenerate summaries even if they exist")
	summarizeCmd.Flags().Bool("create-tasks", true, "Create tasks from action items")
	summarizeCmd.Flags().Bool("no-tasks", false, "Disable automatic task creation")
	summarizeCmd.Flags().Bool("tasks-only", false, "Only create tasks from existing summaries")
	summarizeCmd.Flags().Bool("link-calls", false, "Link Gong calls to companies before processing")
	summarizeCmd.Flags().String("since", "", "Only process calls since this date (e.g., '7d' for 7 days ago, or '2024-01-01')")
	summarizeCmd.Flags().String("company", "", "Company ID to filter by (optional)")
	rootCmd.AddCommand(summarizeCmd)

	// Transcript logs command
	transcriptLogsCmd := &cobra.Command{
		Use:   "transcript-logs",
		Short: "Process pending transcript artifacts for activity logs",
		Run:   runTranscriptLogs,
	}
	transcriptLogsCmd.Flags().Int("batch-size", 50, "Batch size for processing")
	rootCmd.AddCommand(transcriptLogsCmd)

	// Sentiment command
	sentimentCmd := &cobra.Command{
		Use:   "sentiment",
		Short: "Analyze sentiment for interaction chunks",
		Run:   runSentiment,
	}
	sentimentCmd.Flags().Int("workers", 5, "Number of concurrent workers")
	sentimentCmd.Flags().Bool("watch", false, "Continuously watch for new jobs")
	sentimentCmd.Flags().Duration("interval", 10*time.Second, "Poll interval when watching")
	rootCmd.AddCommand(sentimentCmd)

	// Environment sweep command
	envSweepCmd := &cobra.Command{
		Use:   "environment-sweep",
		Short: "Sweep accounts for environment changes and generate suggestions",
		Run:   runEnvironmentSweep,
	}
	envSweepCmd.Flags().Int("workers", 3, "Number of concurrent account sweeps")
	envSweepCmd.Flags().Int("sweep-interval", 7, "Days between sweeps per account")
	envSweepCmd.Flags().Bool("watch", false, "Continuously watch for accounts to sweep")
	envSweepCmd.Flags().Duration("interval", 60*time.Second, "Poll interval when watching")
	rootCmd.AddCommand(envSweepCmd)

	// Sentiment backfill command - re-queue chunks for sentiment analysis
	sentimentBackfillCmd := &cobra.Command{
		Use:   "sentiment-backfill",
		Short: "Re-queue chunks for sentiment analysis (e.g., after prompt version upgrade)",
		Long: `Re-queue interaction chunks for sentiment analysis.

This is useful when:
- Upgrading to a new sentiment prompt version (e.g., v3 -> v4)
- Re-analyzing specific source types (e.g., zendesk_comment)
- Re-processing chunks from a specific date range

Chunks will be queued as sentiment jobs and processed by the 'sentiment' command.`,
		Run: runSentimentBackfill,
	}
	sentimentBackfillCmd.Flags().Int("batch-size", 100, "Batch size for processing")
	sentimentBackfillCmd.Flags().String("since", "", "Only process records since this date (RFC3339 format)")
	sentimentBackfillCmd.Flags().StringSlice("source", nil, "Source types to backfill (zendesk_comment, gong_call, gmail_email)")
	sentimentBackfillCmd.Flags().String("company", "", "Company ID to filter by (optional)")
	sentimentBackfillCmd.Flags().Bool("dry-run", false, "Show what would be queued without actually queuing")
	rootCmd.AddCommand(sentimentBackfillCmd)

	// Severity backfill command - re-queue non-zendesk chunks to add severity/affect
	severityBackfillCmd := &cobra.Command{
		Use:   "severity-backfill",
		Short: "Re-queue non-zendesk chunks to calculate severity and affect scores",
		Long: `Re-queue interaction chunks that have sentiment but are missing severity/affect.

This is useful when:
- Upgrading from v3 to v4 prompts (which added severity/affect to all sources)
- Non-zendesk sources (calls, emails, etc.) need severity/affect populated

Chunks will be queued as sentiment jobs and re-processed with the v4 prompt.`,
		Run: runSeverityBackfill,
	}
	severityBackfillCmd.Flags().Int("batch-size", 100, "Batch size for processing")
	severityBackfillCmd.Flags().String("company", "", "Company ID to filter by (optional)")
	severityBackfillCmd.Flags().Bool("dry-run", false, "Show what would be queued without actually queuing")
	rootCmd.AddCommand(severityBackfillCmd)

	// Backfill command - creates interactions from source data
	backfillCmd := &cobra.Command{
		Use:   "backfill",
		Short: "Backfill interactions from source data (emails, tickets, calls, etc.)",
		Run:   runBackfill,
	}
	backfillCmd.Flags().Int("batch-size", 100, "Batch size for processing")
	backfillCmd.Flags().String("since", "", "Only process records since this date (RFC3339 format)")
	backfillCmd.Flags().StringSlice("source", nil, "Source types to backfill (zendesk_comment, gmail_email, gong_call, calendar_event, activity_log)")
	rootCmd.AddCommand(backfillCmd)

	// Interaction jobs command - processes pending interaction creation jobs
	interactionJobsCmd := &cobra.Command{
		Use:   "interaction-jobs",
		Short: "Process pending interaction creation jobs (retry failed inline creations)",
		Run:   runInteractionJobs,
	}
	interactionJobsCmd.Flags().Int("batch-size", 50, "Batch size for processing")
	interactionJobsCmd.Flags().Bool("watch", false, "Continuously watch for new jobs")
	interactionJobsCmd.Flags().Duration("interval", 30*time.Second, "Poll interval when watching")
	interactionJobsCmd.Flags().String("source", "", "Only process jobs for this source type")
	rootCmd.AddCommand(interactionJobsCmd)

	// Embed docs command - generates embeddings for documentation articles
	embedDocsCmd := &cobra.Command{
		Use:   "embed-docs",
		Short: "Generate embeddings for documentation articles",
		Run:   runEmbedDocs,
	}
	embedDocsCmd.Flags().Bool("hash-check", true, "Only re-embed changed documentation")
	embedDocsCmd.Flags().Bool("force", false, "Force re-embedding all documentation")
	embedDocsCmd.Flags().String("content-dir", "docs/user-docs", "Path to documentation content")
	rootCmd.AddCommand(embedDocsCmd)

	// Backfill task assignees from Gong AI summaries
	backfillTaskAssigneesCmd := &cobra.Command{
		Use:   "backfill-task-assignees",
		Short: "Backfill task assignees from Gong AI summaries",
		Run:   runBackfillTaskAssignees,
	}
	backfillTaskAssigneesCmd.Flags().Bool("dry-run", false, "Show what would be updated without actually updating")
	backfillTaskAssigneesCmd.Flags().Int("limit", 0, "Limit number of tasks to process (0 = no limit)")
	rootCmd.AddCommand(backfillTaskAssigneesCmd)

	// Ingest bug reports command
	ingestBugreportsCmd := &cobra.Command{
		Use:   "ingest-bugreports",
		Short: "Parse bug report archives and populate environment data",
		Long: `Extract structured environment data from Istio bug report and Gloo Mesh
debug bundle archives, then upsert into the Customer360 environment schema.

Reads snapshot directories from the specified path (default: snapshots-bug-reports/),
matches accounts by customer name, and populates clusters, products, and feature usage.`,
		Run: runIngestBugreports,
	}
	ingestBugreportsCmd.Flags().String("dir", "snapshots-bug-reports", "Path to bug report snapshot directories")
	ingestBugreportsCmd.Flags().Bool("dry-run", false, "Parse and show results without writing to database")
	rootCmd.AddCommand(ingestBugreportsCmd)

	// Ingest product snapshots command
	ingestSnapshotsCmd := &cobra.Command{
		Use:   "ingest-snapshots",
		Short: "Parse product snapshots and populate environment data",
		Long: `Extract structured environment data from Gloo Mesh management server
input snapshots, then upsert into the Customer360 environment schema.

Reads snapshot directories from the specified path (default: snapshots/),
matches accounts by customer name, and populates products, feature usage,
and scale metrics.`,
		Run: runIngestSnapshots,
	}
	ingestSnapshotsCmd.Flags().String("dir", "snapshots", "Path to product snapshot directories")
	ingestSnapshotsCmd.Flags().Bool("dry-run", false, "Parse and show results without writing to database")
	rootCmd.AddCommand(ingestSnapshotsCmd)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func runEmbed(cmd *cobra.Command, args []string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		logger.Info("received shutdown signal, stopping...")
		// Shutdown metrics server
		if otel.IsEnabled() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := otel.ShutdownMetricsServer(ctx); err != nil {
				logger.Error("metrics server shutdown error", "error", err)
			}
		}
		cancel()
	}()

	if cfg.VertexProjectID == "" {
		logger.Error("VERTEX_PROJECT_ID is required")
		os.Exit(1)
	}

	// Connect to database with retry logic for Cloud SQL Proxy readiness
	pool, err := connectWithRetry(ctx, cfg.DatabaseURL, 10, 2*time.Second)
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
	_, err = otel.Init("customer360-ai-worker", ":"+metricsPort)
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

	numWorkers, _ := cmd.Flags().GetInt("workers")
	watchMode, _ := cmd.Flags().GetBool("watch")
	pollInterval, _ := cmd.Flags().GetDuration("interval")

	worker, err := ai.NewEmbedWorker(ctx, pool, logger, ai.EmbedWorkerConfig{
		ProjectID:  cfg.VertexProjectID,
		NumWorkers: numWorkers,
	})
	if err != nil {
		logger.Error("failed to create embedding worker", "error", err)
		os.Exit(1)
	}

	fmt.Printf("Starting embedding worker...\n")
	fmt.Printf("  Project ID: %s\n", cfg.VertexProjectID)
	fmt.Printf("  Workers:    %d\n", numWorkers)

	if watchMode {
		err = worker.Watch(ctx, pollInterval)
	} else {
		result, err := worker.ProcessAll(ctx)
		if err != nil && err != context.Canceled {
			logger.Error("embedding worker failed", "error", err)
			os.Exit(1)
		}
		fmt.Printf("\nEmbedding complete!\n")
		fmt.Printf("  Processed: %d\n", result.Processed)
		fmt.Printf("  Succeeded: %d\n", result.Succeeded)
		fmt.Printf("  Failed:    %d\n", result.Failed)
	}
	if err != nil && err != context.Canceled {
		os.Exit(1)
	}
}

func runSummarize(cmd *cobra.Command, args []string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		logger.Info("received shutdown signal, stopping...")
		// Shutdown metrics server
		if otel.IsEnabled() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := otel.ShutdownMetricsServer(ctx); err != nil {
				logger.Error("metrics server shutdown error", "error", err)
			}
		}
		cancel()
	}()

	if cfg.VertexProjectID == "" {
		logger.Error("VERTEX_PROJECT_ID is required")
		os.Exit(1)
	}

	// Connect to database with retry logic for Cloud SQL Proxy readiness
	pool, err := connectWithRetry(ctx, cfg.DatabaseURL, 10, 2*time.Second)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	batchSize, _ := cmd.Flags().GetInt("batch-size")
	force, _ := cmd.Flags().GetBool("force")
	createTasks, _ := cmd.Flags().GetBool("create-tasks")
	noTasks, _ := cmd.Flags().GetBool("no-tasks")
	tasksOnly, _ := cmd.Flags().GetBool("tasks-only")
	linkCalls, _ := cmd.Flags().GetBool("link-calls")
	sinceStr, _ := cmd.Flags().GetString("since")
	companyStr, _ := cmd.Flags().GetString("company")

	if noTasks {
		createTasks = false
	}

	// Parse the --company flag
	var companyID pgtype.UUID
	if companyStr != "" {
		id, err := uuid.Parse(companyStr)
		if err != nil {
			logger.Error("invalid company ID format", "error", err)
			os.Exit(1)
		}
		companyID = pgtype.UUID{Bytes: id, Valid: true}
		fmt.Printf("Filtering to company: %s\n", companyStr)
	}

	// Parse the --since flag
	var since pgtype.Timestamptz
	if sinceStr != "" {
		parsedTime, err := parseSinceFlag(sinceStr)
		if err != nil {
			logger.Error("invalid --since value", "value", sinceStr, "error", err)
			os.Exit(1)
		}
		since = pgtype.Timestamptz{Time: parsedTime, Valid: true}
		fmt.Printf("Filtering calls since: %s\n", parsedTime.Format(time.RFC3339))
	}

	geminiClient, err := ai.NewRetryableGeminiClient(ctx, cfg.VertexProjectID, "")
	if err != nil {
		logger.Error("failed to create Gemini client", "error", err)
		os.Exit(1)
	}

	summarizer := summarizers.NewGeminiSummarizer(geminiClient, summarizers.WithGeminiLogger(logger))
	extractor := summarizers.NewActionItemExtractor(geminiClient)
	engine := summarizers.NewSummaryBackfillEngine(pool, summarizer, extractor, logger)

	result, err := engine.Run(ctx, summarizers.BackfillOptions{
		BatchSize:   batchSize,
		CompanyID:   companyID,
		OnlyMissing: !force && !tasksOnly,
		CreateTasks: createTasks || tasksOnly,
		TasksOnly:   tasksOnly,
		LinkCalls:   linkCalls,
		Since:       since,
	})

	if err != nil && err != context.Canceled {
		logger.Error("summarization failed", "error", err)
		os.Exit(1)
	}

	fmt.Printf("\nAI summarization complete!\n")
	fmt.Printf("  Processed: %d\n", result.CallsProcessed)
	fmt.Printf("  Generated: %d\n", result.SummariesGenerated)
	fmt.Printf("  Tasks:     %d\n", result.TasksCreated)
}

func runTranscriptLogs(cmd *cobra.Command, args []string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		logger.Info("received shutdown signal, stopping...")
		if otel.IsEnabled() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := otel.ShutdownMetricsServer(ctx); err != nil {
				logger.Error("metrics server shutdown error", "error", err)
			}
		}
		cancel()
	}()

	if cfg.VertexProjectID == "" {
		logger.Error("VERTEX_PROJECT_ID is required")
		os.Exit(1)
	}

	pool, err := connectWithRetry(ctx, cfg.DatabaseURL, 10, 2*time.Second)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	batchSize, _ := cmd.Flags().GetInt("batch-size")

	geminiClient, err := ai.NewRetryableGeminiClient(ctx, cfg.VertexProjectID, "")
	if err != nil {
		logger.Error("failed to create Gemini client", "error", err)
		os.Exit(1)
	}

	summarizer := summarizers.NewGeminiSummarizer(geminiClient, summarizers.WithGeminiLogger(logger))
	engine := transcriptlogs.NewTranscriptLogEngine(db.New(pool), summarizer, logger)
	result, err := engine.Run(ctx, batchSize)
	if err != nil && err != context.Canceled {
		logger.Error("transcript log processing failed", "error", err)
		os.Exit(1)
	}

	fmt.Printf("\nTranscript log processing complete!\n")
	fmt.Printf("  Processed: %d\n", result.Processed)
	fmt.Printf("  Succeeded: %d\n", result.Succeeded)
	fmt.Printf("  Failed:    %d\n", result.Failed)
}

func runSentiment(cmd *cobra.Command, args []string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		logger.Info("received shutdown signal, stopping...")
		// Shutdown metrics server
		if otel.IsEnabled() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := otel.ShutdownMetricsServer(ctx); err != nil {
				logger.Error("metrics server shutdown error", "error", err)
			}
		}
		cancel()
	}()

	if cfg.VertexProjectID == "" {
		logger.Error("VERTEX_PROJECT_ID is required")
		os.Exit(1)
	}

	// Connect to database with retry logic for Cloud SQL Proxy readiness
	pool, err := connectWithRetry(ctx, cfg.DatabaseURL, 10, 2*time.Second)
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
	_, err = otel.Init("customer360-ai-worker", ":"+metricsPort)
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

	numWorkers, _ := cmd.Flags().GetInt("workers")
	watchMode, _ := cmd.Flags().GetBool("watch")
	pollInterval, _ := cmd.Flags().GetDuration("interval")

	churnCfg := ai.ChurnRiskConfig{
		Enabled:      cfg.ChurnRiskEnabled,
		Competitors:  cfg.ChurnCompetitors,
		SoloProducts: cfg.ChurnSoloProducts,
	}

	worker, err := ai.NewSentimentWorker(ctx, pool, logger, ai.SentimentWorkerConfig{
		ProjectID:  cfg.VertexProjectID,
		NumWorkers: numWorkers,
		ChurnRisk:  churnCfg,
	})
	if err != nil {
		logger.Error("failed to create sentiment worker", "error", err)
		os.Exit(1)
	}

	if watchMode {
		err = worker.Watch(ctx, pollInterval)
	} else {
		result, err := worker.ProcessAll(ctx)
		if err != nil && err != context.Canceled {
			logger.Error("sentiment worker failed", "error", err)
			os.Exit(1)
		}
		fmt.Printf("\nSentiment analysis complete!\n")
		fmt.Printf("  Processed: %d\n", result.Processed)
		fmt.Printf("  Succeeded: %d\n", result.Succeeded)
	}

	if err != nil && err != context.Canceled {
		os.Exit(1)
	}
}

func runEnvironmentSweep(cmd *cobra.Command, args []string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		logger.Info("received shutdown signal, stopping...")
		// Shutdown metrics server
		if otel.IsEnabled() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := otel.ShutdownMetricsServer(ctx); err != nil {
				logger.Error("metrics server shutdown error", "error", err)
			}
		}
		cancel()
	}()

	if cfg.VertexProjectID == "" {
		logger.Error("VERTEX_PROJECT_ID is required")
		os.Exit(1)
	}

	// Connect to database with retry logic for Cloud SQL Proxy readiness
	pool, err := connectWithRetry(ctx, cfg.DatabaseURL, 10, 2*time.Second)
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
	_, err = otel.Init("customer360-ai-worker", ":"+metricsPort)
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

	numWorkers, _ := cmd.Flags().GetInt("workers")
	sweepInterval, _ := cmd.Flags().GetInt("sweep-interval")
	watchMode, _ := cmd.Flags().GetBool("watch")
	pollInterval, _ := cmd.Flags().GetDuration("interval")

	worker, err := ai.NewEnvironmentSweepWorker(ctx, pool, logger, ai.EnvironmentSweepConfig{
		ProjectID:     cfg.VertexProjectID,
		NumWorkers:    numWorkers,
		SweepInterval: sweepInterval,
	})
	if err != nil {
		logger.Error("failed to create environment sweep worker", "error", err)
		os.Exit(1)
	}

	fmt.Printf("Starting environment sweep worker...\n")
	fmt.Printf("  Project ID:      %s\n", cfg.VertexProjectID)
	fmt.Printf("  Workers:         %d\n", numWorkers)
	fmt.Printf("  Sweep interval:  %d days\n", sweepInterval)

	if watchMode {
		err = worker.Watch(ctx, pollInterval)
	} else {
		result, err := worker.ProcessAll(ctx)
		if err != nil && err != context.Canceled {
			logger.Error("environment sweep failed", "error", err)
			os.Exit(1)
		}
		fmt.Printf("\nEnvironment sweep complete!\n")
		fmt.Printf("  Accounts processed:  %d\n", result.AccountsProcessed)
		fmt.Printf("  Suggestions created: %d\n", result.SuggestionsCreated)
		fmt.Printf("  Errors:              %d\n", result.Errors)
		fmt.Printf("  Duration:            %s\n", result.Duration)
	}

	if err != nil && err != context.Canceled {
		os.Exit(1)
	}
}

func runSentimentBackfill(cmd *cobra.Command, args []string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		logger.Info("received shutdown signal, stopping...")
		cancel()
	}()

	// Connect to database
	pool, err := connectWithRetry(ctx, cfg.DatabaseURL, 10, 2*time.Second)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	batchSize, _ := cmd.Flags().GetInt("batch-size")
	sinceStr, _ := cmd.Flags().GetString("since")
	sourceTypesStr, _ := cmd.Flags().GetStringSlice("source")
	companyStr, _ := cmd.Flags().GetString("company")
	dryRun, _ := cmd.Flags().GetBool("dry-run")

	// Parse since date
	var since pgtype.Timestamptz
	if sinceStr != "" {
		t, err := time.Parse(time.RFC3339, sinceStr)
		if err != nil {
			logger.Error("invalid since date format, use RFC3339", "error", err)
			os.Exit(1)
		}
		since = pgtype.Timestamptz{Time: t, Valid: true}
	}

	// Parse company ID
	var companyID pgtype.UUID
	if companyStr != "" {
		id, err := uuid.Parse(companyStr)
		if err != nil {
			logger.Error("invalid company ID format", "error", err)
			os.Exit(1)
		}
		companyID = pgtype.UUID{Bytes: id, Valid: true}
	}

	queries := db.New(pool)

	fmt.Println("Starting sentiment backfill...")
	if len(sourceTypesStr) > 0 {
		fmt.Printf("  Source types:    %v\n", sourceTypesStr)
	} else {
		fmt.Println("  Source types:    all")
	}
	fmt.Printf("  Prompt version:  %s\n", ai.SentimentPromptVersion)
	fmt.Printf("  Batch size:      %d\n", batchSize)
	if since.Valid {
		fmt.Printf("  Since:           %s\n", since.Time.Format(time.RFC3339))
	}
	if companyID.Valid {
		fmt.Printf("  Company:         %s\n", uuid.UUID(companyID.Bytes).String())
	}
	if dryRun {
		fmt.Println("  Mode:            DRY RUN (no jobs will be created)")
	}

	// Count chunks needing backfill
	count, err := queries.CountChunksForSentimentBackfill(ctx, db.CountChunksForSentimentBackfillParams{
		Column1:                companyID,
		Column2:                since,
		Column3:                sourceTypesStr,
		SentimentPromptVersion: pgtype.Text{String: ai.SentimentPromptVersion, Valid: true},
	})
	if err != nil {
		logger.Error("failed to count chunks for backfill", "error", err)
		os.Exit(1)
	}

	fmt.Printf("\nChunks needing backfill: %d\n", count)

	if dryRun {
		fmt.Println("\nDry run complete. Use without --dry-run to create jobs.")
		return
	}

	if count == 0 {
		fmt.Println("No chunks need sentiment backfill.")
		return
	}

	// Process in batches
	// Note: Always use OFFSET 0 because the query excludes chunks that already have jobs.
	// As we create jobs, those chunks are filtered out, so we always want the "first" batch.
	var totalQueued int64
	for {
		select {
		case <-ctx.Done():
			fmt.Printf("\nInterrupted. Queued %d jobs before stopping.\n", totalQueued)
			return
		default:
		}

		// Get batch of chunk IDs (always offset 0 - query excludes chunks with existing jobs)
		chunkIDs, err := queries.ListChunksForSentimentBackfill(ctx, db.ListChunksForSentimentBackfillParams{
			Column1:                companyID,
			Column2:                since,
			Column3:                sourceTypesStr,
			SentimentPromptVersion: pgtype.Text{String: ai.SentimentPromptVersion, Valid: true},
			Limit:                  int32(batchSize),
			Offset:                 0, // Always 0 - query filters out chunks with jobs
		})
		if err != nil {
			logger.Error("failed to list chunks for backfill", "error", err)
			os.Exit(1)
		}

		if len(chunkIDs) == 0 {
			break
		}

		// Create jobs for each chunk
		for _, chunkID := range chunkIDs {
			_, err := queries.CreateChunkJob(ctx, db.CreateChunkJobParams{
				ChunkID: chunkID,
				JobType: "sentiment",
			})
			if err != nil {
				logger.Warn("failed to create job for chunk", "chunkID", chunkID, "error", err)
				continue
			}
			totalQueued++
		}

		fmt.Printf("  Queued batch: %d jobs (total: %d)\n", len(chunkIDs), totalQueued)

		// Small pause between batches
		time.Sleep(100 * time.Millisecond)
	}

	fmt.Printf("\nSentiment backfill complete!\n")
	fmt.Printf("  Jobs queued: %d\n", totalQueued)
	fmt.Println("\nRun 'ai-worker sentiment' to process the queued jobs.")
}

func runSeverityBackfill(cmd *cobra.Command, args []string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		logger.Info("received shutdown signal, stopping...")
		cancel()
	}()

	batchSize, _ := cmd.Flags().GetInt("batch-size")
	companyStr, _ := cmd.Flags().GetString("company")
	dryRun, _ := cmd.Flags().GetBool("dry-run")

	// Connect to database
	pool, err := connectWithRetry(ctx, cfg.DatabaseURL, 10, 2*time.Second)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	// Parse optional company ID
	var companyID pgtype.UUID
	if companyStr != "" {
		id, err := uuid.Parse(companyStr)
		if err != nil {
			logger.Error("invalid company ID format", "error", err)
			os.Exit(1)
		}
		companyID = pgtype.UUID{Bytes: id, Valid: true}
	}

	queries := db.New(pool)

	fmt.Println("Starting severity/affect backfill for non-zendesk sources...")
	fmt.Printf("  Batch size: %d\n", batchSize)
	if companyID.Valid {
		fmt.Printf("  Company:    %s\n", uuid.UUID(companyID.Bytes).String())
	}
	if dryRun {
		fmt.Println("  Mode:       DRY RUN (no jobs will be created)")
	}

	// Count chunks needing backfill
	count, err := queries.CountChunksNeedingSeverityBackfill(ctx, companyID)
	if err != nil {
		logger.Error("failed to count chunks for severity backfill", "error", err)
		os.Exit(1)
	}

	fmt.Printf("\nNon-zendesk chunks needing severity/affect: %d\n", count)

	if dryRun {
		fmt.Println("\nDry run complete. Use without --dry-run to create jobs.")
		return
	}

	if count == 0 {
		fmt.Println("No chunks need severity/affect backfill.")
		return
	}

	// Process in batches
	var totalQueued int64
	for {
		select {
		case <-ctx.Done():
			fmt.Printf("\nInterrupted. Queued %d jobs before stopping.\n", totalQueued)
			return
		default:
		}

		// Get batch of chunk IDs (always offset 0 - query excludes chunks with queued jobs)
		chunkIDs, err := queries.ListChunksNeedingSeverityBackfill(ctx, db.ListChunksNeedingSeverityBackfillParams{
			Column1: companyID,
			Limit:   int32(batchSize),
			Offset:  0,
		})
		if err != nil {
			logger.Error("failed to list chunks for severity backfill", "error", err)
			os.Exit(1)
		}

		if len(chunkIDs) == 0 {
			break
		}

		// Force re-queue sentiment jobs for each chunk (will re-run with v4 prompt)
		// Use ForceRequeueChunkJob to override completed status
		for _, chunkID := range chunkIDs {
			_, err := queries.ForceRequeueChunkJob(ctx, db.ForceRequeueChunkJobParams{
				ChunkID: chunkID,
				JobType: "sentiment",
			})
			if err != nil {
				logger.Warn("failed to create job for chunk", "chunkID", chunkID, "error", err)
				continue
			}
			totalQueued++
		}

		fmt.Printf("  Queued batch: %d jobs (total: %d)\n", len(chunkIDs), totalQueued)

		// Small pause between batches
		time.Sleep(100 * time.Millisecond)
	}

	fmt.Printf("\nSeverity/affect backfill complete!\n")
	fmt.Printf("  Jobs queued: %d\n", totalQueued)
	fmt.Println("\nRun 'ai-worker sentiment' to process the queued jobs.")
}

func runBackfill(cmd *cobra.Command, args []string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		logger.Info("received shutdown signal, stopping...")
		cancel()
	}()

	// Connect to database
	pool, err := connectWithRetry(ctx, cfg.DatabaseURL, 10, 2*time.Second)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	batchSize, _ := cmd.Flags().GetInt("batch-size")
	sinceStr, _ := cmd.Flags().GetString("since")
	sourceTypesStr, _ := cmd.Flags().GetStringSlice("source")

	// Parse since date
	var since *time.Time
	if sinceStr != "" {
		t, err := time.Parse(time.RFC3339, sinceStr)
		if err != nil {
			logger.Error("invalid since date format, use RFC3339", "error", err)
			os.Exit(1)
		}
		since = &t
	}

	// Convert source types from strings
	var sourceTypes []string
	if len(sourceTypesStr) > 0 {
		sourceTypes = sourceTypesStr
	}

	// Create backfill engine
	engine := ai.NewBackfillEngine(pool, logger)

	fmt.Println("Starting interaction backfill...")
	if len(sourceTypes) > 0 {
		fmt.Printf("  Source types: %v\n", sourceTypes)
	} else {
		fmt.Println("  Source types: all")
	}
	fmt.Printf("  Batch size:   %d\n", batchSize)
	if since != nil {
		fmt.Printf("  Since:        %s\n", since.Format(time.RFC3339))
	}

	// Run backfill
	opts := ai.BuildBackfillOptions(sourceTypes, since, batchSize)
	result, err := engine.Backfill(ctx, opts)
	if err != nil && err != context.Canceled {
		logger.Error("backfill failed", "error", err)
		os.Exit(1)
	}

	fmt.Printf("\nBackfill complete!\n")
	fmt.Printf("  Interactions processed: %d\n", result.InteractionsProcessed)
	fmt.Printf("  Interactions created:   %d\n", result.InteractionsCreated)
	fmt.Printf("  Chunks created:         %d\n", result.ChunksCreated)
	fmt.Printf("  Jobs enqueued:          %d\n", result.JobsEnqueued)
	fmt.Printf("  Errors:                 %d\n", result.Errors)
	fmt.Printf("  Duration:               %s\n", result.Duration)
}

func runInteractionJobs(cmd *cobra.Command, args []string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		logger.Info("received shutdown signal, stopping...")
		cancel()
	}()

	// Connect to database
	pool, err := connectWithRetry(ctx, cfg.DatabaseURL, 10, 2*time.Second)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	batchSize, _ := cmd.Flags().GetInt("batch-size")
	watchMode, _ := cmd.Flags().GetBool("watch")
	pollInterval, _ := cmd.Flags().GetDuration("interval")
	sourceType, _ := cmd.Flags().GetString("source")

	// Create interaction job processor
	processor := ai.NewInteractionJobProcessor(pool, logger)

	fmt.Println("Starting interaction job processor...")
	if sourceType != "" {
		fmt.Printf("  Source type:  %s\n", sourceType)
	} else {
		fmt.Println("  Source types: all")
	}
	fmt.Printf("  Batch size:   %d\n", batchSize)
	fmt.Printf("  Watch mode:   %v\n", watchMode)

	if watchMode {
		err = processor.Watch(ctx, pollInterval, batchSize, sourceType)
	} else {
		result, err := processor.ProcessBatch(ctx, batchSize, sourceType)
		if err != nil && err != context.Canceled {
			logger.Error("interaction job processing failed", "error", err)
			os.Exit(1)
		}
		fmt.Printf("\nInteraction job processing complete!\n")
		fmt.Printf("  Processed: %d\n", result.Processed)
		fmt.Printf("  Succeeded: %d\n", result.Succeeded)
		fmt.Printf("  Failed:    %d\n", result.Failed)
	}

	if err != nil && err != context.Canceled {
		os.Exit(1)
	}
}

func runEmbedDocs(cmd *cobra.Command, args []string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		logger.Info("received shutdown signal, stopping...")
		cancel()
	}()

	if cfg.VertexProjectID == "" {
		logger.Error("VERTEX_PROJECT_ID is required")
		os.Exit(1)
	}

	// Connect to database
	pool, err := connectWithRetry(ctx, cfg.DatabaseURL, 10, 2*time.Second)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	// Get flags
	hashCheck, _ := cmd.Flags().GetBool("hash-check")
	force, _ := cmd.Flags().GetBool("force")
	contentDir, _ := cmd.Flags().GetString("content-dir")

	// Create embedder
	embedder, err := docs.NewEmbedder(ctx, pool, logger, docs.Config{
		ContentDir: contentDir,
		ProjectID:  cfg.VertexProjectID,
	})
	if err != nil {
		logger.Error("failed to create embedder", "error", err)
		os.Exit(1)
	}
	defer embedder.Close()

	fmt.Println("Starting documentation embedding...")
	fmt.Printf("  Hash check: %v\n", hashCheck)
	fmt.Printf("  Force:      %v\n", force)

	// Process all documentation files
	stats, err := embedder.EmbedDocs(ctx, hashCheck, force)
	if err != nil && err != context.Canceled {
		logger.Error("documentation embedding failed", "error", err)
		os.Exit(1)
	}

	// Print results (AC #8: "Processed X articles, Y chunks embedded")
	fmt.Printf("\nProcessed %d articles, %d chunks embedded\n", len(stats.Processed), stats.TotalChunks)
	fmt.Printf("  Skipped:   %d\n", len(stats.Skipped))
	fmt.Printf("  Failed:    %d\n", len(stats.Failed))

	// Print details for processed files
	if len(stats.Processed) > 0 {
		fmt.Println("\nProcessed files:")
		for path, action := range stats.Processed {
			fmt.Printf("  - %s: %s\n", path, action)
		}
	}

	// Print failures if any
	if len(stats.Failed) > 0 {
		fmt.Println("\nFailed files:")
		for path, errMsg := range stats.Failed {
			fmt.Printf("  - %s: %s\n", path, errMsg)
		}
		os.Exit(1)
	}
}

// parseSinceFlag parses a --since flag value into a time.Time
// Supports:
//   - Relative durations: "7d" (7 days ago), "24h" (24 hours ago), "1w" (1 week ago)
//   - RFC3339 dates: "2024-01-01T00:00:00Z"
//   - Simple dates: "2024-01-01" (treated as start of day UTC)
func parseSinceFlag(s string) (time.Time, error) {
	s = strings.TrimSpace(s)

	// Try relative duration first (e.g., "7d", "24h", "1w")
	if len(s) > 1 {
		suffix := s[len(s)-1]
		numStr := s[:len(s)-1]

		switch suffix {
		case 'd':
			days, err := parseInt(numStr)
			if err == nil {
				return time.Now().AddDate(0, 0, -days), nil
			}
		case 'w':
			weeks, err := parseInt(numStr)
			if err == nil {
				return time.Now().AddDate(0, 0, -weeks*7), nil
			}
		case 'h':
			hours, err := parseInt(numStr)
			if err == nil {
				return time.Now().Add(-time.Duration(hours) * time.Hour), nil
			}
		}
	}

	// Try RFC3339 format
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}

	// Try simple date format (YYYY-MM-DD)
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, nil
	}

	return time.Time{}, fmt.Errorf("cannot parse '%s' as duration (7d, 24h, 1w) or date (2024-01-01)", s)
}

func parseInt(s string) (int, error) {
	var n int
	_, err := fmt.Sscanf(s, "%d", &n)
	return n, err
}

// gongCallIDPattern matches Gong call URLs to extract the call ID
var gongCallIDPattern = regexp.MustCompile(`gong\.io/call\?id=(\d+)`)

func runBackfillTaskAssignees(cmd *cobra.Command, args []string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		logger.Info("received shutdown signal, stopping...")
		cancel()
	}()

	dryRun, _ := cmd.Flags().GetBool("dry-run")
	limit, _ := cmd.Flags().GetInt("limit")

	// Connect to database
	pool, err := connectWithRetry(ctx, cfg.DatabaseURL, 10, 2*time.Second)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	queries := db.New(pool)

	fmt.Println("Starting task assignee backfill from Gong AI summaries...")
	if dryRun {
		fmt.Println("  Mode: DRY RUN (no updates will be made)")
	}

	// Count tasks needing backfill
	count, err := queries.CountTasksNeedingAssigneeBackfill(ctx)
	if err != nil {
		logger.Error("failed to count tasks for backfill", "error", err)
		os.Exit(1)
	}

	fmt.Printf("\nTasks needing assignee backfill: %d\n", count)

	if count == 0 {
		fmt.Println("No tasks need assignee backfill.")
		return
	}

	// Process in batches of 100
	// Track offset for tasks we've seen but couldn't match (they remain in query results)
	batchSize := 100
	var offset int32 = 0
	var totalProcessed, totalUpdated, totalUnmatchable int

	for {
		select {
		case <-ctx.Done():
			fmt.Printf("\nInterrupted. Processed %d tasks, updated %d.\n", totalProcessed, totalUpdated)
			return
		default:
		}

		// Track updates in this batch to calculate unmatchable tasks
		prevUpdated := totalUpdated

		// Get batch of tasks
		// Offset accounts for tasks we've seen but couldn't match (they stay in results)
		batchLimit := int32(batchSize)
		if limit > 0 && totalProcessed+batchSize > limit {
			batchLimit = int32(limit - totalProcessed)
		}

		tasks, err := queries.ListTasksNeedingAssigneeBackfill(ctx, db.ListTasksNeedingAssigneeBackfillParams{
			Limit:  batchLimit,
			Offset: offset,
		})
		if err != nil {
			logger.Error("failed to list tasks for backfill", "error", err)
			os.Exit(1)
		}

		if len(tasks) == 0 {
			break
		}

		for _, task := range tasks {
			totalProcessed++

			// Extract Gong call ID from description
			if !task.Description.Valid || task.Description.String == "" {
				continue
			}

			matches := gongCallIDPattern.FindStringSubmatch(task.Description.String)
			if len(matches) < 2 {
				continue
			}
			gongCallID := matches[1]

			// Look up the Gong call
			call, err := queries.GetGongCallByGongID(ctx, gongCallID)
			if err != nil {
				logger.Debug("could not find Gong call", "gong_call_id", gongCallID, "error", err)
				continue
			}

			// Check if we have an AI summary
			if !call.AiSummary.Valid || call.AiSummary.String == "" {
				continue
			}

			// Extract action items from the summary
			actionItems := summarizers.ExtractActionItemsFromSummary(call.AiSummary.String)
			if len(actionItems) == 0 {
				continue
			}

			// Try to match the task action to an action item
			var matchedAssignee string
			if task.Action.Valid && task.Action.String != "" {
				taskActionLower := strings.ToLower(strings.TrimSpace(task.Action.String))
				for _, item := range actionItems {
					itemDescLower := strings.ToLower(strings.TrimSpace(item.Description))
					if taskActionLower == itemDescLower ||
						strings.Contains(taskActionLower, itemDescLower) ||
						strings.Contains(itemDescLower, taskActionLower) {
						if item.Assignee != "" {
							matchedAssignee = item.Assignee
							break
						}
					}
				}
			}

			if matchedAssignee == "" {
				continue
			}

			// Try to find the user by name to get their UUID
			var assigneeID pgtype.UUID
			user, err := queries.FindUserByName(ctx, matchedAssignee)
			if err == nil {
				assigneeID = user.ID
			}

			fmt.Printf("  Task: %s\n", truncateString(task.Action.String, 60))
			fmt.Printf("    Gong call: %s\n", gongCallID)
			fmt.Printf("    Matched assignee: %s", matchedAssignee)
			if assigneeID.Valid {
				fmt.Printf(" (user found)\n")
			} else {
				fmt.Printf(" (user not found)\n")
			}

			if !dryRun {
				err = queries.UpdateTaskAssigneeFromBackfill(ctx, db.UpdateTaskAssigneeFromBackfillParams{
					ID:            task.ID,
					OwnerSourceID: pgtype.Text{String: matchedAssignee, Valid: true},
					AssigneeID:    assigneeID,
				})
				if err != nil {
					logger.Warn("failed to update task assignee", "task_id", task.ID, "error", err)
					continue
				}
			}

			totalUpdated++

			if limit > 0 && totalProcessed >= limit {
				break
			}
		}

		if limit > 0 && totalProcessed >= limit {
			break
		}

		// Increment offset by tasks we couldn't match (they remain in query results)
		// Tasks we updated drop out of results, so we don't count them in offset
		batchUnmatchable := len(tasks) - (totalUpdated - prevUpdated)
		if batchUnmatchable > 0 {
			offset += int32(batchUnmatchable)
			totalUnmatchable += batchUnmatchable
		}

		// Small pause between batches
		time.Sleep(50 * time.Millisecond)
	}

	fmt.Printf("\nTask assignee backfill complete!\n")
	fmt.Printf("  Tasks processed: %d\n", totalProcessed)
	fmt.Printf("  Tasks updated: %d\n", totalUpdated)
	fmt.Printf("  Tasks unmatched: %d\n", totalUnmatchable)
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

func runIngestBugreports(cmd *cobra.Command, args []string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		logger.Info("received shutdown signal, stopping...")
		cancel()
	}()

	dirPath, _ := cmd.Flags().GetString("dir")
	dryRun, _ := cmd.Flags().GetBool("dry-run")

	entries, err := os.ReadDir(dirPath)
	if err != nil {
		logger.Error("failed to read snapshots directory", "path", dirPath, "error", err)
		os.Exit(1)
	}

	var pool *pgxpool.Pool
	var queries *db.Queries
	if !dryRun {
		pool, err = connectWithRetry(ctx, cfg.DatabaseURL, 10, 2*time.Second)
		if err != nil {
			logger.Error("failed to connect to database", "error", err)
			os.Exit(1)
		}
		defer pool.Close()
		queries = db.New(pool)
	}

	fmt.Println("Starting bug report ingestion...")
	fmt.Printf("  Directory: %s\n", dirPath)
	if dryRun {
		fmt.Println("  Mode:      DRY RUN (no database writes)")
	}

	var stats struct {
		Parsed          int
		Matched         int
		Skipped         int
		Errors          int
		ClustersUpsert  int
		ProductsUpsert  int
		FeaturesUpsert  int
		EnvsCreated     int
		CompanyNotFound int
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		select {
		case <-ctx.Done():
			fmt.Printf("\nInterrupted.\n")
			return
		default:
		}

		snapshotDir := filepath.Join(dirPath, entry.Name())
		report, err := bugreport.ParseDirectory(snapshotDir, logger)
		if err != nil {
			logger.Warn("failed to parse snapshot", "dir", entry.Name(), "error", err)
			stats.Errors++
			continue
		}
		stats.Parsed++

		if dryRun {
			fmt.Printf("\n[%s] customer=%s cluster=%s k8s=%s cloud=%s/%s\n",
				entry.Name(), report.Metadata.CustomerName, report.Cluster.Name,
				report.Cluster.KubernetesVersion, report.Cluster.CloudProvider, report.Cluster.Platform)
			for _, p := range report.Products {
				fmt.Printf("  product: %s %s (dp=%s, sidecars=%d, gw=%d, zt=%d)\n",
					p.Name, p.Version, p.DataplaneMode, p.SidecarCount, p.GatewayCount, p.ZtunnelCount)
			}
			if len(report.FeatureUsage) > 0 {
				fmt.Printf("  features: %d types\n", len(report.FeatureUsage))
			}
			continue
		}

		// Step 3: Match to company
		company, err := queries.FindCompanyByName(ctx, report.Metadata.CustomerName)
		if err != nil {
			logger.Warn("company not found", "customer", report.Metadata.CustomerName, "dir", entry.Name())
			stats.CompanyNotFound++
			continue
		}
		stats.Matched++

		// Step 4: Match or create environment
		envs, err := queries.ListEnvironmentsByCompany(ctx, company.ID)
		if err != nil {
			logger.Error("failed to list environments", "company", report.Metadata.CustomerName, "error", err)
			stats.Errors++
			continue
		}

		isProd := report.Metadata.IsProduction == "prod"
		var envID pgtype.UUID
		matched := false

		// Try to match existing environment by is_production flag
		for _, env := range envs {
			if env.IsProduction == isProd {
				envID = env.ID
				matched = true
				break
			}
		}

		// If no match and we have environments, use the first one
		if !matched && len(envs) > 0 {
			envID = envs[0].ID
			matched = true
		}

		// Create new environment if none exists
		if !matched {
			envName := report.Metadata.CustomerName
			if isProd {
				envName += " Production"
			} else if report.Metadata.IsProduction == "nonprod" {
				envName += " Non-Production"
			}

			env, err := queries.CreateEnvironment(ctx, db.CreateEnvironmentParams{
				CompanyID:         company.ID,
				Name:              envName,
				IsProduction:      isProd,
				CloudProvider:     textVal(report.Cluster.CloudProvider),
				Platform:          textVal(report.Cluster.Platform),
				KubernetesVersion: textVal(report.Cluster.KubernetesVersion),
				NodeCount:         int4Val(int32(report.Cluster.NodeCount)),
			})
			if err != nil {
				logger.Error("failed to create environment", "company", report.Metadata.CustomerName, "error", err)
				stats.Errors++
				continue
			}
			envID = env.ID
			stats.EnvsCreated++
		}

		// Step 5: Upsert cluster
		if report.Cluster.Name != "" {
			clusterName := report.Cluster.Name
			// Truncate very long cluster names (some are full ARN paths)
			if len(clusterName) > 200 {
				clusterName = clusterName[:200]
			}

			_, err = queries.UpsertClusterByName(ctx, db.UpsertClusterByNameParams{
				EnvironmentID:     envID,
				Name:              clusterName,
				Region:            textVal(report.Cluster.Region),
				KubernetesVersion: textVal(report.Cluster.KubernetesVersion),
				NodeCount:         int4Val(int32(report.Cluster.NodeCount)),
				Cni:               textVal(report.Cluster.CNI),
				CniVersion:        textVal(report.Cluster.CNIVersion),
				ContainerRuntime:  textVal(report.Cluster.ContainerRuntime),
				Architecture:      textVal(report.Cluster.Architecture),
				InstanceTypes:     report.Cluster.InstanceTypes,
				ApiServerUrl:      textVal(report.Cluster.APIServerURL),
				SnapshotDate:      dateVal(report.Cluster.SnapshotDate),
				SourceTicketID:    textVal(report.Metadata.TicketID),
			})
			if err != nil {
				logger.Error("failed to upsert cluster", "cluster", clusterName, "error", err)
				stats.Errors++
			} else {
				stats.ClustersUpsert++
			}

			// Also set proxy counts on the cluster
			for _, p := range report.Products {
				if p.ProxyCount > 0 {
					_, err = queries.UpsertClusterByName(ctx, db.UpsertClusterByNameParams{
						EnvironmentID:  envID,
						Name:           clusterName,
						ProxyCount:     int4Val(int32(p.ProxyCount)),
						SidecarCount:   int4Val(int32(p.SidecarCount)),
						GatewayCount:   int4Val(int32(p.GatewayCount)),
						ZtunnelCount:   int4Val(int32(p.ZtunnelCount)),
						SourceTicketID: textVal(report.Metadata.TicketID),
					})
					if err != nil {
						logger.Warn("failed to update proxy counts", "cluster", clusterName, "error", err)
					}
					break
				}
			}
		}

		// Step 5: Upsert products
		for _, p := range report.Products {
			if p.Name == "" {
				continue
			}
			_, err = queries.UpsertProductByName(ctx, db.UpsertProductByNameParams{
				EnvironmentID:   envID,
				ProductName:     p.Name,
				ProductVersion:  textVal(p.Version),
				Distribution:    textVal(p.Distribution),
				IsSoloProduct:   p.IsSoloProduct,
				Features:        p.Features,
				DataplaneMode:   textVal(p.DataplaneMode),
				MtlsMode:        textVal(p.MtlsMode),
				OutboundPolicy:  textVal(p.OutboundPolicy),
				DnsCapture:      boolVal(p.DNSCapture),
				AmbientEnabled:  boolVal(p.AmbientEnabled),
				TracingProvider: textVal(p.TracingProvider),
				SourceTicketID:  textVal(report.Metadata.TicketID),
			})
			if err != nil {
				logger.Error("failed to upsert product", "product", p.Name, "error", err)
				stats.Errors++
			} else {
				stats.ProductsUpsert++
			}
		}

		// Step 5: Upsert feature usage
		for _, f := range report.FeatureUsage {
			_, err = queries.UpsertFeatureUsage(ctx, db.UpsertFeatureUsageParams{
				EnvironmentID:  envID,
				Category:       f.Category,
				FeatureName:    f.FeatureName,
				ResourceCount:  int32(f.ResourceCount),
				LastSeenAt:     dateVal(report.Cluster.SnapshotDate),
				SourceTicketID: textVal(report.Metadata.TicketID),
			})
			if err != nil {
				logger.Warn("failed to upsert feature", "feature", f.FeatureName, "error", err)
			} else {
				stats.FeaturesUpsert++
			}
		}

		logger.Info("ingested snapshot",
			"customer", report.Metadata.CustomerName,
			"cluster", report.Cluster.Name,
			"products", len(report.Products),
			"features", len(report.FeatureUsage),
		)
	}

	fmt.Printf("\nBug report ingestion complete!\n")
	fmt.Printf("  Parsed:            %d\n", stats.Parsed)
	fmt.Printf("  Matched to acct:   %d\n", stats.Matched)
	fmt.Printf("  Company not found: %d\n", stats.CompanyNotFound)
	fmt.Printf("  Envs created:      %d\n", stats.EnvsCreated)
	fmt.Printf("  Clusters upserted: %d\n", stats.ClustersUpsert)
	fmt.Printf("  Products upserted: %d\n", stats.ProductsUpsert)
	fmt.Printf("  Features upserted: %d\n", stats.FeaturesUpsert)
	fmt.Printf("  Errors:            %d\n", stats.Errors)
}

func runIngestSnapshots(cmd *cobra.Command, args []string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		logger.Info("received shutdown signal, stopping...")
		cancel()
	}()

	dirPath, _ := cmd.Flags().GetString("dir")
	dryRun, _ := cmd.Flags().GetBool("dry-run")

	entries, err := os.ReadDir(dirPath)
	if err != nil {
		logger.Error("failed to read snapshots directory", "path", dirPath, "error", err)
		os.Exit(1)
	}

	var pool *pgxpool.Pool
	var queries *db.Queries
	if !dryRun {
		pool, err = connectWithRetry(ctx, cfg.DatabaseURL, 10, 2*time.Second)
		if err != nil {
			logger.Error("failed to connect to database", "error", err)
			os.Exit(1)
		}
		defer pool.Close()
		queries = db.New(pool)
	}

	fmt.Println("Starting product snapshot ingestion...")
	fmt.Printf("  Directory: %s\n", dirPath)
	if dryRun {
		fmt.Println("  Mode:      DRY RUN (no database writes)")
	}

	var stats struct {
		Total           int
		Parsed          int
		HasData         int
		Matched         int
		Errors          int
		ProductsUpsert  int
		FeaturesUpsert  int
		ScaleUpdated    int
		EnvsCreated     int
		CompanyNotFound int
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		select {
		case <-ctx.Done():
			fmt.Printf("\nInterrupted.\n")
			return
		default:
		}

		stats.Total++
		snapshotDir := filepath.Join(dirPath, entry.Name())
		snap, err := snapshot.ParseDirectory(snapshotDir, logger)
		if err != nil {
			logger.Warn("failed to parse snapshot", "dir", entry.Name(), "error", err)
			stats.Errors++
			continue
		}
		stats.Parsed++

		// Skip snapshots with no parseable data
		if snap.ScaleMetrics.ServiceCount == 0 && len(snap.Products) == 0 && len(snap.FeatureUsage) == 0 {
			continue
		}
		stats.HasData++

		if dryRun {
			fmt.Printf("\n[%s] customer=%s\n", entry.Name(), snap.Metadata.CustomerName)
			fmt.Printf("  scale: services=%d deployments=%d namespaces=%d workspaces=%d\n",
				snap.ScaleMetrics.ServiceCount, snap.ScaleMetrics.DeploymentCount,
				snap.ScaleMetrics.NamespaceCount, snap.ScaleMetrics.WorkspaceCount)
			for _, p := range snap.Products {
				fmt.Printf("  product: %s %s (%s)\n", p.Name, p.Version, p.Distribution)
			}
			fmt.Printf("  features: %d types\n", len(snap.FeatureUsage))
			continue
		}

		// Match to company
		company, err := queries.FindCompanyByName(ctx, snap.Metadata.CustomerName)
		if err != nil {
			logger.Warn("company not found", "customer", snap.Metadata.CustomerName, "dir", entry.Name())
			stats.CompanyNotFound++
			continue
		}
		stats.Matched++

		// Match or create environment
		envs, err := queries.ListEnvironmentsByCompany(ctx, company.ID)
		if err != nil {
			logger.Error("failed to list environments", "company", snap.Metadata.CustomerName, "error", err)
			stats.Errors++
			continue
		}

		isProd := snap.Metadata.IsProduction == "prod"
		var envID pgtype.UUID
		matched := false

		for _, env := range envs {
			if env.IsProduction == isProd {
				envID = env.ID
				matched = true
				break
			}
		}
		if !matched && len(envs) > 0 {
			envID = envs[0].ID
			matched = true
		}

		if !matched {
			envName := snap.Metadata.CustomerName
			if isProd {
				envName += " Production"
			} else if snap.Metadata.IsProduction == "nonprod" {
				envName += " Non-Production"
			}

			env, err := queries.CreateEnvironment(ctx, db.CreateEnvironmentParams{
				CompanyID:    company.ID,
				Name:         envName,
				IsProduction: isProd,
			})
			if err != nil {
				logger.Error("failed to create environment", "company", snap.Metadata.CustomerName, "error", err)
				stats.Errors++
				continue
			}
			envID = env.ID
			stats.EnvsCreated++
		}

		// Update scale metrics
		if snap.ScaleMetrics.ServiceCount > 0 || snap.ScaleMetrics.DeploymentCount > 0 {
			err = queries.UpdateEnvironmentScaleMetrics(ctx, db.UpdateEnvironmentScaleMetricsParams{
				ID:              envID,
				ServiceCount:    int4Val(int32(snap.ScaleMetrics.ServiceCount)),
				DeploymentCount: int4Val(int32(snap.ScaleMetrics.DeploymentCount)),
				NamespaceCount:  int4Val(int32(snap.ScaleMetrics.NamespaceCount)),
				WorkspaceCount:  int4Val(int32(snap.ScaleMetrics.WorkspaceCount)),
			})
			if err != nil {
				logger.Error("failed to update scale metrics", "error", err)
				stats.Errors++
			} else {
				stats.ScaleUpdated++
			}
		}

		// Upsert products
		for _, p := range snap.Products {
			if p.Name == "" {
				continue
			}
			_, err = queries.UpsertProductByName(ctx, db.UpsertProductByNameParams{
				EnvironmentID:  envID,
				ProductName:    p.Name,
				ProductVersion: textVal(p.Version),
				Distribution:   textVal(p.Distribution),
				IsSoloProduct:  p.IsSoloProduct,
				SourceTicketID: textVal(snap.Metadata.TicketID),
			})
			if err != nil {
				logger.Error("failed to upsert product", "product", p.Name, "error", err)
				stats.Errors++
			} else {
				stats.ProductsUpsert++
			}
		}

		// Upsert feature usage
		for _, f := range snap.FeatureUsage {
			_, err = queries.UpsertFeatureUsage(ctx, db.UpsertFeatureUsageParams{
				EnvironmentID:  envID,
				Category:       f.Category,
				FeatureName:    f.FeatureName,
				ResourceCount:  int32(f.ResourceCount),
				LastSeenAt:     dateVal(snap.SnapshotDate),
				SourceTicketID: textVal(snap.Metadata.TicketID),
			})
			if err != nil {
				logger.Warn("failed to upsert feature", "feature", f.FeatureName, "error", err)
			} else {
				stats.FeaturesUpsert++
			}
		}

		logger.Info("ingested snapshot",
			"customer", snap.Metadata.CustomerName,
			"products", len(snap.Products),
			"features", len(snap.FeatureUsage),
			"services", snap.ScaleMetrics.ServiceCount,
		)
	}

	fmt.Printf("\nProduct snapshot ingestion complete!\n")
	fmt.Printf("  Total directories:  %d\n", stats.Total)
	fmt.Printf("  Parsed:             %d\n", stats.Parsed)
	fmt.Printf("  With data:          %d\n", stats.HasData)
	fmt.Printf("  Matched to acct:    %d\n", stats.Matched)
	fmt.Printf("  Company not found:  %d\n", stats.CompanyNotFound)
	fmt.Printf("  Envs created:       %d\n", stats.EnvsCreated)
	fmt.Printf("  Scale updated:      %d\n", stats.ScaleUpdated)
	fmt.Printf("  Products upserted:  %d\n", stats.ProductsUpsert)
	fmt.Printf("  Features upserted:  %d\n", stats.FeaturesUpsert)
	fmt.Printf("  Errors:             %d\n", stats.Errors)
}

// pgtype helpers for bugreport ingestion
func textVal(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

func int4Val(n int32) pgtype.Int4 {
	if n == 0 {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: n, Valid: true}
}

func dateVal(t time.Time) pgtype.Date {
	if t.IsZero() {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: t, Valid: true}
}

func boolVal(b *bool) pgtype.Bool {
	if b == nil {
		return pgtype.Bool{}
	}
	return pgtype.Bool{Bool: *b, Valid: true}
}
