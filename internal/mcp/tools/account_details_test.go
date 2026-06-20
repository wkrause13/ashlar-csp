package tools

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// mockQuerierForAccountDetails implements the queries needed for account details tests
type mockQuerierForAccountDetails struct {
	db.Querier
	accountDetails    []db.GetAccountDetailsForInsightsRow
	accountDetailsErr error
	resolvedID        pgtype.UUID
	resolveErr        error
}

func (m *mockQuerierForAccountDetails) GetAccountDetailsForInsights(ctx context.Context, accountIDs []pgtype.UUID) ([]db.GetAccountDetailsForInsightsRow, error) {
	if m.accountDetailsErr != nil {
		return nil, m.accountDetailsErr
	}
	return m.accountDetails, nil
}

func (m *mockQuerierForAccountDetails) ResolveCompanyNameToID(ctx context.Context, name string) (pgtype.UUID, error) {
	if m.resolveErr != nil {
		return pgtype.UUID{}, m.resolveErr
	}
	return m.resolvedID, nil
}

func TestGetAccountDetails(t *testing.T) {
	testUUID := pgtype.UUID{}
	testUUID.Scan("550e8400-e29b-41d4-a716-446655440000")

	tests := []struct {
		name           string
		input          *AccountDetailsInput
		mockDetails    []db.GetAccountDetailsForInsightsRow
		mockErr        error
		mockResolveID  pgtype.UUID
		mockResolveErr error
		wantCount      int
		wantFirstName  string
		wantErr        bool
	}{
		{
			name:  "get single account by UUID",
			input: &AccountDetailsInput{AccountIDs: []string{"550e8400-e29b-41d4-a716-446655440000"}},
			mockDetails: []db.GetAccountDetailsForInsightsRow{
				{
					ID:                  testUUID,
					Name:                pgtype.Text{String: "Acme Corp", Valid: true},
					HealthStatus:        "at_risk",
					Arr:                 numericFromTestFloat(500000),
					Website:             pgtype.Text{String: "https://acme.com", Valid: true},
					CsmOwner:            pgtype.Text{String: "Sarah Chen", Valid: true},
					ZendeskOpenCount:    3,
					GithubOpenCount:     2,
					InteractionCount30d: 15,
				},
			},
			wantCount:     1,
			wantFirstName: "Acme Corp",
			wantErr:       false,
		},
		{
			name:  "get multiple accounts",
			input: &AccountDetailsInput{AccountIDs: []string{"uuid-1", "uuid-2"}},
			mockDetails: []db.GetAccountDetailsForInsightsRow{
				{
					ID:           testUUID,
					Name:         pgtype.Text{String: "Acme Corp", Valid: true},
					HealthStatus: "at_risk",
					Arr:          numericFromTestFloat(500000),
				},
				{
					ID:           testUUID,
					Name:         pgtype.Text{String: "Beta Inc", Valid: true},
					HealthStatus: "healthy",
					Arr:          numericFromTestFloat(300000),
				},
			},
			mockResolveID: testUUID,
			wantCount:     2,
			wantFirstName: "Acme Corp",
			wantErr:       false,
		},
		{
			name:          "get account by name resolution",
			input:         &AccountDetailsInput{AccountIDs: []string{"Acme Corp"}},
			mockResolveID: testUUID,
			mockDetails: []db.GetAccountDetailsForInsightsRow{
				{
					ID:           testUUID,
					Name:         pgtype.Text{String: "Acme Corp", Valid: true},
					HealthStatus: "at_risk",
					Arr:          numericFromTestFloat(500000),
				},
			},
			wantCount:     1,
			wantFirstName: "Acme Corp",
			wantErr:       false,
		},
		{
			name:    "empty account IDs",
			input:   &AccountDetailsInput{AccountIDs: []string{}},
			wantErr: true,
		},
		{
			name:    "too many account IDs",
			input:   &AccountDetailsInput{AccountIDs: []string{"1", "2", "3", "4", "5", "6"}},
			wantErr: true,
		},
		{
			name:           "account not found by name",
			input:          &AccountDetailsInput{AccountIDs: []string{"Nonexistent Corp"}},
			mockResolveErr: context.DeadlineExceeded,
			wantErr:        true,
		},
		{
			name:    "database error",
			input:   &AccountDetailsInput{AccountIDs: []string{"550e8400-e29b-41d4-a716-446655440000"}},
			mockErr: context.DeadlineExceeded,
			wantErr: true,
		},
		{
			name:        "empty results from database",
			input:       &AccountDetailsInput{AccountIDs: []string{"550e8400-e29b-41d4-a716-446655440000"}},
			mockDetails: []db.GetAccountDetailsForInsightsRow{},
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockQuerier := &mockQuerierForAccountDetails{
				accountDetails:    tt.mockDetails,
				accountDetailsErr: tt.mockErr,
				resolvedID:        tt.mockResolveID,
				resolveErr:        tt.mockResolveErr,
			}

			handler := NewAccountDetailsHandler(mockQuerier, nil)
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

			output, ok := result.Data.(*AccountDetailsOutput)
			if !ok {
				t.Errorf("expected AccountDetailsOutput but got %T", result.Data)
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
