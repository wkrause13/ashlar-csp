package api

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// dashboardQueries defines the minimal query surface needed by the CSM dashboard handler.
type dashboardQueries interface {
	GetView(ctx context.Context, id pgtype.UUID) (db.View, error)

	GetPortfolioSummary(ctx context.Context) (db.GetPortfolioSummaryRow, error)
	GetPortfolioSummaryByCompanies(ctx context.Context, companyIDs []pgtype.UUID) (db.GetPortfolioSummaryByCompaniesRow, error)
	GetOverdueTasks(ctx context.Context, limit int32) ([]db.GetOverdueTasksRow, error)
	GetOverdueTasksByCompanies(ctx context.Context, params db.GetOverdueTasksByCompaniesParams) ([]db.GetOverdueTasksByCompaniesRow, error)
	GetOverdueTasksTimeFiltered(ctx context.Context, params db.GetOverdueTasksTimeFilteredParams) ([]db.GetOverdueTasksTimeFilteredRow, error)
	GetOverdueTasksTimeFilteredWithCompanies(ctx context.Context, params db.GetOverdueTasksTimeFilteredWithCompaniesParams) ([]db.GetOverdueTasksTimeFilteredWithCompaniesRow, error)
	GetCriticalTickets(ctx context.Context, limit int32) ([]db.GetCriticalTicketsRow, error)
	GetCriticalTicketsByCompanies(ctx context.Context, params db.GetCriticalTicketsByCompaniesParams) ([]db.GetCriticalTicketsByCompaniesRow, error)
	GetCriticalTicketsTimeFiltered(ctx context.Context, params db.GetCriticalTicketsTimeFilteredParams) ([]db.GetCriticalTicketsTimeFilteredRow, error)
	GetCriticalTicketsTimeFilteredWithCompanies(ctx context.Context, params db.GetCriticalTicketsTimeFilteredWithCompaniesParams) ([]db.GetCriticalTicketsTimeFilteredWithCompaniesRow, error)
	GetChurnFlaggedAccounts(ctx context.Context, limit int32) ([]db.GetChurnFlaggedAccountsRow, error)
	GetChurnFlaggedAccountsByCompanies(ctx context.Context, params db.GetChurnFlaggedAccountsByCompaniesParams) ([]db.GetChurnFlaggedAccountsByCompaniesRow, error)
	GetTasksDueThisWeek(ctx context.Context, limit int32) ([]db.GetTasksDueThisWeekRow, error)
	GetTasksDueThisWeekByCompanies(ctx context.Context, params db.GetTasksDueThisWeekByCompaniesParams) ([]db.GetTasksDueThisWeekByCompaniesRow, error)
	GetTasksDueThisWeekTimeFiltered(ctx context.Context, params db.GetTasksDueThisWeekTimeFilteredParams) ([]db.GetTasksDueThisWeekTimeFilteredRow, error)
	GetTasksDueThisWeekTimeFilteredWithCompanies(ctx context.Context, params db.GetTasksDueThisWeekTimeFilteredWithCompaniesParams) ([]db.GetTasksDueThisWeekTimeFilteredWithCompaniesRow, error)
	GetUpcomingMeetings(ctx context.Context, limit int32) ([]db.GetUpcomingMeetingsRow, error)
	GetUpcomingMeetingsByCompanies(ctx context.Context, params db.GetUpcomingMeetingsByCompaniesParams) ([]db.GetUpcomingMeetingsByCompaniesRow, error)
	GetUpcomingMeetingsTimeFiltered(ctx context.Context, params db.GetUpcomingMeetingsTimeFilteredParams) ([]db.GetUpcomingMeetingsTimeFilteredRow, error)
	GetUpcomingMeetingsTimeFilteredWithCompanies(ctx context.Context, params db.GetUpcomingMeetingsTimeFilteredWithCompaniesParams) ([]db.GetUpcomingMeetingsTimeFilteredWithCompaniesRow, error)

	// Renewals pipeline - uses CURRENT_DATE, not affected by time filters
	GetRenewalsPipeline(ctx context.Context) ([]db.GetRenewalsPipelineRow, error)
	GetRenewalsPipelineByCompanies(ctx context.Context, companyIDs []pgtype.UUID) ([]db.GetRenewalsPipelineByCompaniesRow, error)
	GetRenewalsPipelineBySentiment(ctx context.Context) ([]db.GetRenewalsPipelineBySentimentRow, error)
	GetRenewalsPipelineBySentimentByCompanies(ctx context.Context, companyIDs []pgtype.UUID) ([]db.GetRenewalsPipelineBySentimentByCompaniesRow, error)
	GetTimeWindowSentiment(ctx context.Context, params db.GetTimeWindowSentimentParams) ([]db.GetTimeWindowSentimentRow, error)
	GetTimeWindowSentimentWithCompanies(ctx context.Context, params db.GetTimeWindowSentimentWithCompaniesParams) ([]db.GetTimeWindowSentimentWithCompaniesRow, error)
	GetMismatchCandidatesTimeFiltered(ctx context.Context, params db.GetMismatchCandidatesTimeFilteredParams) ([]db.GetMismatchCandidatesTimeFilteredRow, error)
	GetMismatchCandidatesTimeFilteredWithCompanies(ctx context.Context, params db.GetMismatchCandidatesTimeFilteredWithCompaniesParams) ([]db.GetMismatchCandidatesTimeFilteredWithCompaniesRow, error)
	GetAtRiskTimeFilteredBase(ctx context.Context, params db.GetAtRiskTimeFilteredBaseParams) ([]db.GetAtRiskTimeFilteredBaseRow, error)
	GetAtRiskTimeFilteredBaseWithCompanies(ctx context.Context, params db.GetAtRiskTimeFilteredBaseWithCompaniesParams) ([]db.GetAtRiskTimeFilteredBaseWithCompaniesRow, error)
	GetMismatchesTimeFiltered(ctx context.Context, params db.GetMismatchesTimeFilteredParams) ([]db.GetMismatchesTimeFilteredRow, error)
	GetMismatchesTimeFilteredWithCompanies(ctx context.Context, params db.GetMismatchesTimeFilteredWithCompaniesParams) ([]db.GetMismatchesTimeFilteredWithCompaniesRow, error)
	GetHealthStatusMismatchesAll(ctx context.Context, limit int32) ([]db.GetHealthStatusMismatchesAllRow, error)
	GetHealthStatusMismatchesAllByCompanies(ctx context.Context, params db.GetHealthStatusMismatchesAllByCompaniesParams) ([]db.GetHealthStatusMismatchesAllByCompaniesRow, error)
	GetAtRiskTimeFiltered(ctx context.Context, params db.GetAtRiskTimeFilteredParams) ([]db.GetAtRiskTimeFilteredRow, error)
	GetAtRiskTimeFilteredWithCompanies(ctx context.Context, params db.GetAtRiskTimeFilteredWithCompaniesParams) ([]db.GetAtRiskTimeFilteredWithCompaniesRow, error)
}
