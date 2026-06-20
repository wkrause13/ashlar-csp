package mcp

import (
	"context"
	"fmt"

	"github.com/joho/godotenv"

	"github.com/solo-io/customer360/internal/ai"
	"github.com/solo-io/customer360/internal/config"
)

// NewEmbeddingClient creates a new embedding client for semantic search
// It uses the VERTEX_PROJECT_ID from environment or config
func NewEmbeddingClient(ctx context.Context) (*ai.RetryableEmbeddingClient, error) {
	// Load .env file if present
	_ = godotenv.Load()

	// Load config to get project ID
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}

	return NewEmbeddingClientWithProjectID(ctx, cfg.VertexProjectID)
}

// NewEmbeddingClientWithProjectID creates a new embedding client with a specific project ID
func NewEmbeddingClientWithProjectID(ctx context.Context, projectID string) (*ai.RetryableEmbeddingClient, error) {
	if projectID == "" {
		return nil, fmt.Errorf("VERTEX_PROJECT_ID is required")
	}

	client, err := ai.NewRetryableEmbeddingClient(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("creating embedding client: %w", err)
	}

	return client, nil
}

// EmbeddingHealth represents the health status of the embedding service
type EmbeddingHealth struct {
	Available bool   `json:"available"`
	ProjectID string `json:"projectId"`
	Error     string `json:"error,omitempty"`
}

// CheckEmbeddingHealth performs a health check on the embedding service
// Note: This doesn't actually call the API, just verifies the client is configured
func CheckEmbeddingHealth(client EmbeddingService, projectID string) *EmbeddingHealth {
	health := &EmbeddingHealth{
		ProjectID: projectID,
	}

	if client == nil {
		health.Error = "embedding client is nil"
		return health
	}

	health.Available = true
	return health
}
