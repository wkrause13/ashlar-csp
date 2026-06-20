package tools

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// discardLogger returns a logger that discards all output
func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// mockQuerierForFilterAccounts implements the queries needed for filter accounts tests
type mockQuerierForFilterAccounts struct {
	db.Querier
	filterResults      []db.FilterAccountsForInsightsRow
	filterErr          error
	filterWithScope    []db.FilterAccountsForInsightsWithScopeRow
	filterWithScopeErr error
}

func (m *mockQuerierForFilterAccounts) FilterAccountsForInsights(ctx context.Context, params db.FilterAccountsForInsightsParams) ([]db.FilterAccountsForInsightsRow, error) {
	if m.filterErr != nil {
		return nil, m.filterErr
	}
	return m.filterResults, nil
}

func (m *mockQuerierForFilterAccounts) FilterAccountsForInsightsWithScope(ctx context.Context, params db.FilterAccountsForInsightsWithScopeParams) ([]db.FilterAccountsForInsightsWithScopeRow, error) {
	if m.filterWithScopeErr != nil {
		return nil, m.filterWithScopeErr
	}
	return m.filterWithScope, nil
}

func TestFilterAccounts(t *testing.T) {
	testUUID := pgtype.UUID{}
	testUUID.Scan("550e8400-e29b-41d4-a716-446655440000")

	tests := []struct {
		name          string
		input         *FilterAccountsInput
		mockResults   []db.FilterAccountsForInsightsRow
		mockErr       error
		wantCount     int
		wantFirstName string
		wantErr       bool
	}{
		{
			name:  "filter by health status at_risk",
			input: &FilterAccountsInput{HealthStatus: "at_risk"},
			mockResults: []db.FilterAccountsForInsightsRow{
				{
					ID:           testUUID,
					Name:         pgtype.Text{String: "Acme Corp", Valid: true},
					Arr:          numericFromTestFloat(100000),
					HealthStatus: "at_risk",
				},
				{
					ID:           testUUID,
					Name:         pgtype.Text{String: "Beta Inc", Valid: true},
					Arr:          numericFromTestFloat(200000),
					HealthStatus: "at_risk",
				},
			},
			wantCount:     2,
			wantFirstName: "Acme Corp",
			wantErr:       false,
		},
		{
			name: "filter by ARR range",
			input: &FilterAccountsInput{
				ARRMin: ptrFloat64(100000),
				ARRMax: ptrFloat64(500000),
			},
			mockResults: []db.FilterAccountsForInsightsRow{
				{
					ID:           testUUID,
					Name:         pgtype.Text{String: "Mid-Range Corp", Valid: true},
					Arr:          numericFromTestFloat(250000),
					HealthStatus: "healthy",
				},
			},
			wantCount:     1,
			wantFirstName: "Mid-Range Corp",
			wantErr:       false,
		},
		{
			name:  "filter with multiple health statuses",
			input: &FilterAccountsInput{HealthStatus: []string{"at_risk", "needs_attention"}},
			mockResults: []db.FilterAccountsForInsightsRow{
				{
					ID:           testUUID,
					Name:         pgtype.Text{String: "Warning Corp", Valid: true},
					Arr:          numericFromTestFloat(150000),
					HealthStatus: "needs_attention",
				},
			},
			wantCount:     1,
			wantFirstName: "Warning Corp",
			wantErr:       false,
		},
		{
			name:        "empty results",
			input:       &FilterAccountsInput{HealthStatus: "at_risk"},
			mockResults: []db.FilterAccountsForInsightsRow{},
			wantCount:   0,
			wantErr:     false,
		},
		{
			name:      "database error",
			input:     &FilterAccountsInput{},
			mockErr:   context.DeadlineExceeded,
			wantCount: 0,
			wantErr:   true,
		},
		{
			name: "filter by CSM owner",
			input: &FilterAccountsInput{
				CSMOwner: "Sarah",
			},
			mockResults: []db.FilterAccountsForInsightsRow{
				{
					ID:           testUUID,
					Name:         pgtype.Text{String: "Sarah's Account", Valid: true},
					Arr:          numericFromTestFloat(300000),
					HealthStatus: "healthy",
					CsmOwner:     pgtype.Text{String: "Sarah Chen", Valid: true},
				},
			},
			wantCount:     1,
			wantFirstName: "Sarah's Account",
			wantErr:       false,
		},
		{
			name: "filter by region",
			input: &FilterAccountsInput{
				Region: "EMEA",
			},
			mockResults: []db.FilterAccountsForInsightsRow{
				{
					ID:              testUUID,
					Name:            pgtype.Text{String: "Euro Corp", Valid: true},
					Arr:             numericFromTestFloat(400000),
					HealthStatus:    "healthy",
					TerritoryRegion: pgtype.Text{String: "EMEA", Valid: true},
				},
			},
			wantCount:     1,
			wantFirstName: "Euro Corp",
			wantErr:       false,
		},
		{
			name: "filter by renewal days",
			input: &FilterAccountsInput{
				RenewalDays: ptrInt(30),
			},
			mockResults: []db.FilterAccountsForInsightsRow{
				{
					ID:           testUUID,
					Name:         pgtype.Text{String: "Renewing Soon Corp", Valid: true},
					Arr:          numericFromTestFloat(500000),
					HealthStatus: "healthy",
				},
			},
			wantCount:     1,
			wantFirstName: "Renewing Soon Corp",
			wantErr:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockQuerier := &mockQuerierForFilterAccounts{
				filterResults: tt.mockResults,
				filterErr:     tt.mockErr,
			}

			handler := NewFilterAccountsHandler(mockQuerier, discardLogger())
			result, err := handler.Execute(context.Background(), tt.input)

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

			output, ok := result.Data.(*FilterAccountsOutput)
			if !ok {
				t.Errorf("expected FilterAccountsOutput but got %T", result.Data)
				return
			}

			if output.TotalCount != tt.wantCount {
				t.Errorf("totalCount = %d, want %d", output.TotalCount, tt.wantCount)
			}

			if tt.wantFirstName != "" && len(output.Accounts) > 0 {
				if output.Accounts[0].Name != tt.wantFirstName {
					t.Errorf("first account name = %s, want %s", output.Accounts[0].Name, tt.wantFirstName)
				}
			}
		})
	}
}

// Helper functions for creating pointers
func ptrFloat64(f float64) *float64 {
	return &f
}

func ptrInt(i int) *int {
	return &i
}
