package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/asana"
	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/db"
)

// Ensure docs package is imported for Swagger annotations
var _ = docs.ErrorResponse{}

// Valid task priorities
var validTaskPriorities = map[string]bool{
	"low":    true,
	"medium": true,
	"high":   true,
}

func isValidTaskPriority(p string) bool {
	return validTaskPriorities[p]
}

type goalLinkValidationError struct {
	message string
}

func (e goalLinkValidationError) Error() string {
	return e.message
}

func taskAccountInfos(rows []db.GetTaskAccountsRow) []TaskAccountInfo {
	if len(rows) == 0 {
		return []TaskAccountInfo{}
	}

	accounts := make([]TaskAccountInfo, 0, len(rows))
	for _, row := range rows {
		account := TaskAccountInfo{
			ID: uuidToString(row.ID),
		}
		if row.Name.Valid {
			account.Name = row.Name.String
		}
		accounts = append(accounts, account)
	}

	return accounts
}

func accountIDsFromRows(rows []db.GetTaskAccountsRow) []pgtype.UUID {
	accountIDs := make([]pgtype.UUID, 0, len(rows))
	for _, row := range rows {
		if row.ID.Valid {
			accountIDs = append(accountIDs, row.ID)
		}
	}
	return accountIDs
}

func (s *Server) effectiveTaskAccounts(ctx context.Context, task db.Task) ([]db.GetTaskAccountsRow, error) {
	accounts, err := s.queries.GetTaskAccounts(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	if len(accounts) > 0 {
		return accounts, nil
	}
	if !task.CompanyID.Valid {
		return []db.GetTaskAccountsRow{}, nil
	}

	company, err := s.queries.GetCompanyByID(ctx, task.CompanyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return []db.GetTaskAccountsRow{{ID: task.CompanyID}}, nil
		}
		return nil, err
	}

	return []db.GetTaskAccountsRow{{
		ID:   task.CompanyID,
		Name: company.Name,
	}}, nil
}

func (s *Server) validateTaskGoalLink(ctx context.Context, rawGoalID string, effectiveAccountIDs []pgtype.UUID) (pgtype.UUID, error) {
	if rawGoalID == "" || rawGoalID == "__clear__" {
		return pgtype.UUID{}, nil
	}
	if len(effectiveAccountIDs) != 1 {
		return pgtype.UUID{}, goalLinkValidationError{message: "goal-linked tasks must belong to exactly one account"}
	}

	goalID, err := parseUUID(rawGoalID)
	if err != nil {
		return pgtype.UUID{}, goalLinkValidationError{message: "invalid goal ID"}
	}

	goal, err := s.queries.GetAccountGoal(ctx, goalID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return pgtype.UUID{}, goalLinkValidationError{message: "goal not found"}
		}
		return pgtype.UUID{}, err
	}

	if uuidToString(goal.CompanyID) != uuidToString(effectiveAccountIDs[0]) {
		return pgtype.UUID{}, goalLinkValidationError{message: "goal does not belong to the task account"}
	}

	return goalID, nil
}

// TaskCommentResponse represents a task comment for the API
type TaskCommentResponse struct {
	ID         string    `json:"id"`
	AsanaGID   string    `json:"asanaGid"`
	AuthorGID  *string   `json:"authorGid"`
	AuthorName *string   `json:"authorName"`
	Text       *string   `json:"text"`
	HTMLText   *string   `json:"htmlText"`
	CreatedAt  time.Time `json:"createdAt"`
}

// TaskDetailResponse represents a task with comments for the API
type TaskDetailResponse struct {
	TaskResponse
	Comments []TaskCommentResponse `json:"comments"`
	Accounts []TaskAccountInfo     `json:"accounts"`
}

// TaskAccountInfo represents account info for a task
type TaskAccountInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TaskListItem represents a task in the list view with company info
type TaskListItem struct {
	ID                  string            `json:"id"`
	Title               string            `json:"title"`
	Description         *string           `json:"description,omitempty"`
	Status              string            `json:"status"`
	Priority            string            `json:"priority"`
	DueDate             *string           `json:"dueDate,omitempty"`
	AssigneeID          *string           `json:"assigneeId,omitempty"`
	AssigneeName        *string           `json:"assigneeName,omitempty"`
	ExternalAssignee    *string           `json:"externalAssignee,omitempty"`
	Tags                []string          `json:"tags"`
	Source              string            `json:"source"`
	SourceID            *string           `json:"sourceId,omitempty"`
	AsanaGID            *string           `json:"asanaGid,omitempty"`
	GoalID              *string           `json:"goalId"`
	CompanyID           string            `json:"companyId"`
	CompanyName         *string           `json:"companyName,omitempty"`
	CompanyHealthStatus *string           `json:"companyHealthStatus,omitempty"`
	Accounts            []TaskAccountInfo `json:"accounts"`
	CreatedAt           time.Time         `json:"createdAt"`
	UpdatedAt           time.Time         `json:"updatedAt"`
}

// TaskListStats represents stats for the task list header
type TaskListStats struct {
	Overdue  int64 `json:"overdue"`
	DueToday int64 `json:"dueToday"`
	Open     int64 `json:"open"`
}

// TaskListResponse represents the response for GET /api/tasks
type TaskListResponse struct {
	Tasks []TaskListItem `json:"tasks"`
	Stats TaskListStats  `json:"stats"`
	Total int64          `json:"total"`
}

