package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type DashboardQueriesMock struct {
	mu sync.Mutex

	GetViewFunc                                        func(ctx context.Context, id pgtype.UUID) (db.View, error)
	GetPortfolioSummaryFunc                            func(ctx context.Context) (db.GetPortfolioSummaryRow, error)
	GetOverdueTasksTimeFilteredFunc                    func(ctx context.Context, params db.GetOverdueTasksTimeFilteredParams) ([]db.GetOverdueTasksTimeFilteredRow, error)
	GetCriticalTicketsTimeFilteredFunc                 func(ctx context.Context, params db.GetCriticalTicketsTimeFilteredParams) ([]db.GetCriticalTicketsTimeFilteredRow, error)
	GetTimeWindowSentimentFunc                         func(ctx context.Context, params db.GetTimeWindowSentimentParams) ([]db.GetTimeWindowSentimentRow, error)
	GetTimeWindowSentimentWithCompaniesFunc            func(ctx context.Context, params db.GetTimeWindowSentimentWithCompaniesParams) ([]db.GetTimeWindowSentimentWithCompaniesRow, error)
	GetMismatchCandidatesTimeFilteredFunc              func(ctx context.Context, params db.GetMismatchCandidatesTimeFilteredParams) ([]db.GetMismatchCandidatesTimeFilteredRow, error)
	GetMismatchCandidatesTimeFilteredWithCompaniesFunc func(ctx context.Context, params db.GetMismatchCandidatesTimeFilteredWithCompaniesParams) ([]db.GetMismatchCandidatesTimeFilteredWithCompaniesRow, error)
	GetAtRiskTimeFilteredBaseFunc                      func(ctx context.Context, params db.GetAtRiskTimeFilteredBaseParams) ([]db.GetAtRiskTimeFilteredBaseRow, error)
	GetAtRiskTimeFilteredBaseWithCompaniesFunc         func(ctx context.Context, params db.GetAtRiskTimeFilteredBaseWithCompaniesParams) ([]db.GetAtRiskTimeFilteredBaseWithCompaniesRow, error)

	// Track time window parameters passed to time-filtered methods
	LastTimeWindowStart pgtype.Timestamp
	LastTimeWindowEnd   pgtype.Timestamp
	LastCompanyIDs      []pgtype.UUID
}

func (m *DashboardQueriesMock) GetView(ctx context.Context, id pgtype.UUID) (db.View, error) {
	if m.GetViewFunc != nil {
		return m.GetViewFunc(ctx, id)
	}
	return db.View{}, nil
}

func (m *DashboardQueriesMock) GetPortfolioSummary(ctx context.Context) (db.GetPortfolioSummaryRow, error) {
	if m.GetPortfolioSummaryFunc != nil {
		return m.GetPortfolioSummaryFunc(ctx)
	}
	return db.GetPortfolioSummaryRow{}, nil
}

