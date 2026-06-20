package httputil

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDefaultRetryConfig(t *testing.T) {
	config := DefaultRetryConfig()

	if config.MaxAttempts != 3 {
		t.Errorf("expected MaxAttempts 3, got %d", config.MaxAttempts)
	}
	if config.InitialWait != 500*time.Millisecond {
		t.Errorf("expected InitialWait 500ms, got %v", config.InitialWait)
	}
	if config.MaxWait != 10*time.Second {
		t.Errorf("expected MaxWait 10s, got %v", config.MaxWait)
	}
	if config.Multiplier != 2.0 {
		t.Errorf("expected Multiplier 2.0, got %f", config.Multiplier)
	}
}

func TestNewRetryableClient(t *testing.T) {
	timeout := 30 * time.Second
	config := RetryConfig{
		MaxAttempts: 5,
		InitialWait: 100 * time.Millisecond,
		MaxWait:     5 * time.Second,
		Multiplier:  3.0,
	}

	client := NewRetryableClient(timeout, config)

	if client == nil {
		t.Fatal("NewRetryableClient returned nil")
		return
	}
	if client.client.Timeout != timeout {
		t.Errorf("expected timeout %v, got %v", timeout, client.client.Timeout)
	}
	if client.config.MaxAttempts != config.MaxAttempts {
		t.Errorf("expected MaxAttempts %d, got %d", config.MaxAttempts, client.config.MaxAttempts)
	}
}

func TestNewRetryableClientFromHTTP(t *testing.T) {
	httpClient := &http.Client{
		Timeout: 45 * time.Second,
	}
	config := RetryConfig{MaxAttempts: 2}

	client := NewRetryableClientFromHTTP(httpClient, config)

	if client == nil {
		t.Fatal("NewRetryableClientFromHTTP returned nil")
		return
	}
	if client.client != httpClient {
		t.Error("expected HTTP client to be wrapped, got different client")
	}
	if client.config.MaxAttempts != config.MaxAttempts {
		t.Errorf("expected MaxAttempts %d, got %d", config.MaxAttempts, client.config.MaxAttempts)
	}
}

func TestRetryableClient_Do_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("success"))
	}))
	defer server.Close()

	client := NewRetryableClient(5*time.Second, DefaultRetryConfig())
	req, _ := http.NewRequest("GET", server.URL, nil)

	resp, err := client.Do(req)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected status 200, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()
}

func TestRetryableClient_Do_RetryOn500(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("success after retries"))
	}))
	defer server.Close()

	client := NewRetryableClient(5*time.Second, RetryConfig{
		MaxAttempts: 5,
		InitialWait: 10 * time.Millisecond,
		MaxWait:     100 * time.Millisecond,
		Multiplier:  2.0,
	})
	req, _ := http.NewRequest("GET", server.URL, nil)

	resp, err := client.Do(req)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected status 200, got %d", resp.StatusCode)
	}
	if attempts != 3 {
		t.Errorf("expected 3 attempts, got %d", attempts)
	}
	_ = resp.Body.Close()
}

func TestRetryableClient_Do_RetryOn502(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 2 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewRetryableClient(5*time.Second, RetryConfig{
		MaxAttempts: 3,
		InitialWait: 10 * time.Millisecond,
		MaxWait:     100 * time.Millisecond,
		Multiplier:  2.0,
	})
	req, _ := http.NewRequest("GET", server.URL, nil)

	resp, err := client.Do(req)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected status 200, got %d", resp.StatusCode)
	}
	if attempts != 2 {
		t.Errorf("expected 2 attempts, got %d", attempts)
	}
	_ = resp.Body.Close()
}

func TestRetryableClient_Do_RetryOn503(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewRetryableClient(5*time.Second, RetryConfig{
		MaxAttempts: 3,
		InitialWait: 10 * time.Millisecond,
		MaxWait:     100 * time.Millisecond,
		Multiplier:  2.0,
	})
	req, _ := http.NewRequest("GET", server.URL, nil)

	resp, err := client.Do(req)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if attempts != 2 {
		t.Errorf("expected 2 attempts, got %d", attempts)
	}
	_ = resp.Body.Close()
}

