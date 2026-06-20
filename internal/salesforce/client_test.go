package salesforce

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNewClient(t *testing.T) {
	loginURL := "https://login.salesforce.com"
	clientID := "test-client-id"
	clientSecret := "test-secret"
	username := "test@example.com"
	password := "password"
	securityToken := "token"
	apiVersion := "60.0"

	client := NewClient(loginURL, clientID, clientSecret, username, password, securityToken, apiVersion)

	if client == nil {
		t.Fatal("NewClient returned nil")
		return
	}

	if client.loginURL != loginURL {
		t.Errorf("loginURL = %q, want %q", client.loginURL, loginURL)
	}
	if client.clientID != clientID {
		t.Errorf("clientID = %q, want %q", client.clientID, clientID)
	}
	if client.clientSecret != clientSecret {
		t.Errorf("clientSecret = %q, want %q", client.clientSecret, clientSecret)
	}
	if client.username != username {
		t.Errorf("username = %q, want %q", client.username, username)
	}
	if client.password != password {
		t.Errorf("password = %q, want %q", client.password, password)
	}
	if client.securityToken != securityToken {
		t.Errorf("securityToken = %q, want %q", client.securityToken, securityToken)
	}
	if client.apiVersion != apiVersion {
		t.Errorf("apiVersion = %q, want %q", client.apiVersion, apiVersion)
	}
	if client.httpClient == nil {
		t.Error("httpClient should not be nil")
	}
	if client.retryableClient == nil {
		t.Error("retryableClient should not be nil")
	}
	// Check timeout is set
	if client.httpClient.Timeout != 30*time.Second {
		t.Errorf("httpClient timeout = %v, want 30s", client.httpClient.Timeout)
	}
}

func TestIsAuthenticated(t *testing.T) {
	client := NewClient("", "", "", "", "", "", "")

	// Not authenticated initially
	if client.IsAuthenticated() {
		t.Error("expected IsAuthenticated to be false initially")
	}

	// Set access token
	client.accessToken = "test-token"

	if !client.IsAuthenticated() {
		t.Error("expected IsAuthenticated to be true after setting token")
	}
}

func TestGetInstanceURL(t *testing.T) {
	client := NewClient("", "", "", "", "", "", "")

	// Empty initially
	if url := client.GetInstanceURL(); url != "" {
		t.Errorf("GetInstanceURL() = %q, want empty", url)
	}

	// Set instance URL
	client.instanceURL = "https://test.my.salesforce.com"

	if url := client.GetInstanceURL(); url != "https://test.my.salesforce.com" {
		t.Errorf("GetInstanceURL() = %q, want 'https://test.my.salesforce.com'", url)
	}
}

func TestClient_Authenticate(t *testing.T) {
	tests := []struct {
		name        string
		response    *AuthResponse
		statusCode  int
		wantErr     bool
		errContains string
	}{
		{
			name: "successful authentication",
			response: &AuthResponse{
				AccessToken: "test-access-token",
				InstanceURL: "https://test.my.salesforce.com",
				ID:          "https://test.salesforce.com/id/test",
				TokenType:   "Bearer",
			},
			statusCode: http.StatusOK,
			wantErr:    false,
		},
		{
			name:        "authentication failure",
			response:    nil,
			statusCode:  http.StatusUnauthorized,
			wantErr:     true,
			errContains: "401",
		},
		{
			name:        "server error",
			response:    nil,
			statusCode:  http.StatusInternalServerError,
			wantErr:     true,
			errContains: "500",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/services/oauth2/token" {
					t.Errorf("unexpected path: %s", r.URL.Path)
				}
				if r.Method != http.MethodPost {
					t.Errorf("unexpected method: %s", r.Method)
				}

				// Check grant_type
				if err := r.ParseForm(); err != nil {
					t.Errorf("failed to parse form: %v", err)
				}
				if r.FormValue("grant_type") != "password" {
					t.Errorf("grant_type = %q, want 'password'", r.FormValue("grant_type"))
				}

				if tt.statusCode != http.StatusOK {
					w.WriteHeader(tt.statusCode)
					_, _ = w.Write([]byte(`{"error": "invalid_grant"}`))
					return
				}

				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(tt.response)
			}))
			defer server.Close()

			client := NewClient(server.URL, "test-id", "test-secret", "user@example.com", "password", "token", "60.0")

			err := client.Authenticate(context.Background())

			if (err != nil) != tt.wantErr {
				t.Errorf("Authenticate() error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr && tt.errContains != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errContains) {
					t.Errorf("error should contain %q, got %v", tt.errContains, err)
				}
			}

			if !tt.wantErr {
				if !client.IsAuthenticated() {
					t.Error("client should be authenticated after successful Authenticate()")
				}
				if client.accessToken != tt.response.AccessToken {
					t.Errorf("accessToken = %q, want %q", client.accessToken, tt.response.AccessToken)
				}
				if client.instanceURL != tt.response.InstanceURL {
					t.Errorf("instanceURL = %q, want %q", client.instanceURL, tt.response.InstanceURL)
				}
			}
		})
	}
}