func (m *DashboardQueriesMock) GetPortfolioSummaryByCompanies(ctx context.Context, companyIDs []pgtype.UUID) (db.GetPortfolioSummaryByCompaniesRow, error) {
	return db.GetPortfolioSummaryByCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetOverdueTasks(ctx context.Context, limit int32) ([]db.GetOverdueTasksRow, error) {
	return []db.GetOverdueTasksRow{}, nil
}

func (m *DashboardQueriesMock) GetOverdueTasksByCompanies(ctx context.Context, params db.GetOverdueTasksByCompaniesParams) ([]db.GetOverdueTasksByCompaniesRow, error) {
	return []db.GetOverdueTasksByCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetOverdueTasksTimeFiltered(ctx context.Context, params db.GetOverdueTasksTimeFilteredParams) ([]db.GetOverdueTasksTimeFilteredRow, error) {
	if m.GetOverdueTasksTimeFilteredFunc != nil {
		return m.GetOverdueTasksTimeFilteredFunc(ctx, params)
	}
	m.mu.Lock()
	m.LastTimeWindowStart = params.Column2
	m.LastTimeWindowEnd = params.Column3
	m.mu.Unlock()
	return []db.GetOverdueTasksTimeFilteredRow{}, nil
}

func (m *DashboardQueriesMock) GetOverdueTasksTimeFilteredWithCompanies(ctx context.Context, params db.GetOverdueTasksTimeFilteredWithCompaniesParams) ([]db.GetOverdueTasksTimeFilteredWithCompaniesRow, error) {
	m.mu.Lock()
	m.LastCompanyIDs = params.Column1
	m.LastTimeWindowStart = params.Column3
	m.LastTimeWindowEnd = params.Column4
	m.mu.Unlock()
	return []db.GetOverdueTasksTimeFilteredWithCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetCriticalTickets(ctx context.Context, limit int32) ([]db.GetCriticalTicketsRow, error) {
	return []db.GetCriticalTicketsRow{}, nil
}

func (m *DashboardQueriesMock) GetCriticalTicketsByCompanies(ctx context.Context, params db.GetCriticalTicketsByCompaniesParams) ([]db.GetCriticalTicketsByCompaniesRow, error) {
	return []db.GetCriticalTicketsByCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetCriticalTicketsTimeFiltered(ctx context.Context, params db.GetCriticalTicketsTimeFilteredParams) ([]db.GetCriticalTicketsTimeFilteredRow, error) {
	if m.GetCriticalTicketsTimeFilteredFunc != nil {
		return m.GetCriticalTicketsTimeFilteredFunc(ctx, params)
	}
	return []db.GetCriticalTicketsTimeFilteredRow{}, nil
}

func (m *DashboardQueriesMock) GetCriticalTicketsTimeFilteredWithCompanies(ctx context.Context, params db.GetCriticalTicketsTimeFilteredWithCompaniesParams) ([]db.GetCriticalTicketsTimeFilteredWithCompaniesRow, error) {
	return []db.GetCriticalTicketsTimeFilteredWithCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetChurnFlaggedAccounts(ctx context.Context, limit int32) ([]db.GetChurnFlaggedAccountsRow, error) {
	return []db.GetChurnFlaggedAccountsRow{}, nil
}

func (m *DashboardQueriesMock) GetChurnFlaggedAccountsByCompanies(ctx context.Context, params db.GetChurnFlaggedAccountsByCompaniesParams) ([]db.GetChurnFlaggedAccountsByCompaniesRow, error) {
	return []db.GetChurnFlaggedAccountsByCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetTasksDueThisWeek(ctx context.Context, limit int32) ([]db.GetTasksDueThisWeekRow, error) {
	return []db.GetTasksDueThisWeekRow{}, nil
}

func (m *DashboardQueriesMock) GetTasksDueThisWeekByCompanies(ctx context.Context, params db.GetTasksDueThisWeekByCompaniesParams) ([]db.GetTasksDueThisWeekByCompaniesRow, error) {
	return []db.GetTasksDueThisWeekByCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetTasksDueThisWeekTimeFiltered(ctx context.Context, params db.GetTasksDueThisWeekTimeFilteredParams) ([]db.GetTasksDueThisWeekTimeFilteredRow, error) {
	m.mu.Lock()
	m.LastTimeWindowEnd = params.Column2
	m.mu.Unlock()
	return []db.GetTasksDueThisWeekTimeFilteredRow{}, nil
}

func (m *DashboardQueriesMock) GetTasksDueThisWeekTimeFilteredWithCompanies(ctx context.Context, params db.GetTasksDueThisWeekTimeFilteredWithCompaniesParams) ([]db.GetTasksDueThisWeekTimeFilteredWithCompaniesRow, error) {
	m.mu.Lock()
	m.LastCompanyIDs = params.Column1
	m.LastTimeWindowEnd = params.Column3
	m.mu.Unlock()
	return []db.GetTasksDueThisWeekTimeFilteredWithCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetUpcomingMeetings(ctx context.Context, limit int32) ([]db.GetUpcomingMeetingsRow, error) {
	return []db.GetUpcomingMeetingsRow{}, nil
}

func (m *DashboardQueriesMock) GetUpcomingMeetingsByCompanies(ctx context.Context, params db.GetUpcomingMeetingsByCompaniesParams) ([]db.GetUpcomingMeetingsByCompaniesRow, error) {
	return []db.GetUpcomingMeetingsByCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetUpcomingMeetingsTimeFiltered(ctx context.Context, params db.GetUpcomingMeetingsTimeFilteredParams) ([]db.GetUpcomingMeetingsTimeFilteredRow, error) {
	m.mu.Lock()
	m.LastTimeWindowEnd = params.Column2
	m.mu.Unlock()
	return []db.GetUpcomingMeetingsTimeFilteredRow{}, nil
}

func (m *DashboardQueriesMock) GetUpcomingMeetingsTimeFilteredWithCompanies(ctx context.Context, params db.GetUpcomingMeetingsTimeFilteredWithCompaniesParams) ([]db.GetUpcomingMeetingsTimeFilteredWithCompaniesRow, error) {
	m.mu.Lock()
	m.LastCompanyIDs = params.Column1
	m.LastTimeWindowEnd = params.Column3
	m.mu.Unlock()
	return []db.GetUpcomingMeetingsTimeFilteredWithCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetRenewalsPipeline(ctx context.Context) ([]db.GetRenewalsPipelineRow, error) {
	return []db.GetRenewalsPipelineRow{}, nil
}

func (m *DashboardQueriesMock) GetRenewalsPipelineByCompanies(ctx context.Context, companyIDs []pgtype.UUID) ([]db.GetRenewalsPipelineByCompaniesRow, error) {
	return []db.GetRenewalsPipelineByCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetRenewalsPipelineBySentiment(ctx context.Context) ([]db.GetRenewalsPipelineBySentimentRow, error) {
	return []db.GetRenewalsPipelineBySentimentRow{}, nil
}

func (m *DashboardQueriesMock) GetRenewalsPipelineBySentimentByCompanies(ctx context.Context, companyIDs []pgtype.UUID) ([]db.GetRenewalsPipelineBySentimentByCompaniesRow, error) {
	return []db.GetRenewalsPipelineBySentimentByCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetTimeWindowSentiment(ctx context.Context, params db.GetTimeWindowSentimentParams) ([]db.GetTimeWindowSentimentRow, error) {
	if m.GetTimeWindowSentimentFunc != nil {
		return m.GetTimeWindowSentimentFunc(ctx, params)
	}
	m.mu.Lock()
	m.LastTimeWindowStart = params.Column1
	m.LastTimeWindowEnd = params.Column2
	m.mu.Unlock()
	return []db.GetTimeWindowSentimentRow{}, nil
}

func (m *DashboardQueriesMock) GetTimeWindowSentimentWithCompanies(ctx context.Context, params db.GetTimeWindowSentimentWithCompaniesParams) ([]db.GetTimeWindowSentimentWithCompaniesRow, error) {
	if m.GetTimeWindowSentimentWithCompaniesFunc != nil {
		return m.GetTimeWindowSentimentWithCompaniesFunc(ctx, params)
	}
	m.mu.Lock()
	m.LastCompanyIDs = params.Column1
	m.LastTimeWindowStart = params.Column2
	m.LastTimeWindowEnd = params.Column3
	m.mu.Unlock()
	return []db.GetTimeWindowSentimentWithCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetMismatchCandidatesTimeFiltered(ctx context.Context, params db.GetMismatchCandidatesTimeFilteredParams) ([]db.GetMismatchCandidatesTimeFilteredRow, error) {
	if m.GetMismatchCandidatesTimeFilteredFunc != nil {
		return m.GetMismatchCandidatesTimeFilteredFunc(ctx, params)
	}
	return []db.GetMismatchCandidatesTimeFilteredRow{}, nil
}

func (m *DashboardQueriesMock) GetMismatchCandidatesTimeFilteredWithCompanies(ctx context.Context, params db.GetMismatchCandidatesTimeFilteredWithCompaniesParams) ([]db.GetMismatchCandidatesTimeFilteredWithCompaniesRow, error) {
	if m.GetMismatchCandidatesTimeFilteredWithCompaniesFunc != nil {
		return m.GetMismatchCandidatesTimeFilteredWithCompaniesFunc(ctx, params)
	}
	return []db.GetMismatchCandidatesTimeFilteredWithCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetAtRiskTimeFilteredBase(ctx context.Context, params db.GetAtRiskTimeFilteredBaseParams) ([]db.GetAtRiskTimeFilteredBaseRow, error) {
	if m.GetAtRiskTimeFilteredBaseFunc != nil {
		return m.GetAtRiskTimeFilteredBaseFunc(ctx, params)
	}
	return []db.GetAtRiskTimeFilteredBaseRow{}, nil
}

func (m *DashboardQueriesMock) GetAtRiskTimeFilteredBaseWithCompanies(ctx context.Context, params db.GetAtRiskTimeFilteredBaseWithCompaniesParams) ([]db.GetAtRiskTimeFilteredBaseWithCompaniesRow, error) {
	if m.GetAtRiskTimeFilteredBaseWithCompaniesFunc != nil {
		return m.GetAtRiskTimeFilteredBaseWithCompaniesFunc(ctx, params)
	}
	return []db.GetAtRiskTimeFilteredBaseWithCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetRenewalsPipelineTimeFiltered(ctx context.Context, params db.GetRenewalsPipelineTimeFilteredParams) ([]db.GetRenewalsPipelineTimeFilteredRow, error) {
	return []db.GetRenewalsPipelineTimeFilteredRow{}, nil
}

func (m *DashboardQueriesMock) GetRenewalsPipelineTimeFilteredWithCompanies(ctx context.Context, params db.GetRenewalsPipelineTimeFilteredWithCompaniesParams) ([]db.GetRenewalsPipelineTimeFilteredWithCompaniesRow, error) {
	return []db.GetRenewalsPipelineTimeFilteredWithCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetSentimentRenewalsTimeFiltered(ctx context.Context, params db.GetSentimentRenewalsTimeFilteredParams) ([]db.GetSentimentRenewalsTimeFilteredRow, error) {
	return []db.GetSentimentRenewalsTimeFilteredRow{}, nil
}

func (m *DashboardQueriesMock) GetSentimentRenewalsTimeFilteredWithCompanies(ctx context.Context, params db.GetSentimentRenewalsTimeFilteredWithCompaniesParams) ([]db.GetSentimentRenewalsTimeFilteredWithCompaniesRow, error) {
	return []db.GetSentimentRenewalsTimeFilteredWithCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetMismatchesTimeFiltered(ctx context.Context, params db.GetMismatchesTimeFilteredParams) ([]db.GetMismatchesTimeFilteredRow, error) {
	return []db.GetMismatchesTimeFilteredRow{}, nil
}

func (m *DashboardQueriesMock) GetMismatchesTimeFilteredWithCompanies(ctx context.Context, params db.GetMismatchesTimeFilteredWithCompaniesParams) ([]db.GetMismatchesTimeFilteredWithCompaniesRow, error) {
	return []db.GetMismatchesTimeFilteredWithCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetHealthStatusMismatchesAll(ctx context.Context, limit int32) ([]db.GetHealthStatusMismatchesAllRow, error) {
	return []db.GetHealthStatusMismatchesAllRow{}, nil
}

func (m *DashboardQueriesMock) GetHealthStatusMismatchesAllByCompanies(ctx context.Context, params db.GetHealthStatusMismatchesAllByCompaniesParams) ([]db.GetHealthStatusMismatchesAllByCompaniesRow, error) {
	return []db.GetHealthStatusMismatchesAllByCompaniesRow{}, nil
}

func (m *DashboardQueriesMock) GetAtRiskTimeFiltered(ctx context.Context, params db.GetAtRiskTimeFilteredParams) ([]db.GetAtRiskTimeFilteredRow, error) {
	return []db.GetAtRiskTimeFilteredRow{}, nil
}

func (m *DashboardQueriesMock) GetAtRiskTimeFilteredWithCompanies(ctx context.Context, params db.GetAtRiskTimeFilteredWithCompaniesParams) ([]db.GetAtRiskTimeFilteredWithCompaniesRow, error) {
	return []db.GetAtRiskTimeFilteredWithCompaniesRow{}, nil
}

func TestViewConfigParsing(t *testing.T) {
	tests := []struct {
		name           string
		configJSON     string
		wantConditions int
		wantError      bool
	}{
		{
			name:           "empty config",
			configJSON:     `{}`,
			wantConditions: 0,
			wantError:      false,
		},
		{
			name:           "empty filters object",
			configJSON:     `{"filters": {"id": "test", "logic": "AND", "conditions": []}}`,
			wantConditions: 0,
			wantError:      false,
		},
		{
			name:           "single filter",
			configJSON:     `{"filters": {"id": "test", "logic": "AND", "conditions": [{"id": "1", "field": "health_status", "operator": "equals", "value": "at_risk"}]}}`,
			wantConditions: 1,
			wantError:      false,
		},
		{
			name:           "multiple filters",
			configJSON:     `{"filters": {"id": "test", "logic": "AND", "conditions": [{"id": "1", "field": "health_status", "operator": "equals", "value": "at_risk"}, {"id": "2", "field": "csm_owner", "operator": "equals", "value": "John Doe"}]}}`,
			wantConditions: 2,
			wantError:      false,
		},
		{
			name:           "with sort config",
			configJSON:     `{"filters": {"id": "test", "logic": "AND", "conditions": [{"id": "1", "field": "health_status", "operator": "equals", "value": "healthy"}]}, "sort": [{"field": "name", "direction": "asc"}]}`,
			wantConditions: 1,
			wantError:      false,
		},
		{
			name:           "invalid JSON",
			configJSON:     `{invalid}`,
			wantConditions: 0,
			wantError:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var vc ViewConfig
			err := json.Unmarshal([]byte(tt.configJSON), &vc)

			if tt.wantError {
				if err == nil {
					t.Errorf("expected error parsing config, got nil")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if len(vc.Filters.Conditions) != tt.wantConditions {
				t.Errorf("got %d conditions, want %d", len(vc.Filters.Conditions), tt.wantConditions)
			}
		})
	}
}

func TestHandleCSMDashboard_InvalidViewID(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger)

	req := httptest.NewRequest(http.MethodGet, "/api/dashboard/csm?viewId=not-a-uuid", nil)
	rr := httptest.NewRecorder()

	server.handleCSMDashboard(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, rr.Code)
	}

	var response map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}
	if response["error"] != "invalid viewId format" {
		t.Errorf("unexpected error message: %q", response["error"])
	}
}

func TestHandleCSMDashboard_ViewNotFound(t *testing.T) {
	mockDB := &DashboardQueriesMock{
		GetViewFunc: func(ctx context.Context, id pgtype.UUID) (db.View, error) {
			return db.View{}, pgx.ErrNoRows
		},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger, WithDashboardQueries(mockDB))

	req := httptest.NewRequest(http.MethodGet, "/api/dashboard/csm?viewId=01234567-89ab-cdef-fedc-ba9876543210", nil)
	rr := httptest.NewRecorder()

	server.handleCSMDashboard(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, rr.Code)
	}

	var response map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}
	if response["error"] != "view not found" {
		t.Errorf("unexpected error message: %q", response["error"])
	}
}

func TestResolveViewToCompanyIDs_NoFilters(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger)

	ids, applied, err := server.resolveViewToCompanyIDs(context.Background(), json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if applied {
		t.Error("expected filterApplied to be false")
	}
	if ids != nil {
		t.Errorf("expected nil ids, got %v", ids)
	}
}

func TestResolveViewToCompanyIDs_EmptyResults(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	resolver := func(ctx context.Context, config json.RawMessage) ([]pgtype.UUID, bool, error) {
		// Verify the config contains conditions
		var vc ViewConfig
		if err := json.Unmarshal(config, &vc); err != nil {
			t.Fatalf("failed to parse config: %v", err)
		}
		if len(vc.Filters.Conditions) == 0 {
			t.Fatal("expected conditions in config")
		}
		return []pgtype.UUID{}, true, nil
	}
	server := NewServer(nil, logger, WithViewCompanyResolver(resolver))

	config := json.RawMessage(`{"filters": {"logic": "AND", "conditions": [{"field": "health_status", "operator": "equals", "value": "at_risk"}]}}`)
	ids, applied, err := server.resolveViewToCompanyIDs(context.Background(), config)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !applied {
		t.Error("expected filterApplied to be true")
	}
	if len(ids) != 0 {
		t.Errorf("expected empty ids, got %v", ids)
	}
}

func TestBuildAtRiskAccount(t *testing.T) {
	tests := []struct {
		name             string
		csmHealthScore   pgtype.Int4
		avgSentiment     float32
		slopePerWeek     float32
		churn            pgtype.Bool
		criticalCount    int32
		overdueCount     int32
		productionStatus pgtype.Text
		maxSeverity      float32
		wantSignals      []string
	}{
		{
			name:           "low health score",
			csmHealthScore: pgtype.Int4{Int32: 2, Valid: true},
			avgSentiment:   0.1,
			slopePerWeek:   0.0,
			wantSignals:    []string{"Low Health Score"},
		},
		{
			name:           "healthy score - no signal",
			csmHealthScore: pgtype.Int4{Int32: 4, Valid: true},
			avgSentiment:   0.1,
			slopePerWeek:   0.0,
			wantSignals:    []string{},
		},
		{
			name:         "negative sentiment",
			avgSentiment: -0.2,
			slopePerWeek: 0.0,
			wantSignals:  []string{"Negative Sentiment"},
		},
		{
			name:         "declining sentiment",
			avgSentiment: 0.0,
			slopePerWeek: -0.1,
			wantSignals:  []string{"Declining Sentiment"},
		},
		{
			name:        "churn flag",
			churn:       pgtype.Bool{Bool: true, Valid: true},
			wantSignals: []string{"Churn flag"},
		},
		{
			name:          "critical tickets",
			criticalCount: 3,
			wantSignals:   []string{"Critical tickets"},
		},
		{
			name:         "overdue tasks",
			overdueCount: 2,
			wantSignals:  []string{"Overdue tasks"},
		},
		{
			name:             "production stalled",
			productionStatus: pgtype.Text{String: "Stalled", Valid: true},
			wantSignals:      []string{"Production stalled"},
		},
		{
			name:        "high severity",
			maxSeverity: 0.8,
			wantSignals: []string{"High severity issues"},
		},
		{
			name:        "moderate severity",
			maxSeverity: 0.6,
			wantSignals: []string{"Moderate severity issues"},
		},
		{
			name:           "multiple signals",
			csmHealthScore: pgtype.Int4{Int32: 1, Valid: true},
			avgSentiment:   -0.2,
			churn:          pgtype.Bool{Bool: true, Valid: true},
			criticalCount:  2,
			wantSignals:    []string{"Low Health Score", "Negative Sentiment", "Churn flag", "Critical tickets"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := buildAtRiskAccount(
				pgtype.UUID{Valid: true},
				pgtype.Text{String: "Test Co", Valid: true},
				pgtype.Numeric{},
				nil, // lastTouch
				nil, // nextRenewal
				tt.criticalCount,
				tt.overdueCount,
				tt.productionStatus,
				tt.churn,
				"at_risk",
				tt.csmHealthScore,
				tt.avgSentiment,
				tt.slopePerWeek,
				tt.maxSeverity,
				pgtype.Text{},
				0,
				pgtype.Text{},
			)

			// Check that all expected signals are present
			for _, wantSignal := range tt.wantSignals {
				found := false
				for _, gotSignal := range account.RiskSignals {
					if gotSignal == wantSignal {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected signal %q not found in %v", wantSignal, account.RiskSignals)
				}
			}

			// Check that we don't have unexpected signals (allow for equal length for now)
			if len(account.RiskSignals) != len(tt.wantSignals) {
				t.Errorf("got %d signals %v, want %d signals %v",
					len(account.RiskSignals), account.RiskSignals,
					len(tt.wantSignals), tt.wantSignals)
			}
		})
	}
}

func TestViewSortParsing(t *testing.T) {
	configJSON := `{"filters": {"id": "test", "logic": "AND", "conditions": []}, "sort": [{"field": "arr", "direction": "desc"}]}`

	var vc ViewConfig
	err := json.Unmarshal([]byte(configJSON), &vc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(vc.Sort) == 0 {
		t.Fatal("expected sort to have at least one element")
	}

	if vc.Sort[0].Field != "arr" {
		t.Errorf("got sort.field %q, want %q", vc.Sort[0].Field, "arr")
	}

	if vc.Sort[0].Direction != "desc" {
		t.Errorf("got sort.direction %q, want %q", vc.Sort[0].Direction, "desc")
	}
}

// Tests for time filter handler validation
func TestHandleCSMDashboard_InvalidDaysParameter(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger)

	tests := []struct {
		name      string
		days      string
		wantError string
	}{
		{
			name:      "invalid days value (15)",
			days:      "15",
			wantError: "invalid days parameter: must be 7, 30, 60, 90, or 120",
		},
		{
			name:      "invalid days value (not a number)",
			days:      "abc",
			wantError: "invalid days parameter: must be 7, 30, 60, 90, or 120",
		},
		{
			name:      "negative days",
			days:      "-7",
			wantError: "invalid days parameter: must be 7, 30, 60, 90, or 120",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/dashboard/csm?days="+tt.days, nil)
			rr := httptest.NewRecorder()

			server.handleCSMDashboard(rr, req)

			if rr.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d", http.StatusBadRequest, rr.Code)
			}

			var response map[string]string
			if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
				t.Fatalf("failed to parse response: %v", err)
			}
			if response["error"] != tt.wantError {
				t.Errorf("got error %q, want %q", response["error"], tt.wantError)
			}
		})
	}
}

func TestHandleCSMDashboard_InvalidDateFormat(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger)

	tests := []struct {
		name      string
		url       string
		wantError string
	}{
		{
			name:      "invalid start date format",
			url:       "/api/dashboard/csm?start=2024/01/01&end=2024-01-31",
			wantError: "invalid start date format: use YYYY-MM-DD",
		},
		{
			name:      "invalid end date format",
			url:       "/api/dashboard/csm?start=2024-01-01&end=01-31-2024",
			wantError: "invalid end date format: use YYYY-MM-DD",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			rr := httptest.NewRecorder()

			server.handleCSMDashboard(rr, req)

			if rr.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d", http.StatusBadRequest, rr.Code)
			}

			var response map[string]string
			if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
				t.Fatalf("failed to parse response: %v", err)
			}
			if response["error"] != tt.wantError {
				t.Errorf("got error %q, want %q", response["error"], tt.wantError)
			}
		})
	}
}

func TestHandleCSMDashboard_EndBeforeStart(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger)

	req := httptest.NewRequest(http.MethodGet, "/api/dashboard/csm?start=2024-02-01&end=2024-01-01", nil)
	rr := httptest.NewRecorder()

	server.handleCSMDashboard(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, rr.Code)
	}

	var response map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}
	if response["error"] != "invalid date range: end must be on or after start" {
		t.Errorf("unexpected error message: %q", response["error"])
	}
}

func TestHandleCSMDashboard_DefaultTimeWindow(t *testing.T) {
	mockDB := &DashboardQueriesMock{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger, WithDashboardQueries(mockDB))

	before := time.Now()
	req := httptest.NewRequest(http.MethodGet, "/api/dashboard/csm", nil)
	rr := httptest.NewRecorder()

	server.handleCSMDashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rr.Code)
	}

	after := time.Now()
	if !mockDB.LastTimeWindowStart.Valid || !mockDB.LastTimeWindowEnd.Valid {
		t.Fatalf("expected time window to be set")
	}
	if mockDB.LastTimeWindowEnd.Time.Before(before) || mockDB.LastTimeWindowEnd.Time.After(after) {
		t.Errorf("expected window end to be near now, got %v", mockDB.LastTimeWindowEnd.Time)
	}

	duration := mockDB.LastTimeWindowEnd.Time.Sub(mockDB.LastTimeWindowStart.Time)
	if duration < 119*24*time.Hour || duration > 121*24*time.Hour {
		t.Errorf("expected ~120 day window, got %v", duration)
	}
}

func TestHandleCSMDashboard_DaysParamApplied(t *testing.T) {
	mockDB := &DashboardQueriesMock{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger, WithDashboardQueries(mockDB))

	before := time.Now()
	req := httptest.NewRequest(http.MethodGet, "/api/dashboard/csm?days=30", nil)
	rr := httptest.NewRecorder()

	server.handleCSMDashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rr.Code)
	}

	after := time.Now()
	if mockDB.LastTimeWindowEnd.Time.Before(before) || mockDB.LastTimeWindowEnd.Time.After(after) {
		t.Errorf("expected window end to be near now, got %v", mockDB.LastTimeWindowEnd.Time)
	}

	duration := mockDB.LastTimeWindowEnd.Time.Sub(mockDB.LastTimeWindowStart.Time)
	if duration < 29*24*time.Hour || duration > 31*24*time.Hour {
		t.Errorf("expected ~30 day window, got %v", duration)
	}
}

func TestHandleCSMDashboard_CustomRangeOverridesDays(t *testing.T) {
	mockDB := &DashboardQueriesMock{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger, WithDashboardQueries(mockDB))

	req := httptest.NewRequest(http.MethodGet, "/api/dashboard/csm?days=30&start=2024-01-01&end=2024-01-31", nil)
	rr := httptest.NewRecorder()

	server.handleCSMDashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rr.Code)
	}

	start := mockDB.LastTimeWindowStart.Time
	end := mockDB.LastTimeWindowEnd.Time
	if !start.Equal(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("expected start date 2024-01-01, got %v", start)
	}
	if !end.Equal(time.Date(2024, 1, 31, 23, 59, 59, 999999999, time.UTC)) {
		t.Errorf("expected end date 2024-01-31 end of day, got %v", end)
	}
}

