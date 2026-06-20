package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2/google"
)

const (
	// EmbeddingModel is the Gemini embedding model
	EmbeddingModel = "gemini-embedding-001"
	// EmbeddingDimensions is the output dimension for embeddings
	EmbeddingDimensions = 1536
	// DefaultLocation is the GCP region for Vertex AI
	DefaultLocation = "us-central1"
)

// EmbeddingClient interfaces with Vertex AI for text embeddings
type EmbeddingClient struct {
	projectID  string
	location   string
	httpClient *http.Client
}

// NewEmbeddingClient creates a new Vertex AI embedding client
// Uses Application Default Credentials for authentication
func NewEmbeddingClient(ctx context.Context, projectID string) (*EmbeddingClient, error) {
	// Create HTTP client with ADC
	client, err := google.DefaultClient(ctx, "https://www.googleapis.com/auth/cloud-platform")
	if err != nil {
		return nil, fmt.Errorf("creating authenticated client: %w", err)
	}

	return &EmbeddingClient{
		projectID:  projectID,
		location:   DefaultLocation,
		httpClient: client,
	}, nil
}

// vertexRequest is the request format for Vertex AI predict endpoint
type vertexRequest struct {
	Instances  []vertexInstance `json:"instances"`
	Parameters vertexParameters `json:"parameters"`
}

type vertexInstance struct {
	Content string `json:"content"`
}

type vertexParameters struct {
	OutputDimensionality int `json:"outputDimensionality"`
}

// vertexResponse is the response format from Vertex AI
type vertexResponse struct {
	Predictions []vertexPrediction `json:"predictions"`
	Error       *vertexError       `json:"error,omitempty"`
}

type vertexPrediction struct {
	Embeddings vertexEmbedding `json:"embeddings"`
}

type vertexEmbedding struct {
	Values     []float32        `json:"values"`
	Statistics vertexStatistics `json:"statistics"`
}

type vertexStatistics struct {
	TokenCount int  `json:"token_count"`
	Truncated  bool `json:"truncated"`
}

type vertexError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Status  string `json:"status"`
}

// EmbeddingResult contains the embedding and metadata
type EmbeddingResult struct {
	Embedding  []float32
	TokenCount int
	Truncated  bool
}

// Embed generates an embedding for the given text
func (c *EmbeddingClient) Embed(ctx context.Context, text string) (*EmbeddingResult, error) {
	endpoint := fmt.Sprintf(
		"https://%s-aiplatform.googleapis.com/v1/projects/%s/locations/%s/publishers/google/models/%s:predict",
		c.location, c.projectID, c.location, EmbeddingModel,
	)

	reqBody := vertexRequest{
		Instances: []vertexInstance{
			{Content: text},
		},
		Parameters: vertexParameters{
			OutputDimensionality: EmbeddingDimensions,
		},
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshaling request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(jsonBody))
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sending request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var vertexResp vertexResponse
	if err := json.Unmarshal(body, &vertexResp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	if vertexResp.Error != nil {
		return nil, fmt.Errorf("API error: %s (code %d)", vertexResp.Error.Message, vertexResp.Error.Code)
	}

	if len(vertexResp.Predictions) == 0 {
		return nil, fmt.Errorf("no predictions in response")
	}

	embedding := vertexResp.Predictions[0].Embeddings.Values
	stats := vertexResp.Predictions[0].Embeddings.Statistics

	// Normalize the embedding (L2 normalization)
	// 1536-dim embeddings from Gemini are NOT pre-normalized
	normalized := normalizeL2(embedding)

	return &EmbeddingResult{
		Embedding:  normalized,
		TokenCount: stats.TokenCount,
		Truncated:  stats.Truncated,
	}, nil
}

// normalizeL2 applies L2 normalization to a vector
func normalizeL2(v []float32) []float32 {
	var sum float64
	for _, val := range v {
		sum += float64(val) * float64(val)
	}

	norm := math.Sqrt(sum)
	if norm == 0 {
		return v
	}

	result := make([]float32, len(v))
	for i, val := range v {
		result[i] = float32(float64(val) / norm)
	}
	return result
}

// RetryableEmbeddingClient wraps EmbeddingClient with retry logic
type RetryableEmbeddingClient struct {
	client      *EmbeddingClient
	maxRetries  int
	initialWait time.Duration
}

// NewRetryableEmbeddingClient creates a client with retry logic
func NewRetryableEmbeddingClient(ctx context.Context, projectID string) (*RetryableEmbeddingClient, error) {
	client, err := NewEmbeddingClient(ctx, projectID)
	if err != nil {
		return nil, err
	}

	return &RetryableEmbeddingClient{
		client:      client,
		maxRetries:  3,
		initialWait: 500 * time.Millisecond,
	}, nil
}

// Embed generates an embedding with automatic retries
func (r *RetryableEmbeddingClient) Embed(ctx context.Context, text string) (*EmbeddingResult, error) {
	var lastErr error
	wait := r.initialWait

	for attempt := 0; attempt < r.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
			wait *= 2 // Exponential backoff
		}

		result, err := r.client.Embed(ctx, text)
		if err == nil {
			return result, nil
		}

		lastErr = err

		// Check if error is retryable (rate limit, server error)
		if !isRetryableEmbeddingError(err) {
			return nil, err
		}
	}

	return nil, fmt.Errorf("max retries exceeded: %w", lastErr)
}

// isRetryableEmbeddingError checks if an error should trigger a retry
func isRetryableEmbeddingError(err error) bool {
	errStr := strings.ToLower(err.Error())
	retryablePatterns := []string{
		"429", "500", "502", "503", "504",
		"rate limit", "quota", "throttl",
		"connection", "timeout", "unavailable",
	}
	for _, pattern := range retryablePatterns {
		if strings.Contains(errStr, pattern) {
			return true
		}
	}
	return false
}
