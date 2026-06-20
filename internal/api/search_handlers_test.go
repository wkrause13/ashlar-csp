package api

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

func TestCompanyToSearchResult_PopulatesSfAccountType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		company           db.Company
		wantName          string
		wantSfAccountType *string
	}{
		{
			name: "ex-customer",
			company: db.Company{
				ID:       pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
				SourceID: "001xx000003DHP0AAO",
				Name:     pgtype.Text{String: "Former Co", Valid: true},
				Raw:      []byte(`{"Type":"Ex-Customer"}`),
			},
			wantName:          "Former Co",
			wantSfAccountType: strPtr("Ex-Customer"),
		},
		{
			name: "customer",
			company: db.Company{
				ID:       pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
				SourceID: "001xx000003DHP0AAP",
				Name:     pgtype.Text{String: "Active Co", Valid: true},
				Raw:      []byte(`{"Type":"Customer"}`),
			},
			wantName:          "Active Co",
			wantSfAccountType: strPtr("Customer"),
		},
		{
			name: "missing Type field",
			company: db.Company{
				ID:       pgtype.UUID{Bytes: [16]byte{3}, Valid: true},
				SourceID: "001xx000003DHP0AAQ",
				Name:     pgtype.Text{String: "Mystery Co", Valid: true},
				Raw:      []byte(`{"Name":"Mystery"}`),
			},
			wantName:          "Mystery Co",
			wantSfAccountType: nil,
		},
		{
			name: "nil name falls back to source id",
			company: db.Company{
				ID:       pgtype.UUID{Bytes: [16]byte{4}, Valid: true},
				SourceID: "001xx000003DHP0AAR",
				Name:     pgtype.Text{Valid: false},
				Raw:      []byte(`{"Type":"Ex-Customer"}`),
			},
			wantName:          "001xx000003DHP0AAR",
			wantSfAccountType: strPtr("Ex-Customer"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := companyToSearchResult(tt.company)

			if got.Name != tt.wantName {
				t.Errorf("Name = %q, want %q", got.Name, tt.wantName)
			}
			if got.Type != "company" {
				t.Errorf("Type = %q, want %q", got.Type, "company")
			}
			if tt.wantSfAccountType == nil {
				if got.SfAccountType != nil {
					t.Errorf("SfAccountType = %#v, want nil", *got.SfAccountType)
				}
			} else {
				if got.SfAccountType == nil {
					t.Errorf("SfAccountType = nil, want %q", *tt.wantSfAccountType)
				} else if *got.SfAccountType != *tt.wantSfAccountType {
					t.Errorf("SfAccountType = %q, want %q", *got.SfAccountType, *tt.wantSfAccountType)
				}
			}
		})
	}
}

func strPtr(s string) *string {
	return &s
}