// handleListTasks returns a filtered list of tasks across all accounts
//
//	@Summary		List tasks
//	@Description	Returns a filtered and paginated list of tasks across all accounts with stats
//	@Tags			tasks
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			status		query		string	false	"Status filter"		default(all)
//	@Param			priority	query		string	false	"Priority filter"	Enums(all, low, medium, high)	default(all)
//	@Param			accounts	query		string	false	"Comma-separated account IDs"
//	@Param			assignee	query		string	false	"Assignee filter (user UUID or '__unassigned__')"
//	@Param			company		query		string	false	"Company filter (company UUID, '__no_account__', or '__my_accounts__')"
//	@Param			q			query		string	false	"Search query"
//	@Param			limit		query		int		false	"Max results (1-200)"	default(50)
//	@Param			offset		query		int		false	"Pagination offset"		default(0)
//	@Success		200			{object}	TaskListResponse		"Tasks with stats"
//	@Failure		401			{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		500			{object}	docs.ErrorResponse		"Failed to list tasks"
//	@Router			/tasks [get]
func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "authentication required")
		return
	}

	// Parse query parameters
	query := r.URL.Query()
	statusFilter := query.Get("status")
	if statusFilter == "" {
		statusFilter = "all"
	}
	priorityFilter := query.Get("priority")
	if priorityFilter == "" {
		priorityFilter = "all"
	}
	accountIDs := query.Get("accounts")
	searchQuery := query.Get("q")
	assigneeFilter := query.Get("assignee")
	companyFilter := query.Get("company")

	limit := 50
	offset := 0
	if l := query.Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 200 {
			limit = parsed
		}
	}
	if o := query.Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	// Get user ID for "My Accounts" company filter
	// Using email as the user identifier since it's used for CSM owner matching
	userID := user.Email

	// Fetch filtered tasks
	params := db.ListTasksFilteredParams{
		UserID:         userID,
		StatusFilter:   statusFilter,
		PriorityFilter: priorityFilter,
		AccountIds:     accountIDs,
		SearchQuery:    searchQuery,
		AssigneeFilter: assigneeFilter,
		CompanyFilter:  companyFilter,
		RowLimit:       int32(limit),
		RowOffset:      int32(offset),
	}

	tasks, err := s.queries.ListTasksFiltered(ctx, params)
	if err != nil {
		s.logger.Error("failed to list tasks", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to list tasks")
		return
	}

	// Get total count
	countParams := db.CountTasksFilteredParams{
		UserID:         userID,
		StatusFilter:   statusFilter,
		PriorityFilter: priorityFilter,
		AccountIds:     accountIDs,
		SearchQuery:    searchQuery,
		AssigneeFilter: assigneeFilter,
		CompanyFilter:  companyFilter,
	}
	total, err := s.queries.CountTasksFiltered(ctx, countParams)
	if err != nil {
		s.logger.Error("failed to count tasks", "error", err)
		total = 0
	}

	// Get stats
	statsParams := db.GetTaskStatsParams{
		AssigneeFilter: assigneeFilter,
		CompanyFilter:  companyFilter,
		UserID:         userID,
	}
	stats, err := s.queries.GetTaskStats(ctx, statsParams)
	if err != nil {
		s.logger.Error("failed to get task stats", "error", err)
		stats = db.GetTaskStatsRow{}
	}

	// Build response
	items := make([]TaskListItem, 0, len(tasks))
	for _, t := range tasks {
		item := TaskListItem{
			ID:        uuidToString(t.ID),
			CompanyID: uuidToString(t.CompanyID),
			Tags:      t.Tags,
			Source:    t.Source,
			Accounts:  []TaskAccountInfo{},
		}

		// SourceID
		if t.SourceID != "" {
			item.SourceID = &t.SourceID
		}

		if t.Title.Valid {
			item.Title = t.Title.String
		} else {
			item.Title = "(Untitled)"
		}
		if t.Description.Valid {
			item.Description = &t.Description.String
		}
		if t.Status.Valid {
			item.Status = t.Status.String
		} else {
			item.Status = ""
		}
		if t.Priority.Valid {
			item.Priority = t.Priority.String
		} else {
			item.Priority = "medium"
		}
		if t.DueDate.Valid {
			dueStr := t.DueDate.Time.Format(time.RFC3339)
			item.DueDate = &dueStr
		}
		// Map assignee info
		if t.AssigneeID.Valid {
			assigneeID := uuidToString(t.AssigneeID)
			item.AssigneeID = &assigneeID
		}
		if t.AssigneeName.Valid {
			item.AssigneeName = &t.AssigneeName.String
		} else if t.OwnerName.Valid {
			// Fallback to owner name if no assignee selected
			item.AssigneeName = &t.OwnerName.String
		}
		if t.ExternalAssignee.Valid {
			item.ExternalAssignee = &t.ExternalAssignee.String
		}
		if t.AsanaGid.Valid {
			item.AsanaGID = &t.AsanaGid.String
		}
		if t.GoalID.Valid {
			goalID := uuidToString(t.GoalID)
			item.GoalID = &goalID
		}
		if t.CompanyName.Valid {
			item.CompanyName = &t.CompanyName.String
		}
		if t.CompanyHealthStatus.Valid {
			item.CompanyHealthStatus = &t.CompanyHealthStatus.String
		}
		if t.CreatedAt.Valid {
			item.CreatedAt = t.CreatedAt.Time
		}
		if t.UpdatedAt.Valid {
			item.UpdatedAt = t.UpdatedAt.Time
		}

		// Parse accounts JSON array from database
		if t.Accounts != nil {
			var accounts []TaskAccountInfo
			switch v := t.Accounts.(type) {
			case []byte:
				_ = json.Unmarshal(v, &accounts)
			case string:
				_ = json.Unmarshal([]byte(v), &accounts)
			case []interface{}:
				// pgx may return JSON arrays as []interface{}
				for _, acc := range v {
					if m, ok := acc.(map[string]interface{}); ok {
						info := TaskAccountInfo{}
						if id, ok := m["id"].(string); ok {
							info.ID = id
						}
						if name, ok := m["name"].(string); ok {
							info.Name = name
						}
						accounts = append(accounts, info)
					}
				}
			}
			if len(accounts) > 0 {
				item.Accounts = accounts
			}
		}

		items = append(items, item)
	}

	response := TaskListResponse{
		Tasks: items,
		Stats: TaskListStats{
			Overdue:  stats.Overdue,
			DueToday: stats.DueToday,
			Open:     stats.Open,
		},
		Total: total,
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleGetTask returns a single task with its comments
//
//	@Summary		Get task
//	@Description	Returns a single task with its comments by ID
//	@Tags			tasks
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Task ID (UUID)"
//	@Success		200	{object}	TaskDetailResponse		"Task with comments"
//	@Failure		400	{object}	docs.ErrorResponse		"Invalid task ID"
//	@Failure		404	{object}	docs.ErrorResponse		"Task not found"
//	@Router			/tasks/{id} [get]
func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid task ID")
		return
	}

	// Get the task
	task, err := s.queries.GetTaskByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "task not found")
		return
	}

	// Build task response
	response := TaskDetailResponse{
		TaskResponse: TaskResponse{
			ID:        uuidToString(task.ID),
			CompanyID: uuidToString(task.CompanyID),
			Tags:      task.Tags,
		},
		Comments: []TaskCommentResponse{},
		Accounts: []TaskAccountInfo{},
	}

	if task.Action.Valid {
		response.Title = task.Action.String
	} else {
		response.Title = "(Untitled)"
	}

	if task.Description.Valid {
		response.Description = &task.Description.String
	}

	if task.DueDate.Valid {
		dueStr := task.DueDate.Time.Format(time.RFC3339)
		response.DueDate = &dueStr
	}

	if task.Status.Valid {
		response.Status = task.Status.String
	} else {
		response.Status = ""
	}

	if task.Priority.Valid {
		response.Priority = task.Priority.String
	} else {
		response.Priority = "medium"
	}

	if task.OwnerSourceID.Valid {
		response.AssigneeName = &task.OwnerSourceID.String
	}

	// Include assignee fields
	if task.AssigneeID.Valid {
		assigneeIDStr := uuidToString(task.AssigneeID)
		response.AssigneeID = &assigneeIDStr
		// Look up assignee name if we have an assignee_id
		if user, err := s.queries.GetUserByID(ctx, task.AssigneeID); err == nil && user.Name.Valid {
			response.AssigneeName = &user.Name.String
		}
	}
	if task.ExternalAssignee.Valid {
		response.ExternalAssignee = &task.ExternalAssignee.String
	}

	if task.AsanaGid.Valid {
		response.AsanaGID = &task.AsanaGid.String
	}
	if task.GoalID.Valid {
		goalID := uuidToString(task.GoalID)
		response.GoalID = &goalID
	}

	// Source and SourceID
	response.Source = task.Source
	if task.SourceID != "" {
		response.SourceID = &task.SourceID
	}

	if task.CreatedAt.Valid {
		response.CreatedAt = task.CreatedAt.Time
	}
	if task.UpdatedAt.Valid {
		response.UpdatedAt = task.UpdatedAt.Time
	}

	accounts, err := s.effectiveTaskAccounts(ctx, task)
	if err != nil {
		s.logger.Warn("failed to fetch task accounts", "task_id", id, "error", err)
	} else {
		response.Accounts = taskAccountInfos(accounts)
	}

	// Get comments for this task
	comments, err := s.queries.ListTaskComments(ctx, uuid)
	if err != nil {
		s.logger.Warn("failed to fetch task comments", "error", err)
	} else {
		for _, c := range comments {
			comment := TaskCommentResponse{
				ID:       uuidToString(c.ID),
				AsanaGID: c.AsanaGid,
			}

			if c.AuthorGid.Valid {
				comment.AuthorGID = &c.AuthorGid.String
			}
			if c.AuthorName.Valid {
				comment.AuthorName = &c.AuthorName.String
			}
			if c.Text.Valid {
				comment.Text = &c.Text.String
			}
			if c.HtmlText.Valid {
				comment.HTMLText = &c.HtmlText.String
			}
			if c.CreatedAtAsana.Valid {
				comment.CreatedAt = c.CreatedAtAsana.Time
			} else {
				comment.CreatedAt = c.CreatedAt.Time
			}

			response.Comments = append(response.Comments, comment)
		}
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// UpdateTaskRequest represents a request to update a task
type UpdateTaskRequest struct {
	Status           *string `json:"status,omitempty"`
	Title            *string `json:"title,omitempty"`
	Description      *string `json:"description,omitempty"`
	Notes            *string `json:"notes,omitempty"` // Deprecated: use Description
	DueDate          *string `json:"dueDate,omitempty"`
	Priority         *string `json:"priority,omitempty"`
	AssigneeID       *string `json:"assigneeId,omitempty"`       // UUID of internal user, or "__clear__" to remove
	ExternalAssignee *string `json:"externalAssignee,omitempty"` // Name/email of external assignee, or "__clear__" to remove
	GoalID           *string `json:"goalId,omitempty"`           // Goal UUID, or "__clear__" to remove
}

// handleUpdateTask updates a task and syncs to Asana
//
//	@Summary		Update task
//	@Description	Updates a task's fields and syncs changes to Asana if linked
//	@Tags			tasks
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string				true	"Task ID (UUID)"
//	@Param			request	body		UpdateTaskRequest	true	"Task update fields"
//	@Success		200		{object}	TaskResponse			"Updated task"
//	@Failure		400		{object}	docs.ErrorResponse		"Invalid task ID or request body"
//	@Failure		404		{object}	docs.ErrorResponse		"Task not found"
//	@Failure		500		{object}	docs.ErrorResponse		"Failed to update task"
//	@Router			/tasks/{id} [patch]
func (s *Server) handleUpdateTask(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid task ID")
		return
	}

	// Parse request body
	var req UpdateTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate priority if provided
	if req.Priority != nil && *req.Priority != "" {
		if !isValidTaskPriority(*req.Priority) {
			s.errorResponse(w, http.StatusBadRequest, "invalid priority: must be low, medium, or high")
			return
		}
	}

	// Get the existing task first (for Asana sync)
	existingTask, err := s.queries.GetTaskByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "task not found")
		return
	}

	// Build update params - empty strings mean "don't change"
	title := ""
	if req.Title != nil {
		title = *req.Title
	}

	description := ""
	if req.Description != nil {
		description = *req.Description
	} else if req.Notes != nil {
		// Backward compatibility
		description = *req.Notes
	}

	status := ""
	if req.Status != nil {
		status = *req.Status
	}

	priority := ""
	if req.Priority != nil {
		priority = *req.Priority
	}

	// Parse due date
	var dueDateStr string
	if req.DueDate != nil {
		if *req.DueDate == "" {
			dueDateStr = "__clear__" // Signal to clear the due date
		} else {
			// Try parsing different date formats
			formats := []string{time.RFC3339, "2006-01-02"}
			for _, format := range formats {
				if t, err := time.Parse(format, *req.DueDate); err == nil {
					dueDateStr = t.Format(time.RFC3339)
					break
				}
			}
		}
	}

	// Handle assignee fields
	// When setting one, clear the other (they're mutually exclusive)
	assigneeID := ""
	externalAssignee := ""
	if req.AssigneeID != nil {
		if *req.AssigneeID == "" || *req.AssigneeID == "__clear__" {
			assigneeID = "__clear__"
		} else {
			assigneeID = *req.AssigneeID
			// Clear external assignee when setting internal
			externalAssignee = "__clear__"
		}
	}
	if req.ExternalAssignee != nil {
		if *req.ExternalAssignee == "" || *req.ExternalAssignee == "__clear__" {
			externalAssignee = "__clear__"
		} else {
			externalAssignee = *req.ExternalAssignee
			// Clear internal assignee when setting external
			assigneeID = "__clear__"
		}
	}

	goalID := ""
	if req.GoalID != nil {
		if *req.GoalID == "" || *req.GoalID == "__clear__" {
			goalID = "__clear__"
		} else {
			effectiveAccounts, err := s.effectiveTaskAccounts(ctx, existingTask)
			if err != nil {
				s.logger.Error("failed to resolve task accounts for goal link", "task_id", id, "error", err)
				s.errorResponse(w, http.StatusInternalServerError, "failed to update task")
				return
			}

			validatedGoalID, err := s.validateTaskGoalLink(ctx, *req.GoalID, accountIDsFromRows(effectiveAccounts))
			if err != nil {
				var validationErr goalLinkValidationError
				if errors.As(err, &validationErr) {
					s.errorResponse(w, http.StatusBadRequest, validationErr.Error())
					return
				}

				s.logger.Error("failed to validate task goal link", "task_id", id, "goal_id", *req.GoalID, "error", err)
				s.errorResponse(w, http.StatusInternalServerError, "failed to update task")
				return
			}
			goalID = uuidToString(validatedGoalID)
		}
	}

	// Update task using the comprehensive query
	updatedTask, err := s.queries.UpdateTaskFields(ctx, db.UpdateTaskFieldsParams{
		ID:               uuid,
		Action:           title,
		Description:      description,
		Status:           status,
		Priority:         priority,
		DueDate:          dueDateStr,
		AssigneeID:       assigneeID,
		ExternalAssignee: externalAssignee,
		GoalID:           goalID,
	})
	if err != nil {
		s.logger.Error("failed to update task", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to update task")
		return
	}

	// Sync to Asana if the task has an Asana GID
	if existingTask.AsanaGid.Valid && existingTask.AsanaGid.String != "" {
		go s.syncTaskToAsana(existingTask.AsanaGid.String, req)
	}

	// Build response
	response := TaskResponse{
		ID:        uuidToString(updatedTask.ID),
		CompanyID: uuidToString(updatedTask.CompanyID),
		Tags:      updatedTask.Tags,
	}

	if updatedTask.Action.Valid {
		response.Title = updatedTask.Action.String
	} else {
		response.Title = "(Untitled)"
	}

	if updatedTask.Description.Valid {
		response.Description = &updatedTask.Description.String
	}

	if updatedTask.DueDate.Valid {
		dueStr := updatedTask.DueDate.Time.Format(time.RFC3339)
		response.DueDate = &dueStr
	}

	if updatedTask.Status.Valid {
		response.Status = updatedTask.Status.String
	} else {
		response.Status = ""
	}

	if updatedTask.Priority.Valid {
		response.Priority = updatedTask.Priority.String
	} else {
		response.Priority = "medium"
	}

	if updatedTask.OwnerSourceID.Valid {
		response.AssigneeName = &updatedTask.OwnerSourceID.String
	}

	// Include assignee fields in response
	if updatedTask.AssigneeID.Valid {
		assigneeIDStr := uuidToString(updatedTask.AssigneeID)
		response.AssigneeID = &assigneeIDStr
		// Look up assignee name if we have an assignee_id
		if user, err := s.queries.GetUserByID(ctx, updatedTask.AssigneeID); err == nil && user.Name.Valid {
			response.AssigneeName = &user.Name.String
		}
	}
	if updatedTask.ExternalAssignee.Valid {
		response.ExternalAssignee = &updatedTask.ExternalAssignee.String
	}

	if updatedTask.AsanaGid.Valid {
		response.AsanaGID = &updatedTask.AsanaGid.String
	}
	if updatedTask.GoalID.Valid {
		goalID := uuidToString(updatedTask.GoalID)
		response.GoalID = &goalID
	}

	if updatedTask.CreatedAt.Valid {
		response.CreatedAt = updatedTask.CreatedAt.Time
	}
	if updatedTask.UpdatedAt.Valid {
		response.UpdatedAt = updatedTask.UpdatedAt.Time
	}

	// Audit log for task update
	user := getUserFromContext(ctx)
	if user != nil {
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionUpdate,
			ResourceType: audit.ResourceTask,
			ResourceID:   id,
			ResourceName: response.Title,
			Details:      map[string]interface{}{"status": req.Status, "title": req.Title},
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// CreateTaskRequest represents a request to create a new task
type CreateTaskRequest struct {
	// AccountIDs is the list of account IDs to associate with the task (optional)
	AccountIDs []string `json:"accountIds,omitempty"`
	// CompanyID is deprecated but kept for backward compatibility
	CompanyID        string  `json:"companyId,omitempty"`
	Title            string  `json:"title"`
	Description      *string `json:"description,omitempty"`
	DueDate          *string `json:"dueDate,omitempty"`
	Priority         *string `json:"priority,omitempty"`
	AssigneeID       *string `json:"assigneeId,omitempty"`
	ExternalAssignee *string `json:"externalAssignee,omitempty"`
	GoalID           *string `json:"goalId,omitempty"`
	// Assignee is deprecated, use AssigneeID or ExternalAssignee
	Assignee *string `json:"assignee,omitempty"`
}

// handleCreateTask creates a new task and syncs to Asana
//
//	@Summary		Create task
//	@Description	Creates a new task and syncs it to Asana asynchronously
//	@Tags			tasks
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		CreateTaskRequest	true	"Task creation fields"
//	@Success		201		{object}	TaskResponse			"Created task"
//	@Failure		400		{object}	docs.ErrorResponse		"Invalid request body or missing required fields"
//	@Failure		401		{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		500		{object}	docs.ErrorResponse		"Failed to create task"
//	@Router			/tasks [post]
func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "authentication required")
		return
	}

	// Parse request body
	var req CreateTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate required fields
	if req.Title == "" {
		s.errorResponse(w, http.StatusBadRequest, "title is required")
		return
	}

	// Handle backward compatibility: if CompanyID is set but AccountIDs is empty
	if req.CompanyID != "" && len(req.AccountIDs) == 0 {
		req.AccountIDs = []string{req.CompanyID}
	}

	// Parse account UUIDs (all are optional now)
	var accountUUIDs []pgtype.UUID
	for _, id := range req.AccountIDs {
		uuid, err := parseUUID(id)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "invalid account ID: "+id)
			return
		}
		accountUUIDs = append(accountUUIDs, uuid)
	}

	// Use first account as primary company_id for backward compatibility (can be null)
	var primaryCompanyID pgtype.UUID
	if len(accountUUIDs) > 0 {
		primaryCompanyID = accountUUIDs[0]
	}

	// Parse assignee UUID if provided
	var assigneeID pgtype.UUID
	if req.AssigneeID != nil && *req.AssigneeID != "" {
		uuid, err := parseUUID(*req.AssigneeID)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "invalid assignee ID")
			return
		}
		assigneeID = uuid
	}

	// Build create params using the new query with assignee support
	params := db.CreateTaskWithAssigneeParams{
		CompanyID:     primaryCompanyID,
		Action:        pgtype.Text{String: req.Title, Valid: true},
		Status:        pgtype.Text{String: "", Valid: true},
		Priority:      pgtype.Text{String: "medium", Valid: true},
		OwnerSourceID: pgtype.Text{String: user.Email, Valid: true}, // Set owner to current user for "My Tasks" filtering
	}

	if req.GoalID != nil && *req.GoalID != "" && *req.GoalID != "__clear__" {
		validatedGoalID, err := s.validateTaskGoalLink(ctx, *req.GoalID, accountUUIDs)
		if err != nil {
			var validationErr goalLinkValidationError
			if errors.As(err, &validationErr) {
				s.errorResponse(w, http.StatusBadRequest, validationErr.Error())
				return
			}

			s.logger.Error("failed to validate task goal link", "goal_id", *req.GoalID, "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "failed to create task")
			return
		}
		params.GoalID = validatedGoalID
	}

	if req.Description != nil && *req.Description != "" {
		params.Description = pgtype.Text{String: *req.Description, Valid: true}
	}

	if req.Priority != nil && *req.Priority != "" {
		if !isValidTaskPriority(*req.Priority) {
			s.errorResponse(w, http.StatusBadRequest, "invalid priority: must be low, medium, or high")
			return
		}
		params.Priority = pgtype.Text{String: *req.Priority, Valid: true}
	}

	// Handle assignee - prefer AssigneeID, fallback to deprecated Assignee field
	if assigneeID.Valid {
		params.AssigneeID = assigneeID
	}

	// Handle external assignee
	if req.ExternalAssignee != nil && *req.ExternalAssignee != "" {
		params.ExternalAssignee = pgtype.Text{String: *req.ExternalAssignee, Valid: true}
	}

	if req.DueDate != nil && *req.DueDate != "" {
		// Try parsing different date formats
		var dueTime time.Time
		formats := []string{time.RFC3339, "2006-01-02"}
		for _, format := range formats {
			if t, err := time.Parse(format, *req.DueDate); err == nil {
				dueTime = t
				break
			}
		}
		if !dueTime.IsZero() {
			params.DueDate = pgtype.Timestamptz{Time: dueTime, Valid: true}
		}
	}

	// Create the task
	task, err := s.queries.CreateTaskWithAssignee(ctx, params)
	if err != nil {
		s.logger.Error("failed to create task", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to create task")
		return
	}

	// Add task-account associations
	for _, accountUUID := range accountUUIDs {
		if err := s.queries.AddTaskAccount(ctx, db.AddTaskAccountParams{
			TaskID:    task.ID,
			CompanyID: accountUUID,
		}); err != nil {
			s.logger.Warn("failed to add task-account association", "taskId", task.ID, "accountId", accountUUID, "error", err)
		}
	}

	// Create in Asana asynchronously
	go s.createTaskInAsana(task, req)

	// Build response
	response := TaskResponse{
		ID:        uuidToString(task.ID),
		CompanyID: uuidToString(task.CompanyID),
		Tags:      task.Tags,
	}

	if task.Action.Valid {
		response.Title = task.Action.String
	}
	if task.Description.Valid {
		response.Description = &task.Description.String
	}
	if task.DueDate.Valid {
		dueStr := task.DueDate.Time.Format(time.RFC3339)
		response.DueDate = &dueStr
	}
	if task.Status.Valid {
		response.Status = task.Status.String
	} else {
		response.Status = ""
	}
	if task.Priority.Valid {
		response.Priority = task.Priority.String
	} else {
		response.Priority = "medium"
	}
	if task.AssigneeID.Valid {
		assigneeIDStr := uuidToString(task.AssigneeID)
		response.AssigneeID = &assigneeIDStr
	}
	if task.OwnerSourceID.Valid {
		response.AssigneeName = &task.OwnerSourceID.String
	}
	if task.ExternalAssignee.Valid {
		response.ExternalAssignee = &task.ExternalAssignee.String
	}
	if task.CreatedAt.Valid {
		response.CreatedAt = task.CreatedAt.Time
	}
	if task.UpdatedAt.Valid {
		response.UpdatedAt = task.UpdatedAt.Time
	}
	if task.GoalID.Valid {
		goalID := uuidToString(task.GoalID)
		response.GoalID = &goalID
	}

	// Audit log for task creation (user already obtained at start of handler)
	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    user.Email,
		UserName:     user.Name,
		Action:       audit.ActionCreate,
		ResourceType: audit.ResourceTask,
		ResourceID:   response.ID,
		ResourceName: req.Title,
		Details:      map[string]interface{}{"accountIds": req.AccountIDs, "title": req.Title},
		Request:      r,
	})

	s.jsonResponse(w, http.StatusCreated, response)
}

