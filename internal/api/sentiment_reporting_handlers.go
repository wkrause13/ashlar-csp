package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// Error IDs for Sentry tracking
const (
	ErrPortfolioSentimentTrend = "ERR_PORTFOLIO_SENTIMENT_TREND"
	ErrSentimentDistribution   = "ERR_SENTIMENT_DISTRIBUTION"
	ErrTopRiskAccounts         = "ERR_TOP_RISK_ACCOUNTS"
	ErrSentimentBySegment      = "ERR_SENTIMENT_BY_SEGMENT"
	ErrSentimentAccounts       = "ERR_SENTIMENT_ACCOUNTS"
	ErrSentimentAccountsCount  = "ERR_SENTIMENT_ACCOUNTS_COUNT"
	ErrNegativeInteractions    = "ERR_NEGATIVE_INTERACTIONS"
	ErrChurnRiskInteractions   = "ERR_CHURN_RISK_INTERACTIONS"
	ErrInvalidSegmentType      = "ERR_INVALID_SEGMENT_TYPE"
	ErrInvalidGranularity      = "ERR_INVALID_GRANULARITY"
	ErrInvalidRiskCategory     = "ERR_INVALID_RISK_CATEGORY"
)

// logQueryError logs database query errors, using DEBUG level for context
// cancellation (user navigated away) and ERROR level for real errors.
func (s *Server) logQueryError(msg string, err error, errorID string) {
	if errors.Is(err, context.Canceled) {
		s.logger.Debug(msg, "error", err, "errorId", errorID, "note", "request canceled by client")
		return
	}
	s.logger.Error(msg, "error", err, "errorId", errorID)
}

// ============================================================================
// Sentiment Threshold Configuration
// ============================================================================
//
// There are TWO distinct threshold systems used in sentiment analysis:
//
// 1. INTERACTION-LEVEL LABELS (per-chunk/interaction)
//    Applied by the AI model to individual pieces of content.
//    Uses simple score thresholds: negative/neutral/positive
//    These labels describe the tone of a single interaction.
//
// 2. ACCOUNT-LEVEL RISK CATEGORIES (aggregated)
//    Applied to account averages over a time window.
//    Uses both sentiment AND trend (slope) to categorize risk.
//    These categories describe the health of a customer relationship.
//
// The thresholds are intentionally different because:
// - Individual interactions can have strong sentiment without indicating risk
// - Account risk considers the aggregate pattern plus trend direction
// - A single negative interaction isn't alarming, but persistent negativity is
//
// ============================================================================

// Interaction-level sentiment label thresholds
// These thresholds are used by the AI model when labeling individual chunks
// and must match the values in internal/ai/sentiment_worker.go
const (
	// InteractionLabelNegativeThreshold: scores below this are labeled "negative"
	InteractionLabelNegativeThreshold float32 = -0.2
	// InteractionLabelPositiveThreshold: scores above this are labeled "positive"
	InteractionLabelPositiveThreshold float32 = 0.2
)

// Account-level risk category thresholds
// These thresholds are used when categorizing accounts in the risk distribution
// and must match the SQL queries in sentiment_reporting.sql
const (
	// AccountRiskCriticalThreshold: accounts below this are "critical" regardless of trend
	AccountRiskCriticalThreshold float32 = -0.3
	// AccountRiskAtRiskThreshold: accounts below this (but above critical) are "at risk"
	AccountRiskAtRiskThreshold float32 = -0.1
	// AccountRiskHealthyThreshold: accounts above this with stable trend are "healthy"
	AccountRiskHealthyThreshold float32 = 0.1

	// AccountSlopeCriticalThreshold: declining slope that triggers critical with mild negative sentiment
	AccountSlopeCriticalThreshold float32 = -0.1
	// AccountSlopeAtRiskThreshold: declining slope that triggers at-risk status
	AccountSlopeAtRiskThreshold float32 = -0.05
)

// InteractionLabelThreshold defines a threshold for interaction sentiment labels
type InteractionLabelThreshold struct {
	Label       string  `json:"label"`
	MinScore    float32 `json:"min_score"`
	MaxScore    float32 `json:"max_score"`
	Description string  `json:"description"`
	Color       string  `json:"color"`
}

// AccountRiskThreshold defines a threshold for account risk categories
type AccountRiskThreshold struct {
	Category       string `json:"category"`
	SentimentRange string `json:"sentiment_range"`
	SlopeCondition string `json:"slope_condition,omitempty"`
	Description    string `json:"description"`
	Color          string `json:"color"`
	ActionRequired string `json:"action_required"`
}

// InteractionLabelThresholds defines the thresholds for per-interaction sentiment labels
var InteractionLabelThresholds = []InteractionLabelThreshold{
	{
		Label:       "negative",
		MinScore:    -1.0,
		MaxScore:    InteractionLabelNegativeThreshold,
		Description: "Interaction expresses frustration, complaints, or dissatisfaction",
		Color:       "#ef4444", // red-500
	},
	{
		Label:       "neutral",
		MinScore:    InteractionLabelNegativeThreshold,
		MaxScore:    InteractionLabelPositiveThreshold,
		Description: "Interaction is factual, informational, or has mixed sentiment",
		Color:       "#f59e0b", // amber-500
	},
	{
		Label:       "positive",
		MinScore:    InteractionLabelPositiveThreshold,
		MaxScore:    1.0,
		Description: "Interaction expresses satisfaction, appreciation, or enthusiasm",
		Color:       "#22c55e", // green-500
	},
}

// AccountRiskThresholds defines the thresholds for account-level risk categorization
var AccountRiskThresholds = []AccountRiskThreshold{
	{
		Category:       "critical",
		SentimentRange: "< -0.3",
		SlopeCondition: "OR sentiment < -0.1 with slope < -0.1/week",
		Description:    "Account shows significant negative sentiment or rapidly declining trend",
		Color:          "#dc2626", // red-600
		ActionRequired: "Immediate executive attention and recovery plan",
	},
	{
		Category:       "at_risk",
		SentimentRange: "-0.3 to -0.1",
		SlopeCondition: "OR slope < -0.05/week",
		Description:    "Account shows concerning sentiment or declining trend",
		Color:          "#f97316", // orange-500
		ActionRequired: "CSM outreach and sentiment monitoring",
	},
	{
		Category:       "neutral",
		SentimentRange: "-0.1 to 0.1",
		SlopeCondition: "AND slope >= -0.05/week",
		Description:    "Account sentiment is stable but not strongly positive",
		Color:          "#eab308", // yellow-500
		ActionRequired: "Regular engagement to improve relationship",
	},
	{
		Category:       "healthy",
		SentimentRange: "> 0.1",
		SlopeCondition: "AND slope >= -0.05/week",
		Description:    "Account shows positive sentiment with stable or improving trend",
		Color:          "#22c55e", // green-500
		ActionRequired: "Maintain relationship and identify expansion opportunities",
	},
}

