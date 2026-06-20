package tools

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// mockAcctEnvironmentsQuerier implements AcctEnvironmentsQuerier for testing
type mockAcctEnvironmentsQuerier struct {
	db.Querier
	environments    []db.ListEnvironmentsByCompanyRow
	environmentsErr error
	products        map[string][]db.ListProductsByEnvironmentRow // keyed by env UUID string
	clusters        map[string][]db.EnvironmentCluster           // keyed by env UUID string
	teams           map[string][]db.ListTeamsByEnvironmentRow    // keyed by env UUID string
}

func (m *mockAcctEnvironmentsQuerier) ListEnvironmentsByCompany(ctx context.Context, companyID pgtype.UUID) ([]db.ListEnvironmentsByCompanyRow, error) {
	if m.environmentsErr != nil {
		return nil, m.environmentsErr
	}
	return m.environments, nil
}

func (m *mockAcctEnvironmentsQuerier) ListProductsByEnvironment(ctx context.Context, environmentID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error) {
	key := formatUUID(environmentID)
	if m.products != nil {
		return m.products[key], nil
	}
	return nil, nil
}

func (m *mockAcctEnvironmentsQuerier) ListClustersByEnvironment(ctx context.Context, environmentID pgtype.UUID) ([]db.EnvironmentCluster, error) {
	key := formatUUID(environmentID)
	if m.clusters != nil {
		return m.clusters[key], nil
	}
	return nil, nil
}

func (m *mockAcctEnvironmentsQuerier) ListTeamsByEnvironment(ctx context.Context, environmentID pgtype.UUID) ([]db.ListTeamsByEnvironmentRow, error) {
	key := formatUUID(environmentID)
	if m.teams != nil {
		return m.teams[key], nil
	}
	return nil, nil
}

