package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
)

type CreateActivityLogQuerier interface {
	CreateActivityLog(ctx context.Context, arg db.CreateActivityLogParams) (db.CreateActivityLogRow, error)
	AddInternalAttendee(ctx context.Context, arg db.AddInternalAttendeeParams) error
	AddExternalAttendee(ctx context.Context, arg db.AddExternalAttendeeParams) error
	CreateInteractionJob(ctx context.Context, arg db.CreateInteractionJobParams) (db.InteractionJob, error)
	CompleteInteractionJob(ctx context.Context, arg db.CompleteInteractionJobParams) error
	FailInteractionJob(ctx context.Context, arg db.FailInteractionJobParams) error
	UpsertInteraction(ctx context.Context, arg db.UpsertInteractionParams) (db.Interaction, error)
	UpsertInteractionChunk(ctx context.Context, arg db.UpsertInteractionChunkParams) (db.UpsertInteractionChunkRow, error)
	CreateChunkJob(ctx context.Context, arg db.CreateChunkJobParams) (db.InteractionChunkJob, error)
}

type ActivityLogAuthor struct {
	UserID            pgtype.UUID
	Email             string
	Name              string
	AttributionSource string
}

type CreateActivityLogInput struct {
	CompanyID         string         `json:"company_id"`
	ActivityTypeID    string         `json:"activity_type_id"`
	Subject           string         `json:"subject,omitempty"`
	Content           string         `json:"content,omitempty"`
	ActivityDate      string         `json:"activity_date,omitempty"`
	CustomFieldValues map[string]any `json:"custom_field_values,omitempty"`
	InternalAttendees []string       `json:"internal_attendees,omitempty"`
	ExternalAttendees []string       `json:"external_attendees,omitempty"`
}

type CreateActivityLogOutput struct {
	ID                string         `json:"id"`
	CompanyID         string         `json:"companyId"`
	ActivityTypeID    string         `json:"activityTypeId"`
	Subject           string         `json:"subject,omitempty"`
	Content           string         `json:"content,omitempty"`
	ActivityDate      string         `json:"activityDate"`
	CustomFieldValues map[string]any `json:"customFieldValues"`
	InternalAttendees []string       `json:"internalAttendees,omitempty"`
	ExternalAttendees []string       `json:"externalAttendees,omitempty"`
	CreatedByUserID   string         `json:"createdByUserId,omitempty"`
	CreatedByEmail    string         `json:"createdByEmail,omitempty"`
	CreatedByName     string         `json:"createdByName,omitempty"`
	AttributionSource string         `json:"attributionSource,omitempty"`
	CreatedAt         string         `json:"createdAt,omitempty"`
	UpdatedAt         string         `json:"updatedAt,omitempty"`
}

type CreateActivityLogHandler struct {
	queries CreateActivityLogQuerier
	logger  *slog.Logger
	author  *ActivityLogAuthor
	now     func() time.Time
}

func NewCreateActivityLogHandler(queries CreateActivityLogQuerier, logger *slog.Logger) *CreateActivityLogHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &CreateActivityLogHandler{
		queries: queries,
		logger:  logger,
		now:     time.Now,
	}
}

func (h *CreateActivityLogHandler) SetAuthor(author *ActivityLogAuthor) {
	h.author = author
}