// createTaskInAsana creates a task in Asana and updates the local record with the Asana GID
func (s *Server) createTaskInAsana(task db.Task, req CreateTaskRequest) {
	token := os.Getenv("ASANA_TOKEN")
	workspaceID := os.Getenv("ASANA_WORKSPACE_ID")
	projectID := os.Getenv("ASANA_PROJECT_ID")

	if token == "" || workspaceID == "" || projectID == "" {
		s.logger.Warn("Asana not configured, skipping sync")
		return
	}

	client := asana.NewClient(token, workspaceID, projectID)

	// Build create request
	createReq := asana.CreateTaskRequest{
		Name:     req.Title,
		Projects: []string{projectID},
	}

	if req.Description != nil {
		createReq.Notes = *req.Description
	}

	if req.DueDate != nil {
		// Convert to YYYY-MM-DD format
		formats := []string{time.RFC3339, "2006-01-02"}
		for _, format := range formats {
			if t, err := time.Parse(format, *req.DueDate); err == nil {
				createReq.DueOn = t.Format("2006-01-02")
				break
			}
		}
	}

	// Initialize custom fields map
	customFields := make(map[string]interface{})
	ctx := context.Background()

	// Get company name for Customers field
	if task.CompanyID.Valid {
		company, err := s.queries.GetCompanyByID(ctx, task.CompanyID)
		if err == nil && company.Name.Valid {
			// Find the Customers custom field and set it
			field, err := client.FindCustomFieldByName(ctx, "Customers")
			if err == nil {
				for _, opt := range field.EnumOptions {
					if opt.Name == company.Name.String {
						if field.ResourceSubtype == "multi_enum" {
							customFields[field.GID] = []string{opt.GID}
						} else {
							customFields[field.GID] = opt.GID
						}
						break
					}
				}
			}
		}
	}

	// Set Priority custom field
	if req.Priority != nil && *req.Priority != "" {
		field, err := client.FindCustomFieldByName(ctx, "Priority")
		if err == nil {
			// Map our priority values to Asana enum options
			priorityMap := map[string]string{
				"low":    "Low",
				"medium": "Medium",
				"high":   "High",
			}
			asanaPriority := priorityMap[*req.Priority]
			if asanaPriority == "" {
				asanaPriority = *req.Priority // Use as-is if not in map
			}

			for _, opt := range field.EnumOptions {
				if strings.EqualFold(opt.Name, asanaPriority) {
					customFields[field.GID] = opt.GID
					break
				}
			}
		} else {
			s.logger.Warn("Priority custom field not found in Asana", "error", err)
		}
	}

	if len(customFields) > 0 {
		createReq.CustomFields = customFields
	}

	// Create in Asana
	asanaTask, err := client.CreateTask(ctx, createReq)
	if err != nil {
		s.logger.Error("failed to create task in Asana", "error", err)
		return
	}

	s.logger.Info("created task in Asana", "gid", asanaTask.GID, "name", asanaTask.Name)

	// Update local task with Asana GID
	if err := s.queries.UpdateTaskAsanaGID(ctx, db.UpdateTaskAsanaGIDParams{
		ID:       task.ID,
		AsanaGid: pgtype.Text{String: asanaTask.GID, Valid: true},
	}); err != nil {
		s.logger.Error("failed to update task with Asana GID", "error", err)
	}
}