func TestClient_Query_Unauthenticated(t *testing.T) {
	client := NewClient("", "", "", "", "", "", "")

	_, err := client.Query(context.Background(), "SELECT Id FROM Account")

	if err == nil {
		t.Error("expected error when querying without authentication")
	}
	if !strings.Contains(err.Error(), "not authenticated") {
		t.Errorf("error should mention authentication, got: %v", err)
	}
}

func TestClient_QueryAll_Unauthenticated(t *testing.T) {
	client := NewClient("", "", "", "", "", "", "")

	_, err := client.QueryAll(context.Background(), "SELECT Id FROM Account")

	if err == nil {
		t.Error("expected error when querying without authentication")
	}
	if !strings.Contains(err.Error(), "not authenticated") {
		t.Errorf("error should mention authentication, got: %v", err)
	}
}

func TestClient_QueryMore_Unauthenticated(t *testing.T) {
	client := NewClient("", "", "", "", "", "", "")

	_, err := client.QueryMore(context.Background(), "/query/xxx")

	if err == nil {
		t.Error("expected error when querying more without authentication")
	}
	if !strings.Contains(err.Error(), "not authenticated") {
		t.Errorf("error should mention authentication, got: %v", err)
	}
}

func TestClient_Describe_Unauthenticated(t *testing.T) {
	client := NewClient("", "", "", "", "", "", "")

	_, err := client.Describe(context.Background(), "Account")

	if err == nil {
		t.Error("expected error when describing without authentication")
	}
	if !strings.Contains(err.Error(), "not authenticated") {
		t.Errorf("error should mention authentication, got: %v", err)
	}
}

func TestClient_DescribeGlobal_Unauthenticated(t *testing.T) {
	client := NewClient("", "", "", "", "", "", "")

	_, err := client.DescribeGlobal(context.Background())

	if err == nil {
		t.Error("expected error when describing global without authentication")
	}
	if !strings.Contains(err.Error(), "not authenticated") {
		t.Errorf("error should mention authentication, got: %v", err)
	}
}

func TestClient_UpdateRecord_Unauthenticated(t *testing.T) {
	client := NewClient("", "", "", "", "", "", "")

	err := client.UpdateRecord(context.Background(), "Account", "001xx", map[string]interface{}{"Name": "Test"})

	if err == nil {
		t.Error("expected error when updating without authentication")
	}
	if !strings.Contains(err.Error(), "not authenticated") {
		t.Errorf("error should mention authentication, got: %v", err)
	}
}

