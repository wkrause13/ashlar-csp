package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/db"
)

// Ensure docs package is imported for swagger annotations
var _ = docs.ErrorResponse{}

// TicketResponse represents a ticket for the API
type TicketResponse struct {
	ID               string    `json:"id"`
	TicketID         string    `json:"ticketId"`
	Subject          string    `json:"subject"`
	Description      *string   `json:"description"`
	Status           string    `json:"status"`
	Priority         *string   `json:"priority"`
	RequesterEmail   *string   `json:"requesterEmail"`
	RequesterName    *string   `json:"requesterName"`
	AssigneeName     *string   `json:"assigneeName"`
	OrganizationName *string   `json:"organizationName"`
	URL              *string   `json:"url"`
	Tags             []string  `json:"tags"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

// ticketRow interface abstracts over different sqlc-generated ticket row types.
// All ticket query results (search, open, closed, all) implement this interface.
type ticketRow interface {
	GetID() pgtype.UUID
	GetTicketID() string
	GetSubject() pgtype.Text
	GetDescription() pgtype.Text
	GetStatus() string
	GetPriority() pgtype.Text
	GetRequesterEmail() pgtype.Text
	GetRequesterName() pgtype.Text
	GetAssigneeName() pgtype.Text
	GetOrganizationName() pgtype.Text
	GetUrl() pgtype.Text
	GetTags() []string
	GetZendeskCreatedAt() pgtype.Timestamptz
	GetZendeskUpdatedAt() pgtype.Timestamptz
}

// buildTicketResponse converts a ticketRow to a TicketResponse.
// This eliminates duplication across the 4 different ticket query handlers.
func buildTicketResponse(t ticketRow) TicketResponse {
	ticket := TicketResponse{
		ID:       uuidToString(t.GetID()),
		TicketID: t.GetTicketID(),
		Status:   t.GetStatus(),
		Tags:     t.GetTags(),
	}

	if subject := t.GetSubject(); subject.Valid {
		ticket.Subject = subject.String
	}
	if desc := t.GetDescription(); desc.Valid {
		ticket.Description = &desc.String
	}
	if priority := t.GetPriority(); priority.Valid {
		ticket.Priority = &priority.String
	}
	if email := t.GetRequesterEmail(); email.Valid {
		ticket.RequesterEmail = &email.String
	}
	if name := t.GetRequesterName(); name.Valid {
		ticket.RequesterName = &name.String
	}
	if assignee := t.GetAssigneeName(); assignee.Valid {
		ticket.AssigneeName = &assignee.String
	}
	if org := t.GetOrganizationName(); org.Valid {
		ticket.OrganizationName = &org.String
	}
	if url := t.GetUrl(); url.Valid {
		ticket.URL = &url.String
	}
	if created := t.GetZendeskCreatedAt(); created.Valid {
		ticket.CreatedAt = created.Time
	}
	if updated := t.GetZendeskUpdatedAt(); updated.Valid {
		ticket.UpdatedAt = updated.Time
	}

	return ticket
}

// Adapter types to implement ticketRow interface for each sqlc-generated type.
// These are thin wrappers that provide the interface methods.

type searchTicketAdapter struct{ db.SearchTicketsByCompanyRow }

func (a searchTicketAdapter) GetID() pgtype.UUID                      { return a.ID }
func (a searchTicketAdapter) GetTicketID() string                     { return a.TicketID }
func (a searchTicketAdapter) GetSubject() pgtype.Text                 { return a.Subject }
func (a searchTicketAdapter) GetDescription() pgtype.Text             { return a.Description }
func (a searchTicketAdapter) GetStatus() string                       { return a.Status }
func (a searchTicketAdapter) GetPriority() pgtype.Text                { return a.Priority }
func (a searchTicketAdapter) GetRequesterEmail() pgtype.Text          { return a.RequesterEmail }
func (a searchTicketAdapter) GetRequesterName() pgtype.Text           { return a.RequesterName }
func (a searchTicketAdapter) GetAssigneeName() pgtype.Text            { return a.AssigneeName }
func (a searchTicketAdapter) GetOrganizationName() pgtype.Text        { return a.OrganizationName }
func (a searchTicketAdapter) GetUrl() pgtype.Text                     { return a.Url }
func (a searchTicketAdapter) GetTags() []string                       { return a.Tags }
func (a searchTicketAdapter) GetZendeskCreatedAt() pgtype.Timestamptz { return a.ZendeskCreatedAt }
func (a searchTicketAdapter) GetZendeskUpdatedAt() pgtype.Timestamptz { return a.ZendeskUpdatedAt }

type openTicketAdapter struct{ db.ListOpenTicketsByCompanyRow }

func (a openTicketAdapter) GetID() pgtype.UUID                      { return a.ID }
func (a openTicketAdapter) GetTicketID() string                     { return a.TicketID }
func (a openTicketAdapter) GetSubject() pgtype.Text                 { return a.Subject }
func (a openTicketAdapter) GetDescription() pgtype.Text             { return a.Description }
func (a openTicketAdapter) GetStatus() string                       { return a.Status }
func (a openTicketAdapter) GetPriority() pgtype.Text                { return a.Priority }
func (a openTicketAdapter) GetRequesterEmail() pgtype.Text          { return a.RequesterEmail }
func (a openTicketAdapter) GetRequesterName() pgtype.Text           { return a.RequesterName }
func (a openTicketAdapter) GetAssigneeName() pgtype.Text            { return a.AssigneeName }
func (a openTicketAdapter) GetOrganizationName() pgtype.Text        { return a.OrganizationName }
func (a openTicketAdapter) GetUrl() pgtype.Text                     { return a.Url }
func (a openTicketAdapter) GetTags() []string                       { return a.Tags }
func (a openTicketAdapter) GetZendeskCreatedAt() pgtype.Timestamptz { return a.ZendeskCreatedAt }
func (a openTicketAdapter) GetZendeskUpdatedAt() pgtype.Timestamptz { return a.ZendeskUpdatedAt }

type closedTicketAdapter struct {
	db.ListClosedTicketsByCompanyRow
}

func (a closedTicketAdapter) GetID() pgtype.UUID                      { return a.ID }
func (a closedTicketAdapter) GetTicketID() string                     { return a.TicketID }
func (a closedTicketAdapter) GetSubject() pgtype.Text                 { return a.Subject }
func (a closedTicketAdapter) GetDescription() pgtype.Text             { return a.Description }
func (a closedTicketAdapter) GetStatus() string                       { return a.Status }
func (a closedTicketAdapter) GetPriority() pgtype.Text                { return a.Priority }
func (a closedTicketAdapter) GetRequesterEmail() pgtype.Text          { return a.RequesterEmail }
func (a closedTicketAdapter) GetRequesterName() pgtype.Text           { return a.RequesterName }
func (a closedTicketAdapter) GetAssigneeName() pgtype.Text            { return a.AssigneeName }
func (a closedTicketAdapter) GetOrganizationName() pgtype.Text        { return a.OrganizationName }
func (a closedTicketAdapter) GetUrl() pgtype.Text                     { return a.Url }
func (a closedTicketAdapter) GetTags() []string                       { return a.Tags }
func (a closedTicketAdapter) GetZendeskCreatedAt() pgtype.Timestamptz { return a.ZendeskCreatedAt }
func (a closedTicketAdapter) GetZendeskUpdatedAt() pgtype.Timestamptz { return a.ZendeskUpdatedAt }

type allTicketAdapter struct{ db.ListTicketsByCompanyRow }

func (a allTicketAdapter) GetID() pgtype.UUID                      { return a.ID }
func (a allTicketAdapter) GetTicketID() string                     { return a.TicketID }
func (a allTicketAdapter) GetSubject() pgtype.Text                 { return a.Subject }
func (a allTicketAdapter) GetDescription() pgtype.Text             { return a.Description }
func (a allTicketAdapter) GetStatus() string                       { return a.Status }
func (a allTicketAdapter) GetPriority() pgtype.Text                { return a.Priority }
func (a allTicketAdapter) GetRequesterEmail() pgtype.Text          { return a.RequesterEmail }
func (a allTicketAdapter) GetRequesterName() pgtype.Text           { return a.RequesterName }
func (a allTicketAdapter) GetAssigneeName() pgtype.Text            { return a.AssigneeName }
func (a allTicketAdapter) GetOrganizationName() pgtype.Text        { return a.OrganizationName }
func (a allTicketAdapter) GetUrl() pgtype.Text                     { return a.Url }
func (a allTicketAdapter) GetTags() []string                       { return a.Tags }
func (a allTicketAdapter) GetZendeskCreatedAt() pgtype.Timestamptz { return a.ZendeskCreatedAt }
func (a allTicketAdapter) GetZendeskUpdatedAt() pgtype.Timestamptz { return a.ZendeskUpdatedAt }

// handleGetCompanyTickets returns Zendesk tickets for a company
// GET /api/companies/{id}/tickets
// Supports full-text search via the "search" query parameter
//
//	@Summary		List company tickets
//	@Description	Returns Zendesk tickets associated with a company. Supports filtering by status and full-text search.
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id		path		string	true	"Company UUID"
//	@Param			limit	query		int		false	"Page size"				default(50)
//	@Param			offset	query		int		false	"Page offset"			default(0)
//	@Param			status	query		string	false	"Filter by status: open, closed, all"	default(open)
//	@Param			search	query		string	false	"Full-text search query"
//	@Success		200		{array}		TicketResponse
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid company ID or search query"
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/companies/{id}/tickets [get]
func (s *Server) handleGetCompanyTickets(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse limit, offset, and status filter
	limit := 50
	offset := 0
	statusFilter := r.URL.Query().Get("status") // "open", "closed", or "all"
	searchQuery := r.URL.Query().Get("search")

	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	// Parse UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid company ID")
		return
	}

	// Build response
	response := make([]TicketResponse, 0)

	// If search query is provided, use FTS
	if searchQuery != "" {
		// Validate search query length
		if len(searchQuery) > MaxSearchQueryLength {
			s.errorResponse(w, http.StatusBadRequest, "Search query too long")
			return
		}

		searchResults, err := s.queries.SearchTicketsByCompany(ctx, db.SearchTicketsByCompanyParams{
			CompanyID:          uuid,
			WebsearchToTsquery: searchQuery,
			Limit:              int32(limit),
			Offset:             int32(offset),
		})
		if err != nil {
			s.logger.Error("failed to search tickets", "error", err, "query", searchQuery)
			s.errorResponse(w, http.StatusBadRequest, "Invalid search query")
			return
		}

		for _, t := range searchResults {
			response = append(response, buildTicketResponse(searchTicketAdapter{t}))
		}
	} else if statusFilter == "open" || statusFilter == "" {
		// Fetch open tickets
		tickets, err := s.queries.ListOpenTicketsByCompany(ctx, db.ListOpenTicketsByCompanyParams{
			CompanyID: uuid,
			Limit:     int32(limit),
			Offset:    int32(offset),
		})
		if err != nil {
			s.logger.Error("failed to fetch tickets", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "failed to fetch tickets")
			return
		}

		for _, t := range tickets {
			response = append(response, buildTicketResponse(openTicketAdapter{t}))
		}
	} else if statusFilter == "closed" {
		// Fetch closed tickets
		tickets, err := s.queries.ListClosedTicketsByCompany(ctx, db.ListClosedTicketsByCompanyParams{
			CompanyID: uuid,
			Limit:     int32(limit),
			Offset:    int32(offset),
		})
		if err != nil {
			s.logger.Error("failed to fetch tickets", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "failed to fetch tickets")
			return
		}

		for _, t := range tickets {
			response = append(response, buildTicketResponse(closedTicketAdapter{t}))
		}
	} else {
		// Fetch all tickets
		tickets, err := s.queries.ListTicketsByCompany(ctx, db.ListTicketsByCompanyParams{
			CompanyID: uuid,
			Limit:     int32(limit),
			Offset:    int32(offset),
		})
		if err != nil {
			s.logger.Error("failed to fetch tickets", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "failed to fetch tickets")
			return
		}

		for _, t := range tickets {
			response = append(response, buildTicketResponse(allTicketAdapter{t}))
		}
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// TaskResponse represents a task for the API
type TaskResponse struct {
	ID               string    `json:"id"`
	Title            string    `json:"title"`
	Description      *string   `json:"description"`
	DueDate          *string   `json:"dueDate"`
	Status           string    `json:"status"`
	Priority         string    `json:"priority"`
	AssigneeID       *string   `json:"assigneeId"`
	AssigneeName     *string   `json:"assigneeName"`
	ExternalAssignee *string   `json:"externalAssignee"`
	CompanyID        string    `json:"companyId"`
	ContactID        *string   `json:"contactId"`
	AsanaGID         *string   `json:"asanaGid"`
	GoalID           *string   `json:"goalId"`
	Tags             []string  `json:"tags"`
	Source           string    `json:"source"`
	SourceID         *string   `json:"sourceId,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

// handleGetCompanyTasks returns tasks for a company
// GET /api/companies/{id}/tasks
//
//	@Summary		List company tasks
//	@Description	Returns tasks associated with a company from Asana.
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id		path		string	true	"Company UUID"
//	@Param			limit	query		int		false	"Page size"		default(100)
//	@Param			offset	query		int		false	"Page offset"	default(0)
//	@Success		200		{array}		TaskResponse
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid company ID"
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/companies/{id}/tasks [get]
func (s *Server) handleGetCompanyTasks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse limit and offset
	limit := 100
	offset := 0
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	// Parse UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid company ID")
		return
	}

	// Fetch tasks for this company
	tasks, err := s.queries.ListTasksByCompanyWithDetails(ctx, db.ListTasksByCompanyWithDetailsParams{
		CompanyID: uuid,
		Limit:     int32(limit),
		Offset:    int32(offset),
	})
	if err != nil {
		s.logger.Error("failed to fetch tasks", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch tasks")
		return
	}

	// Convert to API response
	response := make([]TaskResponse, 0, len(tasks))
	for _, t := range tasks {
		task := TaskResponse{
			ID:        uuidToString(t.ID),
			CompanyID: id,
			Tags:      t.Tags,
		}

		// Title from action field
		if t.Action.Valid {
			task.Title = t.Action.String
		} else {
			task.Title = "(Untitled)"
		}

		// Description
		if t.Description.Valid && t.Description.String != "" {
			task.Description = &t.Description.String
		}

		// Due date
		if t.DueDate.Valid {
			dueStr := t.DueDate.Time.Format(time.RFC3339)
			task.DueDate = &dueStr
		}

		// Status - map to frontend expected values
		if t.Status.Valid {
			switch t.Status.String {
			case "complete":
				task.Status = "complete"
			case "in_progress":
				task.Status = "in_progress"
			case "blocked":
				task.Status = "blocked"
			default:
				task.Status = ""
			}
		} else {
			task.Status = ""
		}

		// Priority
		if t.Priority.Valid && t.Priority.String != "" {
			task.Priority = t.Priority.String
		} else {
			task.Priority = "medium"
		}

		// Assignee from owner_source_id (fallback)
		if t.OwnerSourceID.Valid && t.OwnerSourceID.String != "" {
			task.AssigneeName = &t.OwnerSourceID.String
		}

		// AssigneeID and lookup name
		if t.AssigneeID.Valid {
			assigneeIDStr := uuidToString(t.AssigneeID)
			task.AssigneeID = &assigneeIDStr
			// Look up assignee name if we have an assignee_id
			if user, err := s.queries.GetUserByID(ctx, t.AssigneeID); err == nil && user.Name.Valid {
				task.AssigneeName = &user.Name.String
			}
		}

		// External Assignee
		if t.ExternalAssignee.Valid && t.ExternalAssignee.String != "" {
			task.ExternalAssignee = &t.ExternalAssignee.String
		}

		// Asana GID
		if t.AsanaGid.Valid {
			task.AsanaGID = &t.AsanaGid.String
		}
		if t.GoalID.Valid {
			goalID := uuidToString(t.GoalID)
			task.GoalID = &goalID
		}

		// Source and SourceID
		task.Source = t.Source
		if t.SourceID != "" {
			task.SourceID = &t.SourceID
		}

		// Timestamps
		if t.CreatedAt.Valid {
			task.CreatedAt = t.CreatedAt.Time
		}
		if t.UpdatedAt.Valid {
			task.UpdatedAt = t.UpdatedAt.Time
		}

		response = append(response, task)
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// AttachmentResponse represents a Zendesk ticket attachment
type AttachmentResponse struct {
	ID          string `json:"id"`
	FileName    string `json:"fileName"`
	ContentType string `json:"contentType"`
	SizeBytes   int64  `json:"sizeBytes"`
}

// CommentResponse represents a ticket comment for the API
type CommentResponse struct {
	ID          string               `json:"id"`
	CommentID   string               `json:"commentId"`
	AuthorID    *string              `json:"authorId"`
	AuthorName  *string              `json:"authorName"`
	AuthorEmail *string              `json:"authorEmail"`
	Body        *string              `json:"body"`
	HtmlBody    *string              `json:"htmlBody"`
	IsPublic    bool                 `json:"isPublic"`
	CreatedAt   time.Time            `json:"createdAt"`
	Attachments []AttachmentResponse `json:"attachments,omitempty"`
}

// GithubIssueResponse represents a GitHub issue for the API
type GithubIssueResponse struct {
	ID              string                 `json:"id"`
	AsanaGID        string                 `json:"asanaGid"`
	Title           string                 `json:"title"`
	Description     *string                `json:"description"`
	Completed       bool                   `json:"completed"`
	CompletedAt     *string                `json:"completedAt"`
	DueDate         *string                `json:"dueDate"`
	AssigneeName    *string                `json:"assigneeName"`
	CompanyID       *string                `json:"companyId"`
	CompanyName     *string                `json:"companyName"`
	Tags            []string               `json:"tags"`
	CustomFields    map[string]interface{} `json:"customFields"`
	AsanaCreatedAt  *string                `json:"asanaCreatedAt"`
	AsanaModifiedAt *string                `json:"asanaModifiedAt"`
	CreatedAt       time.Time              `json:"createdAt"`
	UpdatedAt       time.Time              `json:"updatedAt"`
}

// handleGetCompanyGithubIssues returns GitHub issues for a company
// GET /api/companies/{id}/github-issues
//
//	@Summary		List company GitHub issues
//	@Description	Returns GitHub issues (tracked via Asana) associated with a company.
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id		path		string	true	"Company UUID"
//	@Param			limit	query		int		false	"Page size"		default(100)
//	@Param			offset	query		int		false	"Page offset"	default(0)
//	@Success		200		{array}		GithubIssueResponse
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid company ID"
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/companies/{id}/github-issues [get]
func (s *Server) handleGetCompanyGithubIssues(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse limit and offset
	limit := 100
	offset := 0
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	// Parse UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid company ID")
		return
	}

	// Fetch GitHub issues for this company from dedicated table
	issues, err := s.queries.ListGithubIssuesByCompanyID(ctx, db.ListGithubIssuesByCompanyIDParams{
		CompanyID: uuid,
		Limit:     int32(limit),
		Offset:    int32(offset),
	})
	if err != nil {
		s.logger.Error("failed to fetch GitHub issues", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch GitHub issues")
		return
	}

	// Convert to API response
	response := make([]GithubIssueResponse, 0, len(issues))
	for _, gi := range issues {
		response = append(response, githubIssueResponseFromRow(gi))
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// githubIssueResponseFromRow converts a db.GithubIssue row to the API
// response shape. Shared by the list and single-fetch handlers.
func githubIssueResponseFromRow(gi db.GithubIssue) GithubIssueResponse {
	issue := GithubIssueResponse{
		ID:        uuidToString(gi.ID),
		AsanaGID:  gi.AsanaGid,
		Title:     gi.Name,
		Completed: gi.Completed.Bool,
		Tags:      gi.Tags,
	}

	if gi.Notes.Valid && gi.Notes.String != "" {
		issue.Description = &gi.Notes.String
	}
	if gi.CompletedAt.Valid {
		completedStr := gi.CompletedAt.Time.Format(time.RFC3339)
		issue.CompletedAt = &completedStr
	}
	if gi.DueOn.Valid {
		dueStr := gi.DueOn.Time.Format("2006-01-02")
		issue.DueDate = &dueStr
	}
	if gi.AssigneeName.Valid && gi.AssigneeName.String != "" {
		issue.AssigneeName = &gi.AssigneeName.String
	}
	if gi.CompanyID.Valid {
		companyIDStr := uuidToString(gi.CompanyID)
		issue.CompanyID = &companyIDStr
	}
	if gi.CompanyName.Valid && gi.CompanyName.String != "" {
		issue.CompanyName = &gi.CompanyName.String
	}
	if gi.CustomFields != nil {
		var customFields map[string]interface{}
		if err := json.Unmarshal(gi.CustomFields, &customFields); err == nil {
			issue.CustomFields = customFields
		}
	}
	if gi.AsanaCreatedAt.Valid {
		asanaCreatedStr := gi.AsanaCreatedAt.Time.Format(time.RFC3339)
		issue.AsanaCreatedAt = &asanaCreatedStr
	}
	if gi.AsanaModifiedAt.Valid {
		asanaModifiedStr := gi.AsanaModifiedAt.Time.Format(time.RFC3339)
		issue.AsanaModifiedAt = &asanaModifiedStr
	}
	if gi.CreatedAt.Valid {
		issue.CreatedAt = gi.CreatedAt.Time
	}
	if gi.UpdatedAt.Valid {
		issue.UpdatedAt = gi.UpdatedAt.Time
	}

	return issue
}

// handleGetGithubIssue returns a single GitHub issue by id. Used by the
// goal attribution UI to open the GithubIssueModal when an attached
// activity is clicked.
// GET /api/github-issues/{id}
//
//	@Summary		Get GitHub issue
//	@Description	Returns a single GitHub issue (tracked via Asana) by its UUID.
//	@Tags			github
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"GitHub issue UUID"
//	@Success		200	{object}	GithubIssueResponse
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid issue ID"
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse	"GitHub issue not found"
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/github-issues/{id} [get]
func (s *Server) handleGetGithubIssue(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid issue ID")
		return
	}

	gi, err := s.queries.GetGithubIssueByID(ctx, uuid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "github issue not found")
			return
		}
		s.logger.Error("failed to fetch github issue", "error", err, "id", id)
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch github issue")
		return
	}

	s.jsonResponse(w, http.StatusOK, githubIssueResponseFromRow(gi))
}

// GithubIssueCommentResponse represents a comment/story from Asana
type GithubIssueCommentResponse struct {
	ID         string    `json:"id"`
	Text       string    `json:"text"`
	HTMLText   string    `json:"htmlText,omitempty"`
	AuthorName string    `json:"authorName"`
	CreatedAt  time.Time `json:"createdAt"`
}

// handleGetGithubIssueComments returns comments for a GitHub issue from database
// GET /api/github-issues/{id}/comments
//
//	@Summary		Get GitHub issue comments
//	@Description	Returns comments/stories for a GitHub issue (tracked via Asana).
//	@Tags			github
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"GitHub issue UUID"
//	@Success		200	{array}		GithubIssueCommentResponse
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid issue ID"
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/github-issues/{id}/comments [get]
func (s *Server) handleGetGithubIssueComments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse the UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid issue ID")
		return
	}

	// Fetch comments from database
	comments, err := s.queries.ListGithubIssueComments(ctx, uuid)
	if err != nil {
		s.logger.Error("failed to fetch GitHub issue comments", "id", id, "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch comments")
		return
	}

	// Convert to API response
	response := make([]GithubIssueCommentResponse, 0, len(comments))
	for _, comment := range comments {
		response = append(response, GithubIssueCommentResponse{
			ID:         comment.AsanaGid,
			Text:       comment.Text.String,
			HTMLText:   comment.HtmlText.String,
			AuthorName: comment.AuthorName.String,
			CreatedAt:  comment.CreatedAtAsana.Time,
		})
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleGetTicketComments returns comments for a Zendesk ticket
// GET /api/tickets/{id}/comments
// Accepts: Zendesk ticket ID (numeric), ticket UUID, or interaction UUID
//
//	@Summary		Get ticket comments
//	@Description	Returns comments for a Zendesk ticket. Accepts Zendesk ticket ID (numeric), ticket UUID, or interaction UUID.
//	@Tags			tickets
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Ticket ID (Zendesk numeric ID, ticket UUID, or interaction UUID)"
//	@Success		200	{array}		CommentResponse
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid source type for ticket comments"
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse	"Ticket not found"
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/tickets/{id}/comments [get]
func (s *Server) handleGetTicketComments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	var ticketUUID pgtype.UUID
	var err error

	// Try parsing as UUID first
	parsedUUID, parseErr := parseUUID(id)
	if parseErr != nil {
		// Not a UUID - try looking up by Zendesk ticket ID (numeric string like "12345")
		ticket, lookupErr := s.queries.GetTicketByZendeskID(ctx, id)
		if lookupErr != nil {
			s.errorResponse(w, http.StatusNotFound, "ticket not found")
			return
		}
		ticketUUID = ticket.ID
	} else {
		// It's a UUID - could be a ticket UUID or an interaction UUID
		// First, try to find it as a ticket directly
		_, ticketErr := s.queries.GetTicketByID(ctx, parsedUUID)
		if ticketErr == nil {
			// Found as a ticket UUID
			ticketUUID = parsedUUID
		} else {
			// Not a ticket - try to find it as an interaction
			interaction, interErr := s.queries.GetInteractionByID(ctx, parsedUUID)
			if interErr != nil {
				s.errorResponse(w, http.StatusNotFound, "ticket not found")
				return
			}

			// Resolve the interaction to the actual ticket
			switch interaction.SourceType {
			case "zendesk_ticket":
				// SourceRecordID is the ticket's internal UUID
				ticketUUID = interaction.SourceRecordID
			case "zendesk_comment":
				// SourceRecordID is the comment's UUID - need to get the ticket from the comment
				comment, commentErr := s.queries.GetCommentByID(ctx, interaction.SourceRecordID)
				if commentErr != nil {
					s.errorResponse(w, http.StatusNotFound, "comment not found")
					return
				}
				ticketUUID = comment.TicketID
			default:
				s.errorResponse(w, http.StatusBadRequest, "invalid source type for ticket comments")
				return
			}
		}
	}

	// Fetch comments for this ticket
	comments, err := s.queries.ListCommentsByTicket(ctx, ticketUUID)
	if err != nil {
		s.logger.Error("failed to fetch comments", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch comments")
		return
	}

	// Batch-fetch attachments for all comments
	commentIDs := make([]pgtype.UUID, len(comments))
	for i, c := range comments {
		commentIDs[i] = c.ID
	}
	attachments, err := s.queries.ListAttachmentsByCommentIDs(ctx, commentIDs)
	if err != nil {
		s.logger.Warn("failed to fetch attachments for comments", "error", err)
		// Non-fatal: continue without attachments
		attachments = nil
	}

	// Group attachments by comment ID
	attachmentsByComment := make(map[string][]AttachmentResponse)
	for _, a := range attachments {
		cid := uuidToString(a.CommentID)
		attachmentsByComment[cid] = append(attachmentsByComment[cid], AttachmentResponse{
			ID:          uuidToString(a.ID),
			FileName:    a.FileName,
			ContentType: a.ContentType,
			SizeBytes:   a.SizeBytes,
		})
	}

	// Convert to API response
	response := make([]CommentResponse, 0, len(comments))
	for _, c := range comments {
		commentID := uuidToString(c.ID)
		comment := CommentResponse{
			ID:          commentID,
			CommentID:   c.CommentID,
			IsPublic:    c.IsPublic,
			Attachments: attachmentsByComment[commentID],
		}

		if c.AuthorID.Valid {
			comment.AuthorID = &c.AuthorID.String
		}
		if c.AuthorName.Valid {
			comment.AuthorName = &c.AuthorName.String
		}
		if c.AuthorEmail.Valid {
			comment.AuthorEmail = &c.AuthorEmail.String
		}
		if c.Body.Valid {
			comment.Body = &c.Body.String
		}
		if c.HtmlBody.Valid {
			comment.HtmlBody = &c.HtmlBody.String
		}
		if c.ZendeskCreatedAt.Valid {
			comment.CreatedAt = c.ZendeskCreatedAt.Time
		} else {
			comment.CreatedAt = c.CreatedAt.Time
		}

		response = append(response, comment)
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// RenewalResponse represents an upcoming renewal
type RenewalResponse struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	ARR         float64 `json:"arr"`
	TermEndDate string  `json:"termEndDate"`
}

// CompanyRenewalsResponse contains products and upcoming renewals
type CompanyRenewalsResponse struct {
	Products        []string          `json:"products"`
	Renewals        []RenewalResponse `json:"renewals"`
	NextRenewalDate *string           `json:"nextRenewalDate"`
}

// handleGetCompanyRenewals returns products and upcoming renewals for a company
// GET /api/companies/{id}/renewals
//
//	@Summary		Get company renewals
//	@Description	Returns active products and upcoming renewal opportunities for a company.
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Company UUID"
//	@Success		200	{object}	CompanyRenewalsResponse
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid company ID"
//	@Failure		401	{object}	docs.ErrorResponse
//	@Router			/companies/{id}/renewals [get]
func (s *Server) handleGetCompanyRenewals(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid company ID")
		return
	}

	// Get active products
	products, err := s.queries.GetActiveProductsByCompany(ctx, uuid)
	if err != nil {
		s.logger.Error("failed to fetch products", "error", err)
		products = nil
	}

	// Get upcoming renewals
	renewals, err := s.queries.GetUpcomingRenewalsByCompany(ctx, uuid)
	if err != nil {
		s.logger.Error("failed to fetch renewals", "error", err)
		renewals = nil
	}

	response := CompanyRenewalsResponse{
		Products: make([]string, 0, len(products)),
		Renewals: make([]RenewalResponse, 0, len(renewals)),
	}

	for _, p := range products {
		if p.Valid && p.String != "" {
			response.Products = append(response.Products, p.String)
		}
	}

	for _, r := range renewals {
		var arr float64
		if r.Arr.Valid {
			if f, err := r.Arr.Float64Value(); err == nil && f.Valid {
				arr = f.Float64
			}
		}

		var termEndDate string
		if r.TermEndDate.Valid {
			termEndDate = r.TermEndDate.Time.Format("2006-01-02")
		}

		renewal := RenewalResponse{
			ID:          uuidToString(r.ID),
			Name:        r.Name.String,
			ARR:         arr,
			TermEndDate: termEndDate,
		}
		response.Renewals = append(response.Renewals, renewal)
	}

	// Set next renewal date (first one since they're ordered by date)
	if len(response.Renewals) > 0 && response.Renewals[0].TermEndDate != "" {
		response.NextRenewalDate = &response.Renewals[0].TermEndDate
	}

	s.jsonResponse(w, http.StatusOK, response)
}
