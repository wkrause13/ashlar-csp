package otel

import (
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestRuntimeMetricsVerification verifies that runtime metrics are actually being emitted
func TestRuntimeMetricsVerification(t *testing.T) {
	resetForTesting()
	// Initialize OTEL
	cleanup, err := Init("test-service", ":9090")
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	defer cleanup(context.Background())

	// Get the handler
	handler := GetMetricsHandler()
	if handler == nil {
		t.Fatal("GetMetricsHandler returned nil")
	}

	// Make a test request to get metrics output
	req := httptest.NewRequest("GET", "/metrics", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	resp := w.Result()
	bodyBytes, _ := io.ReadAll(resp.Body)
	body := string(bodyBytes)

	// Check for runtime-specific metrics
	// Note: OpenTelemetry runtime instrumentation uses 'go_' prefix for metrics
	runtimeMetrics := []string{
		"go_goroutine", // goroutine count
		"go_memstats",  // memory stats
		"go_gc",        // GC stats
		"go_threads",   // thread count
	}

	foundAny := false
	foundMetrics := []string{}
	for _, metric := range runtimeMetrics {
		if strings.Contains(body, metric) {
			t.Logf("Found runtime metric: %s", metric)
			foundAny = true
			foundMetrics = append(foundMetrics, metric)
		}
	}

	if !foundAny {
		t.Errorf("No runtime metrics found in output. Output preview (first 500 chars):\n%s", body[:min(500, len(body))])
	} else {
		t.Logf("Successfully verified runtime metrics: %v", foundMetrics)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