func (h *CreateActivityLogHandler) Execute(ctx context.Context, input *CreateActivityLogInput) (*ToolResult, error) {
	if input == nil {
		return NewToolError("input is required"), nil
	}
	if strings.TrimSpace(input.CompanyID) == "" {
		return NewToolError("company_id is required"), nil
	}
	if strings.TrimSpace(input.ActivityTypeID) == "" {
		return NewToolError("activity_type_id is required"), nil
	}

	companyID, err := scanUUID(input.CompanyID)
	if err != nil {
		return NewToolError("invalid company_id"), nil
	}
	activityTypeID, err := scanUUID(input.ActivityTypeID)
	if err != nil {
		return NewToolError("invalid activity_type_id"), nil
	}
	internalAttendees, err := scanUUIDs(input.InternalAttendees)
	if err != nil {
		return NewToolError("invalid internal_attendees"), nil
	}
	externalAttendees, err := scanUUIDs(input.ExternalAttendees)
	if err != nil {
		return NewToolError("invalid external_attendees"), nil
	}

	activityDate := pgtype.Timestamptz{Time: h.now(), Valid: true}
	if strings.TrimSpace(input.ActivityDate) != "" {
		parsed, err := time.Parse(time.RFC3339, input.ActivityDate)
		if err != nil {
			return NewToolError("invalid activity_date"), nil
		}
		activityDate = pgtype.Timestamptz{Time: parsed, Valid: true}
	}

	customFieldValues := input.CustomFieldValues
	if customFieldValues == nil {
		customFieldValues = map[string]any{}
	}
	customFieldValuesJSON, err := json.Marshal(customFieldValues)
	if err != nil {
		return NewToolError("invalid custom_field_values"), nil
	}

	createParams := db.CreateActivityLogParams{
		CompanyID:         companyID,
		ActivityTypeID:    activityTypeID,
		Subject:           pgtype.Text{String: strings.TrimSpace(input.Subject), Valid: strings.TrimSpace(input.Subject) != ""},
		Content:           pgtype.Text{String: strings.TrimSpace(input.Content), Valid: strings.TrimSpace(input.Content) != ""},
		ActivityDate:      activityDate,
		CustomFieldValues: customFieldValuesJSON,
		CreatedByAgent:    pgtype.Text{String: "mcp", Valid: true},
	}
	if h.author != nil && h.author.UserID.Valid {
		createParams.CreatedByUserID = h.author.UserID
	}

	logRow, err := h.queries.CreateActivityLog(ctx, createParams)
	if err != nil {
		h.logger.Error("failed to create activity log", "error", err)
		return NewToolError("Failed to create activity log"), nil
	}

	for _, attendeeID := range internalAttendees {
		if err := h.queries.AddInternalAttendee(ctx, db.AddInternalAttendeeParams{
			ActivityLogID: logRow.ID,
			UserID:        attendeeID,
		}); err != nil {
			return NewToolError("Failed to add internal attendees"), nil
		}
	}
	for _, attendeeID := range externalAttendees {
		if err := h.queries.AddExternalAttendee(ctx, db.AddExternalAttendeeParams{
			ActivityLogID: logRow.ID,
			EndUserID:     attendeeID,
		}); err != nil {
			return NewToolError("Failed to add external attendees"), nil
		}
	}

	if _, jobErr := h.queries.CreateInteractionJob(ctx, db.CreateInteractionJobParams{
		SourceType:     "activity_log",
		SourceRecordID: logRow.ID,
		CompanyID:      logRow.CompanyID,
	}); jobErr != nil {
		h.logger.Warn("failed to create interaction job for MCP activity log", "activity_log_id", uuidToString(logRow.ID), "error", jobErr)
	}

	if err := h.createInteractionArtifacts(ctx, logRow); err != nil {
		h.logger.Warn("failed to create interaction artifacts for MCP activity log", "activity_log_id", uuidToString(logRow.ID), "error", err)
		_ = h.queries.FailInteractionJob(ctx, db.FailInteractionJobParams{
			SourceType:     "activity_log",
			SourceRecordID: logRow.ID,
			LastError:      pgtype.Text{String: err.Error(), Valid: true},
		})
	} else {
		_ = h.queries.CompleteInteractionJob(ctx, db.CompleteInteractionJobParams{
			SourceType:     "activity_log",
			SourceRecordID: logRow.ID,
		})
	}

	output := &CreateActivityLogOutput{
		ID:                uuidToString(logRow.ID),
		CompanyID:         uuidToString(logRow.CompanyID),
		ActivityTypeID:    uuidToString(logRow.ActivityTypeID),
		Subject:           pgTextToString(logRow.Subject),
		Content:           pgTextToString(logRow.Content),
		CustomFieldValues: map[string]any{},
		InternalAttendees: input.InternalAttendees,
		ExternalAttendees: input.ExternalAttendees,
	}
	if len(logRow.CustomFieldValues) > 0 {
		decodedCustomFieldValues, err := decodeActivityLogCustomFieldValues(logRow.CustomFieldValues)
		if err != nil {
			h.logger.Warn("failed to decode activity log custom field values", "activity_log_id", output.ID, "error", err)
		} else {
			output.CustomFieldValues = decodedCustomFieldValues
		}
	}
	if logRow.ActivityDate.Valid {
		output.ActivityDate = logRow.ActivityDate.Time.Format(time.RFC3339)
	}
	if logRow.CreatedAt.Valid {
		output.CreatedAt = logRow.CreatedAt.Time.Format(time.RFC3339)
	}
	if logRow.UpdatedAt.Valid {
		output.UpdatedAt = logRow.UpdatedAt.Time.Format(time.RFC3339)
	}
	if h.author != nil {
		if h.author.UserID.Valid {
			output.CreatedByUserID = uuidToString(h.author.UserID)
		}
		output.CreatedByEmail = strings.TrimSpace(h.author.Email)
		output.CreatedByName = strings.TrimSpace(h.author.Name)
		output.AttributionSource = strings.TrimSpace(h.author.AttributionSource)
	}

	return NewToolResult(output), nil
}

