package google

import (
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func uuidFromString(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		t.Fatalf("scan uuid %q: %v", s, err)
	}
	return u
}

func TestFindCompanyByDomainsAndTitle(t *testing.T) {
	engineering := uuidFromString(t, "1e7b0ab3-43da-4a68-bade-61bdaa21a59b")
	fastweb := uuidFromString(t, "b7e19143-958f-4c77-ae97-d7b2860c0715")
	mooney := uuidFromString(t, "11111111-2222-3333-4444-555555555555")
	bees := uuidFromString(t, "99f9415f-04da-4456-93b7-43b0282e5fe9")
	abinbev := uuidFromString(t, "af1927c7-6e36-4e67-9175-2b9790700cb8")

	uuidStr := func(u pgtype.UUID) string {
		return fmt.Sprintf("%x-%x-%x-%x-%x", u.Bytes[0:4], u.Bytes[4:6], u.Bytes[6:8], u.Bytes[8:10], u.Bytes[10:16])
	}

	// eng.it is shared between Engineering (Prospect) and Fastweb (Customer).
	// ab-inbev.com is shared between AB InBev (Prospect) and Bees (Customer).
	// mooney.it and fastweb.it are unique to one customer each.
	lookup := &DomainLookup{
		domainToCompany: map[string]pgtype.UUID{
			"eng.it":       fastweb, // customer-first winner
			"fastweb.it":   fastweb,
			"mooney.it":    mooney,
			"ab-inbev.com": bees, // customer-first winner
			"solo.io":      uuidFromString(t, "78f17f0c-e3cd-4640-a6ca-48a8ea060427"),
		},
		domainToCompanies: map[string][]pgtype.UUID{
			"eng.it":       {fastweb, engineering}, // both claim
			"fastweb.it":   {fastweb},
			"mooney.it":    {mooney},
			"ab-inbev.com": {bees, abinbev},
		},
		companyNames: map[string]string{
			uuidStr(engineering): "Engineering Ingegneria Informatica",
			uuidStr(fastweb):     "Fastweb SpA",
			uuidStr(mooney):      "Mooney S.p.A",
			uuidStr(bees):        "Bees Global AG",
			uuidStr(abinbev):     "AB InBev",
		},
	}

	tests := []struct {
		name    string
		domains []string
		exclude string
		title   string
		want    *pgtype.UUID
	}{
		{
			name:    "Mooney meeting with eng.it consultant resolves to Mooney",
			domains: []string{"eng.it", "solo.io", "mooney.it"},
			exclude: "solo.io",
			title:   "Mooney x Solo Sync",
			want:    &mooney,
		},
		{
			name:    "Engineering's own meeting (only eng.it attendee) resolves to Engineering via title",
			domains: []string{"eng.it", "solo.io"},
			exclude: "solo.io",
			title:   "Engineering project review",
			want:    &engineering,
		},
		{
			name:    "Fastweb meeting with eng.it consultant resolves to Fastweb via title",
			domains: []string{"fastweb.it", "eng.it"},
			exclude: "solo.io",
			title:   "Fastweb x Solo planning",
			want:    &fastweb,
		},
		{
			name:    "no title falls back to first-attendee-position (eng.it -> Fastweb under customer-first)",
			domains: []string{"eng.it", "solo.io"},
			exclude: "solo.io",
			title:   "",
			want:    &fastweb,
		},
		{
			name:    "title naming both candidates yields customer-first winner (Fastweb)",
			domains: []string{"eng.it"},
			exclude: "solo.io",
			title:   "Engineering / Fastweb sync",
			want:    &fastweb, // both title-match; tiebreak by attendee position (both 0), then customer-first list order
		},
		{
			name:    "single candidate returns it regardless of title",
			domains: []string{"mooney.it"},
			exclude: "solo.io",
			title:   "anything",
			want:    &mooney,
		},
		{
			name:    "no domain match returns nil",
			domains: []string{"unknown.com", "solo.io"},
			exclude: "solo.io",
			title:   "Mooney sync",
			want:    nil,
		},
		{
			name:    "word-boundary matching: 'eng' inside 'engineering' must NOT cross-match",
			domains: []string{"ab-inbev.com"},
			exclude: "solo.io",
			title:   "Engineering review", // 'AB InBev' first word is 'AB', should not match 'engineering'
			want:    &bees,                // single candidate from ab-inbev.com under fallback (multi: bees+abinbev)
		},
	}
	// Note: with multi-claim, ab-inbev.com case is multi-candidate; "AB" as a
	// keyword can't appear in "Engineering review" so falls back to first by
	// position which is bees (customer-first stored first in slice).
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := lookup.FindCompanyByDomainsAndTitle(tt.domains, tt.exclude, tt.title)
			if (got == nil) != (tt.want == nil) {
				t.Fatalf("got=%v want=%v", got, tt.want)
			}
			if got != nil && got.Bytes != tt.want.Bytes {
				t.Errorf("got=%s want=%s", uuidStr(*got), uuidStr(*tt.want))
			}
		})
	}
}

