package mcp

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/solo-io/customer360/internal/config"
	"github.com/solo-io/customer360/internal/db"
)

// DefaultPoolConfig returns the default pgxpool configuration
// optimized for MCP server workloads
func DefaultPoolConfig() *pgxpool.Config {
	cfg, _ := pgxpool.ParseConfig("")
	cfg.MaxConns = 10 // Match concurrent request target (SC-005)
	cfg.MinConns = 2  // Warm pool for latency
	cfg.MaxConnIdleTime = 30 * time.Minute
	cfg.MaxConnLifetime = 1 * time.Hour
	cfg.HealthCheckPeriod = 30 * time.Second
	return cfg
}

// NewDatabasePool creates a new pgxpool connection pool for the MCP server
// It uses the DATABASE_URL from environment or config
func NewDatabasePool(ctx context.Context) (*pgxpool.Pool, error) {
	// Load .env file if present
	_ = godotenv.Load()

	// Load config to get database URL
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}

	return NewDatabasePoolWithURL(ctx, cfg.DatabaseURL)
}

// NewDatabasePoolWithURL creates a new pgxpool connection pool with a specific URL
func NewDatabasePoolWithURL(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	if databaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}

	// Parse the URL and apply default config
	poolCfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parsing database URL: %w", err)
	}

	// Apply optimized settings
	poolCfg.MaxConns = 10
	poolCfg.MinConns = 2
	poolCfg.MaxConnIdleTime = 30 * time.Minute
	poolCfg.MaxConnLifetime = 1 * time.Hour
	poolCfg.HealthCheckPeriod = 30 * time.Second

	// Create the pool
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("creating connection pool: %w", err)
	}

	// Verify connectivity
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connecting to database: %w", err)
	}

	return pool, nil
}

// NewQueries creates a new db.Querier from a connection pool
func NewQueries(pool *pgxpool.Pool) db.Querier {
	return db.New(pool)
}

// DBHealth represents the health status of the database connection
type DBHealth struct {
	Connected   bool          `json:"connected"`
	Latency     time.Duration `json:"latency"`
	ActiveConns int32         `json:"activeConns"`
	IdleConns   int32         `json:"idleConns"`
	TotalConns  int32         `json:"totalConns"`
	Error       string        `json:"error,omitempty"`
}

// CheckHealth performs a health check on the database connection
func CheckHealth(ctx context.Context, pool *pgxpool.Pool) *DBHealth {
	health := &DBHealth{}

	if pool == nil {
		health.Error = "pool is nil"
		return health
	}

	// Get pool stats
	stats := pool.Stat()
	health.ActiveConns = stats.AcquiredConns()
	health.IdleConns = stats.IdleConns()
	health.TotalConns = stats.TotalConns()

	// Measure ping latency
	start := time.Now()
	err := pool.Ping(ctx)
	health.Latency = time.Since(start)

	if err != nil {
		health.Error = err.Error()
		return health
	}

	health.Connected = true
	return health
}
