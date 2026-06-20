package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds all application configuration
type Config struct {
	DatabaseURL string

	// Salesforce CLI org alias (alternative to OAuth2 credentials)
	SFOrgAlias string

	// Salesforce OAuth2 (used if SFOrgAlias is not set)
	SFLoginURL      string
	SFClientID      string
	SFClientSecret  string
	SFUsername      string
	SFPassword      string
	SFSecurityToken string
	SFAPIVersion    string

	// Google OAuth2
	GoogleClientID               string
	GoogleClientSecret           string
	GoogleRedirectURI            string
	GoogleIntegrationRedirectURI string

	// Authentication
	JWTSecret          string
	AllowedEmailDomain string
	DisableAuth        bool

	// Environment indicator (e.g. "production", "staging")
	AppEnv string

	// Swagger UI / OpenAPI spec host override. When set, replaces the
	// compile-time default of `localhost:8080` in the served spec so the
	// Swagger UI's "Try it out" buttons target the right environment.
	SwaggerHost    string
	SwaggerSchemes []string

	// Zendesk
	ZendeskSubdomain        string
	ZendeskEmail            string
	ZendeskAPIToken         string
	ZendeskAttachmentBucket string
	// ZendeskWebhookSecret is the shared HMAC secret used to verify
	// incoming Zendesk webhook deliveries. It is intentionally NOT validated
	// by ValidateZendesk: the polling sync binary doesn't need it, and when
	// it's missing the api binary's webhook handler returns 503 so operators
	// notice the misconfiguration without breaking startup.
	ZendeskWebhookSecret string

	// Asana
	AsanaToken                 string
	AsanaWorkspaceID           string
	AsanaProjectID             string
	AsanaGithubIssuesProjectID string

	// Gong
	GongAccessKey string
	GongSecretKey string

	// Vertex AI
	VertexProjectID string

	// OpenTelemetry
	OTELMetricsDisabled        bool
	OTELMetricsPort            string
	OTELHighCardinalityEnabled bool

	// Security
	CookieSecure       bool     // Set to true in production (HTTPS)
	CORSAllowedOrigins []string // Allowed CORS origins (empty = allow all - NOT recommended for production)
	RateLimitRPS       float64  // Rate limit requests per second per IP (0 = disabled)
	RateLimitBurst     int      // Rate limit burst size

	// Churn Risk Detection
	ChurnRiskEnabled  bool     // CHURN_RISK_ENABLED (default true)
	ChurnCompetitors  []string // CHURN_COMPETITORS (comma-separated)
	ChurnSoloProducts []string // CHURN_SOLO_PRODUCTS (comma-separated)

	// Slack
	SlackBotToken      string
	SlackSigningSecret string

	// Insights Backend
	InsightsBackend     string // "builtin" (default) or "kagent"
	KagentControllerURL string // kagent controller URL for A2A calls
	KagentAgentName     string // kagent agent name to invoke

	// Chat Backend (account details page)
	ChatBackend         string // "builtin" (default) or "kagent"
	ChatKagentAgentName string // kagent agent name for account chat

	// Reproduction MCP Server (optional - URL to remote MCP server via agentgateway)
	ReproductionMCPURL string

	// Account360 / Hivemind Web proxy (for territory and account list from hivemind)
	HivemindWebBaseURL string // e.g. https://hivemind.example.com or http://localhost:3000
	HivemindAPIKey     string // API key for x-api-key header when calling hivemind_web
}