// GetInteractionLabel returns the appropriate label for a sentiment score
func GetInteractionLabel(score float32) string {
	if score < InteractionLabelNegativeThreshold {
		return "negative"
	}
	if score > InteractionLabelPositiveThreshold {
		return "positive"
	}
	return "neutral"
}

// GetAccountRiskCategory returns the risk category for an account based on sentiment and slope
func GetAccountRiskCategory(avgSentiment, slopePerWeek float32) string {
	// Critical: very negative OR mildly negative with rapid decline
	if avgSentiment < AccountRiskCriticalThreshold ||
		(avgSentiment < AccountRiskAtRiskThreshold && slopePerWeek < AccountSlopeCriticalThreshold) {
		return "critical"
	}
	// At Risk: moderately negative OR any declining trend
	if avgSentiment < AccountRiskAtRiskThreshold || slopePerWeek < AccountSlopeAtRiskThreshold {
		return "at_risk"
	}
	// Healthy: positive and stable/improving
	if avgSentiment > AccountRiskHealthyThreshold && slopePerWeek >= AccountSlopeAtRiskThreshold {
		return "healthy"
	}
	// Neutral: everything else (mildly positive/negative, stable)
	return "neutral"
}

// GetSeverityLabel returns the label for a severity score
func GetSeverityLabel(score float32) string {
	if score >= 0.75 {
		return "critical"
	}
	if score >= 0.5 {
		return "high"
	}
	if score >= 0.25 {
		return "medium"
	}
	return "low"
}

// GetAffectLabel returns the label for affect strength
func GetAffectLabel(strength float32) string {
	if strength >= 0.66 {
		return "intense"
	}
	if strength >= 0.33 {
		return "moderate"
	}
	return "calm"
}

// IsHighImpact returns true if account has high severity AND high affect
func IsHighImpact(maxSeverity, maxAffect float32) bool {
	return maxSeverity >= 0.5 && maxAffect >= 0.5
}

// ============================================================================
// Recency Weighting Configuration
// ============================================================================
//
// Recent interactions are weighted more heavily than older ones because:
// - Current sentiment reflects the actual state of the relationship
// - Issues from months ago may have been resolved
// - Recent trends are more predictive of future behavior
//
// The recency weight uses exponential decay: weight = exp(-decay_rate * days_ago)
// With decay_rate = 0.02:
//   - Today: 1.00
//   - 1 week ago: 0.87
//   - 30 days ago: 0.55
//   - 60 days ago: 0.30
//   - 90 days ago: 0.17
//
// The final weight combines source type and recency:
//   combined_weight = source_weight * recency_weight
//
// ============================================================================

const (
	// RecencyDecayRate controls how quickly older interactions lose weight
	// Higher values = faster decay (more emphasis on recent data)
	// 0.02 gives ~55% weight at 30 days, ~17% at 90 days
	RecencyDecayRate float64 = 0.02

	// RecencyHalfLifeDays is approximately how many days until weight = 0.5
	// With decay_rate = 0.02, half-life ≈ 35 days (ln(2)/0.02)
	RecencyHalfLifeDays float64 = 34.66
)

// RecencyWeightConfig describes the recency weighting configuration
type RecencyWeightConfig struct {
	DecayRate    float64                `json:"decay_rate"`
	HalfLifeDays float64                `json:"half_life_days"`
	Formula      string                 `json:"formula"`
	Description  string                 `json:"description"`
	Examples     []RecencyWeightExample `json:"examples"`
}

// RecencyWeightExample shows weight at a specific age
type RecencyWeightExample struct {
	DaysAgo int     `json:"days_ago"`
	Weight  float64 `json:"weight"`
}

// GetRecencyWeightConfig returns the recency weighting configuration
func GetRecencyWeightConfig() RecencyWeightConfig {
	return RecencyWeightConfig{
		DecayRate:    RecencyDecayRate,
		HalfLifeDays: RecencyHalfLifeDays,
		Formula:      "exp(-0.02 * days_ago)",
		Description:  "Exponential decay giving more weight to recent interactions. Combined with source type weights for final weighting.",
		Examples: []RecencyWeightExample{
			{DaysAgo: 0, Weight: 1.00},
			{DaysAgo: 7, Weight: 0.87},
			{DaysAgo: 14, Weight: 0.76},
			{DaysAgo: 30, Weight: 0.55},
			{DaysAgo: 60, Weight: 0.30},
			{DaysAgo: 90, Weight: 0.17},
		},
	}
}

// CalculateRecencyWeight computes the weight for an interaction based on age in days
func CalculateRecencyWeight(daysAgo float64) float64 {
	if daysAgo < 0 {
		daysAgo = 0
	}
	// exp(-0.02 * days_ago)
	return math.Exp(-RecencyDecayRate * daysAgo)
}

// SourceWeight represents the sentiment weight for a source type
type SourceWeight struct {
	SourceType  string  `json:"source_type"`
	Weight      float32 `json:"weight"`
	Description string  `json:"description"`
}

// AccountSentimentSourceWeights defines the weights for Account Sentiment sources
// (excludes Zendesk). Higher weights indicate higher signal quality.
// These values must match the SQL queries in sentiment_reporting.sql and interactions.sql
var AccountSentimentSourceWeights = []SourceWeight{
	{
		SourceType:  "gong_call",
		Weight:      2.0,
		Description: "Highest signal - direct customer voice with tone and emotion",
	},
	{
		SourceType:  "gmail_email",
		Weight:      1.0,
		Description: "Medium signal - may include automated or transactional content",
	},
	{
		SourceType:  "activity_log",
		Weight:      1.0,
		Description: "Medium signal - internal summaries and notes",
	},
	{
		SourceType:  "calendar_event",
		Weight:      0.5,
		Description: "Lowest signal - mostly metadata, limited sentiment content",
	},
}

// SupportSentimentSourceWeights defines the weights for Support Sentiment sources
// (Zendesk only). These values must match the SQL queries.
var SupportSentimentSourceWeights = []SourceWeight{
	{
		SourceType:  "zendesk_comment",
		Weight:      1.0,
		Description: "Support tickets - customer-initiated support requests",
	},
}

// SentimentSourceWeights combines both source weight lists for backward compatibility
// Deprecated: Use AccountSentimentSourceWeights and SupportSentimentSourceWeights instead
var SentimentSourceWeights = append(AccountSentimentSourceWeights, SupportSentimentSourceWeights...)

// GetSourceWeight returns the weight for a given source type
func GetSourceWeight(sourceType string) float32 {
	for _, sw := range SentimentSourceWeights {
		if sw.SourceType == sourceType {
			return sw.Weight
		}
	}
	return 1.0 // default weight for unknown sources
}