func TestClient_Query_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/query") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Errorf("unexpected method: %s", r.Method)
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("Authorization header = %q, want 'Bearer test-token'", r.Header.Get("Authorization"))
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(QueryResponse{
			TotalSize: 1,
			Done:      true,
			Records: []map[string]interface{}{
				{
					"Id":   "001xx0000000000",
					"Name": "Test Account",
				},
			},
		})
	}))
	defer server.Close()

	client := NewClient("", "", "", "", "", "", "")
	client.accessToken = "test-token"
	client.instanceURL = server.URL
	client.apiVersion = "60.0"

	resp, err := client.Query(context.Background(), "SELECT Id, Name FROM Account")

	if err != nil {
		t.Fatalf("Query() error = %v", err)
	}

	if resp.TotalSize != 1 {
		t.Errorf("TotalSize = %d, want 1", resp.TotalSize)
	}
	if !resp.Done {
		t.Error("Done should be true")
	}
	if len(resp.Records) != 1 {
		t.Fatalf("Records length = %d, want 1", len(resp.Records))
	}
	if resp.Records[0]["Id"] != "001xx0000000000" {
		t.Errorf("Record Id = %v, want '001xx0000000000'", resp.Records[0]["Id"])
	}
	if resp.Records[0]["Name"] != "Test Account" {
		t.Errorf("Record Name = %v, want 'Test Account'", resp.Records[0]["Name"])
	}
}

func TestClient_QueryAll_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/queryAll") {
			t.Errorf("unexpected path: %s, should contain queryAll", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(QueryResponse{
			TotalSize: 2,
			Done:      true,
			Records:   []map[string]interface{}{{"Id": "001"}, {"Id": "002"}},
		})
	}))
	defer server.Close()

	client := NewClient("", "", "", "", "", "", "")
	client.accessToken = "test-token"
	client.instanceURL = server.URL
	client.apiVersion = "60.0"

	resp, err := client.QueryAll(context.Background(), "SELECT Id FROM Account")

	if err != nil {
		t.Fatalf("QueryAll() error = %v", err)
	}

	if resp.TotalSize != 2 {
		t.Errorf("TotalSize = %d, want 2", resp.TotalSize)
	}
}

func TestClient_QueryMore_Success(t *testing.T) {
	nextRecordsURL := "/query/01gD0000002HU6KIAW-2000"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != nextRecordsURL {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(QueryResponse{
			TotalSize:      500,
			Done:           false,
			NextRecordsURL: "/query/01gD0000002HU6KIAW-4000",
			Records:        []map[string]interface{}{{"Id": "003"}},
		})
	}))
	defer server.Close()

	client := NewClient("", "", "", "", "", "", "")
	client.accessToken = "test-token"
	client.instanceURL = server.URL
	client.apiVersion = "60.0"

	resp, err := client.QueryMore(context.Background(), nextRecordsURL)

	if err != nil {
		t.Fatalf("QueryMore() error = %v", err)
	}

	if resp.TotalSize != 500 {
		t.Errorf("TotalSize = %d, want 500", resp.TotalSize)
	}
	if resp.Done {
		t.Error("Done should be false for paginated results")
	}
	if resp.NextRecordsURL != "/query/01gD0000002HU6KIAW-4000" {
		t.Errorf("NextRecordsURL = %q, want '/query/01gD0000002HU6KIAW-4000'", resp.NextRecordsURL)
	}
}

func TestClient_Describe_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/sobjects/Account/describe") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(DescribeResponse{
			Name:        "Account",
			Label:       "Account",
			LabelPlural: "Accounts",
			Queryable:   true,
			Fields: []Field{
				{
					Name:       "Id",
					Type:       "id",
					Label:      "Account ID",
					Nillable:   false,
					Updateable: false,
					Createable: false,
				},
				{
					Name:       "Name",
					Type:       "string",
					Label:      "Account Name",
					Nillable:   true,
					Updateable: true,
					Createable: true,
				},
			},
		})
	}))
	defer server.Close()

	client := NewClient("", "", "", "", "", "", "")
	client.accessToken = "test-token"
	client.instanceURL = server.URL
	client.apiVersion = "60.0"

	resp, err := client.Describe(context.Background(), "Account")

	if err != nil {
		t.Fatalf("Describe() error = %v", err)
	}

	if resp.Name != "Account" {
		t.Errorf("Name = %q, want 'Account'", resp.Name)
	}
	if !resp.Queryable {
		t.Error("Queryable should be true")
	}
	if len(resp.Fields) != 2 {
		t.Errorf("Fields length = %d, want 2", len(resp.Fields))
	}
	if resp.Fields[0].Name != "Id" {
		t.Errorf("First field Name = %q, want 'Id'", resp.Fields[0].Name)
	}
}