// handleDeleteTask deletes a task
//
//	@Summary		Delete task
//	@Description	Deletes a task from the database and from Asana if linked
//	@Tags			tasks
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Param			id	path	string	true	"Task ID (UUID)"
//	@Success		204	"Task deleted successfully"
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid task ID"
//	@Failure		404	{object}	docs.ErrorResponse	"Task not found"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to delete task"
//	@Router			/tasks/{id} [delete]
func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid task ID")
		return
	}

	// Get the existing task first (for audit log and Asana deletion)
	existingTask, err := s.queries.GetTaskByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "task not found")
		return
	}

	// Delete the task from the database
	err = s.queries.DeleteTask(ctx, uuid)
	if err != nil {
		s.logger.Error("failed to delete task", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to delete task")
		return
	}

	// Delete from Asana if the task has an Asana GID
	if existingTask.AsanaGid.Valid && existingTask.AsanaGid.String != "" {
		go s.deleteTaskFromAsana(existingTask.AsanaGid.String)
	}

	// Audit log for task deletion
	user := getUserFromContext(ctx)
	taskTitle := "(Untitled)"
	if existingTask.Action.Valid {
		taskTitle = existingTask.Action.String
	}
	if user != nil {
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionDelete,
			ResourceType: audit.ResourceTask,
			ResourceID:   id,
			ResourceName: taskTitle,
			Details:      map[string]interface{}{"taskId": id},
			Request:      r,
		})
	}

	w.WriteHeader(http.StatusNoContent)
}

