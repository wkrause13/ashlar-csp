package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/triggers"
)

// API types for triggers

// TriggerSummary represents a trigger in list views
type TriggerSummary struct {
	ID                      string  `json:"id"`
	Name                    string  `json:"name"`
	Description             *string `json:"description,omitempty"`
	EntityType              string  `json:"entityType"`
	IsEnabled               bool    `json:"isEnabled"`
	Status                  string  `json:"status"`
	ConditionSummary        string  `json:"conditionSummary,omitempty"`
	ActionSummary           string  `json:"actionSummary,omitempty"`
	LastFiredAt             *string `json:"lastFiredAt,omitempty"`
	CreatedAt               string  `json:"createdAt"`
	UpdatedAt               string  `json:"updatedAt"`
	ScheduleIntervalMinutes int     `json:"scheduleIntervalMinutes"`
	MaxFiresPerHour         int     `json:"maxFiresPerHour"`
}

// TriggerDetail represents a complete trigger with conditions and actions
type TriggerDetail struct {
	TriggerSummary
	Scope           string       `json:"scope"`
	CooldownHours   int          `json:"cooldownHours"`
	Conditions      ConditionAPI `json:"conditions"`
	Actions         []ActionAPI  `json:"actions"`
	CreatedByUserID string       `json:"createdByUserId"`
	StatusMessage   *string      `json:"statusMessage,omitempty"`
	LastEvaluatedAt *string      `json:"lastEvaluatedAt,omitempty"`
}

// ConditionAPI represents a condition in the API
type ConditionAPI struct {
	ID       string          `json:"id,omitempty"`
	Type     string          `json:"type"`
	Config   json.RawMessage `json:"config"`
	Children []ConditionAPI  `json:"children,omitempty"`
}

// ActionAPI represents an action in the API
type ActionAPI struct {
	ID             string          `json:"id,omitempty"`
	Type           string          `json:"type"`
	Position       int             `json:"position"`
	Config         json.RawMessage `json:"config"`
	SlackWebhookID *string         `json:"slackWebhookId,omitempty"`
}

// CreateTriggerRequest represents a request to create a trigger
type CreateTriggerRequest struct {
	Name                    string       `json:"name"`
	Description             *string      `json:"description,omitempty"`
	EntityType              string       `json:"entityType"`
	Scope                   string       `json:"scope"`
	CooldownHours           int          `json:"cooldownHours"`
	ScheduleIntervalMinutes int          `json:"scheduleIntervalMinutes"`
	MaxFiresPerHour         int          `json:"maxFiresPerHour"`
	Conditions              ConditionAPI `json:"conditions"`
	Actions                 []ActionAPI  `json:"actions"`
}

// UpdateTriggerRequest represents a request to update a trigger
type UpdateTriggerRequest struct {
	Name                    *string       `json:"name,omitempty"`
	Description             *string       `json:"description,omitempty"`
	Scope                   *string       `json:"scope,omitempty"`
	CooldownHours           *int          `json:"cooldownHours,omitempty"`
	ScheduleIntervalMinutes *int          `json:"scheduleIntervalMinutes,omitempty"`
	MaxFiresPerHour         *int          `json:"maxFiresPerHour,omitempty"`
	Conditions              *ConditionAPI `json:"conditions,omitempty"`
	Actions                 []ActionAPI   `json:"actions,omitempty"`
}

// TriggerExecution represents an execution in the API
type TriggerExecution struct {
	ID             string                   `json:"id"`
	TriggerID      string                   `json:"triggerId"`
	TriggerName    string                   `json:"triggerName,omitempty"`
	EntityType     string                   `json:"entityType"`
	EntityID       string                   `json:"entityId"`
	EntitySnapshot map[string]interface{}   `json:"entitySnapshot,omitempty"`
	ExecutedAt     string                   `json:"executedAt"`
	Status         string                   `json:"status"`
	ActionResults  []map[string]interface{} `json:"actionResults"`
	ErrorMessage   *string                  `json:"errorMessage,omitempty"`
	ChainDepth     int                      `json:"chainDepth"`
}

// TriggerTestResult represents the result of a trigger test
type TriggerTestResult struct {
	WouldFire        bool                     `json:"wouldFire"`
	MatchingEntities []map[string]interface{} `json:"matchingEntities,omitempty"`
	Errors           []string                 `json:"errors,omitempty"`
}

