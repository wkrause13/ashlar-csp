package zendesk

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readFixture loads a JSON payload fixture from testdata/. These fixtures are
// real webhook payloads captured from Zendesk, used as ground truth for the
// parser. Any future shape drift will surface as a test failure rather than a
// production-traffic regression.
func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	path := filepath.Join("testdata", name)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading fixture %s: %v", path, err)
	}
	return b
}

func TestParseWebhookEvent_RealTicketCreatedFixture(t *testing.T) {
	body := readFixture(t, "ticket_created.json")

	e, err := ParseWebhookEvent(body)
	if err != nil {
		t.Fatalf("ParseWebhookEvent: %v", err)
	}
	if e.ID != "475d62a7-a0e7-4f24-9c10-1234567890ab" {
		t.Errorf("ID = %q, want 475d62a7-a0e7-4f24-9c10-1234567890ab", e.ID)
	}
	if e.Type != EventTypeTicketCreated {
		t.Errorf("Type = %q, want %q", e.Type, EventTypeTicketCreated)
	}
	if e.TicketID != 8758 {
		t.Errorf("TicketID = %d, want 8758 (parsed from subject zen:ticket:8758)", e.TicketID)
	}
	if e.Comment != nil {
		t.Errorf("Comment = %+v, want nil (ticket events have no comment in the webhook)", e.Comment)
	}
	// Time should be parsed from the event-level field.
	if e.Time.IsZero() {
		t.Errorf("Time was zero; want parsed from the event-level time field")
	}
}

func TestParseWebhookEvent_RealCommentAddedFixture(t *testing.T) {
	body := readFixture(t, "ticket_comment_added.json")

	e, err := ParseWebhookEvent(body)
	if err != nil {
		t.Fatalf("ParseWebhookEvent: %v", err)
	}
	if e.Type != EventTypeTicketCommentAdded {
		t.Errorf("Type = %q, want %q", e.Type, EventTypeTicketCommentAdded)
	}
	if e.TicketID != 8761 {
		t.Errorf("TicketID = %d, want 8761 (parsed from subject zen:ticket:8761)", e.TicketID)
	}
	if e.Comment == nil {
		t.Fatal("Comment = nil, want non-nil")
	}
	if e.Comment.ID != 49281992711060 {
		t.Errorf("Comment.ID = %d, want 49281992711060 (parsed from string id)", e.Comment.ID)
	}
	if !strings.HasPrefix(e.Comment.Body, "Thanks for the report") {
		t.Errorf("Comment.Body = %q, want prefix 'Thanks for the report'", e.Comment.Body)
	}
	if !e.Comment.IsPublic {
		t.Errorf("Comment.IsPublic = false, want true")
	}
	if e.Comment.Author.ID != 23725071870484 {
		t.Errorf("Comment.Author.ID = %d, want 23725071870484", e.Comment.Author.ID)
	}
	if e.Comment.Author.Name != "Will Krause" {
		t.Errorf("Comment.Author.Name = %q, want %q", e.Comment.Author.Name, "Will Krause")
	}
	if !e.Comment.Author.IsStaff {
		t.Errorf("Comment.Author.IsStaff = false, want true")
	}
}

