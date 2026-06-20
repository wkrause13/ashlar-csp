package gong

import (
	"io"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestFormatUUIDBytes(t *testing.T) {
	tests := []struct {
		name     string
		input    [16]byte
		expected string
	}{
		{
			name:     "all zeros",
			input:    [16]byte{},
			expected: "00000000-0000-0000-0000-000000000000",
		},
		{
			name: "standard UUID",
			input: [16]byte{
				0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef,
				0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10,
			},
			expected: "01234567-89ab-cdef-fedc-ba9876543210",
		},
		{
			name: "all FFs",
			input: [16]byte{
				0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF,
				0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF,
			},
			expected: "ffffffff-ffff-ffff-ffff-ffffffffffff",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatUUIDBytes(tt.input)
			if result != tt.expected {
				t.Errorf("formatUUIDBytes() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestDomainLookup_FindCompanyByEmail(t *testing.T) {
	companyID1Bytes := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	companyID1 := pgtype.UUID{Bytes: companyID1Bytes, Valid: true}

	companyID2Bytes := [16]byte{16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}
	companyID2 := pgtype.UUID{Bytes: companyID2Bytes, Valid: true}

	lookup := &DomainLookup{
		domainToCompany: map[string]pgtype.UUID{
			"example.com":   companyID1,
			"test.com":      companyID2,
			"subdomain.com": companyID1,
		},
		companyNames: map[string]string{
			"01234567-0809-0a0b-0c0d-0e0f10111213": "Example Company",
			"16151413-1211-100f-0e0d-0c0b0a090807": "Test Company",
		},
	}

	tests := []struct {
		name     string
		email    string
		wantNil  bool
		wantUUID pgtype.UUID
	}{
		{
			name:     "existing domain example.com",
			email:    "user@example.com",
			wantNil:  false,
			wantUUID: companyID1,
		},
		{
			name:     "existing domain test.com",
			email:    "admin@test.com",
			wantNil:  false,
			wantUUID: companyID2,
		},
		{
			name:     "existing domain subdomain.com",
			email:    "info@subdomain.com",
			wantNil:  false,
			wantUUID: companyID1,
		},
		{
			name:    "non-existing domain",
			email:   "user@nonexistent.com",
			wantNil: true,
		},
		{
			name:    "invalid email - no @",
			email:   "invalid-email",
			wantNil: true,
		},
		{
			name:    "invalid email - multiple @",
			email:   "user@domain@test.com",
			wantNil: true,
		},
		{
			name:    "invalid email - only @",
			email:   "@",
			wantNil: true,
		},
		{
			name:     "case insensitive - EXAMPLE.COM",
			email:    "user@EXAMPLE.COM",
			wantNil:  false,
			wantUUID: companyID1,
		},
		{
			name:     "case insensitive - TeSt.CoM",
			email:    "user@TeSt.CoM",
			wantNil:  false,
			wantUUID: companyID2,
		},
		{
			name:    "empty email",
			email:   "",
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := lookup.FindCompanyByEmail(tt.email)

			if tt.wantNil {
				if result != nil {
					t.Errorf("FindCompanyByEmail(%q) = %v, want nil", tt.email, result)
				}
			} else {
				if result == nil {
					t.Fatalf("FindCompanyByEmail(%q) = nil, want %v", tt.email, tt.wantUUID)
					return
				}
				if *result != tt.wantUUID {
					t.Errorf("FindCompanyByEmail(%q) = %v, want %v", tt.email, *result, tt.wantUUID)
				}
			}
		})
	}
}

func TestSyncer_SelectCompanyFromExternalParties(t *testing.T) {
	companyID1Bytes := [16]byte{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}
	companyID1 := pgtype.UUID{Bytes: companyID1Bytes, Valid: true}
	companyID2Bytes := [16]byte{2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2}
	companyID2 := pgtype.UUID{Bytes: companyID2Bytes, Valid: true}

	syncer := &Syncer{
		domainLookup: &DomainLookup{
			domainToCompany: map[string]pgtype.UUID{
				"pmi.com":      companyID1,
				"newrelic.com": companyID2,
			},
			companyNames: map[string]string{},
		},
	}

	tests := []struct {
		name       string
		parties    []Party
		wantOK     bool
		wantDomain string
		wantCount  int
		wantID     pgtype.UUID
		wantEmail  string
	}{
		{
			name: "majority external domain wins",
			parties: []Party{
				{AffiliationType: "External", EmailAddress: "andre@pmi.com"},
				{AffiliationType: "External", EmailAddress: "nuno@pmi.com"},
				{AffiliationType: "External", EmailAddress: "peter@newrelic.com"},
			},
			wantOK:     true,
			wantDomain: "pmi.com",
			wantCount:  2,
			wantID:     companyID1,
			wantEmail:  "andre@pmi.com",
		},
		{
			name: "tie breaks by first seen",
			parties: []Party{
				{AffiliationType: "External", EmailAddress: "peter@newrelic.com"},
				{AffiliationType: "External", EmailAddress: "andre@pmi.com"},
			},
			wantOK:     true,
			wantDomain: "newrelic.com",
			wantCount:  1,
			wantID:     companyID2,
			wantEmail:  "peter@newrelic.com",
		},
		{
			name: "no matching external domains",
			parties: []Party{
				{AffiliationType: "Internal", EmailAddress: "someone@pmi.com"},
				{AffiliationType: "External", EmailAddress: "someone@unknown.com"},
				{AffiliationType: "External", EmailAddress: "invalid-email"},
			},
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, domain, count, email, ok := syncer.selectCompanyFromExternalParties(tt.parties)

			if ok != tt.wantOK {
				t.Fatalf("selectCompanyFromExternalParties() ok = %v, want %v", ok, tt.wantOK)
			}
			if !tt.wantOK {
				return
			}
			if domain != tt.wantDomain {
				t.Errorf("selectCompanyFromExternalParties() domain = %q, want %q", domain, tt.wantDomain)
			}
			if count != tt.wantCount {
				t.Errorf("selectCompanyFromExternalParties() count = %d, want %d", count, tt.wantCount)
			}
			if id != tt.wantID {
				t.Errorf("selectCompanyFromExternalParties() id = %v, want %v", id, tt.wantID)
			}
			if email != tt.wantEmail {
				t.Errorf("selectCompanyFromExternalParties() email = %q, want %q", email, tt.wantEmail)
			}
		})
	}
}

func TestDomainLookup_GetCompanyName(t *testing.T) {
	companyID1Bytes := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	companyID1 := pgtype.UUID{Bytes: companyID1Bytes, Valid: true}

	companyID2Bytes := [16]byte{16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}
	companyID2 := pgtype.UUID{Bytes: companyID2Bytes, Valid: true}

	lookup := &DomainLookup{
		companyNames: map[string]string{
			"01020304-0506-0708-090a-0b0c0d0e0f10": "Example Company",
			"100f0e0d-0c0b-0a09-0807-060504030201": "Test Company",
		},
		domainToCompany: map[string]pgtype.UUID{
			"example.com": companyID1,
			"test.com":    companyID2,
		},
	}

	tests := []struct {
		name     string
		id       pgtype.UUID
		expected string
	}{
		{
			name:     "existing company",
			id:       companyID1,
			expected: "Example Company",
		},
		{
			name:     "another existing company",
			id:       companyID2,
			expected: "Test Company",
		},
		{
			name:     "non-existing company",
			id:       pgtype.UUID{Valid: false},
			expected: "Unknown",
		},
		{
			name:     "non-existing company with valid UUID",
			id:       pgtype.UUID{Bytes: [16]byte{99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99}, Valid: true},
			expected: "Unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := lookup.GetCompanyName(tt.id)
			if result != tt.expected {
				t.Errorf("GetCompanyName() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestDomainLookup_DomainCount(t *testing.T) {
	lookup := &DomainLookup{
		domainToCompany: map[string]pgtype.UUID{
			"example.com": {},
			"test.com":    {},
			"foo.com":     {},
		},
		companyNames: map[string]string{},
	}

	if count := lookup.DomainCount(); count != 3 {
		t.Errorf("DomainCount() = %d, want 3", count)
	}
}

func TestDomainLookup_DomainCount_Empty(t *testing.T) {
	lookup := &DomainLookup{
		domainToCompany: map[string]pgtype.UUID{},
		companyNames:    map[string]string{},
	}

	if count := lookup.DomainCount(); count != 0 {
		t.Errorf("DomainCount() = %d, want 0", count)
	}
}

func TestDomainLookup_GetDomains(t *testing.T) {
	lookup := &DomainLookup{
		domainToCompany: map[string]pgtype.UUID{
			"example.com": {},
			"test.com":    {},
			"foo.com":     {},
		},
		companyNames: map[string]string{},
	}

	domains := lookup.GetDomains()

	if len(domains) != 3 {
		t.Errorf("GetDomains() returned %d domains, want 3", len(domains))
	}

	// Check that all expected domains are present
	domainMap := make(map[string]bool)
	for _, d := range domains {
		domainMap[d] = true
	}

	expectedDomains := []string{"example.com", "test.com", "foo.com"}
	for _, expected := range expectedDomains {
		if !domainMap[expected] {
			t.Errorf("GetDomains() missing domain: %s", expected)
		}
	}
}

func TestDomainLookup_GetDomains_Empty(t *testing.T) {
	lookup := &DomainLookup{
		domainToCompany: map[string]pgtype.UUID{},
		companyNames:    map[string]string{},
	}

	domains := lookup.GetDomains()

	if len(domains) != 0 {
		t.Errorf("GetDomains() returned %d domains, want 0", len(domains))
	}
}

func TestSyncResult(t *testing.T) {
	result := &SyncResult{
		CallsFound:          100,
		CallsProcessed:      95,
		CallsSaved:          90,
		CallsSkipped:        5,
		CallsAlreadySynced:  10,
		CallsLinked:         50,
		CallsUnlinked:       12,
		CallsReconciled:     8,
		InteractionsCreated: 7,
		Errors:              2,
	}

	if result.CallsFound != 100 {
		t.Errorf("CallsFound = %d, want 100", result.CallsFound)
	}
	if result.CallsProcessed != 95 {
		t.Errorf("CallsProcessed = %d, want 95", result.CallsProcessed)
	}
	if result.CallsSaved != 90 {
		t.Errorf("CallsSaved = %d, want 90", result.CallsSaved)
	}
	if result.CallsSkipped != 5 {
		t.Errorf("CallsSkipped = %d, want 5", result.CallsSkipped)
	}
	if result.CallsAlreadySynced != 10 {
		t.Errorf("CallsAlreadySynced = %d, want 10", result.CallsAlreadySynced)
	}
	if result.CallsLinked != 50 {
		t.Errorf("CallsLinked = %d, want 50", result.CallsLinked)
	}
	if result.CallsUnlinked != 12 {
		t.Errorf("CallsUnlinked = %d, want 12", result.CallsUnlinked)
	}
	if result.CallsReconciled != 8 {
		t.Errorf("CallsReconciled = %d, want 8", result.CallsReconciled)
	}
	if result.InteractionsCreated != 7 {
		t.Errorf("InteractionsCreated = %d, want 7", result.InteractionsCreated)
	}
	if result.Errors != 2 {
		t.Errorf("Errors = %d, want 2", result.Errors)
	}
}

func TestSyncResult_Empty(t *testing.T) {
	result := &SyncResult{}

	if result.CallsFound != 0 {
		t.Errorf("CallsFound should be 0")
	}
	if result.CallsProcessed != 0 {
		t.Errorf("CallsProcessed should be 0")
	}
	if result.CallsSaved != 0 {
		t.Errorf("CallsSaved should be 0")
	}
	if result.CallsSkipped != 0 {
		t.Errorf("CallsSkipped should be 0")
	}
	if result.CallsAlreadySynced != 0 {
		t.Errorf("CallsAlreadySynced should be 0")
	}
	if result.CallsLinked != 0 {
		t.Errorf("CallsLinked should be 0")
	}
	if result.CallsUnlinked != 0 {
		t.Errorf("CallsUnlinked should be 0")
	}
	if result.CallsReconciled != 0 {
		t.Errorf("CallsReconciled should be 0")
	}
	if result.InteractionsCreated != 0 {
		t.Errorf("InteractionsCreated should be 0")
	}
	if result.Errors != 0 {
		t.Errorf("Errors should be 0")
	}
}

func TestSyncResult_ReconciliationFields(t *testing.T) {
	result := &SyncResult{
		CallsFound:          100,
		CallsProcessed:      95,
		CallsSaved:          90,
		CallsSkipped:        5,
		CallsAlreadySynced:  10,
		CallsLinked:         50,
		CallsUnlinked:       12,
		CallsReconciled:     8,
		InteractionsCreated: 7,
		Errors:              2,
	}

	if result.CallsUnlinked != 12 {
		t.Errorf("CallsUnlinked = %d, want 12", result.CallsUnlinked)
	}
	if result.CallsReconciled != 8 {
		t.Errorf("CallsReconciled = %d, want 8", result.CallsReconciled)
	}
	if result.InteractionsCreated != 7 {
		t.Errorf("InteractionsCreated = %d, want 7", result.InteractionsCreated)
	}
}

func TestSyncer_SelectCompanyFromPartiesJSON(t *testing.T) {
	companyID1 := pgtype.UUID{Bytes: [16]byte{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}, Valid: true}
	companyID2 := pgtype.UUID{Bytes: [16]byte{2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2}, Valid: true}

	syncer := &Syncer{
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		domainLookup: &DomainLookup{
			domainToCompany: map[string]pgtype.UUID{
				"pmi.com":      companyID1,
				"newrelic.com": companyID2,
			},
			companyNames: map[string]string{},
		},
	}

	tests := []struct {
		name        string
		partiesJSON []byte
		wantOK      bool
		wantDomain  string
		wantCount   int
		wantEmail   string
		wantErr     bool
	}{
		{
			name: "majority match",
			partiesJSON: []byte(`[
				{"affiliation":"External","emailAddress":"andre@pmi.com"},
				{"affiliation":"External","emailAddress":"nuno@pmi.com"},
				{"affiliation":"External","emailAddress":"peter@newrelic.com"}
			]`),
			wantOK:     true,
			wantDomain: "pmi.com",
			wantCount:  2,
			wantEmail:  "andre@pmi.com",
		},
		{
			name:        "invalid json",
			partiesJSON: []byte(`{"affiliation":"External"`),
			wantErr:     true,
		},
		{
			name: "no external matches",
			partiesJSON: []byte(`[
				{"affiliation":"Internal","emailAddress":"a@pmi.com"},
				{"affiliation":"External","emailAddress":"unknown@other.com"}
			]`),
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, domain, count, email, ok, err := syncer.selectCompanyFromPartiesJSON(tt.partiesJSON)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("selectCompanyFromPartiesJSON() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("selectCompanyFromPartiesJSON() unexpected error: %v", err)
			}
			if ok != tt.wantOK {
				t.Fatalf("selectCompanyFromPartiesJSON() ok = %v, want %v", ok, tt.wantOK)
			}
			if !tt.wantOK {
				return
			}
			if domain != tt.wantDomain {
				t.Errorf("selectCompanyFromPartiesJSON() domain = %q, want %q", domain, tt.wantDomain)
			}
			if count != tt.wantCount {
				t.Errorf("selectCompanyFromPartiesJSON() count = %d, want %d", count, tt.wantCount)
			}
			if email != tt.wantEmail {
				t.Errorf("selectCompanyFromPartiesJSON() email = %q, want %q", email, tt.wantEmail)
			}
		})
	}
}
