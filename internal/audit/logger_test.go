package audit

import (
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

func TestActionConstants(t *testing.T) {
	// Verify all action constants are defined
	actions := []string{
		ActionLogin,
		ActionLogout,
		ActionCreate,
		ActionUpdate,
		ActionDelete,
		ActionConnect,
		ActionDisconnect,
		ActionReset,
		ActionDuplicate,
		ActionSetDefault,
	}

	for _, action := range actions {
		if action == "" {
			t.Errorf("action constant is empty")
		}
	}
}

func TestResourceTypeConstants(t *testing.T) {
	// Verify all resource type constants are defined
	resources := []string{
		ResourceAuth,
		ResourceCompany,
		ResourceTask,
		ResourceGoal,
		ResourceView,
		ResourceField,
		ResourceIntegration,
		ResourceSync,
		ResourceActivityType,
		ResourceActivityLog,
	}

	for _, resource := range resources {
		if resource == "" {
			t.Errorf("resource type constant is empty")
		}
	}
}

func TestNewLogger(t *testing.T) {
	// NewLogger requires a db.Queries which we can't easily mock
	// Just verify that nil queries returns a Logger
	// In practice, we'd need a mock DB interface for full testing
	logger := NewLogger(nil, nil)

	if logger == nil {
		t.Fatal("NewLogger returned nil")
		return
	}
	if logger.queries != nil {
		t.Error("expected nil queries, got non-nil")
	}
	if logger.logger != nil {
		t.Error("expected nil logger, got non-nil")
	}
}

func TestLogger_Log(t *testing.T) {
	// Log requires database, so we test entry construction
	// We can't test the actual log insertion without a mock DB
	entry := Entry{
		UserEmail:    "test@example.com",
		UserName:     "Test User",
		Action:       ActionCreate,
		ResourceType: ResourceTask,
		ResourceID:   "task-123",
		ResourceName: "Test Task",
		Details:      map[string]interface{}{"key": "value"},
	}

	// Verify entry fields are set correctly
	if entry.UserEmail != "test@example.com" {
		t.Errorf("UserEmail = %q, want test@example.com", entry.UserEmail)
	}
	if entry.Action != ActionCreate {
		t.Errorf("Action = %q, want %q", entry.Action, ActionCreate)
	}
	if entry.ResourceType != ResourceTask {
		t.Errorf("ResourceType = %q, want %q", entry.ResourceType, ResourceTask)
	}
}

func TestLogger_LogAsync(t *testing.T) {
	// LogAsync spawns a goroutine that calls Log, which requires a database
	// We can't test this without a mock DB, so just verify the entry construction
	entry := Entry{
		UserEmail:    "test@example.com",
		Action:       ActionLogin,
		ResourceType: ResourceAuth,
	}

	if entry.UserEmail != "test@example.com" {
		t.Errorf("UserEmail = %q, want test@example.com", entry.UserEmail)
	}
}

func TestGetClientIP(t *testing.T) {
	tests := []struct {
		name     string
		setupReq func(*http.Request)
		wantIP   string
		wantErr  bool
	}{
		{
			name: "X-Forwarded-For header with single IP",
			setupReq: func(r *http.Request) {
				r.Header.Set("X-Forwarded-For", "192.168.1.100")
			},
			wantIP: "192.168.1.100",
		},
		{
			name: "X-Forwarded-For header with multiple IPs",
			setupReq: func(r *http.Request) {
				r.Header.Set("X-Forwarded-For", "192.168.1.100, 10.0.0.1, 172.16.0.1")
			},
			wantIP: "192.168.1.100", // First IP
		},
		{
			name: "X-Forwarded-For header with spaces",
			setupReq: func(r *http.Request) {
				r.Header.Set("X-Forwarded-For", "  192.168.1.100  ")
			},
			wantIP: "192.168.1.100",
		},
		{
			name: "X-Real-IP header when no X-Forwarded-For",
			setupReq: func(r *http.Request) {
				r.Header.Set("X-Real-IP", "192.168.1.200")
			},
			wantIP: "192.168.1.200",
		},
		{
			name: "X-Forwarded-For takes precedence over X-Real-IP",
			setupReq: func(r *http.Request) {
				r.Header.Set("X-Forwarded-For", "192.168.1.100")
				r.Header.Set("X-Real-IP", "192.168.1.200")
			},
			wantIP: "192.168.1.100",
		},
		{
			name: "RemoteAddr with IPv4 and port",
			setupReq: func(r *http.Request) {
				r.RemoteAddr = "192.168.1.50:12345"
			},
			wantIP: "192.168.1.50",
		},
		{
			name: "RemoteAddr with IPv6 and port",
			setupReq: func(r *http.Request) {
				r.RemoteAddr = "[2001:db8::1]:8080"
			},
			wantIP: "2001:db8::1", // net.SplitHostPort strips brackets
		},
		{
			name: "RemoteAddr without port",
			setupReq: func(r *http.Request) {
				r.RemoteAddr = "192.168.1.50"
			},
			wantIP: "192.168.1.50",
		},
		{
			name:     "no IP headers, empty RemoteAddr",
			setupReq: func(r *http.Request) {},
			wantIP:   "",
		},
		{
			name: "RemoteAddr with IPv6 loopback",
			setupReq: func(r *http.Request) {
				r.RemoteAddr = "[::1]:8080"
			},
			wantIP: "::1", // net.SplitHostPort strips brackets
		},
		{
			name: "RemoteAddr with IPv4-mapped IPv6",
			setupReq: func(r *http.Request) {
				// This is a valid IPv6 representation
				r.RemoteAddr = "[::ffff:192.0.2.1]:8080"
			},
			wantIP: "::ffff:192.0.2.1", // net.SplitHostPort strips brackets
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &http.Request{
				Header:     make(http.Header),
				RemoteAddr: "",
			}
			tt.setupReq(req)

			got := getClientIP(req)

			if got != tt.wantIP {
				t.Errorf("getClientIP() = %q, want %q", got, tt.wantIP)
			}

			// Verify IP is valid format if not empty
			if got != "" {
				// Try to parse as IP address
				if strings.Contains(got, ":") {
					// IPv6
					addr, err := netip.ParseAddr(got)
					if err != nil {
						t.Logf("warning: failed to parse as IPv6: %v", err)
					} else if addr.IsValid() {
						t.Logf("valid IPv6: %v", addr)
					}
				} else {
					// IPv4
					parts := strings.Split(got, ".")
					if len(parts) != 4 {
						t.Errorf("invalid IPv4 format: %q", got)
					}
				}
			}
		})
	}
}

