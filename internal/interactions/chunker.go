package interactions

import (
	"crypto/sha256"
	"regexp"
	"strings"
)

const (
	// TargetChunkTokens is the target token count per chunk (~300 tokens)
	// Rough estimate: 1 token ≈ 4 characters for English text
	TargetChunkTokens = 300
	TargetChunkChars  = 1200

	// ChunkOverlapChars provides context overlap between chunks
	ChunkOverlapChars = 200

	// MaxPreviewLength is the maximum length for preview text
	MaxPreviewLength = 200

	// MinChunkLength is the minimum content length to create a chunk
	MinChunkLength = 10
)

// Chunker splits interaction content into semantic chunks
type Chunker interface {
	// Chunk splits content into chunks suitable for embeddings
	Chunk(content string, title string) []ChunkData
}

// ChunkData represents a chunk ready to be saved
type ChunkData struct {
	ChunkIndex         int
	ChunkKind          ChunkKind
	Content            string
	ContentHash        []byte
	StartMs            *int
	EndMs              *int
	Speaker            string
	Segments           []ChunkSegment // structured speaker turns
	ExternalTokenCount int            // for coverage calculation
	TotalTokenCount    int            // for coverage calculation
}

// TextChunker implements chunking for text content (emails, comments, etc.)
type TextChunker struct {
	targetChars  int
	overlapChars int
}

// NewTextChunker creates a new text chunker with default settings
func NewTextChunker() *TextChunker {
	return &TextChunker{
		targetChars:  TargetChunkChars,
		overlapChars: ChunkOverlapChars,
	}
}

// Chunk splits text content into overlapping chunks
func (c *TextChunker) Chunk(content string, title string) []ChunkData {
	// Normalize content first
	normalized := NormalizeContent(content)
	if len(normalized) < MinChunkLength {
		return nil
	}

	// If content is small enough, return single chunk
	if len(normalized) <= c.targetChars {
		return []ChunkData{{
			ChunkIndex:  0,
			ChunkKind:   ChunkKindFull,
			Content:     normalized,
			ContentHash: HashContent(normalized),
		}}
	}

	// Split into overlapping chunks at sentence boundaries
	var chunks []ChunkData
	start := 0
	index := 0

	for start < len(normalized) {
		// Calculate end position
		end := start + c.targetChars
		if end > len(normalized) {
			end = len(normalized)
		}

		// Try to break at sentence boundary if not at end
		if end < len(normalized) {
			breakPoint := findSentenceBreak(normalized, start, end)
			if breakPoint > start+c.targetChars/2 { // Only use if we're past halfway
				end = breakPoint
			}
		}

		chunkText := strings.TrimSpace(normalized[start:end])
		if len(chunkText) >= MinChunkLength {
			chunks = append(chunks, ChunkData{
				ChunkIndex:  index,
				ChunkKind:   ChunkKindParagraph,
				Content:     chunkText,
				ContentHash: HashContent(chunkText),
			})
			index++
		}

		// Move start forward with overlap
		if end >= len(normalized) {
			break
		}
		start = end - c.overlapChars
		if start < 0 {
			start = 0
		}
	}

	return chunks
}

// TranscriptChunker chunks Gong call transcripts by speaker turns
type TranscriptChunker struct {
	targetTokens int
}

// NewTranscriptChunker creates a chunker for transcripts
func NewTranscriptChunker() *TranscriptChunker {
	return &TranscriptChunker{
		targetTokens: TargetChunkTokens,
	}
}

// TranscriptSegment represents a segment from a Gong transcript
type TranscriptSegment struct {
	SpeakerID string
	Topic     string
	Sentences []TranscriptSentence
}

// TranscriptSentence represents a sentence in a transcript segment
type TranscriptSentence struct {
	Start float64 // seconds
	End   float64 // seconds
	Text  string
}

