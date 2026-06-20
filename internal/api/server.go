package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/ai"
	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/google"
	"github.com/solo-io/customer360/internal/salesforce"
	"github.com/solo-io/customer360/internal/triggers"
	"github.com/solo-io/customer360/internal/triggers/actions"
	"github.com/solo-io/customer360/internal/triggers/conditions"
	"github.com/solo-io/customer360/internal/zendesk"

	_ "github.com/solo-io/customer360/docs"            // Swagger docs
	"github.com/solo-io/customer360/internal/api/docs" // Swagger types
)

// swagger type reference
var _ = docs.ErrorResponse{}

// contextKey is a custom type for context keys to avoid collisions
type contextKey string

const userContextKey contextKey = "user"

// getUserFromContext retrieves the authenticated user from the request context
func getUserFromContext(ctx context.Context) *auth.User {
	user, ok := ctx.Value(userContextKey).(*auth.User)
	if !ok {
		return nil
	}
	return user
}

// requireAdmin checks if the current user is an admin and returns an error response if not
// Returns true if the user IS an admin (request should proceed), false if not (error was sent)
func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	user := getUserFromContext(r.Context())
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return false
	}
	if !user.IsAdmin() {
		s.errorResponse(w, http.StatusForbidden, "Admin access required")
		return false
	}
	return true
}

// TxBeginner is the minimal subset of *pgxpool.Pool needed for handlers that
// run a transaction. *pgxpool.Pool already satisfies this. Tests can pass a
// mock to exercise transactional code paths without a real database.
type TxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// QueriesFactory builds a Querier bound to a transaction. The default is
// db.New(tx); tests can supply a factory that returns the same mock querier
// the handler test already uses, so transactional calls route through the
// mock alongside non-transactional ones.
type QueriesFactory func(tx pgx.Tx) db.Querier

// Server represents the API server
type Server struct {
	pool             *pgxpool.Pool
	txBeginner       TxBeginner     // defaults to pool; overridable for tests
	queriesFor       QueriesFactory // defaults to db.New; overridable for tests
	queries          db.Querier
	dashboardQueries dashboardQueries
	logger           *slog.Logger
	mux              *http.ServeMux
	auditLogger      *audit.Logger
	sfClient         salesforce.SalesforceClient

	mappings *salesforce.MappingService
	cache    *salesforce.MappingCache
	indexer  *salesforce.IndexerService

	// Auth configuration (moved from globals for testability)
	authConfig   *AuthConfig
	jwtManager   *auth.JWTManager
	authDisabled bool

	// Google OAuth clients (moved from globals for testability)
	googleOAuthClient            *google.OAuthClient
	googleIntegrationOAuthClient *google.OAuthClient

	// Embedding client for semantic search (optional, for testability)
	embeddingClient interface {
		Embed(ctx context.Context, text string) (*ai.EmbeddingResult, error)
	}

	// Inline interaction creation
	activityLogInteractionCreator *ActivityLogInteractionCreator

	// Trigger system
	triggerScheduler *triggers.Scheduler
	triggerEngine    *triggers.TriggerEngine

	// CORS configuration
	corsAllowedOrigins map[string]bool // nil or empty = allow all (not recommended for production)

	// Rate limiting
	rateLimiter *IPRateLimiter

	// View-to-company-IDs resolver (overridable for testing)
	viewCompanyResolver func(ctx context.Context, config json.RawMessage) ([]pgtype.UUID, bool, error)

	// Swagger UI overrides. Empty host falls back to the @host baked into
	// the generated docs (localhost:8080); empty schemes leaves Swagger UI
	// to infer from the request.
	swaggerHost    string
	swaggerSchemes []string

	// Slack configuration
	slackConfig *SlackConfig

	// Zendesk webhook configuration + shared processor. The processor caches
	// enrichment lookups (users, organizations) across requests, so we keep
	// a single instance on the Server rather than recreating per request.
	zendeskConfig    *ZendeskConfig
	zendeskProcessor *zendesk.WebhookProcessor

	// Kagent client for A2A agent invocation (nil = use built-in insights)
	kagentClient *KagentClient

	// Kagent client for A2A chat agent invocation (nil = use built-in chat)
	chatKagentClient *KagentClient

	// Reproduction MCP client (optional, for investigation tools via remote MCP server)
	reproductionMCP *ReproductionMCPClient

	// Zendesk attachment GCS bucket name (empty = attachment serving disabled)
	zendeskAttachmentBucket string

	// Account360 proxy to hivemind_web (empty baseURL = proxy disabled)
	hivemindWebBaseURL string
	hivemindAPIKey     string
}

// ServerOption configures a Server
type ServerOption func(*Server)

// WithAuthConfig sets the authentication configuration
func WithAuthConfig(cfg AuthConfig) ServerOption {
	return func(s *Server) {
		s.authConfig = &cfg
		s.jwtManager = auth.NewJWTManager(cfg.JWTSecret, auth.AccessTokenDuration)
	}
}

// WithAuthDisabled disables authentication middleware and injects a local admin user.
func WithAuthDisabled(disabled bool) ServerOption {
	return func(s *Server) {
		s.authDisabled = disabled
	}
}

// WithSalesforceClient sets the Salesforce client
func WithSalesforceClient(sfClient salesforce.SalesforceClient) ServerOption {
	return func(s *Server) {
		s.sfClient = sfClient
	}
}

// WithGoogleOAuth sets the Google OAuth client for user authentication
func WithGoogleOAuth(clientID, clientSecret, redirectURI string) ServerOption {
	return func(s *Server) {
		s.googleOAuthClient = google.NewOAuthClient(clientID, clientSecret, redirectURI)
	}
}

// WithGoogleIntegrationOAuth sets the Google OAuth client for workspace integrations
func WithGoogleIntegrationOAuth(clientID, clientSecret, redirectURI string) ServerOption {
	return func(s *Server) {
		s.googleIntegrationOAuthClient = google.NewOAuthClient(clientID, clientSecret, redirectURI)
	}
}

// WithQueries sets a custom queries implementation (for testing)
func WithQueries(q db.Querier) ServerOption {
	return func(s *Server) {
		s.queries = q
		s.dashboardQueries = q
	}
}

// WithDashboardQueries sets a custom dashboard queries implementation (for testing)
func WithDashboardQueries(q dashboardQueries) ServerOption {
	return func(s *Server) {
		s.dashboardQueries = q
	}
}

// WithJWTManager sets a custom JWT manager (for testing)
func WithJWTManager(jm *auth.JWTManager) ServerOption {
	return func(s *Server) {
		s.jwtManager = jm
	}
}

// WithEmbeddingClient sets a custom embedding client (for testing)
func WithEmbeddingClient(client interface {
	Embed(ctx context.Context, text string) (*ai.EmbeddingResult, error)
}) ServerOption {
	return func(s *Server) {
		s.embeddingClient = client
	}
}

// WithCORSAllowedOrigins sets the allowed CORS origins
// If empty or nil, all origins are allowed (not recommended for production)
func WithCORSAllowedOrigins(origins []string) ServerOption {
	return func(s *Server) {
		if len(origins) > 0 {
			s.corsAllowedOrigins = make(map[string]bool)
			for _, origin := range origins {
				s.corsAllowedOrigins[origin] = true
			}
		}
	}
}

// WithViewCompanyResolver overrides the view-to-company-IDs resolver (for testing)
func WithViewCompanyResolver(fn func(ctx context.Context, config json.RawMessage) ([]pgtype.UUID, bool, error)) ServerOption {
	return func(s *Server) {
		s.viewCompanyResolver = fn
	}
}

// WithRateLimiter sets the rate limiter configuration
// Pass requestsPerSecond <= 0 to disable rate limiting
func WithRateLimiter(requestsPerSecond float64, burstSize int) ServerOption {
	return func(s *Server) {
		if requestsPerSecond > 0 {
			s.rateLimiter = NewIPRateLimiter(RateLimiterConfig{
				RequestsPerSecond: requestsPerSecond,
				BurstSize:         burstSize,
				CleanupInterval:   5 * time.Minute,
			})
		}
	}
}

// WithKagentInsights configures the server to proxy insights requests to a kagent agent
func WithKagentInsights(controllerURL, agentName string) ServerOption {
	return func(s *Server) {
		s.kagentClient = NewKagentClient(controllerURL, agentName, s.logger)
	}
}

// WithKagentChat configures the server to proxy chat requests to a kagent agent
func WithKagentChat(controllerURL, agentName string) ServerOption {
	return func(s *Server) {
		s.chatKagentClient = NewKagentClient(controllerURL, agentName, s.logger)
	}
}

// WithReproductionMCP sets the reproduction MCP client for investigation tools
func WithReproductionMCP(client *ReproductionMCPClient) ServerOption {
	return func(s *Server) {
		s.reproductionMCP = client
	}
}

// WithZendeskAttachmentBucket sets the GCS bucket name for serving Zendesk attachments
func WithZendeskAttachmentBucket(bucket string) ServerOption {
	return func(s *Server) {
		s.zendeskAttachmentBucket = bucket
	}
}

// WithHivemindProxy configures the Account360 proxy to hivemind_web (baseURL + API key).
// If baseURL or apiKey is empty, the proxy routes will return 503.
func WithHivemindProxy(baseURL, apiKey string) ServerOption {
	return func(s *Server) {
		s.hivemindWebBaseURL = strings.TrimSuffix(baseURL, "/")
		s.hivemindAPIKey = apiKey
	}
}

// WithSwaggerInfo overrides the host and schemes advertised in the served
// OpenAPI spec. Use this to make the Swagger UI's "Try it out" buttons
// target the right environment (e.g. customer360.cs.solo.io + https in prod).
// Empty values keep the generator defaults.
func WithSwaggerInfo(host string, schemes []string) ServerOption {
	return func(s *Server) {
		s.swaggerHost = host
		s.swaggerSchemes = schemes
	}
}

// WithSlackConfig sets the Slack configuration for Events API handling
func WithSlackConfig(botToken, signingSecret string) ServerOption {
	return func(s *Server) {
		if signingSecret != "" {
			s.slackConfig = &SlackConfig{
				BotToken:      botToken,
				SigningSecret: signingSecret,
			}
		}
	}
}

// WithZendeskConfig sets the Zendesk webhook configuration. If the webhook
// secret is empty, the handler will return 503 — the operator must set
// ZENDESK_WEBHOOK_SECRET_C360 for the endpoint to accept deliveries.
func WithZendeskConfig(cfg ZendeskConfig) ServerOption {
	return func(s *Server) {
		s.zendeskConfig = &cfg
	}
}

// WithZendeskProcessor injects the shared WebhookProcessor used to apply
// parsed events to the database. Required alongside WithZendeskConfig for the
// async dispatch to land; the processor's enrichment cache is shared across
// all incoming webhook requests.
func WithZendeskProcessor(p *zendesk.WebhookProcessor) ServerOption {
	return func(s *Server) {
		s.zendeskProcessor = p
	}
}

// WithTxBeginner overrides the source of database transactions. Used in tests
// to inject a mock pool that returns a mock pgx.Tx.
func WithTxBeginner(tb TxBeginner) ServerOption {
	return func(s *Server) {
		s.txBeginner = tb
	}
}

// WithQueriesFactory overrides how a tx-bound Querier is constructed. Tests
// pair this with WithTxBeginner so transactional calls route through the same
// mock as non-transactional ones.
func WithQueriesFactory(f QueriesFactory) ServerOption {
	return func(s *Server) {
		s.queriesFor = f
	}
}

// NewServer creates a new API server
func NewServer(pool *pgxpool.Pool, logger *slog.Logger, opts ...ServerOption) *Server {
	queries := db.New(pool)
	s := &Server{
		pool:             pool,
		txBeginner:       pool, // nil-safe: tests that need tx must override via WithTxBeginner
		queriesFor:       func(tx pgx.Tx) db.Querier { return db.New(tx) },
		queries:          queries,
		dashboardQueries: queries,
		logger:           logger,
		mux:              http.NewServeMux(),
		auditLogger:      audit.NewLogger(queries, logger),
	}

	// Apply options
	for _, opt := range opts {
		opt(s)
	}

	// Re-initialize audit logger and other services with potentially injected queries
	s.auditLogger = audit.NewLogger(s.queries, s.logger)
	s.mappings = salesforce.NewMappingService(s.queries)
	s.cache = salesforce.NewMappingCache(s.queries)
	s.indexer = salesforce.NewIndexerService(pool, s.queries, s.logger)
	s.activityLogInteractionCreator = NewActivityLogInteractionCreator(s.logger)

	// Initialize trigger system
	s.initTriggerSystem(pool)

	s.registerRoutes()
	return s
}

