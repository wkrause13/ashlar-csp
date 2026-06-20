package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// RenewalListItem represents a single renewal item in the list
type RenewalListItem struct {
	ID                          string  `json:"id"`
	SourceID                    string  `json:"sourceId"`
	Name                        string  `json:"name"`
	CsmOwner                    *string `json:"csmOwner"`
	CsmHealthScore              *int    `json:"csmHealthScore"`
	CsmRenewalNotes             *string `json:"csmRenewalNotes"`
	CsmRenewalNotesUpdatedAt    *string `json:"csmRenewalNotesUpdatedAt"`
	CsmChurnExpected            *string `json:"csmChurnExpected"`
	CsmExpansionExpected        *bool   `json:"csmExpansionExpected"`
	CsmCommercialResponsibility *string `json:"csmCommercialResponsibility"`
	NextRenewalDate             string  `json:"nextRenewalDate"`
	DaysUntilRenewal            int     `json:"daysUntilRenewal"`
	ClosedWonArr                float64 `json:"closedWonArr"`
	IsExCustomer                bool    `json:"isExCustomer"`
}

// RenewalListResponse is the paginated response for the renewals list
type RenewalListResponse struct {
	Renewals []RenewalListItem `json:"renewals"`
	Total    int64             `json:"total"`
	Limit    int               `json:"limit"`
	Offset   int               `json:"offset"`
}

// RenewalsFilterOptionsResponse provides filter options for the renewals page
type RenewalsFilterOptionsResponse struct {
	CsmOwners []string `json:"csmOwners"`
}

