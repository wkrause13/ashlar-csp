package tools

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// mockAcctTeamsQuerier implements AcctTeamsQuerier for testing
type mockAcctTeamsQuerier struct {
	db.Querier
	teams    []db.ListTeamsByCompanyRow
	teamsErr error
	members  map[string][]db.ListTeamMembersRow
	envLinks map[string][]db.ListTeamEnvironmentsRow
}

func (m *mockAcctTeamsQuerier) ListTeamsByCompany(ctx context.Context, companyID pgtype.UUID) ([]db.ListTeamsByCompanyRow, error) {
	if m.teamsErr != nil {
		return nil, m.teamsErr
	}
	return m.teams, nil
}

func (m *mockAcctTeamsQuerier) ListTeamMembers(ctx context.Context, teamID pgtype.UUID) ([]db.ListTeamMembersRow, error) {
	key := formatUUID(teamID)
	if m.members != nil {
		return m.members[key], nil
	}
	return nil, nil
}

func (m *mockAcctTeamsQuerier) ListTeamEnvironments(ctx context.Context, teamID pgtype.UUID) ([]db.ListTeamEnvironmentsRow, error) {
	key := formatUUID(teamID)
	if m.envLinks != nil {
		return m.envLinks[key], nil
	}
	return nil, nil
}

func TestAcctTeams(t *testing.T) {
	teamUUID := pgtype.UUID{}
	teamUUID.Scan("550e8400-e29b-41d4-a716-446655440000")

	contactUUID := pgtype.UUID{}
	contactUUID.Scan("660e8400-e29b-41d4-a716-446655440000")

	envUUID := pgtype.UUID{}
	envUUID.Scan("770e8400-e29b-41d4-a716-446655440000")

	companyUUID := pgtype.UUID{}
	companyUUID.Scan("990e8400-e29b-41d4-a716-446655440000")

	teamUUIDStr := formatUUID(teamUUID)

	tests := []struct {
		name          string
		input         *AcctTeamsInput
		teams         []db.ListTeamsByCompanyRow
		teamsErr      error
		members       map[string][]db.ListTeamMembersRow
		envLinks      map[string][]db.ListTeamEnvironmentsRow
		wantTeamCount int
		wantIsError   bool
		wantErr       bool
	}{
		{
			name:  "valid team with members and environments",
			input: &AcctTeamsInput{CompanyID: "990e8400-e29b-41d4-a716-446655440000"},
			teams: []db.ListTeamsByCompanyRow{
				{
					ID:          teamUUID,
					CompanyID:   companyUUID,
					Name:        "Platform Engineering",
					Function:    pgtype.Text{String: "infrastructure", Valid: true},
					Description: pgtype.Text{String: "Core platform team", Valid: true},
				},
			},
			members: map[string][]db.ListTeamMembersRow{
				teamUUIDStr: {
					{
						ContactID: contactUUID,
						FirstName: pgtype.Text{String: "Jane", Valid: true},
						LastName:  pgtype.Text{String: "Doe", Valid: true},
						Email:     pgtype.Text{String: "jane@example.com", Valid: true},
						Title:     pgtype.Text{String: "Senior Engineer", Valid: true},
						Role:      pgtype.Text{String: "lead", Valid: true},
					},
				},
			},
			envLinks: map[string][]db.ListTeamEnvironmentsRow{
				teamUUIDStr: {
					{
						EnvironmentID:   envUUID,
						EnvironmentName: "production",
						Relationship:    "owner",
					},
				},
			},
			wantTeamCount: 1,
		},
		{
			name:    "empty company_id",
			input:   &AcctTeamsInput{CompanyID: ""},
			wantErr: true,
		},
		{
			name:    "nil input",
			input:   nil,
			wantErr: true,
		},
		{
			name:    "invalid UUID format",
			input:   &AcctTeamsInput{CompanyID: "not-a-uuid"},
			wantErr: true,
		},
		{
			name:          "empty results",
			input:         &AcctTeamsInput{CompanyID: "990e8400-e29b-41d4-a716-446655440000"},
			teams:         []db.ListTeamsByCompanyRow{},
			wantTeamCount: 0,
		},
		{
			name:     "database error listing teams",
			input:    &AcctTeamsInput{CompanyID: "990e8400-e29b-41d4-a716-446655440000"},
			teamsErr: fmt.Errorf("database connection error"),
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockAcctTeamsQuerier{
				teams:    tt.teams,
				teamsErr: tt.teamsErr,
				members:  tt.members,
				envLinks: tt.envLinks,
			}

			handler := NewAcctTeamsHandler(mock, nil)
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

			output, ok := result.Data.(*AcctTeamsOutput)
			if !ok {
				t.Errorf("expected AcctTeamsOutput but got %T", result.Data)
				return
			}

			if len(output.Teams) != tt.wantTeamCount {
				t.Errorf("team count = %d, want %d", len(output.Teams), tt.wantTeamCount)
			}

			// Verify nested resources for the first test case
			if tt.wantTeamCount > 0 && tt.name == "valid team with members and environments" {
				team := output.Teams[0]
				if team.Name != "Platform Engineering" {
					t.Errorf("team name = %s, want Platform Engineering", team.Name)
				}
				if team.Function == nil || *team.Function != "infrastructure" {
					t.Errorf("expected function infrastructure")
				}
				if team.Description == nil || *team.Description != "Core platform team" {
					t.Errorf("expected description 'Core platform team'")
				}
				if len(team.Members) != 1 {
					t.Errorf("members count = %d, want 1", len(team.Members))
				} else {
					m := team.Members[0]
					if m.FirstName != "Jane" {
						t.Errorf("member first name = %s, want Jane", m.FirstName)
					}
					if m.LastName != "Doe" {
						t.Errorf("member last name = %s, want Doe", m.LastName)
					}
					if m.Email != "jane@example.com" {
						t.Errorf("member email = %s, want jane@example.com", m.Email)
					}
					if m.Role == nil || *m.Role != "lead" {
						t.Errorf("expected member role lead")
					}
				}
				if len(team.Environments) != 1 {
					t.Errorf("environments count = %d, want 1", len(team.Environments))
				} else {
					e := team.Environments[0]
					if e.EnvironmentName != "production" {
						t.Errorf("env name = %s, want production", e.EnvironmentName)
					}
					if e.Relationship != "owner" {
						t.Errorf("env relationship = %s, want owner", e.Relationship)
					}
				}
			}
		})
	}
}