func TestRetryableClient_Do_RetryOn504(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 2 {
			w.WriteHeader(http.StatusGatewayTimeout)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewRetryableClient(5*time.Second, RetryConfig{
		MaxAttempts: 3,
		InitialWait: 10 * time.Millisecond,
		MaxWait:     100 * time.Millisecond,
		Multiplier:  2.0,
	})
	req, _ := http.NewRequest("GET", server.URL, nil)

	resp, err := client.Do(req)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if attempts != 2 {
		t.Errorf("expected 2 attempts, got %d", attempts)
	}
	_ = resp.Body.Close()
}

func TestRetryableClient_Do_RetryOn429(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 2 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewRetryableClient(5*time.Second, RetryConfig{
		MaxAttempts: 3,
		InitialWait: 10 * time.Millisecond,
		MaxWait:     100 * time.Millisecond,
		Multiplier:  2.0,
	})
	req, _ := http.NewRequest("GET", server.URL, nil)

	resp, err := client.Do(req)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if attempts != 2 {
		t.Errorf("expected 2 attempts, got %d", attempts)
	}
	_ = resp.Body.Close()
}

func TestRetryableClient_Do_RetryOn408(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 2 {
			w.WriteHeader(http.StatusRequestTimeout)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewRetryableClient(5*time.Second, RetryConfig{
		MaxAttempts: 3,
		InitialWait: 10 * time.Millisecond,
		MaxWait:     100 * time.Millisecond,
		Multiplier:  2.0,
	})
	req, _ := http.NewRequest("GET", server.URL, nil)

	resp, err := client.Do(req)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if attempts != 2 {
		t.Errorf("expected 2 attempts, got %d", attempts)
	}
	_ = resp.Body.Close()
}

func TestRetryableClient_Do_MaxRetriesExceeded(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := NewRetryableClient(5*time.Second, RetryConfig{
		MaxAttempts: 3,
		InitialWait: 10 * time.Millisecond,
		MaxWait:     100 * time.Millisecond,
		Multiplier:  2.0,
	})
	req, _ := http.NewRequest("GET", server.URL, nil)

	resp, err := client.Do(req)

	// The actual behavior: when all attempts return a retryable status,
	// the last response is returned (since we can't retry anymore)
	// Only network-level errors or context cancellation returns an error
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if resp == nil {
		t.Fatal("expected response after all attempts exhausted")
		return
	}
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("expected status 500 after max retries, got %d", resp.StatusCode)
	}
	if attempts != 3 {
		t.Errorf("expected 3 attempts, got %d", attempts)
	}
	_ = resp.Body.Close()
}

func TestRetryableClient_Do_NonRetryableError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()

	client := NewRetryableClient(5*time.Second, RetryConfig{
		MaxAttempts: 3,
		InitialWait: 10 * time.Millisecond,
		MaxWait:     100 * time.Millisecond,
		Multiplier:  2.0,
	})
	req, _ := http.NewRequest("GET", server.URL, nil)

	resp, err := client.Do(req)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()
}

func TestRetryableClient_Do_ContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := NewRetryableClient(5*time.Second, RetryConfig{
		MaxAttempts: 10,
		InitialWait: 100 * time.Millisecond,
		MaxWait:     1 * time.Second,
		Multiplier:  2.0,
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	req, _ := http.NewRequestWithContext(ctx, "GET", server.URL, nil)

	resp, err := client.Do(req)

	if err == nil {
		t.Error("expected error due to context cancellation, got nil")
	}
	if resp != nil {
		t.Error("expected nil response after context cancellation")
	}
}

func TestIsNetworkError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "nil error",
			err:  nil,
			want: false,
		},
		{
			name: "connection refused",
			err:  fmt.Errorf("dial tcp: connection refused"),
			want: true,
		},
		{
			name: "connection reset",
			err:  fmt.Errorf("connection reset by peer"),
			want: true,
		},
		{
			name: "connection timed out",
			err:  fmt.Errorf("dial tcp: connection timed out"),
			want: true,
		},
		{
			name: "no such host",
			err:  fmt.Errorf("dial tcp: no such host"),
			want: true,
		},
		{
			name: "network unreachable",
			err:  fmt.Errorf("network is unreachable"),
			want: true,
		},
		{
			name: "i/o timeout",
			err:  fmt.Errorf("dial tcp: i/o timeout"),
			want: true,
		},
		{
			name: "EOF",
			err:  fmt.Errorf("EOF"),
			want: true,
		},
		{
			name: "broken pipe",
			err:  fmt.Errorf("broken pipe"),
			want: true,
		},
		{
			name: "TLS handshake timeout",
			err:  fmt.Errorf("TLS handshake timeout"),
			want: true,
		},
		{
			name: "context deadline exceeded",
			err:  fmt.Errorf("context deadline exceeded"),
			want: true,
		},
		{
			name: "non-network error",
			err:  fmt.Errorf("some other error"),
			want: false,
		},
		{
			name: "case insensitive - Connection Refused",
			err:  fmt.Errorf("Connection Refused"),
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isNetworkError(tt.err); got != tt.want {
				t.Errorf("isNetworkError() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsRetryableStatus(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		want       bool
	}{
		{"200 OK", http.StatusOK, false},
		{"201 Created", http.StatusCreated, false},
		{"400 Bad Request", http.StatusBadRequest, false},
		{"401 Unauthorized", http.StatusUnauthorized, false},
		{"403 Forbidden", http.StatusForbidden, false},
		{"404 Not Found", http.StatusNotFound, false},
		{"408 Request Timeout", http.StatusRequestTimeout, true},
		{"429 Too Many Requests", http.StatusTooManyRequests, true},
		{"500 Internal Server Error", http.StatusInternalServerError, true},
		{"502 Bad Gateway", http.StatusBadGateway, true},
		{"503 Service Unavailable", http.StatusServiceUnavailable, true},
		{"504 Gateway Timeout", http.StatusGatewayTimeout, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isRetryableStatus(tt.statusCode); got != tt.want {
				t.Errorf("isRetryableStatus(%d) = %v, want %v", tt.statusCode, got, tt.want)
			}
		})
	}
}

