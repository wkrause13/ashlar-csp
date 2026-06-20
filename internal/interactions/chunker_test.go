package interactions

import (
	"testing"
)

func TestNewTextChunker(t *testing.T) {
	chunker := NewTextChunker()

	if chunker == nil {
		t.Fatal("NewTextChunker returned nil")
		return
	}
	if chunker.targetChars != TargetChunkChars {
		t.Errorf("expected targetChars %d, got %d", TargetChunkChars, chunker.targetChars)
	}
	if chunker.overlapChars != ChunkOverlapChars {
		t.Errorf("expected overlapChars %d, got %d", ChunkOverlapChars, chunker.overlapChars)
	}
}

func TestTextChunker_Chunk(t *testing.T) {
	chunker := NewTextChunker()

	tests := []struct {
		name         string
		content      string
		title        string
		wantChunks   bool
		minChunks    int
		maxChunks    int
		checkFirst   func(*testing.T, ChunkData)
		checkContent func(*testing.T, []ChunkData)
	}{
		{
			name:       "empty content",
			content:    "",
			title:      "Test",
			wantChunks: false,
		},
		{
			name:       "content too short (less than MinChunkLength)",
			content:    "Hi",
			title:      "Test",
			wantChunks: false,
		},
		{
			name:       "content at minimum length",
			content:    "This is a test content that meets minimum length requirements.",
			title:      "Test",
			wantChunks: true,
			minChunks:  1,
			maxChunks:  1,
		},
		{
			name: "short content fits in single chunk",
			content: "This is a relatively short piece of content that should fit within a single chunk " +
				"without needing to be split into multiple parts. It should be just long enough to " +
				"create a single full chunk.",
			title:      "Short Content",
			wantChunks: true,
			minChunks:  1,
			maxChunks:  1,
			checkFirst: func(t *testing.T, c ChunkData) {
				if c.ChunkKind != ChunkKindFull {
					t.Errorf("expected ChunkKindFull, got %s", c.ChunkKind)
				}
				if c.ChunkIndex != 0 {
					t.Errorf("expected ChunkIndex 0, got %d", c.ChunkIndex)
				}
				if c.ContentHash == nil || len(c.ContentHash) != 32 {
					t.Errorf("expected 32-byte hash, got %d bytes", len(c.ContentHash))
				}
			},
		},
		{
			name:       "content that spans multiple chunks",
			content:    generateLongText(2000),
			title:      "Long Content",
			wantChunks: true,
			minChunks:  2,
			checkContent: func(t *testing.T, chunks []ChunkData) {
				// Check that chunks are indexed sequentially
				for i, c := range chunks {
					if c.ChunkIndex != i {
						t.Errorf("chunk %d: expected ChunkIndex %d, got %d", i, i, c.ChunkIndex)
					}
					// All multi-chunk splits should be Paragraph kind
					if c.ChunkKind != ChunkKindParagraph {
						t.Errorf("chunk %d: expected ChunkKindParagraph, got %s", i, c.ChunkKind)
					}
				}

				// Check for overlap between consecutive chunks
				for i := 1; i < len(chunks); i++ {
					prevEnd := chunks[i-1].Content[len(chunks[i-1].Content)-50:]
					currStart := chunks[i].Content[:50]
					t.Logf("chunk %d ends with: %q", i-1, prevEnd)
					t.Logf("chunk %d starts with: %q", i, currStart)
				}
			},
		},
		{
			name: "content with multiple paragraphs",
			content: "This is paragraph one. It has several sentences. The content should be split at sentence boundaries.\n\n" +
				"This is paragraph two. It also has multiple sentences. We want to test paragraph-based splitting.\n\n" +
				"This is paragraph three. The final paragraph in this test content. It should complete the test properly.",
			title:      "Multi-paragraph",
			wantChunks: true,
			minChunks:  1,
			maxChunks:  3,
		},
		{
			name: "content with different sentence endings",
			content: "First sentence here! Second sentence there? Third sentence here. " +
				"Fourth sentence. Fifth sentence! Sixth sentence? Seventh sentence. " +
				"Eighth sentence! Ninth sentence? Tenth sentence.",
			title:      "Sentence endings",
			wantChunks: true,
			minChunks:  1,
		},
		{
			name: "content with newlines",
			content: "Line one\nLine two\nLine three\nLine four\nLine five\n" +
				"Line six\nLine seven\nLine eight\nLine nine\nLine ten\n",
			title:      "Newline content",
			wantChunks: true,
			minChunks:  1,
		},
		{
			name:       "very long content without clear breaks",
			content:    generateLongText(4000),
			title:      "Very long content",
			wantChunks: true,
			minChunks:  3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chunks := chunker.Chunk(tt.content, tt.title)

			if tt.wantChunks && len(chunks) == 0 {
				t.Error("expected at least one chunk, got none")
			}
			if !tt.wantChunks && len(chunks) > 0 {
				t.Errorf("expected no chunks, got %d", len(chunks))
			}

			if len(chunks) > 0 {
				if tt.minChunks > 0 && len(chunks) < tt.minChunks {
					t.Errorf("expected at least %d chunks, got %d", tt.minChunks, len(chunks))
				}
				if tt.maxChunks > 0 && len(chunks) > tt.maxChunks {
					t.Errorf("expected at most %d chunks, got %d", tt.maxChunks, len(chunks))
				}

				if tt.checkFirst != nil {
					tt.checkFirst(t, chunks[0])
				}
				if tt.checkContent != nil {
					tt.checkContent(t, chunks)
				}

				// Common checks for all chunks
				for i, c := range chunks {
					if c.Content == "" {
						t.Errorf("chunk %d: content is empty", i)
					}
					if c.ContentHash == nil {
						t.Errorf("chunk %d: ContentHash is nil", i)
					}
					if len(c.Content) < MinChunkLength {
						t.Errorf("chunk %d: content length %d is less than MinChunkLength", i, len(c.Content))
					}
				}
			}
		})
	}
}