// LoopAnalysisResult represents the result of loop analysis
type LoopAnalysisResult struct {
	HasLoops bool                     `json:"hasLoops"`
	Warnings []map[string]interface{} `json:"warnings,omitempty"`
}

// Conversion helpers

func toAPITriggerSummary(t db.Trigger, conditionSummary, actionSummary string) TriggerSummary {
	summary := TriggerSummary{
		ID:                      uuidToString(t.ID),
		Name:                    t.Name,
		EntityType:              t.EntityType,
		IsEnabled:               t.IsEnabled,
		Status:                  t.Status,
		ConditionSummary:        conditionSummary,
		ActionSummary:           actionSummary,
		ScheduleIntervalMinutes: int(t.ScheduleIntervalMinutes),
		MaxFiresPerHour:         int(t.MaxFiresPerHour),
	}
	if t.Description.Valid {
		summary.Description = &t.Description.String
	}
	if t.LastFiredAt.Valid {
		ts := t.LastFiredAt.Time.Format(time.RFC3339)
		summary.LastFiredAt = &ts
	}
	if t.CreatedAt.Valid {
		summary.CreatedAt = t.CreatedAt.Time.Format(time.RFC3339)
	}
	if t.UpdatedAt.Valid {
		summary.UpdatedAt = t.UpdatedAt.Time.Format(time.RFC3339)
	}
	return summary
}

// handleListTriggers handles GET /api/triggers
//
//	@Summary		List triggers
//	@Description	Returns a paginated list of triggers for the current user
//	@Tags			triggers
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			limit	query		int	false	"Maximum number of triggers to return (default 50, max 100)"
//	@Param			offset	query		int	false	"Number of triggers to skip"
//	@Success		200		{object}	object{triggers=[]TriggerSummary,total=int64,hasMore=bool}
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/triggers [get]
func (s *Server) handleListTriggers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse pagination
	limit := 50
	offset := 0
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	// Get user for filtering
	userID := s.getCurrentUserID(ctx)

	var dbTriggers []db.Trigger
	var total int64
	var err error

	if userID.Valid {
		dbTriggers, err = s.queries.ListTriggersByUser(ctx, db.ListTriggersByUserParams{
			CreatedByUserID: userID,
			Limit:           int32(limit),
			Offset:          int32(offset),
		})
		if err == nil {
			total, err = s.queries.CountTriggersByUser(ctx, userID)
		}
	} else {
		dbTriggers, err = s.queries.ListTriggers(ctx, db.ListTriggersParams{
			Limit:  int32(limit),
			Offset: int32(offset),
		})
		if err == nil {
			total, err = s.queries.CountTriggers(ctx)
		}
	}

	if err != nil {
		s.logger.Error("failed to list triggers", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list triggers")
		return
	}

	summaryGen := triggers.NewSummaryGenerator()
	results := make([]TriggerSummary, len(dbTriggers))
	for i, t := range dbTriggers {
		// Get conditions and actions for summary
		conditions, _ := s.queries.GetConditionsByTriggerID(ctx, t.ID)
		actions, _ := s.queries.GetActionsByTriggerID(ctx, t.ID)

		condSummary := summaryGen.GenerateConditionSummary(dbConditionsToTriggerConditions(conditions))
		actSummary := summaryGen.GenerateActionSummary(dbActionsToTriggerActions(actions))

		results[i] = toAPITriggerSummary(t, condSummary, actSummary)
	}

	s.jsonResponse(w, http.StatusOK, map[string]interface{}{
		"triggers": results,
		"total":    total,
		"hasMore":  int64(offset+len(results)) < total,
	})
}

