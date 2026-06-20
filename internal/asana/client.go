package asana

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const baseURL = "https://app.asana.com/api/1.0"

// Client is an Asana API client
type Client struct {
	token       string
	workspaceID string
	projectID   string
	httpClient  *http.Client
}

// NewClient creates a new Asana API client
func NewClient(token, workspaceID, projectID string) *Client {
	return &Client{
		token:       token,
		workspaceID: workspaceID,
		projectID:   projectID,
		httpClient:  &http.Client{Timeout: 30 * time.Second},
	}
}

// doRequest performs an authenticated request to the Asana API
func (c *Client) doRequest(ctx context.Context, method, path string, body interface{}) ([]byte, error) {
	url := baseURL + path

	var reqBody io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(map[string]interface{}{"data": body})
		if err != nil {
			return nil, fmt.Errorf("marshaling request body: %w", err)
		}
		reqBody = bytes.NewReader(jsonBody)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, reqBody)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

// Task represents an Asana task
type Task struct {
	GID          string        `json:"gid"`
	Name         string        `json:"name"`
	Notes        string        `json:"notes"`
	Completed    bool          `json:"completed"`
	CompletedAt  *time.Time    `json:"completed_at"`
	DueOn        string        `json:"due_on"` // YYYY-MM-DD format
	CreatedAt    time.Time     `json:"created_at"`
	ModifiedAt   time.Time     `json:"modified_at"`
	Assignee     *User         `json:"assignee"`
	CustomFields []CustomField `json:"custom_fields"`
	Tags         []Tag         `json:"tags"`
}

// User represents an Asana user
type User struct {
	GID  string `json:"gid"`
	Name string `json:"name"`
}

// CustomField represents an Asana custom field value
type CustomField struct {
	GID             string       `json:"gid"`
	Name            string       `json:"name"`
	Type            string       `json:"type"`
	EnumValue       *EnumOption  `json:"enum_value"`
	MultiEnumValues []EnumOption `json:"multi_enum_values"`
	TextValue       string       `json:"text_value"`
	NumberValue     *float64     `json:"number_value"`
	DisplayValue    string       `json:"display_value"`
	ResourceSubtype string       `json:"resource_subtype"`
	EnumOptions     []EnumOption `json:"enum_options"`
}

