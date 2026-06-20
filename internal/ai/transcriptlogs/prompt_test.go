package transcriptlogs

import (
	"strings"
	"testing"
)

func TestPromptBuildJSONOnly(t *testing.T) {
	tpl := DefaultPromptTemplate()

	if tpl.SystemPrompt == "" {
		t.Fatal("SystemPrompt should not be empty")
	}

	prompt := tpl.Build("Speaker 1: Hello.\nSpeaker 2: Hi.")

	required := []string{
		"JSON only",
		"shortSummary",
		"detailedSummary",
		"highlights",
		"actionItems",
		"callOutline",
		"parsedTranscript",
	}
	for _, want := range required {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q: %s", want, prompt)
		}
	}
}
