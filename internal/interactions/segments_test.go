// internal/interactions/segments_test.go
package interactions

import (
	"encoding/json"
	"testing"
)

func TestChunkSegment_JSON(t *testing.T) {
	seg := ChunkSegment{
		SpeakerID:   "speaker123",
		Affiliation: "External",
		Text:        "Hello, I have a question.",
		StartMs:     1000,
		EndMs:       3500,
	}

	data, err := json.Marshal(seg)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var decoded ChunkSegment
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if decoded.SpeakerID != seg.SpeakerID {
		t.Errorf("SpeakerID: got %q, want %q", decoded.SpeakerID, seg.SpeakerID)
	}
	if decoded.Affiliation != seg.Affiliation {
		t.Errorf("Affiliation: got %q, want %q", decoded.Affiliation, seg.Affiliation)
	}
}

func TestBuildAnalysisInput(t *testing.T) {
	segments := []ChunkSegment{
		{SpeakerID: "s1", Affiliation: "External", Text: "I'm concerned about the timeline."},
		{SpeakerID: "s2", Affiliation: "Internal", Text: "We can accelerate if needed."},
		{SpeakerID: "s1", Affiliation: "External", Text: "That would help."},
	}

	input := BuildAnalysisInput(segments)

	expected := "(0) [EXTERNAL speaker_id=s1] I'm concerned about the timeline.\n" +
		"(1) [INTERNAL speaker_id=s2] We can accelerate if needed.\n" +
		"(2) [EXTERNAL speaker_id=s1] That would help.\n"

	if input != expected {
		t.Errorf("BuildAnalysisInput:\ngot:\n%s\nwant:\n%s", input, expected)
	}
}

func TestCountTokens(t *testing.T) {
	segments := []ChunkSegment{
		{Affiliation: "External", Text: "one two three"},
		{Affiliation: "Internal", Text: "four five"},
		{Affiliation: "External", Text: "six seven eight nine"},
	}

	external, total := CountTokens(segments)

	if external != 7 {
		t.Errorf("external tokens: got %d, want 7", external)
	}
	if total != 9 {
		t.Errorf("total tokens: got %d, want 9", total)
	}
}