/*
Sentiment Reporting Handlers

This package provides HTTP handlers for the sentiment reporting feature, which enables
users to monitor customer sentiment trends and identify at-risk accounts.

Sentiment Score Ranges:
- Sentiment scores range from -1 (strongly negative) to 1 (strongly positive)
- Score categories:
  - < -0.3: Critical (deep red)
  - -0.3 to -0.1: At Risk (orange)
  - -0.1 to 0.1: Neutral (amber)
  - 0.1 to 0.3: Positive-leaning (lime)
  - >= 0.3: Healthy (green)

Slope Interpretation:
- Slope is calculated as the linear regression trend per week
- Positive slope: sentiment is improving over time
- Negative slope: sentiment is declining over time
- Slope magnitude indicates the rate of change

Risk Score Formula:
- risk_score = (normalized_sentiment * 0.67) + (slope_penalty * 0.33)
- normalized_sentiment: (1 - (sentiment + 1) / 2) converts [-1,1] to [0,1], then inverted
- slope_penalty: negative slope * 10 (amplified) to heavily penalize declining sentiment
- Weights: 67% current sentiment, 33% trend direction
- Higher risk_score = worse (more at risk)

Endpoints:
- GET /api/sentiment/portfolio - Summary dashboard data
- GET /api/sentiment/accounts - Paginated accounts list
- GET /api/sentiment/accounts/{id}/negative-interactions - Negative interactions for an account
*/

// Sentiment reporting response types

type PortfolioTrendBucket struct {
	Bucket                  string  `json:"bucket"`
	AvgAccountSentiment     float32 `json:"avg_account_sentiment"`
	AvgSupportSentiment     float32 `json:"avg_support_sentiment"`
	AccountInteractionCount int     `json:"account_interaction_count"`
	SupportInteractionCount int     `json:"support_interaction_count"`
}

type SentimentDistribution struct {
	CriticalCount int `json:"critical_count"`
	AtRiskCount   int `json:"at_risk_count"`
	HealthyCount  int `json:"healthy_count"`
	NeutralCount  int `json:"neutral_count"`
	TotalCount    int `json:"total_count"`
}

type SeverityDistribution struct {
	CriticalCount int `json:"critical_count"`
	HighCount     int `json:"high_count"`
	MediumCount   int `json:"medium_count"`
	LowCount      int `json:"low_count"`
	TotalCount    int `json:"total_count"`
}

type HighImpactAccount struct {
	CompanyID         string  `json:"company_id"`
	CompanyName       string  `json:"company_name"`
	Tier              string  `json:"tier"`
	MaxSeverityScore  float32 `json:"max_severity_score"`
	MaxAffectStrength float32 `json:"max_affect_strength"`
}

type TopRiskAccount struct {
	CompanyID           string  `json:"company_id"`
	CompanyName         string  `json:"company_name"`
	Tier                string  `json:"tier"`
	AvgAccountSentiment float32 `json:"avg_account_sentiment"`
	AvgSupportSentiment float32 `json:"avg_support_sentiment"`
	AccountSlopePerWeek float32 `json:"account_slope_per_week"`
	RiskScore           float32 `json:"risk_score"`
}

type SegmentSentiment struct {
	SegmentType         string  `json:"segment_type"`
	SegmentValue        string  `json:"segment_value"`
	AvgAccountSentiment float32 `json:"avg_account_sentiment"`
	AvgSupportSentiment float32 `json:"avg_support_sentiment"`
	Volatility          float32 `json:"volatility"`
	AccountCount        int     `json:"account_count"`
}

type PortfolioSentimentResponse struct {
	AggregateTrend       []PortfolioTrendBucket `json:"aggregate_trend"`
	Distribution         SentimentDistribution  `json:"distribution"`
	TopRiskAccounts      []TopRiskAccount       `json:"top_risk_accounts"`
	BySegment            []SegmentSentiment     `json:"by_segment"`
	SeverityDistribution SeverityDistribution   `json:"severity_distribution"`
	HighImpactAccounts   []HighImpactAccount    `json:"high_impact_accounts"`
	HighImpactCount      int                    `json:"high_impact_count"`
}

type AccountSentimentRow struct {
	CompanyID             string    `json:"company_id"`
	Name                  string    `json:"name"`
	Tier                  string    `json:"tier"`
	CSMOwner              string    `json:"csm_owner"`
	TotalARR              float64   `json:"total_arr"`
	AvgAccountSentiment   float32   `json:"avg_account_sentiment"`
	AvgSupportSentiment   float32   `json:"avg_support_sentiment"`
	AccountSlopePerWeek   float32   `json:"account_slope_per_week"`
	Volatility            float32   `json:"volatility"`
	NegInteractions       int       `json:"neg_interactions"`
	LastActivity          string    `json:"last_activity"`
	PrimaryNegativeSource string    `json:"primary_negative_source"`
	SparklineData         []float32 `json:"sparkline_data"`
	MaxSeverityScore      float32   `json:"max_severity_score"`
	MaxSeverityLabel      string    `json:"max_severity_label"`
	MaxAffectStrength     float32   `json:"max_affect_strength"`
	MaxAffectLabel        string    `json:"max_affect_label"`
	SentimentMin          float32   `json:"sentiment_min"`
	HighSeverityCount     int       `json:"high_severity_count"`
	IsHighImpact          bool      `json:"is_high_impact"`
}

type AccountsSentimentResponse struct {
	Accounts   []AccountSentimentRow `json:"accounts"`
	TotalCount int                   `json:"total_count"`
	Page       int                   `json:"page"`
	PageSize   int                   `json:"page_size"`
}

