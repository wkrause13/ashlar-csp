package salesforce

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/solo-io/customer360/internal/httputil"
)

// SalesforceClient defines the interface for interacting with the Salesforce API.
// This interface enables mocking for unit tests.
type SalesforceClient interface {
	// Authenticate performs OAuth2 username-password flow
	Authenticate(ctx context.Context) error
	// IsAuthenticated returns whether the client has a valid access token
	IsAuthenticated() bool
	// Query executes a SOQL query
	Query(ctx context.Context, soql string) (*QueryResponse, error)
	// QueryAll executes a SOQL query that includes deleted and archived records
	QueryAll(ctx context.Context, soql string) (*QueryResponse, error)
	// QueryMore fetches the next page of results using nextRecordsUrl
	QueryMore(ctx context.Context, nextRecordsURL string) (*QueryResponse, error)
	// UpdateRecord updates a Salesforce record with the specified fields
	UpdateRecord(ctx context.Context, sobjectName, recordID string, fields map[string]interface{}) error
	// CreateRecord creates a new Salesforce record and returns the created record ID
	CreateRecord(ctx context.Context, sobjectName string, fields map[string]interface{}) (string, error)
	// Describe fetches the metadata for an SObject
	Describe(ctx context.Context, sobjectName string) (*DescribeResponse, error)
	// DescribeGlobal lists all available SObjects
	DescribeGlobal(ctx context.Context) ([]SObjectInfo, error)
	// GetInstanceURL returns the instance URL after authentication
	GetInstanceURL() string
}

// Ensure Client implements SalesforceClient
var _ SalesforceClient = (*Client)(nil)

// Client is a Salesforce REST API client
type Client struct {
	httpClient      *http.Client
	retryableClient *httputil.RetryableClient
	loginURL        string
	clientID        string
	clientSecret    string
	username        string
	password        string
	securityToken   string
	apiVersion      string

	// Set after authentication
	accessToken string
	instanceURL string

	// authMu protects concurrent re-authentication attempts
	authMu sync.Mutex
}

// AuthResponse represents the OAuth2 token response
type AuthResponse struct {
	AccessToken string `json:"access_token"`
	InstanceURL string `json:"instance_url"`
	ID          string `json:"id"`
	TokenType   string `json:"token_type"`
	IssuedAt    string `json:"issued_at"`
	Signature   string `json:"signature"`
}

// QueryResponse represents a SOQL query response
type QueryResponse struct {
	TotalSize      int                      `json:"totalSize"`
	Done           bool                     `json:"done"`
	NextRecordsURL string                   `json:"nextRecordsUrl"`
	Records        []map[string]interface{} `json:"records"`
}

// DescribeResponse represents an SObject describe response
type DescribeResponse struct {
	Name        string  `json:"name"`
	Label       string  `json:"label"`
	LabelPlural string  `json:"labelPlural"`
	Queryable   bool    `json:"queryable"`
	Fields      []Field `json:"fields"`
}

// Field represents a Salesforce field
type Field struct {
	Name           string          `json:"name"`
	Label          string          `json:"label"`
	Type           string          `json:"type"`
	Length         int             `json:"length"`
	Precision      int             `json:"precision"`
	Scale          int             `json:"scale"`
	Nillable       bool            `json:"nillable"`
	Updateable     bool            `json:"updateable"`
	Createable     bool            `json:"createable"`
	Custom         bool            `json:"custom"`
	PicklistValues []PicklistValue `json:"picklistValues,omitempty"`
	ReferenceTo    []string        `json:"referenceTo,omitempty"`
}

// PicklistValue represents a picklist option
type PicklistValue struct {
	Active       bool   `json:"active"`
	DefaultValue bool   `json:"defaultValue"`
	Label        string `json:"label"`
	Value        string `json:"value"`
}

// defaultHTTPClient returns the default HTTP client for Salesforce requests
func defaultHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 30 * time.Second,
	}
}

// NewClient creates a new Salesforce client
func NewClient(loginURL, clientID, clientSecret, username, password, securityToken, apiVersion string) *Client {
	httpClient := defaultHTTPClient()
	return &Client{
		httpClient:      httpClient,
		retryableClient: httputil.NewRetryableClientFromHTTP(httpClient, httputil.DefaultRetryConfig()),
		loginURL:        loginURL,
		clientID:        clientID,
		clientSecret:    clientSecret,
		username:        username,
		password:        password,
		securityToken:   securityToken,
		apiVersion:      apiVersion,
	}
}

