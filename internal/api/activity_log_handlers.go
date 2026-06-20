package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/db"
)

// Ensure docs package is imported for Swagger annotations
var _ = docs.ErrorResponse{}

// ActivityLogResponse represents an activity log in API responses
type ActivityLogResponse struct {
	ID                string                         `json:"id"`
	CompanyID         string                         `json:"companyId"`
	ActivityTypeID    string                         `json:"activityTypeId,omitempty"`
	ActivityTypeName  string                         `json:"activityTypeName,omitempty"`
	ActivityTypeIcon  string                         `json:"activityTypeIcon,omitempty"`
	ActivityTypeColor string                         `json:"activityTypeColor,omitempty"`
	SystemType        string                         `json:"systemType,omitempty"`
	Subject           string                         `json:"subject,omitempty"`
	Content           string                         `json:"content,omitempty"`
	ActivityDate      string                         `json:"activityDate"`
	CustomFieldValues json.RawMessage                `json:"customFieldValues"`
	Transcript        *ActivityLogTranscriptResponse `json:"transcript,omitempty"`
	CreatedByUserID   string                         `json:"createdByUserId,omitempty"`
	CreatedByName     string                         `json:"createdByName,omitempty"`
	CreatedByEmail    string                         `json:"createdByEmail,omitempty"`
	InternalAttendees []AttendeeUserResponse         `json:"internalAttendees,omitempty"`
	ExternalAttendees []ContactSimpleResponse        `json:"externalAttendees,omitempty"`
	Goals             []ActivityGoalResponse         `json:"goals"`
	CreatedAt         string                         `json:"createdAt"`
	UpdatedAt         string                         `json:"updatedAt"`
}

// ActivityGoalResponse represents a goal linked to an activity log.
type ActivityGoalResponse struct {
	ID                string  `json:"id"`
	Title             string  `json:"title"`
	Status            string  `json:"status"`
	Rationale         *string `json:"rationale,omitempty"`
	EvidenceStrength  string  `json:"evidenceStrength,omitempty"`
	CreatedByAgent    *string `json:"createdByAgent,omitempty"`
	LastEditedByAgent *string `json:"lastEditedByAgent,omitempty"`
}

// AttendeeUserResponse represents a user attendee in API responses
type AttendeeUserResponse struct {
	ID    string `json:"id"`
	Name  string `json:"name,omitempty"`
	Email string `json:"email"`
}

// ContactSimpleResponse represents a contact in API responses
type ContactSimpleResponse struct {
	ID        string `json:"id"`
	FirstName string `json:"firstName,omitempty"`
	LastName  string `json:"lastName,omitempty"`
	Email     string `json:"email,omitempty"`
	Title     string `json:"title,omitempty"`
}

type ActivityLogTranscriptResponse struct {
	ProcessingState  string          `json:"processingState"`
	ShortSummary     string          `json:"shortSummary,omitempty"`
	DetailedSummary  string          `json:"detailedSummary,omitempty"`
	Highlights       []string        `json:"highlights,omitempty"`
	ActionItems      json.RawMessage `json:"actionItems,omitempty"`
	CallOutline      json.RawMessage `json:"callOutline,omitempty"`
	ParsedTranscript json.RawMessage `json:"parsedTranscript,omitempty"`
	LastError        string          `json:"lastError,omitempty"`
	LastProcessedAt  string          `json:"lastProcessedAt,omitempty"`
}

// CreateActivityLogRequest represents a request to create an activity log
type CreateActivityLogRequest struct {
	ActivityTypeID    string          `json:"activityTypeId,omitempty"`
	Subject           string          `json:"subject,omitempty"`
	Content           string          `json:"content,omitempty"`
	ActivityDate      string          `json:"activityDate,omitempty"`
	CustomFieldValues json.RawMessage `json:"customFieldValues,omitempty"`
	InternalAttendees []string        `json:"internalAttendees,omitempty"`
	ExternalAttendees []string        `json:"externalAttendees,omitempty"`
	GoalIDs           []string        `json:"goalIds,omitempty"`
}

// UpdateActivityLogRequest represents a request to update an activity log
type UpdateActivityLogRequest struct {
	Subject           string          `json:"subject,omitempty"`
	Content           string          `json:"content,omitempty"`
	ActivityDate      string          `json:"activityDate,omitempty"`
	CustomFieldValues json.RawMessage `json:"customFieldValues,omitempty"`
	InternalAttendees []string        `json:"internalAttendees,omitempty"`
	ExternalAttendees []string        `json:"externalAttendees,omitempty"`
	GoalIDs           *[]string       `json:"goalIds,omitempty"`
}

var errInvalidActivityLogGoals = errors.New("invalid activity log goals")

func activityGoalResponseFromSummaryRow(row db.ListGoalSummariesByCompanyAndIDsRow) ActivityGoalResponse {
	return ActivityGoalResponse{
		ID:     uuidToString(row.ID),
		Title:  row.Title,
		Status: row.Status,
	}
}

func activityGoalResponseFromLinkRow(row db.ListActivityLogGoalsByActivityLogIDsRow) ActivityGoalResponse {
	return ActivityGoalResponse{
		ID:                uuidToString(row.GoalID),
		Title:             row.GoalTitle,
		Status:            row.GoalStatus,
		CreatedByAgent:    textToPtr(row.LinkCreatedByAgent),
		LastEditedByAgent: textToPtr(row.LinkLastEditedByAgent),
	}
}

func toActivityLogResponse(row db.ListActivityLogsByCompanyRow) ActivityLogResponse {
	resp := ActivityLogResponse{
		ID:                uuidToString(row.ID),
		CompanyID:         uuidToString(row.CompanyID),
		CustomFieldValues: row.CustomFieldValues,
		Goals:             []ActivityGoalResponse{},
	}

	if row.ActivityTypeID.Valid {
		resp.ActivityTypeID = uuidToString(row.ActivityTypeID)
	}
	if row.ActivityTypeName.Valid {
		resp.ActivityTypeName = row.ActivityTypeName.String
	}
	if row.ActivityTypeIcon.Valid {
		resp.ActivityTypeIcon = row.ActivityTypeIcon.String
	}
	if row.ActivityTypeColor.Valid {
		resp.ActivityTypeColor = row.ActivityTypeColor.String
	}
	resp.SystemType = activityLogSystemType(row.ActivityTypeSystemType, row.CustomFieldValues)
	if row.Subject.Valid {
		resp.Subject = row.Subject.String
	}
	if row.Content.Valid {
		resp.Content = row.Content.String
	}
	if row.ActivityDate.Valid {
		resp.ActivityDate = row.ActivityDate.Time.Format(time.RFC3339)
	}
	if row.CreatedByUserID.Valid {
		resp.CreatedByUserID = uuidToString(row.CreatedByUserID)
	}
	if row.CreatedByName.Valid {
		resp.CreatedByName = row.CreatedByName.String
	}
	if row.CreatedByEmail.Valid {
		resp.CreatedByEmail = row.CreatedByEmail.String
	}
	if row.CreatedAt.Valid {
		resp.CreatedAt = row.CreatedAt.Time.Format(time.RFC3339)
	}
	if row.UpdatedAt.Valid {
		resp.UpdatedAt = row.UpdatedAt.Time.Format(time.RFC3339)
	}

	// Ensure customFieldValues is never null
	if resp.CustomFieldValues == nil {
		resp.CustomFieldValues = json.RawMessage("{}")
	}

	return resp
}

