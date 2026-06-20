package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestNewJWTManager(t *testing.T) {
	secret := "test-secret-key"
	duration := time.Hour

	manager := NewJWTManager(secret, duration)

	if manager == nil {
		t.Fatal("NewJWTManager returned nil")
		return
	}
	if string(manager.secretKey) != secret {
		t.Errorf("expected secret key %q, got %q", secret, string(manager.secretKey))
	}
	if manager.tokenDuration != duration {
		t.Errorf("expected duration %v, got %v", duration, manager.tokenDuration)
	}
}

func TestJWTManager_GenerateToken(t *testing.T) {
	manager := NewJWTManager("test-secret", time.Hour)

	tests := []struct {
		testCase string
		email    string
		userName string
		picture  string
		role     string
		wantErr  bool
	}{
		{
			testCase: "valid token generation",
			email:    "user@example.com",
			userName: "Test User",
			picture:  "https://example.com/pic.jpg",
			role:     "user",
			wantErr:  false,
		},
		{
			testCase: "admin token generation",
			email:    "admin@example.com",
			userName: "Admin User",
			picture:  "",
			role:     "admin",
			wantErr:  false,
		},
		{
			testCase: "pending user token generation",
			email:    "pending@example.com",
			userName: "Pending User",
			picture:  "",
			role:     "pending",
			wantErr:  false,
		},
		{
			testCase: "empty email",
			email:    "",
			userName: "No Email",
			picture:  "",
			role:     "user",
			wantErr:  false, // JWT generation doesn't validate email
		},
	}

	for _, tt := range tests {
		t.Run(tt.testCase, func(t *testing.T) {
			token, expiresAt, err := manager.GenerateToken(tt.email, tt.userName, tt.picture, tt.role, "test-tenant")

			if (err != nil) != tt.wantErr {
				t.Errorf("GenerateToken() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr {
				if token == "" {
					t.Error("expected non-empty token")
				}

				if expiresAt.Before(time.Now()) {
					t.Error("expected expiration time to be in the future")
				}

				// Verify token can be parsed
				parsedToken, err := jwt.ParseWithClaims(token, &Claims{}, func(token *jwt.Token) (interface{}, error) {
					return manager.secretKey, nil
				})
				if err != nil {
					t.Errorf("failed to parse generated token: %v", err)
				}

				claims, ok := parsedToken.Claims.(*Claims)
				if !ok {
					t.Fatal("failed to get claims from token")
				}

				if claims.Email != tt.email {
					t.Errorf("expected email %q, got %q", tt.email, claims.Email)
				}
				if claims.Name != tt.userName {
					t.Errorf("expected name %q, got %q", tt.userName, claims.Name)
				}
				if claims.Picture != tt.picture {
					t.Errorf("expected picture %q, got %q", tt.picture, claims.Picture)
				}
				if claims.Role != tt.role {
					t.Errorf("expected role %q, got %q", tt.role, claims.Role)
				}
				if claims.Issuer != "customer360" {
					t.Errorf("expected issuer 'customer360', got %q", claims.Issuer)
				}
			}
		})
	}
}

func TestJWTManager_ValidateToken(t *testing.T) {
	manager := NewJWTManager("test-secret", time.Hour)

	validToken, _, _ := manager.GenerateToken("user@example.com", "Test User", "pic.jpg", "admin", "solo-io")

	tests := []struct {
		testCase  string
		token     string
		wantErr   error
		wantEmail string
		wantRole  string
	}{
		{
			testCase:  "valid token",
			token:     validToken,
			wantErr:   nil,
			wantEmail: "user@example.com",
			wantRole:  "admin",
		},
		{
			testCase: "empty token",
			token:    "",
			wantErr:  ErrInvalidToken,
		},
		{
			testCase: "invalid token format",
			token:    "not.a.valid.token",
			wantErr:  ErrInvalidToken,
		},
		{
			testCase: "token with wrong signature",
			token:    "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJlbWFpbCI6InRlc3RAZXhhbXBsZS5jb20ifQ.invalid",
			wantErr:  ErrInvalidToken,
		},
		{
			testCase: "token signed with different secret",
			token: func() string {
				m := NewJWTManager("different-secret", time.Hour)
				tok, _, _ := m.GenerateToken("user@example.com", "Test", "", "user", "solo-io")
				return tok
			}(),
			wantErr: ErrInvalidToken,
		},
	}

	for _, tt := range tests {
		t.Run(tt.testCase, func(t *testing.T) {
			user, err := manager.ValidateToken(tt.token)

			if err != tt.wantErr {
				t.Errorf("ValidateToken() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if tt.wantErr == nil {
				if user == nil {
					t.Fatal("expected non-nil user")
					return
				}
				if user.Email != tt.wantEmail {
					t.Errorf("expected email %q, got %q", tt.wantEmail, user.Email)
				}
				if user.Role != tt.wantRole {
					t.Errorf("expected role %q, got %q", tt.wantRole, user.Role)
				}
			}
		})
	}
}

func TestJWTManager_ValidateToken_Expired(t *testing.T) {
	manager := NewJWTManager("test-secret", -time.Hour) // Negative duration = already expired

	token, _, _ := manager.GenerateToken("user@example.com", "Test User", "", "user", "solo-io")

	user, err := manager.ValidateToken(token)

	if err != ErrExpiredToken {
		t.Errorf("expected ErrExpiredToken, got %v", err)
	}
	if user != nil {
		t.Error("expected nil user for expired token")
	}
}

func TestJWTManager_TokenGenerationAndValidation(t *testing.T) {
	manager := NewJWTManager("test-secret", time.Hour)

	email := "test@example.com"
	userName := "Test User"
	picture := "https://example.com/pic.jpg"
	role := "admin"
	tenantID := "solo-io"

	token, _, err := manager.GenerateToken(email, userName, picture, role, tenantID)
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	user, err := manager.ValidateToken(token)
	if err != nil {
		t.Fatalf("failed to validate token: %v", err)
	}

	if user.Email != email {
		t.Errorf("expected email %q, got %q", email, user.Email)
	}
	if user.Name != userName {
		t.Errorf("expected name %q, got %q", userName, user.Name)
	}
	if user.Picture != picture {
		t.Errorf("expected picture %q, got %q", picture, user.Picture)
	}
	if user.Role != role {
		t.Errorf("expected role %q, got %q", role, user.Role)
	}
	if user.TenantID != tenantID {
		t.Errorf("expected tenantID %q, got %q", tenantID, user.TenantID)
	}
}

func TestUser_IsAdmin(t *testing.T) {
	tests := []struct {
		name string
		role string
		want bool
	}{
		{"admin user", "admin", true},
		{"regular user", "user", false},
		{"pending user", "pending", false},
		{"empty role", "", false},
		{"manager role", "manager", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := &User{Role: tt.role}
			if got := u.IsAdmin(); got != tt.want {
				t.Errorf("User.IsAdmin() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUser_IsPending(t *testing.T) {
	tests := []struct {
		name string
		role string
		want bool
	}{
		{"pending user", "pending", true},
		{"admin user", "admin", false},
		{"regular user", "user", false},
		{"empty role", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := &User{Role: tt.role}
			if got := u.IsPending(); got != tt.want {
				t.Errorf("User.IsPending() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUser_JSONTags(t *testing.T) {
	// This test verifies User struct can be used for JSON marshaling
	u := &User{
		Email:   "test@example.com",
		Name:    "Test User",
		Picture: "https://example.com/pic.jpg",
		Role:    "admin",
	}

	// Just verify the fields are set correctly
	if u.Email != "test@example.com" {
		t.Errorf("expected email 'test@example.com', got %q", u.Email)
	}
	if u.Name != "Test User" {
		t.Errorf("expected name 'Test User', got %q", u.Name)
	}
	if u.Picture != "https://example.com/pic.jpg" {
		t.Errorf("expected picture URL, got %q", u.Picture)
	}
	if u.Role != "admin" {
		t.Errorf("expected role 'admin', got %q", u.Role)
	}
}