// Load reads configuration from environment variables
func Load() (*Config, error) {
	// Load .env file if it exists (ignore error if not present)
	_ = godotenv.Load()

	// Build DATABASE_URL from individual components if not set directly
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = buildDatabaseURL()
	}
	if databaseURL == "" {
		// Fall back to default for local development
		databaseURL = "postgres://customer360:customer360@localhost:5433/customer360?sslmode=disable"
	}

	cfg := &Config{
		DatabaseURL:     databaseURL,
		SFOrgAlias:      getEnv("SF_ORG_ALIAS", ""),
		SFLoginURL:      getEnv("SF_LOGIN_URL", "https://login.salesforce.com"),
		SFClientID:      getEnv("SF_CLIENT_ID", ""),
		SFClientSecret:  getEnv("SF_CLIENT_SECRET", ""),
		SFUsername:      getEnv("SF_USERNAME", ""),
		SFPassword:      getEnv("SF_PASSWORD", ""),
		SFSecurityToken: getEnv("SF_SECURITY_TOKEN", ""),
		SFAPIVersion:    getEnv("SF_API_VERSION", "60.0"),

		// Google OAuth2
		GoogleClientID:               getEnv("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret:           getEnv("GOOGLE_CLIENT_SECRET", ""),
		GoogleRedirectURI:            getEnv("GOOGLE_REDIRECT_URI", "http://localhost:5174/login"),
		GoogleIntegrationRedirectURI: getEnv("GOOGLE_INTEGRATION_REDIRECT_URI", "http://localhost:5174/settings"),

		// Authentication
		JWTSecret:          getEnv("JWT_SECRET", ""),
		AllowedEmailDomain: getEnv("ALLOWED_EMAIL_DOMAIN", "solo.io"),
		DisableAuth:        getEnvBool("DISABLE_AUTH", false),

		// Environment
		AppEnv: getEnv("APP_ENV", ""),

		// Swagger
		SwaggerHost:    getEnv("SWAGGER_HOST", ""),
		SwaggerSchemes: getEnvList("SWAGGER_SCHEMES", nil),

		// Zendesk
		ZendeskSubdomain:        getEnv("ZENDESK_SUBDOMAIN", ""),
		ZendeskEmail:            getEnv("ZENDESK_EMAIL", ""),
		ZendeskAPIToken:         getEnv("ZENDESK_API_TOKEN", ""),
		ZendeskAttachmentBucket: getEnv("ZENDESK_ATTACHMENT_BUCKET", ""),
		ZendeskWebhookSecret:    getEnv("ZENDESK_WEBHOOK_SECRET_C360", ""),

		// Asana
		AsanaToken:                 getEnv("ASANA_TOKEN", ""),
		AsanaWorkspaceID:           getEnv("ASANA_WORKSPACE_ID", ""),
		AsanaProjectID:             getEnv("ASANA_PROJECT_ID", ""),
		AsanaGithubIssuesProjectID: getEnv("ASANA_GITHUB_ISSUES_PROJECT_ID", "1206681874205238"),

		// Gong
		GongAccessKey: getEnv("GONG_ACCESS_KEY", ""),
		GongSecretKey: getEnv("GONG_SECRET_KEY", ""),

		// Vertex AI
		VertexProjectID: getEnv("VERTEX_PROJECT_ID", "customer-success-386314"),

		// OpenTelemetry
		OTELMetricsDisabled:        getEnvBool("OTEL_METRICS_DISABLED", false),
		OTELMetricsPort:            getEnv("OTEL_METRICS_PORT", "9090"),
		OTELHighCardinalityEnabled: getEnvBool("OTEL_HIGH_CARDINALITY_ENABLED", false),

		// Security
		CookieSecure:       getEnvBool("COOKIE_SECURE", true), // Default to true (secure) for production safety
		CORSAllowedOrigins: getEnvList("CORS_ALLOWED_ORIGINS", nil),
		RateLimitRPS:       getEnvFloat("RATE_LIMIT_RPS", 100), // 100 requests per second per IP
		RateLimitBurst:     getEnvInt("RATE_LIMIT_BURST", 200), // Burst of 200 requests

		// Churn Risk Detection
		ChurnRiskEnabled: getEnvBool("CHURN_RISK_ENABLED", true),
		ChurnCompetitors: getEnvList("CHURN_COMPETITORS", []string{
			"AWS API Gateway", "VPC Lattice", "Kong", "Mulesoft", "Apigee",
			"Nginx", "Traefik", "Ambassador", "Linkerd", "Istio",
		}),
		ChurnSoloProducts: getEnvList("CHURN_SOLO_PRODUCTS", []string{
			"Gloo Gateway", "Gloo Mesh", "Gloo Edge", "Agent Gateway", "kgateway", "Gloo Platform",
		}),

		// Slack
		SlackBotToken:      getEnv("SLACK_BOT_TOKEN", ""),
		SlackSigningSecret: getEnv("SLACK_SIGNING_SECRET", ""),

		// Insights Backend
		InsightsBackend:     getEnv("INSIGHTS_BACKEND", "builtin"),
		KagentControllerURL: getEnv("KAGENT_CONTROLLER_URL", "http://kagent-controller.kagent:8083"),
		KagentAgentName:     getEnv("KAGENT_AGENT_NAME", "account-details-agent"),

		// Chat Backend (account details page)
		ChatBackend:         getEnv("CHAT_BACKEND", "builtin"),
		ChatKagentAgentName: getEnv("CHAT_KAGENT_AGENT_NAME", "account-details-agent"),

		// Reproduction MCP Server
		ReproductionMCPURL: getEnv("REPRODUCTION_MCP_URL", ""),

		// Account360 / Hivemind Web proxy (HIVEMIND_BASE_URL fallback for existing .env)
		HivemindWebBaseURL: getEnvFirst("", "HIVEMIND_WEB_API_BASE_URL", "HIVEMIND_BASE_URL"),
		HivemindAPIKey:     getEnv("HIVEMIND_API_KEY", ""),
	}

	return cfg, nil
}