func toActivityLogResponseFromSearch(row db.SearchActivityLogsByCompanyRow) ActivityLogResponse {
	resp := ActivityLogResponse{
		ID:                uuidToString(row.ID),
		CompanyID:         uuidToString(row.CompanyID),
		CustomFieldValues: row.CustomFieldValues,
		Goals:             []ActivityGoalResponse{},
	}

	if row.ActivityTypeID.Valid {
		resp.ActivityTypeID = uuidToString(row.ActivityTypeID)
	}
	if row.ActivityTypeName.Valid {
		resp.ActivityTypeName = row.ActivityTypeName.String
	}
	if row.ActivityTypeIcon.Valid {
		resp.ActivityTypeIcon = row.ActivityTypeIcon.String
	}
	if row.ActivityTypeColor.Valid {
		resp.ActivityTypeColor = row.ActivityTypeColor.String
	}
	resp.SystemType = activityLogSystemType(row.ActivityTypeSystemType, row.CustomFieldValues)
	if row.Subject.Valid {
		resp.Subject = row.Subject.String
	}
	if row.Content.Valid {
		resp.Content = row.Content.String
	}
	if row.ActivityDate.Valid {
		resp.ActivityDate = row.ActivityDate.Time.Format(time.RFC3339)
	}
	if row.CreatedByUserID.Valid {
		resp.CreatedByUserID = uuidToString(row.CreatedByUserID)
	}
	if row.CreatedByName.Valid {
		resp.CreatedByName = row.CreatedByName.String
	}
	if row.CreatedByEmail.Valid {
		resp.CreatedByEmail = row.CreatedByEmail.String
	}
	if row.CreatedAt.Valid {
		resp.CreatedAt = row.CreatedAt.Time.Format(time.RFC3339)
	}
	if row.UpdatedAt.Valid {
		resp.UpdatedAt = row.UpdatedAt.Time.Format(time.RFC3339)
	}

	// Ensure customFieldValues is never null
	if resp.CustomFieldValues == nil {
		resp.CustomFieldValues = json.RawMessage("{}")
	}

	return resp
}

func toAttendeeUserResponse(u db.User) AttendeeUserResponse {
	resp := AttendeeUserResponse{
		ID:    uuidToString(u.ID),
		Email: u.Email,
	}
	if u.Name.Valid {
		resp.Name = u.Name.String
	}
	return resp
}

func toContactSimpleResponse(eu db.EndUser) ContactSimpleResponse {
	resp := ContactSimpleResponse{
		ID: uuidToString(eu.ID),
	}
	if eu.FirstName.Valid {
		resp.FirstName = eu.FirstName.String
	}
	if eu.LastName.Valid {
		resp.LastName = eu.LastName.String
	}
	if eu.Email.Valid {
		resp.Email = eu.Email.String
	}
	if eu.Title.Valid {
		resp.Title = eu.Title.String
	}
	return resp
}

// toActivityLogResponseFromGetByIDRow converts a db.GetActivityLogByIDRow to an ActivityLogResponse
func toActivityLogResponseFromGetByIDRow(log db.GetActivityLogByIDRow) ActivityLogResponse {
	resp := ActivityLogResponse{
		ID:                uuidToString(log.ID),
		CompanyID:         uuidToString(log.CompanyID),
		CustomFieldValues: log.CustomFieldValues,
		Goals:             []ActivityGoalResponse{},
	}
	if log.ActivityTypeID.Valid {
		resp.ActivityTypeID = uuidToString(log.ActivityTypeID)
	}
	if log.ActivityTypeName.Valid {
		resp.ActivityTypeName = log.ActivityTypeName.String
	}
	if log.ActivityTypeIcon.Valid {
		resp.ActivityTypeIcon = log.ActivityTypeIcon.String
	}
	if log.ActivityTypeColor.Valid {
		resp.ActivityTypeColor = log.ActivityTypeColor.String
	}
	resp.SystemType = activityLogSystemType(log.ActivityTypeSystemType, log.CustomFieldValues)
	if log.Subject.Valid {
		resp.Subject = log.Subject.String
	}
	if log.Content.Valid {
		resp.Content = log.Content.String
	}
	if log.ActivityDate.Valid {
		resp.ActivityDate = log.ActivityDate.Time.Format(time.RFC3339)
	}
	if log.CreatedByUserID.Valid {
		resp.CreatedByUserID = uuidToString(log.CreatedByUserID)
	}
	if log.CreatedByName.Valid {
		resp.CreatedByName = log.CreatedByName.String
	}
	if log.CreatedByEmail.Valid {
		resp.CreatedByEmail = log.CreatedByEmail.String
	}
	if log.CreatedAt.Valid {
		resp.CreatedAt = log.CreatedAt.Time.Format(time.RFC3339)
	}
	if log.UpdatedAt.Valid {
		resp.UpdatedAt = log.UpdatedAt.Time.Format(time.RFC3339)
	}
	if resp.CustomFieldValues == nil {
		resp.CustomFieldValues = json.RawMessage("{}")
	}
	return resp
}

func activityLogSystemType(systemType pgtype.Text, customFieldValues json.RawMessage) string {
	if systemType.Valid && systemType.String != "" {
		return systemType.String
	}
	if len(customFieldValues) == 0 {
		return ""
	}

	var fields map[string]any
	if err := json.Unmarshal(customFieldValues, &fields); err != nil {
		return ""
	}

	value, ok := fields["system_type"].(string)
	if !ok {
		return ""
	}
	return value
}

func toActivityLogTranscriptResponse(row db.ActivityLogTranscript) *ActivityLogTranscriptResponse {
	resp := &ActivityLogTranscriptResponse{
		ProcessingState:  row.ProcessingStatus,
		ActionItems:      []byte("[]"),
		CallOutline:      []byte("[]"),
		ParsedTranscript: []byte("[]"),
	}
	if row.ShortSummary.Valid {
		resp.ShortSummary = row.ShortSummary.String
	}
	if row.DetailedSummary.Valid {
		resp.DetailedSummary = row.DetailedSummary.String
	}
	if row.LastError.Valid {
		resp.LastError = row.LastError.String
	}
	if row.ProcessingStatus == "completed" && row.ProcessedAt.Valid {
		resp.LastProcessedAt = row.ProcessedAt.Time.Format(time.RFC3339)
	}
	if len(row.Highlights) > 0 {
		_ = json.Unmarshal(row.Highlights, &resp.Highlights)
	}
	if len(row.ActionItems) > 0 {
		resp.ActionItems = json.RawMessage(row.ActionItems)
	}
	if len(row.CallOutline) > 0 {
		resp.CallOutline = json.RawMessage(row.CallOutline)
	}
	if len(row.ParsedTranscript) > 0 {
		resp.ParsedTranscript = json.RawMessage(row.ParsedTranscript)
	}

	return resp
}

func (s *Server) populateTranscriptResponse(ctx context.Context, logID pgtype.UUID, resp *ActivityLogResponse) {
	if resp == nil || resp.SystemType != transcriptSystemType {
		return
	}

	transcript, err := s.queries.GetActivityLogTranscript(ctx, logID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			s.logger.Warn("failed to load activity log transcript", "activity_log_id", logID, "error", err)
		}
		return
	}

	resp.Transcript = toActivityLogTranscriptResponse(transcript)
}

