package slack

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewClient(t *testing.T) {
	client := NewClient("xoxb-test-token")
	if client == nil {
		t.Fatal("expected non-nil client")
		return
	}
	if client.token != "xoxb-test-token" {
		t.Errorf("expected token 'xoxb-test-token', got %q", client.token)
	}
}

func TestGetUserInfo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing or invalid Authorization header")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"ok": true,
			"user": {
				"id": "U123",
				"name": "testuser",
				"profile": {
					"email": "test@example.com",
					"display_name": "Test User"
				}
			}
		}`))
	}))
	defer server.Close()

	client := &Client{
		token:      "test-token",
		httpClient: http.DefaultClient,
		baseURL:    server.URL,
	}

	user, err := client.GetUserInfo(context.Background(), "U123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user.ID != "U123" {
		t.Errorf("expected user ID 'U123', got %q", user.ID)
	}
	if user.Profile.Email != "test@example.com" {
		t.Errorf("expected email 'test@example.com', got %q", user.Profile.Email)
	}
}

func TestGetConversationHistory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/conversations.history" {
			t.Errorf("expected path '/conversations.history', got %q", r.URL.Path)
		}
		if r.URL.Query().Get("channel") != "C123" {
			t.Errorf("expected channel 'C123', got %q", r.URL.Query().Get("channel"))
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"ok": true,
			"messages": [
				{"type": "message", "user": "U123", "text": "Hello", "ts": "1234567890.000001"}
			],
			"has_more": false
		}`))
	}))
	defer server.Close()

	client := &Client{
		token:      "test-token",
		httpClient: http.DefaultClient,
		baseURL:    server.URL,
	}

	resp, err := client.GetConversationHistory(context.Background(), "C123", HistoryOpts{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(resp.Messages))
	}
	if resp.Messages[0].Text != "Hello" {
		t.Errorf("expected message text 'Hello', got %q", resp.Messages[0].Text)
	}
}

func TestGetConversationHistoryWithOptions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("oldest") != "1234567890.000000" {
			t.Errorf("expected oldest '1234567890.000000', got %q", query.Get("oldest"))
		}
		if query.Get("limit") != "50" {
			t.Errorf("expected limit '50', got %q", query.Get("limit"))
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok": true, "messages": [], "has_more": false}`))
	}))
	defer server.Close()

	client := &Client{
		token:      "test-token",
		httpClient: http.DefaultClient,
		baseURL:    server.URL,
	}

	_, err := client.GetConversationHistory(context.Background(), "C123", HistoryOpts{
		Oldest: "1234567890.000000",
		Limit:  50,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGetConversationReplies(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/conversations.replies" {
			t.Errorf("expected path '/conversations.replies', got %q", r.URL.Path)
		}
		query := r.URL.Query()
		if query.Get("channel") != "C123" {
			t.Errorf("expected channel 'C123', got %q", query.Get("channel"))
		}
		if query.Get("ts") != "1234567890.000001" {
			t.Errorf("expected ts '1234567890.000001', got %q", query.Get("ts"))
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"ok": true,
			"messages": [
				{"type": "message", "user": "U123", "text": "Parent", "ts": "1234567890.000001"},
				{"type": "message", "user": "U456", "text": "Reply", "ts": "1234567890.000002", "thread_ts": "1234567890.000001"}
			],
			"has_more": false
		}`))
	}))
	defer server.Close()

	client := &Client{
		token:      "test-token",
		httpClient: http.DefaultClient,
		baseURL:    server.URL,
	}

	resp, err := client.GetConversationReplies(context.Background(), "C123", "1234567890.000001")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Messages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(resp.Messages))
	}
}

func TestGetReactions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/reactions.get" {
			t.Errorf("expected path '/reactions.get', got %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"ok": true,
			"message": {
				"type": "message",
				"text": "Hello",
				"ts": "1234567890.000001",
				"reactions": [
					{"name": "thumbsup", "users": ["U123", "U456"], "count": 2}
				]
			}
		}`))
	}))
	defer server.Close()

	client := &Client{
		token:      "test-token",
		httpClient: http.DefaultClient,
		baseURL:    server.URL,
	}

	reactions, err := client.GetReactions(context.Background(), "C123", "1234567890.000001")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(reactions) != 1 {
		t.Fatalf("expected 1 reaction, got %d", len(reactions))
	}
	if reactions[0].Name != "thumbsup" {
		t.Errorf("expected reaction name 'thumbsup', got %q", reactions[0].Name)
	}
	if reactions[0].Count != 2 {
		t.Errorf("expected reaction count 2, got %d", reactions[0].Count)
	}
}

func TestGetReactionsNoItem(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok": false, "error": "no_item_found"}`))
	}))
	defer server.Close()

	client := &Client{
		token:      "test-token",
		httpClient: http.DefaultClient,
		baseURL:    server.URL,
	}

	reactions, err := client.GetReactions(context.Background(), "C123", "1234567890.000001")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reactions != nil {
		t.Errorf("expected nil reactions, got %v", reactions)
	}
}

func TestRateLimitHandling(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(429)
	}))
	defer server.Close()

	client := &Client{
		token:      "test-token",
		httpClient: http.DefaultClient,
		baseURL:    server.URL,
	}

	_, err := client.GetUserInfo(context.Background(), "U123")
	if err == nil {
		t.Fatal("expected error for rate limit")
	}
	if err.Error() != "rate limited, retry after 30 seconds" {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestAPIErrorHandling(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok": false, "error": "channel_not_found"}`))
	}))
	defer server.Close()

	client := &Client{
		token:      "test-token",
		httpClient: http.DefaultClient,
		baseURL:    server.URL,
	}

	_, err := client.GetConversationHistory(context.Background(), "INVALID", HistoryOpts{})
	if err == nil {
		t.Fatal("expected error for invalid channel")
	}
	if err.Error() != "Slack API error: channel_not_found" {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestHTTPErrorHandling(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte("Internal Server Error"))
	}))
	defer server.Close()

	client := &Client{
		token:      "test-token",
		httpClient: http.DefaultClient,
		baseURL:    server.URL,
	}

	_, err := client.GetUserInfo(context.Background(), "U123")
	if err == nil {
		t.Fatal("expected error for HTTP 500")
	}
}