// EnumOption represents an enum or multi-enum option
type EnumOption struct {
	GID   string `json:"gid"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// Tag represents an Asana tag
type Tag struct {
	GID  string `json:"gid"`
	Name string `json:"name"`
}

// NextPageInfo represents pagination info from Asana API
type NextPageInfo struct {
	Offset string `json:"offset"`
	Path   string `json:"path"`
	URI    string `json:"uri"`
}

// TasksResponse is the API response for listing tasks
type TasksResponse struct {
	Data     []Task        `json:"data"`
	NextPage *NextPageInfo `json:"next_page"`
}

// TaskResponse is the API response for a single task
type TaskResponse struct {
	Data Task `json:"data"`
}

// GetProjectID returns the configured project ID
func (c *Client) GetProjectID() string {
	return c.projectID
}

// GetWorkspaceID returns the configured workspace ID
func (c *Client) GetWorkspaceID() string {
	return c.workspaceID
}

// ListTasks fetches all tasks from the configured project
func (c *Client) ListTasks(ctx context.Context) ([]Task, error) {
	return c.ListTasksModifiedSince(ctx, time.Time{})
}

// ListTasksModifiedSince fetches tasks modified since the given time
// If since is zero, fetches all tasks
func (c *Client) ListTasksModifiedSince(ctx context.Context, since time.Time) ([]Task, error) {
	// Request all fields we need including custom fields
	optFields := "gid,name,notes,completed,completed_at,due_on,created_at,modified_at,assignee,assignee.name,custom_fields,custom_fields.name,custom_fields.type,custom_fields.enum_value,custom_fields.multi_enum_values,custom_fields.text_value,custom_fields.number_value,custom_fields.display_value,tags,tags.name"
	path := fmt.Sprintf("/projects/%s/tasks?opt_fields=%s&limit=100", c.projectID, optFields)

	// Add modified_since filter if provided
	if !since.IsZero() {
		path += "&modified_since=" + since.Format(time.RFC3339)
	}

	var allTasks []Task
	for path != "" {
		body, err := c.doRequest(ctx, "GET", path, nil)
		if err != nil {
			return nil, err
		}

		var resp TasksResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("parsing response: %w", err)
		}

		allTasks = append(allTasks, resp.Data...)

		if resp.NextPage != nil && resp.NextPage.Path != "" {
			path = resp.NextPage.Path
		} else {
			path = ""
		}
	}

	return allTasks, nil
}

// GetTask fetches a single task by GID
func (c *Client) GetTask(ctx context.Context, taskGID string) (*Task, error) {
	optFields := "gid,name,notes,completed,completed_at,due_on,created_at,modified_at,assignee,assignee.name,custom_fields,custom_fields.name,custom_fields.type,custom_fields.enum_value,custom_fields.multi_enum_values,custom_fields.text_value,custom_fields.number_value,custom_fields.display_value,tags,tags.name"
	path := fmt.Sprintf("/tasks/%s?opt_fields=%s", taskGID, optFields)

	body, err := c.doRequest(ctx, "GET", path, nil)
	if err != nil {
		return nil, err
	}

	var resp TaskResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp.Data, nil
}

// CreateTaskRequest represents a request to create a task
type CreateTaskRequest struct {
	Name         string                 `json:"name"`
	Notes        string                 `json:"notes,omitempty"`
	DueOn        string                 `json:"due_on,omitempty"` // YYYY-MM-DD format
	Completed    bool                   `json:"completed,omitempty"`
	Assignee     string                 `json:"assignee,omitempty"` // User GID
	Projects     []string               `json:"projects"`
	CustomFields map[string]interface{} `json:"custom_fields,omitempty"`
}

// CreateTask creates a new task in the configured project
func (c *Client) CreateTask(ctx context.Context, req CreateTaskRequest) (*Task, error) {
	// Ensure the task is created in our project
	if len(req.Projects) == 0 {
		req.Projects = []string{c.projectID}
	}

	body, err := c.doRequest(ctx, "POST", "/tasks", req)
	if err != nil {
		return nil, err
	}

	var resp TaskResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp.Data, nil
}

// UpdateTaskRequest represents a request to update a task
type UpdateTaskRequest struct {
	Name         string                 `json:"name,omitempty"`
	Notes        string                 `json:"notes,omitempty"`
	DueOn        string                 `json:"due_on,omitempty"` // YYYY-MM-DD format
	Completed    bool                   `json:"completed,omitempty"`
	Assignee     string                 `json:"assignee,omitempty"` // User GID
	CustomFields map[string]interface{} `json:"custom_fields,omitempty"`
}

// UpdateTask updates an existing task
func (c *Client) UpdateTask(ctx context.Context, taskGID string, req UpdateTaskRequest) (*Task, error) {
	path := fmt.Sprintf("/tasks/%s", taskGID)

	body, err := c.doRequest(ctx, "PUT", path, req)
	if err != nil {
		return nil, err
	}

	var resp TaskResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp.Data, nil
}

// ProjectCustomField represents a custom field attached to a project
type ProjectCustomField struct {
	GID             string       `json:"gid"`
	Name            string       `json:"name"`
	Type            string       `json:"type"`
	ResourceSubtype string       `json:"resource_subtype"`
	EnumOptions     []EnumOption `json:"enum_options"`
}

// ProjectCustomFieldsResponse is the API response for listing project custom fields
type ProjectCustomFieldsResponse struct {
	Data []struct {
		CustomField ProjectCustomField `json:"custom_field"`
	} `json:"data"`
}

// GetProjectCustomFields fetches all custom fields for the configured project
func (c *Client) GetProjectCustomFields(ctx context.Context) ([]ProjectCustomField, error) {
	path := fmt.Sprintf("/projects/%s/custom_field_settings?opt_fields=custom_field,custom_field.name,custom_field.type,custom_field.resource_subtype,custom_field.enum_options", c.projectID)

	body, err := c.doRequest(ctx, "GET", path, nil)
	if err != nil {
		return nil, err
	}

	var resp ProjectCustomFieldsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	fields := make([]ProjectCustomField, len(resp.Data))
	for i, item := range resp.Data {
		fields[i] = item.CustomField
	}

	return fields, nil
}

// FindCustomFieldByName finds a custom field by name
func (c *Client) FindCustomFieldByName(ctx context.Context, name string) (*ProjectCustomField, error) {
	fields, err := c.GetProjectCustomFields(ctx)
	if err != nil {
		return nil, err
	}

	for _, field := range fields {
		if field.Name == name {
			return &field, nil
		}
	}

	return nil, fmt.Errorf("custom field %q not found", name)
}

// Story represents an Asana story (comment or system event)
type Story struct {
	GID       string    `json:"gid"`
	Type      string    `json:"type"` // "comment" or "system"
	Text      string    `json:"text"`
	HTMLText  string    `json:"html_text"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy *User     `json:"created_by"`
}

