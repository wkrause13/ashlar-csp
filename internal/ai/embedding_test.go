package ai

import (
	"math"
	"testing"
)

func TestNormalizeL2(t *testing.T) {
	tests := []struct {
		name  string
		input []float32
		check func(*testing.T, []float32)
	}{
		{
			name:  "simple vector [3, 4]",
			input: []float32{3, 4},
			check: func(t *testing.T, result []float32) {
				// L2 norm of [3, 4] is sqrt(9+16) = 5
				// Normalized should be [3/5, 4/5] = [0.6, 0.8]
				if len(result) != 2 {
					t.Fatalf("expected length 2, got %d", len(result))
				}
				// Check L2 norm is 1
				var sum float64
				for _, v := range result {
					sum += float64(v) * float64(v)
				}
				norm := math.Sqrt(sum)
				if norm > 1.0001 || norm < 0.9999 {
					t.Errorf("L2 norm should be 1, got %f", norm)
				}
				if result[0] < 0.59 || result[0] > 0.61 {
					t.Errorf("result[0] should be ~0.6, got %f", result[0])
				}
				if result[1] < 0.79 || result[1] > 0.81 {
					t.Errorf("result[1] should be ~0.8, got %f", result[1])
				}
			},
		},
		{
			name:  "zero vector returns same",
			input: []float32{0, 0, 0},
			check: func(t *testing.T, result []float32) {
				if len(result) != 3 {
					t.Fatalf("expected length 3, got %d", len(result))
				}
				if result[0] != 0 || result[1] != 0 || result[2] != 0 {
					t.Errorf("zero vector should return unchanged, got %v", result)
				}
			},
		},
		{
			name:  "single element vector",
			input: []float32{5},
			check: func(t *testing.T, result []float32) {
				if len(result) != 1 {
					t.Fatalf("expected length 1, got %d", len(result))
				}
				// Normalized single element should be 1
				if result[0] < 0.99 || result[0] > 1.01 {
					t.Errorf("single element should normalize to 1, got %f", result[0])
				}
			},
		},
		{
			name:  "negative values",
			input: []float32{-3, -4},
			check: func(t *testing.T, result []float32) {
				var sum float64
				for _, v := range result {
					sum += float64(v) * float64(v)
				}
				norm := math.Sqrt(sum)
				if norm > 1.0001 || norm < 0.9999 {
					t.Errorf("L2 norm should be 1, got %f", norm)
				}
				// First element should be negative
				if result[0] > 0 {
					t.Errorf("negative input should stay negative, got %f", result[0])
				}
			},
		},
		{
			name:  "mixed positive and negative",
			input: []float32{1, -2, 2},
			check: func(t *testing.T, result []float32) {
				if len(result) != 3 {
					t.Fatalf("expected length 3, got %d", len(result))
				}
				// Check L2 norm is 1
				var sum float64
				for _, v := range result {
					sum += float64(v) * float64(v)
				}
				norm := math.Sqrt(sum)
				if norm > 1.0001 || norm < 0.9999 {
					t.Errorf("L2 norm should be 1, got %f", norm)
				}
			},
		},
		{
			name:  "empty vector",
			input: []float32{},
			check: func(t *testing.T, result []float32) {
				if len(result) != 0 {
					t.Errorf("empty vector should return empty, got %v", result)
				}
			},
		},
		{
			name:  "larger vector",
			input: []float32{1, 2, 3, 4, 5},
			check: func(t *testing.T, result []float32) {
				if len(result) != 5 {
					t.Fatalf("expected length 5, got %d", len(result))
				}
				// Check L2 norm is 1
				var sum float64
				for _, v := range result {
					sum += float64(v) * float64(v)
				}
				norm := math.Sqrt(sum)
				if norm > 1.0001 || norm < 0.9999 {
					t.Errorf("L2 norm should be 1, got %f", norm)
				}
			},
		},
		{
			name:  "very small values",
			input: []float32{0.001, 0.001},
			check: func(t *testing.T, result []float32) {
				// Check L2 norm is 1
				var sum float64
				for _, v := range result {
					sum += float64(v) * float64(v)
				}
				norm := math.Sqrt(sum)
				if norm > 1.0001 || norm < 0.9999 {
					t.Errorf("L2 norm should be 1, got %f", norm)
				}
				// Both values should be equal
				if result[0] != result[1] {
					t.Errorf("equal inputs should produce equal outputs, got %f and %f", result[0], result[1])
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := normalizeL2(tt.input)
			if tt.check != nil {
				tt.check(t, result)
			}
		})
	}
}

func TestIsRetryableEmbeddingError(t *testing.T) {
	tests := []struct {
		name string
		err  string
		want bool
	}{
		{
			name: "rate limit error",
			err:  "rate limit exceeded",
			want: true,
		},
		{
			name: "429 status",
			err:  "API returned 429",
			want: true,
		},
		{
			name: "500 status",
			err:  "server error 500",
			want: true,
		},
		{
			name: "502 status",
			err:  "bad gateway 502",
			want: true,
		},
		{
			name: "503 status",
			err:  "service unavailable 503",
			want: true,
		},
		{
			name: "504 status",
			err:  "gateway timeout 504",
			want: true,
		},
		{
			name: "quota exceeded",
			err:  "quota exceeded for project",
			want: true,
		},
		{
			name: "throttled",
			err:  "request throttled",
			want: true,
		},
		{
			name: "connection error",
			err:  "connection refused",
			want: true,
		},
		{
			name: "timeout error",
			err:  "request timeout",
			want: true,
		},
		{
			name: "unavailable error",
			err:  "service unavailable",
			want: true,
		},
		{
			name: "non-retryable 400 error",
			err:  "bad request 400",
			want: false,
		},
		{
			name: "non-retryable 401 error",
			err:  "unauthorized 401",
			want: false,
		},
		{
			name: "non-retryable 403 error",
			err:  "forbidden 403",
			want: false,
		},
		{
			name: "non-retryable 404 error",
			err:  "not found 404",
			want: false,
		},
		{
			name: "generic error",
			err:  "some random error",
			want: false,
		},
		{
			name: "empty error",
			err:  "",
			want: false,
		},
		{
			name: "case insensitive - RATE LIMIT",
			err:  "RATE LIMIT Exceeded",
			want: true,
		},
		{
			name: "Quota with capital Q",
			err:  "Quota exceeded",
			want: true,
		},
		{
			name: "Connection error with capital C",
			err:  "Connection reset",
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := &testError{msg: tt.err}
			got := isRetryableEmbeddingError(err)
			if got != tt.want {
				t.Errorf("isRetryableEmbeddingError() = %v, want %v", got, tt.want)
			}
		})
	}
}

