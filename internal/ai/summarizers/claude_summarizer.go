package summarizers

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/solo-io/customer360/internal/ai"
)

// ClaudeSummarizer uses Claude Opus 4.5 to generate structured summaries
type ClaudeSummarizer struct {
	client           ai.LLMClient
	prompt           PromptTemplate
	maxContextTokens int
	logger           *slog.Logger
}

// ClaudeSummarizerOption configures the ClaudeSummarizer
type ClaudeSummarizerOption func(*ClaudeSummarizer)

// WithPromptTemplate sets a custom prompt template
func WithPromptTemplate(pt PromptTemplate) ClaudeSummarizerOption {
	return func(cs *ClaudeSummarizer) {
		cs.prompt = pt
	}
}

// WithMaxContextTokens sets the maximum context window to use
func WithMaxContextTokens(tokens int) ClaudeSummarizerOption {
	return func(cs *ClaudeSummarizer) {
		cs.maxContextTokens = tokens
	}
}

// WithLogger sets a custom logger
func WithLogger(logger *slog.Logger) ClaudeSummarizerOption {
	return func(cs *ClaudeSummarizer) {
		cs.logger = logger
	}
}

// NewClaudeSummarizer creates a Claude-based summarizer
func NewClaudeSummarizer(client ai.LLMClient, opts ...ClaudeSummarizerOption) *ClaudeSummarizer {
	cs := &ClaudeSummarizer{
		client:           client,
		prompt:           DefaultGongCallPromptTemplate(),
		maxContextTokens: 100000, // ~100K token context window (conservative for Opus 4.5's 200K limit)
		logger:           slog.Default(),
	}

	for _, opt := range opts {
		opt(cs)
	}

	return cs
}

// SummarizeTranscript generates a structured summary using Claude Opus 4.5
func (s *ClaudeSummarizer) SummarizeTranscript(ctx context.Context, req SummarizeRequest) (string, error) {
	// Truncate transcript if too long
	transcript := s.truncateTranscript(req.Transcript)

	// Build user prompt
	userPrompt := s.prompt.Build(transcript, req.CallMetadata)

	// Call Claude
	messages := []ai.ChatMessage{
		{Role: "user", Content: userPrompt},
	}

	s.logger.Debug("calling Claude for transcript summarization",
		"title", req.CallMetadata.Title,
		"transcriptLength", len(req.Transcript),
		"truncatedLength", len(transcript))

	result, err := s.client.Chat(ctx, s.prompt.SystemPrompt, messages)
	if err != nil {
		return "", fmt.Errorf("claude summarization failed: %w", err)
	}

	s.logger.Debug("claude summarization complete",
		"title", req.CallMetadata.Title,
		"promptTokens", result.PromptTokens,
		"completionTokens", result.CompletionTokens,
		"finishReason", result.FinishReason)

	return result.Response, nil
}

// AnalyzeTranscriptLog sends a transcript-log prompt to Claude and returns the raw JSON response.
func (s *ClaudeSummarizer) AnalyzeTranscriptLog(ctx context.Context, transcript string) (string, error) {
	transcript = s.truncateTranscriptLogPrompt(transcript)
	userPrompt := buildTranscriptLogUserPrompt(transcript)

	messages := []ai.ChatMessage{
		{Role: "user", Content: userPrompt},
	}

	result, err := s.client.Chat(ctx, transcriptLogSystemPrompt, messages)
	if err != nil {
		return "", fmt.Errorf("claude transcript-log analysis failed: %w", err)
	}
	return result.Response, nil
}

// truncateTranscript truncates transcript to fit context window
// Uses a conservative estimate of 4 characters per token
func (s *ClaudeSummarizer) truncateTranscript(transcript string) string {
	return truncateTranscriptForSummary(transcript, s.maxContextTokens, s.logger)
}

func (s *ClaudeSummarizer) truncateTranscriptLogPrompt(transcript string) string {
	return truncateTranscriptForTranscriptLogPrompt(transcript, s.maxContextTokens, s.logger)
}

// findLastParagraphBreak finds the last double newline in the text
func findLastParagraphBreak(text string) int {
	for i := len(text) - 1; i >= 0; i-- {
		if i > 0 && text[i] == '\n' && text[i-1] == '\n' {
			return i + 1
		}
	}
	return len(text)
}