// handleGetTrigger handles GET /api/triggers/{id}
//
//	@Summary		Get trigger
//	@Description	Returns a specific trigger with its conditions and actions
//	@Tags			triggers
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Trigger ID"
//	@Success		200	{object}	TriggerDetail
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Router			/triggers/{id} [get]
func (s *Server) handleGetTrigger(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid trigger ID")
		return
	}

	trigger, err := s.queries.GetTriggerByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Trigger not found")
		return
	}

	conditions, _ := s.queries.GetConditionsByTriggerID(ctx, trigger.ID)
	actions, _ := s.queries.GetActionsByTriggerID(ctx, trigger.ID)

	summaryGen := triggers.NewSummaryGenerator()
	triggerConditions := dbConditionsToTriggerConditions(conditions)
	triggerActions := dbActionsToTriggerActions(actions)

	detail := TriggerDetail{
		TriggerSummary:  toAPITriggerSummary(trigger, summaryGen.GenerateConditionSummary(triggerConditions), summaryGen.GenerateActionSummary(triggerActions)),
		Scope:           trigger.Scope,
		CooldownHours:   int(trigger.CooldownHours),
		Conditions:      dbConditionsToAPI(conditions),
		Actions:         dbActionsToAPI(actions),
		CreatedByUserID: uuidToString(trigger.CreatedByUserID),
	}

	if trigger.StatusMessage.Valid {
		detail.StatusMessage = &trigger.StatusMessage.String
	}
	if trigger.LastEvaluatedAt.Valid {
		ts := trigger.LastEvaluatedAt.Time.Format(time.RFC3339)
		detail.LastEvaluatedAt = &ts
	}

	s.jsonResponse(w, http.StatusOK, detail)
}

