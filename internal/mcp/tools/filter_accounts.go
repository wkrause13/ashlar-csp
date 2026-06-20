package tools

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// FilterAccountsQuerier defines the database interface for filter accounts
type FilterAccountsQuerier interface {
	FilterAccountsForInsights(ctx context.Context, params db.FilterAccountsForInsightsParams) ([]db.FilterAccountsForInsightsRow, error)
	FilterAccountsForInsightsWithScope(ctx context.Context, params db.FilterAccountsForInsightsWithScopeParams) ([]db.FilterAccountsForInsightsWithScopeRow, error)
}

// FilterAccountsHandler handles the filter_accounts MCP tool
type FilterAccountsHandler struct {
	queries FilterAccountsQuerier
	logger  *slog.Logger
	// Session context
	userID     string
	userName   string
	accountIDs []string // Scope filter
}

// NewFilterAccountsHandler creates a new handler for filter accounts
func NewFilterAccountsHandler(queries FilterAccountsQuerier, logger *slog.Logger) *FilterAccountsHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &FilterAccountsHandler{
		queries: queries,
		logger:  logger,
	}
}

// SetUserContext sets the authenticated user for "my accounts" queries
func (h *FilterAccountsHandler) SetUserContext(userID, userName string) {
	h.userID = userID
	h.userName = userName
}

// SetScope sets account scope for filtered queries
func (h *FilterAccountsHandler) SetScope(accountIDs []string) {
	h.accountIDs = accountIDs
}

