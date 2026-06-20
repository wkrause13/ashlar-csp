package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/db"
)

var _ = docs.ErrorResponse{}

var errInvalidGoalActivityTarget = errors.New("invalid goal activity target")

var validGoalActivityLinkSourceTypes = map[string]struct{}{
	"activity_log":   {},
	"gmail_email":    {},
	"calendar_event": {},
	"gong_call":      {},
	"zendesk_ticket": {},
}

type GoalActivityLinksResponse struct {
	Goals []ActivityGoalResponse `json:"goals"`
}

type ReplaceGoalActivityLinksRequest struct {
	SourceType       string                    `json:"sourceType"`
	SourceRecordID   *string                   `json:"sourceRecordId,omitempty"`
	ConversationKey  *string                   `json:"conversationKey,omitempty"`
	GoalIDs          []string                  `json:"goalIds,omitempty"`
	GoalAttributions *[]GoalAttributionRequest `json:"goalAttributions,omitempty"`
}

type GoalAttributionRequest struct {
	GoalID           string  `json:"goalId"`
	Rationale        *string `json:"rationale,omitempty"`
	EvidenceStrength *string `json:"evidenceStrength,omitempty"`
}

type goalActivityLinkTarget struct {
	SourceType      string
	SourceRecordID  pgtype.UUID
	ConversationKey pgtype.Text
}

type resolvedGoalActivityAttribution struct {
	GoalID           pgtype.UUID
	Rationale        pgtype.Text
	EvidenceStrength string
	CreatedByUserID  pgtype.UUID
}

func parseGoalActivityLinkTarget(sourceType string, sourceRecordID, conversationKey *string) (goalActivityLinkTarget, error) {
	sourceType = strings.TrimSpace(sourceType)
	if _, ok := validGoalActivityLinkSourceTypes[sourceType]; !ok {
		return goalActivityLinkTarget{}, errInvalidGoalActivityTarget
	}

	switch sourceType {
	case "gmail_email":
		if conversationKey == nil || strings.TrimSpace(*conversationKey) == "" {
			return goalActivityLinkTarget{}, errInvalidGoalActivityTarget
		}
		if sourceRecordID != nil && strings.TrimSpace(*sourceRecordID) != "" {
			return goalActivityLinkTarget{}, errInvalidGoalActivityTarget
		}
		return goalActivityLinkTarget{
			SourceType:      sourceType,
			ConversationKey: pgtype.Text{String: strings.TrimSpace(*conversationKey), Valid: true},
		}, nil
	default:
		if sourceRecordID == nil || strings.TrimSpace(*sourceRecordID) == "" {
			return goalActivityLinkTarget{}, errInvalidGoalActivityTarget
		}
		if conversationKey != nil && strings.TrimSpace(*conversationKey) != "" {
			return goalActivityLinkTarget{}, errInvalidGoalActivityTarget
		}
		parsedSourceRecordID, err := parseUUID(strings.TrimSpace(*sourceRecordID))
		if err != nil {
			return goalActivityLinkTarget{}, errInvalidGoalActivityTarget
		}
		return goalActivityLinkTarget{
			SourceType:     sourceType,
			SourceRecordID: parsedSourceRecordID,
		}, nil
	}
}

func goalActivityLinkResponseFromSourceRecordRow(row db.ListGoalLinksBySourceRecordRow) ActivityGoalResponse {
	return ActivityGoalResponse{
		ID:                uuidToString(row.ID),
		Title:             row.Title,
		Status:            row.Status,
		Rationale:         textToPtr(row.Rationale),
		EvidenceStrength:  goalEvidenceStrengthOrDefault(row.EvidenceStrength),
		CreatedByAgent:    textToPtr(row.CreatedByAgent),
		LastEditedByAgent: textToPtr(row.LastEditedByAgent),
	}
}

func goalActivityLinkResponseFromConversationRow(row db.ListGoalLinksByConversationKeyRow) ActivityGoalResponse {
	return ActivityGoalResponse{
		ID:                uuidToString(row.ID),
		Title:             row.Title,
		Status:            row.Status,
		Rationale:         textToPtr(row.Rationale),
		EvidenceStrength:  goalEvidenceStrengthOrDefault(row.EvidenceStrength),
		CreatedByAgent:    textToPtr(row.CreatedByAgent),
		LastEditedByAgent: textToPtr(row.LastEditedByAgent),
	}
}