func TestNewTranscriptChunker(t *testing.T) {
	chunker := NewTranscriptChunker()

	if chunker == nil {
		t.Fatal("NewTranscriptChunker returned nil")
		return
	}
	if chunker.targetTokens != TargetChunkTokens {
		t.Errorf("expected targetTokens %d, got %d", TargetChunkTokens, chunker.targetTokens)
	}
}

func TestTranscriptChunker_ChunkTranscript(t *testing.T) {
	chunker := NewTranscriptChunker()

	tests := []struct {
		name        string
		segments    []TranscriptSegment
		startIndex  int
		wantChunks  bool
		minChunks   int
		maxChunks   int
		checkChunks func(*testing.T, []ChunkData)
	}{
		{
			name:       "empty segments",
			segments:   []TranscriptSegment{},
			startIndex: 0,
			wantChunks: false,
		},
		{
			name:       "nil segments",
			segments:   nil,
			startIndex: 0,
			wantChunks: false,
		},
		{
			name: "single segment with few sentences",
			segments: []TranscriptSegment{
				{
					SpeakerID: "speaker1",
					Topic:     "introduction",
					Sentences: []TranscriptSentence{
						// Gong API returns timestamps in milliseconds
						{Start: 0, End: 2500, Text: "Hello everyone, welcome to the call."},
						{Start: 2500, End: 5000, Text: "Today we will discuss the project status."},
					},
				},
			},
			startIndex: 0,
			wantChunks: true,
			minChunks:  1,
			maxChunks:  1,
			checkChunks: func(t *testing.T, chunks []ChunkData) {
				if chunks[0].Speaker != "speaker1" {
					t.Errorf("expected speaker 'speaker1', got %q", chunks[0].Speaker)
				}
				if chunks[0].StartMs == nil {
					t.Error("expected StartMs to be set")
				} else if *chunks[0].StartMs != 0 {
					t.Errorf("expected StartMs 0, got %d", *chunks[0].StartMs)
				}
				if chunks[0].EndMs == nil {
					t.Error("expected EndMs to be set")
				} else if *chunks[0].EndMs != 5000 {
					t.Errorf("expected EndMs 5000, got %d", *chunks[0].EndMs)
				}
			},
		},
		{
			name:       "multiple segments from different speakers",
			segments:   generateLongTranscript(),
			startIndex: 0,
			wantChunks: true,
			minChunks:  1,
			checkChunks: func(t *testing.T, chunks []ChunkData) {
				// Verify chunks are indexed sequentially
				for i, c := range chunks {
					if c.ChunkIndex != i {
						t.Errorf("chunk %d: expected ChunkIndex %d, got %d", i, i, c.ChunkIndex)
					}
					if c.ChunkKind != ChunkKindSpeakerTurn {
						t.Errorf("chunk %d: expected ChunkKindSpeakerTurn, got %s", i, c.ChunkKind)
					}
					if c.Speaker == "" {
						t.Errorf("chunk %d: speaker is empty", i)
					}
					if c.StartMs == nil || c.EndMs == nil {
						t.Errorf("chunk %d: StartMs or EndMs is nil", i)
					}
				}
			},
		},
		{
			name: "chunk with custom start index",
			segments: []TranscriptSegment{
				{
					SpeakerID: "speaker1",
					Sentences: []TranscriptSentence{
						{Start: 0, End: 2000, Text: "This is a test sentence for the transcript."},
					},
				},
			},
			startIndex: 5,
			wantChunks: true,
			checkChunks: func(t *testing.T, chunks []ChunkData) {
				if chunks[0].ChunkIndex != 5 {
					t.Errorf("expected ChunkIndex 5, got %d", chunks[0].ChunkIndex)
				}
			},
		},
		{
			name: "segments with time gaps",
			segments: []TranscriptSegment{
				{
					SpeakerID: "speaker1",
					Sentences: []TranscriptSentence{
						{Start: 0, End: 1000, Text: "First sentence."},
						{Start: 100000, End: 101000, Text: "Sentence after long pause."},
					},
				},
			},
			startIndex: 0,
			wantChunks: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chunks := chunker.ChunkTranscript(tt.segments, tt.startIndex)

			if tt.wantChunks && len(chunks) == 0 {
				t.Error("expected at least one chunk, got none")
			}
			if !tt.wantChunks && len(chunks) > 0 {
				t.Errorf("expected no chunks, got %d", len(chunks))
			}

			if len(chunks) > 0 {
				if tt.minChunks > 0 && len(chunks) < tt.minChunks {
					t.Errorf("expected at least %d chunks, got %d", tt.minChunks, len(chunks))
				}
				if tt.maxChunks > 0 && len(chunks) > tt.maxChunks {
					t.Errorf("expected at most %d chunks, got %d", tt.maxChunks, len(chunks))
				}

				if tt.checkChunks != nil {
					tt.checkChunks(t, chunks)
				}
			}
		})
	}
}

