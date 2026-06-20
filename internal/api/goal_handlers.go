package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/db"
)

const maxGoalTaskListLimit = int32(2147483647)
const defaultGoalEvidenceStrength = "medium"
const defaultGoalPriority = "medium"

// Agent markers identify who authored/edited a record. NULL means direct
// human action. Values are intentionally short free-form strings so new
// agents (e.g. a background auto-attribution worker) can add their own.
const (
	agentMarkerAIChat = "ai_chat"
	agentMarkerMCP    = "mcp"
)

func agentText(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}

var validGoalStatuses = map[string]struct{}{
	"on_track":  {},
	"at_risk":   {},
	"off_track": {},
	"complete":  {},
}

var validGoalEvidenceStrengths = map[string]struct{}{
	"low":    {},
	"medium": {},
	"high":   {},
}

var validGoalPriorities = map[string]struct{}{
	"low":    {},
	"medium": {},
	"high":   {},
}

type nullableStringPatch struct {
	Set   bool
	Value *string
}

func (p *nullableStringPatch) UnmarshalJSON(data []byte) error {
	p.Set = true
	if string(data) == "null" {
		p.Value = nil
		return nil
	}

	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	p.Value = &value
	return nil
}

// GoalResponse represents an account goal in API responses.
type GoalResponse struct {
	ID                string                 `json:"id"`
	CompanyID         string                 `json:"companyId"`
	Title             string                 `json:"title"`
	Description       *string                `json:"description,omitempty"`
	GoalStatement     *string                `json:"goalStatement,omitempty"`
	WhyThisMatters    *string                `json:"whyThisMatters,omitempty"`
	EvidenceSummary   *string                `json:"evidenceSummary,omitempty"`
	SuccessIndicators []string               `json:"successIndicators"`
	Priority          string                 `json:"priority"`
	Status            string                 `json:"status"`
	OwnerUserID       string                 `json:"ownerUserId"`
	OwnerName         string                 `json:"ownerName"`
	StartDate         *string                `json:"startDate,omitempty"`
	TargetDate        *string                `json:"targetDate,omitempty"`
	SortOrder         int                    `json:"sortOrder"`
	Tasks             []TaskResponse         `json:"tasks"`
	Activities        []GoalActivityResponse `json:"activities"`
	CreatedByAgent    *string                `json:"createdByAgent,omitempty"`
	LastEditedByAgent *string                `json:"lastEditedByAgent,omitempty"`
	CreatedAt         string                 `json:"createdAt"`
	UpdatedAt         string                 `json:"updatedAt"`
}

// GoalActivityResponse represents an activity surface linked to a goal.
type GoalActivityResponse struct {
	ID                string  `json:"id"`
	SourceType        string  `json:"sourceType"`
	SourceRecordID    *string `json:"sourceRecordId,omitempty"`
	ConversationKey   *string `json:"conversationKey,omitempty"`
	Rationale         *string `json:"rationale,omitempty"`
	EvidenceStrength  string  `json:"evidenceStrength,omitempty"`
	Title             string  `json:"title"`
	Preview           *string `json:"preview,omitempty"`
	ActivityDate      string  `json:"activityDate"`
	ActivityTypeName  *string `json:"activityTypeName,omitempty"`
	ActivityTypeIcon  *string `json:"activityTypeIcon,omitempty"`
	ActivityTypeColor *string `json:"activityTypeColor,omitempty"`
	CreatedByAgent    *string `json:"createdByAgent,omitempty"`
	LastEditedByAgent *string `json:"lastEditedByAgent,omitempty"`
}

// CreateGoalRequest is the request body for creating an account goal.
type CreateGoalRequest struct {
	Title             string   `json:"title"`
	Description       *string  `json:"description,omitempty"`
	GoalStatement     *string  `json:"goalStatement,omitempty"`
	WhyThisMatters    *string  `json:"whyThisMatters,omitempty"`
	EvidenceSummary   *string  `json:"evidenceSummary,omitempty"`
	SuccessIndicators []string `json:"successIndicators,omitempty"`
	Priority          *string  `json:"priority,omitempty"`
	Status            *string  `json:"status,omitempty"`
	OwnerUserID       *string  `json:"ownerUserId,omitempty"`
	StartDate         *string  `json:"startDate,omitempty"`
	TargetDate        *string  `json:"targetDate,omitempty"`
	SortOrder         *int32   `json:"sortOrder,omitempty"`
}

