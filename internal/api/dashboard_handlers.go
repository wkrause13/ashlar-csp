package api

import (
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/db"
)

// Ensure docs package is imported for Swagger annotations
var _ = docs.ErrorResponse{}

// CSMDashboardResponse represents the full dashboard data for CSMs
type CSMDashboardResponse struct {
	PortfolioSummary          PortfolioSummary `json:"portfolioSummary"`
	ActionItems               ActionItems      `json:"actionItems"`
	AtRiskAccounts            []AtRiskAccount  `json:"atRiskAccounts"`
	RenewalsPipeline          RenewalsPipeline `json:"renewalsPipeline"`
	SentimentRenewalsPipeline RenewalsPipeline `json:"sentimentRenewalsPipeline"`
	HealthMismatches          []HealthMismatch `json:"healthMismatches"`
	AllMismatches             []HealthMismatch `json:"allMismatches,omitempty"`
}

// HealthMismatch represents an account where CSM score and sentiment disagree
type HealthMismatch struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	ARR             float64 `json:"arr"`
	CsmStatus       string  `json:"csmStatus"`
	SentimentStatus string  `json:"sentimentStatus"`
	CsmHealthScore  *int    `json:"csmHealthScore"`
	AvgSentiment    float64 `json:"avgSentiment"`
	NextRenewal     *string `json:"nextRenewal"`
}

// PortfolioSummary shows overall portfolio health
type PortfolioSummary struct {
	TotalAccounts       int     `json:"totalAccounts"`
	TotalARR            float64 `json:"totalArr"`
	AtRiskCount         int     `json:"atRiskCount"`
	AtRiskARR           float64 `json:"atRiskArr"`
	NeedsAttentionCount int     `json:"needsAttentionCount"`
	NeedsAttentionARR   float64 `json:"needsAttentionArr"`
	HealthyCount        int     `json:"healthyCount"`
	HealthyARR          float64 `json:"healthyArr"`
}

type renewalBucketRow struct {
	Bucket       string
	HealthStatus string
	AccountCount int32
	TotalArr     pgtype.Numeric
}

type timeWindowSentimentMetrics struct {
	AvgSentiment float32
	SlopePerWeek float32
}

type atRiskAccountBaseRow struct {
	ID                  pgtype.UUID
	Name                pgtype.Text
	Arr                 pgtype.Numeric
	LastTouch           interface{}
	NextRenewal         interface{}
	CriticalTicketCount int32
	OverdueTaskCount    int32
	ProductionStatus    pgtype.Text
	Churn               pgtype.Bool
	HealthStatus        string
	CsmHealthScore      pgtype.Int4
}

type healthMismatchCandidateRow struct {
	ID             pgtype.UUID
	Name           pgtype.Text
	Arr            pgtype.Numeric
	CsmStatus      string
	CsmHealthScore pgtype.Int4
	NextRenewal    interface{}
}

// ActionItems contains categorized action items
type ActionItems struct {
	Critical CriticalItems `json:"critical"`
	ThisWeek ThisWeekItems `json:"thisWeek"`
	Upcoming UpcomingItems `json:"upcoming"`
}

// CriticalItems are items that need immediate attention
type CriticalItems struct {
	OverdueTasks         []ActionTask   `json:"overdueTasks"`
	CriticalTickets      []ActionTicket `json:"criticalTickets"`
	ChurnFlaggedAccounts []ChurnAccount `json:"churnFlaggedAccounts"`
}

// ThisWeekItems are items due this week
type ThisWeekItems struct {
	TasksDue         []ActionTask `json:"tasksDue"`
	RenewalsInWindow int          `json:"renewalsInWindow"`
}

// UpcomingItems are future items
type UpcomingItems struct {
	ScheduledMeetings []ActionMeeting `json:"scheduledMeetings"`
}

// ActionTask represents a task in the action items
type ActionTask struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	DueDate     *string `json:"dueDate"`
	Priority    string  `json:"priority"`
	CompanyID   string  `json:"companyId"`
	CompanyName string  `json:"companyName"`
}

// ActionTicket represents a ticket in the action items
type ActionTicket struct {
	ID          string  `json:"id"`
	TicketID    string  `json:"ticketId"`
	Subject     string  `json:"subject"`
	Priority    string  `json:"priority"`
	CreatedAt   *string `json:"createdAt"`
	CompanyID   string  `json:"companyId"`
	CompanyName string  `json:"companyName"`
}

// ChurnAccount represents a churn-flagged account
type ChurnAccount struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	ARR  float64 `json:"arr"`
}

// ActionMeeting represents a meeting in the action items
type ActionMeeting struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	StartTime   string `json:"startTime"`
	EndTime     string `json:"endTime"`
	CompanyID   string `json:"companyId"`
	CompanyName string `json:"companyName"`
}

// AtRiskAccount represents an account needing attention
type AtRiskAccount struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	ARR                 float64  `json:"arr"`
	LastTouch           *string  `json:"lastTouch"`
	NextRenewal         *string  `json:"nextRenewal"`
	CriticalTicketCount int      `json:"criticalTicketCount"`
	OverdueTaskCount    int      `json:"overdueTaskCount"`
	ProductionStatus    *string  `json:"productionStatus"`
	Churn               bool     `json:"churn"`
	HealthStatus        string   `json:"healthStatus"`
	RiskSignals         []string `json:"riskSignals"`
	CsmHealthScore      *int     `json:"csmHealthScore"`
	AvgSentiment        float64  `json:"avgSentiment"`
	// Severity and affect from recent interactions
	MaxSeverityScore  float64 `json:"maxSeverityScore"`
	MaxSeverityLabel  *string `json:"maxSeverityLabel"`
	MaxAffectStrength float64 `json:"maxAffectStrength"`
	MaxAffectLabel    *string `json:"maxAffectLabel"`
}