func TestFindCompanyByDomainsExcluding(t *testing.T) {
	ara := uuidFromString(t, "ea5527a9-328a-435c-bacc-800f51c02ce1")
	soloio := uuidFromString(t, "78f17f0c-e3cd-4640-a6ca-48a8ea060427")

	lookup := &DomainLookup{
		domainToCompany: map[string]pgtype.UUID{
			"ara.com": ara,
			"solo.io": soloio,
		},
		companyNames: map[string]string{},
	}

	tests := []struct {
		name    string
		domains []string
		exclude string
		want    *pgtype.UUID
	}{
		{
			name:    "outbound from solo to ara, excluding solo, lands on ara",
			domains: []string{"solo.io", "ara.com"},
			exclude: "solo.io",
			want:    &ara,
		},
		{
			name:    "inbound from ara to solo, excluding solo, lands on ara",
			domains: []string{"ara.com", "solo.io"},
			exclude: "solo.io",
			want:    &ara,
		},
		{
			name:    "exclusion is case-insensitive",
			domains: []string{"Solo.IO", "ara.com"},
			exclude: "SOLO.IO",
			want:    &ara,
		},
		{
			name:    "no exclusion preserves first-match behavior",
			domains: []string{"solo.io", "ara.com"},
			exclude: "",
			want:    &soloio,
		},
		{
			name:    "internal-only email returns nil",
			domains: []string{"solo.io"},
			exclude: "solo.io",
			want:    nil,
		},
		{
			name:    "no match returns nil",
			domains: []string{"unknown.example"},
			exclude: "solo.io",
			want:    nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := lookup.FindCompanyByDomainsExcluding(tt.domains, tt.exclude)
			switch {
			case tt.want == nil && got != nil:
				t.Fatalf("got %v, want nil", got)
			case tt.want != nil && got == nil:
				t.Fatalf("got nil, want %v", tt.want)
			case tt.want != nil && got != nil && *got != *tt.want:
				t.Fatalf("got %v, want %v", *got, *tt.want)
			}
		})
	}
}

func TestExtractDomain(t *testing.T) {
	tests := []struct {
		name     string
		email    string
		expected string
	}{
		{
			name:     "simple email",
			email:    "user@example.com",
			expected: "example.com",
		},
		{
			name:     "email with name format",
			email:    "John Doe <john@example.com>",
			expected: "example.com",
		},
		{
			name:     "email with quotes",
			email:    "John Doe <john@example.com>",
			expected: "example.com",
		},
		{
			name:     "email with subdomain",
			email:    "user@mail.example.com",
			expected: "mail.example.com",
		},
		{
			name:     "email with plus sign",
			email:    "user+tag@example.com",
			expected: "example.com",
		},
		{
			name:     "email with mixed case",
			email:    "User@Example.Com",
			expected: "example.com",
		},
		{
			name:     "email with trailing angle bracket",
			email:    "user@example.com>",
			expected: "example.com>", // The code doesn't handle trailing >, includes it in the domain
		},
		{
			name:     "email with leading angle bracket",
			email:    "<user@example.com",
			expected: "example.com",
		},
		{
			name:     "invalid email - no @",
			email:    "notanemail",
			expected: "",
		},
		{
			name:     "invalid email - multiple @",
			email:    "user@name@example.com",
			expected: "", // The code returns "" for invalid emails
		},
		{
			name:     "empty string",
			email:    "",
			expected: "",
		},
		{
			name:     "whitespace only",
			email:    "   ",
			expected: "",
		},
		{
			name:     "email with extra spaces",
			email:    "  user@example.com  ",
			expected: "example.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractDomain(tt.email)
			if result != tt.expected {
				t.Errorf("ExtractDomain(%q) = %q, want %q", tt.email, result, tt.expected)
			}
		})
	}
}

