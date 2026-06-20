package transcriptlogs

import (
	"math"
	"testing"
)

func TestParserSpeakerPrefixedLines(t *testing.T) {
	segments := ParseTranscript("Speaker 1: Hello there.\nSpeaker 2: Hi.")

	if len(segments) != 2 {
		t.Fatalf("len(segments) = %d, want 2", len(segments))
	}
	if segments[0].SpeakerID != "Speaker 1" {
		t.Fatalf("segments[0].SpeakerID = %q, want %q", segments[0].SpeakerID, "Speaker 1")
	}
	if got := segments[0].Sentences[0].Text; got != "Hello there." {
		t.Fatalf("segments[0].Sentences[0].Text = %q, want %q", got, "Hello there.")
	}
	if segments[1].SpeakerID != "Speaker 2" {
		t.Fatalf("segments[1].SpeakerID = %q, want %q", segments[1].SpeakerID, "Speaker 2")
	}
}

func TestParserTimestampedLinesPreserveTiming(t *testing.T) {
	segments := ParseTranscript("[00:05 - 00:10] Speaker A: First line.\n[00:10 - 00:13] Speaker B: Second line.")

	if len(segments) != 2 {
		t.Fatalf("len(segments) = %d, want 2", len(segments))
	}
	if segments[0].Sentences[0].Start == nil || math.Abs(*segments[0].Sentences[0].Start-5) > 0.001 {
		t.Fatalf("segments[0].Sentences[0].Start = %v, want 5", segments[0].Sentences[0].Start)
	}
	if segments[0].Sentences[0].End == nil || math.Abs(*segments[0].Sentences[0].End-10) > 0.001 {
		t.Fatalf("segments[0].Sentences[0].End = %v, want 10", segments[0].Sentences[0].End)
	}
}

func TestParserSpeakerTurnsWithoutTimestamps(t *testing.T) {
	segments := ParseTranscript("Alice: We should follow up.\nBob: Agreed.")

	if len(segments) != 2 {
		t.Fatalf("len(segments) = %d, want 2", len(segments))
	}
	if segments[0].SpeakerID != "Alice" || segments[1].SpeakerID != "Bob" {
		t.Fatalf("speaker labels were not preserved: %#v", segments)
	}
}

func TestParserParagraphFallback(t *testing.T) {
	segments := ParseTranscript("We discussed the rollout.\nIt is on track.\n\nNeed to follow up on docs.")

	if len(segments) != 2 {
		t.Fatalf("len(segments) = %d, want 2", len(segments))
	}
	if segments[0].SpeakerID == "" || segments[1].SpeakerID == "" {
		t.Fatalf("fallback segments should still have speaker labels: %#v", segments)
	}
	if got := segments[0].Sentences[0].Text; got != "We discussed the rollout.\nIt is on track." {
		t.Fatalf("segments[0] text = %q, want grouped paragraph text", got)
	}
}