func TestHandleCSMDashboard_ViewIDAndDaysUsesCompanyFilter(t *testing.T) {
	mockCompanyID := pgtype.UUID{Bytes: [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}, Valid: true}
	mockDB := &DashboardQueriesMock{
		GetViewFunc: func(ctx context.Context, id pgtype.UUID) (db.View, error) {
			return db.View{Config: json.RawMessage(`{"filters":{"logic":"AND","conditions":[{"field":"health_status","operator":"equals","value":"at_risk"}]}}`)}, nil
		},
	}
	resolver := func(ctx context.Context, config json.RawMessage) ([]pgtype.UUID, bool, error) {
		return []pgtype.UUID{mockCompanyID}, true, nil
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger, WithDashboardQueries(mockDB), WithViewCompanyResolver(resolver))

	req := httptest.NewRequest(http.MethodGet, "/api/dashboard/csm?viewId=01234567-89ab-cdef-fedc-ba9876543210&days=7", nil)
	rr := httptest.NewRecorder()

	server.handleCSMDashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rr.Code)
	}

	if len(mockDB.LastCompanyIDs) != 1 {
		t.Fatalf("expected 1 company ID, got %d", len(mockDB.LastCompanyIDs))
	}
	if mockDB.LastCompanyIDs[0] != mockCompanyID {
		t.Errorf("expected company ID to be passed through")
	}
}