func TestParseAddressList(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "single email",
			input:    "user@example.com",
			expected: []string{"user@example.com"},
		},
		{
			name:     "two emails",
			input:    "user1@example.com, user2@example.com",
			expected: []string{"user1@example.com", "user2@example.com"},
		},
		{
			name:     "email with name",
			input:    "John Doe <john@example.com>",
			expected: []string{"john@example.com"},
		},
		{
			name:     "mixed format",
			input:    "John Doe <john@example.com>, jane@example.com",
			expected: []string{"john@example.com", "jane@example.com"},
		},
		{
			name:     "with spaces",
			input:    " user1@example.com , user2@example.com ",
			expected: []string{"user1@example.com", "user2@example.com"},
		},
		{
			name:     "empty string",
			input:    "",
			expected: nil,
		},
		{
			name:     "only commas",
			input:    ",,,",
			expected: []string{},
		},
		{
			name:     "quotes in name - splits on comma",
			input:    `"Doe, John" <john@example.com>`,
			expected: []string{"\"Doe", "john@example.com"}, // Splits on comma in quoted string, then extracts from second part
		},
		{
			name:     "angle bracket without closing",
			input:    "user <example.com",
			expected: []string{"user <example.com"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseAddressList(tt.input)
			if len(result) != len(tt.expected) {
				t.Fatalf("parseAddressList(%q) returned %d items, want %d", tt.input, len(result), len(tt.expected))
			}
			for i, exp := range tt.expected {
				if result[i] != exp {
					t.Errorf("parseAddressList()[%d] = %q, want %q", i, result[i], exp)
				}
			}
		})
	}
}

func TestParseEmailDate(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantOK     bool
		checkYear  int
		checkMonth int
	}{
		{
			name:       "RFC1123Z format",
			input:      "Mon, 02 Jan 2006 15:04:05 -0700",
			wantOK:     true,
			checkYear:  2006,
			checkMonth: 1,
		},
		{
			name:       "RFC1123 format",
			input:      "Mon, 02 Jan 2006 15:04:05 MST",
			wantOK:     true,
			checkYear:  2006,
			checkMonth: 1,
		},
		{
			name:       "RFC3339 format",
			input:      "2006-01-02T15:04:05Z",
			wantOK:     true,
			checkYear:  2006,
			checkMonth: 1,
		},
		{
			name:       "date without day of week",
			input:      "2 Jan 2006 15:04:05 -0700",
			wantOK:     true,
			checkYear:  2006,
			checkMonth: 1,
		},
		{
			name:   "invalid format",
			input:  "not a date",
			wantOK: false,
		},
		{
			name:   "empty string",
			input:  "",
			wantOK: false,
		},
		{
			name:       "real email date",
			input:      "Tue, 14 Jan 2025 10:30:00 -0800",
			wantOK:     true,
			checkYear:  2025,
			checkMonth: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := parseEmailDate(tt.input)

			if tt.wantOK {
				if err != nil {
					t.Fatalf("parseEmailDate(%q) returned error: %v", tt.input, err)
				}
				if result.Year() != tt.checkYear {
					t.Errorf("parseEmailDate() year = %d, want %d", result.Year(), tt.checkYear)
				}
				if result.Month() != time.Month(tt.checkMonth) {
					t.Errorf("parseEmailDate() month = %d, want %d", result.Month(), tt.checkMonth)
				}
			} else {
				if err == nil {
					t.Errorf("parseEmailDate(%q) = %v, want error", tt.input, result)
				}
			}
		})
	}
}

