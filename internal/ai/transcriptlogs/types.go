package transcriptlogs

// TranscriptSentence is a single sentence or utterance within a segment.
// Start and End are optional to support plain-text transcripts that only carry
// partial timing data.
type TranscriptSentence struct {
	Start *float64 `json:"start,omitempty"`
	End   *float64 `json:"end,omitempty"`
	Text  string   `json:"text"`
}

// TranscriptSegment is a Gong-compatible speaker turn.
type TranscriptSegment struct {
	SpeakerID string               `json:"speakerId"`
	Topic     string               `json:"topic,omitempty"`
	Sentences []TranscriptSentence `json:"sentences"`
}

// ActionItem captures a follow-up item extracted from the transcript.
type ActionItem struct {
	Description string `json:"description"`
	Assignee    string `json:"assignee,omitempty"`
	Priority    string `json:"priority,omitempty"`
	DueDate     string `json:"dueDate,omitempty"`
}

// CallOutlineItem captures a high-level call outline entry.
type CallOutlineItem struct {
	Section   string   `json:"section"`
	StartTime *float64 `json:"startTime,omitempty"`
	Duration  *float64 `json:"duration,omitempty"`
}

// Response is the structured AI output for transcript analysis.
type Response struct {
	ShortSummary     string              `json:"shortSummary"`
	DetailedSummary  string              `json:"detailedSummary"`
	Highlights       []string            `json:"highlights"`
	ActionItems      []ActionItem        `json:"actionItems"`
	CallOutline      []CallOutlineItem   `json:"callOutline"`
	ParsedTranscript []TranscriptSegment `json:"parsedTranscript"`
}

// PromptTemplate contains the system and user prompts for transcript analysis.
type PromptTemplate struct {
	SystemPrompt string
	UserPrompt   string
}