// testError is a simple error implementation for testing
type testError struct {
	msg string
}

func (e *testError) Error() string {
	return e.msg
}

func TestConstants(t *testing.T) {
	if EmbeddingModel != "gemini-embedding-001" {
		t.Errorf("EmbeddingModel = %s, want gemini-embedding-001", EmbeddingModel)
	}
	if EmbeddingDimensions != 1536 {
		t.Errorf("EmbeddingDimensions = %d, want 1536", EmbeddingDimensions)
	}
	if DefaultLocation != "us-central1" {
		t.Errorf("DefaultLocation = %s, want us-central1", DefaultLocation)
	}
}

func TestEmbeddingResult(t *testing.T) {
	result := &EmbeddingResult{
		Embedding:  []float32{0.1, 0.2, 0.3},
		TokenCount: 100,
		Truncated:  false,
	}

	if len(result.Embedding) != 3 {
		t.Errorf("Embedding length = %d, want 3", len(result.Embedding))
	}
	if result.TokenCount != 100 {
		t.Errorf("TokenCount = %d, want 100", result.TokenCount)
	}
	if result.Truncated {
		t.Error("Truncated should be false")
	}
}

func TestEmbedWorkerConfig(t *testing.T) {
	cfg := EmbedWorkerConfig{
		ProjectID:  "test-project",
		NumWorkers: 10,
	}

	if cfg.ProjectID != "test-project" {
		t.Errorf("ProjectID = %q, want 'test-project'", cfg.ProjectID)
	}
	if cfg.NumWorkers != 10 {
		t.Errorf("NumWorkers = %d, want 10", cfg.NumWorkers)
	}
}

func TestEmbedWorkerConfig_DefaultNumWorkers(t *testing.T) {
	cfg := EmbedWorkerConfig{
		ProjectID:  "test-project",
		NumWorkers: 0, // Will default to 5
	}

	if cfg.NumWorkers != 0 {
		t.Errorf("NumWorkers = %d, want 0 (default is applied in constructor)", cfg.NumWorkers)
	}
}

func TestEmbedResult_ZeroValues(t *testing.T) {
	result := &EmbedResult{}

	if result.Processed != 0 {
		t.Errorf("Processed should be 0, got %d", result.Processed)
	}
	if result.Succeeded != 0 {
		t.Errorf("Succeeded should be 0, got %d", result.Succeeded)
	}
	if result.Failed != 0 {
		t.Errorf("Failed should be 0, got %d", result.Failed)
	}
	if result.TotalTokens != 0 {
		t.Errorf("TotalTokens should be 0, got %d", result.TotalTokens)
	}
	if result.Duration != 0 {
		t.Errorf("Duration should be 0, got %v", result.Duration)
	}
}
