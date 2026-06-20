//go:build e2e
// +build e2e

package otel

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestMetricsE2E(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping E2E test in short mode")
	}

	resetForTesting()
	cleanup, err := Init("e2e-test-service", ":9091")
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	defer cleanup(context.Background())

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- StartMetricsServer(":9091")
	}()

	time.Sleep(200 * time.Millisecond)

	RecordAIJob("embedding", "success", 100*time.Millisecond)
	RecordAIJob("embedding", "failed", 50*time.Millisecond)
	ObserveQueueDepth("embedding", 42)

	time.Sleep(100 * time.Millisecond)

	resp, err := http.Get("http://localhost:9091/metrics")
	if err != nil {
		t.Fatalf("failed to fetch metrics: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed to read response: %v", err)
	}

	metricsOutput := string(body)

	expectedMetrics := []string{
		"go_gc_duration_seconds_count",
		"go_goroutines",
		"go_memstats_heap_alloc_bytes",
		"customer360_ai_job_processed",
		"customer360_ai_job_processing_duration",
	}

	for _, expected := range expectedMetrics {
		if !strings.Contains(metricsOutput, expected) {
			t.Errorf("expected metric %q not found in output", expected)
		}
	}

	if !strings.Contains(metricsOutput, `job_type="embedding"`) {
		t.Error("expected job_type label not found")
	}
	if !strings.Contains(metricsOutput, `status="success"`) {
		t.Error("expected status label not found")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := ShutdownMetricsServer(ctx); err != nil {
		t.Errorf("ShutdownMetricsServer() error = %v", err)
	}

	select {
	case err := <-serverErr:
		if err != nil && err != http.ErrServerClosed {
			t.Errorf("server error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Error("server did not stop within timeout")
	}
}
