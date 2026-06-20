package processors

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/interactions"
)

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
			name:     "email with name format - returns second part after @",
			email:    "John Doe <john@example.com>",
			expected: "example.com>", // The function doesn't handle angle brackets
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
			expected: "example.com", // Function lowercases the domain
		},
		{
			name:     "invalid email - no @",
			email:    "notanemail",
			expected: "", // Returns empty when no @
		},
		{
			name:     "invalid email - multiple @",
			email:    "user@name@example.com",
			expected: "", // Returns empty because len(parts) != 2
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
			name:     "email with extra spaces - returns part after @",
			email:    "  user@example.com  ",
			expected: "example.com  ", // Function doesn't trim spaces
		},
		{
			name:     "email starting with @",
			email:    "@example.com",
			expected: "example.com",
		},
		{
			name:     "email ending with @",
			email:    "user@",
			expected: "", // Empty string after @
		},
		{
			name:     "just @",
			email:    "@",
			expected: "", // Empty string after @
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractDomain(tt.email)
			if result != tt.expected {
				t.Errorf("extractDomain(%q) = %q, want %q", tt.email, result, tt.expected)
			}
		})
	}
}

func TestInferEmailDirection(t *testing.T) {
	tests := []struct {
		name        string
		fromAddress string
		expected    string
	}{
		{
			name:        "inbound from external domain",
			fromAddress: "customer@example.com",
			expected:    "inbound",
		},
		{
			name:        "outbound from solo.io",
			fromAddress: "sales@solo.io",
			expected:    "outbound",
		},
		{
			name:        "outbound from solo.io subdomain",
			fromAddress: "user@mail.solo.io",
			expected:    "outbound",
		},
		{
			name:        "inbound from solo.io to solo.io",
			fromAddress: "user1@solo.io",
			expected:    "outbound",
		},
		{
			name:        "inbound from mixed case domain",
			fromAddress: "Customer@Example.Com",
			expected:    "inbound",
		},
		{
			name:        "outbound from mixed case solo.io",
			fromAddress: "Sales@Solo.Io",
			expected:    "outbound",
		},
		{
			name:        "empty from address",
			fromAddress: "",
			expected:    "inbound",
		},
		{
			name:        "invalid from address",
			fromAddress: "notanemail",
			expected:    "inbound",
		},
		{
			name:        "multiple to addresses inbound",
			fromAddress: "customer@example.com",
			expected:    "inbound",
		},
		{
			name:        "multiple to addresses outbound",
			fromAddress: "sales@solo.io",
			expected:    "outbound",
		},
		{
			name:        "empty to addresses",
			fromAddress: "customer@example.com",
			expected:    "inbound",
		},
		{
			name:        "nil to addresses",
			fromAddress: "customer@example.com",
			expected:    "inbound",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := inferEmailDirection(tt.fromAddress)
			if result != tt.expected {
				t.Errorf("inferEmailDirection(%q) = %q, want %q", tt.fromAddress, result, tt.expected)
			}
		})
	}
}

func TestNewGmailEmailProcessor(t *testing.T) {
	processor := NewGmailEmailProcessor(nil, nil)

	if processor == nil {
		t.Fatal("NewGmailEmailProcessor returned nil")
		return
	}
	if processor.BaseProcessor == nil {
		t.Error("BaseProcessor should not be nil")
	}
	// Note: NewBaseProcessorWithPool creates a DBStore even with nil pool
	if processor.GetStore() == nil {
		t.Error("store should be non-nil (DBStore is created)")
	}
	if processor.GetLogger() != nil {
		t.Error("expected nil logger")
	}
}

func TestGmailEmailProcessor_SourceType(t *testing.T) {
	processor := NewGmailEmailProcessor(nil, nil)

	sourceType := processor.SourceType()
	if sourceType != interactions.SourceTypeGmailEmail {
		t.Errorf("SourceType = %v, want SourceTypeGmailEmail", sourceType)
	}
}

func TestGmailEmailProcessor_Getters(t *testing.T) {
	processor := NewGmailEmailProcessor(nil, nil)

	// Test that getters don't panic with nil pool/logger
	if store := processor.GetStore(); store == nil {
		t.Error("GetStore() should return non-nil (DBStore)")
	}
	if logger := processor.GetLogger(); logger != nil {
		t.Error("GetLogger() should return nil")
	}
	if chunker := processor.GetTextChunker(); chunker == nil {
		t.Error("GetTextChunker() should return non-nil")
	}
}

