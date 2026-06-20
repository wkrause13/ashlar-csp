package zendesk

import (
	"context"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestExtractDomainFromWebsite(t *testing.T) {
	tests := []struct {
		name     string
		website  string
		expected string
	}{
		{
			name:     "HTTPS URL with www",
			website:  "https://www.example.com",
			expected: "example.com",
		},
		{
			name:     "HTTPS URL without www",
			website:  "https://example.com",
			expected: "example.com",
		},
		{
			name:     "HTTP URL with www",
			website:  "http://www.example.com",
			expected: "example.com",
		},
		{
			name:     "HTTP URL without www",
			website:  "http://example.com",
			expected: "example.com",
		},
		{
			name:     "domain without protocol",
			website:  "example.com",
			expected: "example.com",
		},
		{
			name:     "www without protocol",
			website:  "www.example.com",
			expected: "example.com",
		},
		{
			name:     "URL with path",
			website:  "https://www.example.com/path/to/page",
			expected: "example.com",
		},
		{
			name:     "URL with query params",
			website:  "https://example.com?param=value",
			expected: "example.com",
		},
		{
			name:     "URL with port",
			website:  "https://example.com:8080",
			expected: "example.com",
		},
		{
			name:     "subdomain without www",
			website:  "https://sub.example.com",
			expected: "sub.example.com",
		},
		{
			name:     "complex subdomain",
			website:  "https://api.sub.example.com",
			expected: "api.sub.example.com",
		},
		{
			name:     "empty string",
			website:  "",
			expected: "",
		},
		{
			name:     "whitespace only",
			website:  "   ",
			expected: "",
		},
		{
			name:     "invalid URL",
			website:  "://not-a-url",
			expected: "",
		},
		{
			name:     "whitespace trimmed",
			website:  "  https://example.com  ",
			expected: "example.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractDomainFromWebsite(tt.website)
			if result != tt.expected {
				t.Errorf("extractDomainFromWebsite(%q) = %q, want %q", tt.website, result, tt.expected)
			}
		})
	}
}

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
			name:     "all FFs",
			input:    [16]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF},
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

func TestDomainLookup_FindCompanyByDomain(t *testing.T) {
	companyID1Bytes := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	companyID1 := pgtype.UUID{Bytes: companyID1Bytes, Valid: true}

	companyID2Bytes := [16]byte{16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}
	companyID2 := pgtype.UUID{Bytes: companyID2Bytes, Valid: true}

	lookup := &DomainLookup{
		domainToCompany: map[string]pgtype.UUID{
			"example.com": companyID1,
			"test.com":    companyID2,
		},
		companyNames: map[string]string{
			"01020304-0506-0708-090a-0b0c0d0e0f10": "Example Company",
			"100f0e0d-0c0b-0a09-0807-060504030201": "Test Company",
		},
	}

	tests := []struct {
		name     string
		domain   string
		wantNil  bool
		wantUUID pgtype.UUID
	}{
		{
			name:     "existing domain",
			domain:   "example.com",
			wantNil:  false,
			wantUUID: companyID1,
		},
		{
			name:     "existing domain test.com",
			domain:   "test.com",
			wantNil:  false,
			wantUUID: companyID2,
		},
		{
			name:    "non-existing domain",
			domain:  "nonexistent.com",
			wantNil: true,
		},
		{
			name:     "case insensitive - EXAMPLE.COM",
			domain:   "EXAMPLE.COM",
			wantNil:  false,
			wantUUID: companyID1,
		},
		{
			name:     "case insensitive - TeSt.CoM",
			domain:   "TeSt.CoM",
			wantNil:  false,
			wantUUID: companyID2,
		},
		{
			name:    "empty string",
			domain:  "",
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := lookup.FindCompanyByDomain(tt.domain)

			if tt.wantNil {
				if result != nil {
					t.Errorf("FindCompanyByDomain(%q) = %v, want nil", tt.domain, result)
				}
			} else {
				if result == nil {
					t.Fatalf("FindCompanyByDomain(%q) = nil, want %v", tt.domain, tt.wantUUID)
					return
				}
				if *result != tt.wantUUID {
					t.Errorf("FindCompanyByDomain(%q) = %v, want %v", tt.domain, *result, tt.wantUUID)
				}
			}
		})
	}
}