// Execute runs the filter_accounts tool
func (h *FilterAccountsHandler) Execute(ctx context.Context, input *FilterAccountsInput) (*ToolResult, error) {
	start := time.Now()

	if input == nil {
		input = &FilterAccountsInput{}
	}

	h.logger.Info("executing filter_accounts", "input", input)

	// Parse health statuses (accepts both string and []string from LLM)
	healthStatuses := ParseHealthStatusAny(input.HealthStatus)
	if err := validateHealthStatuses(healthStatuses); err != nil {
		return NewToolError(err.Error()), nil
	}

	// Parse ARR filters
	var arrMin, arrMax pgtype.Numeric
	if input.ARRMin != nil {
		var err error
		arrMin, err = numericFromFloat(*input.ARRMin)
		if err != nil {
			return NewToolError(fmt.Sprintf("Invalid arr_min value: %v", err)), nil
		}
	}
	if input.ARRMax != nil {
		var err error
		arrMax, err = numericFromFloat(*input.ARRMax)
		if err != nil {
			return NewToolError(fmt.Sprintf("Invalid arr_max value: %v", err)), nil
		}
	}

	// Parse time filters
	var renewalDays, inactiveDays pgtype.Int4
	var renewalStart, renewalEnd pgtype.Date
	if input.RenewalDays != nil {
		renewalDays = pgtype.Int4{Int32: int32(*input.RenewalDays), Valid: true}
	}
	if input.InactiveDays != nil {
		inactiveDays = pgtype.Int4{Int32: int32(*input.InactiveDays), Valid: true}
	}
	if input.RenewalStart != "" {
		if t, err := time.Parse("2006-01-02", input.RenewalStart); err == nil {
			renewalStart = pgtype.Date{Time: t, Valid: true}
		}
	}
	if input.RenewalEnd != "" {
		if t, err := time.Parse("2006-01-02", input.RenewalEnd); err == nil {
			renewalEnd = pgtype.Date{Time: t, Valid: true}
		}
	}

	// Parse ownership
	csmOwner := strings.TrimSpace(input.CSMOwner)
	if input.IsMyAccounts != nil && *input.IsMyAccounts {
		if h.userName == "" {
			return NewToolError("Cannot filter to my accounts because user context is unavailable"), nil
		}
		csmOwner = h.userName
	}

	// Parse region and territory
	region := normalizeRegion(input.Region)
	territory := strings.TrimSpace(input.Territory)
	unassignedOnly := input.UnassignedOnly != nil && *input.UnassignedOnly

	// Parse limit
	limit := DefaultLimit(input.Limit, 100)
	limit = MaxLimit(limit, 200)

	// Parse products filter
	products := input.Products

	// Parse opportunity filters
	oppStages := input.OpportunityStages
	var oppCloseStart, oppCloseEnd, oppTermStart, oppTermEnd pgtype.Date
	var oppArrMin, oppArrMax pgtype.Numeric
	oppName := strings.TrimSpace(input.OpportunityName)

	if input.OpportunityCloseStart != "" {
		if t, err := time.Parse("2006-01-02", input.OpportunityCloseStart); err == nil {
			oppCloseStart = pgtype.Date{Time: t, Valid: true}
		}
	}
	if input.OpportunityCloseEnd != "" {
		if t, err := time.Parse("2006-01-02", input.OpportunityCloseEnd); err == nil {
			oppCloseEnd = pgtype.Date{Time: t, Valid: true}
		}
	}
	if input.OpportunityTermStart != "" {
		if t, err := time.Parse("2006-01-02", input.OpportunityTermStart); err == nil {
			oppTermStart = pgtype.Date{Time: t, Valid: true}
		}
	}
	if input.OpportunityTermEnd != "" {
		if t, err := time.Parse("2006-01-02", input.OpportunityTermEnd); err == nil {
			oppTermEnd = pgtype.Date{Time: t, Valid: true}
		}
	}
	if input.OpportunityARRMin != nil {
		var err error
		oppArrMin, err = numericFromFloat(*input.OpportunityARRMin)
		if err != nil {
			return NewToolError(fmt.Sprintf("Invalid opportunity_arr_min value: %v", err)), nil
		}
	}
	if input.OpportunityARRMax != nil {
		var err error
		oppArrMax, err = numericFromFloat(*input.OpportunityARRMax)
		if err != nil {
			return NewToolError(fmt.Sprintf("Invalid opportunity_arr_max value: %v", err)), nil
		}
	}

	// Build match context for human-readable filter explanation
	matchContext := buildFilterMatchContext(input, csmOwner, region, territory, unassignedOnly, healthStatuses, products)

	// Create timeout context for database query
	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// Use input scope if provided (from agent tool call), otherwise fall back to handler-level scope
	accountIDs := h.accountIDs
	if len(input.ScopeAccountIDs) > 0 {
		accountIDs = input.ScopeAccountIDs
	}

	var accounts []AccountSummary
	var err error

	if len(accountIDs) > 0 {
		// Scoped query
		uuids, parseErr := parseUUIDSlice(accountIDs)
		if parseErr != nil {
			return NewToolError(fmt.Sprintf("Failed to resolve account scope: %v", parseErr)), nil
		}

		results, queryErr := h.queries.FilterAccountsForInsightsWithScope(queryCtx, db.FilterAccountsForInsightsWithScopeParams{
			AccountIds:     uuids,
			HealthStatuses: healthStatuses,
			ArrMin:         arrMin,
			ArrMax:         arrMax,
			RenewalDays:    renewalDays,
			RenewalStart:   renewalStart,
			RenewalEnd:     renewalEnd,
			InactiveDays:   inactiveDays,
			CsmOwner:       csmOwner,
			Region:         region,
			Territory:      territory,
			UnassignedOnly: unassignedOnly,
			Products:       products,
			OppStages:      oppStages,
			OppCloseStart:  oppCloseStart,
			OppCloseEnd:    oppCloseEnd,
			OppArrMin:      oppArrMin,
			OppArrMax:      oppArrMax,
			OppTermStart:   oppTermStart,
			OppTermEnd:     oppTermEnd,
			OppName:        oppName,
			Lim:            int32(limit),
		})
		err = queryErr
		if err == nil {
			accounts = convertFilterResultsWithScope(results, matchContext)
		}
	} else {
		// Unscoped query
		results, queryErr := h.queries.FilterAccountsForInsights(queryCtx, db.FilterAccountsForInsightsParams{
			HealthStatuses: healthStatuses,
			ArrMin:         arrMin,
			ArrMax:         arrMax,
			RenewalDays:    renewalDays,
			RenewalStart:   renewalStart,
			RenewalEnd:     renewalEnd,
			InactiveDays:   inactiveDays,
			CsmOwner:       csmOwner,
			Region:         region,
			Territory:      territory,
			UnassignedOnly: unassignedOnly,
			Products:       products,
			OppStages:      oppStages,
			OppCloseStart:  oppCloseStart,
			OppCloseEnd:    oppCloseEnd,
			OppArrMin:      oppArrMin,
			OppArrMax:      oppArrMax,
			OppTermStart:   oppTermStart,
			OppTermEnd:     oppTermEnd,
			OppName:        oppName,
			Lim:            int32(limit),
		})
		err = queryErr
		if err == nil {
			accounts = convertFilterResults(results, matchContext)
		}
	}

	if err != nil {
		h.logger.Error("failed to filter accounts", "error", err, "duration", time.Since(start))
		return NewToolError(fmt.Sprintf("Failed to filter accounts: %v", err)), nil
	}

	// Ensure accounts is never nil (JSON schema requires array, not null)
	if accounts == nil {
		accounts = []AccountSummary{}
	}

	output := &FilterAccountsOutput{
		Accounts:     accounts,
		TotalCount:   len(accounts),
		MatchContext: matchContext,
	}

	h.logger.Info("filter_accounts completed",
		"count", output.TotalCount,
		"duration", time.Since(start))

	return NewToolResult(output), nil
}