// RenewalsPipeline shows renewals in 30/60/90/120 day buckets with health breakdown
type RenewalsPipeline struct {
	Next30Days  RenewalPeriod `json:"next30Days"`
	Next60Days  RenewalPeriod `json:"next60Days"`
	Next90Days  RenewalPeriod `json:"next90Days"`
	Next120Days RenewalPeriod `json:"next120Days"`
}

// RenewalPeriod represents a time bucket of renewals
type RenewalPeriod struct {
	AccountCount    int             `json:"accountCount"`
	TotalARR        float64         `json:"totalArr"`
	HealthBreakdown HealthBreakdown `json:"healthBreakdown"`
}

// HealthBreakdown shows stats by health status
type HealthBreakdown struct {
	Healthy        RenewalMetric `json:"healthy"`
	AtRisk         RenewalMetric `json:"atRisk"`
	NeedsAttention RenewalMetric `json:"needsAttention"`
}

// RenewalMetric holds count and ARR for a specific segment
type RenewalMetric struct {
	Count int     `json:"count"`
	ARR   float64 `json:"arr"`
}

// handleCSMDashboard returns the CSM dashboard data
//
//	@Summary		Get CSM dashboard data
//	@Description	Returns comprehensive dashboard data for Customer Success Managers including portfolio summary, action items, at-risk accounts, renewals pipeline, and health mismatches. Supports optional view-based filtering and time window parameters.
//	@Tags			dashboard
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			viewId	query		string	false	"View UUID to filter dashboard data to companies matching the saved view criteria"
//	@Param			days	query		int		false	"Time window in days (7, 30, 60, 90, or 120). Mutually exclusive with start/end."	Enums(7, 30, 60, 90, 120)
//	@Param			start	query		string	false	"Start date in YYYY-MM-DD format. Use with end parameter."
//	@Param			end		query		string	false	"End date in YYYY-MM-DD format. Use with start parameter."
//	@Success		200		{object}	CSMDashboardResponse
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid viewId format, view not found, or invalid view configuration"
//	@Failure		401		{object}	docs.ErrorResponse	"Authentication required"
//	@Router			/dashboard/csm [get]
func (s *Server) handleCSMDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Extract time filter parameters
	daysStr := r.URL.Query().Get("days")
	startStr := r.URL.Query().Get("start")
	endStr := r.URL.Query().Get("end")

	timeWindow, err := CalculateTimeWindow(daysStr, startStr, endStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, err.Error())
		return
	}

	// Convert to pgtype.Timestamp for queries
	windowStart := pgtype.Timestamp{Time: timeWindow.Start, Valid: true}
	windowEnd := pgtype.Timestamp{Time: timeWindow.End, Valid: true}

	// Extract optional viewId parameter for cohort filtering
	viewIDStr := r.URL.Query().Get("viewId")
	companyIDs := []pgtype.UUID{}
	filterApplied := false

	if viewIDStr != "" {
		// Validate UUID format
		viewID, err := parseUUID(viewIDStr)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "invalid viewId format")
			return
		}

		// Fetch the view
		view, err := s.dashboardQueries.GetView(ctx, viewID)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "view not found")
			return
		}

		// Resolve view config to company IDs
		companyIDs, filterApplied, err = s.resolveViewToCompanyIDs(ctx, view.Config)
		if err != nil {
			s.logger.Error("failed to resolve view filter", "error", err)
			s.errorResponse(w, http.StatusBadRequest, "invalid view configuration")
			return
		}
	}

	response := CSMDashboardResponse{
		ActionItems: ActionItems{
			Critical: CriticalItems{
				OverdueTasks:         []ActionTask{},
				CriticalTickets:      []ActionTicket{},
				ChurnFlaggedAccounts: []ChurnAccount{},
			},
			ThisWeek: ThisWeekItems{
				TasksDue: []ActionTask{},
			},
			Upcoming: UpcomingItems{
				ScheduledMeetings: []ActionMeeting{},
			},
		},
		AtRiskAccounts:   []AtRiskAccount{},
		RenewalsPipeline: RenewalsPipeline{},
		HealthMismatches: []HealthMismatch{},
	}

	var (
		portfolioSummary          PortfolioSummary
		overdueTasks              = []ActionTask{}
		criticalTickets           = []ActionTicket{}
		churnAccounts             = []ChurnAccount{}
		tasksDueThisWeek          = []ActionTask{}
		upcomingMeetings          = []ActionMeeting{}
		renewalRows               []renewalBucketRow
		sentimentRenewalRows      []renewalBucketRow
		allMismatches             = []HealthMismatch{}
		atRiskBaseRows            []atRiskAccountBaseRow
		mismatchCandidateRows     []healthMismatchCandidateRow
		timeWindowSentiments      = map[[16]byte]timeWindowSentimentMetrics{}
		haveTimeWindowSentiment   bool
		haveAtRiskBaseRows        bool
		haveMismatchCandidateRows bool
	)

	var wg sync.WaitGroup
	wg.Add(12)

	go func() {
		defer wg.Done()
		if filterApplied {
			summary, err := s.dashboardQueries.GetPortfolioSummaryByCompanies(ctx, companyIDs)
			if err != nil {
				s.logger.Error("failed to get filtered portfolio summary", "error", err)
				return
			}
			portfolioSummary = PortfolioSummary{
				TotalAccounts:       int(summary.TotalAccounts),
				TotalARR:            numericToFloat64(summary.TotalArr),
				AtRiskCount:         int(summary.AtRiskCount),
				AtRiskARR:           numericToFloat64(summary.AtRiskArr),
				NeedsAttentionCount: int(summary.NeedsAttentionCount),
				NeedsAttentionARR:   numericToFloat64(summary.NeedsAttentionArr),
				HealthyCount:        int(summary.HealthyCount),
				HealthyARR:          numericToFloat64(summary.HealthyArr),
			}
			return
		}

		summary, err := s.dashboardQueries.GetPortfolioSummary(ctx)
		if err != nil {
			s.logger.Error("failed to get portfolio summary", "error", err)
			return
		}
		portfolioSummary = PortfolioSummary{
			TotalAccounts:       int(summary.TotalAccounts),
			TotalARR:            numericToFloat64(summary.TotalArr),
			AtRiskCount:         int(summary.AtRiskCount),
			AtRiskARR:           numericToFloat64(summary.AtRiskArr),
			NeedsAttentionCount: int(summary.NeedsAttentionCount),
			NeedsAttentionARR:   numericToFloat64(summary.NeedsAttentionArr),
			HealthyCount:        int(summary.HealthyCount),
			HealthyARR:          numericToFloat64(summary.HealthyArr),
		}
	}()

	go func() {
		defer wg.Done()
		if filterApplied {
			rows, err := s.dashboardQueries.GetOverdueTasksTimeFilteredWithCompanies(ctx, db.GetOverdueTasksTimeFilteredWithCompaniesParams{
				Column1: companyIDs,
				Limit:   10,
				Column3: windowStart,
				Column4: windowEnd,
			})
			if err != nil {
				s.logger.Error("failed to get filtered overdue tasks", "error", err)
				return
			}
			for _, t := range rows {
				overdueTasks = append(overdueTasks, ActionTask{
					ID:          uuidToString(t.ID),
					Title:       textToString(t.Title),
					DueDate:     timestamptzToStringPtr(t.DueDate),
					Priority:    textToString(t.Priority),
					CompanyID:   uuidToString(t.CompanyID),
					CompanyName: textToString(t.CompanyName),
				})
			}
			return
		}

		rows, err := s.dashboardQueries.GetOverdueTasksTimeFiltered(ctx, db.GetOverdueTasksTimeFilteredParams{
			Limit:   10,
			Column2: windowStart,
			Column3: windowEnd,
		})
		if err != nil {
			s.logger.Error("failed to get overdue tasks", "error", err)
			return
		}
		for _, t := range rows {
			overdueTasks = append(overdueTasks, ActionTask{
				ID:          uuidToString(t.ID),
				Title:       textToString(t.Title),
				DueDate:     timestamptzToStringPtr(t.DueDate),
				Priority:    textToString(t.Priority),
				CompanyID:   uuidToString(t.CompanyID),
				CompanyName: textToString(t.CompanyName),
			})
		}
	}()

	go func() {
		defer wg.Done()
		if filterApplied {
			rows, err := s.dashboardQueries.GetCriticalTicketsTimeFilteredWithCompanies(ctx, db.GetCriticalTicketsTimeFilteredWithCompaniesParams{
				Column1: companyIDs,
				Limit:   10,
				Column3: windowStart,
				Column4: windowEnd,
			})
			if err != nil {
				s.logger.Error("failed to get filtered critical tickets", "error", err)
				return
			}
			for _, t := range rows {
				criticalTickets = append(criticalTickets, ActionTicket{
					ID:          uuidToString(t.ID),
					TicketID:    t.TicketID,
					Subject:     textToString(t.Subject),
					Priority:    textToString(t.Priority),
					CreatedAt:   timestamptzToStringPtr(t.ZendeskCreatedAt),
					CompanyID:   uuidToString(t.CompanyID),
					CompanyName: textToString(t.CompanyName),
				})
			}
			return
		}

		rows, err := s.dashboardQueries.GetCriticalTicketsTimeFiltered(ctx, db.GetCriticalTicketsTimeFilteredParams{
			Limit:   10,
			Column2: windowStart,
			Column3: windowEnd,
		})
		if err != nil {
			s.logger.Error("failed to get critical tickets", "error", err)
			return
		}
		for _, t := range rows {
			criticalTickets = append(criticalTickets, ActionTicket{
				ID:          uuidToString(t.ID),
				TicketID:    t.TicketID,
				Subject:     textToString(t.Subject),
				Priority:    textToString(t.Priority),
				CreatedAt:   timestamptzToStringPtr(t.ZendeskCreatedAt),
				CompanyID:   uuidToString(t.CompanyID),
				CompanyName: textToString(t.CompanyName),
			})
		}
	}()

	go func() {
		defer wg.Done()
		if filterApplied {
			rows, err := s.dashboardQueries.GetChurnFlaggedAccountsByCompanies(ctx, db.GetChurnFlaggedAccountsByCompaniesParams{
				Lim:        10,
				CompanyIds: companyIDs,
			})
			if err != nil {
				s.logger.Error("failed to get filtered churn-flagged accounts", "error", err)
				return
			}
			for _, a := range rows {
				churnAccounts = append(churnAccounts, ChurnAccount{
					ID:   uuidToString(a.ID),
					Name: textToString(a.Name),
					ARR:  numericToFloat64(a.Arr),
				})
			}
			return
		}

		rows, err := s.dashboardQueries.GetChurnFlaggedAccounts(ctx, 10)
		if err != nil {
			s.logger.Error("failed to get churn-flagged accounts", "error", err)
			return
		}
		for _, a := range rows {
			churnAccounts = append(churnAccounts, ChurnAccount{
				ID:   uuidToString(a.ID),
				Name: textToString(a.Name),
				ARR:  numericToFloat64(a.Arr),
			})
		}
	}()

	go func() {
		defer wg.Done()
		if filterApplied {
			rows, err := s.dashboardQueries.GetTasksDueThisWeekTimeFilteredWithCompanies(ctx, db.GetTasksDueThisWeekTimeFilteredWithCompaniesParams{
				Column1: companyIDs,
				Limit:   10,
				Column3: windowEnd,
			})
			if err != nil {
				s.logger.Error("failed to get filtered tasks due this week", "error", err)
				return
			}
			for _, t := range rows {
				tasksDueThisWeek = append(tasksDueThisWeek, ActionTask{
					ID:          uuidToString(t.ID),
					Title:       textToString(t.Title),
					DueDate:     timestamptzToStringPtr(t.DueDate),
					Priority:    textToString(t.Priority),
					CompanyID:   uuidToString(t.CompanyID),
					CompanyName: textToString(t.CompanyName),
				})
			}
			return
		}

		rows, err := s.dashboardQueries.GetTasksDueThisWeekTimeFiltered(ctx, db.GetTasksDueThisWeekTimeFilteredParams{
			Limit:   10,
			Column2: windowEnd,
		})
		if err != nil {
			s.logger.Error("failed to get tasks due this week", "error", err)
			return
		}
		for _, t := range rows {
			tasksDueThisWeek = append(tasksDueThisWeek, ActionTask{
				ID:          uuidToString(t.ID),
				Title:       textToString(t.Title),
				DueDate:     timestamptzToStringPtr(t.DueDate),
				Priority:    textToString(t.Priority),
				CompanyID:   uuidToString(t.CompanyID),
				CompanyName: textToString(t.CompanyName),
			})
		}
	}()

	go func() {
		defer wg.Done()
		if filterApplied {
			rows, err := s.dashboardQueries.GetUpcomingMeetingsTimeFilteredWithCompanies(ctx, db.GetUpcomingMeetingsTimeFilteredWithCompaniesParams{
				Column1: companyIDs,
				Limit:   10,
				Column3: windowEnd,
			})
			if err != nil {
				s.logger.Error("failed to get filtered upcoming meetings", "error", err)
				return
			}
			for _, m := range rows {
				upcomingMeetings = append(upcomingMeetings, ActionMeeting{
					ID:          uuidToString(m.ID),
					Title:       textToString(m.Title),
					StartTime:   timestamptzToString(m.StartTime),
					EndTime:     timestamptzToString(m.EndTime),
					CompanyID:   uuidToString(m.CompanyID),
					CompanyName: textToString(m.CompanyName),
				})
			}
			return
		}

		rows, err := s.dashboardQueries.GetUpcomingMeetingsTimeFiltered(ctx, db.GetUpcomingMeetingsTimeFilteredParams{
			Limit:   10,
			Column2: windowEnd,
		})
		if err != nil {
			s.logger.Error("failed to get upcoming meetings", "error", err)
			return
		}
		for _, m := range rows {
			upcomingMeetings = append(upcomingMeetings, ActionMeeting{
				ID:          uuidToString(m.ID),
				Title:       textToString(m.Title),
				StartTime:   timestamptzToString(m.StartTime),
				EndTime:     timestamptzToString(m.EndTime),
				CompanyID:   uuidToString(m.CompanyID),
				CompanyName: textToString(m.CompanyName),
			})
		}
	}()

	go func() {
		defer wg.Done()
		if filterApplied {
			rows, err := s.dashboardQueries.GetRenewalsPipelineByCompanies(ctx, companyIDs)
			if err != nil {
				s.logger.Error("failed to get filtered renewals pipeline", "error", err)
				return
			}
			for _, r := range rows {
				renewalRows = append(renewalRows, renewalBucketRow{
					Bucket:       r.Bucket,
					HealthStatus: r.HealthStatus,
					AccountCount: r.AccountCount,
					TotalArr:     r.TotalArr,
				})
			}
			return
		}

		rows, err := s.dashboardQueries.GetRenewalsPipeline(ctx)
		if err != nil {
			s.logger.Error("failed to get renewals pipeline", "error", err)
			return
		}
		for _, r := range rows {
			renewalRows = append(renewalRows, renewalBucketRow{
				Bucket:       r.Bucket,
				HealthStatus: r.HealthStatus,
				AccountCount: r.AccountCount,
				TotalArr:     r.TotalArr,
			})
		}
	}()

	go func() {
		defer wg.Done()
		if filterApplied {
			rows, err := s.dashboardQueries.GetRenewalsPipelineBySentimentByCompanies(ctx, companyIDs)
			if err != nil {
				s.logger.Error("failed to get filtered sentiment renewals pipeline", "error", err)
				return
			}
			for _, r := range rows {
				sentimentRenewalRows = append(sentimentRenewalRows, renewalBucketRow{
					Bucket:       r.Bucket,
					HealthStatus: r.HealthStatus,
					AccountCount: r.AccountCount,
					TotalArr:     r.TotalArr,
				})
			}
			return
		}

		rows, err := s.dashboardQueries.GetRenewalsPipelineBySentiment(ctx)
		if err != nil {
			s.logger.Error("failed to get sentiment renewals pipeline", "error", err)
			return
		}
		for _, r := range rows {
			sentimentRenewalRows = append(sentimentRenewalRows, renewalBucketRow{
				Bucket:       r.Bucket,
				HealthStatus: r.HealthStatus,
				AccountCount: r.AccountCount,
				TotalArr:     r.TotalArr,
			})
		}
	}()

	go func() {
		defer wg.Done()
		if filterApplied {
			rows, err := s.dashboardQueries.GetTimeWindowSentimentWithCompanies(ctx, db.GetTimeWindowSentimentWithCompaniesParams{
				Column1: companyIDs,
				Column2: windowStart,
				Column3: windowEnd,
			})
			if err != nil {
				s.logger.Error("failed to get filtered time-window sentiment", "error", err)
				return
			}
			for _, row := range rows {
				timeWindowSentiments[row.CompanyID.Bytes] = timeWindowSentimentMetrics{
					AvgSentiment: row.AvgSentiment,
					SlopePerWeek: row.SlopePerWeek,
				}
			}
			haveTimeWindowSentiment = true
			return
		}

		rows, err := s.dashboardQueries.GetTimeWindowSentiment(ctx, db.GetTimeWindowSentimentParams{
			Column1: windowStart,
			Column2: windowEnd,
		})
		if err != nil {
			s.logger.Error("failed to get time-window sentiment", "error", err)
			return
		}
		for _, row := range rows {
			timeWindowSentiments[row.CompanyID.Bytes] = timeWindowSentimentMetrics{
				AvgSentiment: row.AvgSentiment,
				SlopePerWeek: row.SlopePerWeek,
			}
		}
		haveTimeWindowSentiment = true
	}()

	go func() {
		defer wg.Done()
		if filterApplied {
			rows, err := s.dashboardQueries.GetMismatchCandidatesTimeFilteredWithCompanies(ctx, db.GetMismatchCandidatesTimeFilteredWithCompaniesParams{
				Column1: companyIDs,
				Column2: windowStart,
				Column3: windowEnd,
			})
			if err != nil {
				s.logger.Error("failed to get filtered mismatch candidates", "error", err)
				return
			}
			for _, row := range rows {
				mismatchCandidateRows = append(mismatchCandidateRows, healthMismatchCandidateRow{
					ID:             row.ID,
					Name:           row.Name,
					Arr:            row.Arr,
					CsmStatus:      row.CsmStatus,
					CsmHealthScore: row.CsmHealthScore,
					NextRenewal:    row.NextRenewal,
				})
			}
			haveMismatchCandidateRows = true
			return
		}

		rows, err := s.dashboardQueries.GetMismatchCandidatesTimeFiltered(ctx, db.GetMismatchCandidatesTimeFilteredParams{
			Column1: windowStart,
			Column2: windowEnd,
		})
		if err != nil {
			s.logger.Error("failed to get mismatch candidates", "error", err)
			return
		}
		for _, row := range rows {
			mismatchCandidateRows = append(mismatchCandidateRows, healthMismatchCandidateRow{
				ID:             row.ID,
				Name:           row.Name,
				Arr:            row.Arr,
				CsmStatus:      row.CsmStatus,
				CsmHealthScore: row.CsmHealthScore,
				NextRenewal:    row.NextRenewal,
			})
		}
		haveMismatchCandidateRows = true
	}()

	go func() {
		defer wg.Done()
		if filterApplied {
			rows, err := s.dashboardQueries.GetHealthStatusMismatchesAllByCompanies(ctx, db.GetHealthStatusMismatchesAllByCompaniesParams{
				CompanyIds: companyIDs,
				Lim:        25,
			})
			if err != nil {
				s.logger.Error("failed to get filtered all health status mismatches", "error", err)
				return
			}
			for _, m := range rows {
				var csmScore *int
				if m.CsmHealthScore.Valid {
					val := int(m.CsmHealthScore.Int32)
					csmScore = &val
				}
				allMismatches = append(allMismatches, HealthMismatch{
					ID:              uuidToString(m.ID),
					Name:            textToString(m.Name),
					ARR:             numericToFloat64(m.Arr),
					CsmStatus:       m.CsmStatus,
					SentimentStatus: m.SentimentStatus,
					CsmHealthScore:  csmScore,
					AvgSentiment:    float64(m.AvgSentiment),
					NextRenewal:     interfaceToDateString(m.NextRenewal),
				})
			}
			return
		}

		rows, err := s.dashboardQueries.GetHealthStatusMismatchesAll(ctx, 25)
		if err != nil {
			s.logger.Error("failed to get all health status mismatches", "error", err)
			return
		}
		for _, m := range rows {
			var csmScore *int
			if m.CsmHealthScore.Valid {
				val := int(m.CsmHealthScore.Int32)
				csmScore = &val
			}
			allMismatches = append(allMismatches, HealthMismatch{
				ID:              uuidToString(m.ID),
				Name:            textToString(m.Name),
				ARR:             numericToFloat64(m.Arr),
				CsmStatus:       m.CsmStatus,
				SentimentStatus: m.SentimentStatus,
				CsmHealthScore:  csmScore,
				AvgSentiment:    float64(m.AvgSentiment),
				NextRenewal:     interfaceToDateString(m.NextRenewal),
			})
		}
	}()

	go func() {
		defer wg.Done()
		if filterApplied {
			rows, err := s.dashboardQueries.GetAtRiskTimeFilteredBaseWithCompanies(ctx, db.GetAtRiskTimeFilteredBaseWithCompaniesParams{
				Column1: companyIDs,
				Limit:   20,
				Column3: windowStart,
			})
			if err != nil {
				s.logger.Error("failed to get filtered at-risk account base data", "error", err)
				return
			}
			for _, row := range rows {
				atRiskBaseRows = append(atRiskBaseRows, atRiskAccountBaseRow{
					ID:                  row.ID,
					Name:                row.Name,
					Arr:                 row.Arr,
					LastTouch:           row.LastTouch,
					NextRenewal:         row.NextRenewal,
					CriticalTicketCount: row.CriticalTicketCount,
					OverdueTaskCount:    row.OverdueTaskCount,
					ProductionStatus:    row.ProductionStatus,
					Churn:               row.Churn,
					HealthStatus:        row.HealthStatus,
					CsmHealthScore:      row.CsmHealthScore,
				})
			}
			haveAtRiskBaseRows = true
			return
		}

		rows, err := s.dashboardQueries.GetAtRiskTimeFilteredBase(ctx, db.GetAtRiskTimeFilteredBaseParams{
			Limit:   20,
			Column2: windowStart,
		})
		if err != nil {
			s.logger.Error("failed to get at-risk account base data", "error", err)
			return
		}
		for _, row := range rows {
			atRiskBaseRows = append(atRiskBaseRows, atRiskAccountBaseRow{
				ID:                  row.ID,
				Name:                row.Name,
				Arr:                 row.Arr,
				LastTouch:           row.LastTouch,
				NextRenewal:         row.NextRenewal,
				CriticalTicketCount: row.CriticalTicketCount,
				OverdueTaskCount:    row.OverdueTaskCount,
				ProductionStatus:    row.ProductionStatus,
				Churn:               row.Churn,
				HealthStatus:        row.HealthStatus,
				CsmHealthScore:      row.CsmHealthScore,
			})
		}
		haveAtRiskBaseRows = true
	}()

	wg.Wait()

	response.PortfolioSummary = portfolioSummary
	response.ActionItems.Critical.OverdueTasks = overdueTasks
	response.ActionItems.Critical.CriticalTickets = criticalTickets
	response.ActionItems.Critical.ChurnFlaggedAccounts = churnAccounts
	response.ActionItems.ThisWeek.TasksDue = tasksDueThisWeek
	response.ActionItems.Upcoming.ScheduledMeetings = upcomingMeetings
	response.RenewalsPipeline, response.ActionItems.ThisWeek.RenewalsInWindow = buildRenewalsPipeline(renewalRows)
	response.SentimentRenewalsPipeline, _ = buildRenewalsPipeline(sentimentRenewalRows)
	response.AllMismatches = allMismatches

	if haveTimeWindowSentiment && haveMismatchCandidateRows {
		for _, candidate := range mismatchCandidateRows {
			sentiment := lookupTimeWindowSentiment(timeWindowSentiments, candidate.ID)
			if !isHealthMismatch(candidate.CsmHealthScore, sentiment.AvgSentiment, sentiment.SlopePerWeek) {
				continue
			}

			var csmScore *int
			if candidate.CsmHealthScore.Valid {
				val := int(candidate.CsmHealthScore.Int32)
				csmScore = &val
			}

			response.HealthMismatches = append(response.HealthMismatches, HealthMismatch{
				ID:              uuidToString(candidate.ID),
				Name:            textToString(candidate.Name),
				ARR:             numericToFloat64(candidate.Arr),
				CsmStatus:       candidate.CsmStatus,
				SentimentStatus: sentimentHealthStatus(sentiment.AvgSentiment, sentiment.SlopePerWeek),
				CsmHealthScore:  csmScore,
				AvgSentiment:    float64(sentiment.AvgSentiment),
				NextRenewal:     interfaceToDateString(candidate.NextRenewal),
			})

			if len(response.HealthMismatches) == 10 {
				break
			}
		}
	}

	if haveTimeWindowSentiment && haveAtRiskBaseRows {
		for _, row := range atRiskBaseRows {
			sentiment := lookupTimeWindowSentiment(timeWindowSentiments, row.ID)
			response.AtRiskAccounts = append(
				response.AtRiskAccounts,
				buildAtRiskAccountSimple(
					row.ID,
					row.Name,
					row.Arr,
					row.LastTouch,
					row.NextRenewal,
					row.CriticalTicketCount,
					row.OverdueTaskCount,
					row.ProductionStatus,
					row.Churn,
					row.HealthStatus,
					row.CsmHealthScore,
					sentiment.AvgSentiment,
					sentiment.SlopePerWeek,
				),
			)
		}
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// Helper functions

func buildRenewalsPipeline(rows []renewalBucketRow) (RenewalsPipeline, int) {
	pipeline := RenewalsPipeline{}
	renewalsInWindow := 0

	buckets := map[string]*RenewalPeriod{
		"30_days":  &pipeline.Next30Days,
		"60_days":  &pipeline.Next60Days,
		"90_days":  &pipeline.Next90Days,
		"120_days": &pipeline.Next120Days,
	}

	for _, row := range rows {
		period, ok := buckets[row.Bucket]
		if !ok {
			continue
		}

		count := int(row.AccountCount)
		arr := numericToFloat64(row.TotalArr)
		period.AccountCount += count
		period.TotalARR += arr

		metric := RenewalMetric{Count: count, ARR: arr}
		switch row.HealthStatus {
		case "healthy":
			period.HealthBreakdown.Healthy = metric
		case "at_risk":
			period.HealthBreakdown.AtRisk = metric
		case "needs_attention":
			period.HealthBreakdown.NeedsAttention = metric
		}

		if row.Bucket == "30_days" {
			renewalsInWindow += count
		}
	}

	return pipeline, renewalsInWindow
}

func lookupTimeWindowSentiment(sentiments map[[16]byte]timeWindowSentimentMetrics, companyID pgtype.UUID) timeWindowSentimentMetrics {
	if !companyID.Valid {
		return timeWindowSentimentMetrics{}
	}
	if sentiment, ok := sentiments[companyID.Bytes]; ok {
		return sentiment
	}
	return timeWindowSentimentMetrics{}
}

func sentimentHealthStatus(avgSentiment, slopePerWeek float32) string {
	switch {
	case avgSentiment < -0.3 || (avgSentiment < -0.1 && slopePerWeek < -0.1):
		return "at_risk"
	case (avgSentiment >= -0.3 && avgSentiment < -0.1) || slopePerWeek < -0.05:
		return "needs_attention"
	default:
		return "healthy"
	}
}

func isHealthMismatch(csmHealthScore pgtype.Int4, avgSentiment, slopePerWeek float32) bool {
	if !csmHealthScore.Valid {
		return false
	}

	score := csmHealthScore.Int32
	sentimentAtRisk := avgSentiment < -0.3 || (avgSentiment < -0.1 && slopePerWeek < -0.1)
	sentimentNotHealthy := avgSentiment < -0.1 || slopePerWeek < -0.05

	return (score <= 2 && !sentimentAtRisk) ||
		(sentimentAtRisk && score > 2) ||
		(score >= 4 && sentimentNotHealthy) ||
		(!sentimentNotHealthy && score <= 3)
}

// buildAtRiskAccount creates an AtRiskAccount from row data
func buildAtRiskAccount(
	id pgtype.UUID,
	name pgtype.Text,
	arr pgtype.Numeric,
	lastTouch interface{},
	nextRenewal interface{},
	criticalTicketCount int32,
	overdueTaskCount int32,
	productionStatus pgtype.Text,
	churn pgtype.Bool,
	healthStatus string,
	csmHealthScore pgtype.Int4,
	avgSentiment float32,
	slopePerWeek float32,
	maxSeverityScore float32,
	maxSeverityLabel pgtype.Text,
	maxAffectStrength float32,
	maxAffectLabel pgtype.Text,
) AtRiskAccount {
	// Build risk signals array
	riskSignals := []string{}

	// Health Score signals
	if csmHealthScore.Valid {
		score := int(csmHealthScore.Int32)
		if score <= 2 {
			riskSignals = append(riskSignals, "Low Health Score")
		}
	}

	// Sentiment signals
	if avgSentiment < -0.1 {
		riskSignals = append(riskSignals, "Negative Sentiment")
	} else if slopePerWeek < -0.05 {
		riskSignals = append(riskSignals, "Declining Sentiment")
	}

	if churn.Valid && churn.Bool {
		riskSignals = append(riskSignals, "Churn flag")
	}
	if criticalTicketCount > 0 {
		riskSignals = append(riskSignals, "Critical tickets")
	}
	if overdueTaskCount > 0 {
		riskSignals = append(riskSignals, "Overdue tasks")
	}
	if productionStatus.Valid && productionStatus.String == "Stalled" {
		riskSignals = append(riskSignals, "Production stalled")
	}
	// Check for stale last touch
	if lt := interfaceToTime(lastTouch); lt != nil {
		daysSince := int(time.Since(*lt).Hours() / 24)
		if daysSince > 45 {
			riskSignals = append(riskSignals, "No touch in 45+ days")
		} else if daysSince > 30 {
			riskSignals = append(riskSignals, "No touch in 30+ days")
		}
	}

	// Severity-based risk signals
	if maxSeverityScore >= 0.7 {
		riskSignals = append(riskSignals, "High severity issues")
	} else if maxSeverityScore >= 0.5 {
		riskSignals = append(riskSignals, "Moderate severity issues")
	}

	var csmHealthScorePtr *int
	if csmHealthScore.Valid {
		val := int(csmHealthScore.Int32)
		csmHealthScorePtr = &val
	}

	return AtRiskAccount{
		ID:                  uuidToString(id),
		Name:                textToString(name),
		ARR:                 numericToFloat64Iface(arr),
		LastTouch:           interfaceToTimeString(lastTouch),
		NextRenewal:         interfaceToDateString(nextRenewal),
		CriticalTicketCount: int(criticalTicketCount),
		OverdueTaskCount:    int(overdueTaskCount),
		ProductionStatus:    textToPtr(productionStatus),
		Churn:               churn.Valid && churn.Bool,
		HealthStatus:        healthStatus,
		RiskSignals:         riskSignals,
		CsmHealthScore:      csmHealthScorePtr,
		AvgSentiment:        float64(avgSentiment),
		MaxSeverityScore:    float64(maxSeverityScore),
		MaxSeverityLabel:    textToPtr(maxSeverityLabel),
		MaxAffectStrength:   float64(maxAffectStrength),
		MaxAffectLabel:      textToPtr(maxAffectLabel),
	}
}

// buildAtRiskAccountSimple creates an AtRiskAccount without severity/affect fields (for time-filtered queries)
func buildAtRiskAccountSimple(
	id pgtype.UUID,
	name pgtype.Text,
	arr pgtype.Numeric,
	lastTouch interface{},
	nextRenewal interface{},
	criticalTicketCount int32,
	overdueTaskCount int32,
	productionStatus pgtype.Text,
	churn pgtype.Bool,
	healthStatus string,
	csmHealthScore pgtype.Int4,
	avgSentiment float32,
	slopePerWeek float32,
) AtRiskAccount {
	// Build risk signals array
	riskSignals := []string{}

	// Health Score signals
	if csmHealthScore.Valid {
		score := int(csmHealthScore.Int32)
		if score <= 2 {
			riskSignals = append(riskSignals, "Low Health Score")
		}
	}

	// Sentiment signals
	if avgSentiment < -0.1 {
		riskSignals = append(riskSignals, "Negative Sentiment")
	} else if slopePerWeek < -0.05 {
		riskSignals = append(riskSignals, "Declining Sentiment")
	}

	if churn.Valid && churn.Bool {
		riskSignals = append(riskSignals, "Churn flag")
	}
	if criticalTicketCount > 0 {
		riskSignals = append(riskSignals, "Critical tickets")
	}
	if overdueTaskCount > 0 {
		riskSignals = append(riskSignals, "Overdue tasks")
	}
	if productionStatus.Valid && productionStatus.String == "Stalled" {
		riskSignals = append(riskSignals, "Production stalled")
	}
	// Check for stale last touch
	if lt := interfaceToTime(lastTouch); lt != nil {
		daysSince := int(time.Since(*lt).Hours() / 24)
		if daysSince > 45 {
			riskSignals = append(riskSignals, "No touch in 45+ days")
		} else if daysSince > 30 {
			riskSignals = append(riskSignals, "No touch in 30+ days")
		}
	}

	var csmHealthScorePtr *int
	if csmHealthScore.Valid {
		val := int(csmHealthScore.Int32)
		csmHealthScorePtr = &val
	}

	return AtRiskAccount{
		ID:                  uuidToString(id),
		Name:                textToString(name),
		ARR:                 numericToFloat64Iface(arr),
		LastTouch:           interfaceToTimeString(lastTouch),
		NextRenewal:         interfaceToDateString(nextRenewal),
		CriticalTicketCount: int(criticalTicketCount),
		OverdueTaskCount:    int(overdueTaskCount),
		ProductionStatus:    textToPtr(productionStatus),
		Churn:               churn.Valid && churn.Bool,
		HealthStatus:        healthStatus,
		RiskSignals:         riskSignals,
		CsmHealthScore:      csmHealthScorePtr,
		AvgSentiment:        float64(avgSentiment),
	}
}

func numericToFloat64(n pgtype.Numeric) float64 {
	if f, err := n.Float64Value(); err == nil && f.Valid {
		return f.Float64
	}
	return 0
}

func numericToFloat64Iface(n interface{}) float64 {
	switch v := n.(type) {
	case pgtype.Numeric:
		return numericToFloat64(v)
	case float64:
		return v
	case int64:
		return float64(v)
	default:
		return 0
	}
}

func textToString(t pgtype.Text) string {
	if t.Valid {
		return t.String
	}
	return ""
}

func timestamptzToString(t pgtype.Timestamptz) string {
	if t.Valid {
		return t.Time.Format(time.RFC3339)
	}
	return ""
}

func timestamptzToStringPtr(t pgtype.Timestamptz) *string {
	if t.Valid {
		s := t.Time.Format(time.RFC3339)
		return &s
	}
	return nil
}

func interfaceToTime(v interface{}) *time.Time {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case time.Time:
		return &t
	case pgtype.Timestamptz:
		if t.Valid {
			return &t.Time
		}
	}
	return nil
}

