package summarizers

import (
	"testing"
	"time"
)

func TestDefaultGongCallPromptTemplate(t *testing.T) {
	template := DefaultGongCallPromptTemplate()

	if template.SystemPrompt == "" {
		t.Error("SystemPrompt should not be empty")
	}
	if template.UserTemplate == "" {
		t.Error("UserTemplate should not be empty")
	}

	// Check that key placeholders exist in the template
	requiredPlaceholders := []string{
		"{{.Title}}",
		"{{.Duration}}",
		"{{.Direction}}",
		"{{.Date}}",
		"{{.PrimaryUser}}",
		"{{.ParticipantCount}}",
		"{{.Transcript}}",
	}

	for _, placeholder := range requiredPlaceholders {
		if !contains(template.UserTemplate, placeholder) {
			t.Errorf("UserTemplate should contain placeholder %s", placeholder)
		}
	}
}

func TestPromptTemplate_Build(t *testing.T) {
	now := time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)

	tests := []struct {
		name       string
		template   PromptTemplate
		transcript string
		metadata   CallMetadata
		check      func(*testing.T, string)
	}{
		{
			name: "full metadata",
			template: PromptTemplate{
				UserTemplate: "Title: {{.Title}}\nDuration: {{.Duration}}\nDirection: {{.Direction}}\nDate: {{.Date}}\nPrimary: {{.PrimaryUser}}\nParticipants: {{.ParticipantCount}}\n\nTranscript:\n{{.Transcript}}",
			},
			transcript: "This is the transcript text.",
			metadata: CallMetadata{
				Title:            "Test Call",
				DurationSecs:     3600, // 1 hour
				Direction:        "Outbound",
				StartedAt:        now,
				PrimaryUser:      "John Doe",
				ParticipantCount: 5,
			},
			check: func(t *testing.T, result string) {
				if !contains(result, "Title: Test Call") {
					t.Error("should contain title")
				}
				if !contains(result, "Duration: 60") { // 3600 / 60 = 60
					t.Error("should contain duration in minutes")
				}
				if !contains(result, "Direction: Outbound") {
					t.Error("should contain direction")
				}
				if !contains(result, "Primary: John Doe") {
					t.Error("should contain primary user")
				}
				if !contains(result, "Participants: 5") {
					t.Error("should contain participant count")
				}
				if !contains(result, "This is the transcript text.") {
					t.Error("should contain transcript")
				}
			},
		},
		{
			name: "empty metadata uses defaults",
			template: PromptTemplate{
				UserTemplate: "Title: {{.Title}}\nDuration: {{.Duration}}\nDirection: {{.Direction}}\nDate: {{.Date}}\nPrimary: {{.PrimaryUser}}\nParticipants: {{.ParticipantCount}}",
			},
			transcript: "Transcript here",
			metadata:   CallMetadata{},
			check: func(t *testing.T, result string) {
				if !contains(result, "Title: Untitled Call") {
					t.Error("should use default title 'Untitled Call'")
				}
				if !contains(result, "Direction: Unknown") {
					t.Error("should use default direction 'Unknown'")
				}
				if !contains(result, "Date: Unknown") {
					t.Error("should use default date 'Unknown'")
				}
				if !contains(result, "Primary: Unknown") {
					t.Error("should use default primary user 'Unknown'")
				}
				if !contains(result, "Participants: 2") {
					t.Error("should use default participant count 2")
				}
			},
		},
		{
			name: "duration less than 60 seconds rounds to 1 minute",
			template: PromptTemplate{
				UserTemplate: "Duration: {{.Duration}}",
			},
			transcript: "",
			metadata: CallMetadata{
				DurationSecs: 30,
			},
			check: func(t *testing.T, result string) {
				if !contains(result, "Duration: 1") {
					t.Errorf("duration < 60s should show as 1 minute, got: %s", result)
				}
			},
		},
		{
			name: "zero duration shows as 0 minutes",
			template: PromptTemplate{
				UserTemplate: "Duration: {{.Duration}}",
			},
			transcript: "",
			metadata: CallMetadata{
				DurationSecs: 0,
			},
			check: func(t *testing.T, result string) {
				if !contains(result, "Duration: 0") {
					t.Errorf("zero duration should show as 0 minutes, got: %s", result)
				}
			},
		},
		{
			name: "date formatting",
			template: PromptTemplate{
				UserTemplate: "Date: {{.Date}}",
			},
			transcript: "",
			metadata: CallMetadata{
				StartedAt: now,
			},
			check: func(t *testing.T, result string) {
				// Check for format "January 2, 2006 at 3:04 PM"
				// The date should be "January 15, 2024 at 10:30 AM" for the test time
				if !contains(result, "January") {
					t.Error("should contain month name")
				}
				if !contains(result, "2024") {
					t.Error("should contain year 2024")
				}
			},
		},
		{
			name: "transcript with special characters",
			template: PromptTemplate{
				UserTemplate: "{{.Transcript}}",
			},
			transcript: "Transcript with {{braces}} and \n\nnewlines.",
			metadata:   CallMetadata{},
			check: func(t *testing.T, result string) {
				if result != "Transcript with {{braces}} and \n\nnewlines." {
					t.Errorf("transcript should be preserved as-is, got: %q", result)
				}
			},
		},
		{
			name: "participant count of 0 defaults to 2",
			template: PromptTemplate{
				UserTemplate: "Participants: {{.ParticipantCount}}",
			},
			transcript: "",
			metadata: CallMetadata{
				ParticipantCount: 0,
			},
			check: func(t *testing.T, result string) {
				if !contains(result, "Participants: 2") {
					t.Error("participant count of 0 should default to 2")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.template.Build(tt.transcript, tt.metadata)
			if tt.check != nil {
				tt.check(t, result)
			}
		})
	}
}