// handleCreateTrigger handles POST /api/triggers
//
//	@Summary		Create trigger
//	@Description	Creates a new trigger with conditions and actions. Initializes state for entities that already match conditions.
//	@Tags			triggers
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		CreateTriggerRequest	true	"Trigger configuration"
//	@Success		201		{object}	TriggerDetail
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/triggers [post]
func (s *Server) handleCreateTrigger(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req CreateTriggerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Basic validation
	if req.Name == "" {
		s.errorResponse(w, http.StatusBadRequest, "Name is required")
		return
	}

	userID := s.getCurrentUserID(ctx)
	if !userID.Valid {
		s.errorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	// Set defaults
	if req.Scope == "" {
		req.Scope = "personal"
	}
	if req.CooldownHours == 0 {
		req.CooldownHours = 24
	}
	if req.ScheduleIntervalMinutes == 0 {
		req.ScheduleIntervalMinutes = 5
	}
	if req.MaxFiresPerHour == 0 {
		req.MaxFiresPerHour = 100
	}

	// Validate actions - slack_message actions require a valid slack_webhook_id
	for _, action := range req.Actions {
		if action.Type == "slack_message" {
			if action.SlackWebhookID == nil || *action.SlackWebhookID == "" {
				s.errorResponse(w, http.StatusBadRequest, "slack_message actions require a slack_webhook_id")
				return
			}
			// Validate the webhook exists
			webhookID, err := parseUUID(*action.SlackWebhookID)
			if err != nil {
				s.errorResponse(w, http.StatusBadRequest, "Invalid slack_webhook_id format")
				return
			}
			_, err = s.queries.GetSlackWebhookByID(ctx, webhookID)
			if err != nil {
				s.errorResponse(w, http.StatusBadRequest, "Slack webhook not found")
				return
			}
		}
	}

	// Create trigger
	trigger, err := s.queries.CreateTrigger(ctx, db.CreateTriggerParams{
		Name:                    req.Name,
		Description:             ptrToText(req.Description),
		CreatedByUserID:         userID,
		Scope:                   req.Scope,
		EntityType:              req.EntityType,
		CooldownHours:           int32(req.CooldownHours),
		ScheduleIntervalMinutes: int32(req.ScheduleIntervalMinutes),
		MaxFiresPerHour:         int32(req.MaxFiresPerHour),
		IsEnabled:               true,
		Status:                  "active",
	})
	if err != nil {
		s.logger.Error("failed to create trigger", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create trigger")
		return
	}

	// Create conditions
	if err := s.createConditions(ctx, trigger.ID, nil, req.Conditions, 0); err != nil {
		s.logger.Error("failed to create conditions", "error", err)
		// Clean up trigger
		_ = s.queries.DeleteTrigger(ctx, trigger.ID)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create conditions")
		return
	}

	// Create actions
	for _, action := range req.Actions {
		var slackWebhookID pgtype.UUID
		if action.SlackWebhookID != nil && *action.SlackWebhookID != "" {
			slackWebhookID, _ = parseUUID(*action.SlackWebhookID)
		}
		_, err := s.queries.CreateTriggerAction(ctx, db.CreateTriggerActionParams{
			TriggerID:      trigger.ID,
			Position:       int32(action.Position),
			ActionType:     action.Type,
			Config:         action.Config,
			SlackWebhookID: slackWebhookID,
		})
		if err != nil {
			s.logger.Error("failed to create action", "error", err)
			// Clean up
			_ = s.queries.DeleteTrigger(ctx, trigger.ID)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to create actions")
			return
		}
	}

	// Initialize state for entities that already match the trigger's conditions
	// This prevents firing for entities already in the target state at trigger creation time
	if s.triggerEngine != nil {
		loadedTrigger, err := s.triggerEngine.LoadTrigger(ctx, pgtypeUUIDToGoogle(trigger.ID))
		if err != nil {
			s.logger.Warn("failed to load trigger for state initialization", "triggerID", trigger.ID, "error", err)
		} else {
			preMatchedCount, err := s.triggerEngine.InitializeState(ctx, loadedTrigger)
			if err != nil {
				s.logger.Warn("failed to initialize trigger state", "triggerID", trigger.ID, "error", err)
			} else if preMatchedCount > 0 {
				s.logger.Info("initialized trigger with pre-matched entities",
					"triggerID", trigger.ID,
					"preMatchedCount", preMatchedCount,
				)
			}
		}
	}

	// Return the created trigger
	s.handleGetTriggerByID(w, r, trigger.ID)
}

func (s *Server) createConditions(ctx context.Context, triggerID pgtype.UUID, parentID *pgtype.UUID, cond ConditionAPI, position int) error {
	// Create this condition
	var parentParam pgtype.UUID
	if parentID != nil {
		parentParam = *parentID
	}

	created, err := s.queries.CreateTriggerCondition(ctx, db.CreateTriggerConditionParams{
		TriggerID:         triggerID,
		ParentConditionID: parentParam,
		Position:          int32(position),
		ConditionType:     cond.Type,
		Config:            cond.Config,
	})
	if err != nil {
		return err
	}

	// Create children
	for i, child := range cond.Children {
		if err := s.createConditions(ctx, triggerID, &created.ID, child, i); err != nil {
			return err
		}
	}

	return nil
}

func (s *Server) handleGetTriggerByID(w http.ResponseWriter, r *http.Request, id pgtype.UUID) {
	// Use the existing handler logic
	ctx := r.Context()

	trigger, err := s.queries.GetTriggerByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Trigger not found")
		return
	}

	conditions, _ := s.queries.GetConditionsByTriggerID(ctx, trigger.ID)
	actions, _ := s.queries.GetActionsByTriggerID(ctx, trigger.ID)

	summaryGen := triggers.NewSummaryGenerator()
	triggerConditions := dbConditionsToTriggerConditions(conditions)
	triggerActions := dbActionsToTriggerActions(actions)

	detail := TriggerDetail{
		TriggerSummary:  toAPITriggerSummary(trigger, summaryGen.GenerateConditionSummary(triggerConditions), summaryGen.GenerateActionSummary(triggerActions)),
		Scope:           trigger.Scope,
		CooldownHours:   int(trigger.CooldownHours),
		Conditions:      dbConditionsToAPI(conditions),
		Actions:         dbActionsToAPI(actions),
		CreatedByUserID: uuidToString(trigger.CreatedByUserID),
	}

	if trigger.StatusMessage.Valid {
		detail.StatusMessage = &trigger.StatusMessage.String
	}
	if trigger.LastEvaluatedAt.Valid {
		ts := trigger.LastEvaluatedAt.Time.Format(time.RFC3339)
		detail.LastEvaluatedAt = &ts
	}

	s.jsonResponse(w, http.StatusCreated, detail)
}

// handleUpdateTrigger handles PUT /api/triggers/{id}
//
//	@Summary		Update trigger
//	@Description	Updates an existing trigger's configuration, conditions, and/or actions
//	@Tags			triggers
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string					true	"Trigger ID"
//	@Param			request	body		UpdateTriggerRequest	true	"Updated trigger configuration"
//	@Success		200		{object}	TriggerDetail
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		404		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/triggers/{id} [put]
func (s *Server) handleUpdateTrigger(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid trigger ID")
		return
	}

	existing, err := s.queries.GetTriggerByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Trigger not found")
		return
	}

	var req UpdateTriggerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Apply updates
	name := existing.Name
	if req.Name != nil {
		name = *req.Name
	}
	description := existing.Description
	if req.Description != nil {
		description = ptrToText(req.Description)
	}
	scope := existing.Scope
	if req.Scope != nil {
		scope = *req.Scope
	}
	cooldownHours := existing.CooldownHours
	if req.CooldownHours != nil {
		cooldownHours = int32(*req.CooldownHours)
	}
	scheduleIntervalMinutes := existing.ScheduleIntervalMinutes
	if req.ScheduleIntervalMinutes != nil {
		scheduleIntervalMinutes = int32(*req.ScheduleIntervalMinutes)
	}
	maxFiresPerHour := existing.MaxFiresPerHour
	if req.MaxFiresPerHour != nil {
		maxFiresPerHour = int32(*req.MaxFiresPerHour)
	}

	// Validate actions if provided - slack_message actions require a valid slack_webhook_id
	if req.Actions != nil {
		for _, action := range req.Actions {
			if action.Type == "slack_message" {
				if action.SlackWebhookID == nil || *action.SlackWebhookID == "" {
					s.errorResponse(w, http.StatusBadRequest, "slack_message actions require a slack_webhook_id")
					return
				}
				// Validate the webhook exists
				webhookID, err := parseUUID(*action.SlackWebhookID)
				if err != nil {
					s.errorResponse(w, http.StatusBadRequest, "Invalid slack_webhook_id format")
					return
				}
				_, err = s.queries.GetSlackWebhookByID(ctx, webhookID)
				if err != nil {
					s.errorResponse(w, http.StatusBadRequest, "Slack webhook not found")
					return
				}
			}
		}
	}

	_, err = s.queries.UpdateTrigger(ctx, db.UpdateTriggerParams{
		ID:                      id,
		Name:                    name,
		Description:             description,
		Scope:                   scope,
		EntityType:              existing.EntityType,
		CooldownHours:           cooldownHours,
		ScheduleIntervalMinutes: scheduleIntervalMinutes,
		MaxFiresPerHour:         maxFiresPerHour,
	})
	if err != nil {
		s.logger.Error("failed to update trigger", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update trigger")
		return
	}

	// Update conditions if provided
	if req.Conditions != nil {
		_ = s.queries.DeleteConditionsByTriggerID(ctx, id)
		if err := s.createConditions(ctx, id, nil, *req.Conditions, 0); err != nil {
			s.logger.Error("failed to update conditions", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to update conditions")
			return
		}
	}

	// Update actions if provided
	if req.Actions != nil {
		_ = s.queries.DeleteActionsByTriggerID(ctx, id)
		for _, action := range req.Actions {
			var slackWebhookID pgtype.UUID
			if action.SlackWebhookID != nil && *action.SlackWebhookID != "" {
				slackWebhookID, _ = parseUUID(*action.SlackWebhookID)
			}
			_, err := s.queries.CreateTriggerAction(ctx, db.CreateTriggerActionParams{
				TriggerID:      id,
				Position:       int32(action.Position),
				ActionType:     action.Type,
				Config:         action.Config,
				SlackWebhookID: slackWebhookID,
			})
			if err != nil {
				s.logger.Error("failed to update action", "error", err)
				s.errorResponse(w, http.StatusInternalServerError, "Failed to update actions")
				return
			}
		}
	}

	// Return updated trigger
	s.handleGetTriggerByID(w, r, id)
}

// handleDeleteTrigger handles DELETE /api/triggers/{id}
//
//	@Summary		Delete trigger
//	@Description	Deletes a trigger and its associated conditions and actions
//	@Tags			triggers
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path	string	true	"Trigger ID"
//	@Success		204	"Trigger deleted"
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/triggers/{id} [delete]
func (s *Server) handleDeleteTrigger(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid trigger ID")
		return
	}

	_, err = s.queries.GetTriggerByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Trigger not found")
		return
	}

	if err := s.queries.DeleteTrigger(ctx, id); err != nil {
		s.logger.Error("failed to delete trigger", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete trigger")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// handleEnableTrigger handles POST /api/triggers/{id}/enable
//
//	@Summary		Enable trigger
//	@Description	Enables a trigger so it will be evaluated and fire when conditions are met
//	@Tags			triggers
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Trigger ID"
//	@Success		200	{object}	TriggerSummary
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Router			/triggers/{id}/enable [post]
func (s *Server) handleEnableTrigger(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid trigger ID")
		return
	}

	trigger, err := s.queries.EnableTrigger(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Trigger not found")
		return
	}

	summaryGen := triggers.NewSummaryGenerator()
	conditions, _ := s.queries.GetConditionsByTriggerID(ctx, trigger.ID)
	actions, _ := s.queries.GetActionsByTriggerID(ctx, trigger.ID)

	s.jsonResponse(w, http.StatusOK, toAPITriggerSummary(
		trigger,
		summaryGen.GenerateConditionSummary(dbConditionsToTriggerConditions(conditions)),
		summaryGen.GenerateActionSummary(dbActionsToTriggerActions(actions)),
	))
}

// handleDisableTrigger handles POST /api/triggers/{id}/disable
//
//	@Summary		Disable trigger
//	@Description	Disables a trigger so it will not be evaluated or fire
//	@Tags			triggers
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Trigger ID"
//	@Success		200	{object}	TriggerSummary
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Router			/triggers/{id}/disable [post]
func (s *Server) handleDisableTrigger(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid trigger ID")
		return
	}

	trigger, err := s.queries.DisableTrigger(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Trigger not found")
		return
	}

	summaryGen := triggers.NewSummaryGenerator()
	conditions, _ := s.queries.GetConditionsByTriggerID(ctx, trigger.ID)
	actions, _ := s.queries.GetActionsByTriggerID(ctx, trigger.ID)

	s.jsonResponse(w, http.StatusOK, toAPITriggerSummary(
		trigger,
		summaryGen.GenerateConditionSummary(dbConditionsToTriggerConditions(conditions)),
		summaryGen.GenerateActionSummary(dbActionsToTriggerActions(actions)),
	))
}

