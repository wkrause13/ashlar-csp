package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// AcctContactsQuerier defines the database interface for get_contacts
type AcctContactsQuerier interface {
	ListEndUsersByCompanyWithActivityCounts(ctx context.Context, arg db.ListEndUsersByCompanyWithActivityCountsParams) ([]db.ListEndUsersByCompanyWithActivityCountsRow, error)
}

// AcctContactsInput is the input for the get_contacts tool
type AcctContactsInput struct {
	CompanyID string `json:"company_id"`
	Limit     int    `json:"limit,omitempty"`
}

// AcctContactItem represents a single contact in the output
type AcctContactItem struct {
	ID                 string  `json:"id"`
	Email              *string `json:"email,omitempty"`
	FirstName          *string `json:"firstName,omitempty"`
	LastName           *string `json:"lastName,omitempty"`
	Title              *string `json:"title,omitempty"`
	GongCallCount      int64   `json:"gongCallCount"`
	EmailCount         int64   `json:"emailCount"`
	CalendarEventCount int64   `json:"calendarEventCount"`
	TotalActivityCount int64   `json:"totalActivityCount"`
}

// AcctContactsOutput is the output for the get_contacts tool
type AcctContactsOutput struct {
	Contacts   []AcctContactItem `json:"contacts"`
	TotalCount int               `json:"totalCount"`
}

// AcctContactsHandler handles the get_contacts MCP tool
type AcctContactsHandler struct {
	queries AcctContactsQuerier
	logger  *slog.Logger
}

// NewAcctContactsHandler creates a new handler for get_contacts
func NewAcctContactsHandler(queries AcctContactsQuerier, logger *slog.Logger) *AcctContactsHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AcctContactsHandler{queries: queries, logger: logger}
}

// Execute runs the get_contacts tool
func (h *AcctContactsHandler) Execute(ctx context.Context, input *AcctContactsInput) (*ToolResult, error) {
	if input == nil || input.CompanyID == "" {
		return NewToolError("company_id is required"), nil
	}

	var companyID pgtype.UUID
	if err := companyID.Scan(input.CompanyID); err != nil {
		return NewToolError(fmt.Sprintf("invalid company_id: %v", err)), nil
	}

	// Apply defaults
	limit := input.Limit
	if limit <= 0 {
		limit = 20
	}

	start := time.Now()
	h.logger.Info("executing get_contacts", "company_id", input.CompanyID, "limit", limit)

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	contacts, err := h.queries.ListEndUsersByCompanyWithActivityCounts(queryCtx, db.ListEndUsersByCompanyWithActivityCountsParams{
		CompanyID: companyID,
		Limit:     int32(limit),
	})
	if err != nil {
		h.logger.Error("failed to get contacts", "error", err, "duration", time.Since(start))
		return NewToolError(fmt.Sprintf("Failed to retrieve contacts: %v", err)), nil
	}

	if len(contacts) == 0 {
		return NewToolResult(&AcctContactsOutput{
			Contacts:   []AcctContactItem{},
			TotalCount: 0,
		}), nil
	}

	items := make([]AcctContactItem, 0, len(contacts))
	for _, c := range contacts {
		contact := AcctContactItem{
			ID:                 formatUUID(c.ID),
			Email:              pgTextToPtr(c.Email),
			FirstName:          pgTextToPtr(c.FirstName),
			LastName:           pgTextToPtr(c.LastName),
			Title:              pgTextToPtr(c.Title),
			GongCallCount:      c.GongCallCount,
			EmailCount:         c.EmailCount,
			CalendarEventCount: c.CalendarEventCount,
			TotalActivityCount: c.TotalActivityCount,
		}
		items = append(items, contact)
	}

	output := &AcctContactsOutput{
		Contacts:   items,
		TotalCount: len(items),
	}

	h.logger.Info("get_contacts completed",
		"company_id", input.CompanyID,
		"count", output.TotalCount,
		"duration", time.Since(start))

	return NewToolResult(output), nil
}
