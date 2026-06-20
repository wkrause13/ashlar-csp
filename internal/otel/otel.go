// Package otel provides OpenTelemetry metrics instrumentation for Customer360 services.
//
// This package centralizes metrics collection, ensuring consistent metric naming
// and labeling across services (API, AI worker). Metrics are exported via
// Prometheus for scraping by observability platforms.
//
// Initialization:
//
//	otel.Init(serviceName, metricsPort) // Set up Prometheus exporter
//	otel.InitMetrics(ctx)                // Initialize metric instruments
//	otel.InitRuntime()                   // Enable Go runtime metrics
//
// The metrics endpoint is served via:
//
//	otel.StartMetricsServer(":9090")     // Starts HTTP server (blocks)
//
// Environment variables:
//   - OTEL_METRICS_DISABLED:             Set to "true" to disable metrics
//   - OTEL_HIGH_CARDINALITY_ENABLED:     Set to "true" to enable high-cardinality labels
//   - OTEL_SERVICE_VERSION:              Service version for resource attributes
//
// Usage example:
//
//	cleanup, err := otel.Init("my-service", ":9090")
//	if err != nil { log.Fatal(err) }
//	go otel.StartMetricsServer(":9090")
//	defer cleanup(context.Background())
//
//	// Record metrics
//	otel.RecordAIJob("embedding", "success", time.Second)
package otel

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
)

var (
	// meter is the OpenTelemetry meter for creating metric instruments
	meter metric.Meter
	// metricsHandler is the HTTP handler for /metrics endpoint
	metricsHandler http.Handler
	// cleanupFunc is the shutdown function for the meter provider
	cleanupFunc     func(context.Context) error
	enabled         bool
	highCardinality bool

	// initOnce ensures Init() is only called once
	initOnce sync.Once
	// initialized tracks whether Init() has been called
	initialized bool
)

// Init initializes OpenTelemetry metrics with Prometheus exporter.
//
// The serviceName parameter identifies this service in metrics output and should match
// the service.name resource attribute. The metricsPort is used for logging purposes
// to document where metrics will be exposed.
//
// Metrics can be disabled by setting the OTEL_METRICS_DISABLED environment variable
// to "true", in which case a no-op meter is returned and the cleanup function does
// nothing.
//
// Returns a cleanup function that must be called during graceful shutdown to flush
// any buffered metrics. This function is safe to call when metrics are disabled.
// If Init() is called multiple times, subsequent calls will return an error.
func Init(serviceName string, metricsPort string) (func(context.Context) error, error) {
	var initErr error
	var cleanup func(context.Context) error

	initOnce.Do(func() {
		defer func() { initialized = true }()

		// Check if metrics are disabled
		if os.Getenv("OTEL_METRICS_DISABLED") == "true" {
			slog.Info("metrics disabled via OTEL_METRICS_DISABLED")
			meter = noop.NewMeterProvider().Meter(serviceName)
			enabled = false
			cleanup = func(ctx context.Context) error { return nil }
			return
		}

		// Check for high cardinality mode
		highCardinality = os.Getenv("OTEL_HIGH_CARDINALITY_ENABLED") == "true"

		// Create Prometheus exporter
		exporter, err := prometheus.New()
		if err != nil {
			initErr = fmt.Errorf("creating prometheus exporter: %w", err)
			return
		}

		// Create meter provider with resource attributes
		provider := sdkmetric.NewMeterProvider(
			sdkmetric.WithResource(otelResource(serviceName)),
			sdkmetric.WithReader(exporter),
		)

		meter = provider.Meter(serviceName)
		// The exporter registers itself with the default Prometheus registry,
		// so we use promhttp.Handler() to serve all registered metrics
		metricsHandler = promhttp.Handler()
		enabled = true
		cleanupFunc = provider.Shutdown
		cleanup = provider.Shutdown

		slog.Info("metrics initialized", "service", serviceName, "port", metricsPort)

		// Start runtime instrumentation
		if err := InitRuntime(); err != nil {
			slog.Warn("failed to start runtime instrumentation", "error", err)
			// Don't fail - continue without runtime metrics
		}

		// Initialize metric instruments
		if err := InitMetrics(context.Background()); err != nil {
			slog.Warn("failed to initialize metric instruments", "error", err)
			// Don't fail - continue without custom metrics
		}
	})

	if initErr != nil {
		return nil, initErr
	}

	// If this is a subsequent call, return an error
	if initialized && cleanup == nil {
		// First call is still in progress or failed
		return nil, fmt.Errorf("metrics initialization already in progress")
	}
	if cleanup == nil && enabled {
		// This shouldn't happen, but handle it
		return nil, fmt.Errorf("metrics initialization failed")
	}

	// Subsequent call after successful initialization
	if initialized && cleanup != nil {
		return cleanup, nil
	}

	return cleanup, nil
}

// otelResource creates a resource with service attributes.
func otelResource(serviceName string) *resource.Resource {
	return resource.NewWithAttributes(
		"", // empty schema URL
		attribute.String("service.name", serviceName),
		attribute.String("service.version", getEnv("OTEL_SERVICE_VERSION", "dev")),
	)
}

// GetMetricsHandler returns the HTTP handler for /metrics endpoint.
// Returns nil if metrics are not enabled.
func GetMetricsHandler() http.Handler {
	if !enabled {
		return nil
	}
	return metricsHandler
}

// IsEnabled returns true if metrics are enabled.
func IsEnabled() bool {
	return enabled
}

// HighCardinalityEnabled returns true if high cardinality labels should be included.
func HighCardinalityEnabled() bool {
	return highCardinality
}

// getEnv reads an environment variable or returns a default value.
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// InitRuntime starts Go runtime metrics collection.
// Call this after Init() if metrics are enabled.
func InitRuntime() error {
	if !enabled {
		return nil
	}

	err := runtime.Start(runtime.WithMinimumReadMemStatsInterval(time.Second))
	if err != nil {
		return fmt.Errorf("starting runtime instrumentation: %w", err)
	}

	slog.Info("runtime metrics enabled")
	return nil
}

// resetForTesting clears all package-level state for test isolation.
// This should only be called from tests.
func resetForTesting() {
	initOnce = sync.Once{}
	initialized = false
	meter = nil
	metricsHandler = nil
	cleanupFunc = nil
	enabled = false
	highCardinality = false
}