// handleTestTrigger handles POST /api/triggers/{id}/test
//
//	@Summary		Test trigger
//	@Description	Performs a dry-run test to check which entities would match the trigger's conditions without executing actions
//	@Tags			triggers
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Trigger ID"
//	@Success		200	{object}	TriggerTestResult
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Failure		503	{object}	docs.ErrorResponse
//	@Router			/triggers/{id}/test [post]
func (s *Server) handleTestTrigger(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	triggerID, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid trigger ID")
		return
	}

	// Use TriggerEngine for dry-run testing
	if s.triggerEngine == nil {
		s.errorResponse(w, http.StatusServiceUnavailable, "Trigger engine not available")
		return
	}

	// Load the trigger through the engine
	trigger, err := s.triggerEngine.LoadTrigger(ctx, pgtypeUUIDToGoogle(triggerID))
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Trigger not found")
		return
	}

	// Use the engine's dry-run test capability
	matchingEntities, err := s.triggerEngine.TestTrigger(ctx, trigger)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "Test failed: "+err.Error())
		return
	}

	// Convert to API response format
	apiEntities := make([]map[string]interface{}, len(matchingEntities))
	for i, entity := range matchingEntities {
		apiEntities[i] = map[string]interface{}{
			"id":   entity.ID.String(),
			"type": string(entity.Type),
			"data": entity.Data,
		}
	}

	result := TriggerTestResult{
		WouldFire:        len(matchingEntities) > 0,
		MatchingEntities: apiEntities,
	}

	s.jsonResponse(w, http.StatusOK, result)
}