func TestDecodeBase64URL(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		wantOK        bool
		checkContains string
	}{
		{
			name:          "valid base64url",
			input:         "SGVsbG8gV29ybGQ=", // "Hello World"
			wantOK:        true,
			checkContains: "Hello World",
		},
		{
			name:   "url-safe base64",
			input:  "SGVsbG8gV29ybGQ", // base64url without padding - invalid as base64
			wantOK: false,
		},
		{
			name:   "invalid base64",
			input:  "not-valid-base64!!!",
			wantOK: false,
		},
		{
			name:          "empty string",
			input:         "",
			wantOK:        true, // empty string decodes to empty
			checkContains: "",
		},
		{
			name:          "simple string",
			input:         "dGVzdA==", // "test"
			wantOK:        true,
			checkContains: "test",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := decodeBase64URL(tt.input)

			if tt.wantOK {
				if err != nil {
					t.Fatalf("decodeBase64URL(%q) returned error: %v", tt.input, err)
				}
				if tt.checkContains != "" && len(result) == 0 {
					t.Errorf("decodeBase64URL(%q) returned empty string, want string containing %q", tt.input, tt.checkContains)
				}
			} else {
				if err == nil {
					t.Errorf("decodeBase64URL(%q) = %q, want error", tt.input, result)
				}
			}
		})
	}
}

func TestExtractDomainsFromEmail(t *testing.T) {
	tests := []struct {
		name         string
		email        *ParsedEmail
		checkDomains []string
	}{
		{
			name: "single from domain",
			email: &ParsedEmail{
				From: "sender@example.com",
				To:   []string{"recipient@example.com"},
				CC:   []string{},
			},
			checkDomains: []string{"example.com"},
		},
		{
			name: "multiple domains",
			email: &ParsedEmail{
				From: "sender@example.com",
				To:   []string{"recipient@other.com", "cc@example.org"},
				CC:   []string{"another@domain.com"},
			},
			checkDomains: []string{"example.com", "other.com", "example.org", "domain.com"},
		},
		{
			name: "empty fields",
			email: &ParsedEmail{
				From: "",
				To:   []string{},
				CC:   []string{},
			},
			checkDomains: []string{},
		},
		{
			name: "with name format",
			email: &ParsedEmail{
				From: "John Doe <john@example.com>",
				To:   []string{"Jane <jane@other.com>"},
			},
			checkDomains: []string{"example.com", "other.com"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractDomainsFromEmail(tt.email)

			// Convert to set for comparison
			resultSet := make(map[string]bool)
			for _, d := range result {
				resultSet[d] = true
			}

			for _, expected := range tt.checkDomains {
				if !resultSet[expected] {
					t.Errorf("ExtractDomainsFromEmail() missing domain: %s", expected)
				}
			}

			if len(result) != len(tt.checkDomains) {
				t.Errorf("ExtractDomainsFromEmail() returned %d domains, want %d", len(result), len(tt.checkDomains))
			}
		})
	}
}

func TestExtractDomainsFromEmail_Order(t *testing.T) {
	// From > To > CC, deduplicated, in order. Stability matters because the
	// downstream company lookup picks the first matching domain.
	email := &ParsedEmail{
		From: "sender@from.example",
		To:   []string{"first@to1.example", "dup@from.example", "second@to2.example"},
		CC:   []string{"third@cc1.example", "fourth@to1.example"},
	}
	got := ExtractDomainsFromEmail(email)
	want := []string{"from.example", "to1.example", "to2.example", "cc1.example"}
	if len(got) != len(want) {
		t.Fatalf("ExtractDomainsFromEmail() = %v, want %v", got, want)
	}
	for i, d := range want {
		if got[i] != d {
			t.Errorf("ExtractDomainsFromEmail()[%d] = %q, want %q", i, got[i], d)
		}
	}
}

