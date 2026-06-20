package api

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

func uuidFromPgtype(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	return uuid.UUID(u.Bytes).String()
}

// TerritoryUpcomingMeetingRow is the Contract 6 response row shape.
type TerritoryUpcomingMeetingRow struct {
	MeetingID         string   `json:"meetingId"`
	Subject           string   `json:"subject"`
	ActivityDate      string   `json:"activityDate"`
	AccountID         string   `json:"accountId,omitempty"`
	AccountName       string   `json:"accountName,omitempty"`
	MeetingType       string   `json:"meetingType,omitempty"`
	InternalAttendees []string `json:"internalAttendees,omitempty"`
	ExternalAttendees []string `json:"externalAttendees,omitempty"`
	PrepNotes         string   `json:"prepNotes,omitempty"`
}

// TerritoryUpcomingMeetingsResponse is the Contract 6 response.
type TerritoryUpcomingMeetingsResponse struct {
	WindowDays int                           `json:"windowDays"`
	Rows       []TerritoryUpcomingMeetingRow `json:"rows"`
}

var meetingLikeKeywords = []string{"meeting", "call", "review", "kickoff", "sync", "poc", "demo", "discovery", "alignment"}

func isMeetingLikeTitle(title string) bool {
	lower := strings.ToLower(title)
	for _, kw := range meetingLikeKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// inferMeetingType returns a short type label from the task title (Contract 6 meetingType).
func inferMeetingType(title string) string {
	lower := strings.ToLower(title)
	if strings.Contains(lower, "kickoff") {
		return "kickoff"
	}
	if strings.Contains(lower, "poc") || strings.Contains(lower, "proof of concept") {
		return "poc"
	}
	if strings.Contains(lower, "discovery") {
		return "discovery"
	}
	if strings.Contains(lower, "review") {
		return "review"
	}
	if strings.Contains(lower, "demo") {
		return "demo"
	}
	if strings.Contains(lower, "sync") {
		return "sync"
	}
	if strings.Contains(lower, "call") {
		return "call"
	}
	return "meeting"
}

// handleTerritoryUpcomingMeetings implements Contract 6: GET /api/account360/territory-upcoming-meetings.
// Returns tasks that look like meetings (title heuristic), due in the next N days, scoped to the owner's accounts (__my_accounts__).
//
//	@Summary		List upcoming territory meetings
//	@Description	Returns open tasks whose titles look like meetings (kickoff, demo, poc, review, sync, call, discovery, etc.), due in the next N days, scoped to the owner's accounts. Implements Contract 6.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			owner_email	query		string	false	"Owner email to scope by (admins only; defaults to session user)"
//	@Param			as_user		query		string	false	"Impersonate another owner by email (admins only)"
//	@Param			days		query		int		false	"Window in days (1-30)"	default(7)
//	@Success		200			{object}	TerritoryUpcomingMeetingsResponse	"Upcoming meetings with window"
//	@Failure		401			{object}	docs.ErrorResponse					"Authentication required"
//	@Failure		403			{object}	docs.ErrorResponse					"Impersonation requires admin access"
//	@Failure		405			{object}	docs.ErrorResponse					"Method not allowed"
//	@Failure		500			{object}	docs.ErrorResponse					"Failed to list tasks"
//	@Router			/account360/territory-upcoming-meetings [get]
func (s *Server) handleTerritoryUpcomingMeetings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.errorResponse(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ctx := r.Context()
	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "authentication required")
		return
	}

	q := r.URL.Query()
	ownerEmail, ownerErr := s.resolveAccount360OwnerEmail(user, q.Get("owner_email"), q.Get("as_user"))
	if ownerErr != nil {
		s.errorResponse(w, http.StatusForbidden, "impersonation requires admin access")
		return
	}
	days := 7
	if d := q.Get("days"); d != "" {
		if parsed, err := strconv.Atoi(d); err == nil && parsed > 0 && parsed <= 30 {
			days = parsed
		}
	}

	now := time.Now().UTC()
	windowEnd := now.AddDate(0, 0, days)

	params := db.ListTasksFilteredParams{
		UserID:         ownerEmail,
		StatusFilter:   "open",
		PriorityFilter: "all",
		AccountIds:     "",
		SearchQuery:    "",
		AssigneeFilter: "",
		CompanyFilter:  "__my_accounts__",
		RowLimit:       200,
		RowOffset:      0,
	}
	tasks, err := s.queries.ListTasksFiltered(ctx, params)
	if err != nil {
		s.logger.Error("territory-upcoming-meetings: list tasks failed", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to list tasks")
		return
	}

	rows := make([]TerritoryUpcomingMeetingRow, 0)
	for _, t := range tasks {
		if !t.DueDate.Valid {
			continue
		}
		due := t.DueDate.Time.UTC()
		if due.Before(now) || due.After(windowEnd) {
			continue
		}
		title := "(Untitled)"
		if t.Title.Valid {
			title = t.Title.String
		}
		if !isMeetingLikeTitle(title) {
			continue
		}

		accountID := uuidFromPgtype(t.CompanyID)
		accountName := ""
		if t.CompanyName.Valid {
			accountName = t.CompanyName.String
		}
		if t.Accounts != nil {
			switch v := t.Accounts.(type) {
			case []byte:
				var accs []struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				}
				if json.Unmarshal(v, &accs) == nil && len(accs) > 0 {
					accountID = accs[0].ID
					accountName = accs[0].Name
				}
			}
		}

		prepNotes := ""
		if t.Description.Valid && t.Description.String != "" {
			prepNotes = t.Description.String
			if len(prepNotes) > 500 {
				prepNotes = prepNotes[:500] + "..."
			}
		}

		rows = append(rows, TerritoryUpcomingMeetingRow{
			MeetingID:    uuidFromPgtype(t.ID),
			Subject:      title,
			ActivityDate: due.Format(time.RFC3339),
			AccountID:    accountID,
			AccountName:  accountName,
			MeetingType:  inferMeetingType(title),
			PrepNotes:    prepNotes,
		})
	}

	resp := TerritoryUpcomingMeetingsResponse{
		WindowDays: days,
		Rows:       rows,
	}
	s.jsonResponse(w, http.StatusOK, resp)
}

