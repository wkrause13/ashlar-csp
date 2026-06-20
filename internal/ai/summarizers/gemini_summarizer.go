package summarizers

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/solo-io/customer360/internal/ai"
)

// GeminiSummarizer uses Gemini 3 Flash to generate structured summaries
type GeminiSummarizer struct {
	client           *ai.RetryableGeminiClient
	prompt           PromptTemplate
	maxContextTokens int
	logger           *slog.Logger
}

// GeminiSummarizerOption configures the GeminiSummarizer
type GeminiSummarizerOption func(*GeminiSummarizer)

// WithGeminiPromptTemplate sets a custom prompt template
func WithGeminiPromptTemplate(pt PromptTemplate) GeminiSummarizerOption {
	return func(gs *GeminiSummarizer) {
		gs.prompt = pt
	}
}

// WithGeminiMaxContextTokens sets the maximum context window to use
func WithGeminiMaxContextTokens(tokens int) GeminiSummarizerOption {
	return func(gs *GeminiSummarizer) {
		gs.maxContextTokens = tokens
	}
}

// WithGeminiLogger sets a custom logger
func WithGeminiLogger(logger *slog.Logger) GeminiSummarizerOption {
	return func(gs *GeminiSummarizer) {
		gs.logger = logger
	}
}

// NewGeminiSummarizer creates a Gemini-based summarizer
func NewGeminiSummarizer(client *ai.RetryableGeminiClient, opts ...GeminiSummarizerOption) *GeminiSummarizer {
	gs := &GeminiSummarizer{
		client:           client,
		prompt:           DefaultGongCallPromptTemplate(),
		maxContextTokens: 500000, // Gemini 3 has 1M context, use 500K conservatively
		logger:           slog.Default(),
	}

	for _, opt := range opts {
		opt(gs)
	}

	return gs
}

// SummarizeTranscript generates a structured summary using Gemini 3 Flash
func (s *GeminiSummarizer) SummarizeTranscript(ctx context.Context, req SummarizeRequest) (string, error) {
	// Truncate transcript if too long
	transcript := s.truncateTranscript(req.Transcript)

	// Build user prompt
	userPrompt := s.prompt.Build(transcript, req.CallMetadata)

	// Call Gemini
	messages := []ai.ChatMessage{
		{Role: "user", Content: userPrompt},
	}

	s.logger.Debug("calling Gemini for transcript summarization",
		"title", req.CallMetadata.Title,
		"transcriptLength", len(req.Transcript),
		"truncatedLength", len(transcript))

	result, err := s.client.Chat(ctx, s.prompt.SystemPrompt, messages)
	if err != nil {
		return "", fmt.Errorf("gemini summarization failed: %w", err)
	}

	s.logger.Debug("gemini summarization complete",
		"title", req.CallMetadata.Title,
		"promptTokens", result.PromptTokens,
		"completionTokens", result.CompletionTokens,
		"finishReason", result.FinishReason)

	return result.Response, nil
}

// AnalyzeTranscriptLog sends a transcript-log prompt to Gemini and returns the raw JSON response.
func (s *GeminiSummarizer) AnalyzeTranscriptLog(ctx context.Context, transcript string) (string, error) {
	transcript = s.truncateTranscriptLogPrompt(transcript)
	userPrompt := buildTranscriptLogUserPrompt(transcript)

	messages := []ai.ChatMessage{
		{Role: "user", Content: userPrompt},
	}

	result, err := s.client.Chat(ctx, transcriptLogSystemPrompt, messages)
	if err != nil {
		return "", fmt.Errorf("gemini transcript-log analysis failed: %w", err)
	}
	return result.Response, nil
}

// truncateTranscript truncates transcript to fit context window
// Uses a conservative estimate of 4 characters per token
func (s *GeminiSummarizer) truncateTranscript(transcript string) string {
	return truncateTranscriptForSummary(transcript, s.maxContextTokens, s.logger)
}

func (s *GeminiSummarizer) truncateTranscriptLogPrompt(transcript string) string {
	return truncateTranscriptForTranscriptLogPrompt(transcript, s.maxContextTokens, s.logger)
}