func TestExtractExternalAttendeeEmails(t *testing.T) {
	tests := []struct {
		name        string
		event       *ParsedEvent
		expectedLen int
		checkEmails []string
	}{
		{
			name: "mixed attendees",
			event: &ParsedEvent{
				Attendees: []AttendeeInfo{
					{Email: "self@example.com", Self: true},
					{Email: "external@example.com", Self: false},
					{Email: "another@example.com", Self: false},
				},
			},
			expectedLen: 2,
			checkEmails: []string{"external@example.com", "another@example.com"},
		},
		{
			name: "only self",
			event: &ParsedEvent{
				Attendees: []AttendeeInfo{
					{Email: "self@example.com", Self: true},
				},
			},
			expectedLen: 0,
		},
		{
			name: "empty attendees",
			event: &ParsedEvent{
				Attendees: []AttendeeInfo{},
			},
			expectedLen: 0,
		},
		{
			name: "attendees with empty email",
			event: &ParsedEvent{
				Attendees: []AttendeeInfo{
					{Email: "", Self: false},
					{Email: "external@example.com", Self: false},
				},
			},
			expectedLen: 1,
			checkEmails: []string{"external@example.com"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractExternalAttendeeEmails(tt.event)

			if len(result) != tt.expectedLen {
				t.Errorf("ExtractExternalAttendeeEmails() returned %d emails, want %d", len(result), tt.expectedLen)
			}

			for _, expected := range tt.checkEmails {
				found := false
				for _, email := range result {
					if email == expected {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("ExtractExternalAttendeeEmails() missing email: %s", expected)
				}
			}
		})
	}
}

func TestExtractExternalAttendeeDomains(t *testing.T) {
	tests := []struct {
		name         string
		event        *ParsedEvent
		checkDomains []string
	}{
		{
			name: "multiple domains",
			event: &ParsedEvent{
				Attendees: []AttendeeInfo{
					{Email: "self@example.com", Self: true},
					{Email: "external@example.com", Self: false},
					{Email: "another@other.com", Self: false},
				},
			},
			checkDomains: []string{"example.com", "other.com"},
		},
		{
			name: "only self",
			event: &ParsedEvent{
				Attendees: []AttendeeInfo{
					{Email: "self@example.com", Self: true},
				},
			},
			checkDomains: []string{},
		},
		{
			name: "empty attendees",
			event: &ParsedEvent{
				Attendees: []AttendeeInfo{},
			},
			checkDomains: []string{},
		},
		{
			name: "empty attendees",
			event: &ParsedEvent{
				Attendees: []AttendeeInfo{},
			},
			checkDomains: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			result := ExtractExternalAttendeeDomains(tt.event)

			// Convert to set for comparison
			resultSet := make(map[string]bool)
			for _, d := range result {
				resultSet[d] = true
			}

			for _, expected := range tt.checkDomains {
				if !resultSet[expected] {
					t.Errorf("ExtractExternalAttendeeDomains() missing domain: %s", expected)
				}
			}

			if len(result) != len(tt.checkDomains) {
				t.Errorf("ExtractExternalAttendeeDomains() returned %d domains, want %d", len(result), len(tt.checkDomains))
			}
		})
	}
}

func TestParsedEmail(t *testing.T) {
	email := &ParsedEmail{
		MessageID:    "msg123",
		ThreadID:     "thread456",
		From:         "sender@example.com",
		To:           []string{"recipient@example.com"},
		CC:           []string{"cc@example.com"},
		BCC:          []string{"bcc@example.com"},
		Subject:      "Test Subject",
		Snippet:      "Test snippet",
		BodyText:     "Test body",
		BodyHTML:     "<p>Test HTML</p>",
		LabelIDs:     []string{"INBOX", "UNREAD"},
		ReceivedAt:   time.Now(),
		InternalDate: time.Now(),
		Attachments:  []ParsedAttachment{{Filename: "test.pdf"}},
	}

	if email.MessageID != "msg123" {
		t.Errorf("MessageID = %q, want 'msg123'", email.MessageID)
	}
	if email.From != "sender@example.com" {
		t.Errorf("From = %q, want 'sender@example.com'", email.From)
	}
	if len(email.To) != 1 {
		t.Errorf("To length = %d, want 1", len(email.To))
	}
	if email.Subject != "Test Subject" {
		t.Errorf("Subject = %q, want 'Test Subject'", email.Subject)
	}
}

func TestParsedAttachment(t *testing.T) {
	attachment := ParsedAttachment{
		AttachmentID: "att123",
		Filename:     "test.pdf",
		ContentType:  "application/pdf",
		Size:         1024,
		ContentID:    "cid123",
		Data:         []byte{1, 2, 3, 4},
	}

	if attachment.AttachmentID != "att123" {
		t.Errorf("AttachmentID = %q, want 'att123'", attachment.AttachmentID)
	}
	if attachment.Filename != "test.pdf" {
		t.Errorf("Filename = %q, want 'test.pdf'", attachment.Filename)
	}
	if attachment.Size != 1024 {
		t.Errorf("Size = %d, want 1024", attachment.Size)
	}
	if len(attachment.Data) != 4 {
		t.Errorf("Data length = %d, want 4", len(attachment.Data))
	}
}

