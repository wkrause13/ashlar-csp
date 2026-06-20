package summarizers

import (
	"io"
	"log/slog"
	"testing"
)

func TestGeminiSummarizer_TruncateTranscript_AppendsBanner(t *testing.T) {
	s := &GeminiSummarizer{
		maxContextTokens: 10005,
		logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	got := s.truncateTranscript("abcdefghijklmnopqrstuv")
	if got != "abcdefghijklmnopqrst\n\n[TRANSCRIPT TRUNCATED DUE TO LENGTH - Original length: 22 characters]" {
		t.Fatalf("truncateTranscript() = %q, want truncated transcript with banner", got)
	}
}

func TestGeminiSummarizer_TruncateTranscriptLogPrompt_DoesNotAppendBanner(t *testing.T) {
	s := &GeminiSummarizer{
		maxContextTokens: 10005,
		logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	got := s.truncateTranscriptLogPrompt("abcdefghijklmnopqrstuv")
	if got != "abcdefghijklmnopqrst" {
		t.Fatalf("truncateTranscriptLogPrompt() = %q, want truncated transcript only", got)
	}
}

func TestClaudeSummarizer_TruncateTranscript_AppendsBanner(t *testing.T) {
	s := &ClaudeSummarizer{
		maxContextTokens: 10005,
		logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	got := s.truncateTranscript("abcdefghijklmnopqrstuv")
	if got != "abcdefghijklmnopqrst\n\n[TRANSCRIPT TRUNCATED DUE TO LENGTH - Original length: 22 characters]" {
		t.Fatalf("truncateTranscript() = %q, want truncated transcript with banner", got)
	}
}

func TestClaudeSummarizer_TruncateTranscriptLogPrompt_DoesNotAppendBanner(t *testing.T) {
	s := &ClaudeSummarizer{
		maxContextTokens: 10005,
		logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	got := s.truncateTranscriptLogPrompt("abcdefghijklmnopqrstuv")
	if got != "abcdefghijklmnopqrst" {
		t.Fatalf("truncateTranscriptLogPrompt() = %q, want truncated transcript only", got)
	}
}
