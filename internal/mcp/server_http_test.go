package mcp

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestNewHTTPMux_RegistersLegacyAndCurrentMCPRoutes(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := &Server{
		logger: logger,
		mcpServer: sdkmcp.NewServer(
			&sdkmcp.Implementation{
				Name:    ServerName,
				Version: ServerVersion,
			},
			&sdkmcp.ServerOptions{Logger: logger},
		),
	}

	mux := server.newHTTPMux()

	tests := []struct {
		name        string
		method      string
		target      string
		wantPattern string
	}{
		{
			name:        "health endpoint",
			method:      "GET",
			target:      "/health",
			wantPattern: "GET /health",
		},
		{
			name:        "current mcp endpoint",
			method:      "GET",
			target:      "/mcp",
			wantPattern: "/mcp",
		},
		{
			name:        "current mcp subtree endpoint",
			method:      "GET",
			target:      "/mcp/sse",
			wantPattern: "/mcp/",
		},
		{
			name:        "legacy sse endpoint",
			method:      "GET",
			target:      "/sse",
			wantPattern: "/sse",
		},
		{
			name:        "legacy sse subtree endpoint",
			method:      "GET",
			target:      "/sse/messages",
			wantPattern: "/sse/",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.target, nil)
			_, pattern := mux.Handler(req)
			if pattern != tt.wantPattern {
				t.Fatalf("pattern = %q, want %q", pattern, tt.wantPattern)
			}
		})
	}
}

func TestNewHTTPMux_MCPUsesStreamableHTTP(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := &Server{
		logger: logger,
		mcpServer: sdkmcp.NewServer(
			&sdkmcp.Implementation{
				Name:    ServerName,
				Version: ServerVersion,
			},
			&sdkmcp.ServerOptions{Logger: logger},
		),
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodGet, "/mcp", nil).WithContext(ctx)
	req.Header.Set("Accept", "text/event-stream")
	rec := httptest.NewRecorder()

	server.newHTTPMux().ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
	if !strings.Contains(rec.Body.String(), "GET requires an active session") {
		t.Fatalf("body = %q, want streamable GET session error", rec.Body.String())
	}
}

func TestNewHTTPMux_LegacySSEStillAcceptsGET(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := &Server{
		logger: logger,
		mcpServer: sdkmcp.NewServer(
			&sdkmcp.Implementation{
				Name:    ServerName,
				Version: ServerVersion,
			},
			&sdkmcp.ServerOptions{Logger: logger},
		),
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodGet, "/sse", nil).WithContext(ctx)
	req.Header.Set("Accept", "text/event-stream")
	rec := httptest.NewRecorder()

	server.newHTTPMux().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", got)
	}
}