func TestHandleCSMDashboard_UsesSharedTimeWindowSentiment(t *testing.T) {
	companyID := pgtype.UUID{Bytes: [16]byte{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}, Valid: true}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mockDB := &DashboardQueriesMock{
		GetTimeWindowSentimentFunc: func(ctx context.Context, params db.GetTimeWindowSentimentParams) ([]db.GetTimeWindowSentimentRow, error) {
			return []db.GetTimeWindowSentimentRow{
				{
					CompanyID:    companyID,
					AvgSentiment: -0.4,
					SlopePerWeek: -0.12,
				},
			}, nil
		},
		GetMismatchCandidatesTimeFilteredFunc: func(ctx context.Context, params db.GetMismatchCandidatesTimeFilteredParams) ([]db.GetMismatchCandidatesTimeFilteredRow, error) {
			return []db.GetMismatchCandidatesTimeFilteredRow{
				{
					ID:             companyID,
					Name:           pgtype.Text{String: "Acme", Valid: true},
					CsmStatus:      "healthy",
					CsmHealthScore: pgtype.Int4{Int32: 4, Valid: true},
				},
			}, nil
		},
		GetAtRiskTimeFilteredBaseFunc: func(ctx context.Context, params db.GetAtRiskTimeFilteredBaseParams) ([]db.GetAtRiskTimeFilteredBaseRow, error) {
			return []db.GetAtRiskTimeFilteredBaseRow{
				{
					ID:             companyID,
					Name:           pgtype.Text{String: "Acme", Valid: true},
					HealthStatus:   "needs_attention",
					CsmHealthScore: pgtype.Int4{Int32: 2, Valid: true},
				},
			}, nil
		},
	}
	server := NewServer(nil, logger, WithDashboardQueries(mockDB))

	req := httptest.NewRequest(http.MethodGet, "/api/dashboard/csm?start=2024-01-01&end=2024-01-31", nil)
	rr := httptest.NewRecorder()

	server.handleCSMDashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rr.Code)
	}

	var response CSMDashboardResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if len(response.HealthMismatches) != 1 {
		t.Fatalf("expected 1 health mismatch, got %d", len(response.HealthMismatches))
	}
	if response.HealthMismatches[0].SentimentStatus != "at_risk" {
		t.Fatalf("expected sentiment status at_risk, got %q", response.HealthMismatches[0].SentimentStatus)
	}
	if got := response.HealthMismatches[0].AvgSentiment; got < -0.401 || got > -0.399 {
		t.Fatalf("expected mismatch avg sentiment near -0.4, got %v", got)
	}

	if len(response.AtRiskAccounts) != 1 {
		t.Fatalf("expected 1 at-risk account, got %d", len(response.AtRiskAccounts))
	}
	if got := response.AtRiskAccounts[0].AvgSentiment; got < -0.401 || got > -0.399 {
		t.Fatalf("expected at-risk avg sentiment near -0.4, got %v", got)
	}
}