// ChunkTranscript chunks transcript segments into ~300 token windows
func (c *TranscriptChunker) ChunkTranscript(segments []TranscriptSegment, startIndex int) []ChunkData {
	if len(segments) == 0 {
		return nil
	}

	var chunks []ChunkData
	var currentContent strings.Builder
	var currentSpeaker string
	var startMs, endMs int
	index := startIndex

	for _, segment := range segments {
		for _, sentence := range segment.Sentences {
			// Estimate token count (words ≈ tokens * 1.3)
			words := len(strings.Fields(currentContent.String()))
			estimatedTokens := int(float64(words) / 1.3)

			// If adding this sentence would exceed target, save current chunk
			if estimatedTokens >= c.targetTokens && currentContent.Len() > 0 {
				content := strings.TrimSpace(currentContent.String())
				if len(content) >= MinChunkLength {
					chunks = append(chunks, ChunkData{
						ChunkIndex:  index,
						ChunkKind:   ChunkKindSpeakerTurn,
						Content:     content,
						ContentHash: HashContent(content),
						StartMs:     &startMs,
						EndMs:       &endMs,
						Speaker:     currentSpeaker,
					})
					index++
				}
				currentContent.Reset()
				startMs = int(sentence.Start) // Gong API returns milliseconds
			}

			// Add sentence to current chunk
			if currentContent.Len() == 0 {
				startMs = int(sentence.Start) // Gong API returns milliseconds
				currentSpeaker = segment.SpeakerID
			}
			if currentContent.Len() > 0 {
				currentContent.WriteString(" ")
			}
			currentContent.WriteString(sentence.Text)
			endMs = int(sentence.End) // Gong API returns milliseconds

			// Update speaker if changed (for display)
			if segment.SpeakerID != "" {
				currentSpeaker = segment.SpeakerID
			}
		}
	}

	// Save final chunk
	if currentContent.Len() > 0 {
		content := strings.TrimSpace(currentContent.String())
		if len(content) >= MinChunkLength {
			chunks = append(chunks, ChunkData{
				ChunkIndex:  index,
				ChunkKind:   ChunkKindSpeakerTurn,
				Content:     content,
				ContentHash: HashContent(content),
				StartMs:     &startMs,
				EndMs:       &endMs,
				Speaker:     currentSpeaker,
			})
		}
	}

	return chunks
}

// ChunkTranscriptWithAffiliations chunks transcript segments with speaker affiliation metadata
func (c *TranscriptChunker) ChunkTranscriptWithAffiliations(
	segments []TranscriptSegment,
	startIndex int,
	affiliations map[string]string,
) []ChunkData {
	if len(segments) == 0 {
		return nil
	}

	var chunks []ChunkData
	var currentContent strings.Builder
	var currentSegments []ChunkSegment
	var startMs, endMs int
	var currentSpeaker string
	index := startIndex

	for _, segment := range segments {
		// Get affiliation for this speaker
		affiliation := AffiliationUnknown
		if aff, ok := affiliations[segment.SpeakerID]; ok {
			affiliation = aff
		}

		// Build segment text from sentences
		var segText strings.Builder
		var segStartMs, segEndMs float64
		for i, sentence := range segment.Sentences {
			if i == 0 {
				segStartMs = sentence.Start
			}
			segEndMs = sentence.End
			if segText.Len() > 0 {
				segText.WriteString(" ")
			}
			segText.WriteString(sentence.Text)
		}

		segmentData := ChunkSegment{
			SpeakerID:   segment.SpeakerID,
			Affiliation: affiliation,
			Text:        segText.String(),
			StartMs:     int(segStartMs), // Gong API returns milliseconds
			EndMs:       int(segEndMs),   // Gong API returns milliseconds
		}

		// Estimate token count
		words := len(strings.Fields(currentContent.String()))
		estimatedTokens := int(float64(words) / 1.3)

		// If adding this segment would exceed target, save current chunk
		if estimatedTokens >= c.targetTokens && currentContent.Len() > 0 {
			content := strings.TrimSpace(currentContent.String())
			if len(content) >= MinChunkLength {
				external, total := CountTokens(currentSegments)
				chunks = append(chunks, ChunkData{
					ChunkIndex:         index,
					ChunkKind:          ChunkKindSpeakerTurn,
					Content:            content,
					ContentHash:        HashContent(content),
					StartMs:            &startMs,
					EndMs:              &endMs,
					Speaker:            currentSpeaker,
					Segments:           currentSegments,
					ExternalTokenCount: external,
					TotalTokenCount:    total,
				})
				index++
			}
			currentContent.Reset()
			currentSegments = nil
			startMs = segmentData.StartMs
		}

		// Add segment to current chunk
		if currentContent.Len() == 0 {
			startMs = segmentData.StartMs
			currentSpeaker = segment.SpeakerID
		}
		if currentContent.Len() > 0 {
			currentContent.WriteString(" ")
		}
		currentContent.WriteString(segmentData.Text)
		currentSegments = append(currentSegments, segmentData)
		endMs = segmentData.EndMs

		if segment.SpeakerID != "" {
			currentSpeaker = segment.SpeakerID
		}
	}

	// Save final chunk
	if currentContent.Len() > 0 {
		content := strings.TrimSpace(currentContent.String())
		if len(content) >= MinChunkLength {
			external, total := CountTokens(currentSegments)
			chunks = append(chunks, ChunkData{
				ChunkIndex:         index,
				ChunkKind:          ChunkKindSpeakerTurn,
				Content:            content,
				ContentHash:        HashContent(content),
				StartMs:            &startMs,
				EndMs:              &endMs,
				Speaker:            currentSpeaker,
				Segments:           currentSegments,
				ExternalTokenCount: external,
				TotalTokenCount:    total,
			})
		}
	}

	return chunks
}