// initTriggerSystem initializes the trigger scheduler and related components
func (s *Server) initTriggerSystem(pool *pgxpool.Pool) {
	// Create evaluator registry and register all condition evaluators
	evalRegistry := triggers.NewEvaluatorRegistry(s.logger)
	conditions.RegisterAll(evalRegistry, s.logger)

	// Create executor registry and register action executors
	execRegistry := triggers.NewExecutorRegistry(s.logger)
	execRegistry.Register(actions.NewSlackExecutor(s.queries, s.logger))
	execRegistry.Register(actions.NewFieldMutationExecutor(pool, s.queries, s.logger))

	agentRegistry := actions.NewAgentRegistry(s.logger)
	actions.RegisterDefaultAgents(agentRegistry)
	execRegistry.Register(actions.NewAgentExecutor(s.queries, agentRegistry, s.logger))

	// Create trigger executor and engine
	executor := triggers.NewTriggerExecutor(execRegistry, s.queries, pool, s.logger)
	s.triggerEngine = triggers.NewTriggerEngine(pool, s.queries, executor, s.logger)

	// Create and configure scheduler
	s.triggerScheduler = triggers.NewScheduler(
		s.triggerEngine,
		s.queries,
		s.logger,
		triggers.WithInterval(5*time.Minute), // Evaluate every 5 minutes
	)
}

// StartBackgroundJobs starts background workers managed by the API server
func (s *Server) StartBackgroundJobs(ctx context.Context) {
	// Start indexer worker (check every 1 minute)
	go s.indexer.Start(ctx, 1*time.Minute)

	// Start service account token refresher.
	go s.startServiceAccountTokenRefresher(ctx)

	// Resume bulk-email campaigns orphaned by a restart/crash.
	go s.StartBulkEmailReconciler(ctx)

	// Start trigger scheduler only if enabled via environment variable
	// In multi-replica deployments, only one replica should run the scheduler
	// to prevent duplicate trigger evaluations and action executions
	schedulerEnabled := os.Getenv("ENABLE_TRIGGER_SCHEDULER") == "true"
	if s.triggerScheduler != nil && schedulerEnabled {
		go func() {
			if err := s.triggerScheduler.Start(ctx); err != nil {
				s.logger.Error("trigger scheduler stopped", "error", err)
			}
		}()
		s.logger.Info("trigger scheduler started")
	} else if s.triggerScheduler != nil {
		s.logger.Info("trigger scheduler disabled (ENABLE_TRIGGER_SCHEDULER != true)")
	}
}