// toActivityLogResponseFromCreateRow converts a db.CreateActivityLogRow to an ActivityLogResponse
func toActivityLogResponseFromCreateRow(log db.CreateActivityLogRow) ActivityLogResponse {
	resp := ActivityLogResponse{
		ID:                uuidToString(log.ID),
		CompanyID:         uuidToString(log.CompanyID),
		CustomFieldValues: log.CustomFieldValues,
		Goals:             []ActivityGoalResponse{},
	}
	if log.ActivityTypeID.Valid {
		resp.ActivityTypeID = uuidToString(log.ActivityTypeID)
	}
	if log.Subject.Valid {
		resp.Subject = log.Subject.String
	}
	if log.Content.Valid {
		resp.Content = log.Content.String
	}
	if log.ActivityDate.Valid {
		resp.ActivityDate = log.ActivityDate.Time.Format(time.RFC3339)
	}
	if log.CreatedByUserID.Valid {
		resp.CreatedByUserID = uuidToString(log.CreatedByUserID)
	}
	if log.CreatedAt.Valid {
		resp.CreatedAt = log.CreatedAt.Time.Format(time.RFC3339)
	}
	if log.UpdatedAt.Valid {
		resp.UpdatedAt = log.UpdatedAt.Time.Format(time.RFC3339)
	}
	if resp.CustomFieldValues == nil {
		resp.CustomFieldValues = json.RawMessage("{}")
	}
	return resp
}

// toActivityLogResponseFromUpdateRow converts a db.UpdateActivityLogRow to an ActivityLogResponse
func toActivityLogResponseFromUpdateRow(log db.UpdateActivityLogRow) ActivityLogResponse {
	resp := ActivityLogResponse{
		ID:                uuidToString(log.ID),
		CompanyID:         uuidToString(log.CompanyID),
		CustomFieldValues: log.CustomFieldValues,
		Goals:             []ActivityGoalResponse{},
	}
	if log.ActivityTypeID.Valid {
		resp.ActivityTypeID = uuidToString(log.ActivityTypeID)
	}
	if log.Subject.Valid {
		resp.Subject = log.Subject.String
	}
	if log.Content.Valid {
		resp.Content = log.Content.String
	}
	if log.ActivityDate.Valid {
		resp.ActivityDate = log.ActivityDate.Time.Format(time.RFC3339)
	}
	if log.CreatedByUserID.Valid {
		resp.CreatedByUserID = uuidToString(log.CreatedByUserID)
	}
	if log.CreatedAt.Valid {
		resp.CreatedAt = log.CreatedAt.Time.Format(time.RFC3339)
	}
	if log.UpdatedAt.Valid {
		resp.UpdatedAt = log.UpdatedAt.Time.Format(time.RFC3339)
	}
	if resp.CustomFieldValues == nil {
		resp.CustomFieldValues = json.RawMessage("{}")
	}
	return resp
}

// populateAttendees fetches and adds attendees to an ActivityLogResponse
func (s *Server) populateAttendees(ctx context.Context, logID pgtype.UUID, resp *ActivityLogResponse) {
	internalAttendees, err := s.queries.GetInternalAttendees(ctx, logID)
	if err == nil {
		resp.InternalAttendees = make([]AttendeeUserResponse, 0, len(internalAttendees))
		for _, u := range internalAttendees {
			resp.InternalAttendees = append(resp.InternalAttendees, toAttendeeUserResponse(u))
		}
	}

	externalAttendees, err := s.queries.GetExternalAttendees(ctx, logID)
	if err == nil {
		resp.ExternalAttendees = make([]ContactSimpleResponse, 0, len(externalAttendees))
		for _, eu := range externalAttendees {
			resp.ExternalAttendees = append(resp.ExternalAttendees, toContactSimpleResponse(eu))
		}
	}
}

// addAttendees adds internal and external attendees to an activity log
func (s *Server) addAttendees(ctx context.Context, queries db.Querier, logID pgtype.UUID, internalIDs, externalIDs []string) {
	for _, userID := range internalIDs {
		uuid, err := parseUUID(userID)
		if err != nil {
			continue
		}
		_ = queries.AddInternalAttendee(ctx, db.AddInternalAttendeeParams{
			ActivityLogID: logID,
			UserID:        uuid,
		})
	}

	for _, contactID := range externalIDs {
		uuid, err := parseUUID(contactID)
		if err != nil {
			continue
		}
		_ = queries.AddExternalAttendee(ctx, db.AddExternalAttendeeParams{
			ActivityLogID: logID,
			EndUserID:     uuid,
		})
	}
}

const transcriptSystemType = "transcript"

type transcriptWriteTx interface {
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

type noopTranscriptWriteTx struct{}

func (noopTranscriptWriteTx) Commit(context.Context) error   { return nil }
func (noopTranscriptWriteTx) Rollback(context.Context) error { return nil }

func hasSystemType(systemType pgtype.Text, want string) bool {
	return systemType.Valid && systemType.String == want
}

func stampSystemType(customFieldValues json.RawMessage, systemType string) json.RawMessage {
	fields := make(map[string]any)
	if len(customFieldValues) > 0 {
		_ = json.Unmarshal(customFieldValues, &fields)
	}
	fields["system_type"] = systemType

	stamped, err := json.Marshal(fields)
	if err != nil {
		return json.RawMessage(`{"system_type":"` + systemType + `"}`)
	}
	return stamped
}

func upsertPendingTranscriptArtifact(ctx context.Context, q db.Querier, activityLogID pgtype.UUID) error {
	_, err := q.UpsertActivityLogTranscript(ctx, db.UpsertActivityLogTranscriptParams{
		ActivityLogID:       activityLogID,
		ProcessingStatus:    "pending",
		ParsedTranscript:    []byte("[]"),
		ShortSummary:        pgtype.Text{},
		DetailedSummary:     pgtype.Text{},
		CallOutline:         []byte("[]"),
		Highlights:          []byte("[]"),
		ActionItems:         []byte("[]"),
		LastError:           pgtype.Text{},
		ProcessingStartedAt: pgtype.Timestamptz{},
		ProcessedAt:         pgtype.Timestamptz{},
	})
	if err != nil {
		return fmt.Errorf("upserting transcript artifacts: %w", err)
	}
	return nil
}

func clearAttendeesWithQuerier(ctx context.Context, q db.Querier, logID pgtype.UUID) {
	_ = q.ClearInternalAttendees(ctx, logID)
	_ = q.ClearExternalAttendees(ctx, logID)
}

func (s *Server) withWriteQuerier(ctx context.Context, fn func(db.Querier) error) error {
	if s.pool == nil {
		return fn(s.queries)
	}

	tx, err := s.txBeginner.Begin(ctx)
	if err != nil {
		return err
	}

	queries := s.queriesFor(tx)
	if err := fn(queries); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}

	return tx.Commit(ctx)
}