func (s *Server) listGoalLinksForTarget(ctx context.Context, queries db.Querier, companyID pgtype.UUID, target goalActivityLinkTarget) ([]ActivityGoalResponse, error) {
	if target.ConversationKey.Valid {
		rows, err := queries.ListGoalLinksByConversationKey(ctx, db.ListGoalLinksByConversationKeyParams{
			CompanyID:       companyID,
			SourceType:      target.SourceType,
			ConversationKey: target.ConversationKey,
		})
		if err != nil {
			return nil, err
		}

		goals := make([]ActivityGoalResponse, 0, len(rows))
		for _, row := range rows {
			goals = append(goals, goalActivityLinkResponseFromConversationRow(row))
		}
		return goals, nil
	}

	rows, err := queries.ListGoalLinksBySourceRecord(ctx, db.ListGoalLinksBySourceRecordParams{
		CompanyID:      companyID,
		SourceType:     target.SourceType,
		SourceRecordID: target.SourceRecordID,
	})
	if err != nil {
		return nil, err
	}

	goals := make([]ActivityGoalResponse, 0, len(rows))
	for _, row := range rows {
		goals = append(goals, goalActivityLinkResponseFromSourceRecordRow(row))
	}
	return goals, nil
}

func (s *Server) clearGoalLinksForTarget(ctx context.Context, queries db.Querier, companyID pgtype.UUID, target goalActivityLinkTarget) error {
	if target.ConversationKey.Valid {
		return queries.ClearGoalLinksByConversationKey(ctx, db.ClearGoalLinksByConversationKeyParams{
			CompanyID:       companyID,
			SourceType:      target.SourceType,
			ConversationKey: target.ConversationKey,
		})
	}

	return queries.ClearGoalLinksBySourceRecord(ctx, db.ClearGoalLinksBySourceRecordParams{
		CompanyID:      companyID,
		SourceType:     target.SourceType,
		SourceRecordID: target.SourceRecordID,
	})
}

func (s *Server) replaceGoalLinksForTarget(ctx context.Context, queries db.Querier, companyID pgtype.UUID, target goalActivityLinkTarget, attributions []resolvedGoalActivityAttribution, agentMarker string) error {
	if err := s.clearGoalLinksForTarget(ctx, queries, companyID, target); err != nil {
		return err
	}

	for _, attribution := range attributions {
		if err := queries.AddGoalActivityLink(ctx, db.AddGoalActivityLinkParams{
			GoalID:           attribution.GoalID,
			CompanyID:        companyID,
			SourceType:       target.SourceType,
			SourceRecordID:   target.SourceRecordID,
			ConversationKey:  target.ConversationKey,
			Rationale:        attribution.Rationale,
			EvidenceStrength: attribution.EvidenceStrength,
			CreatedByUserID:  attribution.CreatedByUserID,
			CreatedByAgent:   agentText(agentMarker),
		}); err != nil {
			return err
		}
	}

	return nil
}

func (s *Server) resolveGoalActivityAttributions(ctx context.Context, queries db.Querier, companyID pgtype.UUID, reqs []GoalAttributionRequest, createdByUserID pgtype.UUID) ([]ActivityGoalResponse, []resolvedGoalActivityAttribution, error) {
	if len(reqs) == 0 {
		return []ActivityGoalResponse{}, nil, nil
	}

	goalIDs := make([]string, 0, len(reqs))
	metadataByGoalID := make(map[string]resolvedGoalActivityAttribution, len(reqs))
	seen := make(map[string]struct{}, len(reqs))
	for _, req := range reqs {
		goalID, err := parseUUID(strings.TrimSpace(req.GoalID))
		if err != nil {
			return nil, nil, errInvalidActivityLogGoals
		}

		key := uuidToString(goalID)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}

		evidenceStrength, err := normalizeGoalEvidenceStrength(req.EvidenceStrength)
		if err != nil {
			return nil, nil, errInvalidActivityLogGoals
		}

		attribution := resolvedGoalActivityAttribution{
			GoalID:           goalID,
			Rationale:        optionalGoalText(req.Rationale),
			EvidenceStrength: evidenceStrength,
			CreatedByUserID:  createdByUserID,
		}
		metadataByGoalID[key] = attribution
		goalIDs = append(goalIDs, key)
	}

	resolvedGoals, parsedGoalIDs, err := s.resolveActivityLogGoals(ctx, queries, companyID, goalIDs)
	if err != nil {
		return nil, nil, err
	}

	attributions := make([]resolvedGoalActivityAttribution, 0, len(parsedGoalIDs))
	responses := make([]ActivityGoalResponse, 0, len(parsedGoalIDs))
	for i, goalID := range parsedGoalIDs {
		key := uuidToString(goalID)
		attribution, ok := metadataByGoalID[key]
		if !ok {
			return nil, nil, errInvalidActivityLogGoals
		}

		response := resolvedGoals[i]
		response.Rationale = textToPtr(attribution.Rationale)
		response.EvidenceStrength = attribution.EvidenceStrength

		attributions = append(attributions, attribution)
		responses = append(responses, response)
	}

	return responses, attributions, nil
}

func goalAttributionRequestsFromIDs(goalIDs []string) []GoalAttributionRequest {
	attributions := make([]GoalAttributionRequest, 0, len(goalIDs))
	for _, goalID := range goalIDs {
		attributions = append(attributions, GoalAttributionRequest{GoalID: goalID})
	}
	return attributions
}