func TestParseWebhookEvent_TicketCreatedMinimal(t *testing.T) {
	// Minimal happy-path covering the subject extraction without the full
	// detail block. Verifies the parser doesn't depend on `detail` content.
	raw := []byte(`{
	  "id":"01HJFABC",
	  "type":"zen:event-type:ticket.created",
	  "time":"2026-05-14T14:30:00Z",
	  "subject":"zen:ticket:12345",
	  "event":{"meta":{}}
	}`)
	e, err := ParseWebhookEvent(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if e.TicketID != 12345 {
		t.Errorf("TicketID = %d, want 12345", e.TicketID)
	}
	if e.Comment != nil {
		t.Errorf("Comment = %+v, want nil", e.Comment)
	}
}

func TestParseWebhookEvent_TicketUpdated(t *testing.T) {
	raw := []byte(`{
	  "id":"01HJFUPD",
	  "type":"zen:event-type:ticket.updated",
	  "time":"2026-05-14T14:35:00Z",
	  "subject":"zen:ticket:67890",
	  "event":{"meta":{}}
	}`)
	e, err := ParseWebhookEvent(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if e.Type != EventTypeTicketUpdated {
		t.Errorf("Type = %q, want %q", e.Type, EventTypeTicketUpdated)
	}
	if e.TicketID != 67890 {
		t.Errorf("TicketID = %d, want 67890", e.TicketID)
	}
	if e.Comment != nil {
		t.Errorf("Comment = %+v, want nil", e.Comment)
	}
}

func TestParseWebhookEvent_UnknownTypePreservesEnvelopeAndTicketID(t *testing.T) {
	// Unknown types: don't fail the parse — we still want the inbox row and
	// the ticket id (so the 'ignored' marker carries useful context).
	raw := []byte(`{
	  "id":"x",
	  "type":"zen:event-type:some.other",
	  "time":"2026-05-14T14:31:00Z",
	  "subject":"zen:ticket:42",
	  "event":{"whatever":true}
	}`)
	e, err := ParseWebhookEvent(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if e.ID != "x" {
		t.Errorf("ID = %q, want %q", e.ID, "x")
	}
	if e.Type != "zen:event-type:some.other" {
		t.Errorf("Type = %q, want %q", e.Type, "zen:event-type:some.other")
	}
	if e.Comment != nil {
		t.Errorf("Comment = %+v, want nil", e.Comment)
	}
	if e.TicketID != 42 {
		t.Errorf("TicketID = %d, want 42 (subject parsed even for unknown types)", e.TicketID)
	}
}

func TestParseWebhookEvent_MalformedTopLevelJSON_Errors(t *testing.T) {
	_, err := ParseWebhookEvent([]byte(`{not json`))
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestParseWebhookEvent_MalformedTicketBody_Errors(t *testing.T) {
	raw := []byte(`{"id":"x","type":"zen:event-type:ticket.created","time":"2026-05-14T14:30:00Z","subject":"zen:ticket:1","event":"not an object"}`)
	_, err := ParseWebhookEvent(raw)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestParseWebhookEvent_MalformedCommentBody_Errors(t *testing.T) {
	raw := []byte(`{"id":"x","type":"zen:event-type:ticket.comment_added","time":"2026-05-14T14:30:00Z","subject":"zen:ticket:1","event":"not an object"}`)
	_, err := ParseWebhookEvent(raw)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestParseWebhookEvent_EmptyEventField_DoesNotPanic(t *testing.T) {
	// Defensive: a known event type with no "event" field should NOT panic
	// and must return the envelope cleanly with nil Comment.
	raw := []byte(`{"id":"x","type":"zen:event-type:ticket.created","time":"2026-05-14T14:30:00Z","subject":"zen:ticket:7"}`)

	e, err := ParseWebhookEvent(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if e == nil {
		t.Fatal("got nil event, want non-nil envelope")
	}
	if e.Comment != nil {
		t.Errorf("Comment = %+v, want nil", e.Comment)
	}
	if e.TicketID != 7 {
		t.Errorf("TicketID = %d, want 7", e.TicketID)
	}
}

func TestParseWebhookEvent_NullEventField_TreatedAsEmpty(t *testing.T) {
	raw := []byte(`{"id":"x","type":"zen:event-type:ticket.created","time":"2026-05-14T14:30:00Z","subject":"zen:ticket:7","event":null}`)

	e, err := ParseWebhookEvent(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if e == nil {
		t.Fatal("got nil event")
	}
	if e.Comment != nil {
		t.Errorf("Comment = %+v, want nil for event:null", e.Comment)
	}
}

func TestParseWebhookEvent_SubjectMissing_TicketIDZero(t *testing.T) {
	// Subjects we haven't observed: don't crash; just leave TicketID = 0
	// and let the processor return a clear error from there.
	raw := []byte(`{"id":"x","type":"zen:event-type:ticket.created","time":"2026-05-14T14:30:00Z","event":{}}`)
	e, err := ParseWebhookEvent(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if e.TicketID != 0 {
		t.Errorf("TicketID = %d, want 0 when subject is absent", e.TicketID)
	}
}

func TestParseWebhookEvent_CommentBadAuthorID_Errors(t *testing.T) {
	// We accept whatever Zendesk sends, but a non-numeric author id is a hard
	// parser error — better surfacing it as failed than silently writing 0.
	raw := []byte(`{
	  "id":"x",
	  "type":"zen:event-type:ticket.comment_added",
	  "time":"2026-05-14T14:31:00Z",
	  "subject":"zen:ticket:5",
	  "event":{"comment":{"id":"99","body":"hi","is_public":true,"author":{"id":"not-a-number","name":"X","is_staff":false}}}
	}`)
	_, err := ParseWebhookEvent(raw)
	if err == nil {
		t.Fatal("expected error for non-numeric author id, got nil")
	}
}

func TestReconstructCommentHTMLBody_PlainText(t *testing.T) {
	got := ReconstructCommentHTMLBody("hello")
	want := `<div class="zd-comment" dir="auto"><p dir="auto">hello</p></div>`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestReconstructCommentHTMLBody_EscapesHTML(t *testing.T) {
	got := ReconstructCommentHTMLBody(`<script>alert('xss')</script>`)
	want := `<div class="zd-comment" dir="auto"><p dir="auto">&lt;script&gt;alert(&#39;xss&#39;)&lt;/script&gt;</p></div>`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if strings.Contains(got, "<script>") {
		t.Errorf("escaped output still contains <script> literal: %q", got)
	}
}

func TestRoleFromIsStaff(t *testing.T) {
	tests := []struct {
		isStaff bool
		want    string
	}{
		{true, "agent"},
		{false, "end-user"},
	}
	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			got := roleFromIsStaff(tt.isStaff)
			if got != tt.want {
				t.Errorf("roleFromIsStaff(%v) = %q, want %q", tt.isStaff, got, tt.want)
			}
		})
	}
}