// Authenticate performs OAuth2 authentication.
// Uses client_credentials flow if username is empty, otherwise uses password flow.
func (c *Client) Authenticate(ctx context.Context) error {
	tokenURL := fmt.Sprintf("%s/services/oauth2/token", c.loginURL)

	data := url.Values{}
	data.Set("client_id", c.clientID)
	data.Set("client_secret", c.clientSecret)

	if c.username == "" {
		// Use client_credentials flow (requires Connected App configured for this)
		data.Set("grant_type", "client_credentials")
	} else {
		// Use password flow
		data.Set("grant_type", "password")
		data.Set("username", c.username)
		data.Set("password", c.password+c.securityToken)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return fmt.Errorf("creating auth request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("executing auth request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading auth response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("auth failed with status %d: %s", resp.StatusCode, string(body))
	}

	var authResp AuthResponse
	if err := json.Unmarshal(body, &authResp); err != nil {
		return fmt.Errorf("parsing auth response: %w", err)
	}

	c.accessToken = authResp.AccessToken
	c.instanceURL = authResp.InstanceURL

	return nil
}

// IsAuthenticated returns whether the client has a valid access token
func (c *Client) IsAuthenticated() bool {
	return c.accessToken != ""
}

// isAuthError returns true if the HTTP status code indicates an expired or invalid token.
func isAuthError(statusCode int) bool {
	return statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden
}

// reauthenticate acquires the auth mutex and re-authenticates with Salesforce.
func (c *Client) reauthenticate(ctx context.Context) error {
	c.authMu.Lock()
	defer c.authMu.Unlock()
	return c.Authenticate(ctx)
}

// Query executes a SOQL query
func (c *Client) Query(ctx context.Context, soql string) (*QueryResponse, error) {
	if !c.IsAuthenticated() {
		return nil, fmt.Errorf("client not authenticated")
	}

	queryURL := fmt.Sprintf("%s/services/data/v%s/query?q=%s",
		c.instanceURL, c.apiVersion, url.QueryEscape(soql))

	return c.executeQuery(ctx, queryURL)
}

// QueryAll executes a SOQL query that includes deleted and archived records
// This is useful for soft-delete syncing where we need to track deleted records
func (c *Client) QueryAll(ctx context.Context, soql string) (*QueryResponse, error) {
	if !c.IsAuthenticated() {
		return nil, fmt.Errorf("client not authenticated")
	}

	// Use queryAll endpoint instead of query to include deleted/archived records
	queryURL := fmt.Sprintf("%s/services/data/v%s/queryAll?q=%s",
		c.instanceURL, c.apiVersion, url.QueryEscape(soql))

	return c.executeQuery(ctx, queryURL)
}

// QueryMore fetches the next page of results using nextRecordsUrl
func (c *Client) QueryMore(ctx context.Context, nextRecordsURL string) (*QueryResponse, error) {
	if !c.IsAuthenticated() {
		return nil, fmt.Errorf("client not authenticated")
	}

	queryURL := c.instanceURL + nextRecordsURL
	return c.executeQuery(ctx, queryURL)
}

// doGetWithReauth performs a GET request and retries once after re-authenticating
// if Salesforce returns a 401/403 (expired token).
func (c *Client) doGetWithReauth(ctx context.Context, url string) (*http.Response, []byte, error) {
	doGet := func() (*http.Response, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, nil, fmt.Errorf("creating request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+c.accessToken)
		req.Header.Set("Content-Type", "application/json")

		resp, err := c.retryableClient.Do(req)
		if err != nil {
			return nil, nil, err
		}

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			_ = resp.Body.Close()
			return nil, nil, fmt.Errorf("reading response body: %w", err)
		}

		return resp, body, nil
	}

	resp, body, err := doGet()
	if err != nil {
		return nil, nil, err
	}

	if isAuthError(resp.StatusCode) {
		_ = resp.Body.Close()
		if authErr := c.reauthenticate(ctx); authErr != nil {
			return nil, nil, fmt.Errorf("re-authentication failed: %w", authErr)
		}
		resp, body, err = doGet()
		if err != nil {
			return nil, nil, err
		}
	}

	return resp, body, nil
}

func (c *Client) executeQuery(ctx context.Context, queryURL string) (*QueryResponse, error) {
	resp, body, err := c.doGetWithReauth(ctx, queryURL)
	if err != nil {
		return nil, fmt.Errorf("executing query request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("query failed with status %d: %s", resp.StatusCode, string(body))
	}

	var queryResp QueryResponse
	if err := json.Unmarshal(body, &queryResp); err != nil {
		return nil, fmt.Errorf("parsing query response: %w", err)
	}

	return &queryResp, nil
}

// Describe fetches the metadata for an SObject
func (c *Client) Describe(ctx context.Context, sobjectName string) (*DescribeResponse, error) {
	if !c.IsAuthenticated() {
		return nil, fmt.Errorf("client not authenticated")
	}

	describeURL := fmt.Sprintf("%s/services/data/v%s/sobjects/%s/describe",
		c.instanceURL, c.apiVersion, sobjectName)

	resp, body, err := c.doGetWithReauth(ctx, describeURL)
	if err != nil {
		return nil, fmt.Errorf("executing describe request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("describe failed with status %d: %s", resp.StatusCode, string(body))
	}

	var describeResp DescribeResponse
	if err := json.Unmarshal(body, &describeResp); err != nil {
		return nil, fmt.Errorf("parsing describe response: %w", err)
	}

	return &describeResp, nil
}

// DescribeGlobal lists all available SObjects
func (c *Client) DescribeGlobal(ctx context.Context) ([]SObjectInfo, error) {
	if !c.IsAuthenticated() {
		return nil, fmt.Errorf("client not authenticated")
	}

	describeURL := fmt.Sprintf("%s/services/data/v%s/sobjects",
		c.instanceURL, c.apiVersion)

	resp, body, err := c.doGetWithReauth(ctx, describeURL)
	if err != nil {
		return nil, fmt.Errorf("executing describe global request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("describe global failed with status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		SObjects []SObjectInfo `json:"sobjects"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("parsing describe global response: %w", err)
	}

	return result.SObjects, nil
}

// SObjectInfo represents basic SObject metadata
type SObjectInfo struct {
	Name       string `json:"name"`
	Label      string `json:"label"`
	Queryable  bool   `json:"queryable"`
	Createable bool   `json:"createable"`
	Updateable bool   `json:"updateable"`
	Custom     bool   `json:"custom"`
}

// GetInstanceURL returns the instance URL after authentication
func (c *Client) GetInstanceURL() string {
	return c.instanceURL
}

// UpdateRecord updates a Salesforce record with the specified fields
func (c *Client) UpdateRecord(ctx context.Context, sobjectName, recordID string, fields map[string]interface{}) error {
	if !c.IsAuthenticated() {
		return fmt.Errorf("client not authenticated")
	}

	updateURL := fmt.Sprintf("%s/services/data/v%s/sobjects/%s/%s",
		c.instanceURL, c.apiVersion, sobjectName, recordID)

	jsonBody, err := json.Marshal(fields)
	if err != nil {
		return fmt.Errorf("marshaling update body: %w", err)
	}

	doUpdate := func() (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPatch, updateURL, strings.NewReader(string(jsonBody)))
		if err != nil {
			return nil, fmt.Errorf("creating update request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+c.accessToken)
		req.Header.Set("Content-Type", "application/json")

		// Enable body re-reading for retries
		req.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(string(jsonBody))), nil
		}

		return c.retryableClient.Do(req)
	}

	resp, err := doUpdate()
	if err != nil {
		return fmt.Errorf("executing update request: %w", err)
	}

	// Retry once on auth error (expired token)
	if isAuthError(resp.StatusCode) {
		_ = resp.Body.Close()
		if authErr := c.reauthenticate(ctx); authErr != nil {
			return fmt.Errorf("re-authentication failed: %w", authErr)
		}
		resp, err = doUpdate()
		if err != nil {
			return fmt.Errorf("executing update request after re-auth: %w", err)
		}
	}
	defer func() { _ = resp.Body.Close() }()

	// 204 No Content is the expected success response for PATCH
	if resp.StatusCode == http.StatusNoContent {
		return nil
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading update response: %w", err)
	}

	return fmt.Errorf("update failed with status %d: %s", resp.StatusCode, string(body))
}

// CreateRecord creates a new Salesforce record and returns the created record ID
func (c *Client) CreateRecord(ctx context.Context, sobjectName string, fields map[string]interface{}) (string, error) {
	if !c.IsAuthenticated() {
		return "", fmt.Errorf("client not authenticated")
	}

	createURL := fmt.Sprintf("%s/services/data/v%s/sobjects/%s",
		c.instanceURL, c.apiVersion, sobjectName)

	jsonBody, err := json.Marshal(fields)
	if err != nil {
		return "", fmt.Errorf("marshaling create body: %w", err)
	}

	doCreate := func() (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, createURL, strings.NewReader(string(jsonBody)))
		if err != nil {
			return nil, fmt.Errorf("creating create request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+c.accessToken)
		req.Header.Set("Content-Type", "application/json")

		// Enable body re-reading for retries
		req.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(string(jsonBody))), nil
		}

		return c.retryableClient.Do(req)
	}

	resp, err := doCreate()
	if err != nil {
		return "", fmt.Errorf("executing create request: %w", err)
	}

	// Retry once on auth error (expired token)
	if isAuthError(resp.StatusCode) {
		_ = resp.Body.Close()
		if authErr := c.reauthenticate(ctx); authErr != nil {
			return "", fmt.Errorf("re-authentication failed: %w", authErr)
		}
		resp, err = doCreate()
		if err != nil {
			return "", fmt.Errorf("executing create request after re-auth: %w", err)
		}
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("reading create response: %w", err)
	}

	// 201 Created is the expected success response
	if resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("create failed with status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		ID      string   `json:"id"`
		Success bool     `json:"success"`
		Errors  []string `json:"errors"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("parsing create response: %w", err)
	}

	if !result.Success {
		if len(result.Errors) > 0 {
			return "", fmt.Errorf("create failed: %s", strings.Join(result.Errors, "; "))
		}
		return "", fmt.Errorf("create failed with no errors returned")
	}

	return result.ID, nil
}