// TerritoryActivityGapRow is the Contract 7 response row shape.
type TerritoryActivityGapRow struct {
	AccountID             string  `json:"accountId"`
	AccountName           string  `json:"accountName"`
	DaysSinceLastActivity int     `json:"daysSinceLastActivity"`
	DaysSinceLastMeeting  *int    `json:"daysSinceLastMeeting,omitempty"`
	PipelineValue         float64 `json:"pipelineValue"`
	FireScore             *int    `json:"fireScore,omitempty"`
	QualifiedRecency      string  `json:"qualifiedRecency,omitempty"`
	Stale                 bool    `json:"stale"` // true if daysSinceLastActivity >= staleActivityDays
}

// TerritoryActivityGapsThresholds is the Contract 7 thresholds object.
type TerritoryActivityGapsThresholds struct {
	StaleActivityDays int `json:"staleActivityDays"`
	HighRiskDays      int `json:"highRiskDays"`
}

// TerritoryActivityGapsResponse is the Contract 7 response.
type TerritoryActivityGapsResponse struct {
	Rows       []TerritoryActivityGapRow       `json:"rows"`
	Thresholds TerritoryActivityGapsThresholds `json:"thresholds"`
}

const (
	staleActivityDaysDefault = 14
	highRiskDaysDefault      = 30
)

// getFloatFromMap extracts a number from a map (supports string "1.2", "1M", etc.).
func getFloatFromMap(m map[string]interface{}, keys ...string) float64 {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch x := v.(type) {
		case float64:
			return x
		case int:
			return float64(x)
		case string:
			s := strings.TrimSpace(x)
			if s == "" {
				continue
			}
			mult := 1.0
			if strings.HasSuffix(strings.ToUpper(s), "M") {
				mult = 1e6
				s = strings.TrimSuffix(strings.ToUpper(s), "M")
			} else if strings.HasSuffix(strings.ToUpper(s), "K") {
				mult = 1e3
				s = strings.TrimSuffix(strings.ToUpper(s), "K")
			}
			s = strings.Trim(strings.TrimSpace(s), "$,")
			n, err := strconv.ParseFloat(s, 64)
			if err == nil {
				return n * mult
			}
		}
	}
	return 0
}

// getIntFromMap extracts an integer from a map.
func getIntFromMap(m map[string]interface{}, keys ...string) *int {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch x := v.(type) {
		case float64:
			if math.IsNaN(x) || math.IsInf(x, 0) {
				continue
			}
			i := int(math.Round(x))
			return &i
		case int:
			return &x
		case string:
			s := strings.TrimSpace(x)
			if s == "" {
				continue
			}
			n, err := strconv.Atoi(s)
			if err == nil {
				return &n
			}
		}
	}
	return nil
}

