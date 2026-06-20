package otel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestStartMetricsServer(t *testing.T) {
	t.Run("server starts and serves metrics", func(t *testing.T) {
		resetForTesting()
		cleanup, err := Init("test-service", ":0") // Use :0 for random port
		if err != nil {
			t.Fatalf("Init() error = %v", err)
		}
		defer cleanup(context.Background())

		done := make(chan error)
		go func() {
			done <- StartMetricsServer(":0")
		}()

		// Give server time to start
		time.Sleep(100 * time.Millisecond)

		// We can't easily test without knowing the port,
		// but we can test that the handler works
		handler := GetMetricsHandler()
		if handler == nil {
			t.Fatal("GetMetricsHandler returned nil")
		}

		req := httptest.NewRequest("GET", "/metrics", nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", w.Code)
		}

		body := w.Body.String()
		if body == "" {
			t.Error("metrics response is empty")
		}

		// Cancel context to stop server
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
		defer cancel()
		<-ctx.Done()
	})

	t.Run("metrics disabled returns error", func(t *testing.T) {
		resetForTesting()
		// Set env var to disable
		os.Setenv("OTEL_METRICS_DISABLED", "true")
		defer os.Setenv("OTEL_METRICS_DISABLED", "")

		cleanup, err := Init("test-service-disabled", ":0")
		if err != nil {
			t.Fatalf("Init() with disabled metrics error = %v", err)
		}
		defer cleanup(context.Background())

		err = StartMetricsServer(":0")
		if err == nil {
			t.Error("expected error when metrics disabled, got nil")
		}
		if err != nil && err.Error() != "metrics not enabled" {
			t.Errorf("expected 'metrics not enabled' error, got %v", err)
		}
	})
}
