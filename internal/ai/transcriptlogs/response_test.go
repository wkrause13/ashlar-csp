package transcriptlogs

import (
	"testing"
)

func TestResponseParseStructuredOutput(t *testing.T) {
	raw := `{
		"shortSummary": "Short summary.",
		"detailedSummary": "Detailed summary.",
		"highlights": ["First highlight", "Second highlight"],
		"actionItems": [{"description":"Follow up","assignee":"Alice","priority":"medium","dueDate":"1 week"}],
		"callOutline": [{"section":"Intro","startTime":0,"duration":45}],
		"parsedTranscript": [{
			"speakerId":"Speaker 1",
			"topic":"Intro",
			"sentences":[{"start":0,"end":5,"text":"Hello"}]
		}]
	}`

	resp, err := ParseResponse(raw)
	if err != nil {
		t.Fatalf("ParseResponse() error = %v", err)
	}
	if resp.ShortSummary != "Short summary." {
		t.Fatalf("ShortSummary = %q", resp.ShortSummary)
	}
	if resp.DetailedSummary != "Detailed summary." {
		t.Fatalf("DetailedSummary = %q", resp.DetailedSummary)
	}
	if len(resp.Highlights) != 2 {
		t.Fatalf("len(Highlights) = %d, want 2", len(resp.Highlights))
	}
	if len(resp.ActionItems) != 1 || resp.ActionItems[0].Assignee != "Alice" {
		t.Fatalf("ActionItems = %#v", resp.ActionItems)
	}
	if len(resp.CallOutline) != 1 || resp.CallOutline[0].Section != "Intro" {
		t.Fatalf("CallOutline = %#v", resp.CallOutline)
	}
	if len(resp.ParsedTranscript) != 1 || resp.ParsedTranscript[0].SpeakerID != "Speaker 1" {
		t.Fatalf("ParsedTranscript = %#v", resp.ParsedTranscript)
	}
}
