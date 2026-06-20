package interactions

import (
	"reflect"
	"testing"
)

func TestBuildTranscriptChunks(t *testing.T) {
	t.Run("summary chunk first and transcript chunks match existing chunker", func(t *testing.T) {
		summaryContent := "Summary:\nThe discussion covered project status, risks, and next steps."
		segments := generateLongTranscript()
		affiliations := map[string]string{
			"speaker1": "External",
			"speaker2": "Internal",
		}

		chunks := BuildTranscriptChunks(summaryContent, segments, affiliations, func(segment TranscriptSegment) TranscriptSegment {
			return segment
		})
		if len(chunks) == 0 {
			t.Fatal("expected chunks, got none")
		}
		if chunks[0].ChunkKind != ChunkKindSummary {
			t.Fatalf("expected first chunk kind %q, got %q", ChunkKindSummary, chunks[0].ChunkKind)
		}
		if chunks[0].Content != NormalizeContent(summaryContent) {
			t.Fatalf("expected normalized summary content %q, got %q", NormalizeContent(summaryContent), chunks[0].Content)
		}

		wantTranscriptChunks := NewTranscriptChunker().ChunkTranscriptWithAffiliations(segments, 1, affiliations)
		gotTranscriptChunks := chunks[1:]
		if !reflect.DeepEqual(gotTranscriptChunks, wantTranscriptChunks) {
			t.Fatalf("transcript chunks mismatch\n got: %#v\nwant: %#v", gotTranscriptChunks, wantTranscriptChunks)
		}

		for i, chunk := range gotTranscriptChunks {
			if chunk.ChunkKind != ChunkKindSpeakerTurn {
				t.Fatalf("chunk %d: expected chunk kind %q, got %q", i+1, ChunkKindSpeakerTurn, chunk.ChunkKind)
			}
		}
	})

	t.Run("no summary still returns transcript chunks only", func(t *testing.T) {
		chunks := BuildTranscriptChunks("", generateLongTranscript(), nil, func(segment TranscriptSegment) TranscriptSegment {
			return segment
		})
		wantTranscriptChunks := NewTranscriptChunker().ChunkTranscript(generateLongTranscript(), 0)

		if !reflect.DeepEqual(chunks, wantTranscriptChunks) {
			t.Fatalf("transcript-only chunks mismatch\n got: %#v\nwant: %#v", chunks, wantTranscriptChunks)
		}

		for i, chunk := range chunks {
			if chunk.ChunkKind != ChunkKindSpeakerTurn {
				t.Fatalf("chunk %d: expected chunk kind %q, got %q", i, ChunkKindSpeakerTurn, chunk.ChunkKind)
			}
		}
	})

	t.Run("empty affiliations still uses affiliation-aware transcript chunking", func(t *testing.T) {
		segments := generateLongTranscript()
		affiliations := map[string]string{}

		chunks := BuildTranscriptChunks("", segments, affiliations, func(segment TranscriptSegment) TranscriptSegment {
			return segment
		})
		wantTranscriptChunks := NewTranscriptChunker().ChunkTranscriptWithAffiliations(segments, 0, affiliations)

		if !reflect.DeepEqual(chunks, wantTranscriptChunks) {
			t.Fatalf("empty-affiliations chunks mismatch\n got: %#v\nwant: %#v", chunks, wantTranscriptChunks)
		}

		for i, chunk := range chunks {
			if chunk.ChunkKind != ChunkKindSpeakerTurn {
				t.Fatalf("chunk %d: expected chunk kind %q, got %q", i, ChunkKindSpeakerTurn, chunk.ChunkKind)
			}
			if len(chunk.Segments) == 0 {
				t.Fatalf("chunk %d: expected structured segments for affiliation-aware chunking", i)
			}
		}
	})
}
