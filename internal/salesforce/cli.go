package salesforce

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"

	"github.com/solo-io/customer360/internal/httputil"
)

// CLIOrgInfo represents the output from `sf org display --json`
type CLIOrgInfo struct {
	Status int `json:"status"`
	Result struct {
		ID              string `json:"id"`
		APIVersion      string `json:"apiVersion"`
		AccessToken     string `json:"accessToken"`
		InstanceURL     string `json:"instanceUrl"`
		Username        string `json:"username"`
		ClientID        string `json:"clientId"`
		ConnectedStatus string `json:"connectedStatus"`
		Alias           string `json:"alias"`
	} `json:"result"`
}

// NewClientFromCLI creates a Salesforce client using credentials from the Salesforce CLI
func NewClientFromCLI(ctx context.Context, orgAlias string) (*Client, error) {
	// Run sf org display to get the access token
	cmd := exec.CommandContext(ctx, "sf", "org", "display", "--target-org", orgAlias, "--json")
	output, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("sf org display failed: %s", string(exitErr.Stderr))
		}
		return nil, fmt.Errorf("sf org display failed: %w", err)
	}

	var orgInfo CLIOrgInfo
	if err := json.Unmarshal(output, &orgInfo); err != nil {
		return nil, fmt.Errorf("parsing sf org display output: %w", err)
	}

	if orgInfo.Status != 0 {
		return nil, fmt.Errorf("sf org display returned status %d", orgInfo.Status)
	}

	if orgInfo.Result.AccessToken == "" {
		return nil, fmt.Errorf("no access token returned from sf org display")
	}

	if orgInfo.Result.ConnectedStatus != "Connected" {
		return nil, fmt.Errorf("org %s is not connected (status: %s), run 'sf org login web --alias %s' to authenticate",
			orgAlias, orgInfo.Result.ConnectedStatus, orgAlias)
	}

	// Use API version from CLI output, or fall back to SF_API_VERSION env var, or default to 60.0
	apiVersion := orgInfo.Result.APIVersion
	if apiVersion == "" {
		apiVersion = os.Getenv("SF_API_VERSION")
		if apiVersion == "" {
			apiVersion = "60.0" // Default fallback
		}
	}

	// Create client with pre-authenticated credentials
	httpClient := defaultHTTPClient()
	client := &Client{
		httpClient:      httpClient,
		retryableClient: httputil.NewRetryableClientFromHTTP(httpClient, httputil.DefaultRetryConfig()),
		apiVersion:      apiVersion,
		accessToken:     orgInfo.Result.AccessToken,
		instanceURL:     orgInfo.Result.InstanceURL,
	}

	return client, nil
}

// RefreshFromCLI refreshes the client's access token from the Salesforce CLI
func (c *Client) RefreshFromCLI(ctx context.Context, orgAlias string) error {
	newClient, err := NewClientFromCLI(ctx, orgAlias)
	if err != nil {
		return err
	}

	c.accessToken = newClient.accessToken
	c.instanceURL = newClient.instanceURL
	c.apiVersion = newClient.apiVersion

	return nil
}