// UpdateGoalRequest is the request body for updating an account goal.
type UpdateGoalRequest struct {
	Title             *string             `json:"title,omitempty"`
	Description       nullableStringPatch `json:"description,omitempty"`
	GoalStatement     nullableStringPatch `json:"goalStatement,omitempty"`
	WhyThisMatters    nullableStringPatch `json:"whyThisMatters,omitempty"`
	EvidenceSummary   nullableStringPatch `json:"evidenceSummary,omitempty"`
	SuccessIndicators *[]string           `json:"successIndicators,omitempty"`
	Priority          *string             `json:"priority,omitempty"`
	Status            *string             `json:"status,omitempty"`
	OwnerUserID       *string             `json:"ownerUserId,omitempty"`
	StartDate         nullableStringPatch `json:"startDate,omitempty"`
	TargetDate        nullableStringPatch `json:"targetDate,omitempty"`
	SortOrder         *int32              `json:"sortOrder,omitempty"`
}

type goalResponseInput struct {
	ID                pgtype.UUID
	CompanyID         pgtype.UUID
	Title             string
	Description       pgtype.Text
	GoalStatement     pgtype.Text
	WhyThisMatters    pgtype.Text
	EvidenceSummary   pgtype.Text
	SuccessIndicators []byte
	Priority          string
	Status            string
	OwnerUserID       pgtype.UUID
	OwnerName         pgtype.Text
	StartDate         pgtype.Date
	TargetDate        pgtype.Date
	SortOrder         int32
	CreatedByAgent    pgtype.Text
	LastEditedByAgent pgtype.Text
	CreatedAt         pgtype.Timestamptz
	UpdatedAt         pgtype.Timestamptz
}

func buildGoalResponse(input goalResponseInput, tasks []TaskResponse, activities []GoalActivityResponse) GoalResponse {
	if tasks == nil {
		tasks = []TaskResponse{}
	}
	if activities == nil {
		activities = []GoalActivityResponse{}
	}

	resp := GoalResponse{
		ID:                uuidToString(input.ID),
		CompanyID:         uuidToString(input.CompanyID),
		Title:             input.Title,
		Description:       textToPtr(input.Description),
		GoalStatement:     textToPtr(input.GoalStatement),
		WhyThisMatters:    textToPtr(input.WhyThisMatters),
		EvidenceSummary:   textToPtr(input.EvidenceSummary),
		SuccessIndicators: successIndicatorsFromJSON(input.SuccessIndicators),
		Priority:          goalPriorityOrDefault(input.Priority),
		Status:            input.Status,
		OwnerUserID:       uuidToString(input.OwnerUserID),
		OwnerName:         input.OwnerName.String,
		StartDate:         dateToStringPtr(input.StartDate),
		TargetDate:        dateToStringPtr(input.TargetDate),
		SortOrder:         int(input.SortOrder),
		Tasks:             tasks,
		Activities:        activities,
		CreatedByAgent:    textToPtr(input.CreatedByAgent),
		LastEditedByAgent: textToPtr(input.LastEditedByAgent),
	}

	if input.CreatedAt.Valid {
		resp.CreatedAt = input.CreatedAt.Time.Format(time.RFC3339)
	}
	if input.UpdatedAt.Valid {
		resp.UpdatedAt = input.UpdatedAt.Time.Format(time.RFC3339)
	}

	return resp
}

func goalResponseFromCreate(row db.CreateAccountGoalRow, tasks []TaskResponse, activities []GoalActivityResponse) GoalResponse {
	return buildGoalResponse(goalResponseInput{
		ID:                row.ID,
		CompanyID:         row.CompanyID,
		Title:             row.Title,
		Description:       row.Description,
		GoalStatement:     row.GoalStatement,
		WhyThisMatters:    row.WhyThisMatters,
		EvidenceSummary:   row.EvidenceSummary,
		SuccessIndicators: row.SuccessIndicators,
		Priority:          row.Priority,
		Status:            row.Status,
		OwnerUserID:       row.OwnerUserID,
		OwnerName:         row.OwnerName,
		StartDate:         row.StartDate,
		TargetDate:        row.TargetDate,
		SortOrder:         row.SortOrder,
		CreatedByAgent:    row.CreatedByAgent,
		LastEditedByAgent: row.LastEditedByAgent,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}, tasks, activities)
}