func TestCallMetadata(t *testing.T) {
	metadata := CallMetadata{
		Title:            "Test Title",
		DurationSecs:     300,
		Direction:        "Inbound",
		PrimaryUser:      "Jane Smith",
		ParticipantCount: 3,
		CompanyName:      "Acme Corp",
	}

	if metadata.Title != "Test Title" {
		t.Errorf("Title = %q, want Test Title", metadata.Title)
	}
	if metadata.DurationSecs != 300 {
		t.Errorf("DurationSecs = %d, want 300", metadata.DurationSecs)
	}
	if metadata.Direction != "Inbound" {
		t.Errorf("Direction = %q, want Inbound", metadata.Direction)
	}
	if metadata.PrimaryUser != "Jane Smith" {
		t.Errorf("PrimaryUser = %q, want Jane Smith", metadata.PrimaryUser)
	}
	if metadata.ParticipantCount != 3 {
		t.Errorf("ParticipantCount = %d, want 3", metadata.ParticipantCount)
	}
	if metadata.CompanyName != "Acme Corp" {
		t.Errorf("CompanyName = %q, want Acme Corp", metadata.CompanyName)
	}
}

func TestTranscriptSegment(t *testing.T) {
	segment := TranscriptSegment{
		SpeakerID: "speaker1",
		Topic:     "Discussion Topic",
		Sentences: []TranscriptSentence{
			{Start: 0.0, End: 1.5, Text: "First sentence."},
			{Start: 1.5, End: 3.0, Text: "Second sentence."},
		},
	}

	if segment.SpeakerID != "speaker1" {
		t.Errorf("SpeakerID = %q, want speaker1", segment.SpeakerID)
	}
	if segment.Topic != "Discussion Topic" {
		t.Errorf("Topic = %q, want Discussion Topic", segment.Topic)
	}
	if len(segment.Sentences) != 2 {
		t.Errorf("Sentences length = %d, want 2", len(segment.Sentences))
	}
}

func TestTranscriptSentence(t *testing.T) {
	sentence := TranscriptSentence{
		Start: 1.5,
		End:   3.0,
		Text:  "Test sentence text.",
	}

	if sentence.Start != 1.5 {
		t.Errorf("Start = %f, want 1.5", sentence.Start)
	}
	if sentence.End != 3.0 {
		t.Errorf("End = %f, want 3.0", sentence.End)
	}
	if sentence.Text != "Test sentence text." {
		t.Errorf("Text = %q, want Test sentence text.", sentence.Text)
	}
}

func TestSummarizeRequest(t *testing.T) {
	req := SummarizeRequest{
		Transcript: "Sample transcript",
		CallMetadata: CallMetadata{
			Title:        "Test Call",
			DurationSecs: 600,
		},
	}

	if req.Transcript != "Sample transcript" {
		t.Errorf("Transcript = %q, want Sample transcript", req.Transcript)
	}
	if req.CallMetadata.Title != "Test Call" {
		t.Errorf("CallMetadata.Title = %q, want Test Call", req.CallMetadata.Title)
	}
}

func TestPromptTemplate_Structure(t *testing.T) {
	template := PromptTemplate{
		SystemPrompt: "System prompt here",
		UserTemplate: "User template here",
	}

	if template.SystemPrompt != "System prompt here" {
		t.Error("SystemPrompt not set correctly")
	}
	if template.UserTemplate != "User template here" {
		t.Error("UserTemplate not set correctly")
	}
}
