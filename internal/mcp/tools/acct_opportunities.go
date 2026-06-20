package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// AcctOpportunitiesQuerier defines the database interface for opportunities
type AcctOpportunitiesQuerier interface {
	GetOpportunitiesWithLineItemsByCompany(ctx context.Context, arg db.GetOpportunitiesWithLineItemsByCompanyParams) ([]db.GetOpportunitiesWithLineItemsByCompanyRow, error)
}

// AcctOpportunitiesInput is the input for get_opportunities
type AcctOpportunitiesInput struct {
	CompanyID     string `json:"company_id"`
	IncludeClosed bool   `json:"include_closed,omitempty"`
	Limit         int    `json:"limit,omitempty"`
}

// AcctOpportunitiesOutput is the output for get_opportunities
type AcctOpportunitiesOutput struct {
	Opportunities []map[string]interface{} `json:"opportunities"`
	TotalCount    int                      `json:"totalCount"`
}

// AcctOpportunitiesHandler handles the get_opportunities MCP tool
type AcctOpportunitiesHandler struct {
	queries AcctOpportunitiesQuerier
	logger  *slog.Logger
}

// NewAcctOpportunitiesHandler creates a new handler for opportunities
func NewAcctOpportunitiesHandler(queries AcctOpportunitiesQuerier, logger *slog.Logger) *AcctOpportunitiesHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AcctOpportunitiesHandler{
		queries: queries,
		logger:  logger,
	}
}

// Execute runs the get_opportunities tool
func (h *AcctOpportunitiesHandler) Execute(ctx context.Context, input *AcctOpportunitiesInput) (*ToolResult, error) {
	start := time.Now()

	if input == nil || input.CompanyID == "" {
		return NewToolError("company_id is required"), nil
	}

	h.logger.Info("executing get_opportunities", "company_id", input.CompanyID)

	var companyUUID pgtype.UUID
	if err := companyUUID.Scan(input.CompanyID); err != nil {
		return NewToolError(fmt.Sprintf("Invalid company_id format: %v", err)), nil
	}

	limit := input.Limit
	if limit <= 0 {
		limit = 10
	}

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	opps, err := h.queries.GetOpportunitiesWithLineItemsByCompany(queryCtx, db.GetOpportunitiesWithLineItemsByCompanyParams{
		CompanyID: companyUUID,
		Column2:   input.IncludeClosed,
		Limit:     int32(limit),
	})
	if err != nil {
		h.logger.Error("failed to get opportunities", "error", err, "duration", time.Since(start))
		return NewToolError(fmt.Sprintf("Failed to retrieve opportunities: %v", err)), nil
	}

	if len(opps) == 0 {
		output := &AcctOpportunitiesOutput{
			Opportunities: []map[string]interface{}{},
			TotalCount:    0,
		}
		return NewToolResult(output), nil
	}

	var opportunities []map[string]interface{}
	for _, opp := range opps {
		item := map[string]interface{}{
			"id":    uuidToString(opp.ID),
			"name":  pgTextToString(opp.Name),
			"stage": pgTextToString(opp.StageName),
		}
		if opp.Arr.Valid {
			item["arr"] = numericToFloat64(opp.Arr)
		}
		if opp.CloseDate.Valid {
			item["closeDate"] = opp.CloseDate.Time.Format("2006-01-02")
		}
		if opp.TermStartDate.Valid {
			item["termStartDate"] = opp.TermStartDate.Time.Format("2006-01-02")
		}
		if opp.TermEndDate.Valid {
			item["termEndDate"] = opp.TermEndDate.Time.Format("2006-01-02")
		}
		if len(opp.LineItems) > 0 {
			var lineItems []interface{}
			if err := json.Unmarshal(opp.LineItems, &lineItems); err == nil {
				item["lineItems"] = lineItems
			}
		}
		opportunities = append(opportunities, item)
	}

	output := &AcctOpportunitiesOutput{
		Opportunities: opportunities,
		TotalCount:    len(opportunities),
	}

	h.logger.Info("get_opportunities completed",
		"count", output.TotalCount,
		"duration", time.Since(start))

	return NewToolResult(output), nil
}