func goalResponseFromGet(row db.GetAccountGoalRow, tasks []TaskResponse, activities []GoalActivityResponse) GoalResponse {
	return buildGoalResponse(goalResponseInput{
		ID:                row.ID,
		CompanyID:         row.CompanyID,
		Title:             row.Title,
		Description:       row.Description,
		GoalStatement:     row.GoalStatement,
		WhyThisMatters:    row.WhyThisMatters,
		EvidenceSummary:   row.EvidenceSummary,
		SuccessIndicators: row.SuccessIndicators,
		Priority:          row.Priority,
		Status:            row.Status,
		OwnerUserID:       row.OwnerUserID,
		OwnerName:         row.OwnerName,
		StartDate:         row.StartDate,
		TargetDate:        row.TargetDate,
		SortOrder:         row.SortOrder,
		CreatedByAgent:    row.CreatedByAgent,
		LastEditedByAgent: row.LastEditedByAgent,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}, tasks, activities)
}

func goalResponseFromList(row db.ListCompanyGoalsRow, tasks []TaskResponse, activities []GoalActivityResponse) GoalResponse {
	return buildGoalResponse(goalResponseInput{
		ID:                row.ID,
		CompanyID:         row.CompanyID,
		Title:             row.Title,
		Description:       row.Description,
		GoalStatement:     row.GoalStatement,
		WhyThisMatters:    row.WhyThisMatters,
		EvidenceSummary:   row.EvidenceSummary,
		SuccessIndicators: row.SuccessIndicators,
		Priority:          row.Priority,
		Status:            row.Status,
		OwnerUserID:       row.OwnerUserID,
		OwnerName:         row.OwnerName,
		StartDate:         row.StartDate,
		TargetDate:        row.TargetDate,
		SortOrder:         row.SortOrder,
		CreatedByAgent:    row.CreatedByAgent,
		LastEditedByAgent: row.LastEditedByAgent,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}, tasks, activities)
}

func goalResponseFromUpdate(row db.UpdateAccountGoalRow, tasks []TaskResponse, activities []GoalActivityResponse) GoalResponse {
	return buildGoalResponse(goalResponseInput{
		ID:                row.ID,
		CompanyID:         row.CompanyID,
		Title:             row.Title,
		Description:       row.Description,
		GoalStatement:     row.GoalStatement,
		WhyThisMatters:    row.WhyThisMatters,
		EvidenceSummary:   row.EvidenceSummary,
		SuccessIndicators: row.SuccessIndicators,
		Priority:          row.Priority,
		Status:            row.Status,
		OwnerUserID:       row.OwnerUserID,
		OwnerName:         row.OwnerName,
		StartDate:         row.StartDate,
		TargetDate:        row.TargetDate,
		SortOrder:         row.SortOrder,
		CreatedByAgent:    row.CreatedByAgent,
		LastEditedByAgent: row.LastEditedByAgent,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}, tasks, activities)
}

func isValidGoalStatus(status string) bool {
	_, ok := validGoalStatuses[status]
	return ok
}

func isValidGoalEvidenceStrength(strength string) bool {
	_, ok := validGoalEvidenceStrengths[strength]
	return ok
}

func goalEvidenceStrengthOrDefault(strength string) string {
	strength = strings.TrimSpace(strength)
	if strength == "" {
		return defaultGoalEvidenceStrength
	}
	return strength
}

func normalizeGoalEvidenceStrength(value *string) (string, error) {
	strength := defaultGoalEvidenceStrength
	if value != nil && strings.TrimSpace(*value) != "" {
		strength = strings.TrimSpace(*value)
	}
	if !isValidGoalEvidenceStrength(strength) {
		return "", errors.New("invalid evidence strength")
	}
	return strength, nil
}

func isValidGoalPriority(priority string) bool {
	_, ok := validGoalPriorities[priority]
	return ok
}

func goalPriorityOrDefault(priority string) string {
	priority = strings.TrimSpace(priority)
	if priority == "" {
		return defaultGoalPriority
	}
	return priority
}

func normalizeGoalPriority(value *string) (string, error) {
	priority := defaultGoalPriority
	if value != nil && strings.TrimSpace(*value) != "" {
		priority = strings.TrimSpace(*value)
	}
	if !isValidGoalPriority(priority) {
		return "", errors.New("invalid priority")
	}
	return priority, nil
}

