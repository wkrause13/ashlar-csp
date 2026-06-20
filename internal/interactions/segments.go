// internal/interactions/segments.go
package interactions

import (
	"fmt"
	"strings"
)

// ChunkSegment represents a speaker turn within a transcript chunk
type ChunkSegment struct {
	SpeakerID   string `json:"speaker_id"`
	Affiliation string `json:"affiliation"` // "Internal" | "External" | "Unknown"
	Text        string `json:"text"`
	StartMs     int    `json:"start_ms,omitempty"`
	EndMs       int    `json:"end_ms,omitempty"`
}

// Affiliation constants
const (
	AffiliationInternal = "Internal"
	AffiliationExternal = "External"
	AffiliationUnknown  = "Unknown"
)

// BuildAnalysisInput formats segments for sentiment analysis with speaker labels
func BuildAnalysisInput(segments []ChunkSegment) string {
	var sb strings.Builder
	for i, seg := range segments {
		label := strings.ToUpper(seg.Affiliation)
		sb.WriteString(fmt.Sprintf("(%d) [%s speaker_id=%s] %s\n",
			i, label, seg.SpeakerID, seg.Text))
	}
	return sb.String()
}

// CountTokens returns external and total token counts from segments
// Uses word count as token approximation
func CountTokens(segments []ChunkSegment) (external, total int) {
	for _, seg := range segments {
		words := len(strings.Fields(seg.Text))
		total += words
		if seg.Affiliation == AffiliationExternal {
			external += words
		}
	}
	return external, total
}

// HasSufficientExternalSignal checks if there's enough external content for reliable analysis
func HasSufficientExternalSignal(segments []ChunkSegment) bool {
	external, total := CountTokens(segments)
	if total == 0 {
		return false
	}
	coverage := float64(external) / float64(total)
	externalTurns := 0
	for _, seg := range segments {
		if seg.Affiliation == AffiliationExternal {
			externalTurns++
		}
	}
	return externalTurns >= 2 && coverage >= 0.2
}