func (h *CreateActivityLogHandler) createInteractionArtifacts(ctx context.Context, logRow db.CreateActivityLogRow) error {
	contentParts := make([]string, 0, 2)
	if logRow.Subject.Valid && logRow.Subject.String != "" {
		contentParts = append(contentParts, logRow.Subject.String)
	}
	if logRow.Content.Valid && logRow.Content.String != "" {
		contentParts = append(contentParts, logRow.Content.String)
	}

	content := strings.Join(contentParts, "\n\n")
	normalized := interactions.NormalizeContent(content)
	if len(normalized) < interactions.MinChunkLength {
		return nil
	}

	metadataJSON, err := json.Marshal(map[string]any{
		"activity_type_id":    uuidToString(logRow.ActivityTypeID),
		"created_by_user_id":  uuidToString(logRow.CreatedByUserID),
		"custom_field_values": string(logRow.CustomFieldValues),
	})
	if err != nil {
		metadataJSON = []byte("{}")
	}

	safeTitle := strings.ToValidUTF8(logRow.Subject.String, "")
	safePreview := interactions.ExtractPreview(normalized)
	interactionRow, err := h.queries.UpsertInteraction(ctx, db.UpsertInteractionParams{
		CompanyID:       logRow.CompanyID,
		SourceType:      string(interactions.SourceTypeActivityLog),
		SourceRecordID:  logRow.ID,
		ConversationKey: pgtype.Text{},
		OccurredAt:      logRow.ActivityDate,
		Title:           pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Preview:         pgtype.Text{String: safePreview, Valid: safePreview != ""},
		Metadata:        metadataJSON,
	})
	if err != nil {
		return fmt.Errorf("upsert interaction: %w", err)
	}

	chunkRow, err := h.queries.UpsertInteractionChunk(ctx, db.UpsertInteractionChunkParams{
		InteractionID: interactionRow.ID,
		CompanyID:     logRow.CompanyID,
		SourceType:    string(interactions.SourceTypeActivityLog),
		OccurredAt:    logRow.ActivityDate,
		ChunkIndex:    0,
		ChunkKind:     string(interactions.ChunkKindFull),
		StartMs:       pgtype.Int8{},
		EndMs:         pgtype.Int8{},
		Speaker:       pgtype.Text{},
		Title:         pgtype.Text{String: safeTitle, Valid: safeTitle != ""},
		Content:       strings.ToValidUTF8(normalized, ""),
		ContentHash:   interactions.HashContent(normalized),
		Metadata:      []byte("{}"),
	})
	if err != nil {
		return fmt.Errorf("upsert interaction chunk: %w", err)
	}

	if _, err := h.queries.CreateChunkJob(ctx, db.CreateChunkJobParams{
		ChunkID: chunkRow.ID,
		JobType: "embed",
	}); err != nil {
		return fmt.Errorf("create chunk job: %w", err)
	}

	return nil
}

func scanUUID(value string) (pgtype.UUID, error) {
	var id pgtype.UUID
	if err := id.Scan(value); err != nil {
		return pgtype.UUID{}, err
	}
	return id, nil
}

func scanUUIDs(values []string) ([]pgtype.UUID, error) {
	ids := make([]pgtype.UUID, 0, len(values))
	for _, value := range values {
		id, err := scanUUID(value)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func decodeActivityLogCustomFieldValues(raw []byte) (map[string]any, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return map[string]any{}, nil
	}

	values := make(map[string]any)
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, fmt.Errorf("unmarshal custom field values: %w", err)
	}
	if values == nil {
		return map[string]any{}, nil
	}
	return values, nil
}
