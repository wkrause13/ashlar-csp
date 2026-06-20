package transcriptlogs

import "strings"

// DefaultPromptTemplate returns the prompt used to analyze and normalize
// transcript logs.
func DefaultPromptTemplate() PromptTemplate {
	return PromptTemplate{
		SystemPrompt: "You are a transcript normalization assistant. Return JSON only and never include markdown, code fences, or commentary.",
		UserPrompt: strings.TrimSpace(`Normalize the transcript into JSON only.

Return a single JSON object with exactly these top-level keys:
- shortSummary
- detailedSummary
- highlights
- actionItems
- callOutline
- parsedTranscript

Requirements:
- Use concise plain strings for shortSummary and detailedSummary.
- highlights must be an array of strings.
- actionItems must be an array of objects with description, assignee, priority, and dueDate.
- callOutline must be an array of objects with section, startTime, and duration.
- parsedTranscript must be an array of Gong-compatible speaker turns with speakerId, optional topic, and sentences containing optional start/end times plus text.
- If timing is unavailable, leave start/end omitted.
- If speaker labels are available, preserve them in speakerId.
- Do not wrap the output in markdown or backticks.

Transcript:
{{.Transcript}}`),
	}
}

// Build renders the prompt for the provided transcript text.
func (t PromptTemplate) Build(transcript string) string {
	return strings.ReplaceAll(t.UserPrompt, "{{.Transcript}}", transcript)
}