func marshalSuccessIndicators(indicators []string) ([]byte, error) {
	normalized := make([]string, 0, len(indicators))
	for _, indicator := range indicators {
		indicator = strings.TrimSpace(indicator)
		if indicator != "" {
			normalized = append(normalized, indicator)
		}
	}
	return json.Marshal(normalized)
}

func successIndicatorsFromJSON(raw []byte) []string {
	if len(raw) == 0 {
		return []string{}
	}

	var indicators []string
	if err := json.Unmarshal(raw, &indicators); err != nil {
		return []string{}
	}
	if indicators == nil {
		return []string{}
	}
	return indicators
}

func optionalGoalText(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	valueString := strings.TrimSpace(*value)
	if valueString == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: valueString, Valid: true}
}

func applyNullableTextPatch(patch nullableStringPatch, clear *bool, set *bool, value *pgtype.Text) {
	if !patch.Set {
		return
	}
	if patch.Value == nil {
		*clear = true
		return
	}
	valueString := strings.TrimSpace(*patch.Value)
	if valueString == "" {
		*clear = true
		return
	}
	*set = true
	*value = pgtype.Text{String: valueString, Valid: true}
}

func parseGoalDate(value string) (pgtype.Date, error) {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return pgtype.Date{}, err
	}
	return pgtype.Date{Time: parsed, Valid: true}, nil
}

func (s *Server) resolveGoalOwnerID(ctx context.Context, explicitOwnerID *string) (pgtype.UUID, error) {
	if explicitOwnerID != nil {
		return parseUUID(*explicitOwnerID)
	}

	user := getUserFromContext(ctx)
	if user == nil || user.Email == "" {
		return pgtype.UUID{}, errors.New("authenticated user not found")
	}

	return s.queries.GetUserIDByEmail(ctx, user.Email)
}

func (s *Server) taskResponseFromGoalTask(ctx context.Context, task db.ListTasksByCompanyWithDetailsRow) TaskResponse {
	resp := TaskResponse{
		ID:        uuidToString(task.ID),
		CompanyID: uuidToString(task.CompanyID),
		Tags:      task.Tags,
		Source:    task.Source,
		CreatedAt: time.Time{},
		UpdatedAt: time.Time{},
	}

	if task.Action.Valid && task.Action.String != "" {
		resp.Title = task.Action.String
	} else {
		resp.Title = "(Untitled)"
	}
	if task.Description.Valid && task.Description.String != "" {
		resp.Description = &task.Description.String
	}
	if task.DueDate.Valid {
		dueDate := task.DueDate.Time.Format(time.RFC3339)
		resp.DueDate = &dueDate
	}
	if task.Status.Valid {
		resp.Status = task.Status.String
	}
	if task.Priority.Valid && task.Priority.String != "" {
		resp.Priority = task.Priority.String
	} else {
		resp.Priority = "medium"
	}
	if task.OwnerSourceID.Valid && task.OwnerSourceID.String != "" {
		resp.AssigneeName = &task.OwnerSourceID.String
	}
	if task.AssigneeID.Valid {
		assigneeID := uuidToString(task.AssigneeID)
		resp.AssigneeID = &assigneeID
		if user, err := s.queries.GetUserByID(ctx, task.AssigneeID); err == nil && user.Name.Valid {
			resp.AssigneeName = &user.Name.String
		}
	}
	if task.ExternalAssignee.Valid && task.ExternalAssignee.String != "" {
		resp.ExternalAssignee = &task.ExternalAssignee.String
	}
	if task.AsanaGid.Valid && task.AsanaGid.String != "" {
		resp.AsanaGID = &task.AsanaGid.String
	}
	if task.GoalID.Valid {
		goalID := uuidToString(task.GoalID)
		resp.GoalID = &goalID
	}
	if task.SourceID != "" {
		resp.SourceID = &task.SourceID
	}
	if task.CreatedAt.Valid {
		resp.CreatedAt = task.CreatedAt.Time
	}
	if task.UpdatedAt.Valid {
		resp.UpdatedAt = task.UpdatedAt.Time
	}

	return resp
}