// deleteTaskFromAsana deletes a task from Asana
func (s *Server) deleteTaskFromAsana(asanaGID string) {
	token := os.Getenv("ASANA_TOKEN")
	workspaceID := os.Getenv("ASANA_WORKSPACE_ID")
	projectID := os.Getenv("ASANA_PROJECT_ID")

	if token == "" || workspaceID == "" || projectID == "" {
		s.logger.Warn("Asana not configured, skipping delete")
		return
	}

	client := asana.NewClient(token, workspaceID, projectID)

	ctx := context.Background()
	err := client.DeleteTask(ctx, asanaGID)
	if err != nil {
		s.logger.Error("failed to delete task from Asana", "gid", asanaGID, "error", err)
	} else {
		s.logger.Info("deleted task from Asana", "gid", asanaGID)
	}
}

// syncTaskToAsana syncs task changes to Asana in the background
func (s *Server) syncTaskToAsana(asanaGID string, req UpdateTaskRequest) {
	// Get Asana config from environment
	token := os.Getenv("ASANA_TOKEN")
	workspaceID := os.Getenv("ASANA_WORKSPACE_ID")
	projectID := os.Getenv("ASANA_PROJECT_ID")

	if token == "" || workspaceID == "" || projectID == "" {
		s.logger.Warn("Asana not configured, skipping sync")
		return
	}

	client := asana.NewClient(token, workspaceID, projectID)
	ctx := context.Background()

	// Build update request
	updateReq := asana.UpdateTaskRequest{}

	if req.Status != nil {
		updateReq.Completed = *req.Status == "completed"
	}
	if req.Title != nil {
		updateReq.Name = *req.Title
	}
	if req.Notes != nil {
		updateReq.Notes = *req.Notes
	}
	if req.DueDate != nil {
		// Parse and convert to YYYY-MM-DD format
		if t, err := time.Parse(time.RFC3339, *req.DueDate); err == nil {
			updateReq.DueOn = t.Format("2006-01-02")
		}
	}

	// Handle assignee - resolve internal user ID to Asana user GID
	if req.AssigneeID != nil {
		if *req.AssigneeID == "" || *req.AssigneeID == "__clear__" {
			// Clear the assignee by setting to empty string
			// Asana API expects "null" string to unassign
			updateReq.Assignee = "null"
		} else {
			// Look up the user by ID to get their email
			userUUID, err := parseUUID(*req.AssigneeID)
			if err == nil {
				user, err := s.queries.GetUserByID(ctx, userUUID)
				if err == nil {
					// Try to find matching Asana user by email
					asanaUsers, err := client.ListWorkspaceUsers(ctx)
					if err == nil {
						for _, au := range asanaUsers {
							if strings.EqualFold(au.Email, user.Email) {
								updateReq.Assignee = au.GID
								s.logger.Debug("resolved assignee to Asana user", "email", user.Email, "asanaGid", au.GID)
								break
							}
						}
						if updateReq.Assignee == "" {
							s.logger.Warn("could not find Asana user for assignee", "email", user.Email)
						}
					} else {
						s.logger.Warn("failed to list Asana users for assignee resolution", "error", err)
					}
				} else {
					s.logger.Warn("failed to get user for assignee sync", "userId", *req.AssigneeID, "error", err)
				}
			}
		}
	}

	// Update in Asana
	_, err := client.UpdateTask(ctx, asanaGID, updateReq)
	if err != nil {
		s.logger.Error("failed to sync task to Asana", "gid", asanaGID, "error", err)
	} else {
		s.logger.Info("synced task to Asana", "gid", asanaGID)
	}
}