// handleListTriggerExecutions handles GET /api/triggers/{id}/executions
//
//	@Summary		List trigger executions
//	@Description	Returns a paginated list of executions for a specific trigger
//	@Tags			triggers
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id		path		string	true	"Trigger ID"
//	@Param			limit	query		int		false	"Maximum number of executions to return (default 50, max 100)"
//	@Param			offset	query		int		false	"Number of executions to skip"
//	@Success		200		{object}	object{executions=[]TriggerExecution,total=int64,hasMore=bool}
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		404		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/triggers/{id}/executions [get]
func (s *Server) handleListTriggerExecutions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid trigger ID")
		return
	}

	_, err = s.queries.GetTriggerByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Trigger not found")
		return
	}

	// Parse pagination
	limit := 50
	offset := 0
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	executions, err := s.queries.ListExecutionsByTriggerID(ctx, db.ListExecutionsByTriggerIDParams{
		TriggerID: id,
		Limit:     int32(limit),
		Offset:    int32(offset),
	})
	if err != nil {
		s.logger.Error("failed to list executions", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list executions")
		return
	}

	total, _ := s.queries.CountExecutionsByTriggerID(ctx, id)

	results := make([]TriggerExecution, len(executions))
	for i, e := range executions {
		results[i] = dbExecutionToAPI(e)
	}

	s.jsonResponse(w, http.StatusOK, map[string]interface{}{
		"executions": results,
		"total":      total,
		"hasMore":    int64(offset+len(results)) < total,
	})
}