func (s *Server) listGoalTasksByCompany(ctx context.Context, companyID pgtype.UUID) (map[string][]TaskResponse, error) {
	tasks, err := s.queries.ListTasksByCompanyWithDetails(ctx, db.ListTasksByCompanyWithDetailsParams{
		CompanyID: companyID,
		Limit:     maxGoalTaskListLimit,
		Offset:    0,
	})
	if err != nil {
		return nil, err
	}

	grouped := make(map[string][]TaskResponse)
	for _, task := range tasks {
		if !task.GoalID.Valid {
			continue
		}
		goalID := uuidToString(task.GoalID)
		grouped[goalID] = append(grouped[goalID], s.taskResponseFromGoalTask(ctx, task))
	}

	return grouped, nil
}

func goalActivityResponseFromRow(row db.ListGoalLinkedActivitiesByCompanyRow) GoalActivityResponse {
	activityDate := ""
	if row.ActivityDate.Valid {
		activityDate = row.ActivityDate.Time.Format(time.RFC3339)
	}
	resp := GoalActivityResponse{
		SourceType:        row.SourceType,
		Rationale:         textToPtr(row.Rationale),
		EvidenceStrength:  goalEvidenceStrengthOrDefault(row.EvidenceStrength),
		Title:             row.Title,
		ActivityDate:      activityDate,
		CreatedByAgent:    textToPtr(row.CreatedByAgent),
		LastEditedByAgent: textToPtr(row.LastEditedByAgent),
	}

	if row.SourceRecordID.Valid {
		sourceRecordID := uuidToString(row.SourceRecordID)
		resp.ID = sourceRecordID
		resp.SourceRecordID = &sourceRecordID
	}
	if row.ConversationKey.Valid {
		resp.ConversationKey = &row.ConversationKey.String
		if resp.ID == "" {
			resp.ID = row.ConversationKey.String
		}
	}
	if row.Preview != "" {
		resp.Preview = &row.Preview
	}
	if row.ActivityTypeName.Valid {
		resp.ActivityTypeName = &row.ActivityTypeName.String
	}
	if row.ActivityTypeIcon.Valid {
		resp.ActivityTypeIcon = &row.ActivityTypeIcon.String
	}
	if row.ActivityTypeColor.Valid {
		resp.ActivityTypeColor = &row.ActivityTypeColor.String
	}

	return resp
}

func (s *Server) listGoalActivitiesByCompany(ctx context.Context, companyID pgtype.UUID) (map[string][]GoalActivityResponse, error) {
	rows, err := s.queries.ListGoalLinkedActivitiesByCompany(ctx, companyID)
	if err != nil {
		return nil, err
	}

	grouped := make(map[string][]GoalActivityResponse)
	for _, row := range rows {
		goalID := uuidToString(row.GoalID)
		grouped[goalID] = append(grouped[goalID], goalActivityResponseFromRow(row))
	}

	return grouped, nil
}