// handleGetPortfolioSentiment returns portfolio-level sentiment data
//
//	@Summary		Get portfolio sentiment dashboard
//	@Description	Returns portfolio-level sentiment data including aggregate trend, distribution, top risk accounts, and segment breakdown
//	@Tags			sentiment
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			window			query		int		false	"Time window in days (1-365)"	default(90)
//	@Param			source_types	query		string	false	"Comma-separated source types to filter"
//	@Param			segment_type	query		string	false	"Segment type for breakdown"	Enums(region, csm_owner, account_size)	default(account_size)
//	@Param			segment			query		string	false	"Filter by specific segment value"
//	@Param			risk_category	query		string	false	"Filter top risk accounts by category"	Enums(critical, at_risk, healthy, neutral)
//	@Param			include_zendesk	query		bool	false	"Include Zendesk in high impact calculation"	default(false)
//	@Success		200				{object}	PortfolioSentimentResponse
//	@Failure		400				{object}	docs.ErrorResponse
//	@Failure		401				{object}	docs.ErrorResponse
//	@Failure		500				{object}	docs.ErrorResponse
//	@Router			/sentiment/portfolio [get]
func (s *Server) handleGetPortfolioSentiment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse query parameters
	windowDays := 90
	if w := r.URL.Query().Get("window"); w != "" {
		if parsed, err := strconv.Atoi(w); err == nil && parsed > 0 && parsed <= 365 {
			windowDays = parsed
		}
	}

	var sourceTypes []string
	if st := r.URL.Query().Get("source_types"); st != "" {
		sourceTypes = strings.Split(st, ",")
	}

	// Validate risk_category to prevent SQL injection (for Top Risk Accounts filtering)
	riskCategory := r.URL.Query().Get("risk_category")
	if riskCategory != "" {
		validRiskCategories := map[string]bool{"critical": true, "at_risk": true, "healthy": true, "neutral": true}
		if !validRiskCategories[riskCategory] {
			s.logger.Warn("invalid risk_category parameter", "risk_category", riskCategory, "errorId", ErrInvalidRiskCategory)
			s.errorResponse(w, http.StatusBadRequest, "Invalid risk_category. Must be one of: critical, at_risk, healthy, neutral")
			return
		}
	}

	// Map segment_type to actual database column
	// Valid values: region (territory_region), csm_owner, account_size
	// account_size is a computed field based on ARR: Small (<$100k), Medium ($100k-$500k), Large ($500k-$1M), Extra Large (>=$1M)
	validSegmentTypes := map[string]string{
		"region":       "territory_region",
		"csm_owner":    "csm_owner",
		"account_size": "account_size",
	}
	segmentType := r.URL.Query().Get("segment_type")
	if segmentType == "" {
		segmentType = "account_size" // default
	}
	dbSegmentType, ok := validSegmentTypes[segmentType]
	if !ok {
		s.logger.Warn("invalid segment_type parameter", "segment_type", segmentType, "errorId", ErrInvalidSegmentType)
		s.errorResponse(w, http.StatusBadRequest, "Invalid segment_type. Must be one of: region, csm_owner, account_size")
		return
	}

	// Parse segment filter (optional) - filters all dashboard widgets by a specific segment value
	segmentFilter := r.URL.Query().Get("segment")

	// Parse include_zendesk for High Impact card (default: false)
	includeZendesk := r.URL.Query().Get("include_zendesk") == "true"

	// Get portfolio trend
	trend, err := s.queries.GetPortfolioSentimentTrend(ctx, db.GetPortfolioSentimentTrendParams{
		Column1:   int32(windowDays),
		Column2:   sourceTypes,
		DateTrunc: "week",
		Column4:   segmentFilter,
	})
	if err != nil {
		s.logQueryError("failed to get portfolio trend", err, ErrPortfolioSentimentTrend)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get portfolio trend")
		return
	}

	// Get distribution
	dist, err := s.queries.GetSentimentDistribution(ctx, db.GetSentimentDistributionParams{
		Column1: int32(windowDays),
		Column2: sourceTypes,
		Column3: segmentFilter,
	})
	if err != nil {
		s.logQueryError("failed to get sentiment distribution", err, ErrSentimentDistribution)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get distribution")
		return
	}

	// Get top risk accounts
	topRisk, err := s.queries.GetTopRiskAccounts(ctx, db.GetTopRiskAccountsParams{
		Column1: int32(windowDays),
		Column2: sourceTypes,
		Limit:   5,
		Column4: riskCategory,
		Column5: segmentFilter,
	})
	if err != nil {
		s.logQueryError("failed to get top risk accounts", err, ErrTopRiskAccounts)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get top risk accounts")
		return
	}

	// Get segment data
	bySegment, err := s.queries.GetSentimentBySegment(ctx, db.GetSentimentBySegmentParams{
		Column1: int32(windowDays),
		Column2: sourceTypes,
		Column3: dbSegmentType,
	})
	if err != nil {
		s.logQueryError("failed to get sentiment by segment", err, ErrSentimentBySegment)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get segment data")
		return
	}

	// Get severity distribution
	sevDist, err := s.queries.GetSeverityDistribution(ctx, db.GetSeverityDistributionParams{
		Column1: int32(windowDays),
		Column2: sourceTypes,
	})
	if err != nil {
		s.logger.Error("failed to get severity distribution", "error", err)
		sevDist = db.GetSeverityDistributionRow{}
	}

	// Get high impact accounts (high severity + high affect)
	highImpact, err := s.queries.GetHighImpactAccounts(ctx, db.GetHighImpactAccountsParams{
		Column1: int32(windowDays),
		Column2: sourceTypes,
		Limit:   5,
		Column4: includeZendesk,
	})
	if err != nil {
		s.logger.Error("failed to get high impact accounts", "error", err)
		highImpact = []db.GetHighImpactAccountsRow{}
	}

	// Build response
	response := PortfolioSentimentResponse{
		AggregateTrend: make([]PortfolioTrendBucket, len(trend)),
		Distribution: SentimentDistribution{
			CriticalCount: int(dist.CriticalCount),
			AtRiskCount:   int(dist.AtRiskCount),
			HealthyCount:  int(dist.HealthyCount),
			NeutralCount:  int(dist.NeutralCount),
			TotalCount:    int(dist.TotalCount),
		},
		TopRiskAccounts: make([]TopRiskAccount, len(topRisk)),
		BySegment:       make([]SegmentSentiment, len(bySegment)),
		SeverityDistribution: SeverityDistribution{
			CriticalCount: int(sevDist.CriticalCount),
			HighCount:     int(sevDist.HighCount),
			MediumCount:   int(sevDist.MediumCount),
			LowCount:      int(sevDist.LowCount),
			TotalCount:    int(sevDist.TotalCount),
		},
		HighImpactAccounts: make([]HighImpactAccount, len(highImpact)),
		HighImpactCount:    len(highImpact),
	}

	for i, t := range trend {
		response.AggregateTrend[i] = PortfolioTrendBucket{
			Bucket:                  t.Bucket.Time.Format("2006-01-02"),
			AvgAccountSentiment:     t.AvgAccountSentiment,
			AvgSupportSentiment:     t.AvgSupportSentiment,
			AccountInteractionCount: int(t.AccountInteractionCount),
			SupportInteractionCount: int(t.SupportInteractionCount),
		}
	}

	for i, tr := range topRisk {
		response.TopRiskAccounts[i] = TopRiskAccount{
			CompanyID:           formatUUID(tr.CompanyID.Bytes),
			CompanyName:         tr.CompanyName.String,
			Tier:                tr.AccountRating.String, // Map account_rating -> tier
			AvgAccountSentiment: tr.AvgAccountSentiment,
			AvgSupportSentiment: tr.AvgSupportSentiment,
			AccountSlopePerWeek: tr.AccountSlopePerWeek,
			RiskScore:           tr.RiskScore,
		}
	}

	for i, bs := range bySegment {
		response.BySegment[i] = SegmentSentiment{
			SegmentType:         segmentType, // Return the requested segment_type, not DB column
			SegmentValue:        bs.SegmentValue,
			AvgAccountSentiment: bs.AvgAccountSentiment,
			AvgSupportSentiment: bs.AvgSupportSentiment,
			Volatility:          bs.Volatility,
			AccountCount:        int(bs.AccountCount),
		}
	}

	for i, hi := range highImpact {
		response.HighImpactAccounts[i] = HighImpactAccount{
			CompanyID:         formatUUID(hi.CompanyID.Bytes),
			CompanyName:       hi.CompanyName.String,
			Tier:              hi.AccountRating.String,
			MaxSeverityScore:  hi.MaxSeverityScore,
			MaxAffectStrength: hi.MaxAffectStrength,
		}
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleGetAccountsSentiment returns paginated list of accounts with sentiment data
//
//	@Summary		List accounts with sentiment
//	@Description	Returns a paginated list of accounts with sentiment metrics, risk scores, and sparkline data
//	@Tags			sentiment
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			window			query		int		false	"Time window in days (1-365)"	default(90)
//	@Param			source_types	query		string	false	"Comma-separated source types to filter"
//	@Param			segment			query		string	false	"Filter by segment value"
//	@Param			risk_category	query		string	false	"Filter by risk category"	Enums(critical, at_risk, healthy, neutral)
//	@Param			granularity		query		string	false	"Sparkline granularity"		Enums(day, week, month)	default(week)
//	@Param			sort_by			query		string	false	"Sort field"				Enums(sentiment, slope, neg_interactions, name)	default(slope)
//	@Param			sort_dir		query		string	false	"Sort direction"			Enums(ASC, DESC)	default(ASC)
//	@Param			page			query		int		false	"Page number"				default(1)
//	@Param			page_size		query		int		false	"Page size (1-100)"			default(50)
//	@Success		200				{object}	AccountsSentimentResponse
//	@Failure		400				{object}	docs.ErrorResponse
//	@Failure		401				{object}	docs.ErrorResponse
//	@Failure		500				{object}	docs.ErrorResponse
//	@Router			/sentiment/accounts [get]
func (s *Server) handleGetAccountsSentiment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse query parameters
	windowDays := 90
	if w := r.URL.Query().Get("window"); w != "" {
		if parsed, err := strconv.Atoi(w); err == nil && parsed > 0 && parsed <= 365 {
			windowDays = parsed
		}
	}

	var sourceTypes []string
	if st := r.URL.Query().Get("source_types"); st != "" {
		sourceTypes = strings.Split(st, ",")
	}

	segment := r.URL.Query().Get("segment")

	// Validate risk_category to prevent SQL injection
	riskCategory := r.URL.Query().Get("risk_category")
	if riskCategory != "" {
		validRiskCategories := map[string]bool{"critical": true, "at_risk": true, "healthy": true, "neutral": true}
		if !validRiskCategories[riskCategory] {
			s.logger.Warn("invalid risk_category parameter", "risk_category", riskCategory, "errorId", ErrInvalidRiskCategory)
			s.errorResponse(w, http.StatusBadRequest, "Invalid risk_category. Must be one of: critical, at_risk, healthy, neutral")
			return
		}
	}

	// Validate granularity to prevent SQL injection
	granularity := r.URL.Query().Get("granularity")
	if granularity == "" {
		granularity = "week"
	}
	validGranularities := map[string]bool{"day": true, "week": true, "month": true}
	if !validGranularities[granularity] {
		s.logger.Warn("invalid granularity parameter", "granularity", granularity, "errorId", ErrInvalidGranularity)
		s.errorResponse(w, http.StatusBadRequest, "Invalid granularity. Must be one of: day, week, month")
		return
	}

	sortBy := r.URL.Query().Get("sort_by")
	if sortBy == "" {
		sortBy = "slope"
	}

	// Validate sortBy to prevent SQL injection and unexpected behavior
	validSortFields := map[string]bool{
		"sentiment":        true,
		"slope":            true,
		"neg_interactions": true,
		"name":             true,
	}
	if !validSortFields[sortBy] {
		sortBy = "slope" // default to valid field
	}

	// Parse sort direction (ASC or DESC, default DESC)
	sortDir := r.URL.Query().Get("sort_dir")
	if sortDir != "ASC" && sortDir != "DESC" {
		sortDir = "ASC"
	}

	page := 1
	if p := r.URL.Query().Get("page"); p != "" {
		if parsed, err := strconv.Atoi(p); err == nil && parsed > 0 {
			page = parsed
		}
	}

	pageSize := 50
	if ps := r.URL.Query().Get("page_size"); ps != "" {
		if parsed, err := strconv.Atoi(ps); err == nil && parsed > 0 && parsed <= 100 {
			pageSize = parsed
		}
	}

	offset := (page - 1) * pageSize

	// Get total count
	count, err := s.queries.CountAccountsWithSentiment(ctx, db.CountAccountsWithSentimentParams{
		Column1: int32(windowDays),
		Column2: sourceTypes,
		Column3: segment,
		Column4: riskCategory,
	})
	if err != nil {
		s.logQueryError("failed to count accounts", err, ErrSentimentAccountsCount)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to count accounts")
		return
	}

	// Get accounts
	accounts, err := s.queries.ListAccountsWithSentiment(ctx, db.ListAccountsWithSentimentParams{
		Column1:   int32(windowDays),
		Column2:   sourceTypes,
		Column3:   segment,
		DateTrunc: granularity,
		Column5:   sortBy,
		Limit:     int32(pageSize),
		Offset:    int32(offset),
		Column8:   riskCategory,
		Column9:   sortDir,
	})
	if err != nil {
		s.logQueryError("failed to get accounts", err, ErrSentimentAccounts)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get accounts")
		return
	}

	// Build response
	response := AccountsSentimentResponse{
		Accounts:   make([]AccountSentimentRow, len(accounts)),
		TotalCount: int(count),
		Page:       page,
		PageSize:   pageSize,
	}

	for i, acc := range accounts {
		var sparkline []float32
		if acc.SparklineData != nil {
			if arr, ok := acc.SparklineData.([]interface{}); ok {
				sparkline = make([]float32, len(arr))
				for j, v := range arr {
					if f, ok := v.(float64); ok {
						sparkline[j] = float32(f)
					}
				}
			}
		}

		// Convert pgtype.Numeric to float64
		var totalARR float64
		if acc.TotalArr.Valid {
			f, _ := acc.TotalArr.Float64Value()
			totalARR = f.Float64
		}

		response.Accounts[i] = AccountSentimentRow{
			CompanyID:             formatUUID(acc.CompanyID.Bytes),
			Name:                  acc.Name.String,
			Tier:                  acc.AccountRating.String, // Map account_rating -> tier
			CSMOwner:              acc.CsmOwner.String,
			TotalARR:              totalARR,
			AvgAccountSentiment:   acc.AvgAccountSentiment,
			AvgSupportSentiment:   acc.AvgSupportSentiment,
			AccountSlopePerWeek:   acc.AccountSlopePerWeek,
			Volatility:            acc.Volatility,
			NegInteractions:       int(acc.NegInteractions),
			LastActivity:          acc.LastActivity.Time.Format("2006-01-02T15:04:05Z"),
			PrimaryNegativeSource: acc.PrimaryNegativeSource.String,
			SparklineData:         sparkline,
			MaxSeverityScore:      acc.MaxSeverityScore,
			MaxSeverityLabel:      GetSeverityLabel(acc.MaxSeverityScore),
			MaxAffectStrength:     acc.MaxAffectStrength,
			MaxAffectLabel:        GetAffectLabel(acc.MaxAffectStrength),
			SentimentMin:          acc.SentimentMin,
			HighSeverityCount:     int(acc.HighSeverityCount),
			IsHighImpact:          IsHighImpact(acc.MaxSeverityScore, acc.MaxAffectStrength),
		}
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleGetAccountNegativeInteractions returns negative interactions for an account
//
//	@Summary		Get negative interactions for an account
//	@Description	Returns a list of negative sentiment interactions for a specific account
//	@Tags			sentiment
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id		path		string	true	"Account UUID"
//	@Param			window	query		int		false	"Time window in days (1-365)"	default(90)
//	@Param			limit	query		int		false	"Max results (1-50)"			default(10)
//	@Success		200		{object}	object{interactions=[]SentimentDriver}
//	@Failure		400		{object}	docs.ErrorResponse
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/sentiment/accounts/{id}/negative-interactions [get]
func (s *Server) handleGetAccountNegativeInteractions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse account ID
	accountIDStr := r.PathValue("id")
	if accountIDStr == "" {
		s.errorResponse(w, http.StatusBadRequest, "Account ID is required")
		return
	}
	accountID, err := parseUUID(accountIDStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid account ID")
		return
	}

	// Parse query parameters (reuse existing logic)
	windowDays := 90
	if w := r.URL.Query().Get("window"); w != "" {
		if parsed, err := strconv.Atoi(w); err == nil && parsed > 0 && parsed <= 365 {
			windowDays = parsed
		}
	}

	driversLimit := 10
	if dl := r.URL.Query().Get("limit"); dl != "" {
		if parsed, err := strconv.Atoi(dl); err == nil && parsed > 0 && parsed <= 50 {
			driversLimit = parsed
		}
	}

	// Reuse existing GetTopNegativeInteractions query
	topNeg, err := s.queries.GetTopNegativeInteractions(ctx, db.GetTopNegativeInteractionsParams{
		CompanyID: accountID,
		Column2:   pgtype.Text{String: strconv.Itoa(windowDays), Valid: true},
		Column3:   nil, // all sources
		Limit:     int32(driversLimit),
		Column5:   "",  // no contact email filter
		Column6:   nil, // no severity filter
		Column7:   nil, // no affect filter
	})
	if err != nil {
		s.logger.Error("failed to get negative interactions", "error", err, "errorId", ErrNegativeInteractions)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get negative interactions")
		return
	}

	// Convert to response format (reuse existing SentimentDriver)
	drivers := make([]SentimentDriver, len(topNeg))
	for i, neg := range topNeg {
		driver := SentimentDriver{
			InteractionID:    formatUUID(neg.InteractionID.Bytes),
			OccurredAt:       neg.OccurredAt.Time.Format("2006-01-02T15:04:05Z"),
			SourceType:       neg.SourceType,
			InteractionScore: neg.InteractionScore,
			ChunkID:          neg.ChunkID,
			Metadata:         decodeMetadataWithLog(s.logger, neg.Metadata, neg.InteractionID.Bytes),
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
		drivers[i] = driver
	}

	s.jsonResponse(w, http.StatusOK, map[string][]SentimentDriver{"interactions": drivers})
}

// decodeMetadataWithLog decodes JSONB metadata with error logging
func decodeMetadataWithLog(logger *slog.Logger, b []byte, interactionID [16]byte) map[string]interface{} {
	if len(b) == 0 {
		return nil
	}
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		// Log the error but continue - metadata is optional
		logger.Warn("failed to decode interaction metadata",
			"interaction_id", formatUUID(interactionID),
			"error", err)
		return nil
	}
	return m
}

// SentimentConfigResponse contains the complete sentiment configuration
type SentimentConfigResponse struct {
	SourceWeights              []SourceWeight              `json:"source_weights"`
	RecencyWeighting           RecencyWeightConfig         `json:"recency_weighting"`
	InteractionLabelThresholds []InteractionLabelThreshold `json:"interaction_label_thresholds"`
	AccountRiskThresholds      []AccountRiskThreshold      `json:"account_risk_thresholds"`
	Description                string                      `json:"description"`
}

// handleGetSentimentSourceWeights returns the source type weights used for sentiment aggregation
//
//	@Summary		Get sentiment configuration
//	@Description	Returns the sentiment configuration including source weights, recency weighting, and threshold definitions
//	@Tags			sentiment
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{object}	SentimentConfigResponse
//	@Failure		401	{object}	docs.ErrorResponse
//	@Router			/sentiment/source-weights [get]
func (s *Server) handleGetSentimentSourceWeights(w http.ResponseWriter, r *http.Request) {
	response := SentimentConfigResponse{
		SourceWeights:              SentimentSourceWeights,
		RecencyWeighting:           GetRecencyWeightConfig(),
		InteractionLabelThresholds: InteractionLabelThresholds,
		AccountRiskThresholds:      AccountRiskThresholds,
		Description: `Sentiment Configuration

DUAL SENTIMENT SYSTEM:
Sentiment is separated into two categories:

1. Account Sentiment: Aggregated from Gong calls, Gmail emails, Activity logs, and
   Calendar events. This reflects overall relationship health and is used for risk
   categorization.

2. Support Sentiment: Aggregated exclusively from Zendesk ticket comments. This
   reflects customer support experience quality.

ACCOUNT SENTIMENT WEIGHTS:
- Gong calls (2.0): Highest signal - direct customer voice with tone and emotion
- Gmail emails (1.0): Medium signal - may include automated or transactional content
- Activity logs (1.0): Medium signal - internal summaries and notes
- Calendar events (0.5): Lowest signal - mostly metadata, limited sentiment content

SUPPORT SENTIMENT WEIGHTS:
- Zendesk comments (1.0): Support tickets - customer-initiated support requests

RECENCY WEIGHTING:
More recent interactions are weighted more heavily using exponential decay:
  weight = exp(-0.02 * days_ago)
This gives ~55% weight at 30 days and ~17% weight at 90 days. Combined with source
weights, the final weight is: combined_weight = source_weight * recency_weight.

RISK CATEGORIES:
Risk categories (critical/at_risk/neutral/healthy) use ONLY Account Sentiment, not
Support Sentiment. This ensures support volume doesn't artificially inflate risk,
while still providing visibility into support experience separately.`,
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleGetPortfolioNegativeInteractions returns top negative interactions across ALL companies
//
//	@Summary		Get portfolio negative interactions
//	@Description	Returns top negative sentiment interactions across all companies in the portfolio
//	@Tags			sentiment
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			interval		query		string	false	"Time window (e.g., '24 hours', '7 days', '30 days')"	default(7 days)
//	@Param			source_types	query		string	false	"Comma-separated source types to filter"
//	@Param			limit			query		int		false	"Max results (1-100)"	default(30)
//	@Success		200				{object}	object{interactions=[]object}
//	@Failure		401				{object}	docs.ErrorResponse
//	@Failure		500				{object}	docs.ErrorResponse
//	@Router			/sentiment/portfolio/negative-interactions [get]
func (s *Server) handleGetPortfolioNegativeInteractions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse interval parameter (default 7 days)
	intervalStr := r.URL.Query().Get("interval")
	if intervalStr == "" {
		intervalStr = "7 days" // default
	}

	// Parse interval into pgtype.Interval
	// PostgreSQL interval format: "1 day", "24 hours", etc.
	interval := pgtype.Interval{}
	// Try to parse simple interval strings
	daysRegex := regexp.MustCompile(`(\d+)\s*days?`)
	hoursRegex := regexp.MustCompile(`(\d+)\s*hours?`)

	if daysRegex.MatchString(intervalStr) {
		matches := daysRegex.FindStringSubmatch(intervalStr)
		if len(matches) > 1 {
			if days, err := strconv.Atoi(matches[1]); err == nil {
				interval.Days = int32(days)
				interval.Valid = true
			}
		}
	} else if hoursRegex.MatchString(intervalStr) {
		matches := hoursRegex.FindStringSubmatch(intervalStr)
		if len(matches) > 1 {
			if hours, err := strconv.Atoi(matches[1]); err == nil {
				interval.Microseconds = int64(hours * 60 * 60 * 1000000) // Convert hours to microseconds
				interval.Valid = true
			}
		}
	}

	if !interval.Valid {
		// Fallback to default if parsing fails
		interval.Days = 7
		interval.Valid = true
	}

	// Parse source_types parameter
	var sourceTypes []string
	if st := r.URL.Query().Get("source_types"); st != "" {
		sourceTypes = strings.Split(st, ",")
	}

	// Parse limit parameter (default 30, max 100)
	limit := 30
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}

	// Call the query
	interactions, err := s.queries.GetPortfolioNegativeInteractions(ctx, db.GetPortfolioNegativeInteractionsParams{
		Column1: interval,
		Column2: sourceTypes,
		Limit:   int32(limit),
	})
	if err != nil {
		s.logQueryError("failed to get portfolio negative interactions", err, ErrNegativeInteractions)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get negative interactions")
		return
	}

	// Convert to response format (reuse SentimentDriver with added company info)
	type PortfolioSentimentDriver struct {
		SentimentDriver
		CompanyID   string `json:"company_id"`
		CompanyName string `json:"company_name"`
	}

	drivers := make([]PortfolioSentimentDriver, len(interactions))
	for i, row := range interactions {
		driver := PortfolioSentimentDriver{
			SentimentDriver: SentimentDriver{
				InteractionID:    formatUUID(row.InteractionID.Bytes),
				OccurredAt:       row.OccurredAt.Time.Format("2006-01-02T15:04:05Z"),
				SourceType:       row.SourceType,
				InteractionScore: row.InteractionScore,
				ChunkID:          row.ChunkID,
				Metadata:         decodeMetadataWithLog(s.logger, row.Metadata, row.InteractionID.Bytes),
			},
			CompanyID:   formatUUID(row.CompanyID.Bytes),
			CompanyName: row.CompanyName.String,
		}

		if row.SourceRecordID.Valid {
			srcID := formatUUID(row.SourceRecordID.Bytes)
			driver.SourceRecordID = &srcID
		}
		if row.Quote.Valid {
			driver.Quote = row.Quote.String
		}
		if row.QuoteStart.Valid {
			qs := int(row.QuoteStart.Int32)
			driver.QuoteStart = &qs
		}
		if row.QuoteEnd.Valid {
			qe := int(row.QuoteEnd.Int32)
			driver.QuoteEnd = &qe
		}
		if row.StartMs.Valid {
			sm := int(row.StartMs.Int64)
			driver.StartMs = &sm
		}
		if row.EndMs.Valid {
			em := int(row.EndMs.Int64)
			driver.EndMs = &em
		}
		// V4 fields
		if row.SeverityScore.Valid {
			ss := row.SeverityScore.Float32
			driver.SeverityScore = &ss
		}
		if row.SeverityLabel.Valid {
			driver.SeverityLabel = &row.SeverityLabel.String
		}
		if row.AffectStrength.Valid {
			as := row.AffectStrength.Float32
			driver.AffectStrength = &as
		}
		if row.AffectLabel.Valid {
			driver.AffectLabel = &row.AffectLabel.String
		}
		// Zendesk-specific context
		if row.TicketSubject.Valid {
			driver.TicketSubject = &row.TicketSubject.String
		}
		// CommentSnippet is already a string from COALESCE in SQL
		if row.CommentSnippet != "" {
			snippet := row.CommentSnippet
			driver.CommentSnippet = &snippet
		}
		if row.ZendeskTicketID.Valid {
			driver.ZendeskTicketID = &row.ZendeskTicketID.String
		}

		drivers[i] = driver
	}

	s.jsonResponse(w, http.StatusOK, map[string][]PortfolioSentimentDriver{"interactions": drivers})
}

// ChurnRiskInteraction represents a single churn risk interaction for API responses
type ChurnRiskInteraction struct {
	InteractionID        string                 `json:"interaction_id"`
	OccurredAt           string                 `json:"occurred_at"`
	SourceType           string                 `json:"source_type"`
	SourceRecordID       *string                `json:"source_record_id,omitempty"`
	ChunkID              int64                  `json:"chunk_id"`
	Quote                string                 `json:"quote,omitempty"`
	StartMs              *int                   `json:"start_ms,omitempty"`
	EndMs                *int                   `json:"end_ms,omitempty"`
	Metadata             map[string]interface{} `json:"metadata,omitempty"`
	ChurnRiskScore       float32                `json:"churn_risk_score"`
	ChurnRiskLabel       string                 `json:"churn_risk_label"`
	ChurnRiskConfidence  float32                `json:"churn_risk_confidence"`
	ChurnSignals         []string               `json:"churn_signals"`
	CompetitorsMentioned []string               `json:"competitors_mentioned"`
	ChurnEvidenceQuote   string                 `json:"churn_evidence_quote,omitempty"`
	CompanyID            string                 `json:"company_id"`
	CompanyName          string                 `json:"company_name"`
}

// handleGetPortfolioChurnRiskInteractions returns top churn risk interactions across ALL companies
//
//	@Summary		Get portfolio churn risk interactions
//	@Description	Returns top churn risk interactions across all companies in the portfolio
//	@Tags			sentiment
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			min_score		query		number	false	"Minimum churn risk score (0.0-1.0)"					default(0.8)
//	@Param			interval		query		string	false	"Time window (e.g., '24 hours', '7 days', '30 days')"	default(7 days)
//	@Param			source_types	query		string	false	"Comma-separated source types to filter"
//	@Param			limit			query		int		false	"Max results (1-100)"	default(30)
//	@Success		200				{object}	object{interactions=[]ChurnRiskInteraction}
//	@Failure		401				{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		500				{object}	docs.ErrorResponse	"Failed to get churn risk interactions"
//	@Router			/sentiment/portfolio/churn-risk-interactions [get]
func (s *Server) handleGetPortfolioChurnRiskInteractions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse min_score parameter (default 0.8 = critical)
	minScore := float32(0.8)
	if ms := r.URL.Query().Get("min_score"); ms != "" {
		if parsed, err := strconv.ParseFloat(ms, 32); err == nil && parsed >= 0 && parsed <= 1 {
			minScore = float32(parsed)
		}
	}

	// Parse interval parameter (default 7 days)
	intervalStr := r.URL.Query().Get("interval")
	if intervalStr == "" {
		intervalStr = "7 days"
	}

	// Parse interval into pgtype.Interval
	interval := pgtype.Interval{}
	daysRegex := regexp.MustCompile(`(\d+)\s*days?`)
	hoursRegex := regexp.MustCompile(`(\d+)\s*hours?`)

	if daysRegex.MatchString(intervalStr) {
		matches := daysRegex.FindStringSubmatch(intervalStr)
		if len(matches) > 1 {
			if days, err := strconv.Atoi(matches[1]); err == nil {
				interval.Days = int32(days)
				interval.Valid = true
			}
		}
	} else if hoursRegex.MatchString(intervalStr) {
		matches := hoursRegex.FindStringSubmatch(intervalStr)
		if len(matches) > 1 {
			if hours, err := strconv.Atoi(matches[1]); err == nil {
				interval.Microseconds = int64(hours * 60 * 60 * 1000000)
				interval.Valid = true
			}
		}
	}

	if !interval.Valid {
		interval.Days = 7
		interval.Valid = true
	}

	// Parse source_types parameter (defaults to gong_call, gmail_email in SQL)
	var sourceTypes []string
	if st := r.URL.Query().Get("source_types"); st != "" {
		sourceTypes = strings.Split(st, ",")
	}

	// Parse limit parameter (default 30, max 100)
	limit := 30
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}

	// Call the query
	interactions, err := s.queries.GetPortfolioChurnRiskInteractions(ctx, db.GetPortfolioChurnRiskInteractionsParams{
		MinScore:     pgtype.Float4{Float32: minScore, Valid: true},
		TimeInterval: interval,
		SourceTypes:  sourceTypes,
		ResultLimit:  int32(limit),
	})
	if err != nil {
		s.logQueryError("failed to get portfolio churn risk interactions", err, ErrChurnRiskInteractions)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get churn risk interactions")
		return
	}

	// Convert to response format
	results := make([]ChurnRiskInteraction, len(interactions))
	for i, row := range interactions {
		result := ChurnRiskInteraction{
			InteractionID:        formatUUID(row.InteractionID.Bytes),
			OccurredAt:           row.OccurredAt.Time.Format("2006-01-02T15:04:05Z"),
			SourceType:           row.SourceType,
			ChunkID:              row.ChunkID,
			ChurnRiskScore:       row.ChurnRiskScore,
			ChurnRiskConfidence:  row.ChurnRiskConfidence,
			ChurnSignals:         row.ChurnSignals,
			CompetitorsMentioned: row.CompetitorsMentioned,
			ChurnEvidenceQuote:   row.ChurnEvidenceQuote,
			CompanyID:            formatUUID(row.CompanyID.Bytes),
			Metadata:             decodeMetadataWithLog(s.logger, row.Metadata, row.InteractionID.Bytes),
		}

		if row.ChurnRiskLabel.Valid {
			result.ChurnRiskLabel = row.ChurnRiskLabel.String
		}
		if row.SourceRecordID.Valid {
			srcID := formatUUID(row.SourceRecordID.Bytes)
			result.SourceRecordID = &srcID
		}
		if row.Quote.Valid {
			result.Quote = row.Quote.String
		}
		if row.StartMs.Valid {
			sm := int(row.StartMs.Int64)
			result.StartMs = &sm
		}
		if row.EndMs.Valid {
			em := int(row.EndMs.Int64)
			result.EndMs = &em
		}
		if row.CompanyName.Valid {
			result.CompanyName = row.CompanyName.String
		}

		// Ensure slices are not nil for JSON encoding
		if result.ChurnSignals == nil {
			result.ChurnSignals = []string{}
		}
		if result.CompetitorsMentioned == nil {
			result.CompetitorsMentioned = []string{}
		}

		results[i] = result
	}

	s.jsonResponse(w, http.StatusOK, map[string][]ChurnRiskInteraction{"interactions": results})
}