func TestHandleCSMDashboard_ParallelizesIndependentQueries(t *testing.T) {
	delay := 100 * time.Millisecond
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mockDB := &DashboardQueriesMock{
		GetPortfolioSummaryFunc: func(ctx context.Context) (db.GetPortfolioSummaryRow, error) {
			time.Sleep(delay)
			return db.GetPortfolioSummaryRow{}, nil
		},
		GetOverdueTasksTimeFilteredFunc: func(ctx context.Context, params db.GetOverdueTasksTimeFilteredParams) ([]db.GetOverdueTasksTimeFilteredRow, error) {
			time.Sleep(delay)
			return []db.GetOverdueTasksTimeFilteredRow{}, nil
		},
		GetCriticalTicketsTimeFilteredFunc: func(ctx context.Context, params db.GetCriticalTicketsTimeFilteredParams) ([]db.GetCriticalTicketsTimeFilteredRow, error) {
			time.Sleep(delay)
			return []db.GetCriticalTicketsTimeFilteredRow{}, nil
		},
		GetTimeWindowSentimentFunc: func(ctx context.Context, params db.GetTimeWindowSentimentParams) ([]db.GetTimeWindowSentimentRow, error) {
			time.Sleep(delay)
			return []db.GetTimeWindowSentimentRow{}, nil
		},
		GetMismatchCandidatesTimeFilteredFunc: func(ctx context.Context, params db.GetMismatchCandidatesTimeFilteredParams) ([]db.GetMismatchCandidatesTimeFilteredRow, error) {
			time.Sleep(delay)
			return []db.GetMismatchCandidatesTimeFilteredRow{}, nil
		},
		GetAtRiskTimeFilteredBaseFunc: func(ctx context.Context, params db.GetAtRiskTimeFilteredBaseParams) ([]db.GetAtRiskTimeFilteredBaseRow, error) {
			time.Sleep(delay)
			return []db.GetAtRiskTimeFilteredBaseRow{}, nil
		},
	}
	server := NewServer(nil, logger, WithDashboardQueries(mockDB))

	req := httptest.NewRequest(http.MethodGet, "/api/dashboard/csm?days=30", nil)
	rr := httptest.NewRecorder()

	start := time.Now()
	server.handleCSMDashboard(rr, req)
	elapsed := time.Since(start)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rr.Code)
	}

	if elapsed >= 300*time.Millisecond {
		t.Fatalf("expected concurrent dashboard loading, took %v", elapsed)
	}
}