// handleListAllExecutions handles GET /api/triggers/executions
//
//	@Summary		List all executions
//	@Description	Returns a paginated list of all trigger executions across all triggers
//	@Tags			triggers
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			limit	query		int	false	"Maximum number of executions to return (default 50, max 100)"
//	@Param			offset	query		int	false	"Number of executions to skip"
//	@Success		200		{object}	object{executions=[]TriggerExecution,total=int64}
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/triggers/executions [get]
func (s *Server) handleListAllExecutions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse pagination
	limit := 50
	offset := 0
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	executions, err := s.queries.ListAllExecutions(ctx, db.ListAllExecutionsParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		s.logger.Error("failed to list executions", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list executions")
		return
	}

	total, _ := s.queries.CountAllExecutions(ctx)

	results := make([]TriggerExecution, len(executions))
	for i, e := range executions {
		results[i] = dbExecutionToAPI(e)
	}

	s.jsonResponse(w, http.StatusOK, map[string]interface{}{
		"executions": results,
		"total":      total,
	})
}

// handleAnalyzeLoop handles POST /api/triggers/analyze-loop
//
//	@Summary		Analyze trigger loops
//	@Description	Analyzes all active triggers to detect potential infinite loops where a trigger both mutates and has conditions on the same field
//	@Tags			triggers
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{object}	LoopAnalysisResult
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/triggers/analyze-loop [post]
func (s *Server) handleAnalyzeLoop(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get all active triggers
	dbTriggers, err := s.queries.ListTriggers(ctx, db.ListTriggersParams{
		Limit:  1000,
		Offset: 0,
	})
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "Failed to fetch triggers")
		return
	}

	// Build a graph of trigger dependencies based on field mutations and field conditions
	// Map: field -> triggers that mutate this field
	fieldMutators := make(map[string][]string) // field -> trigger IDs
	// Map: field -> triggers that have conditions on this field (field_equals, field_not_equals, field_comparison)
	fieldConditions := make(map[string][]string) // field -> trigger IDs

	for _, t := range dbTriggers {
		if t.Status != "active" {
			continue
		}

		triggerID := uuidToString(t.ID)

		// Get actions for this trigger
		actions, _ := s.queries.GetActionsByTriggerID(ctx, t.ID)
		for _, a := range actions {
			if a.ActionType == "field_mutation" {
				var cfg struct {
					Field string `json:"field"`
				}
				if err := json.Unmarshal(a.Config, &cfg); err == nil && cfg.Field != "" {
					fieldMutators[cfg.Field] = append(fieldMutators[cfg.Field], triggerID)
				}
			}
		}

		// Get conditions for this trigger - check for field-based conditions
		conditions, _ := s.queries.GetConditionsByTriggerID(ctx, t.ID)
		for _, c := range conditions {
			// Check for current field-based condition types
			if c.ConditionType == "field_equals" || c.ConditionType == "field_not_equals" || c.ConditionType == "field_comparison" {
				var cfg struct {
					Field string `json:"field"`
				}
				if err := json.Unmarshal(c.Config, &cfg); err == nil && cfg.Field != "" {
					fieldConditions[cfg.Field] = append(fieldConditions[cfg.Field], triggerID)
				}
			}
		}
	}

	// Detect potential loops: trigger A mutates field X and also has a condition on field X
	// This could cause the trigger to re-fire after its own mutation
	var warnings []map[string]interface{}
	visited := make(map[string]bool)

	for field, mutators := range fieldMutators {
		conditionTriggers := fieldConditions[field]
		for _, mutatorID := range mutators {
			for _, condTriggerID := range conditionTriggers {
				if mutatorID == condTriggerID {
					// Self-loop: trigger has condition on and mutates the same field
					key := mutatorID + "-self-" + field
					if !visited[key] {
						visited[key] = true
						warnings = append(warnings, map[string]interface{}{
							"type":      "self_loop",
							"triggerID": mutatorID,
							"field":     field,
							"message":   "Trigger both mutates and has condition on field '" + field + "', which may cause repeated firing",
						})
					}
				}
			}
		}
	}

	result := LoopAnalysisResult{
		HasLoops: len(warnings) > 0,
		Warnings: warnings,
	}

	s.jsonResponse(w, http.StatusOK, result)
}

// Helper functions