func (s *Server) resolveActivityLogGoals(ctx context.Context, queries db.Querier, companyID pgtype.UUID, goalIDs []string) ([]ActivityGoalResponse, []pgtype.UUID, error) {
	if len(goalIDs) == 0 {
		return []ActivityGoalResponse{}, nil, nil
	}

	parsedGoalIDs := make([]pgtype.UUID, 0, len(goalIDs))
	seen := make(map[string]struct{}, len(goalIDs))
	for _, goalID := range goalIDs {
		goalUUID, err := parseUUID(goalID)
		if err != nil {
			return nil, nil, errInvalidActivityLogGoals
		}

		key := uuidToString(goalUUID)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		parsedGoalIDs = append(parsedGoalIDs, goalUUID)
	}

	if len(parsedGoalIDs) == 0 {
		return []ActivityGoalResponse{}, nil, nil
	}

	rows, err := queries.ListGoalSummariesByCompanyAndIDs(ctx, db.ListGoalSummariesByCompanyAndIDsParams{
		CompanyID: companyID,
		Column2:   parsedGoalIDs,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("listing goal summaries: %w", err)
	}
	if len(rows) != len(parsedGoalIDs) {
		return nil, nil, errInvalidActivityLogGoals
	}

	rowsByID := make(map[string]db.ListGoalSummariesByCompanyAndIDsRow, len(rows))
	for _, row := range rows {
		rowsByID[uuidToString(row.ID)] = row
	}

	responses := make([]ActivityGoalResponse, 0, len(parsedGoalIDs))
	for _, goalID := range parsedGoalIDs {
		row, ok := rowsByID[uuidToString(goalID)]
		if !ok {
			return nil, nil, errInvalidActivityLogGoals
		}
		responses = append(responses, activityGoalResponseFromSummaryRow(row))
	}

	return responses, parsedGoalIDs, nil
}

func (s *Server) replaceActivityLogGoals(ctx context.Context, queries db.Querier, logID pgtype.UUID, goalIDs []pgtype.UUID, agentMarker string) error {
	if err := queries.ClearActivityLogGoals(ctx, logID); err != nil {
		return err
	}

	for _, goalID := range goalIDs {
		if err := queries.AddActivityLogGoal(ctx, db.AddActivityLogGoalParams{
			SourceRecordID: logID,
			GoalID:         goalID,
			CreatedByAgent: agentText(agentMarker),
		}); err != nil {
			return err
		}
	}

	return nil
}

func (s *Server) listActivityLogGoalsByIDs(ctx context.Context, logIDs []pgtype.UUID) (map[string][]ActivityGoalResponse, error) {
	grouped := make(map[string][]ActivityGoalResponse)
	if len(logIDs) == 0 {
		return grouped, nil
	}

	rows, err := s.queries.ListActivityLogGoalsByActivityLogIDs(ctx, logIDs)
	if err != nil {
		return nil, err
	}

	for _, row := range rows {
		logID := uuidToString(row.ActivityLogID)
		grouped[logID] = append(grouped[logID], activityGoalResponseFromLinkRow(row))
	}

	return grouped, nil
}

func attachActivityLogGoals(resp *ActivityLogResponse, goalsByLogID map[string][]ActivityGoalResponse) {
	goals := goalsByLogID[resp.ID]
	if goals == nil {
		goals = []ActivityGoalResponse{}
	}
	resp.Goals = goals
}

func (s *Server) createTranscriptActivityLog(
	ctx context.Context,
	q db.Querier,
	tx transcriptWriteTx,
	req CreateActivityLogRequest,
	companyUUID pgtype.UUID,
	activityTypeID pgtype.UUID,
	customFieldValues json.RawMessage,
	activityDate pgtype.Timestamptz,
	createdByUserID pgtype.UUID,
	goalIDStrings []string,
) (db.CreateActivityLogRow, []ActivityGoalResponse, error) {
	linkedGoals, goalIDs, err := s.resolveActivityLogGoals(ctx, q, companyUUID, goalIDStrings)
	if err != nil {
		_ = tx.Rollback(ctx)
		return db.CreateActivityLogRow{}, nil, err
	}

	log, err := q.CreateActivityLog(ctx, db.CreateActivityLogParams{
		CompanyID:         companyUUID,
		ActivityTypeID:    activityTypeID,
		Subject:           pgtype.Text{String: req.Subject, Valid: req.Subject != ""},
		Content:           pgtype.Text{String: req.Content, Valid: req.Content != ""},
		ActivityDate:      activityDate,
		CustomFieldValues: customFieldValues,
		CreatedByUserID:   createdByUserID,
	})
	if err != nil {
		_ = tx.Rollback(ctx)
		return db.CreateActivityLogRow{}, nil, err
	}

	s.addAttendees(ctx, q, log.ID, req.InternalAttendees, req.ExternalAttendees)

	if err := upsertPendingTranscriptArtifact(ctx, q, log.ID); err != nil {
		_ = tx.Rollback(ctx)
		return db.CreateActivityLogRow{}, nil, err
	}

	if len(goalIDs) > 0 {
		if err := s.replaceActivityLogGoals(ctx, q, log.ID, goalIDs, ""); err != nil {
			_ = tx.Rollback(ctx)
			return db.CreateActivityLogRow{}, nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return db.CreateActivityLogRow{}, nil, err
	}

	return log, linkedGoals, nil
}

func (s *Server) updateTranscriptActivityLog(
	ctx context.Context,
	q db.Querier,
	tx transcriptWriteTx,
	logUUID pgtype.UUID,
	companyUUID pgtype.UUID,
	req UpdateActivityLogRequest,
	activityDate pgtype.Timestamptz,
	customFieldValues json.RawMessage,
	goalIDStrings *[]string,
) (db.UpdateActivityLogRow, []ActivityGoalResponse, bool, error) {
	var (
		linkedGoals       []ActivityGoalResponse
		goalIDs           []pgtype.UUID
		shouldUpdateGoals bool
	)
	if goalIDStrings != nil {
		resolvedGoals, resolvedGoalIDs, err := s.resolveActivityLogGoals(ctx, q, companyUUID, *goalIDStrings)
		if err != nil {
			_ = tx.Rollback(ctx)
			return db.UpdateActivityLogRow{}, nil, false, err
		}
		linkedGoals = resolvedGoals
		goalIDs = resolvedGoalIDs
		shouldUpdateGoals = true
	}

	log, err := q.UpdateActivityLog(ctx, db.UpdateActivityLogParams{
		ID:                logUUID,
		Subject:           pgtype.Text{String: req.Subject, Valid: req.Subject != ""},
		Content:           pgtype.Text{String: req.Content, Valid: req.Content != ""},
		ActivityDate:      activityDate,
		CustomFieldValues: customFieldValues,
	})
	if err != nil {
		_ = tx.Rollback(ctx)
		return db.UpdateActivityLogRow{}, nil, false, err
	}

	clearAttendeesWithQuerier(ctx, q, logUUID)
	s.addAttendees(ctx, q, logUUID, req.InternalAttendees, req.ExternalAttendees)

	if err := upsertPendingTranscriptArtifact(ctx, q, logUUID); err != nil {
		_ = tx.Rollback(ctx)
		return db.UpdateActivityLogRow{}, nil, false, err
	}

	if shouldUpdateGoals {
		if err := s.replaceActivityLogGoals(ctx, q, logUUID, goalIDs, ""); err != nil {
			_ = tx.Rollback(ctx)
			return db.UpdateActivityLogRow{}, nil, false, err
		}
		if linkedGoals == nil {
			linkedGoals = []ActivityGoalResponse{}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return db.UpdateActivityLogRow{}, nil, false, err
	}

	return log, linkedGoals, shouldUpdateGoals, nil
}

// handleListActivityLogs lists activity logs for a company
// Supports full-text search via the "search" query parameter
//
//	@Summary		List activity logs
//	@Description	Returns paginated activity logs for a company. Supports full-text search via the search query parameter.
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id		path		string	true	"Company ID (UUID)"
//	@Param			limit	query		int		false	"Number of items to return (default 50, max 100)"
//	@Param			offset	query		int		false	"Number of items to skip (default 0)"
//	@Param			search	query		string	false	"Full-text search query"
//	@Success		200		{object}	object{logs=[]ActivityLogResponse,total=int64,limit=int,offset=int}
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/companies/{id}/activity-logs [get]
func (s *Server) handleListActivityLogs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyID := r.PathValue("id")

	companyUUID, err := parseUUID(companyID)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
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

	// Check for search query
	searchQuery := r.URL.Query().Get("search")
	systemType := r.URL.Query().Get("systemType")

	if systemType != "" && systemType != renewalUpdateSystemType && systemType != transcriptSystemType {
		s.errorResponse(w, http.StatusBadRequest, "Invalid systemType")
		return
	}

	var result []ActivityLogResponse
	var total int64

	if searchQuery != "" {
		// Validate search query length to prevent abuse
		if len(searchQuery) > 500 {
			s.errorResponse(w, http.StatusBadRequest, "Search query too long")
			return
		}

		// Use full-text search
		var err error
		var searchLogs []db.SearchActivityLogsByCompanyRow
		var searchRenewalLogs []db.SearchRenewalUpdatesByCompanyRow
		var searchTranscriptLogs []db.SearchTranscriptActivityLogsByCompanyRow

		if systemType == renewalUpdateSystemType {
			searchRenewalLogs, err = s.queries.SearchRenewalUpdatesByCompany(ctx, db.SearchRenewalUpdatesByCompanyParams{
				CompanyID:          companyUUID,
				WebsearchToTsquery: searchQuery,
				Limit:              int32(limit),
				Offset:             int32(offset),
			})
		} else if systemType == transcriptSystemType {
			searchTranscriptLogs, err = s.queries.SearchTranscriptActivityLogsByCompany(ctx, db.SearchTranscriptActivityLogsByCompanyParams{
				CompanyID:          companyUUID,
				WebsearchToTsquery: searchQuery,
				Limit:              int32(limit),
				Offset:             int32(offset),
			})
		} else {
			searchLogs, err = s.queries.SearchActivityLogsByCompany(ctx, db.SearchActivityLogsByCompanyParams{
				CompanyID:          companyUUID,
				WebsearchToTsquery: searchQuery,
				Limit:              int32(limit),
				Offset:             int32(offset),
			})
		}
		if err != nil {
			s.logger.Error("failed to search activity logs", "error", err, "query", searchQuery)
			// Check if this is a syntax error from the FTS parser
			s.errorResponse(w, http.StatusBadRequest, "Invalid search query")
			return
		}

		// Get attendees for each log
		logIDs := make([]pgtype.UUID, 0, len(searchLogs)+len(searchRenewalLogs)+len(searchTranscriptLogs))
		if systemType == renewalUpdateSystemType {
			for _, log := range searchRenewalLogs {
				logIDs = append(logIDs, log.ID)
			}
		} else if systemType == transcriptSystemType {
			for _, log := range searchTranscriptLogs {
				logIDs = append(logIDs, log.ID)
			}
		} else {
			for _, log := range searchLogs {
				logIDs = append(logIDs, log.ID)
			}
		}

		goalsByLogID, err := s.listActivityLogGoalsByIDs(ctx, logIDs)
		if err != nil {
			s.logger.Error("failed to list activity log goals", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to list activity logs")
			return
		}

		if systemType == renewalUpdateSystemType {
			result = make([]ActivityLogResponse, 0, len(searchRenewalLogs))
			for _, log := range searchRenewalLogs {
				resp := toActivityLogResponseFromSearch(db.SearchActivityLogsByCompanyRow(log))
				s.populateAttendees(ctx, log.ID, &resp)
				attachActivityLogGoals(&resp, goalsByLogID)
				result = append(result, resp)
			}
		} else if systemType == transcriptSystemType {
			result = make([]ActivityLogResponse, 0, len(searchTranscriptLogs))
			for _, log := range searchTranscriptLogs {
				resp := toActivityLogResponseFromSearch(db.SearchActivityLogsByCompanyRow(log))
				s.populateAttendees(ctx, log.ID, &resp)
				attachActivityLogGoals(&resp, goalsByLogID)
				result = append(result, resp)
			}
		} else {
			result = make([]ActivityLogResponse, 0, len(searchLogs))
			for _, log := range searchLogs {
				resp := toActivityLogResponseFromSearch(log)
				s.populateAttendees(ctx, log.ID, &resp)
				attachActivityLogGoals(&resp, goalsByLogID)
				result = append(result, resp)
			}
		}

		// Get total count for search results
		var countErr error
		if systemType == renewalUpdateSystemType {
			total, countErr = s.queries.CountSearchRenewalUpdatesByCompany(ctx, db.CountSearchRenewalUpdatesByCompanyParams{
				CompanyID:          companyUUID,
				WebsearchToTsquery: searchQuery,
			})
		} else if systemType == transcriptSystemType {
			total, countErr = s.queries.CountSearchTranscriptActivityLogsByCompany(ctx, db.CountSearchTranscriptActivityLogsByCompanyParams{
				CompanyID:          companyUUID,
				WebsearchToTsquery: searchQuery,
			})
		} else {
			total, countErr = s.queries.CountSearchActivityLogsByCompany(ctx, db.CountSearchActivityLogsByCompanyParams{
				CompanyID:          companyUUID,
				WebsearchToTsquery: searchQuery,
			})
		}
		if countErr != nil {
			s.logger.Warn("failed to count search results", "error", countErr)
			// Use length of current results as fallback
			total = int64(len(result))
		}
	} else {
		// Standard listing without search
		var err error
		var logs []db.ListActivityLogsByCompanyRow
		var renewalLogs []db.ListRenewalUpdatesByCompanyRow
		var transcriptLogs []db.ListTranscriptActivityLogsByCompanyRow

		if systemType == renewalUpdateSystemType {
			renewalLogs, err = s.queries.ListRenewalUpdatesByCompany(ctx, db.ListRenewalUpdatesByCompanyParams{
				CompanyID: companyUUID,
				Limit:     int32(limit),
				Offset:    int32(offset),
			})
		} else if systemType == transcriptSystemType {
			transcriptLogs, err = s.queries.ListTranscriptActivityLogsByCompany(ctx, db.ListTranscriptActivityLogsByCompanyParams{
				CompanyID: companyUUID,
				Limit:     int32(limit),
				Offset:    int32(offset),
			})
		} else {
			logs, err = s.queries.ListActivityLogsByCompany(ctx, db.ListActivityLogsByCompanyParams{
				CompanyID: companyUUID,
				Limit:     int32(limit),
				Offset:    int32(offset),
			})
		}
		if err != nil {
			s.logger.Error("failed to list activity logs", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to list activity logs")
			return
		}

		// Get attendees for each log
		logIDs := make([]pgtype.UUID, 0, len(logs)+len(renewalLogs)+len(transcriptLogs))
		if systemType == renewalUpdateSystemType {
			for _, log := range renewalLogs {
				logIDs = append(logIDs, log.ID)
			}
		} else if systemType == transcriptSystemType {
			for _, log := range transcriptLogs {
				logIDs = append(logIDs, log.ID)
			}
		} else {
			for _, log := range logs {
				logIDs = append(logIDs, log.ID)
			}
		}

		goalsByLogID, err := s.listActivityLogGoalsByIDs(ctx, logIDs)
		if err != nil {
			s.logger.Error("failed to list activity log goals", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to list activity logs")
			return
		}

		if systemType == renewalUpdateSystemType {
			result = make([]ActivityLogResponse, 0, len(renewalLogs))
			for _, log := range renewalLogs {
				resp := toActivityLogResponse(db.ListActivityLogsByCompanyRow(log))
				s.populateAttendees(ctx, log.ID, &resp)
				attachActivityLogGoals(&resp, goalsByLogID)
				result = append(result, resp)
			}
		} else if systemType == transcriptSystemType {
			result = make([]ActivityLogResponse, 0, len(transcriptLogs))
			for _, log := range transcriptLogs {
				resp := toActivityLogResponse(db.ListActivityLogsByCompanyRow(log))
				s.populateAttendees(ctx, log.ID, &resp)
				attachActivityLogGoals(&resp, goalsByLogID)
				result = append(result, resp)
			}
		} else {
			result = make([]ActivityLogResponse, 0, len(logs))
			for _, log := range logs {
				resp := toActivityLogResponse(log)
				s.populateAttendees(ctx, log.ID, &resp)
				attachActivityLogGoals(&resp, goalsByLogID)
				result = append(result, resp)
			}
		}

		// Get total count
		if systemType == renewalUpdateSystemType {
			total, _ = s.queries.CountRenewalUpdatesByCompany(ctx, companyUUID)
		} else if systemType == transcriptSystemType {
			total, _ = s.queries.CountTranscriptActivityLogsByCompany(ctx, companyUUID)
		} else {
			total, _ = s.queries.CountActivityLogsByCompany(ctx, companyUUID)
		}
	}

	s.jsonResponse(w, http.StatusOK, map[string]interface{}{
		"logs":   result,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// handleCreateActivityLog creates a new activity log for a company
//
//	@Summary		Create activity log
//	@Description	Creates a new activity log entry for a company with optional activity type, attendees, and custom fields
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Company ID (UUID)"
//	@Param			request	body		CreateActivityLogRequest	true	"Activity log details"
//	@Success		201		{object}	ActivityLogResponse
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/companies/{id}/activity-logs [post]
func (s *Server) handleCreateActivityLog(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyID := r.PathValue("id")

	companyUUID, err := parseUUID(companyID)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
		return
	}

	var req CreateActivityLogRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Parse activity type ID
	var activityTypeID pgtype.UUID
	if req.ActivityTypeID != "" {
		var err error
		activityTypeID, err = parseUUID(req.ActivityTypeID)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "Invalid activity type ID")
			return
		}
	}

	// Parse activity date (default to now)
	activityDate := pgtype.Timestamptz{Time: time.Now(), Valid: true}
	if req.ActivityDate != "" {
		if t, err := time.Parse(time.RFC3339, req.ActivityDate); err == nil {
			activityDate = pgtype.Timestamptz{Time: t, Valid: true}
		}
	}

	// Get current user
	var createdByUserID pgtype.UUID
	user := getUserFromContext(ctx)
	if user != nil {
		// Look up user by email
		dbUser, err := s.queries.GetUserByEmail(ctx, user.Email)
		if err == nil {
			createdByUserID = dbUser.ID
		}
	}

	// Default custom field values to empty object if not provided
	customFieldValues := req.CustomFieldValues
	if customFieldValues == nil {
		customFieldValues = json.RawMessage("{}")
	}

	isTranscript := false
	if req.ActivityTypeID != "" {
		if activityType, err := s.queries.GetActivityType(ctx, activityTypeID); err == nil {
			if hasSystemType(activityType.SystemType, transcriptSystemType) {
				isTranscript = true
				customFieldValues = stampSystemType(customFieldValues, transcriptSystemType)
			}
		}
	}

	var (
		log         db.CreateActivityLogRow
		linkedGoals []ActivityGoalResponse
	)

	if isTranscript {
		txWriter := transcriptWriteTx(noopTranscriptWriteTx{})
		q := s.queries
		if s.pool != nil {
			tx, beginErr := s.txBeginner.Begin(ctx)
			if beginErr != nil {
				s.logger.Error("failed to begin transcript transaction", "error", beginErr)
				s.errorResponse(w, http.StatusInternalServerError, "Failed to create transcript activity log")
				return
			}
			defer tx.Rollback(ctx)
			txWriter = tx
			q = s.queriesFor(tx)
		}

		log, linkedGoals, err = s.createTranscriptActivityLog(
			ctx,
			q,
			txWriter,
			req,
			companyUUID,
			activityTypeID,
			customFieldValues,
			activityDate,
			createdByUserID,
			req.GoalIDs,
		)
		if err != nil {
			if errors.Is(err, errInvalidActivityLogGoals) {
				s.errorResponse(w, http.StatusBadRequest, "Invalid goalIds")
				return
			}
			s.logger.Error("failed to persist transcript activity log", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to create transcript activity log")
			return
		}

		// Build response
		resp := toActivityLogResponseFromCreateRow(log)
		resp.Goals = linkedGoals

		// Audit log for activity log creation
		if user != nil {
			resourceName := req.Subject
			if resourceName == "" {
				resourceName = "Activity Log"
			}
			s.auditLogger.LogAsync(ctx, audit.Entry{
				UserEmail:    user.Email,
				UserName:     user.Name,
				Action:       audit.ActionCreate,
				ResourceType: audit.ResourceActivityLog,
				ResourceID:   uuidToString(log.ID),
				ResourceName: resourceName,
				Details:      map[string]interface{}{"companyId": companyID, "activityTypeId": req.ActivityTypeID, "subject": req.Subject},
				Request:      r,
			})
		}

		s.jsonResponse(w, http.StatusCreated, resp)
		return
	}

	err = s.withWriteQuerier(ctx, func(queries db.Querier) error {
		resolvedGoals, goalIDs, err := s.resolveActivityLogGoals(ctx, queries, companyUUID, req.GoalIDs)
		if err != nil {
			return err
		}

		log, err = queries.CreateActivityLog(ctx, db.CreateActivityLogParams{
			CompanyID:         companyUUID,
			ActivityTypeID:    activityTypeID,
			Subject:           pgtype.Text{String: req.Subject, Valid: req.Subject != ""},
			Content:           pgtype.Text{String: req.Content, Valid: req.Content != ""},
			ActivityDate:      activityDate,
			CustomFieldValues: customFieldValues,
			CreatedByUserID:   createdByUserID,
		})
		if err != nil {
			return err
		}

		s.addAttendees(ctx, queries, log.ID, req.InternalAttendees, req.ExternalAttendees)
		if err := s.replaceActivityLogGoals(ctx, queries, log.ID, goalIDs, ""); err != nil {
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
		s.logger.Error("failed to create activity log", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to create activity log")
		return
	}

	// Create interaction job first (ensures we can retry if inline creation fails)
	_, jobErr := s.queries.CreateInteractionJob(ctx, db.CreateInteractionJobParams{
		SourceType:     "activity_log",
		SourceRecordID: log.ID,
		CompanyID:      log.CompanyID,
	})
	if jobErr != nil {
		s.logger.Warn("failed to create interaction job",
			"activity_log_id", log.ID,
			"error", jobErr)
	}

	// Try inline creation
	if err := s.activityLogInteractionCreator.CreateFromActivityLog(ctx, s.queries, log); err != nil {
		s.logger.Warn("failed to create interaction for activity log",
			"activity_log_id", log.ID,
			"error", err)
		// Mark job as failed for retry
		_ = s.queries.FailInteractionJob(ctx, db.FailInteractionJobParams{
			SourceType:     "activity_log",
			SourceRecordID: log.ID,
			LastError:      pgtype.Text{String: err.Error(), Valid: true},
		})
	} else {
		// Mark job as completed
		_ = s.queries.CompleteInteractionJob(ctx, db.CompleteInteractionJobParams{
			SourceType:     "activity_log",
			SourceRecordID: log.ID,
		})
	}

	// If this is a renewal update, maintain the derived cache on the company.
	if isRenewalUpdateCustomFieldValues(customFieldValues) {
		if err := s.recomputeCompanyCSMRenewalNotesCache(ctx, companyUUID); err != nil {
			s.logger.Error("failed to recompute company renewal notes cache after create", "company_id", companyID, "error", err)
		}
	}

	// Build response
	resp := toActivityLogResponseFromCreateRow(log)
	resp.Goals = linkedGoals

	// Audit log for activity log creation
	if user != nil {
		resourceName := req.Subject
		if resourceName == "" {
			resourceName = "Activity Log"
		}
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionCreate,
			ResourceType: audit.ResourceActivityLog,
			ResourceID:   uuidToString(log.ID),
			ResourceName: resourceName,
			Details:      map[string]interface{}{"companyId": companyID, "activityTypeId": req.ActivityTypeID, "subject": req.Subject},
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusCreated, resp)
}

// handleGetActivityLog gets a single activity log by ID
//
//	@Summary		Get activity log
//	@Description	Returns a single activity log by its ID, including attendee information
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id		path		string	true	"Company ID (UUID)"
//	@Param			logId	path		string	true	"Activity Log ID (UUID)"
//	@Success		200		{object}	ActivityLogResponse
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		404		{object}	docs.ErrorResponse
//	@Router			/companies/{id}/activity-logs/{logId} [get]
func (s *Server) handleGetActivityLog(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyID := r.PathValue("id")
	logID := r.PathValue("logId")

	_, err := parseUUID(companyID)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
		return
	}

	logUUID, err := parseUUID(logID)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid activity log ID")
		return
	}

	// Get the activity log with joined data
	log, err := s.queries.GetActivityLogByID(ctx, logUUID)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Activity log not found")
		return
	}

	// Verify the log belongs to the specified company
	if uuidToString(log.CompanyID) != companyID {
		s.errorResponse(w, http.StatusNotFound, "Activity log not found")
		return
	}

	// Build response
	resp := toActivityLogResponseFromGetByIDRow(log)
	s.populateAttendees(ctx, logUUID, &resp)
	s.populateTranscriptResponse(ctx, logUUID, &resp)
	goalsByLogID, err := s.listActivityLogGoalsByIDs(ctx, []pgtype.UUID{logUUID})
	if err != nil {
		s.logger.Error("failed to fetch activity log goals", "error", err, "activity_log_id", logID)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to fetch activity log")
		return
	}
	attachActivityLogGoals(&resp, goalsByLogID)

	s.jsonResponse(w, http.StatusOK, resp)
}

// handleDeleteActivityLog deletes an activity log
//
//	@Summary		Delete activity log
//	@Description	Permanently deletes an activity log and its associated attendees
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id		path		string	true	"Company ID (UUID)"
//	@Param			logId	path		string	true	"Activity Log ID (UUID)"
//	@Success		200		{object}	docs.MessageResponse
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		404		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/companies/{id}/activity-logs/{logId} [delete]
func (s *Server) handleDeleteActivityLog(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("logId")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid activity log ID")
		return
	}

	// Get the activity log first for audit logging
	log, err := s.queries.GetActivityLog(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Activity log not found")
		return
	}

	// Delete the activity log (cascades to attendees via FK)
	if err := s.queries.DeleteActivityLog(ctx, uuid); err != nil {
		s.logger.Error("failed to delete activity log", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to delete activity log")
		return
	}

	// Maintain derived cache for renewal updates after delete.
	if isRenewalUpdateCustomFieldValues(log.CustomFieldValues) {
		if err := s.recomputeCompanyCSMRenewalNotesCache(ctx, log.CompanyID); err != nil {
			s.logger.Error("failed to recompute company renewal notes cache after delete", "company_id", uuidToString(log.CompanyID), "error", err)
		}
	}

	// Audit log for activity log deletion
	user := getUserFromContext(ctx)
	if user != nil {
		resourceName := "Activity Log"
		if log.Subject.Valid && log.Subject.String != "" {
			resourceName = log.Subject.String
		}
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionDelete,
			ResourceType: audit.ResourceActivityLog,
			ResourceID:   id,
			ResourceName: resourceName,
			Details:      map[string]interface{}{"companyId": uuidToString(log.CompanyID)},
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusOK, map[string]string{"message": "Activity log deleted"})
}

// handleUpdateActivityLog updates an existing activity log
//
//	@Summary		Update activity log
//	@Description	Updates an existing activity log's subject, content, date, custom fields, and attendees
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Company ID (UUID)"
//	@Param			logId	path		string						true	"Activity Log ID (UUID)"
//	@Param			request	body		UpdateActivityLogRequest	true	"Updated activity log details"
//	@Success		200		{object}	ActivityLogResponse
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		404		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/companies/{id}/activity-logs/{logId} [put]
func (s *Server) handleUpdateActivityLog(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyID := r.PathValue("id")
	logID := r.PathValue("logId")

	_, err := parseUUID(companyID)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
		return
	}

	logUUID, err := parseUUID(logID)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid activity log ID")
		return
	}

	// Get existing log to verify it belongs to this company
	existingLog, err := s.queries.GetActivityLog(ctx, logUUID)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "Activity log not found")
		return
	}

	if uuidToString(existingLog.CompanyID) != companyID {
		s.errorResponse(w, http.StatusNotFound, "Activity log not found")
		return
	}

	var req UpdateActivityLogRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Parse activity date
	isRenewalUpdate := isRenewalUpdateCustomFieldValues(existingLog.CustomFieldValues)
	isTranscript := hasSystemType(existingLog.ActivityTypeSystemType, transcriptSystemType)

	activityDate := existingLog.ActivityDate
	if !isRenewalUpdate && req.ActivityDate != "" {
		if t, err := time.Parse(time.RFC3339, req.ActivityDate); err == nil {
			activityDate = pgtype.Timestamptz{Time: t, Valid: true}
		}
	}

	// Default custom field values to existing if not provided
	customFieldValues := req.CustomFieldValues
	if customFieldValues == nil {
		customFieldValues = existingLog.CustomFieldValues
	}
	// Renewal updates use customFieldValues for system identification; don't allow changing it via update.
	if isRenewalUpdate {
		customFieldValues = existingLog.CustomFieldValues
	}
	if isTranscript {
		customFieldValues = stampSystemType(customFieldValues, transcriptSystemType)
	}

	var (
		log               db.UpdateActivityLogRow
		linkedGoals       []ActivityGoalResponse
		shouldUpdateGoals bool
	)

	if isTranscript {
		txWriter := transcriptWriteTx(noopTranscriptWriteTx{})
		q := s.queries
		if s.pool != nil {
			tx, beginErr := s.txBeginner.Begin(ctx)
			if beginErr != nil {
				s.logger.Error("failed to begin transcript transaction", "error", beginErr)
				s.errorResponse(w, http.StatusInternalServerError, "Failed to update transcript activity log")
				return
			}
			defer tx.Rollback(ctx)
			txWriter = tx
			q = s.queriesFor(tx)
		}

		log, linkedGoals, shouldUpdateGoals, err = s.updateTranscriptActivityLog(ctx, q, txWriter, logUUID, existingLog.CompanyID, req, activityDate, customFieldValues, req.GoalIDs)
		if err != nil {
			if errors.Is(err, errInvalidActivityLogGoals) {
				s.errorResponse(w, http.StatusBadRequest, "Invalid goalIds")
				return
			}
			s.logger.Error("failed to persist transcript activity log", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to update transcript activity log")
			return
		}

		// Build response
		resp := toActivityLogResponseFromUpdateRow(log)
		s.populateAttendees(ctx, logUUID, &resp)
		if shouldUpdateGoals {
			resp.Goals = linkedGoals
		} else {
			goalsByLogID, err := s.listActivityLogGoalsByIDs(ctx, []pgtype.UUID{logUUID})
			if err != nil {
				s.logger.Error("failed to fetch activity log goals", "error", err, "activity_log_id", logID)
				s.errorResponse(w, http.StatusInternalServerError, "Failed to update transcript activity log")
				return
			}
			attachActivityLogGoals(&resp, goalsByLogID)
		}

		// Audit log for activity log update
		user := getUserFromContext(ctx)
		if user != nil {
			resourceName := req.Subject
			if resourceName == "" {
				resourceName = "Activity Log"
			}
			details := map[string]interface{}{"companyId": companyID}

			if isRenewalUpdate {
				beforeSubject := ""
				if existingLog.Subject.Valid {
					beforeSubject = existingLog.Subject.String
				}
				beforeContent := ""
				if existingLog.Content.Valid {
					beforeContent = existingLog.Content.String
				}

				afterSubject := beforeSubject
				if req.Subject != "" {
					afterSubject = req.Subject
				}
				afterContent := beforeContent
				if req.Content != "" {
					afterContent = req.Content
				}

				changedFields := make([]string, 0, 2)
				if afterSubject != beforeSubject {
					changedFields = append(changedFields, "subject")
				}
				if afterContent != beforeContent {
					changedFields = append(changedFields, "content")
				}

				details["systemType"] = renewalUpdateSystemType
				details["activityLogId"] = logID
				details["changedFields"] = changedFields
				details["before"] = map[string]interface{}{"subject": beforeSubject, "content": beforeContent}
				details["after"] = map[string]interface{}{"subject": afterSubject, "content": afterContent}

				beforeHash := sha256.Sum256([]byte(beforeContent))
				afterHash := sha256.Sum256([]byte(afterContent))
				details["beforeHash"] = fmt.Sprintf("%x", beforeHash[:])
				details["afterHash"] = fmt.Sprintf("%x", afterHash[:])

				if resourceName == "Activity Log" {
					resourceName = "Renewal Update"
				}
			}

			s.auditLogger.LogAsync(ctx, audit.Entry{
				UserEmail:    user.Email,
				UserName:     user.Name,
				Action:       audit.ActionUpdate,
				ResourceType: audit.ResourceActivityLog,
				ResourceID:   logID,
				ResourceName: resourceName,
				Details:      details,
				Request:      r,
			})
		}

		s.jsonResponse(w, http.StatusOK, resp)
		return
	}

	err = s.withWriteQuerier(ctx, func(queries db.Querier) error {
		var goalIDs []pgtype.UUID
		if req.GoalIDs != nil {
			resolvedGoals, resolvedGoalIDs, err := s.resolveActivityLogGoals(ctx, queries, existingLog.CompanyID, *req.GoalIDs)
			if err != nil {
				return err
			}
			linkedGoals = resolvedGoals
			goalIDs = resolvedGoalIDs
			shouldUpdateGoals = true
		}

		log, err = queries.UpdateActivityLog(ctx, db.UpdateActivityLogParams{
			ID:                logUUID,
			Subject:           pgtype.Text{String: req.Subject, Valid: req.Subject != ""},
			Content:           pgtype.Text{String: req.Content, Valid: req.Content != ""},
			ActivityDate:      activityDate,
			CustomFieldValues: customFieldValues,
		})
		if err != nil {
			return err
		}

		if err := queries.ClearInternalAttendees(ctx, logUUID); err != nil {
			s.logger.Error("failed to clear internal attendees", "error", err)
		}
		if err := queries.ClearExternalAttendees(ctx, logUUID); err != nil {
			s.logger.Error("failed to clear external attendees", "error", err)
		}
		s.addAttendees(ctx, queries, logUUID, req.InternalAttendees, req.ExternalAttendees)
		if shouldUpdateGoals {
			if err := s.replaceActivityLogGoals(ctx, queries, logUUID, goalIDs, ""); err != nil {
				return err
			}
		}

		if !shouldUpdateGoals {
			return nil
		}

		if linkedGoals == nil {
			linkedGoals = []ActivityGoalResponse{}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errInvalidActivityLogGoals) {
			s.errorResponse(w, http.StatusBadRequest, "Invalid goalIds")
			return
		}
		s.logger.Error("failed to update activity log", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update activity log")
		return
	}

	// Build response
	resp := toActivityLogResponseFromUpdateRow(log)
	s.populateAttendees(ctx, logUUID, &resp)
	if shouldUpdateGoals {
		resp.Goals = linkedGoals
	} else {
		goalsByLogID, err := s.listActivityLogGoalsByIDs(ctx, []pgtype.UUID{logUUID})
		if err != nil {
			s.logger.Error("failed to fetch activity log goals", "error", err, "activity_log_id", logID)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to update activity log")
			return
		}
		attachActivityLogGoals(&resp, goalsByLogID)
	}

	// Audit log for activity log update
	user := getUserFromContext(ctx)
	if user != nil {
		resourceName := req.Subject
		if resourceName == "" {
			resourceName = "Activity Log"
		}
		details := map[string]interface{}{"companyId": companyID}

		if isRenewalUpdate {
			beforeSubject := ""
			if existingLog.Subject.Valid {
				beforeSubject = existingLog.Subject.String
			}
			beforeContent := ""
			if existingLog.Content.Valid {
				beforeContent = existingLog.Content.String
			}

			afterSubject := beforeSubject
			if req.Subject != "" {
				afterSubject = req.Subject
			}
			afterContent := beforeContent
			if req.Content != "" {
				afterContent = req.Content
			}

			changedFields := make([]string, 0, 2)
			if afterSubject != beforeSubject {
				changedFields = append(changedFields, "subject")
			}
			if afterContent != beforeContent {
				changedFields = append(changedFields, "content")
			}

			details["systemType"] = renewalUpdateSystemType
			details["activityLogId"] = logID
			details["changedFields"] = changedFields
			details["before"] = map[string]interface{}{"subject": beforeSubject, "content": beforeContent}
			details["after"] = map[string]interface{}{"subject": afterSubject, "content": afterContent}

			beforeHash := sha256.Sum256([]byte(beforeContent))
			afterHash := sha256.Sum256([]byte(afterContent))
			details["beforeHash"] = fmt.Sprintf("%x", beforeHash[:])
			details["afterHash"] = fmt.Sprintf("%x", afterHash[:])

			if resourceName == "Activity Log" {
				resourceName = "Renewal Update"
			}
		}

		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionUpdate,
			ResourceType: audit.ResourceActivityLog,
			ResourceID:   logID,
			ResourceName: resourceName,
			Details:      details,
			Request:      r,
		})
	}

	// Maintain derived cache for renewal updates after update.
	if isRenewalUpdate {
		if err := s.recomputeCompanyCSMRenewalNotesCache(ctx, existingLog.CompanyID); err != nil {
			s.logger.Error("failed to recompute company renewal notes cache after update", "company_id", companyID, "error", err)
		}
	}

	s.jsonResponse(w, http.StatusOK, resp)
}

// handleListUsers lists all active users for attendee selection
//
//	@Summary		List users
//	@Description	Returns a paginated list of active users for attendee selection in activity logs
//	@Tags			users
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			limit	query		int						false	"Maximum number of users to return (default 100, max 500)"
//	@Param			offset	query		int						false	"Number of users to skip for pagination"
//	@Success		200		{array}		AttendeeUserResponse	"List of users"
//	@Failure		401		{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		500		{object}	docs.ErrorResponse		"Failed to list users"
//	@Router			/users [get]
func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse pagination
	limit := 100
	offset := 0
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 500 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	users, err := s.queries.ListUsers(ctx, db.ListUsersParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		s.logger.Error("failed to list users", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list users")
		return
	}

	result := make([]AttendeeUserResponse, 0, len(users))
	for _, u := range users {
		result = append(result, toAttendeeUserResponse(u))
	}

	s.jsonResponse(w, http.StatusOK, result)
}