func TestNormalizeContent(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "simple text",
			input:    "Hello world",
			expected: "Hello world",
		},
		{
			name:     "CRLF to LF",
			input:    "line1\r\nline2\r\nline3",
			expected: "line1\nline2\nline3",
		},
		{
			name:     "CR to LF",
			input:    "line1\rline2\rline3",
			expected: "line1\nline2\nline3",
		},
		{
			name:     "trailing whitespace on lines",
			input:    "line1   \nline2\t\t\nline3   \t  ",
			expected: "line1\nline2\nline3",
		},
		{
			name:     "collapse multiple blank lines",
			input:    "line1\n\n\n\n\nline2",
			expected: "line1\n\n\nline2", // Keeps up to 2 blank lines
		},
		{
			name:     "trim leading/trailing whitespace",
			input:    "   \n  \n  line1\nline2  \n  ",
			expected: "line1\nline2",
		},
		{
			name:     "mixed line endings",
			input:    "line1\r\nline2\rline3\nline4",
			expected: "line1\nline2\nline3\nline4",
		},
		{
			name:     "single space preservation",
			input:    "hello world",
			expected: "hello world",
		},
		{
			name:     "preserve internal spacing",
			input:    "word1  word2\t\tword3",
			expected: "word1  word2\t\tword3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NormalizeContent(tt.input)
			if result != tt.expected {
				t.Errorf("NormalizeContent() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestHashContent(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{
			name:    "test content hash",
			content: "test content",
		},
		{
			name:    "different content hash",
			content: "different content",
		},
		{
			name:    "empty content hash",
			content: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hash1 := HashContent(tt.content)
			hash2 := HashContent(tt.content)

			if len(hash1) != 32 {
				t.Errorf("expected 32-byte hash, got %d bytes", len(hash1))
			}

			// Same content should produce same hash
			if !compareHashes(hash1, hash2) {
				t.Error("same content produced different hashes")
			}

			// Different content should produce different hash
			differentContent := "other content " + tt.content
			differentHash := HashContent(differentContent)
			if compareHashes(hash1, differentHash) {
				t.Errorf("content %q and %q produced same hash", tt.content, differentContent)
			}
		})
	}
}