// ActiveUserResponse represents a user available for task assignment
type ActiveUserResponse struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

// handleListActiveUsers returns a list of active users for task assignment
//
//	@Summary		List active users
//	@Description	Returns a list of active users available for task assignment
//	@Tags			users
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{array}		ActiveUserResponse	"List of active users"
//	@Failure		401	{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to list users"
//	@Router			/users/active [get]
func (s *Server) handleListActiveUsers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	users, err := s.queries.ListActiveUsersForAssignment(ctx)
	if err != nil {
		s.logger.Error("failed to list active users", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to list users")
		return
	}

	response := make([]ActiveUserResponse, 0, len(users))
	for _, u := range users {
		user := ActiveUserResponse{
			ID:    uuidToString(u.ID),
			Email: u.Email,
		}
		if u.Name.Valid {
			user.Name = u.Name.String
		} else {
			user.Name = u.Email // Fallback to email if no name
		}
		response = append(response, user)
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// TaskFilterAssignee represents an assignee option for task filtering
type TaskFilterAssignee struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// TaskFilterCompany represents a company option for task filtering
type TaskFilterCompany struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TasksFilterOptionsResponse represents filter dropdown options for the tasks page
type TasksFilterOptionsResponse struct {
	Assignees []TaskFilterAssignee `json:"assignees"`
	Companies []TaskFilterCompany  `json:"companies"`
}

// handleGetTasksFilterOptions returns available filter options for the tasks page
//
//	@Summary		Get task filter options
//	@Description	Returns available filter options including assignees and companies with tasks
//	@Tags			tasks
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200		{object}	TasksFilterOptionsResponse	"Filter options"
//	@Failure		401		{object}	docs.ErrorResponse			"Authentication required"
//	@Failure		500		{object}	docs.ErrorResponse			"Failed to get filter options"
//	@Router			/tasks/filter-options [get]
func (s *Server) handleGetTasksFilterOptions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "authentication required")
		return
	}

	// Get filter options from database
	optionsRaw, err := s.queries.GetTasksFilterOptions(ctx)
	if err != nil {
		s.logger.Error("failed to get task filter options", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to get filter options")
		return
	}

	// Parse JSON arrays from query result
	var assignees []TaskFilterAssignee
	var companies []TaskFilterCompany

	if optionsRaw.Assignees != nil {
		switch v := optionsRaw.Assignees.(type) {
		case []byte:
			if err := json.Unmarshal(v, &assignees); err != nil {
				s.logger.Warn("failed to unmarshal assignees JSON", "error", err)
			}
		case string:
			if err := json.Unmarshal([]byte(v), &assignees); err != nil {
				s.logger.Warn("failed to unmarshal assignees JSON", "error", err)
			}
		case []interface{}:
			for _, item := range v {
				if m, ok := item.(map[string]interface{}); ok {
					a := TaskFilterAssignee{}
					if id, ok := m["id"].(string); ok {
						a.ID = id
					}
					if name, ok := m["name"].(string); ok {
						a.Name = name
					}
					if email, ok := m["email"].(string); ok {
						a.Email = email
					}
					assignees = append(assignees, a)
				}
			}
		}
	}

	if optionsRaw.Companies != nil {
		switch v := optionsRaw.Companies.(type) {
		case []byte:
			if err := json.Unmarshal(v, &companies); err != nil {
				s.logger.Warn("failed to unmarshal companies JSON", "error", err)
			}
		case string:
			if err := json.Unmarshal([]byte(v), &companies); err != nil {
				s.logger.Warn("failed to unmarshal companies JSON", "error", err)
			}
		case []interface{}:
			for _, item := range v {
				if m, ok := item.(map[string]interface{}); ok {
					c := TaskFilterCompany{}
					if id, ok := m["id"].(string); ok {
						c.ID = id
					}
					if name, ok := m["name"].(string); ok {
						c.Name = name
					}
					companies = append(companies, c)
				}
			}
		}
	}

	// Ensure current user is included in assignees (even if they have no tasks assigned)
	currentUserIncluded := false
	for _, a := range assignees {
		if a.Email == user.Email {
			currentUserIncluded = true
			break
		}
	}
	if !currentUserIncluded {
		// Look up current user's ID from database
		dbUser, err := s.queries.GetUserByEmail(ctx, user.Email)
		if err != nil {
			s.logger.Warn("failed to fetch current user for filter inclusion", "email", user.Email, "error", err)
		} else {
			var userName string
			if dbUser.Name.Valid {
				userName = dbUser.Name.String
			} else if dbUser.FirstName.Valid && dbUser.LastName.Valid {
				userName = dbUser.FirstName.String + " " + dbUser.LastName.String
			} else {
				userName = user.Email
			}
			assignees = append(assignees, TaskFilterAssignee{
				ID:    uuidToString(dbUser.ID),
				Name:  userName,
				Email: user.Email,
			})
		}
	}

	response := TasksFilterOptionsResponse{
		Assignees: assignees,
		Companies: companies,
	}

	// Ensure non-nil arrays
	if response.Assignees == nil {
		response.Assignees = []TaskFilterAssignee{}
	}
	if response.Companies == nil {
		response.Companies = []TaskFilterCompany{}
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// CreateTaskCommentRequest represents a request to create a task comment
type CreateTaskCommentRequest struct {
	Text string `json:"text"`
}

// handleCreateTaskComment creates a new comment on a task
//
//	@Summary		Create task comment
//	@Description	Creates a new comment on a task and syncs to Asana if linked
//	@Tags			tasks
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Task ID (UUID)"
//	@Param			request	body		CreateTaskCommentRequest	true	"Comment text"
//	@Success		201		{object}	TaskCommentResponse			"Created comment"
//	@Failure		400		{object}	docs.ErrorResponse			"Invalid request"
//	@Failure		404		{object}	docs.ErrorResponse			"Task not found"
//	@Failure		500		{object}	docs.ErrorResponse			"Failed to create comment"
//	@Router			/tasks/{id}/comments [post]
func (s *Server) handleCreateTaskComment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse task UUID
	taskUUID, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid task ID")
		return
	}

	// Parse request body
	var req CreateTaskCommentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if strings.TrimSpace(req.Text) == "" {
		s.errorResponse(w, http.StatusBadRequest, "comment text is required")
		return
	}

	// Get the task to check if it exists and has an Asana GID
	task, err := s.queries.GetTaskByID(ctx, taskUUID)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "task not found")
		return
	}

	// Get current user for author info
	user := getUserFromContext(ctx)
	var authorName string
	if user != nil {
		authorName = user.Name
	}

	// Generate a local asana_gid (will be updated after Asana sync)
	localGID := "local-" + uuidToString(taskUUID) + "-" + time.Now().Format("20060102150405")
	now := time.Now()

	// Create comment in database
	comment, err := s.queries.CreateTaskComment(ctx, db.CreateTaskCommentParams{
		TaskID:         taskUUID,
		AsanaGid:       localGID,
		AuthorGid:      pgtype.Text{}, // Will be set after Asana sync
		AuthorName:     pgtype.Text{String: authorName, Valid: authorName != ""},
		Text:           pgtype.Text{String: req.Text, Valid: true},
		HtmlText:       pgtype.Text{}, // Plain text for now
		CreatedAtAsana: pgtype.Timestamptz{Time: now, Valid: true},
	})
	if err != nil {
		s.logger.Error("failed to create comment", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to create comment")
		return
	}

	// Sync to Asana if the task has an Asana GID
	if task.AsanaGid.Valid && task.AsanaGid.String != "" {
		go s.syncCommentToAsana(comment.ID, task.AsanaGid.String, req.Text)
	}

	// Build response
	response := TaskCommentResponse{
		ID:        uuidToString(comment.ID),
		AsanaGID:  comment.AsanaGid,
		CreatedAt: now,
	}
	if comment.AuthorName.Valid {
		response.AuthorName = &comment.AuthorName.String
	}
	if comment.Text.Valid {
		response.Text = &comment.Text.String
	}

	// Audit log
	if user != nil {
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionCreate,
			ResourceType: "task_comment",
			ResourceID:   uuidToString(comment.ID),
			ResourceName: "Comment on task",
			Details:      map[string]interface{}{"task_id": id, "text_preview": truncateString(req.Text, 50)},
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusCreated, response)
}

