package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// AcctRecentActivityQuerier defines the database interface for get_recent_activity
type AcctRecentActivityQuerier interface {
	GetRecentActivityByCompany(ctx context.Context, arg db.GetRecentActivityByCompanyParams) ([]db.GetRecentActivityByCompanyRow, error)
}

// AcctRecentActivityInput is the input for the get_recent_activity tool
type AcctRecentActivityInput struct {
	CompanyID            string   `json:"company_id"`
	SourceTypes          []string `json:"source_types,omitempty"`
	Limit                int      `json:"limit,omitempty"`
	ExcludeCalendarNoise *bool    `json:"exclude_calendar_noise,omitempty"`
}

// AcctRecentActivityItem represents a single activity entry in the output.
// SourceRecordID and ConversationKey are the fields to pass through to
// attribute_goal_activity — NOT ID, which is the interaction-wrapper id and is
// not a valid attribution target.
type AcctRecentActivityItem struct {
	ID              string `json:"id"`
	SourceType      string `json:"sourceType"`
	SourceRecordID  string `json:"sourceRecordId,omitempty"`
	ConversationKey string `json:"conversationKey,omitempty"`
	Date            string `json:"date,omitempty"`
	Title           string `json:"title,omitempty"`
	Preview         string `json:"preview,omitempty"`
}

// AcctRecentActivityOutput is the output for the get_recent_activity tool
type AcctRecentActivityOutput struct {
	Activities []AcctRecentActivityItem `json:"activities"`
	TotalCount int                      `json:"totalCount"`
}

// AcctRecentActivityHandler handles the get_recent_activity MCP tool
type AcctRecentActivityHandler struct {
	queries AcctRecentActivityQuerier
	logger  *slog.Logger
}

// NewAcctRecentActivityHandler creates a new handler for get_recent_activity
func NewAcctRecentActivityHandler(queries AcctRecentActivityQuerier, logger *slog.Logger) *AcctRecentActivityHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AcctRecentActivityHandler{queries: queries, logger: logger}
}

// Execute runs the get_recent_activity tool
func (h *AcctRecentActivityHandler) Execute(ctx context.Context, input *AcctRecentActivityInput) (*ToolResult, error) {
	if input == nil || input.CompanyID == "" {
		return NewToolError("company_id is required"), nil
	}

	var companyID pgtype.UUID
	if err := companyID.Scan(input.CompanyID); err != nil {
		return NewToolError(fmt.Sprintf("invalid company_id: %v", err)), nil
	}

	// Apply defaults and limits
	limit := input.Limit
	if limit <= 0 {
		limit = 15
	}
	if limit > 100 {
		limit = 100
	}

	// Default exclude_calendar_noise=true so reconnaissance gets substantive
	// content. Pass false explicitly to see calendar accept/decline notifications.
	excludeCalendarNoise := true
	if input.ExcludeCalendarNoise != nil {
		excludeCalendarNoise = *input.ExcludeCalendarNoise
	}

	start := time.Now()
	h.logger.Info("executing get_recent_activity",
		"company_id", input.CompanyID,
		"limit", limit,
		"exclude_calendar_noise", excludeCalendarNoise)

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	activities, err := h.queries.GetRecentActivityByCompany(queryCtx, db.GetRecentActivityByCompanyParams{
		CompanyID: companyID,
		Column2:   input.SourceTypes,
		Limit:     int32(limit),
		Column4:   excludeCalendarNoise,
	})
	if err != nil {
		h.logger.Error("failed to get recent activity", "error", err, "duration", time.Since(start))
		return NewToolError(fmt.Sprintf("Failed to retrieve recent activity: %v", err)), nil
	}

	if len(activities) == 0 {
		return NewToolResult(&AcctRecentActivityOutput{
			Activities: []AcctRecentActivityItem{},
			TotalCount: 0,
		}), nil
	}

	items := make([]AcctRecentActivityItem, 0, len(activities))
	for _, a := range activities {
		item := AcctRecentActivityItem{
			ID:         formatUUID(a.ID),
			SourceType: a.SourceType,
		}
		if a.SourceRecordID.Valid {
			item.SourceRecordID = formatUUID(a.SourceRecordID)
		}
		if a.ConversationKey.Valid {
			item.ConversationKey = a.ConversationKey.String
		}
		if a.OccurredAt.Valid {
			item.Date = a.OccurredAt.Time.Format("2006-01-02 15:04")
		}
		if a.Title.Valid {
			item.Title = a.Title.String
		}
		if a.Preview.Valid {
			item.Preview = truncateStr(a.Preview.String, 150)
		}
		items = append(items, item)
	}

	output := &AcctRecentActivityOutput{
		Activities: items,
		TotalCount: len(items),
	}

	h.logger.Info("get_recent_activity completed",
		"company_id", input.CompanyID,
		"count", output.TotalCount,
		"duration", time.Since(start))

	return NewToolResult(output), nil
}