func TestClient_DescribeGlobal_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/services/data/v60.0/sobjects" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"sobjects": []SObjectInfo{
				{
					Name:       "Account",
					Label:      "Account",
					Queryable:  true,
					Createable: true,
					Updateable: true,
					Custom:     false,
				},
				{
					Name:       "Contact",
					Label:      "Contact",
					Queryable:  true,
					Createable: true,
					Updateable: true,
					Custom:     false,
				},
			},
		})
	}))
	defer server.Close()

	client := NewClient("", "", "", "", "", "", "")
	client.accessToken = "test-token"
	client.instanceURL = server.URL
	client.apiVersion = "60.0"

	sobjects, err := client.DescribeGlobal(context.Background())

	if err != nil {
		t.Fatalf("DescribeGlobal() error = %v", err)
	}

	if len(sobjects) != 2 {
		t.Errorf("sobjects length = %d, want 2", len(sobjects))
	}
	if sobjects[0].Name != "Account" {
		t.Errorf("First sobject Name = %q, want 'Account'", sobjects[0].Name)
	}
	if sobjects[1].Name != "Contact" {
		t.Errorf("Second sobject Name = %q, want 'Contact'", sobjects[1].Name)
	}
}

func TestClient_UpdateRecord_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/sobjects/Account/001xx") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Method != http.MethodPatch {
			t.Errorf("unexpected method: %s, want PATCH", r.Method)
		}

		// Verify body contains the update data
		var data map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			t.Errorf("failed to decode request body: %v", err)
		}
		if data["Name"] != "Updated Account" {
			t.Errorf("Name in body = %v, want 'Updated Account'", data["Name"])
		}

		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := NewClient("", "", "", "", "", "", "")
	client.accessToken = "test-token"
	client.instanceURL = server.URL
	client.apiVersion = "60.0"

	err := client.UpdateRecord(context.Background(), "Account", "001xx", map[string]interface{}{
		"Name": "Updated Account",
	})

	if err != nil {
		t.Fatalf("UpdateRecord() error = %v", err)
	}
}

func TestClient_UpdateRecord_Error(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"errorCode": "ENTITY_IS_DELETED", "message": "The entity was deleted."}`))
	}))
	defer server.Close()

	client := NewClient("", "", "", "", "", "", "")
	client.accessToken = "test-token"
	client.instanceURL = server.URL
	client.apiVersion = "60.0"

	err := client.UpdateRecord(context.Background(), "Account", "001xx", map[string]interface{}{
		"Name": "Updated Account",
	})

	if err == nil {
		t.Fatal("UpdateRecord() should return error for 404 status")
	}
	if !strings.Contains(err.Error(), "404") {
		t.Errorf("error should contain 404, got: %v", err)
	}
}

func TestClient_Query_Error(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"errorCode": "INVALID_QUERY", "message": "The query syntax is invalid."}`))
	}))
	defer server.Close()

	client := NewClient("", "", "", "", "", "", "")
	client.accessToken = "test-token"
	client.instanceURL = server.URL
	client.apiVersion = "60.0"

	_, err := client.Query(context.Background(), "INVALID SOQL")

	if err == nil {
		t.Fatal("Query() should return error for invalid query")
	}
	if !strings.Contains(err.Error(), "400") {
		t.Errorf("error should contain 400, got: %v", err)
	}
}

func TestSObjectInfo(t *testing.T) {
	info := SObjectInfo{
		Name:       "Account",
		Label:      "Account",
		Queryable:  true,
		Createable: true,
		Updateable: true,
		Custom:     false,
	}

	if info.Name != "Account" {
		t.Errorf("Name = %q, want 'Account'", info.Name)
	}
	if !info.Queryable {
		t.Error("Queryable should be true")
	}
}

func TestPicklistValue(t *testing.T) {
	value := PicklistValue{
		Active:       true,
		DefaultValue: false,
		Label:        "Active",
		Value:        "active",
	}

	if value.Label != "Active" {
		t.Errorf("Label = %q, want 'Active'", value.Label)
	}
	if value.Value != "active" {
		t.Errorf("Value = %q, want 'active'", value.Value)
	}
}