// handleListRenewals returns a paginated list of accounts with renewals
//
//	@Summary		List upcoming renewals
//	@Description	Returns a paginated list of accounts with renewal dates (past-due and upcoming), including current customers and churned (Ex-Customer) accounts so the timeline can look backwards. Supports optional CSM, health score, date range, and search filters.
//	@Tags			renewals
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			limit				query		int		false	"Page size (1-1000)"		default(25)
//	@Param			offset				query		int		false	"Offset for pagination"		default(0)
//	@Param			csm_owner			query		string	false	"Filter by CSM owner name"
//	@Param			health_score_min	query		int		false	"Minimum health score (0-100)"
//	@Param			health_score_max	query		int		false	"Maximum health score (0-100)"
//	@Param			date_from			query		string	false	"Filter renewals from date (YYYY-MM-DD)"
//	@Param			date_to				query		string	false	"Filter renewals to date (YYYY-MM-DD)"
//	@Param			search				query		string	false	"Search by account name"
//	@Success		200					{object}	RenewalListResponse
//	@Failure		401					{object}	docs.ErrorResponse
//	@Failure		500					{object}	docs.ErrorResponse
//	@Router			/renewals [get]
func (s *Server) handleListRenewals(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse pagination parameters
	limit := 25
	offset := 0

	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 1000 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	// Check if any filters are applied
	csmOwner := r.URL.Query().Get("csm_owner")
	healthScoreMinStr := r.URL.Query().Get("health_score_min")
	healthScoreMaxStr := r.URL.Query().Get("health_score_max")
	dateFromStr := r.URL.Query().Get("date_from")
	dateToStr := r.URL.Query().Get("date_to")
	search := r.URL.Query().Get("search")

	hasFilters := csmOwner != "" || healthScoreMinStr != "" || healthScoreMaxStr != "" ||
		dateFromStr != "" || dateToStr != "" || search != ""

	var renewals []RenewalListItem
	var total int64

	if hasFilters {
		// Build filter params
		filterParams := db.ListRenewalsFilteredParams{
			LimitVal:  int32(limit),
			OffsetVal: int32(offset),
		}
		countParams := db.CountRenewalsFilteredParams{}

		// CSM owner filter
		if csmOwner != "" {
			filterParams.CsmOwner = pgtype.Text{String: csmOwner, Valid: true}
			countParams.CsmOwner = pgtype.Text{String: csmOwner, Valid: true}
		}

		// Health score filters
		if healthScoreMinStr != "" {
			if val, err := strconv.Atoi(healthScoreMinStr); err == nil {
				filterParams.HealthScoreMin = pgtype.Int4{Int32: int32(val), Valid: true}
				countParams.HealthScoreMin = pgtype.Int4{Int32: int32(val), Valid: true}
			}
		}
		if healthScoreMaxStr != "" {
			if val, err := strconv.Atoi(healthScoreMaxStr); err == nil {
				filterParams.HealthScoreMax = pgtype.Int4{Int32: int32(val), Valid: true}
				countParams.HealthScoreMax = pgtype.Int4{Int32: int32(val), Valid: true}
			}
		}

		// Date range filters
		if dateFromStr != "" {
			if t, err := time.Parse("2006-01-02", dateFromStr); err == nil {
				filterParams.DateFrom = pgtype.Date{Time: t, Valid: true}
				countParams.DateFrom = pgtype.Date{Time: t, Valid: true}
			}
		}
		if dateToStr != "" {
			if t, err := time.Parse("2006-01-02", dateToStr); err == nil {
				filterParams.DateTo = pgtype.Date{Time: t, Valid: true}
				countParams.DateTo = pgtype.Date{Time: t, Valid: true}
			}
		}

		// Search filter
		if search != "" {
			filterParams.Search = pgtype.Text{String: search, Valid: true}
			countParams.Search = pgtype.Text{String: search, Valid: true}
		}

		// Execute filtered queries
		rows, err := s.queries.ListRenewalsFiltered(ctx, filterParams)
		if err != nil {
			s.logger.Error("failed to list filtered renewals", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to list renewals")
			return
		}

		total, _ = s.queries.CountRenewalsFiltered(ctx, countParams)

		// Convert to response format
		renewals = make([]RenewalListItem, 0, len(rows))
		for _, row := range rows {
			renewals = append(renewals, convertFilteredRenewalRow(row))
		}
	} else {
		// No filters - use simple query
		params := db.ListRenewalsParams{
			LimitVal:  int32(limit),
			OffsetVal: int32(offset),
		}

		rows, err := s.queries.ListRenewals(ctx, params)
		if err != nil {
			s.logger.Error("failed to list renewals", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "Failed to list renewals")
			return
		}

		total, _ = s.queries.CountRenewals(ctx)

		// Convert to response format
		renewals = make([]RenewalListItem, 0, len(rows))
		for _, row := range rows {
			renewals = append(renewals, convertRenewalRow(row))
		}
	}

	response := RenewalListResponse{
		Renewals: renewals,
		Total:    total,
		Limit:    limit,
		Offset:   offset,
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// handleGetRenewalFilterOptions returns filter options for the renewals page
//
//	@Summary		Get renewal filter options
//	@Description	Returns available filter options for the renewals page, including CSM owners for current customers and churned (Ex-Customer) accounts with renewals.
//	@Tags			renewals
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{object}	RenewalsFilterOptionsResponse
//	@Failure		401	{object}	docs.ErrorResponse
//	@Failure		500	{object}	docs.ErrorResponse
//	@Router			/renewals/filter-options [get]
func (s *Server) handleGetRenewalFilterOptions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get CSM owners from the database
	csmOwnersRaw, err := s.queries.GetRenewalsFilterOptions(ctx)
	if err != nil {
		s.logger.Error("failed to get renewal filter options", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get filter options")
		return
	}

	// Parse the JSON array from the query result
	var csmOwners []string
	if csmOwnersRaw != nil {
		// The result is already a JSON array, we need to unmarshal it
		jsonBytes, err := json.Marshal(csmOwnersRaw)
		if err == nil {
			json.Unmarshal(jsonBytes, &csmOwners)
		}
	}
	if csmOwners == nil {
		csmOwners = []string{}
	}

	response := RenewalsFilterOptionsResponse{
		CsmOwners: csmOwners,
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// Helper functions to convert database rows to API response types

func convertRenewalRow(row db.ListRenewalsRow) RenewalListItem {
	item := RenewalListItem{
		ID:               formatUUID(row.ID.Bytes),
		SourceID:         row.SourceID,
		DaysUntilRenewal: int(row.DaysUntilRenewal),
		ClosedWonArr:     numericToFloat64(row.ClosedWonArr),
		IsExCustomer:     row.IsExCustomer,
	}

	if row.Name.Valid {
		item.Name = row.Name.String
	}

	if row.CsmOwner.Valid {
		item.CsmOwner = &row.CsmOwner.String
	}

	if row.CsmHealthScore.Valid {
		score := int(row.CsmHealthScore.Int32)
		item.CsmHealthScore = &score
	}

	if row.CsmRenewalNotes.Valid {
		item.CsmRenewalNotes = &row.CsmRenewalNotes.String
	}

	if row.CsmRenewalNotesUpdatedAt.Valid {
		ts := row.CsmRenewalNotesUpdatedAt.Time.Format(time.RFC3339)
		item.CsmRenewalNotesUpdatedAt = &ts
	}

	if row.CsmChurnExpected.Valid {
		item.CsmChurnExpected = &row.CsmChurnExpected.String
	}

	if row.CsmExpansionExpected.Valid {
		item.CsmExpansionExpected = &row.CsmExpansionExpected.Bool
	}

	if row.CsmCommercialResponsibility.Valid {
		item.CsmCommercialResponsibility = &row.CsmCommercialResponsibility.String
	}

	if row.NextRenewalDate.Valid {
		item.NextRenewalDate = row.NextRenewalDate.Time.Format("2006-01-02")
	}

	return item
}

func convertFilteredRenewalRow(row db.ListRenewalsFilteredRow) RenewalListItem {
	item := RenewalListItem{
		ID:               formatUUID(row.ID.Bytes),
		SourceID:         row.SourceID,
		DaysUntilRenewal: int(row.DaysUntilRenewal),
		ClosedWonArr:     numericToFloat64(row.ClosedWonArr),
		IsExCustomer:     row.IsExCustomer,
	}

	if row.Name.Valid {
		item.Name = row.Name.String
	}

	if row.CsmOwner.Valid {
		item.CsmOwner = &row.CsmOwner.String
	}

	if row.CsmHealthScore.Valid {
		score := int(row.CsmHealthScore.Int32)
		item.CsmHealthScore = &score
	}

	if row.CsmRenewalNotes.Valid {
		item.CsmRenewalNotes = &row.CsmRenewalNotes.String
	}

	if row.CsmRenewalNotesUpdatedAt.Valid {
		ts := row.CsmRenewalNotesUpdatedAt.Time.Format(time.RFC3339)
		item.CsmRenewalNotesUpdatedAt = &ts
	}

	if row.CsmChurnExpected.Valid {
		item.CsmChurnExpected = &row.CsmChurnExpected.String
	}

	if row.CsmExpansionExpected.Valid {
		item.CsmExpansionExpected = &row.CsmExpansionExpected.Bool
	}

	if row.CsmCommercialResponsibility.Valid {
		item.CsmCommercialResponsibility = &row.CsmCommercialResponsibility.String
	}

	if row.NextRenewalDate.Valid {
		item.NextRenewalDate = row.NextRenewalDate.Time.Format("2006-01-02")
	}

	return item
}
