// internal/ai/evidence_test.go
package ai

import (
	"testing"

	"github.com/solo-io/customer360/internal/interactions"
)

func TestValidateEvidence(t *testing.T) {
	segments := []interactions.ChunkSegment{
		{Text: "I'm frustrated with the timeline."},
		{Text: "We can help with that."},
		{Text: "That sounds good."},
	}

	tests := []struct {
		name     string
		evidence []SentimentEvidence
		want     int
	}{
		{
			name: "valid evidence",
			evidence: []SentimentEvidence{
				{SegmentIndex: 0, Excerpt: "frustrated with the timeline"},
			},
			want: 1,
		},
		{
			name: "invalid index",
			evidence: []SentimentEvidence{
				{SegmentIndex: 99, Excerpt: "anything"},
			},
			want: 0,
		},
		{
			name: "excerpt not in segment",
			evidence: []SentimentEvidence{
				{SegmentIndex: 0, Excerpt: "not present"},
			},
			want: 0,
		},
		{
			name: "case insensitive match",
			evidence: []SentimentEvidence{
				{SegmentIndex: 0, Excerpt: "FRUSTRATED WITH THE TIMELINE"},
			},
			want: 1,
		},
		{
			name: "whitespace normalized match",
			evidence: []SentimentEvidence{
				{SegmentIndex: 0, Excerpt: "frustrated  with   the  timeline"},
			},
			want: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			valid := ValidateEvidence(tt.evidence, segments)
			if len(valid) != tt.want {
				t.Errorf("ValidateEvidence: got %d valid, want %d", len(valid), tt.want)
			}
		})
	}
}

func TestValidateQuote(t *testing.T) {
	content := `[EXTERNAL] Hyatt Sheikh 4:07 Call Setup That's helpful. So if I'm understanding correctly,
you'll get through the POC and the Q1 and then you'll have a better sense of where you guys want
to go directionally, whether it's moving away from glue or staying the course essentially.`

	tests := []struct {
		name    string
		quote   string
		content string
		want    string
	}{
		{
			name:    "empty quote",
			quote:   "",
			content: content,
			want:    "",
		},
		{
			name:    "empty content",
			quote:   "some quote",
			content: "",
			want:    "some quote",
		},
		{
			name:    "exact match",
			quote:   "moving away from glue",
			content: content,
			want:    "moving away from glue",
		},
		{
			name:    "case insensitive match",
			quote:   "MOVING AWAY FROM GLUE",
			content: content,
			want:    "MOVING AWAY FROM GLUE",
		},
		{
			name:    "whitespace normalized match",
			quote:   "you'll  get   through the POC",
			content: content,
			want:    "you'll  get   through the POC",
		},
		{
			name:    "quote not in content - hallucinated",
			quote:   "That, absolutely. Thank you. Cool.",
			content: content,
			want:    "", // Should be cleared
		},
		{
			name:    "partial match substring",
			quote:   "if I'm understanding correctly",
			content: content,
			want:    "if I'm understanding correctly",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ValidateQuote(tt.quote, tt.content)
			if got != tt.want {
				t.Errorf("ValidateQuote(%q, ...) = %q, want %q", tt.quote, got, tt.want)
			}
		})
	}
}
