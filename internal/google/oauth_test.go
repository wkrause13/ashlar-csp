package google

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestScopes(t *testing.T) {
	tests := []struct {
		name  string
		scope string
	}{
		{"ScopeGmail", ScopeGmail},
		{"ScopeCalendarReadOnly", ScopeCalendarReadOnly},
		{"ScopeCalendarEvents", ScopeCalendarEvents},
		{"ScopeUserInfoEmail", ScopeUserInfoEmail},
		{"ScopeUserInfoProfile", ScopeUserInfoProfile},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.scope == "" {
				t.Errorf("scope %q is empty", tt.name)
			}
			if !strings.HasPrefix(tt.scope, "https://www.googleapis.com/auth/") {
				t.Errorf("scope %q doesn't have expected prefix", tt.scope)
			}
		})
	}
}

func TestNewOAuthClient(t *testing.T) {
	clientID := "test-client-id"
	clientSecret := "test-secret"
	redirectURI := "https://example.com/callback"

	client := NewOAuthClient(clientID, clientSecret, redirectURI)

	if client == nil {
		t.Fatal("NewOAuthClient returned nil")
		return
	}
	if client.config.ClientID != clientID {
		t.Errorf("ClientID = %q, want %q", client.config.ClientID, clientID)
	}
	if client.config.ClientSecret != clientSecret {
		t.Errorf("ClientSecret = %q, want %q", client.config.ClientSecret, clientSecret)
	}
	if client.config.RedirectURI != redirectURI {
		t.Errorf("RedirectURI = %q, want %q", client.config.RedirectURI, redirectURI)
	}
	if client.httpClient == nil {
		t.Error("httpClient should not be nil")
	}
	if client.retryableClient == nil {
		t.Error("retryableClient should not be nil")
	}
}

func TestLoginScopes(t *testing.T) {
	scopes := LoginScopes()

	if len(scopes) != 2 {
		t.Errorf("LoginScopes() returned %d scopes, want 2", len(scopes))
	}

	// Should only contain userinfo scopes
	hasEmail := false
	hasProfile := false
	for _, s := range scopes {
		if s == ScopeUserInfoEmail {
			hasEmail = true
		}
		if s == ScopeUserInfoProfile {
			hasProfile = true
		}
		// Should NOT contain Gmail or Calendar scopes
		if s == ScopeGmail || s == ScopeCalendarReadOnly || s == ScopeCalendarEvents {
			t.Errorf("LoginScopes() should not contain %s", s)
		}
	}

	if !hasEmail {
		t.Error("LoginScopes() missing ScopeUserInfoEmail")
	}
	if !hasProfile {
		t.Error("LoginScopes() missing ScopeUserInfoProfile")
	}
}

func TestIntegrationScopes(t *testing.T) {
	scopes := IntegrationScopes()

	if len(scopes) != 6 {
		t.Errorf("IntegrationScopes() returned %d scopes, want 6", len(scopes))
	}

	// Should contain all scopes
	expected := map[string]bool{
		ScopeGmail:            false,
		ScopeGmailSend:        false,
		ScopeCalendarReadOnly: false,
		ScopeCalendarEvents:   false,
		ScopeUserInfoEmail:    false,
		ScopeUserInfoProfile:  false,
	}

	for _, s := range scopes {
		if _, ok := expected[s]; ok {
			expected[s] = true
		} else {
			t.Errorf("IntegrationScopes() contains unexpected scope: %s", s)
		}
	}

	for scope, found := range expected {
		if !found {
			t.Errorf("IntegrationScopes() missing scope: %s", scope)
		}
	}
}

func TestGetAuthURL(t *testing.T) {
	clientID := "test-client-id"
	clientSecret := "test-secret"
	redirectURI := "https://example.com/callback"
	state := "random-state-123"

	client := NewOAuthClient(clientID, clientSecret, redirectURI)

	t.Run("with login scopes", func(t *testing.T) {
		authURL := client.GetAuthURL(state, LoginScopes())

		if authURL == "" {
			t.Fatal("GetAuthURL returned empty string")
		}

		// Verify URL contains expected parameters
		expectedParams := []string{
			"client_id=" + clientID,
			"redirect_uri=" + url.QueryEscape(redirectURI),
			"response_type=code",
			"access_type=offline",
			"prompt=consent",
			"state=" + state,
		}

		for _, param := range expectedParams {
			if !strings.Contains(authURL, param) {
				t.Errorf("AuthURL missing parameter: %s", param)
			}
		}

		// Verify only login scopes are included
		if !strings.Contains(authURL, "scope=") {
			t.Error("AuthURL missing scope parameter")
		}

		// Should NOT contain Gmail or Calendar scopes
		if strings.Contains(authURL, url.QueryEscape(ScopeGmail)) {
			t.Error("Login AuthURL should not contain Gmail scope")
		}
		if strings.Contains(authURL, url.QueryEscape(ScopeCalendarReadOnly)) {
			t.Error("Login AuthURL should not contain Calendar scope")
		}

		// Verify base URL
		if !strings.HasPrefix(authURL, "https://accounts.google.com/o/oauth2/v2/auth?") {
			t.Errorf("AuthURL has wrong base URL: %s", authURL)
		}
	})

	t.Run("with integration scopes", func(t *testing.T) {
		authURL := client.GetAuthURL(state, IntegrationScopes())

		if authURL == "" {
			t.Fatal("GetAuthURL returned empty string")
		}

		// Verify all scopes are included
		if !strings.Contains(authURL, url.QueryEscape(ScopeGmail)) {
			t.Error("Integration AuthURL should contain Gmail scope")
		}
		if !strings.Contains(authURL, url.QueryEscape(ScopeCalendarReadOnly)) {
			t.Error("Integration AuthURL should contain Calendar scope")
		}
		if !strings.Contains(authURL, url.QueryEscape(ScopeUserInfoEmail)) {
			t.Error("Integration AuthURL should contain UserInfo email scope")
		}
	})
}