func dbConditionsToAPI(conditions []db.TriggerCondition) ConditionAPI {
	// Build tree structure
	childMap := make(map[string][]db.TriggerCondition)
	var roots []db.TriggerCondition

	for _, c := range conditions {
		if !c.ParentConditionID.Valid {
			roots = append(roots, c)
		} else {
			parentID := uuidToString(c.ParentConditionID)
			childMap[parentID] = append(childMap[parentID], c)
		}
	}

	// Return single root condition (with nested children)
	if len(roots) == 1 {
		return dbConditionToAPIWithChildren(roots[0], childMap)
	}

	// Multiple roots - wrap in AND group (shouldn't happen with proper data)
	if len(roots) > 1 {
		children := make([]ConditionAPI, len(roots))
		for i, root := range roots {
			children[i] = dbConditionToAPIWithChildren(root, childMap)
		}
		return ConditionAPI{
			Type:     "and",
			Config:   json.RawMessage(`{}`),
			Children: children,
		}
	}

	// No conditions - return empty default
	return ConditionAPI{
		Type:   "field_equals",
		Config: json.RawMessage(`{"field":"","value":""}`),
	}
}

func dbConditionToAPIWithChildren(c db.TriggerCondition, childMap map[string][]db.TriggerCondition) ConditionAPI {
	api := ConditionAPI{
		ID:     uuidToString(c.ID),
		Type:   c.ConditionType,
		Config: c.Config,
	}

	if children, ok := childMap[uuidToString(c.ID)]; ok {
		api.Children = make([]ConditionAPI, len(children))
		for i, child := range children {
			api.Children[i] = dbConditionToAPIWithChildren(child, childMap)
		}
	}

	return api
}

func dbActionsToAPI(actions []db.TriggerAction) []ActionAPI {
	result := make([]ActionAPI, len(actions))
	for i, a := range actions {
		result[i] = ActionAPI{
			ID:       uuidToString(a.ID),
			Type:     a.ActionType,
			Position: int(a.Position),
			Config:   a.Config,
		}
		if a.SlackWebhookID.Valid {
			id := uuidToString(a.SlackWebhookID)
			result[i].SlackWebhookID = &id
		}
	}
	return result
}

func dbConditionsToTriggerConditions(conditions []db.TriggerCondition) []triggers.Condition {
	result := make([]triggers.Condition, len(conditions))
	for i, c := range conditions {
		result[i] = triggers.Condition{
			ID:        pgtypeUUIDToGoogle(c.ID),
			TriggerID: pgtypeUUIDToGoogle(c.TriggerID),
			Type:      triggers.ConditionType(c.ConditionType),
			Config:    c.Config,
			Position:  int(c.Position),
		}
		if c.ParentConditionID.Valid {
			id := pgtypeUUIDToGoogle(c.ParentConditionID)
			result[i].ParentConditionID = &id
		}
	}
	return result
}

func dbActionsToTriggerActions(actions []db.TriggerAction) []triggers.Action {
	result := make([]triggers.Action, len(actions))
	for i, a := range actions {
		result[i] = triggers.Action{
			ID:        pgtypeUUIDToGoogle(a.ID),
			TriggerID: pgtypeUUIDToGoogle(a.TriggerID),
			Type:      triggers.ActionType(a.ActionType),
			Position:  int(a.Position),
			Config:    a.Config,
		}
	}
	return result
}

func dbExecutionToAPI(e db.TriggerExecution) TriggerExecution {
	exec := TriggerExecution{
		ID:         uuidToString(e.ID),
		TriggerID:  uuidToString(e.TriggerID),
		EntityType: e.EntityType,
		EntityID:   uuidToString(e.EntityID),
		Status:     e.Status,
		ChainDepth: int(e.ChainDepth),
	}

	if e.ExecutedAt.Valid {
		exec.ExecutedAt = e.ExecutedAt.Time.Format(time.RFC3339)
	}

	if e.ErrorMessage.Valid {
		exec.ErrorMessage = &e.ErrorMessage.String
	}

	if len(e.EntitySnapshot) > 0 {
		var snapshot map[string]interface{}
		if err := json.Unmarshal(e.EntitySnapshot, &snapshot); err == nil {
			exec.EntitySnapshot = snapshot
		}
	}

	if len(e.ActionResults) > 0 {
		var results []map[string]interface{}
		if err := json.Unmarshal(e.ActionResults, &results); err == nil {
			exec.ActionResults = results
		}
	}

	return exec
}

func pgtypeUUIDToGoogle(id pgtype.UUID) uuid.UUID {
	if !id.Valid {
		return uuid.Nil
	}
	return uuid.UUID(id.Bytes)
}