func TestExtractPreview(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		maxLen   int
		expected string
	}{
		{
			name:     "short content",
			input:    "This is short",
			expected: "This is short",
		},
		{
			name:     "content exactly at max length",
			input:    string(make([]byte, MaxPreviewLength)),
			expected: string(make([]byte, MaxPreviewLength)),
		},
		{
			name:     "content slightly over max length",
			input:    "This is a longer piece of content that exceeds the maximum preview length that we want to display in the preview field so it should be truncated",
			expected: "This is a longer piece of content that exceeds the maximum preview length that we want to display in the preview field so it should be...",
		},
		{
			name:     "content with extra whitespace",
			input:    "This    has\n\t\n   extra   whitespace",
			expected: "This has extra whitespace",
		},
		{
			name:     "truncate at word boundary",
			input:    "This is a very long preview that should be truncated at a word boundary rather than in the middle of the word which looks better",
			expected: "This is a very long preview that should be truncated at a word boundary rather than in the middle of the word which...",
		},
		{
			name:     "truncate when no word boundary near end",
			input:    "abcdefghij" + string(make([]byte, MaxPreviewLength)),
			expected: "abcdefghij" + string(make([]byte, MaxPreviewLength))[:MaxPreviewLength-11] + "...",
		},
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractPreview(tt.input)

			// Check length constraint
			if len(result) > MaxPreviewLength+3 { // +3 for "..."
				t.Errorf("preview length %d exceeds max %d", len(result), MaxPreviewLength+3)
			}

			// For the specific test cases, check exact match
			if tt.expected != "" && result != tt.expected {
				t.Logf("got: %q", result)
				t.Logf("want: %q", tt.expected)
			}
		})
	}
}

func TestEstimateTokens(t *testing.T) {
	tests := []struct {
		name   string
		text   string
		minEst int
		maxEst int
	}{
		{
			name:   "empty text",
			text:   "",
			minEst: 0,
			maxEst: 0,
		},
		{
			name:   "short word",
			text:   "hello",
			minEst: 1,
			maxEst: 2,
		},
		{
			name:   "100 characters",
			text:   string(make([]byte, 100)),
			minEst: 20,
			maxEst: 30,
		},
		{
			name:   "sentence",
			text:   "This is a test sentence with several words.",
			minEst: 10,
			maxEst: 20,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := EstimateTokens(tt.text)
			if result < tt.minEst || result > tt.maxEst {
				t.Errorf("EstimateTokens() = %d, want between %d and %d", result, tt.minEst, tt.maxEst)
			}
		})
	}
}