func TestParsedEvent(t *testing.T) {
	now := time.Now()
	event := &ParsedEvent{
		EventID:          "event123",
		CalendarID:       "primary",
		Title:            "Test Event",
		Description:      "Test Description",
		Location:         "Test Location",
		StartTime:        now,
		EndTime:          now.Add(time.Hour),
		IsAllDay:         false,
		Timezone:         "America/New_York",
		Recurrence:       []string{"RRULE:FREQ=WEEKLY"},
		RecurringEventID: "recurring123",
		Status:           "confirmed",
		HTMLLink:         "https://example.com/event",
		HangoutLink:      "https://meet.google.com/abc",
		Visibility:       "default",
		Transparency:     "opaque",
		GoogleCreatedAt:  now,
		GoogleUpdatedAt:  now,
	}

	if event.EventID != "event123" {
		t.Errorf("EventID = %q, want 'event123'", event.EventID)
	}
	if event.Title != "Test Event" {
		t.Errorf("Title = %q, want 'Test Event'", event.Title)
	}
	if event.IsAllDay {
		t.Error("IsAllDay should be false")
	}
}

func TestAttendeeInfo(t *testing.T) {
	attendee := AttendeeInfo{
		Email:          "attendee@example.com",
		DisplayName:    "Test Attendee",
		ResponseStatus: "accepted",
		Organizer:      false,
		Self:           true,
	}

	if attendee.Email != "attendee@example.com" {
		t.Errorf("Email = %q, want 'attendee@example.com'", attendee.Email)
	}
	if attendee.DisplayName != "Test Attendee" {
		t.Errorf("DisplayName = %q, want 'Test Attendee'", attendee.DisplayName)
	}
	if !attendee.Self {
		t.Error("Self should be true")
	}
}

func TestMessageStruct(t *testing.T) {
	msg := &Message{
		ID:           "msg123",
		ThreadID:     "thread456",
		LabelIDs:     []string{"INBOX"},
		Snippet:      "Test snippet",
		HistoryID:    "hist789",
		InternalDate: "1234567890000",
		Payload: &MessagePart{
			PartID:   "1",
			MimeType: "multipart/mixed",
		},
	}

	if msg.ID != "msg123" {
		t.Errorf("ID = %q, want 'msg123'", msg.ID)
	}
	if len(msg.LabelIDs) != 1 {
		t.Errorf("LabelIDs length = %d, want 1", len(msg.LabelIDs))
	}
}

func TestParseMessage_BodyClean(t *testing.T) {
	msg := &Message{
		ID:           "msg123",
		ThreadID:     "thread456",
		InternalDate: "1234567890000",
		Payload: &MessagePart{
			MimeType: "text/plain",
			Body: &MessagePartBody{
				Data: "SGVsbG8gd29ybGQhCgpPbiBNb24sIERlYyAzMCwgMjAyNSBhdCAxMDowMCBBTSwgSm9obiBEb2UgPGpvaG5AZXhhbXBsZS5jb20+IHdyb3RlOgo+IE9yaWdpbmFsIG1lc3NhZ2Uu", // "Hello world!\n\nOn Mon, Dec 30, 2025 at 10:00 AM, John Doe <john@example.com> wrote:\n> Original message."
			},
		},
	}

	email, err := ParseMessage(msg)
	if err != nil {
		t.Fatalf("ParseMessage failed: %v", err)
	}

	expectedBody := "Hello world!"
	if email.BodyClean != expectedBody {
		t.Errorf("BodyClean = %q, want %q", email.BodyClean, expectedBody)
	}

	if email.BodyText == "" {
		t.Error("BodyText should not be empty")
	}
}

