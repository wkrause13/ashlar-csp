package otel

import (
	"context"
	"testing"
)

func TestInit(t *testing.T) {
	tests := []struct {
		name        string
		serviceName string
		metricsPort string
		wantEnabled bool
	}{
		{
			name:        "basic initialization",
			serviceName: "test-service",
			metricsPort: ":9090",
			wantEnabled: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetForTesting()
			cleanup, err := Init(tt.serviceName, tt.metricsPort)
			if err != nil {
				t.Fatalf("Init() error = %v", err)
			}
			if cleanup == nil {
				t.Fatal("Init() cleanup is nil")
			}

			// Verify metrics endpoint is accessible
			if tt.wantEnabled {
				if metricsHandler == nil {
					t.Error("metricsHandler not set")
				}
			}

			// Cleanup
			if cleanup != nil {
				if err := cleanup(context.Background()); err != nil {
					t.Errorf("cleanup failed: %v", err)
				}
			}
		})
	}
}