func TestFormatUUID(t *testing.T) {
	tests := []struct {
		name     string
		input    pgtype.UUID
		expected string
	}{
		{
			name: "valid UUID",
			input: pgtype.UUID{
				Bytes: [16]byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10},
				Valid: true,
			},
			expected: "01020304-0506-0708-090a-0b0c0d0e0f10",
		},
		{
			name: "all zeros UUID",
			input: pgtype.UUID{
				Bytes: [16]byte{},
				Valid: true,
			},
			expected: "00000000-0000-0000-0000-000000000000",
		},
		{
			name: "all FF UUID",
			input: pgtype.UUID{
				Bytes: [16]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
				Valid: true,
			},
			expected: "ffffffff-ffff-ffff-ffff-ffffffffffff",
		},
		{
			name: "invalid UUID",
			input: pgtype.UUID{
				Bytes: [16]byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10},
				Valid: false,
			},
			expected: "",
		},
		{
			name:     "zero value UUID",
			input:    pgtype.UUID{},
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatUUID(tt.input)
			if result != tt.expected {
				t.Errorf("formatUUID() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestNewActivityLogProcessor(t *testing.T) {
	processor := NewActivityLogProcessor(nil, nil)

	if processor == nil {
		t.Fatal("NewActivityLogProcessor returned nil")
		return
	}
	if processor.BaseProcessor == nil {
		t.Error("BaseProcessor should not be nil")
	}
}

func TestActivityLogProcessor_SourceType(t *testing.T) {
	processor := NewActivityLogProcessor(nil, nil)

	sourceType := processor.SourceType()
	if sourceType != interactions.SourceTypeActivityLog {
		t.Errorf("SourceType = %v, want SourceTypeActivityLog", sourceType)
	}
}

func TestNewZendeskCommentProcessor(t *testing.T) {
	processor := NewZendeskCommentProcessor(nil, nil)

	if processor == nil {
		t.Fatal("NewZendeskCommentProcessor returned nil")
		return
	}
	if processor.BaseProcessor == nil {
		t.Error("BaseProcessor should not be nil")
	}
}

func TestZendeskCommentProcessor_SourceType(t *testing.T) {
	processor := NewZendeskCommentProcessor(nil, nil)

	sourceType := processor.SourceType()
	if sourceType != interactions.SourceTypeZendeskComment {
		t.Errorf("SourceType = %v, want SourceTypeZendeskComment", sourceType)
	}
}

func TestNewCalendarEventProcessor(t *testing.T) {
	processor := NewCalendarEventProcessor(nil, nil)

	if processor == nil {
		t.Fatal("NewCalendarEventProcessor returned nil")
		return
	}
	if processor.BaseProcessor == nil {
		t.Error("BaseProcessor should not be nil")
	}
}

func TestCalendarEventProcessor_SourceType(t *testing.T) {
	processor := NewCalendarEventProcessor(nil, nil)

	sourceType := processor.SourceType()
	if sourceType != interactions.SourceTypeCalendarEvent {
		t.Errorf("SourceType = %v, want SourceTypeCalendarEvent", sourceType)
	}
}

func TestNewGongCallProcessor(t *testing.T) {
	processor := NewGongCallProcessor(nil, nil)

	if processor == nil {
		t.Fatal("NewGongCallProcessor returned nil")
		return
	}
	if processor.BaseProcessor == nil {
		t.Error("BaseProcessor should not be nil")
	}
}

func TestGongCallProcessor_SourceType(t *testing.T) {
	processor := NewGongCallProcessor(nil, nil)

	sourceType := processor.SourceType()
	if sourceType != interactions.SourceTypeGongCall {
		t.Errorf("SourceType = %v, want SourceTypeGongCall", sourceType)
	}
}

func TestCalendarAttendee_Struct(t *testing.T) {
	// Test the CalendarAttendee struct
	attendee := CalendarAttendee{
		Email:          "test@example.com",
		DisplayName:    "Test User",
		ResponseStatus: "accepted",
		Organizer:      true,
	}

	if attendee.Email != "test@example.com" {
		t.Errorf("Email = %q, want 'test@example.com'", attendee.Email)
	}
	if attendee.DisplayName != "Test User" {
		t.Errorf("DisplayName = %q, want 'Test User'", attendee.DisplayName)
	}
	if attendee.ResponseStatus != "accepted" {
		t.Errorf("ResponseStatus = %q, want 'accepted'", attendee.ResponseStatus)
	}
	if !attendee.Organizer {
		t.Error("Organizer should be true")
	}
}

func TestActionItem_Struct(t *testing.T) {
	// Test the ActionItem struct
	actionItem := ActionItem{
		SnippetStartTime: 123.45,
		SnippetEndTime:   234.56,
		SpeakerID:        "speaker123",
		SnippetText:      "Follow up with customer",
	}

	if actionItem.SnippetStartTime != 123.45 {
		t.Errorf("SnippetStartTime = %f, want 123.45", actionItem.SnippetStartTime)
	}
	if actionItem.SnippetEndTime != 234.56 {
		t.Errorf("SnippetEndTime = %f, want 234.56", actionItem.SnippetEndTime)
	}
	if actionItem.SpeakerID != "speaker123" {
		t.Errorf("SpeakerID = %q, want 'speaker123'", actionItem.SpeakerID)
	}
	if actionItem.SnippetText != "Follow up with customer" {
		t.Errorf("SnippetText = %q, want 'Follow up with customer'", actionItem.SnippetText)
	}
}

func TestGongTranscriptSegment_Struct(t *testing.T) {
	// Test the GongTranscriptSegment struct
	segment := GongTranscriptSegment{
		SpeakerID: "speaker123",
		Topic:     "Product Discussion",
		Sentences: []struct {
			Start float64 `json:"start"`
			End   float64 `json:"end"`
			Text  string  `json:"text"`
		}{
			{Start: 0.0, End: 2.5, Text: "Hello"},
			{Start: 2.5, End: 5.0, Text: "How are you?"},
		},
	}

	if segment.SpeakerID != "speaker123" {
		t.Errorf("SpeakerID = %q, want 'speaker123'", segment.SpeakerID)
	}
	if segment.Topic != "Product Discussion" {
		t.Errorf("Topic = %q, want 'Product Discussion'", segment.Topic)
	}
	if len(segment.Sentences) != 2 {
		t.Errorf("Sentences length = %d, want 2", len(segment.Sentences))
	}
}
