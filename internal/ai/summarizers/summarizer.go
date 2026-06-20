package summarizers

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// TranscriptSummarizer generates structured summaries from call transcripts
type TranscriptSummarizer interface {
	// SummarizeTranscript analyzes a transcript and generates a structured summary
	// Returns the summary text and any error encountered
	SummarizeTranscript(ctx context.Context, req SummarizeRequest) (string, error)
}

// TranscriptLogSummarizer sends a transcript-log prompt to the LLM and returns raw JSON output.
type TranscriptLogSummarizer interface {
	AnalyzeTranscriptLog(ctx context.Context, transcript string) (string, error)
}

// SummarizeRequest contains the transcript and metadata for summarization
type SummarizeRequest struct {
	// Transcript is the full text of the call transcript
	Transcript string
	// CallMetadata provides context about the call for better summarization
	CallMetadata CallMetadata
}

// CallMetadata provides context for better summarization
type CallMetadata struct {
	// Title of the call
	Title string
	// DurationSecs is the call duration in seconds
	DurationSecs int
	// Direction is the call direction (e.g., "Inbound", "Outbound")
	Direction string
	// PrimaryUser is the name of the primary internal user on the call
	PrimaryUser string
	// ParticipantCount is the total number of participants
	ParticipantCount int
	// StartedAt is when the call started
	StartedAt time.Time
	// CompanyName is the name of the customer company (if known)
	CompanyName string
}

// TranscriptSegment represents a segment of a Gong transcript
type TranscriptSegment struct {
	SpeakerID string
	Topic     string
	Sentences []TranscriptSentence
}

// TranscriptSentence represents a single sentence in a transcript segment
type TranscriptSentence struct {
	Start float64
	End   float64
	Text  string
}

// BuildTranscriptText converts transcript segments to a plain text format
// suitable for sending to an LLM
func BuildTranscriptText(segments []TranscriptSegment) string {
	if len(segments) == 0 {
		return ""
	}

	var result string
	for _, seg := range segments {
		if seg.Topic != "" {
			result += "[Topic: " + seg.Topic + "]\n"
		}
		speakerLabel := "Speaker"
		if seg.SpeakerID != "" {
			speakerLabel = "Speaker " + seg.SpeakerID
		}
		for _, sentence := range seg.Sentences {
			if sentence.Text != "" {
				result += speakerLabel + ": " + sentence.Text + "\n"
			}
		}
		result += "\n"
	}
	return result
}

const transcriptLogSystemPrompt = "You are a transcript normalization assistant. Return JSON only and never include markdown, code fences, or commentary."

func buildTranscriptLogUserPrompt(transcript string) string {
	return strings.TrimSpace(`Normalize the transcript into JSON only.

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
` + transcript)
}

func truncateTranscriptForSummary(transcript string, maxContextTokens int, logger *slog.Logger) string {
	return truncateTranscriptWithOptionalBanner(transcript, maxContextTokens, logger, true)
}

func truncateTranscriptForTranscriptLogPrompt(transcript string, maxContextTokens int, logger *slog.Logger) string {
	return truncateTranscriptWithOptionalBanner(transcript, maxContextTokens, logger, false)
}

func truncateTranscriptWithOptionalBanner(transcript string, maxContextTokens int, logger *slog.Logger, includeBanner bool) string {
	// Rough estimate: 1 token ~ 4 chars
	// Reserve ~10K tokens for the prompt template and response
	maxTranscriptTokens := maxContextTokens - 10000
	maxChars := maxTranscriptTokens * 4
	if maxChars <= 0 || len(transcript) <= maxChars {
		return transcript
	}

	truncated := transcript[:maxChars]

	// Try to find a good breaking point (end of sentence or paragraph)
	lastParagraph := findLastParagraphBreak(truncated)
	if lastParagraph > maxChars*3/4 { // Only use if it doesn't cut too much
		truncated = truncated[:lastParagraph]
	}

	if logger == nil {
		logger = slog.Default()
	}
	logger.Debug("truncated transcript",
		"originalLength", len(transcript),
		"truncatedLength", len(truncated),
		"maxChars", maxChars)

	if !includeBanner {
		return truncated
	}

	return truncated + "\n\n[TRANSCRIPT TRUNCATED DUE TO LENGTH - Original length: " +
		fmt.Sprintf("%d", len(transcript)) + " characters]"
}