// StoriesResponse is the API response for listing stories
type StoriesResponse struct {
	Data []Story `json:"data"`
}

// DeleteTask deletes a task by GID
func (c *Client) DeleteTask(ctx context.Context, taskGID string) error {
	path := fmt.Sprintf("/tasks/%s", taskGID)

	_, err := c.doRequest(ctx, "DELETE", path, nil)
	if err != nil {
		return err
	}

	return nil
}

// GetTaskStories fetches all stories (comments) for a task
func (c *Client) GetTaskStories(ctx context.Context, taskGID string) ([]Story, error) {
	optFields := "gid,type,text,html_text,created_at,created_by,created_by.name"
	path := fmt.Sprintf("/tasks/%s/stories?opt_fields=%s", taskGID, optFields)

	body, err := c.doRequest(ctx, "GET", path, nil)
	if err != nil {
		return nil, err
	}

	var resp StoriesResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	// Filter to only comments
	var comments []Story
	for _, story := range resp.Data {
		if story.Type == "comment" {
			comments = append(comments, story)
		}
	}

	return comments, nil
}

// CreateTaskCommentRequest represents a request to create a comment on a task
type CreateTaskCommentRequest struct {
	Text string `json:"text"`
}

// StoryResponse is the API response for a single story
type StoryResponse struct {
	Data Story `json:"data"`
}

// CreateTaskComment creates a new comment on a task
func (c *Client) CreateTaskComment(ctx context.Context, taskGID string, text string) (*Story, error) {
	path := fmt.Sprintf("/tasks/%s/stories", taskGID)

	req := CreateTaskCommentRequest{Text: text}
	body, err := c.doRequest(ctx, "POST", path, req)
	if err != nil {
		return nil, err
	}

	var resp StoryResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp.Data, nil
}

// WorkspaceUser represents an Asana user in a workspace
type WorkspaceUser struct {
	GID   string `json:"gid"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// UsersResponse is the API response for listing users
type UsersResponse struct {
	Data     []WorkspaceUser `json:"data"`
	NextPage *NextPageInfo   `json:"next_page"`
}

// ListWorkspaceUsers fetches all users in the configured workspace
func (c *Client) ListWorkspaceUsers(ctx context.Context) ([]WorkspaceUser, error) {
	optFields := "gid,name,email"
	path := fmt.Sprintf("/workspaces/%s/users?opt_fields=%s&limit=100", c.workspaceID, optFields)

	var allUsers []WorkspaceUser
	for path != "" {
		body, err := c.doRequest(ctx, "GET", path, nil)
		if err != nil {
			return nil, err
		}

		var resp UsersResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("parsing response: %w", err)
		}

		allUsers = append(allUsers, resp.Data...)

		if resp.NextPage != nil && resp.NextPage.Path != "" {
			path = resp.NextPage.Path
		} else {
			path = ""
		}
	}

	return allUsers, nil
}