// handleSetChurnFalsePositive marks an interaction's churn risk signal as a false positive
//
//	@Summary		Mark churn risk as false positive
//	@Description	Marks (or unmarks) an interaction's churn risk classification as a false positive
//	@Tags			sentiment
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string										true	"Interaction ID (UUID)"
//	@Param			request	body		object{is_false_positive=boolean}			true	"False positive flag"
//	@Success		200		{object}	object{success=boolean}
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid interaction ID or request body"
//	@Failure		401		{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		500		{object}	docs.ErrorResponse	"Failed to update interaction"
//	@Router			/interactions/{id}/churn-false-positive [patch]
func (s *Server) handleSetChurnFalsePositive(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get interaction ID from path
	interactionIDStr := r.PathValue("id")
	interactionID, err := uuid.Parse(interactionIDStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid interaction ID")
		return
	}

	// Parse request body
	var req struct {
		IsFalsePositive bool `json:"is_false_positive"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Update the interaction
	err = s.queries.SetInteractionChurnFalsePositive(ctx, db.SetInteractionChurnFalsePositiveParams{
		InteractionID:   pgtype.UUID{Bytes: interactionID, Valid: true},
		IsFalsePositive: req.IsFalsePositive,
	})
	if err != nil {
		s.logger.Error("failed to set churn false positive", "error", err, "interactionID", interactionID)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update interaction")
		return
	}

	s.jsonResponse(w, http.StatusOK, map[string]bool{"success": true})
}

// handleSetSentimentFalsePositive marks an interaction's sentiment classification as a false positive
//
//	@Summary		Mark sentiment as false positive
//	@Description	Marks (or unmarks) an interaction's sentiment classification as a false positive
//	@Tags			sentiment
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string										true	"Interaction ID (UUID)"
//	@Param			request	body		object{is_false_positive=boolean}			true	"False positive flag"
//	@Success		200		{object}	object{success=boolean}
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid interaction ID or request body"
//	@Failure		401		{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		500		{object}	docs.ErrorResponse	"Failed to update interaction"
//	@Router			/interactions/{id}/sentiment-false-positive [patch]
func (s *Server) handleSetSentimentFalsePositive(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get interaction ID from path
	interactionIDStr := r.PathValue("id")
	interactionID, err := uuid.Parse(interactionIDStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid interaction ID")
		return
	}

	// Parse request body
	var req struct {
		IsFalsePositive bool `json:"is_false_positive"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Update the interaction
	err = s.queries.SetInteractionSentimentFalsePositive(ctx, db.SetInteractionSentimentFalsePositiveParams{
		InteractionID:   pgtype.UUID{Bytes: interactionID, Valid: true},
		IsFalsePositive: req.IsFalsePositive,
	})
	if err != nil {
		s.logger.Error("failed to set sentiment false positive", "error", err, "interactionID", interactionID)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to update interaction")
		return
	}

	s.jsonResponse(w, http.StatusOK, map[string]bool{"success": true})
}
