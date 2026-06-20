package tools

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// AcctSentimentQuerier defines the database interface for sentiment trends
type AcctSentimentQuerier interface {
	GetSentimentTimeSeries(ctx context.Context, arg db.GetSentimentTimeSeriesParams) ([]db.GetSentimentTimeSeriesRow, error)
	GetTopNegativeInteractions(ctx context.Context, arg db.GetTopNegativeInteractionsParams) ([]db.GetTopNegativeInteractionsRow, error)
	GetSentimentCoverageStats(ctx context.Context, arg db.GetSentimentCoverageStatsParams) (db.GetSentimentCoverageStatsRow, error)
}

// AcctSentimentInput is the input for get_sentiment_trends
type AcctSentimentInput struct {
	CompanyID      string `json:"company_id"`
	WindowDays     int    `json:"window_days,omitempty"`
	Granularity    string `json:"granularity,omitempty"`
	IncludeDrivers *bool  `json:"include_drivers,omitempty"`
	DriversLimit   int    `json:"drivers_limit,omitempty"`
}

// AcctSentimentHandler handles the get_sentiment_trends MCP tool
type AcctSentimentHandler struct {
	queries AcctSentimentQuerier
	logger  *slog.Logger
}

// NewAcctSentimentHandler creates a new handler for sentiment trends
func NewAcctSentimentHandler(queries AcctSentimentQuerier, logger *slog.Logger) *AcctSentimentHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AcctSentimentHandler{
		queries: queries,
		logger:  logger,
	}
}

// Execute runs the get_sentiment_trends tool
func (h *AcctSentimentHandler) Execute(ctx context.Context, input *AcctSentimentInput) (*ToolResult, error) {
	start := time.Now()

	if input == nil || input.CompanyID == "" {
		return NewToolError("company_id is required"), nil
	}

	h.logger.Info("executing get_sentiment_trends", "company_id", input.CompanyID)

	var companyUUID pgtype.UUID
	if err := companyUUID.Scan(input.CompanyID); err != nil {
		return NewToolError(fmt.Sprintf("Invalid company_id format: %v", err)), nil
	}

	// Apply defaults and limits
	windowDays := input.WindowDays
	if windowDays <= 0 {
		windowDays = 90
	}
	if windowDays > 365 {
		windowDays = 365
	}

	granularity := input.Granularity
	if granularity == "" {
		granularity = "week"
	}
	switch granularity {
	case "day", "daily":
		granularity = "day"
	case "month", "monthly":
		granularity = "month"
	default:
		granularity = "week"
	}

	includeDrivers := true
	if input.IncludeDrivers != nil {
		includeDrivers = *input.IncludeDrivers
	}

	driversLimit := input.DriversLimit
	if driversLimit <= 0 {
		driversLimit = 5
	}
	if driversLimit > 10 {
		driversLimit = 10
	}

	queryCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	// Get time series data
	timeseries, err := h.queries.GetSentimentTimeSeries(queryCtx, db.GetSentimentTimeSeriesParams{
		CompanyID: companyUUID,
		Column2:   pgtype.Text{String: strconv.Itoa(windowDays), Valid: true},
		Column3:   nil, // All source types
		DateTrunc: granularity,
	})
	if err != nil {
		h.logger.Error("failed to get sentiment time series", "error", err, "duration", time.Since(start))
		return NewToolError(fmt.Sprintf("Failed to retrieve sentiment data: %v", err)), nil
	}

	// Build response
	response := map[string]interface{}{}

	// Format timeseries
	if len(timeseries) == 0 {
		response["message"] = "No sentiment data available for this account in the specified time window."
		response["timeseries"] = []interface{}{}
	} else {
		buckets := make([]map[string]interface{}, len(timeseries))
		for i, ts := range timeseries {
			totalInteractions := ts.AccountInteractionCount + ts.SupportInteractionCount
			confidence := "high"
			if totalInteractions < 3 {
				confidence = "low"
			} else if totalInteractions < 10 {
				confidence = "medium"
			}

			buckets[i] = map[string]interface{}{
				"period":                  ts.Bucket.Time.Format("2006-01-02"),
				"avgAccountSentiment":     ts.AvgAccountSentiment,
				"avgSupportSentiment":     ts.AvgSupportSentiment,
				"negativeRate":            ts.NegRate,
				"positiveRate":            ts.PosRate,
				"neutralRate":             ts.NeuRate,
				"accountInteractionCount": ts.AccountInteractionCount,
				"supportInteractionCount": ts.SupportInteractionCount,
				"confidence":              confidence,
			}
		}
		response["timeseries"] = buckets

		// Calculate overall stats using Account Sentiment
		var totalAccountInteractions int32
		var weightedSum float32
		for _, ts := range timeseries {
			totalAccountInteractions += ts.AccountInteractionCount
			weightedSum += ts.AvgAccountSentiment * float32(ts.AccountInteractionCount)
		}
		if totalAccountInteractions > 0 {
			response["overallAvgAccountSentiment"] = weightedSum / float32(totalAccountInteractions)
			response["totalAccountInteractions"] = totalAccountInteractions
		}
	}

	// Get drivers if requested
	if includeDrivers {
		topNeg, err := h.queries.GetTopNegativeInteractions(queryCtx, db.GetTopNegativeInteractionsParams{
			CompanyID: companyUUID,
			Column2:   pgtype.Text{String: strconv.Itoa(windowDays), Valid: true},
			Column3:   nil, // All source types
			Limit:     int32(driversLimit),
			Column5:   "",  // no contact email filter
			Column6:   nil, // no severity filter
			Column7:   nil, // no affect filter
		})
		if err != nil {
			// Log but don't fail
			h.logger.Warn("failed to get sentiment drivers", "error", err)
		} else if len(topNeg) > 0 {
			drivers := make([]map[string]interface{}, len(topNeg))
			for i, neg := range topNeg {
				driver := map[string]interface{}{
					"date":       neg.OccurredAt.Time.Format("2006-01-02"),
					"sourceType": neg.SourceType,
					"score":      neg.InteractionScore,
				}
				if neg.Quote.Valid && neg.Quote.String != "" {
					driver["quote"] = neg.Quote.String
				}
				drivers[i] = driver
			}
			response["negativeDrivers"] = drivers
		}
	}

	// Get coverage stats
	coverageStats, err := h.queries.GetSentimentCoverageStats(queryCtx, db.GetSentimentCoverageStatsParams{
		CompanyID: companyUUID,
		Column2:   pgtype.Text{String: strconv.Itoa(windowDays), Valid: true},
		Column3:   nil,
	})
	if err == nil {
		response["coverage"] = map[string]interface{}{
			"totalInteractions": coverageStats.TotalInteractions,
			"withSentiment":     coverageStats.WithSentiment,
			"missingSentiment":  coverageStats.MissingSentiment,
			"coveragePercent":   float64(coverageStats.WithSentiment) / float64(max(coverageStats.TotalInteractions, 1)) * 100,
		}
	}

	h.logger.Info("get_sentiment_trends completed",
		"company_id", input.CompanyID,
		"window_days", windowDays,
		"granularity", granularity,
		"duration", time.Since(start))

	return NewToolResult(response), nil
}