// ServeHTTP implements the http.Handler interface
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Rate limiting middleware (applied first)
	if s.rateLimiter != nil {
		ip := getClientIP(r)
		if !s.rateLimiter.Allow(ip) {
			w.Header().Set("Retry-After", "1")
			s.errorResponse(w, http.StatusTooManyRequests, "Rate limit exceeded")
			return
		}
	}

	// CORS middleware - allow credentials for cookie-based auth
	origin := r.Header.Get("Origin")
	if origin != "" {
		// Check if origin is in allowlist (if configured)
		if len(s.corsAllowedOrigins) > 0 {
			if s.corsAllowedOrigins[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
			// If origin not in allowlist, don't set CORS headers (browser will block)
		} else {
			// No allowlist configured - allow all origins (not recommended for production)
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
	}
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	// Auth middleware - skip for public routes
	if !isPublicRoute(r.URL.Path) {
		var user *auth.User
		if s.authDisabled {
			user = &auth.User{
				Email:    "dev@local",
				Name:     "Local Developer",
				Role:     "admin",
				TenantID: "local-dev",
			}
		} else {
			user = s.authenticateRequest(r)
			if user == nil {
				s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
				return
			}

			// Block pending users from most endpoints
			if user.IsPending() && !isPendingAllowedRoute(r.URL.Path) {
				s.jsonResponse(w, http.StatusForbidden, map[string]interface{}{
					"error":   "Account pending approval",
					"pending": true,
					"message": "Your account is pending admin approval. Please contact an administrator.",
				})
				return
			}
		}

		// Add user to context
		ctx := context.WithValue(r.Context(), userContextKey, user)
		r = r.WithContext(ctx)
	}

	s.mux.ServeHTTP(w, r)
}

// isPublicRoute returns true if the route doesn't require authentication
func isPublicRoute(path string) bool {
	// Swagger documentation is always public
	if path == "/swagger" || strings.HasPrefix(path, "/swagger/") {
		return true
	}

	publicPaths := []string{
		"/api/health",
		"/api/health/zendesk-webhook",
		"/api/auth/login",
		"/api/auth/callback",
		"/api/auth/refresh",
		"/api/slack/events",
		"/api/zendesk/webhooks",
	}
	for _, p := range publicPaths {
		if path == p {
			return true
		}
	}
	return false
}

// isPendingAllowedRoute returns true if pending users can access this route
func isPendingAllowedRoute(path string) bool {
	allowedPaths := []string{
		"/api/auth/me",
		"/api/auth/logout",
	}
	for _, p := range allowedPaths {
		if path == p {
			return true
		}
	}
	return false
}

// authenticateRequest extracts and validates auth from Bearer token or cookie.
// Priority: 1) API key in Authorization header, 2) JWT in cookie.
func (s *Server) authenticateRequest(r *http.Request) *auth.User {
	ctx := r.Context()

	// Priority 1: Check for API key in Authorization header
	if authHeader := r.Header.Get("Authorization"); authHeader != "" {
		const prefix = "Bearer "
		if strings.HasPrefix(authHeader, prefix) {
			apiKey := strings.TrimSpace(authHeader[len(prefix):])
			if apiKey != "" {
				// Hash the key to look it up
				keyHash := auth.HashAPIKey(apiKey)

				// Look up the key
				keyRow, err := s.queries.GetAPIKeyByHash(ctx, keyHash)
				if err == nil {
					// Update last used timestamp asynchronously
					go func() {
						if err := s.queries.UpdateAPIKeyLastUsed(context.Background(), db.UpdateAPIKeyLastUsedParams{
							ID:        keyRow.ID,
							UserAgent: pgtype.Text{String: r.UserAgent(), Valid: true},
							IpAddress: pgtype.Text{String: getClientIP(r), Valid: true},
						}); err != nil {
							s.logger.Warn("failed to update API key last used", "error", err, "keyID", formatUUID(keyRow.ID.Bytes))
						}
					}()

					// Return user from API key - uses key's role, not creator's role
					name := ""
					if keyRow.CreatorName.Valid {
						name = keyRow.CreatorName.String
					}
					picture := ""
					if keyRow.PictureUrl.Valid {
						picture = keyRow.PictureUrl.String
					}
					return &auth.User{
						Email:   keyRow.CreatorEmail,
						Name:    name,
						Picture: picture,
						Role:    keyRow.Role, // Key's role, not creator's role
					}
				}
				// If API key is invalid, don't fall back to cookie
				s.logger.Debug("invalid API key", "error", err)
				return nil
			}
		}
	}

	// Priority 2: Fall back to cookie-based JWT auth
	if s.jwtManager == nil {
		return nil
	}

	cookie, err := r.Cookie(authCookieName)
	if err != nil {
		return nil
	}

	user, err := s.jwtManager.ValidateToken(cookie.Value)
	if err != nil {
		s.logger.Debug("invalid auth token", "error", err)
		return nil
	}

	return user
}

func (s *Server) registerRoutes() {
	// Swagger documentation
	s.registerSwaggerRoutes()

	// Health check
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/health/zendesk-webhook", s.handleZendeskWebhookHealth)

	// Authentication
	s.mux.HandleFunc("GET /api/auth/login", s.handleAuthLogin)
	s.mux.HandleFunc("POST /api/auth/callback", s.handleAuthCallback)
	s.mux.HandleFunc("GET /api/auth/me", s.handleAuthMe)
	s.mux.HandleFunc("POST /api/auth/logout", s.handleAuthLogout)
	s.mux.HandleFunc("POST /api/auth/refresh", s.handleAuthRefresh)

	// Field mappings
	s.mux.HandleFunc("GET /api/admin/field-mappings", s.handleListFields)
	s.mux.HandleFunc("POST /api/admin/field-mappings", s.handleCreateField)
	s.mux.HandleFunc("GET /api/admin/field-mappings/{id}", s.handleGetFieldByID)
	s.mux.HandleFunc("PUT /api/admin/field-mappings/{id}", s.handleUpdateFieldByID)
	s.mux.HandleFunc("DELETE /api/admin/field-mappings/{id}", s.handleDeleteFieldByID)
	s.mux.HandleFunc("GET /api/admin/sf-available-fields", s.handleListAvailableFields)

	// Legacy field mappings (for compatibility if needed, or we can just replace)
	s.mux.HandleFunc("GET /api/objects", s.handleListObjects)
	s.mux.HandleFunc("GET /api/objects/{object}/fields", s.handleListFields)
	s.mux.HandleFunc("GET /api/objects/{object}/fields/{field}", s.handleGetField)
	s.mux.HandleFunc("PUT /api/objects/{object}/fields/{field}", s.handleUpdateField)
	s.mux.HandleFunc("DELETE /api/objects/{object}/fields/{field}", s.handleDeleteField)
	s.mux.HandleFunc("GET /api/objects/{object}/discover", s.handleDiscoverFields)

	// Sync status
	s.mux.HandleFunc("GET /api/sync/status", s.handleSyncStatus)
	s.mux.HandleFunc("GET /api/sync/cursors", s.handleListCursors)
	s.mux.HandleFunc("POST /api/sync/cursors/{object}/reset", s.handleResetCursor)
	s.mux.HandleFunc("GET /api/sync/google", s.handleGoogleSyncStatus)

	// Record counts
	s.mux.HandleFunc("GET /api/stats", s.handleStats)

	// Global search
	s.mux.HandleFunc("GET /api/search", s.handleGlobalSearch)

	// Account360 proxy (forward to hivemind_web with x-api-key and session user email)
	s.mux.HandleFunc("GET /api/account360/accounts", s.handleAccount360Proxy)
	s.mux.HandleFunc("GET /api/account360/accounts/{id}/signals", s.handleAccount360ProxySignals)
	s.mux.HandleFunc("GET /api/account360/accounts/{id}", s.handleAccount360ProxyAccountByID)
	s.mux.HandleFunc("POST /api/account360/assistant/ask", s.handleAccount360AssistantAsk)
	s.mux.HandleFunc("POST /api/account360/engagement-summary", s.handleAccount360EngagementSummary)
	s.mux.HandleFunc("POST /api/account360/suggest-themes", s.handleAccount360SuggestThemes)
	s.mux.HandleFunc("POST /api/account360/assistant/top-content", s.handleAccount360TopContent)
	s.mux.HandleFunc("POST /api/account360/assistant/top-gong-calls", s.handleAccount360TopGongCalls)
	s.mux.HandleFunc("POST /api/account360/target-set-paths", s.handleAccount360TargetSetPaths)
	s.mux.HandleFunc("GET /api/account360/territory-kpis", s.handleAccount360Proxy)
	s.mux.HandleFunc("GET /api/account360/territory-pipeline-forecast", s.handleAccount360Proxy)
	s.mux.HandleFunc("GET /api/account360/territory-accounts-pipeline", s.handleAccount360Proxy)
	s.mux.HandleFunc("GET /api/account360/territory-opportunity-shelf-life", s.handleAccount360Proxy)
	s.mux.HandleFunc("GET /api/account360/territory-mqls-signals", s.handleAccount360Proxy)
	s.mux.HandleFunc("GET /api/account360/territory-mqls-trends", s.handleAccount360Proxy)
	s.mux.HandleFunc("GET /api/account360/territory-upcoming-meetings", s.handleTerritoryUpcomingMeetings)
	s.mux.HandleFunc("GET /api/account360/territory-activity-gaps", s.handleTerritoryActivityGaps)
	s.mux.HandleFunc("POST /api/account360/territory-customer360-activity", s.handleTerritoryCustomer360Activity)
	s.mux.HandleFunc("GET /api/account360/owner", s.handleAccount360Proxy)

	// Companies
	s.mux.HandleFunc("GET /api/companies", s.handleListCompanies)
	s.mux.HandleFunc("GET /api/companies/by-source-id", s.handleGetCompanyBySourceID)
	s.mux.HandleFunc("POST /api/companies/by-source-ids", s.handleGetCompaniesBySourceIDs)
	s.mux.HandleFunc("GET /api/companies/{id}", s.handleGetCompany)
	s.mux.HandleFunc("PATCH /api/companies/{id}", s.handleUpdateCompany)
	s.mux.HandleFunc("GET /api/companies/{id}/activities", s.handleListCompanyActivities)
	s.mux.HandleFunc("GET /api/companies/{id}/activities/{activityId}", s.handleGetActivity)
	s.mux.HandleFunc("GET /api/companies/{id}/tickets", s.handleGetCompanyTickets)
	s.mux.HandleFunc("GET /api/companies/{id}/tasks", s.handleGetCompanyTasks)
	s.mux.HandleFunc("GET /api/companies/{id}/github-issues", s.handleGetCompanyGithubIssues)
	s.mux.HandleFunc("GET /api/contacts/lead-source-options", s.handleGetLeadSourceOptions)
	s.mux.HandleFunc("GET /api/companies/{id}/contacts", s.handleGetCompanyContacts)
	s.mux.HandleFunc("POST /api/companies/{id}/contacts", s.handleCreateContact)
	s.mux.HandleFunc("GET /api/companies/{id}/renewals", s.handleGetCompanyRenewals)
	s.mux.HandleFunc("GET /api/companies/{id}/sentiment-trends", s.handleGetSentimentTrends)
	s.mux.HandleFunc("GET /api/companies/{id}/architecture-doc", s.handleGetArchitectureDoc)
	s.mux.HandleFunc("PUT /api/companies/{id}/architecture-doc", s.handleUpdateArchitectureDoc)
	s.mux.HandleFunc("GET /api/companies/{id}/architecture-doc/versions", s.handleListArchitectureDocVersions)
	s.mux.HandleFunc("GET /api/companies/{id}/architecture-doc/versions/{v}", s.handleGetArchitectureDocVersion)
	s.mux.HandleFunc("POST /api/companies/{id}/architecture-doc/versions/{v}/revert", s.handleRevertArchitectureDocVersion)
	s.mux.HandleFunc("GET /api/tasks", s.handleListTasks)
	s.mux.HandleFunc("GET /api/tasks/filter-options", s.handleGetTasksFilterOptions)
	s.mux.HandleFunc("GET /api/tasks/{id}", s.handleGetTask)
	s.mux.HandleFunc("POST /api/tasks", s.handleCreateTask)
	s.mux.HandleFunc("PATCH /api/tasks/{id}", s.handleUpdateTask)
	s.mux.HandleFunc("DELETE /api/tasks/{id}", s.handleDeleteTask)
	s.mux.HandleFunc("POST /api/tasks/{id}/comments", s.handleCreateTaskComment)
	s.mux.HandleFunc("GET /api/tickets/{id}/comments", s.handleGetTicketComments)
	s.mux.HandleFunc("GET /api/tickets/{id}/sentiment", s.handleGetTicketSentiment)
	s.mux.HandleFunc("GET /api/zendesk/attachments/{id}", s.handleGetZendeskAttachment)
	s.mux.HandleFunc("GET /api/github-issues/{id}", s.handleGetGithubIssue)
	s.mux.HandleFunc("GET /api/github-issues/{id}/comments", s.handleGetGithubIssueComments)

	// Opportunities
	s.mux.HandleFunc("GET /api/opportunities/{id}", s.handleGetOpportunity)
	s.mux.HandleFunc("PATCH /api/opportunities/{id}", s.handleUpdateOpportunity)
	s.mux.HandleFunc("PATCH /api/opportunities/line-items/{id}", s.handleUpdateOpportunityLineItem)
	s.mux.HandleFunc("GET /api/opportunities/{id}/line-items", s.handleGetOpportunityLineItems)

	// Assets
	s.mux.HandleFunc("GET /api/assets/{id}", s.handleGetAsset)
	s.mux.HandleFunc("PATCH /api/assets/{id}", s.handleUpdateAsset)

	// Entity queries (generic data table)
	s.mux.HandleFunc("GET /api/entities/{type}", s.handleSimpleEntityList)
	s.mux.HandleFunc("GET /api/entities/{type}/{id}", s.handleGetEntity)
	s.mux.HandleFunc("POST /api/entities/{type}/query", s.handleQueryEntities)
	s.mux.HandleFunc("GET /api/entities/{type}/metadata", s.handleEntityMetadata)
	s.mux.HandleFunc("GET /api/entities/{type}/default-view", s.handleGetDefaultView)

	// Views
	s.mux.HandleFunc("GET /api/views", s.handleListViews)
	s.mux.HandleFunc("GET /api/views/{id}", s.handleGetView)
	s.mux.HandleFunc("POST /api/views", s.handleCreateView)
	s.mux.HandleFunc("PUT /api/views/{id}", s.handleUpdateView)
	s.mux.HandleFunc("DELETE /api/views/{id}", s.handleDeleteView)
	s.mux.HandleFunc("POST /api/views/{id}/duplicate", s.handleDuplicateView)
	s.mux.HandleFunc("POST /api/views/{id}/set-default", s.handleSetDefaultView)

	// View Categories
	s.mux.HandleFunc("GET /api/view-categories", s.handleListViewCategories)
	s.mux.HandleFunc("GET /api/view-categories/{id}", s.handleGetViewCategory)
	s.mux.HandleFunc("POST /api/view-categories", s.handleCreateViewCategory)
	s.mux.HandleFunc("PUT /api/view-categories/{id}", s.handleUpdateViewCategory)
	s.mux.HandleFunc("DELETE /api/view-categories/{id}", s.handleDeleteViewCategory)
	s.mux.HandleFunc("POST /api/view-categories/reorder", s.handleReorderViewCategories)

	// Google Workspace Integrations
	s.mux.HandleFunc("GET /api/integrations/google/auth-url", s.handleGetGoogleAuthURL)
	s.mux.HandleFunc("POST /api/integrations/google/connect", s.handleConnectGoogle)
	s.mux.HandleFunc("GET /api/integrations/google", s.handleListGoogleIntegrations)
	s.mux.HandleFunc("GET /api/integrations/google/{id}", s.handleGetGoogleIntegration)
	s.mux.HandleFunc("DELETE /api/integrations/google/{id}", s.handleDisconnectGoogle)
	s.mux.HandleFunc("GET /api/integrations/google/attachments/{id}", s.handleGetGmailAttachment)
	s.mux.HandleFunc("GET /api/integrations/google/threads/{id}", s.handleGetGmailThread)

	// Contacts
	s.mux.HandleFunc("GET /api/contacts/{id}", s.handleGetContact)
	s.mux.HandleFunc("PATCH /api/contacts/{id}", s.handleUpdateEndUser)
	s.mux.HandleFunc("PATCH /api/contacts/{id}/support-contacts", s.handleUpdateContactSupportContacts)
	s.mux.HandleFunc("POST /api/contacts/{id}/archive", s.handleArchiveContact)
	s.mux.HandleFunc("GET /api/contacts/{id}/activities", s.handleGetContactActivities)

	// Audit Logs
	s.mux.HandleFunc("GET /api/audit-logs", s.handleListAuditLogs)

	// Activity Types
	s.mux.HandleFunc("GET /api/activity-types", s.handleListActivityTypes)
	s.mux.HandleFunc("GET /api/activity-types/{id}", s.handleGetActivityType)
	s.mux.HandleFunc("POST /api/activity-types", s.handleCreateActivityType)
	s.mux.HandleFunc("PUT /api/activity-types/{id}", s.handleUpdateActivityType)
	s.mux.HandleFunc("DELETE /api/activity-types/{id}", s.handleDeleteActivityType)

	// Gong Calls
	s.mux.HandleFunc("GET /api/gong-calls/by-gong-id/{gongId}", s.handleGetGongCallByGongID)

	// Activity Logs
	s.mux.HandleFunc("GET /api/companies/{id}/activity-logs", s.handleListActivityLogs)
	s.mux.HandleFunc("GET /api/companies/{id}/activity-logs/{logId}", s.handleGetActivityLog)
	s.mux.HandleFunc("POST /api/companies/{id}/activity-logs", s.handleCreateActivityLog)
	s.mux.HandleFunc("PUT /api/companies/{id}/activity-logs/{logId}", s.handleUpdateActivityLog)
	s.mux.HandleFunc("DELETE /api/companies/{id}/activity-logs/{logId}", s.handleDeleteActivityLog)

	// Documentation
	s.mux.HandleFunc("GET /api/docs", s.handleListDocs)
	s.mux.HandleFunc("GET /api/docs/nav", s.handleGetDocsNav)
	s.mux.HandleFunc("GET /api/docs/search", s.handleSearchDocs)
	s.mux.HandleFunc("GET /api/docs/{slug}", s.handleGetDoc)

	// Users (for attendee selection)
	s.mux.HandleFunc("GET /api/users", s.handleListUsers)
	s.mux.HandleFunc("GET /api/users/active", s.handleListActiveUsers)

	// Admin: User Management
	s.mux.HandleFunc("GET /api/admin/users", s.handleAdminListUsers)
	s.mux.HandleFunc("PATCH /api/admin/users/{id}/role", s.handleAdminUpdateUserRole)
	s.mux.HandleFunc("DELETE /api/admin/users/{id}", s.handleAdminDeleteUser)
	s.mux.HandleFunc("POST /api/admin/users/{id}/force-logout", s.handleAdminForceLogout)

	// Admin: API Key Management
	s.mux.HandleFunc("GET /api/admin/api-keys", s.handleAdminListAPIKeys)
	s.mux.HandleFunc("POST /api/admin/api-keys", s.handleAdminCreateAPIKey)
	s.mux.HandleFunc("GET /api/admin/api-keys/{id}", s.handleAdminGetAPIKey)
	s.mux.HandleFunc("DELETE /api/admin/api-keys/{id}", s.handleAdminRevokeAPIKey)

	// User self-service API Key Management
	s.mux.HandleFunc("GET /api/api-keys", s.handleListMyAPIKeys)
	s.mux.HandleFunc("POST /api/api-keys", s.handleCreateMyAPIKey)
	s.mux.HandleFunc("GET /api/api-keys/{id}", s.handleGetMyAPIKey)
	s.mux.HandleFunc("DELETE /api/api-keys/{id}", s.handleRevokeMyAPIKey)

	// CSM Dashboard
	s.mux.HandleFunc("GET /api/dashboard/csm", s.handleCSMDashboard)
	s.mux.HandleFunc("GET /api/filter-options/csm-owners", s.handleListCSMOwners)
	s.mux.HandleFunc("GET /api/filter-options/cse-owners", s.handleListCSEOwners)
	s.mux.HandleFunc("GET /api/filter-options/csa-owners", s.handleListCSAOwners)
	s.mux.HandleFunc("GET /api/filter-options/account-owners", s.handleListAccountOwners)
	s.mux.HandleFunc("GET /api/filter-options/products", s.handleListProductOptions)

	// AI Search and Chat
	s.mux.HandleFunc("POST /api/ai/search", s.handleAISearch)
	s.mux.HandleFunc("POST /api/ai/chat", s.handleAIChat)
	s.mux.HandleFunc("POST /api/ai/chat/stream", s.handleAIChatStream)
	s.mux.HandleFunc("GET /api/ai/source/{sourceType}/{sourceRecordId}", s.handleGetAISource)

	// AI Portfolio Insights
	s.mux.HandleFunc("POST /api/ai/insights/stream", s.handleInsightsStream)

	// Interactions
	s.mux.HandleFunc("PATCH /api/interactions/{id}/pinned", s.handleSetInteractionPinned)
	s.mux.HandleFunc("GET /api/interactions/{id}/pinned", s.handleGetInteractionPinned)

	// Sentiment Reporting
	s.mux.HandleFunc("GET /api/sentiment/portfolio", s.handleGetPortfolioSentiment)
	s.mux.HandleFunc("GET /api/sentiment/portfolio/negative-interactions", s.handleGetPortfolioNegativeInteractions)
	s.mux.HandleFunc("GET /api/sentiment/portfolio/churn-risk-interactions", s.handleGetPortfolioChurnRiskInteractions)
	s.mux.HandleFunc("PATCH /api/interactions/{id}/churn-false-positive", s.handleSetChurnFalsePositive)
	s.mux.HandleFunc("PATCH /api/interactions/{id}/sentiment-false-positive", s.handleSetSentimentFalsePositive)
	s.mux.HandleFunc("GET /api/sentiment/accounts", s.handleGetAccountsSentiment)
	s.mux.HandleFunc("GET /api/sentiment/accounts/{id}/negative-interactions", s.handleGetAccountNegativeInteractions)
	s.mux.HandleFunc("GET /api/sentiment/source-weights", s.handleGetSentimentSourceWeights)

	// Digest (homepage)
	s.mux.HandleFunc("GET /api/digest", s.handleGetDigest)
	s.mux.HandleFunc("POST /api/digest/ack", s.handleAckSignal)
	s.mux.HandleFunc("DELETE /api/digest/ack", s.handleUnackSignal)
	s.mux.HandleFunc("POST /api/digest/dismiss", s.handleDismissSignal)

	// Renewals Tracking
	s.mux.HandleFunc("GET /api/renewals", s.handleListRenewals)
	s.mux.HandleFunc("GET /api/renewals/filter-options", s.handleGetRenewalFilterOptions)

	// Slack Webhooks
	s.mux.HandleFunc("GET /api/slack-webhooks", s.handleListSlackWebhooks)
	s.mux.HandleFunc("GET /api/slack-webhooks/{id}", s.handleGetSlackWebhook)
	s.mux.HandleFunc("GET /api/slack-webhooks/{id}/usage", s.handleGetSlackWebhookUsage)
	s.mux.HandleFunc("POST /api/slack-webhooks", s.handleCreateSlackWebhook)
	s.mux.HandleFunc("PUT /api/slack-webhooks/{id}", s.handleUpdateSlackWebhook)
	s.mux.HandleFunc("DELETE /api/slack-webhooks/{id}", s.handleDeleteSlackWebhook)
	s.mux.HandleFunc("POST /api/slack-webhooks/{id}/test", s.handleTestSlackWebhook)

	// Triggers
	s.mux.HandleFunc("GET /api/triggers", s.handleListTriggers)
	s.mux.HandleFunc("GET /api/triggers/{id}", s.handleGetTrigger)
	s.mux.HandleFunc("POST /api/triggers", s.handleCreateTrigger)
	s.mux.HandleFunc("PUT /api/triggers/{id}", s.handleUpdateTrigger)
	s.mux.HandleFunc("DELETE /api/triggers/{id}", s.handleDeleteTrigger)
	s.mux.HandleFunc("POST /api/triggers/{id}/enable", s.handleEnableTrigger)
	s.mux.HandleFunc("POST /api/triggers/{id}/disable", s.handleDisableTrigger)
	s.mux.HandleFunc("POST /api/triggers/{id}/test", s.handleTestTrigger)
	s.mux.HandleFunc("GET /api/triggers/{id}/executions", s.handleListTriggerExecutions)
	s.mux.HandleFunc("GET /api/triggers/executions", s.handleListAllExecutions)
	s.mux.HandleFunc("POST /api/triggers/analyze-loop", s.handleAnalyzeLoop)

	// Bulk Email
	s.mux.HandleFunc("POST /api/bulk-email/campaigns", s.handleCreateBulkEmailCampaign)
	s.mux.HandleFunc("GET /api/bulk-email/campaigns", s.handleListBulkEmailCampaigns)
	s.mux.HandleFunc("GET /api/bulk-email/campaigns/{id}", s.handleGetBulkEmailCampaign)
	s.mux.HandleFunc("POST /api/bulk-email/campaigns/{id}/retry", s.handleRetryBulkEmailCampaign)
	s.mux.HandleFunc("GET /api/bulk-email/bounces", s.handleListBulkEmailBounces)
	s.mux.HandleFunc("POST /api/bulk-email/bounces/{id}/dismiss", s.handleDismissBulkEmailBounce)
	s.mux.HandleFunc("GET /api/bulk-email/quota", s.handleGetBulkEmailQuota)
	s.mux.HandleFunc("GET /api/bulk-email/settings", s.handleGetBulkEmailSettings)
	s.mux.HandleFunc("PUT /api/bulk-email/settings", s.handleUpdateBulkEmailSettings)
	s.mux.HandleFunc("GET /api/bulk-email/service-accounts", s.handleListUserServiceAccounts)

	// Admin: Email Service Account Management
	s.mux.HandleFunc("GET /api/admin/service-accounts/auth-url", s.handleGetServiceAccountAuthURL)
	s.mux.HandleFunc("POST /api/admin/service-accounts/connect", s.handleConnectServiceAccount)
	s.mux.HandleFunc("GET /api/admin/service-accounts", s.handleListServiceAccounts)
	s.mux.HandleFunc("GET /api/admin/service-accounts/{id}", s.handleGetServiceAccount)
	s.mux.HandleFunc("PATCH /api/admin/service-accounts/{id}", s.handleUpdateServiceAccount)
	s.mux.HandleFunc("DELETE /api/admin/service-accounts/{id}", s.handleDeleteServiceAccount)
	s.mux.HandleFunc("POST /api/admin/service-accounts/{id}/users", s.handleGrantServiceAccountAccess)
	s.mux.HandleFunc("DELETE /api/admin/service-accounts/{id}/users/{userId}", s.handleRevokeServiceAccountAccess)
	s.mux.HandleFunc("GET /api/admin/service-accounts/{id}/users", s.handleListServiceAccountUsers)

	// Environments
	s.mux.HandleFunc("GET /api/companies/{id}/environments", s.handleListEnvironments)
	s.mux.HandleFunc("POST /api/companies/{id}/environments", s.handleCreateEnvironment)
	s.mux.HandleFunc("PUT /api/environments/{id}", s.handleUpdateEnvironment)
	s.mux.HandleFunc("DELETE /api/environments/{id}", s.handleDeleteEnvironment)
	s.mux.HandleFunc("POST /api/environments/{id}/products", s.handleCreateProduct)
	s.mux.HandleFunc("PUT /api/environment-products/{id}", s.handleUpdateProduct)
	s.mux.HandleFunc("DELETE /api/environment-products/{id}", s.handleDeleteProduct)
	s.mux.HandleFunc("POST /api/environments/{id}/clusters", s.handleCreateCluster)
	s.mux.HandleFunc("PUT /api/environment-clusters/{id}", s.handleUpdateCluster)
	s.mux.HandleFunc("DELETE /api/environment-clusters/{id}", s.handleDeleteCluster)
	s.mux.HandleFunc("GET /api/environments/{id}/versions", s.handleListEnvironmentVersions)
	s.mux.HandleFunc("GET /api/environments/{id}/versions/{v}", s.handleGetEnvironmentVersion)
	s.mux.HandleFunc("POST /api/environments/{id}/versions/{v}/revert", s.handleRevertEnvironmentVersion)

	// Goals
	s.mux.HandleFunc("GET /api/companies/{id}/goals", s.handleListCompanyGoals)
	s.mux.HandleFunc("POST /api/companies/{id}/goals", s.handleCreateGoal)
	s.mux.HandleFunc("GET /api/companies/{id}/goal-activity-links", s.handleListGoalActivityLinks)
	s.mux.HandleFunc("PUT /api/companies/{id}/goal-activity-links", s.handleReplaceGoalActivityLinks)
	s.mux.HandleFunc("GET /api/goals/{id}", s.handleGetGoal)
	s.mux.HandleFunc("PATCH /api/goals/{id}", s.handleUpdateGoal)
	s.mux.HandleFunc("DELETE /api/goals/{id}", s.handleDeleteGoal)

	// Investigations
	s.mux.HandleFunc("GET /api/companies/{id}/investigations", s.handleListInvestigations)
	s.mux.HandleFunc("GET /api/investigations/{id}", s.handleGetInvestigation)

	// Slack Events API webhook
	s.mux.HandleFunc("POST /api/slack/events", s.handleSlackEvents)

	// Zendesk webhook receiver
	s.mux.HandleFunc("POST /api/zendesk/webhooks", s.handleZendeskWebhook)

	// Teams
	s.mux.HandleFunc("GET /api/companies/{id}/teams", s.handleListTeams)
	s.mux.HandleFunc("POST /api/companies/{id}/teams", s.handleCreateTeam)
	s.mux.HandleFunc("PUT /api/teams/{id}", s.handleUpdateTeam)
	s.mux.HandleFunc("DELETE /api/teams/{id}", s.handleDeleteTeam)
	s.mux.HandleFunc("POST /api/teams/{id}/members", s.handleAddTeamMember)
	s.mux.HandleFunc("PATCH /api/teams/{id}/members/{contactId}", s.handleUpdateTeamMember)
	s.mux.HandleFunc("DELETE /api/teams/{id}/members/{contactId}", s.handleRemoveTeamMember)
	s.mux.HandleFunc("POST /api/teams/{id}/environments", s.handleLinkTeamEnvironment)
	s.mux.HandleFunc("DELETE /api/teams/{id}/environments/{envId}", s.handleUnlinkTeamEnvironment)

	// Suggestions
	s.mux.HandleFunc("GET /api/companies/{id}/suggestions", s.handleListSuggestions)
	s.mux.HandleFunc("GET /api/companies/{id}/suggestions/count", s.handleCountSuggestions)
	s.mux.HandleFunc("PUT /api/suggestions/{id}/approve", s.handleApproveSuggestion)
	s.mux.HandleFunc("PUT /api/suggestions/{id}/dismiss", s.handleDismissSuggestion)
}

// handleAccount360ProxySignals forwards GET /api/account360/accounts/:id/signals to hivemind_web GET /api/accounts/:id/signals (Phase 3 account-level signals).
//
//	@Summary		Get Account360 account signals
//	@Description	Forwards to hivemind_web /api/accounts/{id}/signals to fetch Phase 3 account-level signals (engagement, intent, MQL, etc.).
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Account ID (Salesforce or hivemind account id)"
//	@Success		200	{object}	map[string]interface{}	"Account signals payload"
//	@Failure		400	{object}	docs.ErrorResponse		"account id required"
//	@Failure		401	{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		502	{object}	docs.ErrorResponse		"Upstream request failed"
//	@Failure		503	{object}	docs.ErrorResponse		"Account360 proxy not configured"
//	@Router			/account360/accounts/{id}/signals [get]
func (s *Server) handleAccount360ProxySignals(w http.ResponseWriter, r *http.Request) {
	if s.hivemindWebBaseURL == "" || s.hivemindAPIKey == "" {
		s.errorResponse(w, http.StatusServiceUnavailable, "Account360 proxy not configured")
		return
	}
	user := getUserFromContext(r.Context())
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	id := r.PathValue("id")
	if id == "" {
		s.errorResponse(w, http.StatusBadRequest, "account id required")
		return
	}
	upstreamURL := s.hivemindWebBaseURL + "/api/accounts/" + url.PathEscape(id) + "/signals"
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, upstreamURL, nil)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "Proxy error")
		return
	}
	req.Header.Set("x-api-key", s.hivemindAPIKey)
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		s.logger.Warn("account360 proxy: upstream request failed", "error", err, "path", "/api/accounts/"+id+"/signals")
		s.errorResponse(w, http.StatusBadGateway, "Upstream request failed")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 {
		body, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			s.logger.Warn("account360 proxy: read upstream 5xx body failed", "error", readErr, "path", "/api/accounts/"+id+"/signals")
		}
		s.logger.Warn("account360 proxy: upstream 5xx", "path", "/api/accounts/"+id+"/signals", "status", resp.StatusCode, "body", string(body))
		for k, vv := range resp.Header {
			if key := strings.ToLower(k); key == "content-type" || key == "content-length" || strings.HasPrefix(key, "x-") {
				for _, v := range vv {
					w.Header().Add(k, v)
				}
			}
		}
		w.WriteHeader(resp.StatusCode)
		if _, writeErr := w.Write(body); writeErr != nil {
			s.logger.Warn("account360 proxy: write upstream 5xx body failed", "error", writeErr, "path", "/api/accounts/"+id+"/signals")
		}
		return
	}
	for k, vv := range resp.Header {
		if key := strings.ToLower(k); key == "content-type" || key == "content-length" || strings.HasPrefix(key, "x-") {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
	}
	w.WriteHeader(resp.StatusCode)
	if _, copyErr := io.Copy(w, resp.Body); copyErr != nil {
		s.logger.Warn("account360 proxy: copy upstream body failed", "error", copyErr, "path", "/api/accounts/"+id+"/signals")
	}
}

