package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// SentimentTrendResponse represents the response from the sentiment trends endpoint
type SentimentTrendResponse struct {
	Timeseries     []SentimentBucket `json:"timeseries"`
	Drivers        []SentimentDriver `json:"drivers,omitempty"`
	Coverage       SentimentCoverage `json:"coverage"`
	SlopePerWeek   float64           `json:"slope_per_week"`
	ContactsAtRisk []ContactAtRisk   `json:"contacts_at_risk,omitempty"`
	Summary        *SentimentSummary `json:"summary,omitempty"`
}

// SentimentSummary represents account-level aggregated sentiment metrics
type SentimentSummary struct {
	MaxSeverityScore         float32        `json:"max_severity_score"`
	MaxSeverityLabel         string         `json:"max_severity_label"`
	MaxAffectStrength        float32        `json:"max_affect_strength"`
	MaxAffectLabel           string         `json:"max_affect_label"`
	SentimentMin             float32        `json:"sentiment_min"`
	SentimentP10             float32        `json:"sentiment_p10"`
	NegativeInteractionCount int            `json:"negative_interaction_count"`
	TotalInteractionCount    int            `json:"total_interaction_count"`
	IsHighImpact             bool           `json:"is_high_impact"`
	SeverityDistribution     SeverityCounts `json:"severity_distribution"`
	AffectDistribution       AffectCounts   `json:"affect_distribution"`
}

// SeverityCounts represents the count of interactions by severity level
type SeverityCounts struct {
	Critical int `json:"critical"`
	High     int `json:"high"`
	Moderate int `json:"moderate"`
	Low      int `json:"low"`
}

// AffectCounts represents the count of interactions by affect level
type AffectCounts struct {
	Intense  int `json:"intense"`
	Moderate int `json:"moderate"`
	Calm     int `json:"calm"`
}

// SentimentBucket represents a time bucket with aggregated sentiment metrics
type SentimentBucket struct {
	Bucket                  string  `json:"bucket"`
	AvgAccountSentiment     float32 `json:"avg_account_sentiment"`
	AvgSupportSentiment     float32 `json:"avg_support_sentiment"`
	NegRate                 float32 `json:"neg_rate"`
	PosRate                 float32 `json:"pos_rate"`
	NeuRate                 float32 `json:"neu_rate"`
	Volatility              float32 `json:"volatility"`
	MinSentiment            float32 `json:"min_sentiment"`
	AccountInteractionCount int     `json:"account_interaction_count"`
	SupportInteractionCount int     `json:"support_interaction_count"`
	Confidence              string  `json:"confidence"`
}

// SentimentDriver represents a top negative interaction driver
type SentimentDriver struct {
	InteractionID    string                 `json:"interaction_id"`
	SourceRecordID   *string                `json:"source_record_id,omitempty"`
	OccurredAt       string                 `json:"occurred_at"`
	SourceType       string                 `json:"source_type"`
	InteractionScore float32                `json:"interaction_score"`
	Quote            string                 `json:"quote,omitempty"`
	QuoteStart       *int                   `json:"quote_start,omitempty"`
	QuoteEnd         *int                   `json:"quote_end,omitempty"`
	ChunkID          int64                  `json:"chunk_id"`
	StartMs          *int                   `json:"start_ms,omitempty"`
	EndMs            *int                   `json:"end_ms,omitempty"`
	Metadata         map[string]interface{} `json:"metadata,omitempty"`
	// V4 sentiment fields
	SeverityScore  *float32 `json:"severity_score,omitempty"`
	SeverityLabel  *string  `json:"severity_label,omitempty"`
	AffectStrength *float32 `json:"affect_strength,omitempty"`
	AffectLabel    *string  `json:"affect_label,omitempty"`
	// Zendesk-specific context
	TicketSubject   *string `json:"ticket_subject,omitempty"`
	CommentSnippet  *string `json:"comment_snippet,omitempty"`
	ZendeskTicketID *string `json:"zendesk_ticket_id,omitempty"`
}

// SentimentCoverage represents sentiment analysis coverage statistics
type SentimentCoverage struct {
	TotalInteractions int      `json:"total_interactions"`
	WithSentiment     int      `json:"with_sentiment"`
	MissingSentiment  int      `json:"missing_sentiment"`
	SourcesPresent    []string `json:"sources_present"`
}

