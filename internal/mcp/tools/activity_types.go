package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/solo-io/customer360/internal/db"
)

const (
	defaultActivityTypeIcon  = "message-square"
	defaultActivityTypeColor = "blue"
)

type ActivityTypesQuerier interface {
	ListActivityTypes(ctx context.Context) ([]db.ActivityType, error)
}

type ActivityTypesInput struct{}

type ActivityTypeInfo struct {
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	Description    string           `json:"description,omitempty"`
	DefaultContent string           `json:"defaultContent,omitempty"`
	CustomFields   []map[string]any `json:"customFields"`
	Icon           string           `json:"icon"`
	Color          string           `json:"color"`
}

type ActivityTypesOutput struct {
	ActivityTypes []ActivityTypeInfo `json:"activityTypes"`
	TotalCount    int                `json:"totalCount"`
}

type ActivityTypesHandler struct {
	queries ActivityTypesQuerier
	logger  *slog.Logger
}

func NewActivityTypesHandler(queries ActivityTypesQuerier, logger *slog.Logger) *ActivityTypesHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &ActivityTypesHandler{
		queries: queries,
		logger:  logger,
	}
}

func (h *ActivityTypesHandler) Execute(ctx context.Context, input *ActivityTypesInput) (*ToolResult, error) {
	start := time.Now()
	types, err := h.queries.ListActivityTypes(ctx)
	if err != nil {
		h.logger.Error("failed to list activity types", "error", err, "duration", time.Since(start))
		return NewToolError("Failed to list activity types"), nil
	}

	items := make([]ActivityTypeInfo, 0, len(types))
	for _, activityType := range types {
		item := ActivityTypeInfo{
			ID:           uuidToString(activityType.ID),
			Name:         activityType.Name,
			CustomFields: []map[string]any{},
			Icon:         defaultActivityTypeIcon,
			Color:        defaultActivityTypeColor,
		}
		if activityType.Description.Valid {
			item.Description = activityType.Description.String
		}
		if activityType.DefaultContent.Valid {
			item.DefaultContent = activityType.DefaultContent.String
		}
		if activityType.Icon.Valid && activityType.Icon.String != "" {
			item.Icon = activityType.Icon.String
		}
		if activityType.Color.Valid && activityType.Color.String != "" {
			item.Color = activityType.Color.String
		}
		if len(activityType.CustomFields) > 0 {
			customFields, err := decodeActivityTypeCustomFields(activityType.CustomFields)
			if err != nil {
				h.logger.Warn("failed to decode activity type custom fields", "activity_type_id", item.ID, "error", err)
			} else {
				item.CustomFields = customFields
			}
		}
		items = append(items, item)
	}

	h.logger.Info("list_activity_types completed", "count", len(items), "duration", time.Since(start))

	return NewToolResult(&ActivityTypesOutput{
		ActivityTypes: items,
		TotalCount:    len(items),
	}), nil
}

func decodeActivityTypeCustomFields(raw []byte) ([]map[string]any, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return []map[string]any{}, nil
	}

	var fields []map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("unmarshal custom fields: %w", err)
	}
	if fields == nil {
		return []map[string]any{}, nil
	}
	return fields, nil
}