func currentUserIDForGoalActivityLink(ctx context.Context, queries db.Querier) pgtype.UUID {
	user := getUserFromContext(ctx)
	if user == nil || strings.TrimSpace(user.Email) == "" {
		return pgtype.UUID{}
	}

	userID, err := queries.GetUserIDByEmail(ctx, user.Email)
	if err != nil {
		return pgtype.UUID{}
	}
	return userID
}

// handleListGoalActivityLinks lists goals linked to a given activity source for a company.
//
//	@Summary		List goal activity links
//	@Description	Returns goals linked to a specific activity (by sourceType and sourceRecordId or conversationKey) for the given company
//	@Tags			goals
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id					path		string	true	"Company UUID"
//	@Param			sourceType			query		string	true	"Activity source type"	Enums(activity_log, gmail_email, calendar_event, gong_call, zendesk_ticket)
//	@Param			sourceRecordId		query		string	false	"Source record UUID (required for non-gmail sourceTypes)"
//	@Param			conversationKey		query		string	false	"Conversation key (required for gmail_email sourceType)"
//	@Success		200					{object}	GoalActivityLinksResponse	"Linked goals"
//	@Failure		400					{object}	docs.ErrorResponse			"Invalid company ID or goal activity target"
//	@Failure		500					{object}	docs.ErrorResponse			"Failed to list goal activity links"
//	@Router			/companies/{id}/goal-activity-links [get]
func (s *Server) handleListGoalActivityLinks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid company ID")
		return
	}

	sourceType := r.URL.Query().Get("sourceType")
	sourceRecordID := r.URL.Query().Get("sourceRecordId")
	conversationKey := r.URL.Query().Get("conversationKey")

	var sourceRecordIDPtr *string
	if strings.TrimSpace(sourceRecordID) != "" {
		sourceRecordIDPtr = &sourceRecordID
	}
	var conversationKeyPtr *string
	if strings.TrimSpace(conversationKey) != "" {
		conversationKeyPtr = &conversationKey
	}

	target, err := parseGoalActivityLinkTarget(sourceType, sourceRecordIDPtr, conversationKeyPtr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid goal activity target")
		return
	}

	goals, err := s.listGoalLinksForTarget(ctx, s.queries, companyID, target)
	if err != nil {
		s.logger.Error("failed to list goal activity links", "error", err, "company_id", r.PathValue("id"), "source_type", target.SourceType)
		s.errorResponse(w, http.StatusInternalServerError, "failed to list goal activity links")
		return
	}
	if goals == nil {
		goals = []ActivityGoalResponse{}
	}

	s.jsonResponse(w, http.StatusOK, GoalActivityLinksResponse{Goals: goals})
}

// handleReplaceGoalActivityLinks replaces the set of goals linked to a given activity source.
//
//	@Summary		Replace goal activity links
//	@Description	Replaces the set of goals linked to a given activity source for a company, optionally with rationale and evidence strength per goal
//	@Tags			goals
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string								true	"Company UUID"
//	@Param			request	body		ReplaceGoalActivityLinksRequest		true	"Replacement payload (sourceType + goalIds or goalAttributions)"
//	@Success		200		{object}	GoalActivityLinksResponse			"Resulting linked goals"
//	@Failure		400		{object}	docs.ErrorResponse					"Invalid request body, company ID, target, or goalIds"
//	@Failure		500		{object}	docs.ErrorResponse					"Failed to replace goal activity links"
//	@Router			/companies/{id}/goal-activity-links [put]
func (s *Server) handleReplaceGoalActivityLinks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid company ID")
		return
	}

	var req ReplaceGoalActivityLinksRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	target, err := parseGoalActivityLinkTarget(req.SourceType, req.SourceRecordID, req.ConversationKey)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid goal activity target")
		return
	}

	var linkedGoals []ActivityGoalResponse
	err = s.withWriteQuerier(ctx, func(queries db.Querier) error {
		attributionRequests := goalAttributionRequestsFromIDs(req.GoalIDs)
		if req.GoalAttributions != nil {
			attributionRequests = *req.GoalAttributions
		}

		resolvedGoals, attributions, err := s.resolveGoalActivityAttributions(ctx, queries, companyID, attributionRequests, currentUserIDForGoalActivityLink(ctx, queries))
		if err != nil {
			return err
		}

		if err := s.replaceGoalLinksForTarget(ctx, queries, companyID, target, attributions, ""); err != nil {
			return err
		}

		linkedGoals = resolvedGoals
		return nil
	})
	if err != nil {
		if errors.Is(err, errInvalidActivityLogGoals) {
			s.errorResponse(w, http.StatusBadRequest, "Invalid goalIds")
			return
		}
		s.logger.Error("failed to replace goal activity links", "error", err, "company_id", r.PathValue("id"), "source_type", target.SourceType)
		s.errorResponse(w, http.StatusInternalServerError, "failed to replace goal activity links")
		return
	}

	if linkedGoals == nil {
		linkedGoals = []ActivityGoalResponse{}
	}

	s.jsonResponse(w, http.StatusOK, GoalActivityLinksResponse{Goals: linkedGoals})
}
