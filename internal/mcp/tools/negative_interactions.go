package tools

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// NegativeInteractionsQuerier defines the database interface for negative interactions
type NegativeInteractionsQuerier interface {
	GetNegativeInteractionsForInsights(ctx context.Context, params db.GetNegativeInteractionsForInsightsParams) ([]db.GetNegativeInteractionsForInsightsRow, error)
}

// NegativeInteractionsHandler handles the get_negative_interactions MCP tool
type NegativeInteractionsHandler struct {
	queries NegativeInteractionsQuerier
	logger  *slog.Logger
	// Session context
	userID     string
	userName   string
	accountIDs []string // Scope filter
}

// NewNegativeInteractionsHandler creates a new handler for negative interactions
func NewNegativeInteractionsHandler(queries NegativeInteractionsQuerier, logger *slog.Logger) *NegativeInteractionsHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &NegativeInteractionsHandler{
		queries: queries,
		logger:  logger,
	}
}

// SetUserContext sets the authenticated user for "my accounts" queries
func (h *NegativeInteractionsHandler) SetUserContext(userID, userName string) {
	h.userID = userID
	h.userName = userName
}

// SetScope sets account scope for filtered queries
func (h *NegativeInteractionsHandler) SetScope(accountIDs []string) {
	h.accountIDs = accountIDs
}

// Execute runs the get_negative_interactions tool
func (h *NegativeInteractionsHandler) Execute(ctx context.Context, input *NegativeInteractionsInput) (*ToolResult, error) {
	start := time.Now()

	if input == nil {
		input = &NegativeInteractionsInput{}
	}

	h.logger.Info("executing get_negative_interactions", "input", input)

	// Parse days_ago (default 7)
	daysAgo := 7
	if input.DaysAgo != nil {
		daysAgo = *input.DaysAgo
	}
	daysAgoParam := pgtype.Int4{Int32: int32(daysAgo), Valid: true}

	// Parse limit (default 20, max 50)
	limit := DefaultLimit(input.Limit, 20)
	limit = MaxLimit(limit, 50)

	// Parse CSM owner for "my accounts"
	var csmOwner string
	if input.IsMyAccounts != nil && *input.IsMyAccounts {
		if h.userName == "" {
			return NewToolError("Cannot filter to my accounts because user context is unavailable"), nil
		}
		csmOwner = strings.TrimSpace(h.userName)
	}

	// Use input scope if provided (from agent tool call), otherwise fall back to handler-level scope
	scopeIDs := h.accountIDs
	if len(input.ScopeAccountIDs) > 0 {
		scopeIDs = input.ScopeAccountIDs
	}

	// Build account scope
	var accountIDs []pgtype.UUID
	if len(scopeIDs) > 0 {
		uuids, err := parseUUIDSlice(scopeIDs)
		if err != nil {
			return NewToolError(fmt.Sprintf("Failed to resolve account scope: %v", err)), nil
		}
		accountIDs = uuids
	}

	// Create timeout context for database query
	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	results, err := h.queries.GetNegativeInteractionsForInsights(queryCtx, db.GetNegativeInteractionsForInsightsParams{
		AccountIds: accountIDs,
		CsmOwner:   csmOwner,
		DaysAgo:    daysAgoParam,
		Lim:        int32(limit),
	})
	if err != nil {
		h.logger.Error("failed to get negative interactions", "error", err, "duration", time.Since(start))
		return NewToolError(fmt.Sprintf("Failed to retrieve negative interactions: %v", err)), nil
	}

	// Convert results
	interactions := make([]NegativeInteraction, 0, len(results))
	for _, r := range results {
		interaction := NegativeInteraction{
			InteractionID: uuidToString(r.InteractionID),
			CompanyID:     uuidToString(r.CompanyID),
			CompanyName:   r.CompanyName.String,
			SourceType:    formatSourceType(r.SourceType),
			Sentiment:     float64(r.Sentiment.Float32),
		}
		if r.SourceRecordID.Valid {
			interaction.SourceRecordID = uuidToString(r.SourceRecordID)
		}
		if r.ConversationKey.Valid {
			interaction.ConversationKey = r.ConversationKey.String
		}
		if r.HealthStatus.Valid {
			interaction.HealthStatus = r.HealthStatus.String
		}
		if r.Arr.Valid {
			interaction.ARR = numericToFloat64(r.Arr)
		}
		if r.Title.Valid && r.Title.String != "" {
			interaction.Title = r.Title.String
		}
		if r.Preview.Valid && r.Preview.String != "" {
			interaction.Preview = r.Preview.String
		}
		if r.OccurredAt.Valid {
			interaction.OccurredAt = r.OccurredAt.Time.Format("2006-01-02")
		}
		if r.SentimentSource.Valid && r.SentimentSource.String != "" {
			interaction.SentimentSource = r.SentimentSource.String
		}
		interactions = append(interactions, interaction)
	}

	// Ensure interactions is never nil (JSON schema requires array, not null)
	if interactions == nil {
		interactions = []NegativeInteraction{}
	}

	// Build time context
	timeContext := FormatTimeContext(daysAgo, input.StartDate, input.EndDate)

	output := &NegativeInteractionsOutput{
		Interactions: interactions,
		TotalCount:   len(interactions),
		TimeContext:  timeContext,
	}

	h.logger.Info("get_negative_interactions completed",
		"count", output.TotalCount,
		"time_context", timeContext,
		"duration", time.Since(start))

	return NewToolResult(output), nil
}

// formatSourceType converts source_type values to human-readable format
func formatSourceType(sourceType string) string {
	switch sourceType {
	case "gmail_email":
		return "email"
	case "gong_call":
		return "call"
	case "zendesk_comment":
		return "ticket"
	case "calendar_event":
		return "meeting"
	default:
		return sourceType
	}
}
