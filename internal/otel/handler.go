package otel

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

var (
	metricsServer *http.Server
)

// StartMetricsServer starts the metrics HTTP server on the specified port.
// This blocks until the server is stopped. Use in a goroutine.
// Returns an error if the server fails to start.
func StartMetricsServer(addr string) error {
	handler := GetMetricsHandler()
	if handler == nil {
		return fmt.Errorf("metrics not enabled")
	}

	metricsServer = &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	// Start listener
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to start metrics server: %w", err)
	}

	slog.Info("metrics server listening", "addr", listener.Addr().String())

	// Run server (this blocks)
	if err := metricsServer.Serve(listener); err != nil && err != http.ErrServerClosed {
		return err
	}

	return nil
}

// ShutdownMetricsServer gracefully shuts down the metrics server.
// It first shuts down the HTTP server (rejecting new requests, draining existing),
// then shuts down the meter provider to flush any remaining metrics.
// The context controls the shutdown timeout.
func ShutdownMetricsServer(ctx context.Context) error {
	var errs []error

	// First shutdown HTTP server
	if metricsServer != nil {
		if err := metricsServer.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("metrics server shutdown: %w", err))
		}
	}
	// Always attempt meter provider cleanup, even if HTTP shutdown failed
	if cleanupFunc != nil {
		if err := cleanupFunc(ctx); err != nil {
			errs = append(errs, fmt.Errorf("meter provider cleanup: %w", err))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("shutdown errors: %v", errs)
	}
	return nil
}