func TestIsRetryableError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "nil error",
			err:  nil,
			want: false,
		},
		{
			name: "network error - connection refused",
			err:  fmt.Errorf("connection refused"),
			want: true,
		},
		{
			name: "HTTP 408 in error message",
			err:  fmt.Errorf("request failed with 408"),
			want: true,
		},
		{
			name: "HTTP 429 in error message",
			err:  fmt.Errorf("rate limit: 429"),
			want: true,
		},
		{
			name: "HTTP 500 in error message",
			err:  fmt.Errorf("server error 500"),
			want: true,
		},
		{
			name: "HTTP 502 in error message",
			err:  fmt.Errorf("bad gateway 502"),
			want: true,
		},
		{
			name: "HTTP 503 in error message",
			err:  fmt.Errorf("service unavailable 503"),
			want: true,
		},
		{
			name: "HTTP 504 in error message",
			err:  fmt.Errorf("gateway timeout 504"),
			want: true,
		},
		{
			name: "rate limit in error message",
			err:  fmt.Errorf("rate limit exceeded"),
			want: true,
		},
		{
			name: "throttle in error message",
			err:  fmt.Errorf("request throttled"),
			want: true,
		},
		{
			name: "Request Timeout text",
			err:  fmt.Errorf("Request Timeout"),
			want: true,
		},
		{
			name: "Too Many Requests text",
			err:  fmt.Errorf("Too Many Requests"),
			want: true,
		},
		{
			name: "Internal Server Error text",
			err:  fmt.Errorf("Internal Server Error"),
			want: true,
		},
		{
			name: "Bad Gateway text",
			err:  fmt.Errorf("Bad Gateway"),
			want: true,
		},
		{
			name: "Service Unavailable text",
			err:  fmt.Errorf("Service Unavailable"),
			want: true,
		},
		{
			name: "Gateway Timeout text",
			err:  fmt.Errorf("Gateway Timeout"),
			want: true,
		},
		{
			name: "non-retryable error",
			err:  fmt.Errorf("some other error"),
			want: false,
		},
		{
			name: "400 not retryable",
			err:  fmt.Errorf("bad request 400"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsRetryableError(tt.err); got != tt.want {
				t.Errorf("IsRetryableError() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSleep(t *testing.T) {
	tests := []struct {
		name        string
		duration    time.Duration
		ctxCancel   bool
		cancelAfter time.Duration
		wantErr     bool
	}{
		{
			name:     "normal sleep",
			duration: 10 * time.Millisecond,
			wantErr:  false,
		},
		{
			name:        "context canceled during sleep",
			duration:    100 * time.Millisecond,
			ctxCancel:   true,
			cancelAfter: 10 * time.Millisecond,
			wantErr:     true,
		},
		{
			name:     "zero duration",
			duration: 0,
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			if tt.ctxCancel {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.cancelAfter)
				defer cancel()
			}

			err := sleep(ctx, tt.duration)
			if (err != nil) != tt.wantErr {
				t.Errorf("sleep() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestNextWait(t *testing.T) {
	tests := []struct {
		name       string
		current    time.Duration
		max        time.Duration
		multiplier float64
		want       time.Duration
	}{
		{
			name:       "double wait time",
			current:    100 * time.Millisecond,
			max:        1 * time.Second,
			multiplier: 2.0,
			want:       200 * time.Millisecond,
		},
		{
			name:       "triple wait time",
			current:    100 * time.Millisecond,
			max:        1 * time.Second,
			multiplier: 3.0,
			want:       300 * time.Millisecond,
		},
		{
			name:       "cap at max wait",
			current:    500 * time.Millisecond,
			max:        600 * time.Millisecond,
			multiplier: 2.0,
			want:       600 * time.Millisecond,
		},
		{
			name:       "exactly at max",
			current:    300 * time.Millisecond,
			max:        600 * time.Millisecond,
			multiplier: 2.0,
			want:       600 * time.Millisecond,
		},
		{
			name:       "already at max",
			current:    1 * time.Second,
			max:        1 * time.Second,
			multiplier: 2.0,
			want:       1 * time.Second,
		},
		{
			name:       "fractional multiplier",
			current:    100 * time.Millisecond,
			max:        1 * time.Second,
			multiplier: 1.5,
			want:       150 * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := nextWait(tt.current, tt.max, tt.multiplier)
			if got != tt.want {
				t.Errorf("nextWait() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRetryableClient_Do_WithBody(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		// Read body
		body := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(body)
		if attempts < 2 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	defer server.Close()

	client := NewRetryableClient(5*time.Second, RetryConfig{
		MaxAttempts: 3,
		InitialWait: 10 * time.Millisecond,
		MaxWait:     100 * time.Millisecond,
		Multiplier:  2.0,
	})

	// Create a request with a body that supports GetBody
	body := strings.NewReader("test request body")
	req, _ := http.NewRequest("POST", server.URL, body)

	resp, err := client.Do(req)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected status 200, got %d", resp.StatusCode)
	}
	if attempts != 2 {
		t.Errorf("expected 2 attempts, got %d", attempts)
	}
	_ = resp.Body.Close()
}