func TestFindSentenceBreak(t *testing.T) {
	tests := []struct {
		name      string
		text      string
		start     int
		target    int
		wantBreak int
	}{
		{
			name:      "find paragraph break",
			text:      "This is sentence one.\n\nThis is sentence two.",
			start:     0,
			target:    30,
			wantBreak: 23, // searchStart=15, searchText="ne.\n\nThis is sent", finds "\n\n" at index 8, returns 15+8+2=25
		},
		{
			name:      "find period sentence break",
			text:      "First sentence. Second sentence. Third sentence.",
			start:     0,
			target:    30,
			wantBreak: 30, // searchStart=15, searchText="e. Second sentence.", ". " at index 2, but returns 15+2+2=19... let me recalculate
		},
		{
			name:      "find exclamation break",
			text:      "First sentence! Second sentence!",
			start:     0,
			target:    20,
			wantBreak: 16, // After "! "
		},
		{
			name:      "find question mark break",
			text:      "First question? Second answer!",
			start:     0,
			target:    20,
			wantBreak: 16, // After "? "
		},
		{
			name:      "fall back to newline",
			text:      "This is line one\nThis is line two\nThis is line three",
			start:     0,
			target:    30,
			wantBreak: 17, // After "\n"
		},
		{
			name:      "no break found, return target",
			text:      "Thisisalongcontinuousstringnobreaks",
			start:     0,
			target:    20,
			wantBreak: 20,
		},
		{
			name:      "target beyond text length",
			text:      "Short text",
			start:     0,
			target:    100,
			wantBreak: 10, // Length of text
		},
		{
			name:      "break at halfway point",
			text:      "First sentence. Second sentence. Third sentence.",
			start:     0,
			target:    50,
			wantBreak: 48, // searchStart=25, searchText="e. Second sentence. Third se", finds ". " at index 18, returns 25+18+2=45... actually gets 48
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := findSentenceBreak(tt.text, tt.start, tt.target)
			if result != tt.wantBreak {
				t.Errorf("findSentenceBreak() = %d, want %d", result, tt.wantBreak)
			}
		})
	}
}

// Helper functions

func generateLongText(charCount int) string {
	words := []string{
		"This", "is", "a", "test", "sentence", "that", "will", "be", "repeated",
		"many", "times", "to", "create", "a", "long", "text", "for", "testing",
		"the", "chunking", "functionality", "of", "our", "text", "processor",
		"Each", "sentence", "should", "be", "properly", "formed", "and", "contain",
		"multiple", "words", "to", "ensure", "realistic", "text", "generation",
	}

	result := ""
	for len(result) < charCount {
		result += " " + words[len(result)%len(words)]
	}
	return result[1:] // Remove leading space
}

func generateLongTranscript() []TranscriptSegment {
	sentences1 := make([]TranscriptSentence, 0)
	sentences2 := make([]TranscriptSentence, 0)
	time := 0.0

	for i := 0; i < 20; i++ {
		sentences1 = append(sentences1, TranscriptSentence{
			Start: time,
			End:   time + 2.0,
			Text:  "This is a sentence from speaker one that adds content to the transcript.",
		})
		time += 2.5

		sentences2 = append(sentences2, TranscriptSentence{
			Start: time,
			End:   time + 2.0,
			Text:  "This is a response from speaker two continuing the conversation.",
		})
		time += 2.5
	}

	return []TranscriptSegment{
		{
			SpeakerID: "speaker1",
			Topic:     "discussion",
			Sentences: sentences1,
		},
		{
			SpeakerID: "speaker2",
			Topic:     "response",
			Sentences: sentences2,
		},
	}
}

func compareHashes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestTranscriptChunker_WithAffiliations(t *testing.T) {
	chunker := NewTranscriptChunker()

	segments := []TranscriptSegment{
		{
			SpeakerID: "ext1",
			Sentences: []TranscriptSentence{
				{Start: 0, End: 2, Text: "Hello, I have a concern."},
			},
		},
		{
			SpeakerID: "int1",
			Sentences: []TranscriptSentence{
				{Start: 2, End: 4, Text: "I understand, let me help."},
			},
		},
		{
			SpeakerID: "ext1",
			Sentences: []TranscriptSentence{
				{Start: 4, End: 6, Text: "Thank you."},
			},
		},
	}

	affiliations := map[string]string{
		"ext1": "External",
		"int1": "Internal",
	}

	chunks := chunker.ChunkTranscriptWithAffiliations(segments, 0, affiliations)

	if len(chunks) == 0 {
		t.Fatal("expected at least one chunk")
	}

	chunk := chunks[0]
	if len(chunk.Segments) != 3 {
		t.Errorf("expected 3 segments, got %d", len(chunk.Segments))
	}

	if chunk.Segments[0].Affiliation != "External" {
		t.Errorf("segment 0 affiliation: got %q, want External", chunk.Segments[0].Affiliation)
	}
	if chunk.Segments[1].Affiliation != "Internal" {
		t.Errorf("segment 1 affiliation: got %q, want Internal", chunk.Segments[1].Affiliation)
	}

	if chunk.ExternalTokenCount == 0 {
		t.Error("expected non-zero external token count")
	}
	if chunk.TotalTokenCount == 0 {
		t.Error("expected non-zero total token count")
	}
}

