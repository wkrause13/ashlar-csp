package api

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

func TestToAPICompany_ExtractsSfAccountTypeFromRaw(t *testing.T) {
	t.Parallel()

	company := db.Company{
		ID:       pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
		SourceID: "001xx000003DHP0AAO",
		Raw:      []byte(`{"Type":"Ex-Customer","Enhanced_support_Present__c":true}`),
	}

	resp := toAPICompany(company, nil)

	if resp.SfAccountType == nil || *resp.SfAccountType != "Ex-Customer" {
		t.Fatalf("expected sfAccountType to be Ex-Customer, got %#v", resp.SfAccountType)
	}
	if resp.EnhancedSupportPresent == nil || !*resp.EnhancedSupportPresent {
		t.Fatalf("expected enhancedSupportPresent to be true, got %#v", resp.EnhancedSupportPresent)
	}
}

func TestToAPICompany_LeavesSfAccountTypeNilWhenMissing(t *testing.T) {
	t.Parallel()

	company := db.Company{
		ID:       pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
		SourceID: "001xx000003DHP0AAB",
		Raw:      []byte(`{"Name":"Acme"}`),
	}

	resp := toAPICompany(company, nil)

	if resp.SfAccountType != nil {
		t.Fatalf("expected sfAccountType to be nil, got %#v", *resp.SfAccountType)
	}
}

func TestToAPICompanyListItem_PopulatesSfAccountTypeFromRaw(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     []byte
		wantSet bool
		want    string
	}{
		{
			name:    "ex-customer",
			raw:     []byte(`{"Type":"Ex-Customer"}`),
			wantSet: true,
			want:    "Ex-Customer",
		},
		{
			name:    "customer",
			raw:     []byte(`{"Type":"Customer"}`),
			wantSet: true,
			want:    "Customer",
		},
		{
			name:    "missing Type",
			raw:     []byte(`{"Name":"Acme"}`),
			wantSet: false,
		},
		{
			name:    "nil raw",
			raw:     nil,
			wantSet: false,
		},
		{
			name:    "empty Type",
			raw:     []byte(`{"Type":""}`),
			wantSet: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			company := db.Company{
				ID:       pgtype.UUID{Bytes: [16]byte{3}, Valid: true},
				SourceID: "001xx000003DHP0AAZ",
				Raw:      tt.raw,
			}

			item := toAPICompanyListItem(company, nil)

			if tt.wantSet {
				if item.SfAccountType == nil {
					t.Fatalf("expected sfAccountType=%q, got nil", tt.want)
				}
				if *item.SfAccountType != tt.want {
					t.Fatalf("expected sfAccountType=%q, got %q", tt.want, *item.SfAccountType)
				}
			} else if item.SfAccountType != nil {
				t.Fatalf("expected sfAccountType to be nil, got %#v", *item.SfAccountType)
			}
		})
	}
}
