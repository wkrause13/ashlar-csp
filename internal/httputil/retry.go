package httputil

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// RetryConfig configures retry behavior for HTTP requests
type RetryConfig struct {
	MaxAttempts int
	InitialWait time.Duration
	MaxWait     time.Duration
	Multiplier  float64
}

// DefaultRetryConfig returns sensible defaults for API retries
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxAttempts: 3,
		InitialWait: 500 * time.Millisecond,
		MaxWait:     10 * time.Second,
		Multiplier:  2.0,
	}
}

// RetryableClient wraps an HTTP client with retry logic
type RetryableClient struct {
	client *http.Client
	config RetryConfig
}

// NewRetryableClient creates a new HTTP client with retry logic
func NewRetryableClient(timeout time.Duration, config RetryConfig) *RetryableClient {
	return &RetryableClient{
		client: &http.Client{
			Timeout: timeout,
		},
		config: config,
	}
}

// NewRetryableClientFromHTTP wraps an existing HTTP client with retry logic
func NewRetryableClientFromHTTP(client *http.Client, config RetryConfig) *RetryableClient {
	return &RetryableClient{
		client: client,
		config: config,
	}
}

// Do executes an HTTP request with retry logic
func (r *RetryableClient) Do(req *http.Request) (*http.Response, error) {
	var lastErr error
	wait := r.config.InitialWait

	for attempt := 1; attempt <= r.config.MaxAttempts; attempt++ {
		// Clone the request for retry (body needs to be re-readable)
		reqCopy := req.Clone(req.Context())

		// If there's a body, we need to handle it specially
		if req.Body != nil && req.GetBody != nil {
			body, err := req.GetBody()
			if err != nil {
				return nil, fmt.Errorf("getting request body for retry: %w", err)
			}
			reqCopy.Body = body
		}

		resp, err := r.client.Do(reqCopy)
		if err != nil {
			// Network error - might be retryable
			if isNetworkError(err) && attempt < r.config.MaxAttempts {
				lastErr = err
				if waitErr := sleep(req.Context(), wait); waitErr != nil {
					return nil, waitErr
				}
				wait = nextWait(wait, r.config.MaxWait, r.config.Multiplier)
				continue
			}
			return nil, err
		}

		// Check if response status indicates a retryable error
		if isRetryableStatus(resp.StatusCode) && attempt < r.config.MaxAttempts {
			// Read and discard response body to allow connection reuse
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()

			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			if waitErr := sleep(req.Context(), wait); waitErr != nil {
				return nil, waitErr
			}
			wait = nextWait(wait, r.config.MaxWait, r.config.Multiplier)
			continue
		}

		return resp, nil
	}

	return nil, fmt.Errorf("max retries exceeded: %w", lastErr)
}

// isNetworkError determines if an error is a network-level error worth retrying
func isNetworkError(err error) bool {
	if err == nil {
		return false
	}
	errStr := err.Error()
	// Common network errors that are worth retrying
	retryablePatterns := []string{
		"connection refused",
		"connection reset",
		"connection timed out",
		"no such host",
		"network is unreachable",
		"i/o timeout",
		"EOF",
		"broken pipe",
		"TLS handshake timeout",
		"context deadline exceeded",
	}
	for _, pattern := range retryablePatterns {
		if strings.Contains(strings.ToLower(errStr), strings.ToLower(pattern)) {
			return true
		}
	}
	return false
}

// isRetryableStatus determines if an HTTP status code is retryable
func isRetryableStatus(statusCode int) bool {
	switch statusCode {
	case
		http.StatusRequestTimeout,      // 408
		http.StatusTooManyRequests,     // 429
		http.StatusInternalServerError, // 500
		http.StatusBadGateway,          // 502
		http.StatusServiceUnavailable,  // 503
		http.StatusGatewayTimeout:      // 504
		return true
	default:
		return false
	}
}

// IsRetryableError checks if an error message indicates a retryable condition
func IsRetryableError(err error) bool {
	if err == nil {
		return false
	}
	errStr := err.Error()

	// Check for network errors
	if isNetworkError(err) {
		return true
	}

	// Check for HTTP status codes in error messages
	retryableStatusPatterns := []string{
		"408", "429", "500", "502", "503", "504",
		"Request Timeout", "Too Many Requests",
		"Internal Server Error", "Bad Gateway",
		"Service Unavailable", "Gateway Timeout",
		"rate limit", "throttl",
	}
	for _, pattern := range retryableStatusPatterns {
		if strings.Contains(errStr, pattern) {
			return true
		}
	}
	return false
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

func nextWait(current, max time.Duration, multiplier float64) time.Duration {
	next := time.Duration(float64(current) * multiplier)
	if next > max {
		return max
	}
	return next
}