// syncCommentToAsana syncs a comment to Asana in the background
func (s *Server) syncCommentToAsana(commentID pgtype.UUID, taskAsanaGID string, text string) {
	token := os.Getenv("ASANA_TOKEN")
	workspaceID := os.Getenv("ASANA_WORKSPACE_ID")
	projectID := os.Getenv("ASANA_PROJECT_ID")

	if token == "" || workspaceID == "" || projectID == "" {
		s.logger.Warn("Asana not configured, skipping comment sync")
		return
	}

	client := asana.NewClient(token, workspaceID, projectID)
	ctx := context.Background()

	story, err := client.CreateTaskComment(ctx, taskAsanaGID, text)
	if err != nil {
		s.logger.Error("failed to sync comment to Asana", "taskGid", taskAsanaGID, "error", err)
		return
	}

	// Update the comment with the Asana GID
	err = s.queries.UpdateTaskCommentAsanaGID(ctx, db.UpdateTaskCommentAsanaGIDParams{
		ID:       commentID,
		AsanaGid: story.GID,
	})
	if err != nil {
		s.logger.Error("failed to update comment Asana GID", "commentId", uuidToString(commentID), "error", err)
	} else {
		s.logger.Info("synced comment to Asana", "commentId", uuidToString(commentID), "asanaGid", story.GID)
	}
}
