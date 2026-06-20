package tools

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// mockQuerierForPortfolioStats implements the queries needed for portfolio stats tests
type mockQuerierForPortfolioStats struct {
	db.Querier
	portfolioSummary               *db.GetPortfolioSummaryRow
	portfolioSummaryErr            error
	portfolioSummaryByCompanies    *db.GetPortfolioSummaryByCompaniesRow
	portfolioSummaryByCompaniesErr error
}

func (m *mockQuerierForPortfolioStats) GetPortfolioSummary(ctx context.Context) (db.GetPortfolioSummaryRow, error) {
	if m.portfolioSummaryErr != nil {
		return db.GetPortfolioSummaryRow{}, m.portfolioSummaryErr
	}
	if m.portfolioSummary != nil {
		return *m.portfolioSummary, nil
	}
	return db.GetPortfolioSummaryRow{}, nil
}

func (m *mockQuerierForPortfolioStats) GetPortfolioSummaryByCompanies(ctx context.Context, companyIDs []pgtype.UUID) (db.GetPortfolioSummaryByCompaniesRow, error) {
	if m.portfolioSummaryByCompaniesErr != nil {
		return db.GetPortfolioSummaryByCompaniesRow{}, m.portfolioSummaryByCompaniesErr
	}
	if m.portfolioSummaryByCompanies != nil {
		return *m.portfolioSummaryByCompanies, nil
	}
	return db.GetPortfolioSummaryByCompaniesRow{}, nil
}

func TestGetPortfolioStats(t *testing.T) {
	tests := []struct {
		name            string
		mockSummary     *db.GetPortfolioSummaryRow
		mockErr         error
		wantTotalCount  int64
		wantAtRiskCount int64
		wantErr         bool
	}{
		{
			name: "successful portfolio stats retrieval",
			mockSummary: &db.GetPortfolioSummaryRow{
				TotalAccounts:       100,
				TotalArr:            numericFromTestFloat(10000000),
				AtRiskCount:         10,
				AtRiskArr:           numericFromTestFloat(1000000),
				NeedsAttentionCount: 20,
				NeedsAttentionArr:   numericFromTestFloat(2000000),
				HealthyCount:        70,
				HealthyArr:          numericFromTestFloat(7000000),
			},
			wantTotalCount:  100,
			wantAtRiskCount: 10,
			wantErr:         false,
		},
		{
			name: "empty portfolio",
			mockSummary: &db.GetPortfolioSummaryRow{
				TotalAccounts:       0,
				TotalArr:            pgtype.Numeric{},
				AtRiskCount:         0,
				AtRiskArr:           pgtype.Numeric{},
				NeedsAttentionCount: 0,
				NeedsAttentionArr:   pgtype.Numeric{},
				HealthyCount:        0,
				HealthyArr:          pgtype.Numeric{},
			},
			wantTotalCount:  0,
			wantAtRiskCount: 0,
			wantErr:         false,
		},
		{
			name:           "database error",
			mockErr:        context.DeadlineExceeded,
			wantTotalCount: 0,
			wantErr:        true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockQuerier := &mockQuerierForPortfolioStats{
				portfolioSummary:    tt.mockSummary,
				portfolioSummaryErr: tt.mockErr,
			}

			handler := NewPortfolioStatsHandler(mockQuerier, discardLogger())
			result, err := handler.Execute(context.Background(), nil)

			if tt.wantErr {
				if err == nil && (result == nil || !result.IsError) {
					t.Errorf("expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result == nil || result.Data == nil {
				t.Errorf("expected non-nil result data")
				return
			}

			output, ok := result.Data.(*PortfolioStatsOutput)
			if !ok {
				t.Errorf("expected PortfolioStatsOutput but got %T", result.Data)
				return
			}

			if int64(output.TotalAccounts) != tt.wantTotalCount {
				t.Errorf("totalAccounts = %d, want %d", output.TotalAccounts, tt.wantTotalCount)
			}

			if int64(output.HealthDistribution.AtRisk.Count) != tt.wantAtRiskCount {
				t.Errorf("atRiskCount = %d, want %d", output.HealthDistribution.AtRisk.Count, tt.wantAtRiskCount)
			}
		})
	}
}

// numericFromTestFloat creates a pgtype.Numeric for test data
func numericFromTestFloat(f float64) pgtype.Numeric {
	var n pgtype.Numeric
	n.Scan(f)
	return n
}