// handleListCompanyGoals returns goals for a company with nested linked tasks.
//
//	@Summary		List company goals
//	@Description	Returns goals for a company with nested linked tasks and activities
//	@Tags			goals
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string					true	"Company UUID"
//	@Success		200	{array}		GoalResponse			"Company goals with nested tasks and activities"
//	@Failure		400	{object}	docs.ErrorResponse		"Invalid company ID"
//	@Failure		401	{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		500	{object}	docs.ErrorResponse		"Failed to list company goals"
//	@Router			/companies/{id}/goals [get]
func (s *Server) handleListCompanyGoals(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid company ID")
		return
	}

	goals, err := s.queries.ListCompanyGoals(ctx, companyID)
	if err != nil {
		s.logger.Error("failed to list company goals", "error", err, "company_id", r.PathValue("id"))
		s.errorResponse(w, http.StatusInternalServerError, "failed to list company goals")
		return
	}

	if len(goals) == 0 {
		s.jsonResponse(w, http.StatusOK, []GoalResponse{})
		return
	}

	tasksByGoalID, err := s.listGoalTasksByCompany(ctx, companyID)
	if err != nil {
		s.logger.Error("failed to list company goal tasks", "error", err, "company_id", r.PathValue("id"))
		s.errorResponse(w, http.StatusInternalServerError, "failed to list company goals")
		return
	}

	activitiesByGoalID, err := s.listGoalActivitiesByCompany(ctx, companyID)
	if err != nil {
		s.logger.Error("failed to list company goal activities", "error", err, "company_id", r.PathValue("id"))
		s.errorResponse(w, http.StatusInternalServerError, "failed to list company goals")
		return
	}

	response := make([]GoalResponse, 0, len(goals))
	for _, goal := range goals {
		goalID := uuidToString(goal.ID)
		response = append(response, goalResponseFromList(goal, tasksByGoalID[goalID], activitiesByGoalID[goalID]))
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleCreateGoal creates a goal for a company.
//
//	@Summary		Create a company goal
//	@Description	Creates a new account goal for the specified company
//	@Tags			goals
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string					true	"Company UUID"
//	@Param			request	body		CreateGoalRequest		true	"Goal creation payload"
//	@Success		201		{object}	GoalResponse			"Created goal"
//	@Failure		400		{object}	docs.ErrorResponse		"Invalid request body or parameters"
//	@Failure		401		{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		500		{object}	docs.ErrorResponse		"Failed to create goal"
//	@Router			/companies/{id}/goals [post]
func (s *Server) handleCreateGoal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid company ID")
		return
	}

	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "authentication required")
		return
	}

	var req CreateGoalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		s.errorResponse(w, http.StatusBadRequest, "title is required")
		return
	}

	status := "on_track"
	if req.Status != nil && strings.TrimSpace(*req.Status) != "" {
		status = strings.TrimSpace(*req.Status)
	}
	if !isValidGoalStatus(status) {
		s.errorResponse(w, http.StatusBadRequest, "invalid status")
		return
	}

	priority, err := normalizeGoalPriority(req.Priority)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid priority")
		return
	}
	successIndicators, err := marshalSuccessIndicators(req.SuccessIndicators)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid successIndicators")
		return
	}

	ownerUserID, err := s.resolveGoalOwnerID(ctx, req.OwnerUserID)
	if err != nil {
		s.logger.Error("failed to resolve goal owner", "error", err, "company_id", r.PathValue("id"))
		s.errorResponse(w, http.StatusInternalServerError, "failed to resolve goal owner")
		return
	}

	params := db.CreateAccountGoalParams{
		CompanyID:         companyID,
		Title:             title,
		GoalStatement:     optionalGoalText(req.GoalStatement),
		WhyThisMatters:    optionalGoalText(req.WhyThisMatters),
		EvidenceSummary:   optionalGoalText(req.EvidenceSummary),
		SuccessIndicators: successIndicators,
		Priority:          priority,
		Status:            status,
		OwnerUserID:       ownerUserID,
	}

	if req.Description != nil {
		params.Description = pgtype.Text{String: *req.Description, Valid: true}
	}
	if req.StartDate != nil && *req.StartDate != "" {
		startDate, err := parseGoalDate(*req.StartDate)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "invalid startDate")
			return
		}
		params.StartDate = startDate
	}
	if req.TargetDate != nil && *req.TargetDate != "" {
		targetDate, err := parseGoalDate(*req.TargetDate)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "invalid targetDate")
			return
		}
		params.TargetDate = targetDate
	}
	if req.SortOrder != nil {
		params.SortOrder = *req.SortOrder
	}

	goal, err := s.queries.CreateAccountGoal(ctx, params)
	if err != nil {
		s.logger.Error("failed to create account goal", "error", err, "company_id", r.PathValue("id"))
		s.errorResponse(w, http.StatusInternalServerError, "failed to create goal")
		return
	}

	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    user.Email,
		UserName:     user.Name,
		Action:       audit.ActionCreate,
		ResourceType: audit.ResourceGoal,
		ResourceID:   uuidToString(goal.ID),
		ResourceName: goal.Title,
		Details: map[string]interface{}{
			"companyId": uuidToString(goal.CompanyID),
			"status":    goal.Status,
			"title":     goal.Title,
		},
		Request: r,
	})

	s.jsonResponse(w, http.StatusCreated, goalResponseFromCreate(goal, []TaskResponse{}, []GoalActivityResponse{}))
}