func interfaceToTimeString(v interface{}) *string {
	t := interfaceToTime(v)
	if t != nil {
		s := t.Format(time.RFC3339)
		return &s
	}
	return nil
}

func interfaceToDateString(v interface{}) *string {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case time.Time:
		s := t.Format("2006-01-02")
		return &s
	case pgtype.Date:
		if t.Valid {
			s := t.Time.Format("2006-01-02")
			return &s
		}
	}
	return nil
}

// handleListCSMOwners returns a list of distinct CSM owner names for filter options
//
//	@Summary		List CSM owners
//	@Description	Returns a list of distinct Customer Success Manager owner names for use in filter dropdowns
//	@Tags			dashboard
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{array}		string				"List of CSM owner names"
//	@Failure		401	{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to list CSM owners"
//	@Router			/filter-options/csm-owners [get]
func (s *Server) handleListCSMOwners(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	rows, err := s.queries.ListCSMOwners(ctx)
	if err != nil {
		s.logger.Error("failed to list CSM owners", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to list CSM owners")
		return
	}

	// Extract just the names
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Name.Valid && row.Name.String != "" {
			names = append(names, row.Name.String)
		}
	}

	s.jsonResponse(w, http.StatusOK, names)
}

// handleListCSEOwners returns a list of distinct CSE owner names for filter options
//
//	@Summary		List CSE owners
//	@Description	Returns a list of distinct Customer Success Engineer owner names for use in filter dropdowns
//	@Tags			dashboard
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{array}		string				"List of CSE owner names"
//	@Failure		401	{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to list CSE owners"
//	@Router			/filter-options/cse-owners [get]
func (s *Server) handleListCSEOwners(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	rows, err := s.queries.ListCSEOwners(ctx)
	if err != nil {
		s.logger.Error("failed to list CSE owners", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to list CSE owners")
		return
	}

	// Extract just the names
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Name.Valid && row.Name.String != "" {
			names = append(names, row.Name.String)
		}
	}

	s.jsonResponse(w, http.StatusOK, names)
}