func TestValidDaysParameters(t *testing.T) {
	// Test that valid days parameters are accepted by the CalculateTimeWindow function
	// This is a more robust test than testing the handler directly (which requires DB mocking)
	validDays := []string{"7", "30", "60", "90", "120"}
	for _, days := range validDays {
		t.Run("days="+days, func(t *testing.T) {
			tw, err := CalculateTimeWindow(days, "", "")
			if err != nil {
				t.Errorf("days=%s should be valid, got error: %v", days, err)
			}
			if tw == nil {
				t.Errorf("days=%s should return a time window, got nil", days)
			}
		})
	}
}

func TestCustomDateRangePrecedence(t *testing.T) {
	// Test that custom date range takes precedence over days parameter
	tw, err := CalculateTimeWindow("30", "2024-01-01", "2024-01-31")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should use custom range, not 30 days from now
	if tw.Start.Year() != 2024 || tw.Start.Month() != 1 || tw.Start.Day() != 1 {
		t.Errorf("expected start date 2024-01-01, got %v", tw.Start)
	}
}

func TestBuildAtRiskAccountSimple(t *testing.T) {
	tests := []struct {
		name             string
		csmHealthScore   pgtype.Int4
		avgSentiment     float32
		slopePerWeek     float32
		churn            pgtype.Bool
		criticalCount    int32
		overdueCount     int32
		productionStatus pgtype.Text
		wantSignals      []string
	}{
		{
			name:           "low health score",
			csmHealthScore: pgtype.Int4{Int32: 2, Valid: true},
			avgSentiment:   0.1,
			slopePerWeek:   0.0,
			wantSignals:    []string{"Low Health Score"},
		},
		{
			name:           "healthy score - no signal",
			csmHealthScore: pgtype.Int4{Int32: 4, Valid: true},
			avgSentiment:   0.1,
			slopePerWeek:   0.0,
			wantSignals:    []string{},
		},
		{
			name:         "negative sentiment",
			avgSentiment: -0.2,
			slopePerWeek: 0.0,
			wantSignals:  []string{"Negative Sentiment"},
		},
		{
			name:         "declining sentiment",
			avgSentiment: 0.0,
			slopePerWeek: -0.1,
			wantSignals:  []string{"Declining Sentiment"},
		},
		{
			name:        "churn flag",
			churn:       pgtype.Bool{Bool: true, Valid: true},
			wantSignals: []string{"Churn flag"},
		},
		{
			name:          "critical tickets",
			criticalCount: 3,
			wantSignals:   []string{"Critical tickets"},
		},
		{
			name:         "overdue tasks",
			overdueCount: 2,
			wantSignals:  []string{"Overdue tasks"},
		},
		{
			name:             "production stalled",
			productionStatus: pgtype.Text{String: "Stalled", Valid: true},
			wantSignals:      []string{"Production stalled"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := buildAtRiskAccountSimple(
				pgtype.UUID{Valid: true},
				pgtype.Text{String: "Test Co", Valid: true},
				pgtype.Numeric{},
				nil, // lastTouch
				nil, // nextRenewal
				tt.criticalCount,
				tt.overdueCount,
				tt.productionStatus,
				tt.churn,
				"at_risk",
				tt.csmHealthScore,
				tt.avgSentiment,
				tt.slopePerWeek,
			)

			// Check that all expected signals are present
			for _, wantSignal := range tt.wantSignals {
				found := false
				for _, gotSignal := range account.RiskSignals {
					if gotSignal == wantSignal {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected signal %q not found in %v", wantSignal, account.RiskSignals)
				}
			}

			// Check that we don't have unexpected signals
			if len(account.RiskSignals) != len(tt.wantSignals) {
				t.Errorf("got %d signals %v, want %d signals %v",
					len(account.RiskSignals), account.RiskSignals,
					len(tt.wantSignals), tt.wantSignals)
			}

			// Verify that severity fields are zero (not set in simple version)
			if account.MaxSeverityScore != 0 {
				t.Errorf("expected MaxSeverityScore to be 0, got %f", account.MaxSeverityScore)
			}
		})
	}
}