func convertFilterResults(rows []db.FilterAccountsForInsightsRow, matchContext string) []AccountSummary {
	accounts := make([]AccountSummary, 0, len(rows))
	for _, row := range rows {
		account := AccountSummary{
			ID:           uuidToString(row.ID),
			Name:         row.Name.String,
			ARR:          numericToFloat64(row.Arr),
			Health:       row.HealthStatus,
			MatchContext: matchContext,
		}
		if row.CsmOwner.Valid {
			account.CSMOwner = row.CsmOwner.String
		}
		if row.RenewalDate != nil {
			if rd, ok := row.RenewalDate.(time.Time); ok {
				account.RenewalDate = rd.Format("2006-01-02")
			}
		}
		if products := parseFamilyNames(row.FamilyNames); len(products) > 0 {
			account.ProductsOwned = products
		}
		accounts = append(accounts, account)
	}
	return accounts
}

func convertFilterResultsWithScope(rows []db.FilterAccountsForInsightsWithScopeRow, matchContext string) []AccountSummary {
	accounts := make([]AccountSummary, 0, len(rows))
	for _, row := range rows {
		account := AccountSummary{
			ID:           uuidToString(row.ID),
			Name:         row.Name.String,
			ARR:          numericToFloat64(row.Arr),
			Health:       row.HealthStatus,
			MatchContext: matchContext,
		}
		if row.CsmOwner.Valid {
			account.CSMOwner = row.CsmOwner.String
		}
		if row.RenewalDate != nil {
			if rd, ok := row.RenewalDate.(time.Time); ok {
				account.RenewalDate = rd.Format("2006-01-02")
			}
		}
		if products := parseFamilyNames(row.FamilyNames); len(products) > 0 {
			account.ProductsOwned = products
		}
		accounts = append(accounts, account)
	}
	return accounts
}

func validateHealthStatuses(statuses []string) error {
	allowed := map[string]bool{
		"at_risk":         true,
		"needs_attention": true,
		"healthy":         true,
	}
	for _, s := range statuses {
		if !allowed[s] {
			return fmt.Errorf("invalid health_status %q. Allowed values: at_risk, needs_attention, healthy", s)
		}
	}
	return nil
}

func normalizeRegion(input string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return ""
	}
	upper := strings.ToUpper(trimmed)
	switch upper {
	case "AMER", "AMERICAS", "AMERICA", "NORTH AMERICA", "NORTHAMERICA":
		return "AMER"
	case "EMEA", "EUROPE", "MIDDLE EAST", "AFRICA", "EUROPE/MIDDLE EAST/AFRICA":
		return "EMEA"
	case "APAC", "ASIA PACIFIC", "ASIA-PACIFIC", "ASIAPACIFIC", "ASIA":
		return "APAC"
	default:
		return upper
	}
}