// handleAccount360ProxyAccountByID forwards GET /api/account360/accounts/:id to hivemind_web GET /api/accounts/:id (single account by id).
//
//	@Summary		Get Account360 account by ID
//	@Description	Forwards to hivemind_web /api/accounts/{id} to fetch a single account by its id (Salesforce or hivemind account id).
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Account ID (Salesforce or hivemind account id)"
//	@Success		200	{object}	map[string]interface{}	"Account payload"
//	@Failure		400	{object}	docs.ErrorResponse		"account id required"
//	@Failure		401	{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		502	{object}	docs.ErrorResponse		"Upstream request failed"
//	@Failure		503	{object}	docs.ErrorResponse		"Account360 proxy not configured"
//	@Router			/account360/accounts/{id} [get]
func (s *Server) handleAccount360ProxyAccountByID(w http.ResponseWriter, r *http.Request) {
	if s.hivemindWebBaseURL == "" || s.hivemindAPIKey == "" {
		s.errorResponse(w, http.StatusServiceUnavailable, "Account360 proxy not configured")
		return
	}
	user := getUserFromContext(r.Context())
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	id := r.PathValue("id")
	if id == "" {
		s.errorResponse(w, http.StatusBadRequest, "account id required")
		return
	}
	upstreamURL := s.hivemindWebBaseURL + "/api/accounts/" + url.PathEscape(id)
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, upstreamURL, nil)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "Proxy error")
		return
	}
	req.Header.Set("x-api-key", s.hivemindAPIKey)
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		s.logger.Warn("account360 proxy: upstream request failed", "error", err, "path", "/api/accounts/"+id)
		s.errorResponse(w, http.StatusBadGateway, "Upstream request failed")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 {
		body, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			s.logger.Warn("account360 proxy: read upstream 5xx body failed", "error", readErr, "path", "/api/accounts/"+id)
		}
		s.logger.Warn("account360 proxy: upstream 5xx", "path", "/api/accounts/"+id, "status", resp.StatusCode, "body", string(body))
		for k, vv := range resp.Header {
			if key := strings.ToLower(k); key == "content-type" || key == "content-length" || strings.HasPrefix(key, "x-") {
				for _, v := range vv {
					w.Header().Add(k, v)
				}
			}
		}
		w.WriteHeader(resp.StatusCode)
		if _, writeErr := w.Write(body); writeErr != nil {
			s.logger.Warn("account360 proxy: write upstream 5xx body failed", "error", writeErr, "path", "/api/accounts/"+id)
		}
		return
	}
	for k, vv := range resp.Header {
		if key := strings.ToLower(k); key == "content-type" || key == "content-length" || strings.HasPrefix(key, "x-") {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
	}
	w.WriteHeader(resp.StatusCode)
	if _, copyErr := io.Copy(w, resp.Body); copyErr != nil {
		s.logger.Warn("account360 proxy: copy upstream body failed", "error", copyErr, "path", "/api/accounts/"+id)
	}
}