func TestDomainLookup_FindCompanyByDomains(t *testing.T) {
	companyID1Bytes := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	companyID1 := pgtype.UUID{Bytes: companyID1Bytes, Valid: true}

	companyID2Bytes := [16]byte{16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}
	companyID2 := pgtype.UUID{Bytes: companyID2Bytes, Valid: true}

	lookup := &DomainLookup{
		domainToCompany: map[string]pgtype.UUID{
			"example.com": companyID1,
			"test.com":    companyID2,
		},
		companyNames: map[string]string{},
	}

	tests := []struct {
		name     string
		domains  []string
		wantNil  bool
		wantUUID pgtype.UUID
	}{
		{
			name:     "first domain matches",
			domains:  []string{"example.com", "other.com"},
			wantNil:  false,
			wantUUID: companyID1,
		},
		{
			name:     "second domain matches",
			domains:  []string{"other.com", "test.com"},
			wantNil:  false,
			wantUUID: companyID2,
		},
		{
			name:     "case insensitive match",
			domains:  []string{"EXAMPLE.COM"},
			wantNil:  false,
			wantUUID: companyID1,
		},
		{
			name:    "no domains match",
			domains: []string{"nonexistent.com", "other.com"},
			wantNil: true,
		},
		{
			name:    "empty domain list",
			domains: []string{},
			wantNil: true,
		},
		{
			name:    "nil domain list",
			domains: nil,
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := lookup.FindCompanyByDomains(tt.domains)

			if tt.wantNil {
				if result != nil {
					t.Errorf("FindCompanyByDomains() = %v, want nil", result)
				}
			} else {
				if result == nil {
					t.Fatal("FindCompanyByDomains() = nil, want non-nil")
					return
				}
				if *result != tt.wantUUID {
					t.Errorf("FindCompanyByDomains() = %v, want %v", *result, tt.wantUUID)
				}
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
			"example.com": companyID1,
			"test.com":    companyID2,
		},
		companyNames: map[string]string{},
	}

	tests := []struct {
		name     string
		email    string
		wantNil  bool
		wantUUID pgtype.UUID
	}{
		{
			name:     "valid email with known domain",
			email:    "user@example.com",
			wantNil:  false,
			wantUUID: companyID1,
		},
		{
			name:     "valid email with test.com domain",
			email:    "admin@test.com",
			wantNil:  false,
			wantUUID: companyID2,
		},
		{
			name:    "email with unknown domain",
			email:   "user@unknown.com",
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
			name:    "empty email",
			email:   "",
			wantNil: true,
		},
		{
			name:     "case insensitive - EXAMPLE.COM",
			email:    "user@EXAMPLE.COM",
			wantNil:  false,
			wantUUID: companyID1,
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

func TestDomainLookup_GetCompanyName(t *testing.T) {
	companyID1Bytes := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	companyID1 := pgtype.UUID{Bytes: companyID1Bytes, Valid: true}

	lookup := &DomainLookup{
		domainToCompany: map[string]pgtype.UUID{},
		companyNames: map[string]string{
			"01020304-0506-0708-090a-0b0c0d0e0f10": "Example Company",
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

// TestSyncerSetDomainLookup_PanicsOnNil ensures SetDomainLookup rejects nil
// loudly at the call site. UpsertTicketFromPayload now also defends against a
// missing lookup, but the setter is the gate where misconfigured production
// wiring should fail — silently storing nil would defer the failure to the
// first webhook delivery, which is exactly the surprise we want to avoid.
func TestSyncerSetDomainLookup_PanicsOnNil(t *testing.T) {
	s := &Syncer{}
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic on nil lookup")
		}
	}()
	s.SetDomainLookup(nil)
}

func TestSyncResult(t *testing.T) {
	result := &SyncResult{
		TicketsProcessed:  100,
		TicketsSaved:      95,
		TicketsFiltered:   10,
		TicketsLinked:     50,
		CommentsProcessed: 200,
		CommentsSaved:     195,
		Errors:            2,
	}

	if result.TicketsProcessed != 100 {
		t.Errorf("TicketsProcessed = %d, want 100", result.TicketsProcessed)
	}
	if result.TicketsSaved != 95 {
		t.Errorf("TicketsSaved = %d, want 95", result.TicketsSaved)
	}
	if result.TicketsFiltered != 10 {
		t.Errorf("TicketsFiltered = %d, want 10", result.TicketsFiltered)
	}
	if result.TicketsLinked != 50 {
		t.Errorf("TicketsLinked = %d, want 50", result.TicketsLinked)
	}
	if result.CommentsProcessed != 200 {
		t.Errorf("CommentsProcessed = %d, want 200", result.CommentsProcessed)
	}
	if result.CommentsSaved != 195 {
		t.Errorf("CommentsSaved = %d, want 195", result.CommentsSaved)
	}
	if result.Errors != 2 {
		t.Errorf("Errors = %d, want 2", result.Errors)
	}
}

func TestSyncResult_Empty(t *testing.T) {
	result := &SyncResult{}

	if result.TicketsProcessed != 0 {
		t.Errorf("TicketsProcessed should be 0")
	}
	if result.TicketsSaved != 0 {
		t.Errorf("TicketsSaved should be 0")
	}
	if result.TicketsFiltered != 0 {
		t.Errorf("TicketsFiltered should be 0")
	}
	if result.TicketsLinked != 0 {
		t.Errorf("TicketsLinked should be 0")
	}
	if result.CommentsProcessed != 0 {
		t.Errorf("CommentsProcessed should be 0")
	}
	if result.CommentsSaved != 0 {
		t.Errorf("CommentsSaved should be 0")
	}
	if result.Errors != 0 {
		t.Errorf("Errors should be 0")
	}
}

// mockAttachmentUploader is a test double for AttachmentUploader
type mockAttachmentUploader struct {
	existing  map[string]bool
	uploaded  map[string][]byte
	existsErr error
	uploadErr error
}

func newMockAttachmentUploader() *mockAttachmentUploader {
	return &mockAttachmentUploader{
		existing: make(map[string]bool),
		uploaded: make(map[string][]byte),
	}
}

func (m *mockAttachmentUploader) UploadAttachment(_ context.Context, key string, data []byte, _ string) (string, error) {
	if m.uploadErr != nil {
		return "", m.uploadErr
	}
	m.uploaded[key] = data
	return "https://storage.googleapis.com/bucket/" + key, nil
}

func (m *mockAttachmentUploader) Exists(_ context.Context, key string) (bool, error) {
	if m.existsErr != nil {
		return false, m.existsErr
	}
	return m.existing[key], nil
}

// mockDownloadClient implements just enough of ZendeskClient for attachment tests
type mockDownloadClient struct {
	downloads   map[string][]byte
	downloadErr error
}

func (m *mockDownloadClient) DownloadAttachment(_ context.Context, url string) ([]byte, error) {
	if m.downloadErr != nil {
		return nil, m.downloadErr
	}
	data, ok := m.downloads[url]
	if !ok {
		return nil, fmt.Errorf("not found: %s", url)
	}
	return data, nil
}

// Stub methods to satisfy ZendeskClient interface
func (m *mockDownloadClient) ListRecentTickets(_ context.Context, _ time.Time, _ int64) (*TicketsResponse, error) {
	return nil, nil
}
func (m *mockDownloadClient) SearchTickets(_ context.Context, _ string) ([]Ticket, error) {
	return nil, nil
}
func (m *mockDownloadClient) GetUser(_ context.Context, _ int64) (*User, error)     { return nil, nil }
func (m *mockDownloadClient) GetUsers(_ context.Context, _ []int64) ([]User, error) { return nil, nil }
func (m *mockDownloadClient) GetOrganization(_ context.Context, _ int64) (*Organization, error) {
	return nil, nil
}
func (m *mockDownloadClient) GetOrganizations(_ context.Context, _ []int64) ([]Organization, error) {
	return nil, nil
}
func (m *mockDownloadClient) ListOrganizations(_ context.Context, _ int) (*OrganizationsResponse, error) {
	return nil, nil
}
func (m *mockDownloadClient) GetTicketComments(_ context.Context, _ int64) ([]Comment, error) {
	return nil, nil
}
func (m *mockDownloadClient) GetTicketCommentCount(_ context.Context, _ int64) (int, error) {
	return 0, nil
}
func (m *mockDownloadClient) GetTicket(_ context.Context, _ int64) (*Ticket, error) {
	return nil, nil
}
func (m *mockDownloadClient) GetSubdomain() string { return "test" }

func TestSyncCommentAttachments_SkipsExisting(t *testing.T) {
	uploader := newMockAttachmentUploader()
	uploader.existing["zendesk/tickets/100/comments/200/1-file.pdf"] = true

	client := &mockDownloadClient{downloads: map[string][]byte{}}

	syncer := &Syncer{
		client:             client,
		logger:             slog.Default(),
		attachmentUploader: uploader,
	}

	comment := Comment{
		ID: 200,
		Attachments: []Attachment{
			{ID: 1, FileName: "file.pdf", ContentURL: "https://cdn.example.com/file.pdf", ContentType: "application/pdf"},
		},
	}

	saved, errs := syncer.syncCommentAttachments(context.Background(), 100, comment, pgtype.UUID{})

	if saved != 1 {
		t.Errorf("saved = %d, want 1 (skipped existing)", saved)
	}
	if errs != 0 {
		t.Errorf("errs = %d, want 0", errs)
	}
	if len(uploader.uploaded) != 0 {
		t.Errorf("uploaded count = %d, want 0 (should skip upload)", len(uploader.uploaded))
	}
}

func TestSyncCommentAttachments_UploadsNew(t *testing.T) {
	uploader := newMockAttachmentUploader()

	client := &mockDownloadClient{
		downloads: map[string][]byte{
			"https://cdn.example.com/file.pdf": []byte("pdf-data"),
		},
	}

	syncer := &Syncer{
		client:             client,
		logger:             slog.Default(),
		attachmentUploader: uploader,
	}

	comment := Comment{
		ID: 200,
		Attachments: []Attachment{
			{ID: 1, FileName: "file.pdf", ContentURL: "https://cdn.example.com/file.pdf", ContentType: "application/pdf"},
		},
	}

	saved, errs := syncer.syncCommentAttachments(context.Background(), 100, comment, pgtype.UUID{})

	if saved != 1 {
		t.Errorf("saved = %d, want 1", saved)
	}
	if errs != 0 {
		t.Errorf("errs = %d, want 0", errs)
	}
	expectedKey := "zendesk/tickets/100/comments/200/1-file.pdf"
	if _, ok := uploader.uploaded[expectedKey]; !ok {
		t.Errorf("expected upload at key %q, not found", expectedKey)
	}
}

func TestSyncCommentAttachments_NoUploader(t *testing.T) {
	syncer := &Syncer{
		logger: slog.Default(),
	}

	comment := Comment{
		ID: 200,
		Attachments: []Attachment{
			{ID: 1, FileName: "file.pdf", ContentURL: "https://cdn.example.com/file.pdf"},
		},
	}

	saved, errs := syncer.syncCommentAttachments(context.Background(), 100, comment, pgtype.UUID{})

	if saved != 0 {
		t.Errorf("saved = %d, want 0 (no uploader)", saved)
	}
	if errs != 0 {
		t.Errorf("errs = %d, want 0", errs)
	}
}

func TestSyncCommentAttachments_DownloadError(t *testing.T) {
	uploader := newMockAttachmentUploader()

	client := &mockDownloadClient{
		downloadErr: fmt.Errorf("connection refused"),
	}

	syncer := &Syncer{
		client:             client,
		logger:             slog.Default(),
		attachmentUploader: uploader,
	}

	comment := Comment{
		ID: 200,
		Attachments: []Attachment{
			{ID: 1, FileName: "file.pdf", ContentURL: "https://cdn.example.com/file.pdf"},
		},
	}

	saved, errs := syncer.syncCommentAttachments(context.Background(), 100, comment, pgtype.UUID{})

	if errs != 1 {
		t.Errorf("errs = %d, want 1", errs)
	}
	if saved != 0 {
		t.Errorf("saved = %d, want 0", saved)
	}
}

func TestSyncCommentAttachments_SkipsWhenTicketIDZero(t *testing.T) {
	// Uploader configured, comment has 1 attachment, ticketID = 0.
	// Expect (0, 0) returned, no downloads, no uploads, no panics. The
	// webhook path will eventually drive this with TicketContext.ZendeskTicketID
	// == 0 (no attachments in webhook payloads), so the guard prevents
	// poisoned object keys like zendesk/tickets/0/comments/.../...
	uploader := newMockAttachmentUploader()

	client := &mockDownloadClient{
		downloads: map[string][]byte{
			"https://cdn.example.com/file.pdf": []byte("pdf-data"),
		},
	}

	syncer := &Syncer{
		client:             client,
		logger:             slog.Default(),
		attachmentUploader: uploader,
	}

	comment := Comment{
		ID: 200,
		Attachments: []Attachment{
			{ID: 1, FileName: "file.pdf", ContentURL: "https://cdn.example.com/file.pdf", ContentType: "application/pdf"},
		},
	}

	saved, errs := syncer.syncCommentAttachments(context.Background(), 0, comment, pgtype.UUID{})

	if saved != 0 {
		t.Errorf("saved = %d, want 0 (ticketID == 0 guard)", saved)
	}
	if errs != 0 {
		t.Errorf("errs = %d, want 0 (ticketID == 0 guard)", errs)
	}
	if len(uploader.uploaded) != 0 {
		t.Errorf("uploaded count = %d, want 0 (guard should short-circuit before upload)", len(uploader.uploaded))
	}
}

func TestSyncCommentAttachments_UploadError(t *testing.T) {
	uploader := newMockAttachmentUploader()
	uploader.uploadErr = fmt.Errorf("GCS error")

	client := &mockDownloadClient{
		downloads: map[string][]byte{
			"https://cdn.example.com/file.pdf": []byte("data"),
		},
	}

	syncer := &Syncer{
		client:             client,
		logger:             slog.Default(),
		attachmentUploader: uploader,
	}

	comment := Comment{
		ID: 200,
		Attachments: []Attachment{
			{ID: 1, FileName: "file.pdf", ContentURL: "https://cdn.example.com/file.pdf"},
		},
	}

	saved, errs := syncer.syncCommentAttachments(context.Background(), 100, comment, pgtype.UUID{})

	if errs != 1 {
		t.Errorf("errs = %d, want 1", errs)
	}
	if saved != 0 {
		t.Errorf("saved = %d, want 0", saved)
	}
}

func TestAttachmentObjectKey(t *testing.T) {
	tests := []struct {
		name         string
		ticketID     int64
		commentID    int64
		attachmentID int64
		fileName     string
		expected     string
	}{
		{
			name:         "basic key",
			ticketID:     100,
			commentID:    200,
			attachmentID: 300,
			fileName:     "report.pdf",
			expected:     "zendesk/tickets/100/comments/200/300-report.pdf",
		},
		{
			name:         "spaces in filename",
			ticketID:     1,
			commentID:    2,
			attachmentID: 3,
			fileName:     "my file.txt",
			expected:     "zendesk/tickets/1/comments/2/3-my file.txt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := attachmentObjectKey(tt.ticketID, tt.commentID, tt.attachmentID, tt.fileName)
			if result != tt.expected {
				t.Errorf("attachmentObjectKey() = %q, want %q", result, tt.expected)
			}
		})
	}
}