// handleGetGoal returns a single goal with nested linked tasks.
//
//	@Summary		Get a goal
//	@Description	Returns a single account goal with nested linked tasks and activities
//	@Tags			goals
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string					true	"Goal UUID"
//	@Success		200	{object}	GoalResponse			"Goal with nested tasks and activities"
//	@Failure		400	{object}	docs.ErrorResponse		"Invalid goal ID"
//	@Failure		404	{object}	docs.ErrorResponse		"Goal not found"
//	@Failure		500	{object}	docs.ErrorResponse		"Failed to fetch goal"
//	@Router			/goals/{id} [get]
func (s *Server) handleGetGoal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	goalID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid goal ID")
		return
	}

	goal, err := s.queries.GetAccountGoal(ctx, goalID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "goal not found")
			return
		}
		s.logger.Error("failed to fetch goal", "error", err, "goal_id", r.PathValue("id"))
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch goal")
		return
	}

	tasksByGoalID, err := s.listGoalTasksByCompany(ctx, goal.CompanyID)
	if err != nil {
		s.logger.Error("failed to fetch goal tasks", "error", err, "goal_id", r.PathValue("id"))
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch goal")
		return
	}

	activitiesByGoalID, err := s.listGoalActivitiesByCompany(ctx, goal.CompanyID)
	if err != nil {
		s.logger.Error("failed to fetch goal activities", "error", err, "goal_id", r.PathValue("id"))
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch goal")
		return
	}

	goalIDString := uuidToString(goal.ID)
	s.jsonResponse(w, http.StatusOK, goalResponseFromGet(goal, tasksByGoalID[goalIDString], activitiesByGoalID[goalIDString]))
}

// handleUpdateGoal partially updates an account goal.
//
//	@Summary		Update a goal
//	@Description	Partially updates an account goal; only provided fields are modified
//	@Tags			goals
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string					true	"Goal UUID"
//	@Param			request	body		UpdateGoalRequest		true	"Partial goal update payload"
//	@Success		200		{object}	GoalResponse			"Updated goal"
//	@Failure		400		{object}	docs.ErrorResponse		"Invalid request body or parameters"
//	@Failure		401		{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		404		{object}	docs.ErrorResponse		"Goal not found"
//	@Failure		500		{object}	docs.ErrorResponse		"Failed to update goal"
//	@Router			/goals/{id} [patch]
func (s *Server) handleUpdateGoal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	goalID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid goal ID")
		return
	}

	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "authentication required")
		return
	}

	existing, err := s.queries.GetAccountGoal(ctx, goalID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "goal not found")
			return
		}
		s.logger.Error("failed to fetch goal for update", "error", err, "goal_id", r.PathValue("id"))
		s.errorResponse(w, http.StatusInternalServerError, "failed to update goal")
		return
	}

	var req UpdateGoalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	params := db.UpdateAccountGoalParams{ID: goalID}

	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" {
			s.errorResponse(w, http.StatusBadRequest, "title is required")
			return
		}
		params.TitleSet = true
		params.Title = title
	}
	if req.Status != nil {
		status := strings.TrimSpace(*req.Status)
		if !isValidGoalStatus(status) {
			s.errorResponse(w, http.StatusBadRequest, "invalid status")
			return
		}
		params.StatusSet = true
		params.Status = status
	}
	if req.OwnerUserID != nil {
		ownerUserID, err := parseUUID(*req.OwnerUserID)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "invalid ownerUserId")
			return
		}
		params.OwnerUserIDSet = true
		params.OwnerUserID = ownerUserID
	}
	if req.Description.Set {
		if req.Description.Value == nil {
			params.ClearDescription = true
		} else {
			params.DescriptionSet = true
			params.Description = pgtype.Text{String: *req.Description.Value, Valid: true}
		}
	}
	applyNullableTextPatch(req.GoalStatement, &params.ClearGoalStatement, &params.GoalStatementSet, &params.GoalStatement)
	applyNullableTextPatch(req.WhyThisMatters, &params.ClearWhyThisMatters, &params.WhyThisMattersSet, &params.WhyThisMatters)
	applyNullableTextPatch(req.EvidenceSummary, &params.ClearEvidenceSummary, &params.EvidenceSummarySet, &params.EvidenceSummary)
	if req.SuccessIndicators != nil {
		successIndicators, err := marshalSuccessIndicators(*req.SuccessIndicators)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "invalid successIndicators")
			return
		}
		params.SuccessIndicatorsSet = true
		params.SuccessIndicators = successIndicators
	}
	if req.Priority != nil {
		priority := strings.TrimSpace(*req.Priority)
		if !isValidGoalPriority(priority) {
			s.errorResponse(w, http.StatusBadRequest, "invalid priority")
			return
		}
		params.PrioritySet = true
		params.Priority = priority
	}
	if req.StartDate.Set {
		if req.StartDate.Value == nil {
			params.ClearStartDate = true
		} else {
			startDate, err := parseGoalDate(*req.StartDate.Value)
			if err != nil {
				s.errorResponse(w, http.StatusBadRequest, "invalid startDate")
				return
			}
			params.StartDateSet = true
			params.StartDate = startDate
		}
	}
	if req.TargetDate.Set {
		if req.TargetDate.Value == nil {
			params.ClearTargetDate = true
		} else {
			targetDate, err := parseGoalDate(*req.TargetDate.Value)
			if err != nil {
				s.errorResponse(w, http.StatusBadRequest, "invalid targetDate")
				return
			}
			params.TargetDateSet = true
			params.TargetDate = targetDate
		}
	}
	if req.SortOrder != nil {
		params.SortOrderSet = true
		params.SortOrder = *req.SortOrder
	}

	updatedGoal, err := s.queries.UpdateAccountGoal(ctx, params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "goal not found")
			return
		}
		s.logger.Error("failed to update goal", "error", err, "goal_id", r.PathValue("id"))
		s.errorResponse(w, http.StatusInternalServerError, "failed to update goal")
		return
	}

	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    user.Email,
		UserName:     user.Name,
		Action:       audit.ActionUpdate,
		ResourceType: audit.ResourceGoal,
		ResourceID:   uuidToString(updatedGoal.ID),
		ResourceName: updatedGoal.Title,
		Details: map[string]interface{}{
			"companyId": uuidToString(updatedGoal.CompanyID),
			"before": map[string]interface{}{
				"title":       existing.Title,
				"status":      existing.Status,
				"description": textToPtr(existing.Description),
				"startDate":   dateToStringPtr(existing.StartDate),
				"targetDate":  dateToStringPtr(existing.TargetDate),
			},
			"after": map[string]interface{}{
				"title":       updatedGoal.Title,
				"status":      updatedGoal.Status,
				"description": textToPtr(updatedGoal.Description),
				"startDate":   dateToStringPtr(updatedGoal.StartDate),
				"targetDate":  dateToStringPtr(updatedGoal.TargetDate),
			},
		},
		Request: r,
	})

	s.jsonResponse(w, http.StatusOK, goalResponseFromUpdate(updatedGoal, []TaskResponse{}, []GoalActivityResponse{}))
}