// account360AssistantAskRequest is the body for Plan on a Page / assistant ask (full GTM via hivemind_web).
// AdditionalContext is optional (e.g. Customer360 renewals/sentiment/tasks summary) so the plan uses everything in one go.
type account360AssistantAskRequest struct {
	Message           string `json:"message"`
	AdditionalContext string `json:"additionalContext,omitempty"`
}

// handleAccount360AssistantAsk proxies POST to hivemind_web /api/assistant/ask for full GTM research (account-content, browsing, competitive).
// Session user email is sent as ownerEmail so hivemind can scope to the user's territory.
//
//	@Summary		Run Account360 assistant (Plan on a Page)
//	@Description	Proxies a free-form research/Plan-on-a-Page question to hivemind_web /api/assistant/ask. The session user's email is sent as ownerEmail so hivemind can scope to the user's territory. AdditionalContext is optional and lets callers pass Customer360 context (renewals, sentiment, tasks summary) in one shot.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		account360AssistantAskRequest	true	"Assistant question and optional additional context"
//	@Success		200		{object}	map[string]interface{}			"Assistant response payload"
//	@Failure		400		{object}	docs.ErrorResponse				"Invalid request body or missing message"
//	@Failure		401		{object}	docs.ErrorResponse				"Authentication required"
//	@Failure		405		{object}	docs.ErrorResponse				"Method not allowed"
//	@Failure		502		{object}	docs.ErrorResponse				"Upstream request failed"
//	@Failure		503		{object}	docs.ErrorResponse				"Account360 proxy not configured"
//	@Router			/account360/assistant/ask [post]
func (s *Server) handleAccount360AssistantAsk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.errorResponse(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.hivemindWebBaseURL == "" || s.hivemindAPIKey == "" {
		s.errorResponse(w, http.StatusServiceUnavailable, "Account360 proxy not configured")
		return
	}
	user := getUserFromContext(r.Context())
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	var req account360AssistantAskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Message == "" {
		s.errorResponse(w, http.StatusBadRequest, "message is required")
		return
	}
	upstreamBody := map[string]interface{}{
		"message":    req.Message,
		"ownerEmail": user.Email,
	}
	if req.AdditionalContext != "" {
		upstreamBody["additionalContext"] = req.AdditionalContext
	}
	bodyBytes, marshalErr := json.Marshal(upstreamBody)
	if marshalErr != nil {
		s.logger.Error("account360 assistant ask: marshal request body failed", "error", marshalErr)
		s.errorResponse(w, http.StatusInternalServerError, "Proxy error")
		return
	}
	upstreamURL := s.hivemindWebBaseURL + "/api/assistant/ask"
	reqUp, err := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL, bytes.NewReader(bodyBytes))
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "Proxy error")
		return
	}
	reqUp.Header.Set("x-api-key", s.hivemindAPIKey)
	reqUp.Header.Set("Content-Type", "application/json")
	reqUp.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(reqUp)
	if err != nil {
		s.logger.Warn("account360 assistant ask: upstream request failed", "error", err)
		s.errorResponse(w, http.StatusBadGateway, "Upstream request failed")
		return
	}
	defer resp.Body.Close()
	for k, vv := range resp.Header {
		if key := strings.ToLower(k); key == "content-type" || key == "content-length" || strings.HasPrefix(key, "x-") {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
	}
	w.WriteHeader(resp.StatusCode)
	if _, copyErr := io.Copy(w, resp.Body); copyErr != nil {
		s.logger.Warn("account360 assistant ask: copy upstream body failed", "error", copyErr)
	}
}

// account360EngagementSummaryRequest is the body for engagement summary (single account).
// OwnerEmail is optional; when set (e.g. from ?account_for=) the proxy sends it to hivemind for impersonation/audit.
type account360EngagementSummaryRequest struct {
	AccountID  string `json:"accountId"`
	OwnerEmail string `json:"ownerEmail,omitempty"`
}

// handleAccount360EngagementSummary fetches the account from hivemind then calls account-overlay engagementSummary.
//
//	@Summary		Generate Account360 engagement summary
//	@Description	Fetches the account from hivemind_web then calls account-overlay engagementSummary to produce a per-account engagement summary, persisting the result back to hivemind so the stored summary stays source of truth.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		account360EngagementSummaryRequest	true	"Account id (and optional ownerEmail for admin impersonation)"
//	@Success		200		{object}	map[string]interface{}				"Account overlay engagementSummary payload"
//	@Failure		400		{object}	docs.ErrorResponse					"Invalid request body or accountId missing"
//	@Failure		401		{object}	docs.ErrorResponse					"Authentication required"
//	@Failure		403		{object}	docs.ErrorResponse					"Impersonation requires admin access"
//	@Failure		405		{object}	docs.ErrorResponse					"Method not allowed"
//	@Failure		502		{object}	docs.ErrorResponse					"Upstream request failed"
//	@Failure		503		{object}	docs.ErrorResponse					"Account360 proxy not configured"
//	@Router			/account360/engagement-summary [post]
func (s *Server) handleAccount360EngagementSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.errorResponse(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.hivemindWebBaseURL == "" || s.hivemindAPIKey == "" {
		s.errorResponse(w, http.StatusServiceUnavailable, "Account360 proxy not configured")
		return
	}
	user := getUserFromContext(r.Context())
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	var req account360EngagementSummaryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.AccountID == "" {
		s.errorResponse(w, http.StatusBadRequest, "accountId is required")
		return
	}
	// Use client-provided owner (e.g. impersonation) or session user for upstream/audit
	ownerEmail, ownerErr := s.resolveAccount360OwnerEmail(user, req.OwnerEmail, "")
	if ownerErr != nil {
		s.errorResponse(w, http.StatusForbidden, "impersonation requires admin access")
		return
	}
	ctx := r.Context()
	// Fetch account from hivemind
	accURL := s.hivemindWebBaseURL + "/api/accounts/" + url.PathEscape(req.AccountID)
	accReq, err := http.NewRequestWithContext(ctx, http.MethodGet, accURL, nil)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "Proxy error")
		return
	}
	accReq.Header.Set("x-api-key", s.hivemindAPIKey)
	accReq.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 30 * time.Second}
	accResp, err := client.Do(accReq)
	if err != nil {
		s.logger.Warn("account360 engagement-summary: fetch account failed", "error", err)
		s.errorResponse(w, http.StatusBadGateway, "Upstream request failed")
		return
	}
	defer accResp.Body.Close()
	if accResp.StatusCode != http.StatusOK {
		body, readErr := io.ReadAll(accResp.Body)
		if readErr != nil {
			s.logger.Warn("account360 engagement-summary: read non-200 account body failed", "error", readErr, "status", accResp.StatusCode)
		}
		s.logger.Warn("account360 engagement-summary: account fetch non-200", "status", accResp.StatusCode, "body", string(body))
		w.WriteHeader(accResp.StatusCode)
		if _, writeErr := w.Write(body); writeErr != nil {
			s.logger.Warn("account360 engagement-summary: write non-200 account body failed", "error", writeErr, "status", accResp.StatusCode)
		}
		return
	}
	var account map[string]interface{}
	if err := json.NewDecoder(accResp.Body).Decode(&account); err != nil {
		s.errorResponse(w, http.StatusBadGateway, "Invalid account response")
		return
	}
	overlayBody := map[string]interface{}{
		"action":   "engagementSummary",
		"accounts": []map[string]interface{}{account},
	}
	if ownerEmail != "" {
		overlayBody["ownerEmail"] = ownerEmail
	}
	bodyBytes, marshalErr := json.Marshal(overlayBody)
	if marshalErr != nil {
		s.logger.Error("account360 engagement-summary: marshal overlay request failed", "error", marshalErr)
		s.errorResponse(w, http.StatusInternalServerError, "Proxy error")
		return
	}
	overlayURL := s.hivemindWebBaseURL + "/api/marketing/account-overlay"
	overlayReq, err := http.NewRequestWithContext(ctx, http.MethodPost, overlayURL, bytes.NewReader(bodyBytes))
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "Proxy error")
		return
	}
	overlayReq.Header.Set("x-api-key", s.hivemindAPIKey)
	overlayReq.Header.Set("Content-Type", "application/json")
	overlayReq.Header.Set("Accept", "application/json")
	overlayClient := &http.Client{Timeout: 120 * time.Second}
	overlayResp, err := overlayClient.Do(overlayReq)
	if err != nil {
		s.logger.Warn("account360 engagement-summary: overlay request failed", "error", err)
		s.errorResponse(w, http.StatusBadGateway, "Upstream request failed")
		return
	}
	defer overlayResp.Body.Close()
	overlayBodyBytes, err := io.ReadAll(overlayResp.Body)
	if err != nil {
		s.errorResponse(w, http.StatusBadGateway, "Failed to read overlay response")
		return
	}
	// Persist to hivemind Firebase so stored summary stays source of truth (same as hivemind_web Accounts UI).
	if overlayResp.StatusCode == http.StatusOK {
		var overlayResult struct {
			Success bool `json:"success"`
			Results []struct {
				ID                string `json:"id"`
				EngagementSummary string `json:"engagement_summary"`
			} `json:"results"`
		}
		if json.Unmarshal(overlayBodyBytes, &overlayResult) == nil && overlayResult.Success && len(overlayResult.Results) > 0 {
			summary := overlayResult.Results[0].EngagementSummary
			if summary != "" {
				persistBody, marshalPersistErr := json.Marshal(map[string]interface{}{
					"id": req.AccountID,
					"updates": map[string]interface{}{
						"engagement_summary":            summary,
						"engagement_summary_updated_at": time.Now().UTC().Format(time.RFC3339),
					},
				})
				if marshalPersistErr != nil {
					s.logger.Warn("account360 engagement-summary: marshal persist request failed", "error", marshalPersistErr)
				} else {
					persistURL := s.hivemindWebBaseURL + "/api/accounts"
					persistReq, perr := http.NewRequestWithContext(ctx, http.MethodPost, persistURL, bytes.NewReader(persistBody))
					if perr == nil {
						persistReq.Header.Set("x-api-key", s.hivemindAPIKey)
						persistReq.Header.Set("Content-Type", "application/json")
						persistReq.Header.Set("Accept", "application/json")
						persistResp, perr := overlayClient.Do(persistReq)
						if perr != nil {
							s.logger.Warn("account360 engagement-summary: persist to hivemind failed", "error", perr)
						} else {
							persistResp.Body.Close()
							if persistResp.StatusCode >= 400 {
								s.logger.Warn("account360 engagement-summary: persist returned non-OK", "status", persistResp.StatusCode)
							}
						}
					}
				}
			}
		}
	}
	for k, vv := range overlayResp.Header {
		if key := strings.ToLower(k); key == "content-type" || key == "content-length" || strings.HasPrefix(key, "x-") {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
	}
	w.WriteHeader(overlayResp.StatusCode)
	if _, writeErr := w.Write(overlayBodyBytes); writeErr != nil {
		s.logger.Warn("account360 engagement-summary: write response body failed", "error", writeErr)
	}
}