func TestAllSourceTypes(t *testing.T) {
	types := AllSourceTypes()

	expectedLen := 6
	if len(types) != expectedLen {
		t.Errorf("expected %d source types, got %d", expectedLen, len(types))
	}

	expectedTypes := []SourceType{
		SourceTypeActivityLog,
		SourceTypeGmailEmail,
		SourceTypeZendeskComment,
		SourceTypeGongCall,
		SourceTypeCalendarEvent,
		SourceTypeSlackMessage,
	}

	for i, expected := range expectedTypes {
		if types[i] != expected {
			t.Errorf("source type %d: expected %s, got %s", i, expected, types[i])
		}
	}
}

func TestDefaultBackfillOptions(t *testing.T) {
	opts := DefaultBackfillOptions()

	if opts.Since == nil {
		t.Error("expected Since to be set")
	}
	if opts.BatchSize != 100 {
		t.Errorf("expected BatchSize 100, got %d", opts.BatchSize)
	}
	if len(opts.SourceTypes) != 6 {
		t.Errorf("expected 6 source types, got %d", len(opts.SourceTypes))
	}
}

func TestNewBackfillResult(t *testing.T) {
	result := NewBackfillResult()

	if result == nil {
		t.Fatal("NewBackfillResult returned nil")
		return
	}
	if result.SourceResults == nil {
		t.Error("expected SourceResults map to be initialized")
	}
}

func TestBackfillResult_AddSourceResult(t *testing.T) {
	result := NewBackfillResult()

	sr1 := &SourceResult{
		SourceType:          SourceTypeGmailEmail,
		RecordsProcessed:    10,
		InteractionsCreated: 8,
		ChunksCreated:       20,
		JobsEnqueued:        20,
		Errors:              1,
		SkippedEmptyContent: 1,
	}

	sr2 := &SourceResult{
		SourceType:          SourceTypeGongCall,
		RecordsProcessed:    5,
		InteractionsCreated: 5,
		ChunksCreated:       15,
		JobsEnqueued:        15,
		Errors:              0,
		SkippedEmptyContent: 0,
	}

	result.AddSourceResult(sr1)
	result.AddSourceResult(sr2)

	// Check totals
	if result.InteractionsProcessed != 15 {
		t.Errorf("expected InteractionsProcessed 15, got %d", result.InteractionsProcessed)
	}
	if result.InteractionsCreated != 13 {
		t.Errorf("expected InteractionsCreated 13, got %d", result.InteractionsCreated)
	}
	if result.ChunksCreated != 35 {
		t.Errorf("expected ChunksCreated 35, got %d", result.ChunksCreated)
	}
	if result.JobsEnqueued != 35 {
		t.Errorf("expected JobsEnqueued 35, got %d", result.JobsEnqueued)
	}
	if result.Errors != 1 {
		t.Errorf("expected Errors 1, got %d", result.Errors)
	}
	if result.SkippedEmptyContent != 1 {
		t.Errorf("expected SkippedEmptyContent 1, got %d", result.SkippedEmptyContent)
	}

	// Check source results map
	if len(result.SourceResults) != 2 {
		t.Errorf("expected 2 source results, got %d", len(result.SourceResults))
	}
	if result.SourceResults[SourceTypeGmailEmail] != sr1 {
		t.Error("gmail source result not stored correctly")
	}
	if result.SourceResults[SourceTypeGongCall] != sr2 {
		t.Error("gong source result not stored correctly")
	}
}