// getStringFromMap extracts a string from a map.
func getStringFromMap(m map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// getDaysFromRecord computes days since last activity from record fields.
func getDaysFromRecord(m map[string]interface{}) *int {
	if n := getIntFromMap(m, "days_since_last_activity", "inactivity_days", "days_since_activity", "activity_gap_days"); n != nil && *n >= 0 {
		return n
	}
	dateKeys := []string{"last_activity_at", "lastActivityAt"}
	for _, k := range dateKeys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		s, ok := v.(string)
		if !ok || s == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t, err = time.Parse("2006-01-02", s)
		}
		if err != nil {
			continue
		}
		days := int(time.Since(t.UTC()).Hours() / 24)
		if days < 0 {
			days = 0
		}
		return &days
	}
	return nil
}

// handleTerritoryActivityGaps implements Contract 7: GET /api/account360/territory-activity-gaps.
// Fetches owner-scoped accounts from hivemind and pipeline from territory-accounts-pipeline, then derives activity-gap rows.
//
//	@Summary		List territory activity gaps
//	@Description	Fetches owner-scoped accounts from hivemind plus pipeline from territory-accounts-pipeline and derives per-account activity-gap rows (days since last activity, pipeline value, FIRE score, stale flag). Implements Contract 7. Returns empty rows when the hivemind proxy is not configured.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			owner_email	query		string	false	"Owner email to scope by (admins only; defaults to session user)"
//	@Param			as_user		query		string	false	"Impersonate another owner by email (admins only)"
//	@Success		200			{object}	TerritoryActivityGapsResponse	"Activity-gap rows and thresholds"
//	@Failure		401			{object}	docs.ErrorResponse				"Authentication required"
//	@Failure		403			{object}	docs.ErrorResponse				"Impersonation requires admin access"
//	@Failure		405			{object}	docs.ErrorResponse				"Method not allowed"
//	@Failure		500			{object}	docs.ErrorResponse				"Proxy error"
//	@Router			/account360/territory-activity-gaps [get]
func (s *Server) handleTerritoryActivityGaps(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.errorResponse(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ctx := r.Context()
	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "authentication required")
		return
	}
	q := r.URL.Query()
	ownerEmail, ownerErr := s.resolveAccount360OwnerEmail(user, q.Get("owner_email"), q.Get("as_user"))
	if ownerErr != nil {
		s.errorResponse(w, http.StatusForbidden, "impersonation requires admin access")
		return
	}
	if s.hivemindWebBaseURL == "" || s.hivemindAPIKey == "" {
		s.jsonResponse(w, http.StatusOK, TerritoryActivityGapsResponse{
			Rows: []TerritoryActivityGapRow{},
			Thresholds: TerritoryActivityGapsThresholds{
				StaleActivityDays: staleActivityDaysDefault,
				HighRiskDays:      highRiskDaysDefault,
			},
		})
		return
	}

	// Fetch accounts from hivemind (request enough rows so activity-gaps and left-panel account list stay consistent)
	accountsURL := s.hivemindWebBaseURL + "/api/accounts?ownerEmail=" + url.QueryEscape(ownerEmail) + "&page=1&rows=2000"
	accReq, err := http.NewRequestWithContext(ctx, http.MethodGet, accountsURL, nil)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "proxy error")
		return
	}
	accReq.Header.Set("x-api-key", s.hivemindAPIKey)
	accReq.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 60 * time.Second}
	accResp, err := client.Do(accReq)
	if err != nil {
		s.logger.Warn("territory-activity-gaps: fetch accounts failed", "error", err)
		s.jsonResponse(w, http.StatusOK, TerritoryActivityGapsResponse{
			Rows: []TerritoryActivityGapRow{},
			Thresholds: TerritoryActivityGapsThresholds{
				StaleActivityDays: staleActivityDaysDefault,
				HighRiskDays:      highRiskDaysDefault,
			},
		})
		return
	}
	defer accResp.Body.Close()
	accBody, _ := io.ReadAll(accResp.Body)
	var accountsPayload struct {
		Records []map[string]interface{} `json:"records"`
	}
	if err := json.Unmarshal(accBody, &accountsPayload); err != nil || len(accountsPayload.Records) == 0 {
		s.jsonResponse(w, http.StatusOK, TerritoryActivityGapsResponse{
			Rows: []TerritoryActivityGapRow{},
			Thresholds: TerritoryActivityGapsThresholds{
				StaleActivityDays: staleActivityDaysDefault,
				HighRiskDays:      highRiskDaysDefault,
			},
		})
		return
	}

	// Optional: fetch pipeline by account for pipelineValue
	pipelineByAccountID := make(map[string]float64)
	pipelineByAccountName := make(map[string]float64)
	pipelineURL := s.hivemindWebBaseURL + "/api/account360/territory-accounts-pipeline?owner_email=" + url.QueryEscape(ownerEmail)
	pipeReq, err := http.NewRequestWithContext(ctx, http.MethodGet, pipelineURL, nil)
	if err == nil {
		pipeReq.Header.Set("x-api-key", s.hivemindAPIKey)
		pipeReq.Header.Set("Accept", "application/json")
		pipeResp, err := client.Do(pipeReq)
		if err == nil {
			defer pipeResp.Body.Close()
			var pipePayload struct {
				Rows []struct {
					AccountID          string  `json:"accountId"`
					AccountName        string  `json:"accountName"`
					TotalPipelineValue float64 `json:"totalPipelineValue"`
				} `json:"rows"`
			}
			pipeBody, _ := io.ReadAll(pipeResp.Body)
			if json.Unmarshal(pipeBody, &pipePayload) == nil {
				for _, row := range pipePayload.Rows {
					if row.AccountID != "" {
						pipelineByAccountID[strings.TrimSpace(strings.ToLower(row.AccountID))] = row.TotalPipelineValue
					}
					if row.AccountName != "" {
						pipelineByAccountName[strings.ToLower(strings.TrimSpace(row.AccountName))] = row.TotalPipelineValue
					}
				}
			}
		}
	}

	thresholds := TerritoryActivityGapsThresholds{
		StaleActivityDays: staleActivityDaysDefault,
		HighRiskDays:      highRiskDaysDefault,
	}
	rows := make([]TerritoryActivityGapRow, 0)
	for _, rec := range accountsPayload.Records {
		daysPtr := getDaysFromRecord(rec)
		if daysPtr == nil {
			continue
		}
		days := *daysPtr
		accountID := getStringFromMap(rec, "id", "account_id", "accountid", "source_id")
		accountName := getStringFromMap(rec, "name", "account_name", "company_name", "company")
		if accountName == "" {
			accountName = "Unnamed"
		}
		pipelineValue := getFloatFromMap(rec, "open_pipe", "pipeline_amount", "pipeline", "open_pipeline")
		if pipelineValue == 0 && accountID != "" {
			pipelineValue = pipelineByAccountID[strings.ToLower(accountID)]
		}
		if pipelineValue == 0 && accountName != "" {
			pipelineValue = pipelineByAccountName[strings.ToLower(accountName)]
		}
		fireScore := getIntFromMap(rec, "fire_score", "fire_score__c", "fire", "account_fire_score", "AccountFIREScore")
		if fireScore != nil && (*fireScore < 0 || *fireScore > 100) {
			f := getFloatFromMap(rec, "fire_score", "fire_score__c", "fire", "account_fire_score")
			if f >= 0 && f <= 1 {
				sc := int(math.Round(f * 100))
				fireScore = &sc
			}
		}
		qualifiedRecency := getStringFromMap(rec, "qualified_recency", "qualifiedRecency", "recency")
		stale := days >= thresholds.StaleActivityDays
		rows = append(rows, TerritoryActivityGapRow{
			AccountID:             accountID,
			AccountName:           accountName,
			DaysSinceLastActivity: days,
			PipelineValue:         pipelineValue,
			FireScore:             fireScore,
			QualifiedRecency:      qualifiedRecency,
			Stale:                 stale,
		})
	}
	// Sort: stale first, then by days desc, then by pipeline desc
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Stale != rows[j].Stale {
			return rows[i].Stale
		}
		if rows[i].DaysSinceLastActivity != rows[j].DaysSinceLastActivity {
			return rows[i].DaysSinceLastActivity > rows[j].DaysSinceLastActivity
		}
		return rows[i].PipelineValue > rows[j].PipelineValue
	})
	// Cap for response size
	if len(rows) > 50 {
		rows = rows[:50]
	}
	s.jsonResponse(w, http.StatusOK, TerritoryActivityGapsResponse{
		Rows:       rows,
		Thresholds: thresholds,
	})
}