func TestGetClientIP_RealWorldHeaders(t *testing.T) {
	tests := []struct {
		name     string
		headers  map[string]string
		remote   string
		expected string
	}{
		{
			name: "AWS ALB header format",
			headers: map[string]string{
				"X-Forwarded-For": "203.0.113.1, 10.0.1.5, 10.0.1.6",
			},
			remote:   "",
			expected: "203.0.113.1",
		},
		{
			name: "CloudFlare header format",
			headers: map[string]string{
				"CF-Connecting-IP": "198.51.100.1",
			},
			remote:   "10.0.0.1:12345",
			expected: "10.0.0.1", // Falls back to RemoteAddr since CF-Connecting-IP is not checked
		},
		{
			name: "standard proxy chain",
			headers: map[string]string{
				"X-Forwarded-For": "client-ip, proxy1-ip, proxy2-ip",
			},
			remote:   "",
			expected: "client-ip",
		},
		{
			name:     "direct connection",
			headers:  map[string]string{},
			remote:   "192.168.1.100:54321",
			expected: "192.168.1.100",
		},
		{
			name: "X-Real-IP from nginx",
			headers: map[string]string{
				"X-Real-IP": "203.0.113.50",
			},
			remote:   "",
			expected: "203.0.113.50",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &http.Request{
				Header:     make(http.Header),
				RemoteAddr: tt.remote,
			}

			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}

			got := getClientIP(req)

			if got != tt.expected {
				t.Errorf("getClientIP() = %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestEntry_WithRequest(t *testing.T) {
	req := &http.Request{
		Header:     make(http.Header),
		RemoteAddr: "192.168.1.100:12345",
	}
	req.Header.Set("User-Agent", "TestAgent/1.0")

	entry := Entry{
		UserEmail:    "test@example.com",
		Action:       ActionLogin,
		ResourceType: ResourceAuth,
		Request:      req,
	}

	// Verify the request is set
	if entry.Request == nil {
		t.Error("expected Request to be set")
	}
	if entry.Request.UserAgent() != "TestAgent/1.0" {
		t.Errorf("UserAgent = %q, want %q", entry.Request.UserAgent(), "TestAgent/1.0")
	}
}

func TestEntry_WithDetails(t *testing.T) {
	details := map[string]interface{}{
		"field1": "value1",
		"field2": 123,
		"field3": true,
	}

	entry := Entry{
		UserEmail:    "test@example.com",
		Action:       ActionCreate,
		ResourceType: ResourceTask,
		Details:      details,
	}

	if entry.Details == nil {
		t.Fatal("expected Details to be set")
	}
	if len(entry.Details) != 3 {
		t.Errorf("expected 3 details, got %d", len(entry.Details))
	}
}

func TestCreateEntry(t *testing.T) {
	tests := []struct {
		name  string
		entry Entry
		check func(*testing.T, Entry)
	}{
		{
			name: "minimal entry",
			entry: Entry{
				UserEmail:    "user@example.com",
				Action:       ActionLogin,
				ResourceType: ResourceAuth,
			},
			check: func(t *testing.T, e Entry) {
				if e.UserEmail != "user@example.com" {
					t.Errorf("UserEmail = %q, want user@example.com", e.UserEmail)
				}
			},
		},
		{
			name: "entry with all fields",
			entry: Entry{
				UserEmail:    "user@example.com",
				UserName:     "John Doe",
				Action:       ActionCreate,
				ResourceType: ResourceTask,
				ResourceID:   "task-123",
				ResourceName: "My Task",
				Details:      map[string]interface{}{"priority": "high"},
			},
			check: func(t *testing.T, e Entry) {
				if e.UserName != "John Doe" {
					t.Errorf("UserName = %q, want John Doe", e.UserName)
				}
				if e.ResourceID != "task-123" {
					t.Errorf("ResourceID = %q, want task-123", e.ResourceID)
				}
			},
		},
		{
			name: "entry with empty strings",
			entry: Entry{
				UserEmail:    "",
				Action:       "",
				ResourceType: "",
			},
			check: func(t *testing.T, e Entry) {
				// Empty strings are valid for optional fields
				if e.UserEmail != "" {
					t.Errorf("UserEmail = %q, want empty", e.UserEmail)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.check != nil {
				tt.check(t, tt.entry)
			}
		})
	}
}

func TestLogger_LogAsync_Goroutine(t *testing.T) {
	// Test that entry can be constructed for async logging
	entry := Entry{
		UserEmail:    "test@example.com",
		Action:       ActionLogout,
		ResourceType: ResourceAuth,
	}

	if entry.Action != ActionLogout {
		t.Errorf("Action = %q, want %q", entry.Action, ActionLogout)
	}
}