func TestAcctEnvironments(t *testing.T) {
	envUUID := pgtype.UUID{}
	envUUID.Scan("550e8400-e29b-41d4-a716-446655440000")

	prodUUID := pgtype.UUID{}
	prodUUID.Scan("660e8400-e29b-41d4-a716-446655440000")

	clusterUUID := pgtype.UUID{}
	clusterUUID.Scan("770e8400-e29b-41d4-a716-446655440000")

	teamUUID := pgtype.UUID{}
	teamUUID.Scan("880e8400-e29b-41d4-a716-446655440000")

	companyUUID := pgtype.UUID{}
	companyUUID.Scan("990e8400-e29b-41d4-a716-446655440000")

	envUUIDStr := formatUUID(envUUID)

	tests := []struct {
		name         string
		input        *AcctEnvironmentsInput
		environments []db.ListEnvironmentsByCompanyRow
		envErr       error
		products     map[string][]db.ListProductsByEnvironmentRow
		clusters     map[string][]db.EnvironmentCluster
		teams        map[string][]db.ListTeamsByEnvironmentRow
		wantEnvCount int
		wantIsError  bool
		wantErr      bool
	}{
		{
			name:  "valid environment with products, clusters, and teams",
			input: &AcctEnvironmentsInput{CompanyID: "990e8400-e29b-41d4-a716-446655440000"},
			environments: []db.ListEnvironmentsByCompanyRow{
				{
					ID:            envUUID,
					CompanyID:     companyUUID,
					Name:          "production",
					CloudProvider: pgtype.Text{String: "AWS", Valid: true},
					Platform:      pgtype.Text{String: "EKS", Valid: true},
					NodeCount:     pgtype.Int4{Int32: 10, Valid: true},
					MeshSize:      pgtype.Int4{Int32: 50, Valid: true},
				},
			},
			products: map[string][]db.ListProductsByEnvironmentRow{
				envUUIDStr: {
					{
						ID:             prodUUID,
						EnvironmentID:  envUUID,
						ProductName:    "Gloo Gateway",
						ProductVersion: pgtype.Text{String: "1.17", Valid: true},
						IsSoloProduct:  true,
						Features:       []string{"rate-limiting", "ext-auth"},
					},
				},
			},
			clusters: map[string][]db.EnvironmentCluster{
				envUUIDStr: {
					{
						ID:                clusterUUID,
						EnvironmentID:     envUUID,
						Name:              "us-east-1-prod",
						Region:            pgtype.Text{String: "us-east-1", Valid: true},
						KubernetesVersion: pgtype.Text{String: "1.28", Valid: true},
						NodeCount:         pgtype.Int4{Int32: 5, Valid: true},
					},
				},
			},
			teams: map[string][]db.ListTeamsByEnvironmentRow{
				envUUIDStr: {
					{
						ID:           teamUUID,
						Name:         "Platform Engineering",
						Function:     pgtype.Text{String: "infrastructure", Valid: true},
						Relationship: "owner",
					},
				},
			},
			wantEnvCount: 1,
		},
		{
			name:    "empty company_id",
			input:   &AcctEnvironmentsInput{CompanyID: ""},
			wantErr: true,
		},
		{
			name:    "nil input",
			input:   nil,
			wantErr: true,
		},
		{
			name:    "invalid UUID format",
			input:   &AcctEnvironmentsInput{CompanyID: "not-a-uuid"},
			wantErr: true,
		},
		{
			name:         "empty results",
			input:        &AcctEnvironmentsInput{CompanyID: "990e8400-e29b-41d4-a716-446655440000"},
			environments: []db.ListEnvironmentsByCompanyRow{},
			wantEnvCount: 0,
		},
		{
			name:    "database error listing environments",
			input:   &AcctEnvironmentsInput{CompanyID: "990e8400-e29b-41d4-a716-446655440000"},
			envErr:  fmt.Errorf("database connection error"),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockAcctEnvironmentsQuerier{
				environments:    tt.environments,
				environmentsErr: tt.envErr,
				products:        tt.products,
				clusters:        tt.clusters,
				teams:           tt.teams,
			}

			handler := NewAcctEnvironmentsHandler(mock, nil)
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

			output, ok := result.Data.(*AcctEnvironmentsOutput)
			if !ok {
				t.Errorf("expected AcctEnvironmentsOutput but got %T", result.Data)
				return
			}

			if len(output.Environments) != tt.wantEnvCount {
				t.Errorf("environment count = %d, want %d", len(output.Environments), tt.wantEnvCount)
			}

			// Verify nested resources for the first test case
			if tt.wantEnvCount > 0 && tt.name == "valid environment with products, clusters, and teams" {
				env := output.Environments[0]
				if env.Name != "production" {
					t.Errorf("env name = %s, want production", env.Name)
				}
				if env.CloudProvider == nil || *env.CloudProvider != "AWS" {
					t.Errorf("expected cloudProvider AWS")
				}
				if env.NodeCount == nil || *env.NodeCount != 10 {
					t.Errorf("expected nodeCount 10")
				}
				if env.MeshSize == nil || *env.MeshSize != 50 {
					t.Errorf("expected meshSize 50")
				}
				if len(env.Products) != 1 {
					t.Errorf("products count = %d, want 1", len(env.Products))
				} else {
					if env.Products[0].ProductName != "Gloo Gateway" {
						t.Errorf("product name = %s, want Gloo Gateway", env.Products[0].ProductName)
					}
					if !env.Products[0].IsSoloProduct {
						t.Errorf("expected isSoloProduct to be true")
					}
					if len(env.Products[0].Features) != 2 {
						t.Errorf("features count = %d, want 2", len(env.Products[0].Features))
					}
				}
				if len(env.Clusters) != 1 {
					t.Errorf("clusters count = %d, want 1", len(env.Clusters))
				} else {
					if env.Clusters[0].Name != "us-east-1-prod" {
						t.Errorf("cluster name = %s, want us-east-1-prod", env.Clusters[0].Name)
					}
				}
				if len(env.Teams) != 1 {
					t.Errorf("teams count = %d, want 1", len(env.Teams))
				} else {
					if env.Teams[0].Name != "Platform Engineering" {
						t.Errorf("team name = %s, want Platform Engineering", env.Teams[0].Name)
					}
					if env.Teams[0].Relationship != "owner" {
						t.Errorf("team relationship = %s, want owner", env.Teams[0].Relationship)
					}
				}
			}
		})
	}
}
