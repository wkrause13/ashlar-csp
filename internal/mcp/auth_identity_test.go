package mcp

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type stubAuthorIdentityVerifier struct {
	claims *VerifiedTokenClaims
	err    error
}

func (s *stubAuthorIdentityVerifier) Verify(ctx context.Context, token string) (*VerifiedTokenClaims, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.claims, nil
}

type stubAuthorIdentityQuerier struct {
	user        db.User
	err         error
	lookedUp    []string
	userByEmail map[string]db.User
}

func (s *stubAuthorIdentityQuerier) GetUserByEmail(ctx context.Context, email string) (db.User, error) {
	s.lookedUp = append(s.lookedUp, email)
	if s.userByEmail != nil {
		user, ok := s.userByEmail[email]
		if !ok {
			return db.User{}, errors.New("not found")
		}
		return user, nil
	}
	if s.err != nil {
		return db.User{}, s.err
	}
	return s.user, nil
}

func TestWithAuthorizationContext(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	req.Header.Set("Authorization", "Bearer token-123")

	var got string
	handler := withAuthorizationContext(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = authorizationHeaderFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if got != "Bearer token-123" {
		t.Fatalf("authorization header = %q, want %q", got, "Bearer token-123")
	}
}

func TestResolveAuthorIdentity(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	resolvedUserID := mustParseUUID(t, "11111111-1111-1111-1111-111111111111")
	sessionUserID := mustParseUUID(t, "22222222-2222-2222-2222-222222222222")

	tests := []struct {
		name            string
		ctx             context.Context
		sessionUserID   string
		sessionUserName string
		verifier        *stubAuthorIdentityVerifier
		querier         *stubAuthorIdentityQuerier
		wantEmail       string
		wantName        string
		wantSource      string
		wantUserID      pgtype.UUID
		wantValidUserID bool
	}{
		{
			name:            "bearer token with valid email resolves database user",
			ctx:             contextWithAuthorizationHeader(context.Background(), "Bearer token-123"),
			sessionUserID:   "fallback@example.com",
			sessionUserName: "Fallback User",
			verifier: &stubAuthorIdentityVerifier{
				claims: &VerifiedTokenClaims{
					Email: "token-user@example.com",
					Name:  "Token User",
				},
			},
			querier: &stubAuthorIdentityQuerier{
				userByEmail: map[string]db.User{
					"token-user@example.com": {
						ID:    resolvedUserID,
						Email: "token-user@example.com",
						Name:  pgtype.Text{String: "Token User", Valid: true},
					},
				},
			},
			wantEmail:       "token-user@example.com",
			wantName:        "Token User",
			wantSource:      AttributionSourceBearerToken,
			wantUserID:      resolvedUserID,
			wantValidUserID: true,
		},
		{
			name:            "bearer token parsing is case-insensitive",
			ctx:             contextWithAuthorizationHeader(context.Background(), "bearer token-123"),
			sessionUserID:   "fallback@example.com",
			sessionUserName: "Fallback User",
			verifier: &stubAuthorIdentityVerifier{
				claims: &VerifiedTokenClaims{
					Email: "token-user@example.com",
					Name:  "Token User",
				},
			},
			querier: &stubAuthorIdentityQuerier{
				userByEmail: map[string]db.User{
					"token-user@example.com": {
						ID:    resolvedUserID,
						Email: "token-user@example.com",
						Name:  pgtype.Text{String: "Token User", Valid: true},
					},
				},
			},
			wantEmail:       "token-user@example.com",
			wantName:        "Token User",
			wantSource:      AttributionSourceBearerToken,
			wantUserID:      resolvedUserID,
			wantValidUserID: true,
		},
		{
			name:            "missing bearer token falls back to session user email",
			ctx:             context.Background(),
			sessionUserID:   "session-user@example.com",
			sessionUserName: "Session User",
			verifier:        &stubAuthorIdentityVerifier{},
			querier: &stubAuthorIdentityQuerier{
				userByEmail: map[string]db.User{
					"session-user@example.com": {
						ID:    sessionUserID,
						Email: "session-user@example.com",
						Name:  pgtype.Text{String: "Session User", Valid: true},
					},
				},
			},
			wantEmail:       "session-user@example.com",
			wantName:        "Session User",
			wantSource:      AttributionSourceSessionEmail,
			wantUserID:      sessionUserID,
			wantValidUserID: true,
		},
		{
			name:            "bearer token falls back to preferred username when email claim is absent",
			ctx:             contextWithAuthorizationHeader(context.Background(), "Bearer token-456"),
			sessionUserID:   "fallback@example.com",
			sessionUserName: "Fallback User",
			verifier: &stubAuthorIdentityVerifier{
				claims: &VerifiedTokenClaims{
					PreferredUsername: "william.krause@solo.io",
					Name:              "Will Krause",
				},
			},
			querier: &stubAuthorIdentityQuerier{
				userByEmail: map[string]db.User{
					"william.krause@solo.io": {
						ID:    resolvedUserID,
						Email: "william.krause@solo.io",
						Name:  pgtype.Text{String: "Will Krause", Valid: true},
					},
				},
			},
			wantEmail:       "william.krause@solo.io",
			wantName:        "Will Krause",
			wantSource:      AttributionSourceBearerToken,
			wantUserID:      resolvedUserID,
			wantValidUserID: true,
		},
		{
			name:            "invalid token falls back to session user email",
			ctx:             contextWithAuthorizationHeader(context.Background(), "Bearer bad-token"),
			sessionUserID:   "fallback@example.com",
			sessionUserName: "Fallback User",
			verifier: &stubAuthorIdentityVerifier{
				err: errors.New("invalid token"),
			},
			querier: &stubAuthorIdentityQuerier{
				userByEmail: map[string]db.User{
					"fallback@example.com": {
						ID:    sessionUserID,
						Email: "fallback@example.com",
						Name:  pgtype.Text{String: "Fallback User", Valid: true},
					},
				},
			},
			wantEmail:       "fallback@example.com",
			wantName:        "Fallback User",
			wantSource:      AttributionSourceSessionEmail,
			wantUserID:      sessionUserID,
			wantValidUserID: true,
		},
		{
			name:            "no token and no session email returns no attribution",
			ctx:             context.Background(),
			sessionUserID:   "not-an-email",
			sessionUserName: "Unknown User",
			verifier:        &stubAuthorIdentityVerifier{},
			querier:         &stubAuthorIdentityQuerier{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolver := NewAuthorIdentityResolver(tt.querier, tt.verifier, logger)

			got := resolver.Resolve(tt.ctx, tt.sessionUserID, tt.sessionUserName)
			if !tt.wantValidUserID && got != nil {
				t.Fatalf("Resolve() = %+v, want nil", got)
			}
			if !tt.wantValidUserID {
				return
			}
			if got == nil {
				t.Fatal("Resolve() = nil, want identity")
			}
			if got.Email != tt.wantEmail {
				t.Fatalf("email = %q, want %q", got.Email, tt.wantEmail)
			}
			if got.Name != tt.wantName {
				t.Fatalf("name = %q, want %q", got.Name, tt.wantName)
			}
			if got.AttributionSource != tt.wantSource {
				t.Fatalf("source = %q, want %q", got.AttributionSource, tt.wantSource)
			}
			if got.User.ID != tt.wantUserID {
				t.Fatalf("user id = %v, want %v", got.User.ID, tt.wantUserID)
			}
		})
	}
}

func TestOIDCTokenVerifierVerify_AllowsIssuerValidTokenWithoutAudience(t *testing.T) {
	t.Helper()

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey(): %v", err)
	}

	var issuer string
	jwks := jose.JSONWebKeySet{
		Keys: []jose.JSONWebKey{
			{
				Key:       &privateKey.PublicKey,
				KeyID:     "test-key",
				Algorithm: string(jose.RS256),
				Use:       "sig",
			},
		},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(map[string]any{
				"issuer":   issuer,
				"jwks_uri": issuer + "/jwks",
			}); err != nil {
				t.Fatalf("Encode(openid configuration): %v", err)
			}
		case "/jwks":
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(jwks); err != nil {
				t.Fatalf("Encode(jwks): %v", err)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	issuer = server.URL

	verifier, err := NewOIDCTokenVerifier(context.Background(), issuer, "https://mcp.cs.solo.io")
	if err != nil {
		t.Fatalf("NewOIDCTokenVerifier(): %v", err)
	}

	rawToken := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss":                issuer,
		"sub":                "user-123",
		"exp":                time.Now().Add(time.Hour).Unix(),
		"iat":                time.Now().Add(-time.Minute).Unix(),
		"preferred_username": "william.krause@solo.io",
		"name":               "Will Krause",
	})
	rawToken.Header["kid"] = "test-key"

	signedToken, err := rawToken.SignedString(privateKey)
	if err != nil {
		t.Fatalf("SignedString(): %v", err)
	}

	claims, err := verifier.Verify(context.Background(), signedToken)
	if err != nil {
		t.Fatalf("Verify(): %v", err)
	}

	if claims == nil {
		t.Fatal("Verify() = nil claims, want claims")
	}
	if claims.PreferredUsername != "william.krause@solo.io" {
		t.Fatalf("PreferredUsername = %q, want %q", claims.PreferredUsername, "william.krause@solo.io")
	}
}

func mustParseUUID(t *testing.T, value string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(value); err != nil {
		t.Fatalf("Scan(%q): %v", value, err)
	}
	return id
}