// account360SuggestThemesRequest is the body for suggestThemes (account set).
type account360SuggestThemesRequest struct {
	AccountIDs []string `json:"accountIds"`
}

// handleAccount360SuggestThemes proxies POST to hivemind_web account-overlay action suggestThemes.
//
//	@Summary		Suggest themes for accounts
//	@Description	Proxies POST to hivemind_web /api/marketing/account-overlay with action=suggestThemes for the supplied account set. Returns suggested marketing/sales themes that group the accounts.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		account360SuggestThemesRequest	true	"Account IDs (non-empty array) to suggest themes for"
//	@Success		200		{object}	map[string]interface{}			"Account overlay suggestThemes payload"
//	@Failure		400		{object}	docs.ErrorResponse				"Invalid request body or accountIds missing/empty"
//	@Failure		401		{object}	docs.ErrorResponse				"Authentication required"
//	@Failure		405		{object}	docs.ErrorResponse				"Method not allowed"
//	@Failure		502		{object}	docs.ErrorResponse				"Upstream request failed"
//	@Failure		503		{object}	docs.ErrorResponse				"Account360 proxy not configured"
//	@Router			/account360/suggest-themes [post]
func (s *Server) handleAccount360SuggestThemes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.errorResponse(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.hivemindWebBaseURL == "" || s.hivemindAPIKey == "" {
		s.errorResponse(w, http.StatusServiceUnavailable, "Account360 proxy not configured")
		return
	}
	if getUserFromContext(r.Context()) == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	var req account360SuggestThemesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(req.AccountIDs) == 0 {
		s.errorResponse(w, http.StatusBadRequest, "accountIds is required (non-empty array)")
		return
	}
	bodyBytes, marshalErr := json.Marshal(map[string]interface{}{"action": "suggestThemes", "accountIds": req.AccountIDs})
	if marshalErr != nil {
		s.logger.Error("account360 suggest-themes: marshal request body failed", "error", marshalErr)
		s.errorResponse(w, http.StatusInternalServerError, "Proxy error")
		return
	}
	upstreamURL := s.hivemindWebBaseURL + "/api/marketing/account-overlay"
	reqUp, err := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL, bytes.NewReader(bodyBytes))
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "Proxy error")
		return
	}
	reqUp.Header.Set("x-api-key", s.hivemindAPIKey)
	reqUp.Header.Set("Content-Type", "application/json")
	reqUp.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(reqUp)
	if err != nil {
		s.logger.Warn("account360 suggest-themes: upstream request failed", "error", err)
		s.errorResponse(w, http.StatusBadGateway, "Upstream request failed")
		return
	}
	defer resp.Body.Close()
	for k, vv := range resp.Header {
		if key := strings.ToLower(k); key == "content-type" || key == "content-length" || strings.HasPrefix(key, "x-") {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
	}
	w.WriteHeader(resp.StatusCode)
	if _, copyErr := io.Copy(w, resp.Body); copyErr != nil {
		s.logger.Warn("account360 suggest-themes: copy upstream body failed", "error", copyErr)
	}
}

// handleAccount360TopContent forwards POST body to hivemind_web /api/assistant/top-content.
//
//	@Summary		Get top content for accounts
//	@Description	Forwards the POST body to hivemind_web /api/assistant/top-content to fetch top marketing content (pages, assets) for the supplied accounts.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		map[string]interface{}	true	"Hivemind top-content request body (passed through to upstream)"
//	@Success		200		{object}	map[string]interface{}	"Top-content payload"
//	@Failure		400		{object}	docs.ErrorResponse		"Failed to read body"
//	@Failure		401		{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		405		{object}	docs.ErrorResponse		"Method not allowed"
//	@Failure		502		{object}	docs.ErrorResponse		"Upstream request failed"
//	@Failure		503		{object}	docs.ErrorResponse		"Account360 proxy not configured"
//	@Router			/account360/assistant/top-content [post]
func (s *Server) handleAccount360TopContent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.errorResponse(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.hivemindWebBaseURL == "" || s.hivemindAPIKey == "" {
		s.errorResponse(w, http.StatusServiceUnavailable, "Account360 proxy not configured")
		return
	}
	if getUserFromContext(r.Context()) == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "failed to read body")
		return
	}
	upstreamURL := s.hivemindWebBaseURL + "/api/assistant/top-content"
	reqUp, err := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL, bytes.NewReader(body))
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "Proxy error")
		return
	}
	reqUp.Header.Set("x-api-key", s.hivemindAPIKey)
	reqUp.Header.Set("Content-Type", "application/json")
	reqUp.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(reqUp)
	if err != nil {
		s.logger.Warn("account360 top-content: upstream request failed", "error", err)
		s.errorResponse(w, http.StatusBadGateway, "Upstream request failed")
		return
	}
	defer resp.Body.Close()
	for k, vv := range resp.Header {
		if key := strings.ToLower(k); key == "content-type" || key == "content-length" || strings.HasPrefix(key, "x-") {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
	}
	w.WriteHeader(resp.StatusCode)
	if _, copyErr := io.Copy(w, resp.Body); copyErr != nil {
		s.logger.Warn("account360 top-content: copy upstream body failed", "error", copyErr)
	}
}

// handleAccount360TopGongCalls forwards POST body to hivemind_web /api/assistant/top-gong-calls.
//
//	@Summary		Get top Gong calls for accounts
//	@Description	Forwards the POST body to hivemind_web /api/assistant/top-gong-calls to fetch the most relevant Gong calls for the supplied accounts.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		map[string]interface{}	true	"Hivemind top-gong-calls request body (passed through to upstream)"
//	@Success		200		{object}	map[string]interface{}	"Top Gong calls payload"
//	@Failure		400		{object}	docs.ErrorResponse		"Failed to read body"
//	@Failure		401		{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		405		{object}	docs.ErrorResponse		"Method not allowed"
//	@Failure		502		{object}	docs.ErrorResponse		"Upstream request failed"
//	@Failure		503		{object}	docs.ErrorResponse		"Account360 proxy not configured"
//	@Router			/account360/assistant/top-gong-calls [post]
func (s *Server) handleAccount360TopGongCalls(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.errorResponse(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.hivemindWebBaseURL == "" || s.hivemindAPIKey == "" {
		s.errorResponse(w, http.StatusServiceUnavailable, "Account360 proxy not configured")
		return
	}
	if getUserFromContext(r.Context()) == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "failed to read body")
		return
	}
	upstreamURL := s.hivemindWebBaseURL + "/api/assistant/top-gong-calls"
	reqUp, err := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL, bytes.NewReader(body))
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "Proxy error")
		return
	}
	reqUp.Header.Set("x-api-key", s.hivemindAPIKey)
	reqUp.Header.Set("Content-Type", "application/json")
	reqUp.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(reqUp)
	if err != nil {
		s.logger.Warn("account360 top-gong-calls: upstream request failed", "error", err)
		s.errorResponse(w, http.StatusBadGateway, "Upstream request failed")
		return
	}
	defer resp.Body.Close()
	for k, vv := range resp.Header {
		if key := strings.ToLower(k); key == "content-type" || key == "content-length" || strings.HasPrefix(key, "x-") {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
	}
	w.WriteHeader(resp.StatusCode)
	if _, copyErr := io.Copy(w, resp.Body); copyErr != nil {
		s.logger.Warn("account360 top-gong-calls: copy upstream body failed", "error", copyErr)
	}
}

// handleAccount360TargetSetPaths forwards POST to hivemind_web /api/marketing/target-set-paths (top paths, campaigns, sources for account set).
// Uses hivemind API key (x-api-key) for auth. Injects session user as ownerEmail in body when client does not send it.
//
//	@Summary		Get target-set paths
//	@Description	Forwards POST to hivemind_web /api/marketing/target-set-paths to fetch top paths, campaigns, and sources for the supplied account set. The session user's email is injected as ownerEmail when not supplied; admins may impersonate by passing a different ownerEmail.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		map[string]interface{}	true	"Hivemind target-set-paths request body (account ids, optional ownerEmail, ...)"
//	@Success		200		{object}	map[string]interface{}	"Target-set paths payload"
//	@Failure		400		{object}	docs.ErrorResponse		"Invalid request body or ownerEmail not a string"
//	@Failure		401		{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		403		{object}	docs.ErrorResponse		"Impersonation requires admin access"
//	@Failure		405		{object}	docs.ErrorResponse		"Method not allowed"
//	@Failure		502		{object}	docs.ErrorResponse		"Upstream request failed"
//	@Failure		503		{object}	docs.ErrorResponse		"Account360 proxy not configured"
//	@Router			/account360/target-set-paths [post]
func (s *Server) handleAccount360TargetSetPaths(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.errorResponse(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.hivemindWebBaseURL == "" || s.hivemindAPIKey == "" {
		s.errorResponse(w, http.StatusServiceUnavailable, "Account360 proxy not configured")
		return
	}
	user := getUserFromContext(r.Context())
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "failed to read body")
		return
	}
	// Inject ownerEmail from session when missing so upstream has owner context (e.g. for auth/audit)
	var payload map[string]interface{}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &payload); err != nil {
			s.errorResponse(w, http.StatusBadRequest, "invalid request body")
			return
		}
	}
	if payload == nil {
		payload = make(map[string]interface{})
	}
	var requestedOwnerEmail string
	if rawOwnerEmail, has := payload["ownerEmail"]; has && rawOwnerEmail != nil {
		ownerEmailString, ok := rawOwnerEmail.(string)
		if !ok {
			s.errorResponse(w, http.StatusBadRequest, "ownerEmail must be a string")
			return
		}
		requestedOwnerEmail = ownerEmailString
	}
	resolvedOwnerEmail, ownerErr := s.resolveAccount360OwnerEmail(user, requestedOwnerEmail, "")
	if ownerErr != nil {
		s.errorResponse(w, http.StatusForbidden, "impersonation requires admin access")
		return
	}
	if resolvedOwnerEmail != "" {
		payload["ownerEmail"] = resolvedOwnerEmail
		body, err = json.Marshal(payload)
		if err != nil {
			s.logger.Error("account360 target-set-paths: marshal request body failed", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Proxy error")
			return
		}
	}
	upstreamURL := s.hivemindWebBaseURL + "/api/marketing/target-set-paths"
	reqUp, err := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL, bytes.NewReader(body))
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "Proxy error")
		return
	}
	reqUp.Header.Set("x-api-key", s.hivemindAPIKey)
	reqUp.Header.Set("Content-Type", "application/json")
	reqUp.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(reqUp)
	if err != nil {
		s.logger.Warn("account360 target-set-paths: upstream request failed", "error", err)
		s.errorResponse(w, http.StatusBadGateway, "Upstream request failed")
		return
	}
	defer resp.Body.Close()
	for k, vv := range resp.Header {
		if key := strings.ToLower(k); key == "content-type" || key == "content-length" || strings.HasPrefix(key, "x-") {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
	}
	w.WriteHeader(resp.StatusCode)
	if _, copyErr := io.Copy(w, resp.Body); copyErr != nil {
		s.logger.Warn("account360 target-set-paths: copy upstream body failed", "error", copyErr)
	}
}