func TestTokenResponse(t *testing.T) {
	resp := &TokenResponse{
		AccessToken:  "test-access-token",
		RefreshToken: "test-refresh-token",
		ExpiresIn:    3600,
		TokenType:    "Bearer",
		Scope:        "scope1 scope2",
	}

	if resp.AccessToken != "test-access-token" {
		t.Errorf("AccessToken = %q, want 'test-access-token'", resp.AccessToken)
	}
	if resp.RefreshToken != "test-refresh-token" {
		t.Errorf("RefreshToken = %q, want 'test-refresh-token'", resp.RefreshToken)
	}
	if resp.ExpiresIn != 3600 {
		t.Errorf("ExpiresIn = %d, want 3600", resp.ExpiresIn)
	}
	if resp.TokenType != "Bearer" {
		t.Errorf("TokenType = %q, want 'Bearer'", resp.TokenType)
	}
}

func TestUserInfo(t *testing.T) {
	info := &UserInfo{
		ID:            "user-123",
		Email:         "user@example.com",
		VerifiedEmail: true,
		Name:          "Test User",
		GivenName:     "Test",
		FamilyName:    "User",
		Picture:       "https://example.com/picture.jpg",
	}

	if info.ID != "user-123" {
		t.Errorf("ID = %q, want 'user-123'", info.ID)
	}
	if info.Email != "user@example.com" {
		t.Errorf("Email = %q, want 'user@example.com'", info.Email)
	}
	if !info.VerifiedEmail {
		t.Error("VerifiedEmail should be true")
	}
	if info.Name != "Test User" {
		t.Errorf("Name = %q, want 'Test User'", info.Name)
	}
	if info.GivenName != "Test" {
		t.Errorf("GivenName = %q, want 'Test'", info.GivenName)
	}
	if info.FamilyName != "User" {
		t.Errorf("FamilyName = %q, want 'User'", info.FamilyName)
	}
	if info.Picture != "https://example.com/picture.jpg" {
		t.Errorf("Picture = %q, want 'https://example.com/picture.jpg'", info.Picture)
	}
}

func TestCalculateExpiry(t *testing.T) {
	tests := []struct {
		name      string
		expiresIn int
		check     func(*testing.T, time.Time)
	}{
		{
			name:      "1 hour expiry",
			expiresIn: 3600,
			check: func(t *testing.T, expiry time.Time) {
				expected := time.Now().Add(55 * time.Minute)
				diff := expiry.Sub(expected)
				if diff < -time.Second || diff > time.Second {
					t.Errorf("expiry = %v, want approximately %v", expiry, expected)
				}
			},
		},
		{
			name:      "30 minutes expiry",
			expiresIn: 1800,
			check: func(t *testing.T, expiry time.Time) {
				expected := time.Now().Add(25 * time.Minute)
				diff := expiry.Sub(expected)
				if diff < -time.Second || diff > time.Second {
					t.Errorf("expiry = %v, want approximately %v", expiry, expected)
				}
			},
		},
		{
			name:      "5 minutes buffer - should expire now",
			expiresIn: 300,
			check: func(t *testing.T, expiry time.Time) {
				// Should expire approximately now (allowing for test execution time)
				diff := expiry.Sub(time.Now())
				// Allow up to 10 seconds tolerance for test execution
				if diff < -10*time.Second || diff > 10*time.Second {
					t.Errorf("expiry = %v, should be within 10 seconds of now, diff is %v", expiry, diff)
				}
			},
		},
		{
			name:      "less than 5 minutes - should subtract buffer",
			expiresIn: 200,
			check: func(t *testing.T, expiry time.Time) {
				// Should be in the past
				if expiry.After(time.Now()) {
					t.Errorf("expiry = %v, should be in the past", expiry)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := CalculateExpiry(tt.expiresIn)
			if tt.check != nil {
				tt.check(t, result)
			}
		})
	}
}

func TestOAuthConfig(t *testing.T) {
	config := OAuthConfig{
		ClientID:     "client-123",
		ClientSecret: "secret-456",
		RedirectURI:  "https://example.com/callback",
	}

	if config.ClientID != "client-123" {
		t.Errorf("ClientID = %q, want 'client-123'", config.ClientID)
	}
	if config.ClientSecret != "secret-456" {
		t.Errorf("ClientSecret = %q, want 'secret-456'", config.ClientSecret)
	}
	if config.RedirectURI != "https://example.com/callback" {
		t.Errorf("RedirectURI = %q, want 'https://example.com/callback'", config.RedirectURI)
	}
}
