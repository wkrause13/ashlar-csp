package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/solo-io/customer360/internal/auth"
)

func account360AuthTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestResolveAccount360OwnerEmail(t *testing.T) {
	tests := []struct {
		name       string
		user       *auth.User
		ownerEmail string
		asUser     string
		wantOwner  string
		wantErr    bool
	}{
		{
			name:      "defaults to authenticated user",
			user:      &auth.User{Email: "rep@solo.io", Role: "user"},
			wantOwner: "rep@solo.io",
		},
		{
			name:       "uses same user email override for non-admin",
			user:       &auth.User{Email: "rep@solo.io", Role: "user"},
			ownerEmail: "rep@solo.io",
			wantOwner:  "rep@solo.io",
		},
		{
			name:       "rejects non-admin impersonation via ownerEmail",
			user:       &auth.User{Email: "rep@solo.io", Role: "user"},
			ownerEmail: "other@solo.io",
			wantErr:    true,
		},
		{
			name:    "rejects non-admin impersonation via as_user",
			user:    &auth.User{Email: "rep@solo.io", Role: "user"},
			asUser:  "other@solo.io",
			wantErr: true,
		},
		{
			name:       "allows admin impersonation",
			user:       &auth.User{Email: "admin@solo.io", Role: "admin"},
			ownerEmail: "other@solo.io",
			wantOwner:  "other@solo.io",
		},
		{
			name:      "uses as_user when ownerEmail absent",
			user:      &auth.User{Email: "admin@solo.io", Role: "admin"},
			asUser:    "delegate@solo.io",
			wantOwner: "delegate@solo.io",
		},
	}

	s := &Server{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.resolveAccount360OwnerEmail(tt.user, tt.ownerEmail, tt.asUser)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got owner %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.wantOwner {
				t.Fatalf("owner mismatch: got %q, want %q", got, tt.wantOwner)
			}
		})
	}
}

func TestNormalizeSalesforceAccountID(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "trims and lowercases 18-char ids",
			input: " 001ABCDEF123456XYZ ",
			want:  "001abcdef123456",
		},
		{
			name:  "keeps short ids lowercased",
			input: "A1B2C3",
			want:  "a1b2c3",
		},
		{
			name:  "handles empty values",
			input: "   ",
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizeSalesforceAccountID(tt.input)
			if got != tt.want {
				t.Fatalf("normalizeSalesforceAccountID(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestHandleAccount360Proxy_RejectsNonAdminImpersonation(t *testing.T) {
	server := NewServer(nil, account360AuthTestLogger(), WithHivemindProxy("https://example.com", "test-key"))
	req := account360AuthTestRequest(http.MethodGet, "/api/account360/accounts?as_user=other@solo.io", nil, &auth.User{
		Email: "rep@solo.io",
		Role:  "user",
	})
	rr := httptest.NewRecorder()

	server.handleAccount360Proxy(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, rr.Code)
	}
}

func TestHandleAccount360Proxy_ReturnsBadGatewayOnTruncatedUpstreamBody(t *testing.T) {
	hivemind := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/account360/territory-accounts-pipeline" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("owner_email"); got != "rep@solo.io" {
			t.Fatalf("owner_email mismatch: got %q", got)
		}

		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Fatal("response writer does not support hijacking")
		}
		conn, buf, err := hj.Hijack()
		if err != nil {
			t.Fatalf("hijack response: %v", err)
		}
		defer conn.Close()

		if _, err := io.WriteString(buf, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 48\r\n\r\n{\"rows\":[{\"accountId\":\"acc-1\""); err != nil {
			t.Fatalf("write truncated response: %v", err)
		}
		if err := buf.Flush(); err != nil {
			t.Fatalf("flush truncated response: %v", err)
		}
	}))
	defer hivemind.Close()

	server := NewServer(nil, account360AuthTestLogger(), WithHivemindProxy(hivemind.URL, "test-key"))
	req := account360AuthTestRequest(http.MethodGet, "/api/account360/territory-accounts-pipeline", nil, &auth.User{
		Email: "rep@solo.io",
		Role:  "user",
	})
	rr := httptest.NewRecorder()

	server.handleAccount360Proxy(rr, req)

	if rr.Code != http.StatusBadGateway {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusBadGateway, rr.Code, rr.Body.String())
	}

	var payload map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal error response: %v", err)
	}
	if payload["error"] == "" {
		t.Fatalf("expected error message in response body, got %v", payload)
	}
}

func TestHandleAccount360EngagementSummary_RejectsNonAdminImpersonation(t *testing.T) {
	server := NewServer(nil, account360AuthTestLogger(), WithHivemindProxy("https://example.com", "test-key"))
	body := []byte(`{"accountId":"acct-123","ownerEmail":"other@solo.io"}`)
	req := account360AuthTestRequest(http.MethodPost, "/api/account360/engagement-summary", body, &auth.User{
		Email: "rep@solo.io",
		Role:  "user",
	})
	rr := httptest.NewRecorder()

	server.handleAccount360EngagementSummary(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, rr.Code)
	}
}

func TestHandleAccount360TargetSetPaths_RejectsNonAdminImpersonation(t *testing.T) {
	server := NewServer(nil, account360AuthTestLogger(), WithHivemindProxy("https://example.com", "test-key"))
	body := []byte(`{"ownerEmail":"other@solo.io"}`)
	req := account360AuthTestRequest(http.MethodPost, "/api/account360/target-set-paths", body, &auth.User{
		Email: "rep@solo.io",
		Role:  "user",
	})
	rr := httptest.NewRecorder()

	server.handleAccount360TargetSetPaths(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, rr.Code)
	}
}

func TestHandleTerritoryUpcomingMeetings_RejectsNonAdminImpersonation(t *testing.T) {
	server := NewServer(nil, account360AuthTestLogger())
	req := account360AuthTestRequest(http.MethodGet, "/api/account360/territory-upcoming-meetings?as_user=other@solo.io", nil, &auth.User{
		Email: "rep@solo.io",
		Role:  "user",
	})
	rr := httptest.NewRecorder()

	server.handleTerritoryUpcomingMeetings(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, rr.Code)
	}
}

func TestHandleTerritoryActivityGaps_RejectsNonAdminImpersonation(t *testing.T) {
	server := NewServer(nil, account360AuthTestLogger())
	req := account360AuthTestRequest(http.MethodGet, "/api/account360/territory-activity-gaps?owner_email=other@solo.io", nil, &auth.User{
		Email: "rep@solo.io",
		Role:  "user",
	})
	rr := httptest.NewRecorder()

	server.handleTerritoryActivityGaps(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, rr.Code)
	}
}

func account360AuthTestRequest(method, path string, body []byte, user *auth.User) *http.Request {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if user != nil {
		req = req.WithContext(context.WithValue(req.Context(), userContextKey, user))
	}
	return req
}
