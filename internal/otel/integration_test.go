package otel

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestMetricsHandlerIntegration tests that the handler actually works end-to-end
func TestMetricsHandlerIntegration(t *testing.T) {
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

	// Make a test request
	req := httptest.NewRequest("GET", "/metrics", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	resp := w.Result()
	body, _ := io.ReadAll(resp.Body)

	// Verify response
	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType != "text/plain; version=0.0.4; charset=utf-8" {
		t.Logf("Warning: Unexpected Content-Type: %s", contentType)
	}

	if len(body) == 0 {
		t.Error("Response body is empty")
	}

	t.Logf("Success! Status: %d, Body length: %d bytes", resp.StatusCode, len(body))
}
