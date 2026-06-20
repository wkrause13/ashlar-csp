// internal/ai/evidence.go
package ai

import (
	"regexp"
	"strings"

	"github.com/solo-io/customer360/internal/interactions"
)

// SentimentEvidence references a specific segment as evidence (used by V3 schema)
// Note: V4 schema uses a single Quote field instead of evidence arrays
type SentimentEvidence struct {
	SegmentIndex int    `json:"segment_index"`
	Excerpt      string `json:"excerpt"`
}

var whitespaceRegex = regexp.MustCompile(`\s+`)

// normalizeForComparison prepares text for case-insensitive, whitespace-normalized comparison
func normalizeForComparison(s string) string {
	s = strings.ToLower(s)
	s = whitespaceRegex.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// ValidateEvidence validates evidence items against segments
// Returns only evidence with valid segment indices and matching excerpts
func ValidateEvidence(evidence []SentimentEvidence, segments []interactions.ChunkSegment) []SentimentEvidence {
	var valid []SentimentEvidence
	for _, e := range evidence {
		if e.SegmentIndex < 0 || e.SegmentIndex >= len(segments) {
			continue
		}
		seg := segments[e.SegmentIndex]
		normalizedSeg := normalizeForComparison(seg.Text)
		normalizedExcerpt := normalizeForComparison(e.Excerpt)
		if strings.Contains(normalizedSeg, normalizedExcerpt) {
			valid = append(valid, e)
		}
	}
	return valid
}

// ValidateQuote validates that a quote is actually contained in the content.
// Returns the quote if valid, or empty string if not found in content.
// Uses case-insensitive, whitespace-normalized comparison.
func ValidateQuote(quote, content string) string {
	if quote == "" || content == "" {
		return quote
	}

	normalizedContent := normalizeForComparison(content)
	normalizedQuote := normalizeForComparison(quote)

	// Direct substring match
	if strings.Contains(normalizedContent, normalizedQuote) {
		return quote
	}

	// Quote not found in content - return empty to indicate invalid
	return ""
}