// handleDeleteGoal deletes an account goal.
//
//	@Summary		Delete a goal
//	@Description	Deletes an account goal by ID
//	@Tags			goals
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Param			id	path	string	true	"Goal UUID"
//	@Success		204	"Goal deleted"
//	@Failure		400	{object}	docs.ErrorResponse		"Invalid goal ID"
//	@Failure		401	{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		404	{object}	docs.ErrorResponse		"Goal not found"
//	@Failure		500	{object}	docs.ErrorResponse		"Failed to delete goal"
//	@Router			/goals/{id} [delete]
func (s *Server) handleDeleteGoal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	goalID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid goal ID")
		return
	}

	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "authentication required")
		return
	}

	existing, err := s.queries.GetAccountGoal(ctx, goalID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "goal not found")
			return
		}
		s.logger.Error("failed to fetch goal for delete", "error", err, "goal_id", r.PathValue("id"))
		s.errorResponse(w, http.StatusInternalServerError, "failed to delete goal")
		return
	}

	if err := s.queries.DeleteAccountGoal(ctx, goalID); err != nil {
		s.logger.Error("failed to delete goal", "error", err, "goal_id", r.PathValue("id"))
		s.errorResponse(w, http.StatusInternalServerError, "failed to delete goal")
		return
	}

	s.auditLogger.LogAsync(ctx, audit.Entry{
		UserEmail:    user.Email,
		UserName:     user.Name,
		Action:       audit.ActionDelete,
		ResourceType: audit.ResourceGoal,
		ResourceID:   uuidToString(existing.ID),
		ResourceName: existing.Title,
		Details: map[string]interface{}{
			"companyId": uuidToString(existing.CompanyID),
		},
		Request: r,
	})

	w.WriteHeader(http.StatusNoContent)
}
