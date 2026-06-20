package summarizers

import (
	"testing"
)

func TestBuildTranscriptText(t *testing.T) {
	tests := []struct {
		name     string
		segments []TranscriptSegment
		want     string
	}{
		{
			name:     "empty segments",
			segments: []TranscriptSegment{},
			want:     "",
		},
		{
			name:     "nil segments",
			segments: nil,
			want:     "",
		},
		{
			name: "single segment with topic",
			segments: []TranscriptSegment{
				{
					Topic:     "Introduction",
					SpeakerID: "A",
					Sentences: []TranscriptSentence{
						{Start: 0.0, End: 2.0, Text: "Hello everyone."},
						{Start: 2.0, End: 4.0, Text: "Welcome to the call."},
					},
				},
			},
			want: "[Topic: Introduction]\nSpeaker A: Hello everyone.\nSpeaker A: Welcome to the call.\n\n",
		},
		{
			name: "segment without topic",
			segments: []TranscriptSegment{
				{
					SpeakerID: "B",
					Sentences: []TranscriptSentence{
						{Start: 0.0, End: 2.0, Text: "Testing message."},
					},
				},
			},
			want: "Speaker B: Testing message.\n\n",
		},
		{
			name: "segment without speaker ID",
			segments: []TranscriptSegment{
				{
					Sentences: []TranscriptSentence{
						{Start: 0.0, End: 2.0, Text: "Anonymous message."},
					},
				},
			},
			want: "Speaker: Anonymous message.\n\n",
		},
		{
			name: "segment with empty sentence text",
			segments: []TranscriptSegment{
				{
					SpeakerID: "C",
					Sentences: []TranscriptSentence{
						{Start: 0.0, End: 2.0, Text: ""},
						{Start: 2.0, End: 4.0, Text: "Valid message."},
					},
				},
			},
			want: "Speaker C: Valid message.\n\n",
		},
		{
			name: "multiple segments",
			segments: []TranscriptSegment{
				{
					Topic:     "Opening",
					SpeakerID: "A",
					Sentences: []TranscriptSentence{
						{Start: 0.0, End: 2.0, Text: "Let's begin."},
					},
				},
				{
					Topic:     "Discussion",
					SpeakerID: "B",
					Sentences: []TranscriptSentence{
						{Start: 2.0, End: 4.0, Text: "I agree."},
					},
				},
			},
			want: "[Topic: Opening]\nSpeaker A: Let's begin.\n\n[Topic: Discussion]\nSpeaker B: I agree.\n\n",
		},
		{
			name: "segment with empty sentences",
			segments: []TranscriptSegment{
				{
					SpeakerID: "D",
					Sentences: []TranscriptSentence{
						{Start: 0.0, End: 0.0, Text: ""},
					},
				},
			},
			want: "\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BuildTranscriptText(tt.segments)
			if got != tt.want {
				t.Errorf("BuildTranscriptText() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBuildTranscriptText_Structure(t *testing.T) {
	// Test the general structure of the output
	segments := []TranscriptSegment{
		{
			Topic:     "Test Topic",
			SpeakerID: "speaker1",
			Sentences: []TranscriptSentence{
				{Start: 0.0, End: 1.0, Text: "First sentence."},
				{Start: 1.0, End: 2.0, Text: "Second sentence."},
			},
		},
	}

	result := BuildTranscriptText(segments)

	// Check that topic is included
	if !contains(result, "[Topic: Test Topic]") {
		t.Error("output should contain topic header")
	}

	// Check that speaker label is included
	if !contains(result, "Speaker speaker1:") {
		t.Error("output should contain speaker label")
	}

	// Check that sentences are included
	if !contains(result, "First sentence.") {
		t.Error("output should contain first sentence")
	}
	if !contains(result, "Second sentence.") {
		t.Error("output should contain second sentence")
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && indexOf(s, substr) >= 0)
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