// handleAccount360Proxy forwards GET /api/account360/* to hivemind_web with x-api-key and session user email.
// Path mapping: /api/account360/accounts -> /api/accounts; /api/account360/territory-kpis -> /api/account360/territory-kpis; /api/account360/owner -> /api/account360/owner.
func (s *Server) handleAccount360Proxy(w http.ResponseWriter, r *http.Request) {
	if s.hivemindWebBaseURL == "" || s.hivemindAPIKey == "" {
		s.errorResponse(w, http.StatusServiceUnavailable, "Account360 proxy not configured")
		return
	}
	user := getUserFromContext(r.Context())
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	path := r.URL.Path
	var upstreamPath string
	switch path {
	case "/api/account360/accounts":
		upstreamPath = "/api/accounts"
	case "/api/account360/territory-kpis":
		upstreamPath = "/api/account360/territory-kpis"
	case "/api/account360/territory-pipeline-forecast":
		upstreamPath = "/api/account360/territory-pipeline-forecast"
	case "/api/account360/territory-accounts-pipeline":
		upstreamPath = "/api/account360/territory-accounts-pipeline"
	case "/api/account360/territory-opportunity-shelf-life":
		upstreamPath = "/api/account360/territory-opportunity-shelf-life"
	case "/api/account360/territory-mqls-signals":
		upstreamPath = "/api/account360/territory-mqls-signals"
	case "/api/account360/territory-mqls-trends":
		upstreamPath = "/api/account360/territory-mqls-trends"
	case "/api/account360/owner":
		upstreamPath = "/api/account360/owner"
	default:
		s.errorResponse(w, http.StatusNotFound, "Not found")
		return
	}

	// Build upstream URL: copy query and add owner-scoping params from session user
	upstreamURL, err := url.Parse(s.hivemindWebBaseURL + upstreamPath)
	if err != nil {
		s.logger.Error("account360 proxy: invalid base URL", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Proxy misconfiguration")
		return
	}
	q := r.URL.Query()
	switch path {
	case "/api/account360/accounts":
		ownerEmail, ownerErr := s.resolveAccount360OwnerEmail(user, q.Get("ownerEmail"), q.Get("as_user"))
		if ownerErr != nil {
			s.errorResponse(w, http.StatusForbidden, "impersonation requires admin access")
			return
		}
		q.Set("ownerEmail", ownerEmail)
		q.Del("as_user")
		if !user.IsAdmin() {
			// Non-admins must stay scoped; drop unscoped query knob.
			q.Del("unscoped")
		}
	case "/api/account360/territory-kpis",
		"/api/account360/territory-pipeline-forecast",
		"/api/account360/territory-accounts-pipeline",
		"/api/account360/territory-opportunity-shelf-life",
		"/api/account360/territory-mqls-signals",
		"/api/account360/territory-mqls-trends":
		ownerEmail, ownerErr := s.resolveAccount360OwnerEmail(user, q.Get("owner_email"), q.Get("as_user"))
		if ownerErr != nil {
			s.errorResponse(w, http.StatusForbidden, "impersonation requires admin access")
			return
		}
		q.Set("owner_email", ownerEmail)
		q.Del("as_user")
	case "/api/account360/owner":
		ownerEmail, ownerErr := s.resolveAccount360OwnerEmail(user, q.Get("user_email"), q.Get("as_user"))
		if ownerErr != nil {
			s.errorResponse(w, http.StatusForbidden, "impersonation requires admin access")
			return
		}
		q.Set("user_email", ownerEmail)
		q.Del("as_user")
	}
	upstreamURL.RawQuery = q.Encode()

	// Use a detached context with its own timeout so upstream completes even if the client
	// disconnects (e.g. navigation or frontend cancel), avoiding "context canceled" errors.
	proxyTimeout := 60 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), proxyTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, upstreamURL.String(), nil)
	if err != nil {
		s.logger.Error("account360 proxy: build request", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Proxy error")
		return
	}
	req.Header.Set("x-api-key", s.hivemindAPIKey)
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: proxyTimeout}
	resp, err := client.Do(req)
	if err != nil {
		s.logger.Warn("account360 proxy: upstream request failed", "error", err, "path", upstreamPath)
		s.errorResponse(w, http.StatusBadGateway, "Upstream request failed")
		return
	}
	defer resp.Body.Close()

	body, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		s.logger.Warn("account360 proxy: read upstream body failed", "error", readErr, "path", upstreamPath, "status", resp.StatusCode)
		s.errorResponse(w, http.StatusBadGateway, "Upstream response incomplete")
		return
	}

	// Log upstream 5xx so operators can see hivemind_web error in customer360 logs
	if resp.StatusCode >= 500 {
		s.logger.Warn("account360 proxy: upstream 5xx", "path", upstreamPath, "status", resp.StatusCode, "body", string(body))
	}

	responseBody := body
	// Enrich /api/account360/accounts with days_since_last_activity from customer360 (app-wide last-touch definition)
	if path == "/api/account360/accounts" && resp.StatusCode == http.StatusOK {
		candidate, enrichErr := s.enrichAccountsWithDaysSinceLastActivity(ctx, body)
		if enrichErr != nil {
			s.logger.Warn("account360 proxy: enrich accounts", "error", enrichErr)
		} else {
			responseBody = candidate
		}
	}

	// Copy response headers that matter (avoid copying hop-by-hop and connection-specific).
	// Content-Length is omitted because the body may be transformed or re-encoded.
	for k, vv := range resp.Header {
		key := strings.ToLower(k)
		if key == "content-type" || strings.HasPrefix(key, "x-") {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
	}
	w.WriteHeader(resp.StatusCode)
	if _, writeErr := w.Write(responseBody); writeErr != nil {
		s.logger.Warn("account360 proxy: write body", "error", writeErr, "path", upstreamPath)
	}
}

func lastTouchValueTime(value interface{}) (time.Time, bool) {
	switch v := value.(type) {
	case nil:
		return time.Time{}, false
	case time.Time:
		return v.UTC(), true
	case *time.Time:
		if v == nil {
			return time.Time{}, false
		}
		return v.UTC(), true
	case pgtype.Timestamptz:
		if !v.Valid {
			return time.Time{}, false
		}
		return v.Time.UTC(), true
	case *pgtype.Timestamptz:
		if v == nil || !v.Valid {
			return time.Time{}, false
		}
		return v.Time.UTC(), true
	case string:
		parsed, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return time.Time{}, false
		}
		return parsed.UTC(), true
	default:
		return time.Time{}, false
	}
}

// enrichAccountsWithDaysSinceLastActivity parses the hivemind_web accounts JSON response, looks up
// last_touch per account from customer360 DB (app-wide definition), adds days_since_last_activity to each record, returns JSON.
func (s *Server) enrichAccountsWithDaysSinceLastActivity(ctx context.Context, body []byte) ([]byte, error) {
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	records, _ := payload["records"].([]interface{})
	if len(records) == 0 {
		return body, nil
	}

	// Collect account IDs (Salesforce ID) from records; normalize to 15-char for matching companies.source_id
	seen := make(map[string]bool)
	var sourceIDs []string
	for _, r := range records {
		rec, _ := r.(map[string]interface{})
		if rec == nil {
			continue
		}
		var id string
		for _, k := range []string{"id", "account_id", "sfdc_id"} {
			if v, ok := rec[k]; ok && v != nil {
				if str, ok := v.(string); ok && str != "" {
					id = str
					break
				}
			}
		}
		if id == "" {
			continue
		}
		norm := strings.TrimSpace(id)
		if len(norm) > 15 {
			norm = norm[:15]
		}
		if !seen[norm] {
			seen[norm] = true
			sourceIDs = append(sourceIDs, norm)
		}
	}
	if len(sourceIDs) == 0 {
		return body, nil
	}

	rows, err := s.queries.GetLastTouchBySourceIDs(ctx, sourceIDs)
	if err != nil {
		return nil, fmt.Errorf("looking up last touch by source IDs: %w", err)
	}

	lastTouchBySourceID := make(map[string]int)
	now := time.Now().UTC()
	for _, row := range rows {
		lastTouchTime, ok := lastTouchValueTime(row.LastTouch)
		if !ok {
			continue
		}
		days := int(now.Sub(lastTouchTime).Hours() / 24)
		if days < 0 {
			days = 0
		}
		norm := strings.TrimSpace(row.SourceID)
		if len(norm) > 15 {
			norm = norm[:15]
		}
		lastTouchBySourceID[norm] = days
	}

	for _, r := range records {
		rec, _ := r.(map[string]interface{})
		if rec == nil {
			continue
		}
		var id string
		for _, k := range []string{"id", "account_id", "sfdc_id"} {
			if v, ok := rec[k]; ok && v != nil {
				if str, ok := v.(string); ok && str != "" {
					id = str
					break
				}
			}
		}
		if id == "" {
			rec["days_since_last_activity"] = nil
			continue
		}
		norm := strings.TrimSpace(id)
		if len(norm) > 15 {
			norm = norm[:15]
		}
		if days, ok := lastTouchBySourceID[norm]; ok {
			rec["days_since_last_activity"] = days
		} else {
			rec["days_since_last_activity"] = nil
		}
	}

	return json.Marshal(payload)
}

// JSON response helpers
func (s *Server) jsonResponse(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		s.logger.Error("failed to encode response", "error", err)
	}
}

func (s *Server) errorResponse(w http.ResponseWriter, status int, message string) {
	s.jsonResponse(w, status, map[string]string{"error": message})
}

// errorResponseWithCode returns a structured error response with an error code
// This is used for graceful degradation when AI services are unavailable
func (s *Server) errorResponseWithCode(w http.ResponseWriter, status int, message, code string) {
	s.jsonResponse(w, status, map[string]string{
		"error": message,
		"code":  code,
	})
}

// AuditLogResponse represents an audit log entry in API responses
type AuditLogResponse struct {
	ID           string                 `json:"id"`
	UserEmail    string                 `json:"userEmail"`
	UserName     string                 `json:"userName,omitempty"`
	Action       string                 `json:"action"`
	ResourceType string                 `json:"resourceType"`
	ResourceID   string                 `json:"resourceId,omitempty"`
	ResourceName string                 `json:"resourceName,omitempty"`
	Details      map[string]interface{} `json:"details,omitempty"`
	IPAddress    string                 `json:"ipAddress,omitempty"`
	UserAgent    string                 `json:"userAgent,omitempty"`
	CreatedAt    time.Time              `json:"createdAt"`
}

