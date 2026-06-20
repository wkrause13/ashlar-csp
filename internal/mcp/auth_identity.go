package mcp

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/solo-io/customer360/internal/db"
)

const (
	AttributionSourceBearerToken  = "bearer_token"
	AttributionSourceSessionEmail = "session_user_email"
)

type authorizationHeaderContextKey struct{}

// VerifiedTokenClaims are the claims needed for MCP authorship attribution.
type VerifiedTokenClaims struct {
	Email             string `json:"email"`
	Name              string `json:"name"`
	PreferredUsername string `json:"preferred_username"`
	UPN               string `json:"upn"`
}

// TokenVerifier validates a bearer token and extracts the claims needed for attribution.
type TokenVerifier interface {
	Verify(ctx context.Context, token string) (*VerifiedTokenClaims, error)
}

type authorIdentityQuerier interface {
	GetUserByEmail(ctx context.Context, email string) (db.User, error)
}

// AuthorIdentity is the normalized user identity used by MCP write tools.
type AuthorIdentity struct {
	User              db.User
	Email             string
	Name              string
	AttributionSource string
}

type AuthorIdentityResolver struct {
	queries  authorIdentityQuerier
	verifier TokenVerifier
	logger   *slog.Logger
}

func NewAuthorIdentityResolver(queries authorIdentityQuerier, verifier TokenVerifier, logger *slog.Logger) *AuthorIdentityResolver {
	if logger == nil {
		logger = slog.Default()
	}
	return &AuthorIdentityResolver{
		queries:  queries,
		verifier: verifier,
		logger:   logger,
	}
}

func (r *AuthorIdentityResolver) Resolve(ctx context.Context, sessionUserID, sessionUserName string) *AuthorIdentity {
	if r == nil {
		return nil
	}

	if identity := r.resolveFromBearerToken(ctx); identity != nil {
		return identity
	}

	email := extractSessionEmail(sessionUserID)
	if email == "" {
		return nil
	}

	return r.lookupByEmail(ctx, email, sessionUserName, AttributionSourceSessionEmail)
}

func (r *AuthorIdentityResolver) resolveFromBearerToken(ctx context.Context) *AuthorIdentity {
	if r.verifier == nil {
		return nil
	}

	authHeader := authorizationHeaderFromContext(ctx)
	if authHeader == "" {
		return nil
	}

	token, ok := extractBearerToken(authHeader)
	if !ok {
		r.logger.Warn("MCP authorship attribution received a non-bearer Authorization header")
		return nil
	}

	claims, err := r.verifier.Verify(ctx, token)
	if err != nil {
		r.logger.Warn("failed to verify MCP bearer token for authorship attribution", "error", err)
		return nil
	}
	if claims == nil {
		return nil
	}

	email := claims.lookupEmail()
	if email == "" {
		r.logger.Warn(
			"verified MCP bearer token did not contain a usable email claim for authorship attribution",
			"has_email", strings.TrimSpace(claims.Email) != "",
			"has_preferred_username", strings.TrimSpace(claims.PreferredUsername) != "",
			"has_upn", strings.TrimSpace(claims.UPN) != "",
		)
		return nil
	}

	return r.lookupByEmail(ctx, email, claims.displayName(), AttributionSourceBearerToken)
}

func (r *AuthorIdentityResolver) lookupByEmail(ctx context.Context, email, fallbackName, source string) *AuthorIdentity {
	identity := &AuthorIdentity{
		Email:             strings.TrimSpace(email),
		Name:              strings.TrimSpace(fallbackName),
		AttributionSource: source,
	}

	if r.queries == nil || identity.Email == "" {
		return identity
	}

	user, err := r.queries.GetUserByEmail(ctx, identity.Email)
	if err != nil {
		r.logger.Warn("failed to resolve MCP author to database user", "email", identity.Email, "error", err)
		return identity
	}

	identity.User = user
	if user.Name.Valid && strings.TrimSpace(user.Name.String) != "" {
		identity.Name = user.Name.String
	}

	return identity
}

func contextWithAuthorizationHeader(ctx context.Context, header string) context.Context {
	return context.WithValue(ctx, authorizationHeaderContextKey{}, header)
}

func authorizationHeaderFromContext(ctx context.Context) string {
	value, _ := ctx.Value(authorizationHeaderContextKey{}).(string)
	return value
}

func withAuthorizationContext(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := contextWithAuthorizationHeader(r.Context(), r.Header.Get("Authorization"))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func extractSessionEmail(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	addr, err := mail.ParseAddress(value)
	if err != nil {
		return ""
	}
	return addr.Address
}

func extractBearerToken(header string) (string, bool) {
	fields := strings.Fields(strings.TrimSpace(header))
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return "", false
	}

	token := strings.TrimSpace(fields[1])
	if token == "" {
		return "", false
	}

	return token, true
}

func (c *VerifiedTokenClaims) lookupEmail() string {
	if c == nil {
		return ""
	}

	for _, candidate := range []string{c.Email, c.PreferredUsername, c.UPN} {
		if email := extractSessionEmail(candidate); email != "" {
			return email
		}
	}

	return ""
}

func (c *VerifiedTokenClaims) displayName() string {
	if c == nil {
		return ""
	}

	if name := strings.TrimSpace(c.Name); name != "" {
		return name
	}

	return strings.TrimSpace(c.PreferredUsername)
}

type oidcTokenVerifier struct {
	verifier         *oidc.IDTokenVerifier
	audienceOptional *oidc.IDTokenVerifier
}

func NewOIDCTokenVerifier(ctx context.Context, issuerURL, audience string) (TokenVerifier, error) {
	issuerURL = strings.TrimSpace(issuerURL)
	audience = strings.TrimSpace(audience)

	if issuerURL == "" {
		return nil, nil
	}

	provider, err := oidc.NewProvider(ctx, issuerURL)
	if err != nil {
		return nil, fmt.Errorf("discovering OIDC provider %q: %w", issuerURL, err)
	}

	config := &oidc.Config{}
	if audience != "" {
		config.ClientID = audience
	} else {
		config.SkipClientIDCheck = true
	}

	verifier := &oidcTokenVerifier{
		verifier: provider.Verifier(config),
	}
	if audience != "" {
		verifier.audienceOptional = provider.Verifier(&oidc.Config{SkipClientIDCheck: true})
	}

	return verifier, nil
}

func (v *oidcTokenVerifier) Verify(ctx context.Context, token string) (*VerifiedTokenClaims, error) {
	idToken, err := v.verifier.Verify(ctx, token)
	if err != nil {
		if v.audienceOptional == nil || !isMissingAudienceError(err) {
			return nil, err
		}

		idToken, err = v.audienceOptional.Verify(ctx, token)
		if err != nil {
			return nil, err
		}
	}

	var claims VerifiedTokenClaims
	if err := idToken.Claims(&claims); err != nil {
		return nil, fmt.Errorf("extracting token claims: %w", err)
	}

	return &claims, nil
}

func isMissingAudienceError(err error) bool {
	if err == nil {
		return false
	}

	msg := err.Error()
	return strings.Contains(msg, "expected audience") && strings.Contains(msg, "got []")
}