// ContactAtRisk represents a contact with negative interactions
type ContactAtRisk struct {
	ContactEmail   string   `json:"contact_email"`
	ContactName    string   `json:"contact_name"`
	NegativeCount  int      `json:"negative_count"`
	LastNegativeAt string   `json:"last_negative_at"`
	Sources        []string `json:"sources"`
	InteractionIDs []string `json:"interaction_ids"`
}

// handleGetSentimentTrends returns sentiment trend data for a company
//
//	@Summary		Get sentiment trends for a company
//	@Description	Returns sentiment trend data including timeseries, drivers, coverage stats, and at-risk contacts for a specific company
//	@Tags			sentiment
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id				path		string	true	"Company UUID"
//	@Param			window			query		int		false	"Time window in days (1-365)"	default(90)
//	@Param			granularity		query		string	false	"Time bucket granularity"		Enums(day, week, month)	default(week)
//	@Param			source_types	query		string	false	"Comma-separated source types to filter"
//	@Param			include_drivers	query		bool	false	"Include negative interaction drivers"	default(true)
//	@Param			drivers_limit	query		int		false	"Max number of drivers to return (1-20)"	default(5)
//	@Param			contact_email	query		string	false	"Filter drivers by contact email"
//	@Param			severity_labels	query		string	false	"Filter drivers by severity labels (comma-separated)"
//	@Param			affect_labels	query		string	false	"Filter drivers by affect labels (comma-separated)"
//	@Success		200				{object}	SentimentTrendResponse
//	@Failure		400				{object}	docs.ErrorResponse
//	@Failure		401				{object}	docs.ErrorResponse
//	@Failure		500				{object}	docs.ErrorResponse
//	@Router			/companies/{id}/sentiment-trends [get]
func (s *Server) handleGetSentimentTrends(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse company ID
	companyIDStr := r.PathValue("id")
	if companyIDStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "Company ID is required")
		return
	}
	companyID, err := parseUUID(companyIDStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid company ID")
		return
	}

	// Parse query parameters
	windowDays := 90
	if w := r.URL.Query().Get("window"); w != "" {
		if parsed, err := strconv.Atoi(w); err == nil && parsed > 0 && parsed <= 365 {
			windowDays = parsed
		}
	}

	granularity := "week"
	if g := r.URL.Query().Get("granularity"); g != "" {
		switch g {
		case "daily", "day":
			granularity = "day"
		case "weekly", "week":
			granularity = "week"
		case "monthly", "month":
			granularity = "month"
		}
	}

	var sourceTypes []string
	if st := r.URL.Query().Get("source_types"); st != "" {
		sourceTypes = strings.Split(st, ",")
	}

	includeDrivers := true
	if id := r.URL.Query().Get("include_drivers"); id == "false" {
		includeDrivers = false
	}

	driversLimit := 5
	if dl := r.URL.Query().Get("drivers_limit"); dl != "" {
		if parsed, err := strconv.Atoi(dl); err == nil && parsed > 0 && parsed <= 20 {
			driversLimit = parsed
		}
	}

	// Optional contact email filter for drivers (filters to show only that contact's negative interactions)
	contactEmail := r.URL.Query().Get("contact_email")

	// Optional severity labels filter for drivers (e.g., "critical,high")
	var severityLabels []string
	if sl := r.URL.Query().Get("severity_labels"); sl != "" {
		severityLabels = strings.Split(sl, ",")
	}

	// Optional affect labels filter for drivers (e.g., "intense,moderate")
	var affectLabels []string
	if al := r.URL.Query().Get("affect_labels"); al != "" {
		affectLabels = strings.Split(al, ",")
	}

	// Get time series data
	timeseries, err := s.queries.GetSentimentTimeSeries(ctx, db.GetSentimentTimeSeriesParams{
		CompanyID: companyID,
		Column2:   pgtype.Text{String: strconv.Itoa(windowDays), Valid: true},
		Column3:   sourceTypes,
		DateTrunc: granularity,
	})
	if err != nil {
		s.logger.Error("failed to get sentiment time series", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get sentiment data")
		return
	}

	// Convert to response format
	buckets := make([]SentimentBucket, len(timeseries))
	for i, ts := range timeseries {
		// Total interaction count for confidence calculation
		totalInteractions := ts.AccountInteractionCount + ts.SupportInteractionCount
		confidence := "high"
		if totalInteractions < 3 {
			confidence = "low"
		} else if totalInteractions < 10 {
			confidence = "medium"
		}

		buckets[i] = SentimentBucket{
			Bucket:                  ts.Bucket.Time.Format("2006-01-02"),
			AvgAccountSentiment:     ts.AvgAccountSentiment,
			AvgSupportSentiment:     ts.AvgSupportSentiment,
			NegRate:                 ts.NegRate,
			PosRate:                 ts.PosRate,
			NeuRate:                 ts.NeuRate,
			Volatility:              ts.Volatility,
			MinSentiment:            ts.MinSentiment,
			AccountInteractionCount: int(ts.AccountInteractionCount),
			SupportInteractionCount: int(ts.SupportInteractionCount),
			Confidence:              confidence,
		}
	}

	// Get drivers if requested
	var drivers []SentimentDriver
	if includeDrivers {
		topNeg, err := s.queries.GetTopNegativeInteractions(ctx, db.GetTopNegativeInteractionsParams{
			CompanyID: companyID,
			Column2:   pgtype.Text{String: strconv.Itoa(windowDays), Valid: true},
			Column3:   sourceTypes,
			Limit:     int32(driversLimit),
			Column5:   contactEmail,   // Optional contact email filter
			Column6:   severityLabels, // Optional severity labels filter
			Column7:   affectLabels,   // Optional affect labels filter
		})
		if err != nil {
			s.logger.Error("failed to get top negative interactions", "error", err)
			// Continue without drivers
		} else {
			drivers = make([]SentimentDriver, len(topNeg))
			for i, neg := range topNeg {
				driver := SentimentDriver{
					InteractionID:    formatUUID(neg.InteractionID.Bytes),
					OccurredAt:       neg.OccurredAt.Time.Format(time.RFC3339),
					SourceType:       neg.SourceType,
					InteractionScore: neg.InteractionScore,
					ChunkID:          neg.ChunkID,
					Metadata:         decodeMetadata(neg.Metadata),
				}
				if neg.SourceRecordID.Valid {
					srcID := formatUUID(neg.SourceRecordID.Bytes)
					driver.SourceRecordID = &srcID
				}
				if neg.Quote.Valid {
					driver.Quote = neg.Quote.String
				}
				if neg.QuoteStart.Valid {
					qs := int(neg.QuoteStart.Int32)
					driver.QuoteStart = &qs
				}
				if neg.QuoteEnd.Valid {
					qe := int(neg.QuoteEnd.Int32)
					driver.QuoteEnd = &qe
				}
				if neg.StartMs.Valid {
					sm := int(neg.StartMs.Int64)
					driver.StartMs = &sm
				}
				if neg.EndMs.Valid {
					em := int(neg.EndMs.Int64)
					driver.EndMs = &em
				}
				// V4 fields
				if neg.SeverityScore.Valid {
					ss := neg.SeverityScore.Float32
					driver.SeverityScore = &ss
				}
				if neg.SeverityLabel.Valid {
					driver.SeverityLabel = &neg.SeverityLabel.String
				}
				if neg.AffectStrength.Valid {
					as := neg.AffectStrength.Float32
					driver.AffectStrength = &as
				}
				if neg.AffectLabel.Valid {
					driver.AffectLabel = &neg.AffectLabel.String
				}
				// Zendesk-specific context
				if neg.TicketSubject.Valid {
					driver.TicketSubject = &neg.TicketSubject.String
				}
				if neg.CommentSnippet != "" {
					driver.CommentSnippet = &neg.CommentSnippet
				}
				if neg.ZendeskTicketID.Valid {
					driver.ZendeskTicketID = &neg.ZendeskTicketID.String
				}
				drivers[i] = driver
			}
		}
	}

	// Get at-risk contacts
	var contactsAtRisk []ContactAtRisk
	atRiskRows, err := s.queries.GetContactsAtRisk(ctx, db.GetContactsAtRiskParams{
		CompanyID: companyID,
		Column2:   pgtype.Text{String: strconv.Itoa(windowDays), Valid: true},
		Column3:   sourceTypes,
		Limit:     5,
	})
	if err != nil {
		s.logger.Error("failed to get contacts at risk", "error", err)
		// Continue without contacts at risk
	} else {
		contactsAtRisk = make([]ContactAtRisk, len(atRiskRows))
		for i, row := range atRiskRows {
			// Extract contact_email from interface{}
			contactEmail := ""
			if email, ok := row.ContactEmail.(string); ok {
				contactEmail = email
			}

			// Extract contact_name from interface{}
			contactName := ""
			if name, ok := row.ContactName.(string); ok {
				contactName = name
			}

			// Extract last_negative_at from interface{} (expected to be time.Time)
			lastNegativeAt := ""
			if t, ok := row.LastNegativeAt.(time.Time); ok {
				lastNegativeAt = t.Format(time.RFC3339)
			}

			// Extract sources from interface{} (expected to be []interface{})
			var sources []string
			if srcSlice, ok := row.Sources.([]interface{}); ok {
				for _, src := range srcSlice {
					if s, ok := src.(string); ok {
						sources = append(sources, s)
					}
				}
			}

			// Extract interaction_ids from interface{} (expected to be []interface{})
			var interactionIDs []string
			if idSlice, ok := row.InteractionIds.([]interface{}); ok {
				for _, id := range idSlice {
					if s, ok := id.(string); ok {
						interactionIDs = append(interactionIDs, s)
					}
				}
			}

			contactsAtRisk[i] = ContactAtRisk{
				ContactEmail:   contactEmail,
				ContactName:    contactName,
				NegativeCount:  int(row.NegativeCount),
				LastNegativeAt: lastNegativeAt,
				Sources:        sources,
				InteractionIDs: interactionIDs,
			}
		}
	}

	// Get coverage stats
	coverage := SentimentCoverage{}
	coverageStats, err := s.queries.GetSentimentCoverageStats(ctx, db.GetSentimentCoverageStatsParams{
		CompanyID: companyID,
		Column2:   pgtype.Text{String: strconv.Itoa(windowDays), Valid: true},
		Column3:   sourceTypes,
	})
	if err != nil {
		s.logger.Error("failed to get sentiment coverage stats", "error", err)
		// Continue with empty coverage
	} else {
		coverage.TotalInteractions = int(coverageStats.TotalInteractions)
		coverage.WithSentiment = int(coverageStats.WithSentiment)
		coverage.MissingSentiment = int(coverageStats.MissingSentiment)
		// Parse sources_present from interface{}
		if sources, ok := coverageStats.SourcesPresent.([]interface{}); ok {
			for _, src := range sources {
				if s, ok := src.(string); ok {
					coverage.SourcesPresent = append(coverage.SourcesPresent, s)
				}
			}
		}
	}

	// Calculate trend slope
	slopePerWeek := calculateTrendSlope(buckets)

	// Get account sentiment summary
	var summary *SentimentSummary
	summaryRow, err := s.queries.GetAccountSentimentSummary(ctx, db.GetAccountSentimentSummaryParams{
		CompanyID: companyID,
		Column2:   pgtype.Text{String: strconv.Itoa(windowDays), Valid: true},
		Column3:   sourceTypes,
	})
	if err != nil {
		s.logger.Error("failed to get account sentiment summary", "error", err)
		// Continue without summary
	} else {
		// Extract labels from interface{} types
		maxSeverityLabel := "low"
		if label, ok := summaryRow.MaxSeverityLabel.(string); ok {
			maxSeverityLabel = label
		}
		maxAffectLabel := "calm"
		if label, ok := summaryRow.MaxAffectLabel.(string); ok {
			maxAffectLabel = label
		}

		summary = &SentimentSummary{
			MaxSeverityScore:         summaryRow.MaxSeverityScore,
			MaxSeverityLabel:         maxSeverityLabel,
			MaxAffectStrength:        summaryRow.MaxAffectStrength,
			MaxAffectLabel:           maxAffectLabel,
			SentimentMin:             summaryRow.SentimentMin,
			SentimentP10:             summaryRow.SentimentP10,
			NegativeInteractionCount: int(summaryRow.NegativeInteractionCount),
			TotalInteractionCount:    int(summaryRow.TotalInteractionCount),
			IsHighImpact:             summaryRow.IsHighImpact.Bool,
			SeverityDistribution: SeverityCounts{
				Critical: int(summaryRow.SeverityCriticalCount),
				High:     int(summaryRow.SeverityHighCount),
				Moderate: int(summaryRow.SeverityModerateCount),
				Low:      int(summaryRow.SeverityLowCount),
			},
			AffectDistribution: AffectCounts{
				Intense:  int(summaryRow.AffectIntenseCount),
				Moderate: int(summaryRow.AffectModerateCount),
				Calm:     int(summaryRow.AffectCalmCount),
			},
		}
	}

	response := SentimentTrendResponse{
		Timeseries:     buckets,
		Drivers:        drivers,
		Coverage:       coverage,
		SlopePerWeek:   slopePerWeek,
		ContactsAtRisk: contactsAtRisk,
		Summary:        summary,
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// calculateTrendSlope calculates the linear regression slope over the last N buckets
// Uses Account Sentiment (not Support Sentiment) for trend calculation
func calculateTrendSlope(buckets []SentimentBucket) float64 {
	if len(buckets) < 2 {
		return 0
	}

	// Use last 8 buckets or all if fewer
	start := 0
	if len(buckets) > 8 {
		start = len(buckets) - 8
	}
	data := buckets[start:]

	n := float64(len(data))
	var sumX, sumY, sumXY, sumX2 float64

	for i, b := range data {
		x := float64(i)
		y := float64(b.AvgAccountSentiment) // Use Account Sentiment for trend
		sumX += x
		sumY += y
		sumXY += x * y
		sumX2 += x * x
	}

	denominator := n*sumX2 - sumX*sumX
	if denominator == 0 {
		return 0
	}

	slope := (n*sumXY - sumX*sumY) / denominator
	return slope
}

func decodeMetadata(b []byte) map[string]interface{} {
	if len(b) == 0 {
		return nil
	}
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil
	}
	return m
}

// TicketSentimentResponse represents aggregated sentiment for a ticket
type TicketSentimentResponse struct {
	CustomerCommentCount int     `json:"customer_comment_count"`
	CustomerSentimentAvg float32 `json:"customer_sentiment_avg"`
	CustomerSentimentMin float32 `json:"customer_sentiment_min"`
	CustomerSentimentP10 float32 `json:"customer_sentiment_p10"`
	MaxSeverityScore     float32 `json:"max_severity_score"`
	MaxSeverityLabel     *string `json:"max_severity_label,omitempty"`
	MaxAffectStrength    float32 `json:"max_affect_strength"`
	MaxAffectLabel       *string `json:"max_affect_label,omitempty"`
	NegativeCommentCount int     `json:"negative_comment_count"`
	HighSeverityCount    int     `json:"high_severity_count"`
}

// handleGetTicketSentiment returns aggregated sentiment data for a ticket
//
//	@Summary		Get sentiment for a ticket
//	@Description	Returns aggregated sentiment data for a specific Zendesk ticket including customer sentiment metrics
//	@Tags			sentiment
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Ticket UUID or Zendesk ticket ID"
//	@Success		200	{object}	TicketSentimentResponse
//	@Failure		400	{object}	docs.ErrorResponse
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		404	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/tickets/{id}/sentiment [get]
func (s *Server) handleGetTicketSentiment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse ticket ID - could be UUID or Zendesk ticket ID
	var ticketUUID pgtype.UUID
	parsedUUID, parseErr := parseUUID(id)
	if parseErr != nil {
		// Not a UUID - try looking up by Zendesk ticket ID
		ticket, lookupErr := s.queries.GetTicketByZendeskID(ctx, id)
		if lookupErr != nil {
			s.errorResponse(w, http.StatusNotFound, "ticket not found")
			return
		}
		ticketUUID = ticket.ID
	} else {
		ticketUUID = parsedUUID
	}

	// Get aggregated sentiment
	sentiment, err := s.queries.AggregateTicketSentiment(ctx, ticketUUID)
	if err != nil {
		s.logger.Error("failed to get ticket sentiment", "error", err, "ticket_id", id)
		s.errorResponse(w, http.StatusInternalServerError, "failed to get ticket sentiment")
		return
	}

	response := TicketSentimentResponse{
		CustomerCommentCount: int(sentiment.CustomerCommentCount),
		CustomerSentimentAvg: sentiment.CustomerSentimentAvg,
		CustomerSentimentMin: sentiment.CustomerSentimentMin,
		CustomerSentimentP10: sentiment.CustomerSentimentP10,
		MaxSeverityScore:     sentiment.MaxSeverityScore,
		MaxAffectStrength:    sentiment.MaxAffectStrength,
		NegativeCommentCount: int(sentiment.NegativeCommentCount),
		HighSeverityCount:    int(sentiment.HighSeverityCount),
	}
	if sentiment.MaxSeverityLabel.Valid {
		response.MaxSeverityLabel = &sentiment.MaxSeverityLabel.String
	}
	if sentiment.MaxAffectLabel.Valid {
		response.MaxAffectLabel = &sentiment.MaxAffectLabel.String
	}

	s.jsonResponse(w, http.StatusOK, response)
}