// UseSalesforceCLI returns true if SF CLI org alias is configured
func (c *Config) UseSalesforceCLI() bool {
	return c.SFOrgAlias != ""
}

// Validate checks that required Salesforce configuration is present.
// Supports two authentication modes:
// 1. Client Credentials Flow: requires only SF_CLIENT_ID and SF_CLIENT_SECRET
// 2. Password Flow: requires SF_CLIENT_ID, SF_CLIENT_SECRET, SF_USERNAME, and SF_PASSWORD
func (c *Config) ValidateSalesforce() error {
	if c.SFClientID == "" {
		return fmt.Errorf("SF_CLIENT_ID is required")
	}
	if c.SFClientSecret == "" {
		return fmt.Errorf("SF_CLIENT_SECRET is required")
	}
	// If username is provided, password is also required (password flow)
	// If username is empty, client_credentials flow will be used
	if c.SFUsername != "" && c.SFPassword == "" {
		return fmt.Errorf("SF_PASSWORD is required when SF_USERNAME is set")
	}
	return nil
}

// ValidateZendesk checks that required Zendesk configuration is present
func (c *Config) ValidateZendesk() error {
	if c.ZendeskSubdomain == "" {
		return fmt.Errorf("ZENDESK_SUBDOMAIN is required")
	}
	if c.ZendeskEmail == "" {
		return fmt.Errorf("ZENDESK_EMAIL is required")
	}
	if c.ZendeskAPIToken == "" {
		return fmt.Errorf("ZENDESK_API_TOKEN is required")
	}
	return nil
}

// ZendeskConfigured returns true if Zendesk credentials are configured
func (c *Config) ZendeskConfigured() bool {
	return c.ZendeskSubdomain != "" && c.ZendeskEmail != "" && c.ZendeskAPIToken != ""
}

// ValidateAsana checks that required Asana configuration is present
func (c *Config) ValidateAsana() error {
	if c.AsanaToken == "" {
		return fmt.Errorf("ASANA_TOKEN is required")
	}
	if c.AsanaWorkspaceID == "" {
		return fmt.Errorf("ASANA_WORKSPACE_ID is required")
	}
	if c.AsanaProjectID == "" {
		return fmt.Errorf("ASANA_PROJECT_ID is required")
	}
	return nil
}