// findSentenceBreak finds a good sentence boundary near the target position
func findSentenceBreak(text string, start, target int) int {
	if target >= len(text) {
		return len(text)
	}

	// Look backwards from target for sentence endings
	searchStart := start + (target-start)/2 // Start from halfway point
	if searchStart < start {
		searchStart = start
	}

	searchText := text[searchStart:target]

	// Priority order: paragraph break, sentence end
	for _, delimiter := range []string{"\n\n", ". ", "! ", "? "} {
		if idx := strings.LastIndex(searchText, delimiter); idx >= 0 {
			return searchStart + idx + len(delimiter)
		}
	}

	// Fall back to any newline
	if idx := strings.LastIndex(searchText, "\n"); idx >= 0 {
		return searchStart + idx + 1
	}

	return target
}

// NormalizeContent normalizes content for hashing and storage
// - Remove invalid UTF-8 sequences
// - Convert CRLF to LF
// - Trim trailing whitespace on each line
// - Collapse runs of >2 blank lines to 2
func NormalizeContent(content string) string {
	// Remove invalid UTF-8 sequences (replace with empty string)
	content = strings.ToValidUTF8(content, "")

	// Convert CRLF to LF
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")

	// Split into lines and process
	lines := strings.Split(content, "\n")
	var result []string
	blankCount := 0

	for _, line := range lines {
		// Trim trailing whitespace
		line = strings.TrimRight(line, " \t")

		if line == "" {
			blankCount++
			if blankCount <= 2 {
				result = append(result, line)
			}
		} else {
			blankCount = 0
			result = append(result, line)
		}
	}

	normalized := strings.Join(result, "\n")
	return strings.TrimSpace(normalized)
}

// HashContent returns SHA-256 hash of normalized content
func HashContent(content string) []byte {
	hash := sha256.Sum256([]byte(content))
	return hash[:]
}

// ExtractPreview extracts a preview from content (first ~200 chars)
func ExtractPreview(content string) string {
	// Remove extra whitespace
	spaceRegex := regexp.MustCompile(`\s+`)
	preview := spaceRegex.ReplaceAllString(content, " ")
	preview = strings.TrimSpace(preview)

	if len(preview) <= MaxPreviewLength {
		return preview
	}

	// Try to break at word boundary
	truncated := preview[:MaxPreviewLength]
	if idx := strings.LastIndex(truncated, " "); idx > MaxPreviewLength-50 {
		truncated = truncated[:idx]
	}

	return truncated + "..."
}

// EstimateTokens provides a rough token count estimate
// Real implementation in Phase 2 will use tiktoken
func EstimateTokens(text string) int {
	// Rough heuristic: 1 token ≈ 4 characters for English
	return len(text) / 4
}