func buildFilterMatchContext(input *FilterAccountsInput, csmOwner, region, territory string, unassignedOnly bool, healthStatuses []string, products []string) string {
	parts := []string{}

	if csmOwner != "" {
		parts = append(parts, fmt.Sprintf("Owned by %s", csmOwner))
	}
	if region != "" {
		parts = append(parts, fmt.Sprintf("Region: %s", region))
	}
	if territory != "" {
		parts = append(parts, fmt.Sprintf("Territory: %s", territory))
	}
	if unassignedOnly {
		parts = append(parts, "Unassigned")
	}

	if len(healthStatuses) == 1 {
		parts = append(parts, fmt.Sprintf("Health: %s", healthStatuses[0]))
	} else if len(healthStatuses) > 1 {
		parts = append(parts, fmt.Sprintf("Health: %s", strings.Join(healthStatuses, ", ")))
	}

	if len(products) == 1 {
		parts = append(parts, fmt.Sprintf("Product: %s", products[0]))
	} else if len(products) > 1 {
		parts = append(parts, fmt.Sprintf("Products: %s", strings.Join(products, ", ")))
	}

	if input.RenewalDays != nil {
		parts = append(parts, fmt.Sprintf("renewing in %d days", *input.RenewalDays))
	}
	if input.InactiveDays != nil {
		parts = append(parts, fmt.Sprintf("no activity for %d days", *input.InactiveDays))
	}

	if input.ARRMin != nil && input.ARRMax != nil {
		parts = append(parts, fmt.Sprintf("$%.0fK - $%.0fK ARR", *input.ARRMin/1000, *input.ARRMax/1000))
	} else if input.ARRMin != nil {
		parts = append(parts, fmt.Sprintf("≥ $%.0fK ARR", *input.ARRMin/1000))
	} else if input.ARRMax != nil {
		parts = append(parts, fmt.Sprintf("≤ $%.0fK ARR", *input.ARRMax/1000))
	}

	// Opportunity filter context
	if len(input.OpportunityStages) == 1 {
		parts = append(parts, fmt.Sprintf("Opp stage: %s", input.OpportunityStages[0]))
	} else if len(input.OpportunityStages) > 1 {
		parts = append(parts, fmt.Sprintf("Opp stages: %s", strings.Join(input.OpportunityStages, ", ")))
	}
	if input.OpportunityName != "" {
		parts = append(parts, fmt.Sprintf("Opp name: %s", input.OpportunityName))
	}
	if input.OpportunityCloseStart != "" || input.OpportunityCloseEnd != "" {
		if input.OpportunityCloseStart != "" && input.OpportunityCloseEnd != "" {
			parts = append(parts, fmt.Sprintf("Opp close: %s to %s", input.OpportunityCloseStart, input.OpportunityCloseEnd))
		} else if input.OpportunityCloseStart != "" {
			parts = append(parts, fmt.Sprintf("Opp close after: %s", input.OpportunityCloseStart))
		} else {
			parts = append(parts, fmt.Sprintf("Opp close before: %s", input.OpportunityCloseEnd))
		}
	}
	if input.OpportunityTermStart != "" || input.OpportunityTermEnd != "" {
		if input.OpportunityTermStart != "" && input.OpportunityTermEnd != "" {
			parts = append(parts, fmt.Sprintf("Opp term: %s to %s", input.OpportunityTermStart, input.OpportunityTermEnd))
		} else if input.OpportunityTermStart != "" {
			parts = append(parts, fmt.Sprintf("Opp term after: %s", input.OpportunityTermStart))
		} else {
			parts = append(parts, fmt.Sprintf("Opp term before: %s", input.OpportunityTermEnd))
		}
	}
	if input.OpportunityARRMin != nil && input.OpportunityARRMax != nil {
		parts = append(parts, fmt.Sprintf("Opp ARR: $%.0fK - $%.0fK", *input.OpportunityARRMin/1000, *input.OpportunityARRMax/1000))
	} else if input.OpportunityARRMin != nil {
		parts = append(parts, fmt.Sprintf("Opp ARR ≥ $%.0fK", *input.OpportunityARRMin/1000))
	} else if input.OpportunityARRMax != nil {
		parts = append(parts, fmt.Sprintf("Opp ARR ≤ $%.0fK", *input.OpportunityARRMax/1000))
	}

	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, ", ")
}

func numericFromFloat(f float64) (pgtype.Numeric, error) {
	var n pgtype.Numeric
	// Use string conversion since pgtype.Numeric.Scan doesn't support float64 directly
	str := strconv.FormatFloat(f, 'f', -1, 64)
	if err := n.Scan(str); err != nil {
		return pgtype.Numeric{}, fmt.Errorf("converting float to numeric: %w", err)
	}
	return n, nil
}

// parseFamilyNames extracts product family names from the DB result.
// The DB returns an interface{} that is typically []interface{} of strings.
func parseFamilyNames(familyNames interface{}) []string {
	if familyNames == nil {
		return nil
	}
	arr, ok := familyNames.([]interface{})
	if !ok {
		return nil
	}
	products := make([]string, 0, len(arr))
	for _, v := range arr {
		if s, ok := v.(string); ok && s != "" {
			products = append(products, s)
		}
	}
	return products
}

func uuidToString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", u.Bytes[0:4], u.Bytes[4:6], u.Bytes[6:8], u.Bytes[8:10], u.Bytes[10:16])
}
