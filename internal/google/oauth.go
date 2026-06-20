package google

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/solo-io/customer360/internal/httputil"
)

const (
	// Google OAuth2 endpoints
	tokenEndpoint    = "https://oauth2.googleapis.com/token"
	userInfoEndpoint = "https://www.googleapis.com/oauth2/v2/userinfo"

	// Required scopes for Gmail and Calendar access
	ScopeGmail            = "https://www.googleapis.com/auth/gmail.readonly"
	ScopeCalendarReadOnly = "https://www.googleapis.com/auth/calendar.readonly"
	ScopeCalendarEvents   = "https://www.googleapis.com/auth/calendar.events.readonly"
	ScopeUserInfoEmail    = "https://www.googleapis.com/auth/userinfo.email"
	ScopeUserInfoProfile  = "https://www.googleapis.com/auth/userinfo.profile"
	ScopeGmailSend        = "https://www.googleapis.com/auth/gmail.send"
)

// OAuthConfig holds Google OAuth2 configuration
type OAuthConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string
}

// TokenResponse represents the response from Google's token endpoint
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
	IDToken      string `json:"id_token,omitempty"`
}

// UserInfo represents the user info returned by Google
type UserInfo struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	VerifiedEmail bool   `json:"verified_email"`
	Name          string `json:"name"`
	GivenName     string `json:"given_name"`
	FamilyName    string `json:"family_name"`
	Picture       string `json:"picture"`
}

// OAuthClient handles Google OAuth2 operations
type OAuthClient struct {
	config          OAuthConfig
	httpClient      *http.Client
	retryableClient *httputil.RetryableClient
}

// NewOAuthClient creates a new Google OAuth client
func NewOAuthClient(clientID, clientSecret, redirectURI string) *OAuthClient {
	httpClient := &http.Client{
		Timeout: 30 * time.Second,
	}
	return &OAuthClient{
		config: OAuthConfig{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURI:  redirectURI,
		},
		httpClient:      httpClient,
		retryableClient: httputil.NewRetryableClientFromHTTP(httpClient, httputil.DefaultRetryConfig()),
	}
}

// LoginScopes returns the minimal scopes needed for user authentication
func LoginScopes() []string {
	return []string{
		ScopeUserInfoEmail,
		ScopeUserInfoProfile,
	}
}

// IntegrationScopes returns all scopes needed for Gmail and Calendar integration
func IntegrationScopes() []string {
	return []string{
		ScopeGmail,
		ScopeGmailSend,
		ScopeCalendarReadOnly,
		ScopeCalendarEvents,
		ScopeUserInfoEmail,
		ScopeUserInfoProfile,
	}
}

// GetAuthURL returns the Google OAuth2 authorization URL with the specified scopes
func (c *OAuthClient) GetAuthURL(state string, scopes []string) string {
	params := url.Values{
		"client_id":     {c.config.ClientID},
		"redirect_uri":  {c.config.RedirectURI},
		"response_type": {"code"},
		"scope":         {strings.Join(scopes, " ")},
		"access_type":   {"offline"}, // Required to get refresh_token
		"prompt":        {"consent"}, // Force consent screen to ensure refresh_token
		"state":         {state},
	}

	return "https://accounts.google.com/o/oauth2/v2/auth?" + params.Encode()
}

// ExchangeCode exchanges an authorization code for tokens
// This is the critical step that requires access_type=offline to get a refresh_token
func (c *OAuthClient) ExchangeCode(ctx context.Context, code string) (*TokenResponse, error) {
	dataStr := url.Values{
		"code":          {code},
		"client_id":     {c.config.ClientID},
		"client_secret": {c.config.ClientSecret},
		"redirect_uri":  {c.config.RedirectURI},
		"grant_type":    {"authorization_code"},
	}.Encode()

	req, err := http.NewRequestWithContext(ctx, "POST", tokenEndpoint, strings.NewReader(dataStr))
	if err != nil {
		return nil, fmt.Errorf("creating token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	// Enable body re-reading for retries
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(dataStr)), nil
	}

	resp, err := c.retryableClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing token request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading token response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token exchange failed: %s (status %d)", string(body), resp.StatusCode)
	}

	var tokenResp TokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("parsing token response: %w", err)
	}

	if tokenResp.AccessToken == "" {
		return nil, fmt.Errorf("no access token in response")
	}

	return &tokenResp, nil
}

// RefreshAccessToken uses the refresh token to get a new access token
func (c *OAuthClient) RefreshAccessToken(ctx context.Context, refreshToken string) (*TokenResponse, error) {
	dataStr := url.Values{
		"refresh_token": {refreshToken},
		"client_id":     {c.config.ClientID},
		"client_secret": {c.config.ClientSecret},
		"grant_type":    {"refresh_token"},
	}.Encode()

	req, err := http.NewRequestWithContext(ctx, "POST", tokenEndpoint, strings.NewReader(dataStr))
	if err != nil {
		return nil, fmt.Errorf("creating refresh request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	// Enable body re-reading for retries
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(dataStr)), nil
	}

	resp, err := c.retryableClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing refresh request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading refresh response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token refresh failed: %s (status %d)", string(body), resp.StatusCode)
	}

	var tokenResp TokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("parsing refresh response: %w", err)
	}

	return &tokenResp, nil
}

// GetUserInfo fetches the user's info using an access token
func (c *OAuthClient) GetUserInfo(ctx context.Context, accessToken string) (*UserInfo, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", userInfoEndpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("creating userinfo request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := c.retryableClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing userinfo request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading userinfo response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("userinfo request failed: %s (status %d)", string(body), resp.StatusCode)
	}

	var userInfo UserInfo
	if err := json.Unmarshal(body, &userInfo); err != nil {
		return nil, fmt.Errorf("parsing userinfo response: %w", err)
	}

	return &userInfo, nil
}

// CalculateExpiry calculates the token expiry time from expires_in seconds
func CalculateExpiry(expiresIn int) time.Time {
	// Subtract a small buffer (5 minutes) to account for clock skew
	return time.Now().Add(time.Duration(expiresIn-300) * time.Second)
}