// AsanaConfigured returns true if Asana credentials are configured
func (c *Config) AsanaConfigured() bool {
	return c.AsanaToken != "" && c.AsanaWorkspaceID != "" && c.AsanaProjectID != ""
}

// ValidateGong checks that required Gong configuration is present
func (c *Config) ValidateGong() error {
	if c.GongAccessKey == "" {
		return fmt.Errorf("GONG_ACCESS_KEY is required")
	}
	if c.GongSecretKey == "" {
		return fmt.Errorf("GONG_SECRET_KEY is required")
	}
	return nil
}

// GongConfigured returns true if Gong credentials are configured
func (c *Config) GongConfigured() bool {
	return c.GongAccessKey != "" && c.GongSecretKey != ""
}

// ValidateSlack checks that required Slack configuration is present
func (c *Config) ValidateSlack() error {
	if c.SlackBotToken == "" {
		return fmt.Errorf("SLACK_BOT_TOKEN is required")
	}
	if c.SlackSigningSecret == "" {
		return fmt.Errorf("SLACK_SIGNING_SECRET is required")
	}
	return nil
}

// SlackConfigured returns true if Slack signing secret is configured (minimum for webhook verification)
func (c *Config) SlackConfigured() bool {
	return c.SlackSigningSecret != ""
}

// UseKagentInsights returns true if the insights backend is set to kagent
func (c *Config) UseKagentInsights() bool {
	return c.InsightsBackend == "kagent"
}

// UseKagentChat returns true if the chat backend is set to kagent
func (c *Config) UseKagentChat() bool {
	return c.ChatBackend == "kagent"
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvFirst returns the first non-empty env value from key1 or key2, or defaultVal.
func getEnvFirst(defaultVal, key1, key2 string) string {
	if v := os.Getenv(key1); v != "" {
		return v
	}
	if v := os.Getenv(key2); v != "" {
		return v
	}
	return defaultVal
}

func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		return value == "true" || value == "1"
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if i, err := strconv.Atoi(value); err == nil {
			return i
		}
	}
	return defaultValue
}

func getEnvFloat(key string, defaultValue float64) float64 {
	if value := os.Getenv(key); value != "" {
		if f, err := strconv.ParseFloat(value, 64); err == nil {
			return f
		}
	}
	return defaultValue
}

func getEnvList(key string, defaultValue []string) []string {
	if value := os.Getenv(key); value != "" {
		parts := strings.Split(value, ",")
		result := make([]string, 0, len(parts))
		for _, p := range parts {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				result = append(result, trimmed)
			}
		}
		if len(result) > 0 {
			return result
		}
	}
	return defaultValue
}

// buildDatabaseURL constructs a PostgreSQL connection URL from individual
// environment variables (DB_HOST, DB_PORT, DB_NAME, DB_USER, DB_PASSWORD).
// Returns empty string if required components are missing.
func buildDatabaseURL() string {
	host := os.Getenv("DB_HOST")
	port := os.Getenv("DB_PORT")
	name := os.Getenv("DB_NAME")
	user := os.Getenv("DB_USER")
	password := os.Getenv("DB_PASSWORD")

	// Require at least host and name
	if host == "" || name == "" {
		return ""
	}

	// Default port
	if port == "" {
		port = "5432"
	}

	// Default user
	if user == "" {
		user = "postgres"
	}

	// Build URL
	sslMode := os.Getenv("DB_SSLMODE")
	if sslMode == "" {
		sslMode = "require" // Default to secure in production
	}

	if password != "" {
		return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
			user, password, host, port, name, sslMode)
	}
	return fmt.Sprintf("postgres://%s@%s:%s/%s?sslmode=%s",
		user, host, port, name, sslMode)
}