// handleListAuditLogs returns a paginated list of audit logs
//
//	@Summary		List audit logs
//	@Description	Returns a paginated list of audit logs with optional filtering. Admin access required.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			limit			query		int		false	"Page size (max 100)"						default(50)
//	@Param			offset			query		int		false	"Page offset"								default(0)
//	@Param			user			query		string	false	"Filter by user email (partial match)"
//	@Param			action			query		string	false	"Filter by action (exact match)"
//	@Param			resource_type	query		string	false	"Filter by resource type (exact match)"
//	@Param			start_date		query		string	false	"Filter by start date (RFC3339)"
//	@Param			end_date		query		string	false	"Filter by end date (RFC3339)"
//	@Success		200				{object}	object{logs=[]AuditLogResponse,total=int64,limit=int,offset=int}
//	@Failure		401				{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		403				{object}	docs.ErrorResponse	"Admin access required"
//	@Failure		500				{object}	docs.ErrorResponse	"Failed to list audit logs"
//	@Router			/audit-logs [get]
func (s *Server) handleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	// Admin only
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()

	// Parse query parameters
	limit := 50
	offset := 0

	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	// Build filter params
	filterParams := db.ListAuditLogsFilteredParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	}
	countParams := db.CountAuditLogsFilteredParams{}

	// User filter (partial match)
	if userFilter := r.URL.Query().Get("user"); userFilter != "" {
		filterParams.UserEmail = pgtype.Text{String: userFilter, Valid: true}
		countParams.UserEmail = pgtype.Text{String: userFilter, Valid: true}
	}

	// Action filter (exact match)
	if actionFilter := r.URL.Query().Get("action"); actionFilter != "" {
		filterParams.Action = pgtype.Text{String: actionFilter, Valid: true}
		countParams.Action = pgtype.Text{String: actionFilter, Valid: true}
	}

	// Resource type filter (exact match)
	if resourceTypeFilter := r.URL.Query().Get("resource_type"); resourceTypeFilter != "" {
		filterParams.ResourceType = pgtype.Text{String: resourceTypeFilter, Valid: true}
		countParams.ResourceType = pgtype.Text{String: resourceTypeFilter, Valid: true}
	}

	// Start date filter
	if startDate := r.URL.Query().Get("start_date"); startDate != "" {
		if t, err := time.Parse(time.RFC3339, startDate); err == nil {
			filterParams.StartDate = pgtype.Timestamptz{Time: t, Valid: true}
			countParams.StartDate = pgtype.Timestamptz{Time: t, Valid: true}
		}
	}

	// End date filter
	if endDate := r.URL.Query().Get("end_date"); endDate != "" {
		if t, err := time.Parse(time.RFC3339, endDate); err == nil {
			filterParams.EndDate = pgtype.Timestamptz{Time: t, Valid: true}
			countParams.EndDate = pgtype.Timestamptz{Time: t, Valid: true}
		}
	}

	// Execute queries
	logs, err := s.queries.ListAuditLogsFiltered(ctx, filterParams)
	if err != nil {
		s.logger.Error("failed to list audit logs", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list audit logs")
		return
	}

	totalCount, _ := s.queries.CountAuditLogsFiltered(ctx, countParams)

	// Convert to response format
	response := make([]AuditLogResponse, len(logs))
	for i, log := range logs {
		response[i] = AuditLogResponse{
			ID:           formatUUID(log.ID.Bytes),
			UserEmail:    log.UserEmail,
			Action:       log.Action,
			ResourceType: log.ResourceType,
			CreatedAt:    log.CreatedAt.Time,
		}

		if log.UserName.Valid {
			response[i].UserName = log.UserName.String
		}
		if log.ResourceID.Valid {
			response[i].ResourceID = log.ResourceID.String
		}
		if log.ResourceName.Valid {
			response[i].ResourceName = log.ResourceName.String
		}
		if log.IpAddress.Valid {
			response[i].IPAddress = log.IpAddress.String
		}
		if log.UserAgent.Valid {
			response[i].UserAgent = log.UserAgent.String
		}
		if log.Details != nil {
			var details map[string]interface{}
			if err := json.Unmarshal(log.Details, &details); err == nil {
				response[i].Details = details
			}
		}
	}

	s.jsonResponse(w, http.StatusOK, map[string]interface{}{
		"logs":   response,
		"total":  totalCount,
		"limit":  limit,
		"offset": offset,
	})
}

// AdminUserResponse represents a user in admin user management
type AdminUserResponse struct {
	ID        string  `json:"id"`
	Email     string  `json:"email"`
	Name      string  `json:"name,omitempty"`
	Role      string  `json:"role"`
	IsActive  bool    `json:"isActive"`
	CreatedAt string  `json:"createdAt"`
	LastLogin *string `json:"lastLogin,omitempty"`
}

// handleAdminListUsers lists all users for admin management
//
//	@Summary		List all users (admin)
//	@Description	Returns a list of all users including their roles and status. Admin access required.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{array}		AdminUserResponse	"List of all users"
//	@Failure		401	{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		403	{object}	docs.ErrorResponse	"Admin access required"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to list users"
//	@Router			/admin/users [get]
func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	// Admin only
	if !s.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()

	users, err := s.queries.ListAllUsers(ctx)
	if err != nil {
		s.logger.Error("failed to list users", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list users")
		return
	}

	response := make([]AdminUserResponse, 0, len(users))
	for _, u := range users {
		item := AdminUserResponse{
			ID:        formatUUID(u.ID.Bytes),
			Email:     u.Email,
			Role:      u.Role,
			IsActive:  u.IsActive.Bool,
			CreatedAt: u.CreatedAt.Time.Format(time.RFC3339),
		}
		if u.Name.Valid {
			item.Name = u.Name.String
		}
		if u.LastLoginAt.Valid {
			t := u.LastLoginAt.Time.Format(time.RFC3339)
			item.LastLogin = &t
		}
		response = append(response, item)
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// UpdateUserRoleRequest represents the request body for updating a user's role
type UpdateUserRoleRequest struct {
	Role string `json:"role"`
}

// handleAdminUpdateUserRole updates a user's role
//
//	@Summary		Update user role (admin)
//	@Description	Updates a user's role to admin, user, or pending. Cannot demote the last admin. Admin access required.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string					true	"User ID"
//	@Param			request	body		UpdateUserRoleRequest	true	"Role update request"
//	@Success		200		{object}	AdminUserResponse		"Updated user"
//	@Failure		400		{object}	docs.ErrorResponse		"Invalid request or cannot demote last admin"
//	@Failure		401		{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		403		{object}	docs.ErrorResponse		"Admin access required"
//	@Failure		404		{object}	docs.ErrorResponse		"User not found"
//	@Failure		500		{object}	docs.ErrorResponse		"Failed to update role"
//	@Router			/admin/users/{id}/role [patch]
func (s *Server) handleAdminUpdateUserRole(w http.ResponseWriter, r *http.Request) {
	// Admin only
	if !s.requireAdmin(w, r) {
		return
	}

	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "User ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid user ID")
		return
	}

	var req UpdateUserRoleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Validate role
	if req.Role != "admin" && req.Role != "user" && req.Role != "pending" {
		s.errorResponse(w, http.StatusBadRequest, "Invalid role. Must be 'admin', 'user', or 'pending'")
		return
	}

	ctx := r.Context()

	// Get current user to prevent self-demotion if they're the last admin
	currentUser := getUserFromContext(ctx)

	// Get the target user to check current role
	targetUser, err := s.queries.GetUserByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "User not found")
		return
	}

	// If demoting an admin, check if there will be at least one admin left
	if targetUser.Role == "admin" && req.Role != "admin" {
		adminCount, err := s.queries.CountAdmins(ctx)
		if err != nil {
			s.logger.Error("failed to count admins", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to update role")
			return
		}

		if adminCount <= 1 {
			s.errorResponse(w, http.StatusBadRequest, "Cannot demote the last admin. Promote another user first.")
			return
		}
	}

	// Update the role
	updatedUser, err := s.queries.UpdateUserRole(ctx, db.UpdateUserRoleParams{
		ID:   id,
		Role: req.Role,
	})
	if err != nil {
		s.logger.Error("failed to update user role", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update role")
		return
	}

	// Audit log
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    currentUser.Email,
		UserName:     currentUser.Name,
		Action:       audit.ActionUpdate,
		ResourceType: "user",
		ResourceID:   idStr,
		ResourceName: updatedUser.Email,
		Details: map[string]interface{}{
			"field":    "role",
			"oldValue": targetUser.Role,
			"newValue": req.Role,
		},
		Request: r,
	})

	response := AdminUserResponse{
		ID:        formatUUID(updatedUser.ID.Bytes),
		Email:     updatedUser.Email,
		Role:      updatedUser.Role,
		IsActive:  updatedUser.IsActive.Bool,
		CreatedAt: updatedUser.CreatedAt.Time.Format(time.RFC3339),
	}
	if updatedUser.Name.Valid {
		response.Name = updatedUser.Name.String
	}
	if updatedUser.LastLoginAt.Valid {
		t := updatedUser.LastLoginAt.Time.Format(time.RFC3339)
		response.LastLogin = &t
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleAdminDeleteUser soft-deletes a user
//
//	@Summary		Delete user (admin)
//	@Description	Soft-deletes a user. Cannot delete yourself or the last admin. Admin access required.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string				true	"User ID"
//	@Success		200	{object}	docs.MessageResponse	"User deleted successfully"
//	@Failure		400	{object}	docs.ErrorResponse	"Cannot delete yourself or the last admin"
//	@Failure		401	{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		403	{object}	docs.ErrorResponse	"Admin access required"
//	@Failure		404	{object}	docs.ErrorResponse	"User not found"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to delete user"
//	@Router			/admin/users/{id} [delete]
func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	// Admin only
	if !s.requireAdmin(w, r) {
		return
	}

	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "User ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid user ID")
		return
	}

	ctx := r.Context()
	currentUser := getUserFromContext(ctx)

	// Get the target user to check if they exist and get their info
	targetUser, err := s.queries.GetUserByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "User not found")
		return
	}

	// Prevent self-deletion
	if currentUser != nil && currentUser.Email == targetUser.Email {
		s.errorResponse(w, http.StatusBadRequest, "Cannot delete your own account")
		return
	}

	// If deleting an admin, check if there will be at least one admin left
	if targetUser.Role == "admin" {
		adminCount, err := s.queries.CountAdmins(ctx)
		if err != nil {
			s.logger.Error("failed to count admins", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to delete user")
			return
		}

		if adminCount <= 1 {
			s.errorResponse(w, http.StatusBadRequest, "Cannot delete the last admin. Promote another user first.")
			return
		}
	}

	// Soft-delete the user
	err = s.queries.DeleteUser(ctx, id)
	if err != nil {
		s.logger.Error("failed to delete user", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete user")
		return
	}

	// Audit log
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    currentUser.Email,
		UserName:     currentUser.Name,
		Action:       audit.ActionDelete,
		ResourceType: "user",
		ResourceID:   idStr,
		ResourceName: targetUser.Email,
		Request:      r,
	})

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"message": "User deleted successfully",
	})
}

// handleAdminForceLogout revokes all refresh tokens for a user
//
//	@Summary		Force logout user (admin)
//	@Description	Revokes all refresh tokens for a user, forcing them to re-authenticate. Admin access required.
//	@Tags			admin
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string				true	"User ID"
//	@Success		200	{object}	docs.MessageResponse	"User logged out successfully"
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid user ID"
//	@Failure		401	{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		403	{object}	docs.ErrorResponse	"Admin access required"
//	@Failure		404	{object}	docs.ErrorResponse	"User not found"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to force logout user"
//	@Router			/admin/users/{id}/force-logout [post]
func (s *Server) handleAdminForceLogout(w http.ResponseWriter, r *http.Request) {
	// Admin only
	if !s.requireAdmin(w, r) {
		return
	}

	idStr := r.PathValue("id")
	if idStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "User ID is required")
		return
	}

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid user ID")
		return
	}

	ctx := r.Context()
	currentUser := getUserFromContext(ctx)

	// Get the target user to check if they exist
	targetUser, err := s.queries.GetUserByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "User not found")
		return
	}

	// Revoke all refresh tokens for the user
	err = s.queries.RevokeUserRefreshTokens(ctx, id)
	if err != nil {
		s.logger.Error("failed to revoke user refresh tokens", "error", err, "userID", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to force logout user")
		return
	}

	// Audit log
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    currentUser.Email,
		UserName:     currentUser.Name,
		Action:       audit.ActionLogout,
		ResourceType: "user",
		ResourceID:   idStr,
		ResourceName: targetUser.Email,
		Details:      map[string]interface{}{"reason": "admin_forced_logout"},
		Request:      r,
	})

	s.logger.Info("admin forced user logout", "targetUser", targetUser.Email, "admin", currentUser.Email)

	s.jsonResponse(w, http.StatusOK, map[string]string{
		"message": "User logged out successfully",
	})
}