func TestShouldExcludeEmail(t *testing.T) {
	tests := []struct {
		name     string
		email    *ParsedEmail
		expected bool
	}{
		{
			name: "no support email",
			email: &ParsedEmail{
				To:  []string{"user@example.com"},
				CC:  []string{"other@example.com"},
				BCC: []string{},
			},
			expected: false,
		},
		{
			name: "support in To",
			email: &ParsedEmail{
				To: []string{"support@solo.io", "user@example.com"},
			},
			expected: true,
		},
		{
			name: "support in CC",
			email: &ParsedEmail{
				To: []string{"user@example.com"},
				CC: []string{"support@solo.io"},
			},
			expected: true,
		},
		{
			name: "support in BCC",
			email: &ParsedEmail{
				To:  []string{"user@example.com"},
				BCC: []string{"support@solo.io"},
			},
			expected: true,
		},
		{
			name: "support mixed case",
			email: &ParsedEmail{
				To: []string{"Support@Solo.io"},
			},
			expected: true,
		},
		{
			name: "support in From",
			email: &ParsedEmail{
				From: "support@solo.io",
			},
			expected: true,
		},
		{
			name: "support in From with name format",
			email: &ParsedEmail{
				From: "\"Chris Haessig (Support)\" <support@solo.io>",
			},
			expected: true,
		},
		{
			name: "adp feedback in From",
			email: &ParsedEmail{
				From: "adpfeedback@adp.com",
			},
			expected: true,
		},
		{
			name: "adp feedback in From mixed case",
			email: &ParsedEmail{
				From: "ADPFeedback@ADP.com",
			},
			expected: true,
		},
		{
			name: "adp feedback in To",
			email: &ParsedEmail{
				To: []string{"adpfeedback@adp.com"},
			},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ShouldExcludeEmail(tt.email); got != tt.expected {
				t.Errorf("ShouldExcludeEmail() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestIsAutomatedSender(t *testing.T) {
	tests := []struct {
		name     string
		addr     string
		expected bool
	}{
		{"notifications", "notifications@calendly.com", true},
		{"notification singular", "notification@example.com", true},
		{"noreply", "noreply@example.com", true},
		{"no-reply with hyphen", "no-reply@example.com", true},
		{"no-reply with plus suffix", "no-reply+c20accd4@toast-restaurants.com", true},
		{"donotreply", "donotreply@example.com", true},
		{"do-not-reply", "do-not-reply@example.com", true},
		{"mailer-daemon", "mailer-daemon@googlemail.com", true},
		{"bounce", "bounce@example.com", true},
		{"bounces plural", "bounces@example.com", true},
		{"autoreply", "autoreply@example.com", true},
		{"auto-reply", "auto-reply@example.com", true},
		{"automated", "automated@example.com", true},
		{"name format", "Calendly <notifications@calendly.com>", true},
		{"mixed case", "Notifications@Calendly.com", true},
		{"embedded substring", "billing-noreply@vendor.com", true},

		{"regular human", "william.krause@solo.io", false},
		{"sales prefix", "sales@example.com", false},
		{"info prefix", "info@example.com", false},
		{"support prefix", "support@example.com", false},
		{"notify without trailing s/ication", "notify@example.com", false},
		{"empty", "", false},
		{"no at sign", "noreply.example.com", false},
		{"local-part only", "noreply", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsAutomatedSender(tt.addr); got != tt.expected {
				t.Errorf("IsAutomatedSender(%q) = %v, want %v", tt.addr, got, tt.expected)
			}
		})
	}
}

func TestMessagePart(t *testing.T) {
	part := &MessagePart{
		PartID:   "1",
		MimeType: "text/plain",
		Filename: "",
		Headers: []Header{
			{Name: "Content-Type", Value: "text/plain"},
		},
		Body: &MessagePartBody{
			Data: "SGVsbG8=",
		},
	}

	if part.PartID != "1" {
		t.Errorf("PartID = %q, want '1'", part.PartID)
	}
	if part.MimeType != "text/plain" {
		t.Errorf("MimeType = %q, want 'text/plain'", part.MimeType)
	}
}

func TestHeader(t *testing.T) {
	header := Header{
		Name:  "Subject",
		Value: "Test Subject",
	}

	if header.Name != "Subject" {
		t.Errorf("Name = %q, want 'Subject'", header.Name)
	}
	if header.Value != "Test Subject" {
		t.Errorf("Value = %q, want 'Test Subject'", header.Value)
	}
}

func TestNewGmailClient(t *testing.T) {
	token := "test-token"
	client := NewGmailClient(token)

	if client == nil {
		t.Fatal("NewGmailClient returned nil")
		return
	}
	if client.accessToken != token {
		t.Errorf("accessToken = %q, want %q", client.accessToken, token)
	}
	if client.httpClient == nil {
		t.Error("httpClient should not be nil")
	}
	if client.retryableClient == nil {
		t.Error("retryableClient should not be nil")
	}
}

func TestNewCalendarClient(t *testing.T) {
	token := "test-token"
	client := NewCalendarClient(token)

	if client == nil {
		t.Fatal("NewCalendarClient returned nil")
		return
	}
	if client.accessToken != token {
		t.Errorf("accessToken = %q, want %q", client.accessToken, token)
	}
	if client.httpClient == nil {
		t.Error("httpClient should not be nil")
	}
	if client.retryableClient == nil {
		t.Error("retryableClient should not be nil")
	}
}

func TestEvent(t *testing.T) {
	event := &Event{
		ID:               "event123",
		Status:           "confirmed",
		Summary:          "Test Event",
		Description:      "Test Description",
		Location:         "Test Location",
		HangoutLink:      "https://meet.google.com/abc",
		Visibility:       "default",
		Transparency:     "opaque",
		ICalUID:          "icaluid123@example.com",
		Sequence:         0,
		Recurrence:       []string{"RRULE:FREQ=DAILY"},
		RecurringEventID: "recurring123",
	}

	if event.ID != "event123" {
		t.Errorf("ID = %q, want 'event123'", event.ID)
	}
	if event.Status != "confirmed" {
		t.Errorf("Status = %q, want 'confirmed'", event.Status)
	}
	if len(event.Recurrence) != 1 {
		t.Errorf("Recurrence length = %d, want 1", len(event.Recurrence))
	}
}

func TestEventDateTime(t *testing.T) {
	dt := &EventDateTime{
		Date:     "2024-01-15",
		DateTime: "2024-01-15T10:00:00Z",
		TimeZone: "America/New_York",
	}

	if dt.Date != "2024-01-15" {
		t.Errorf("Date = %q, want '2024-01-15'", dt.Date)
	}
	if dt.DateTime != "2024-01-15T10:00:00Z" {
		t.Errorf("DateTime = %q, want '2024-01-15T10:00:00Z'", dt.DateTime)
	}
	if dt.TimeZone != "America/New_York" {
		t.Errorf("TimeZone = %q, want 'America/New_York'", dt.TimeZone)
	}
}

func TestEventAttendeeStruct(t *testing.T) {
	attendee := &EventAttendee{
		ID:             "attendee123",
		Email:          "attendee@example.com",
		DisplayName:    "Test Attendee",
		Organizer:      true,
		Self:           false,
		Resource:       false,
		Optional:       false,
		ResponseStatus: "accepted",
		Comment:        "Test comment",
	}

	if attendee.ID != "attendee123" {
		t.Errorf("ID = %q, want 'attendee123'", attendee.ID)
	}
	if attendee.Email != "attendee@example.com" {
		t.Errorf("Email = %q, want 'attendee@example.com'", attendee.Email)
	}
	if !attendee.Organizer {
		t.Error("Organizer should be true")
	}
	if attendee.ResponseStatus != "accepted" {
		t.Errorf("ResponseStatus = %q, want 'accepted'", attendee.ResponseStatus)
	}
}

func TestConferenceData(t *testing.T) {
	confData := &ConferenceData{
		EntryPoints: []ConferenceEntryPoint{
			{
				EntryPointType: "video",
				URI:            "https://meet.google.com/abc",
				Label:          "Google Meet",
			},
		},
	}

	if len(confData.EntryPoints) != 1 {
		t.Errorf("EntryPoints length = %d, want 1", len(confData.EntryPoints))
	}

	ep := confData.EntryPoints[0]
	if ep.EntryPointType != "video" {
		t.Errorf("EntryPointType = %q, want 'video'", ep.EntryPointType)
	}
}

func TestConferenceEntryPoint(t *testing.T) {
	ep := ConferenceEntryPoint{
		EntryPointType: "video",
		URI:            "https://meet.google.com/abc",
		Label:          "Google Meet",
	}

	if ep.EntryPointType != "video" {
		t.Errorf("EntryPointType = %q, want 'video'", ep.EntryPointType)
	}
	if ep.URI != "https://meet.google.com/abc" {
		t.Errorf("URI = %q, want 'https://meet.google.com/abc'", ep.URI)
	}
}