// handleListCSAOwners returns a list of distinct CSA owner names for filter options
//
//	@Summary		List CSA owners
//	@Description	Returns a list of distinct Customer Success Architect owner names for use in filter dropdowns
//	@Tags			dashboard
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{array}		string				"List of CSA owner names"
//	@Failure		401	{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to list CSA owners"
//	@Router			/filter-options/csa-owners [get]
func (s *Server) handleListCSAOwners(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	rows, err := s.queries.ListCSAOwners(ctx)
	if err != nil {
		s.logger.Error("failed to list CSA owners", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to list CSA owners")
		return
	}

	// Extract just the names
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Name.Valid && row.Name.String != "" {
			names = append(names, row.Name.String)
		}
	}

	s.jsonResponse(w, http.StatusOK, names)
}

// handleListAccountOwners returns a list of distinct account owner names for filter options
//
//	@Summary		List account owners
//	@Description	Returns a list of distinct account owner names for use in filter dropdowns
//	@Tags			dashboard
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{array}		string				"List of account owner names"
//	@Failure		401	{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to list account owners"
//	@Router			/filter-options/account-owners [get]
func (s *Server) handleListAccountOwners(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	rows, err := s.queries.ListAccountOwners(ctx)
	if err != nil {
		s.logger.Error("failed to list account owners", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to list account owners")
		return
	}

	// Extract just the names
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Name.Valid && row.Name.String != "" {
			names = append(names, row.Name.String)
		}
	}

	s.jsonResponse(w, http.StatusOK, names)
}

// handleListProductOptions returns a list of distinct product family names for filter options
//
//	@Summary		List product options
//	@Description	Returns a list of distinct asset family names for use in the Products filter dropdown
//	@Tags			dashboard
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{array}		string				"List of product family names"
//	@Failure		401	{object}	docs.ErrorResponse	"Authentication required"
//	@Failure		500	{object}	docs.ErrorResponse	"Failed to list product options"
//	@Router			/filter-options/products [get]
func (s *Server) handleListProductOptions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	rows, err := s.queries.ListProductFamilyNames(ctx)
	if err != nil {
		s.logger.Error("failed to list product options", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to list product options")
		return
	}

	names := make([]string, 0, len(rows))
	for _, name := range rows {
		if name.Valid && name.String != "" {
			names = append(names, name.String)
		}
	}

	s.jsonResponse(w, http.StatusOK, names)
}
