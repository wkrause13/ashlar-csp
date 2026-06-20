package interactions

// BuildTranscriptChunks builds Gong-style chunks from a summary and transcript segments.
// The summary chunk, when present, is always emitted first, followed by transcript chunks
// produced by TranscriptChunker.
func BuildTranscriptChunks[T any](
	summaryContent string,
	transcriptSegments []T,
	affiliations map[string]string,
	convert func(T) TranscriptSegment,
) []ChunkData {
	var chunks []ChunkData
	chunkIndex := 0

	normalizedSummary := NormalizeContent(summaryContent)
	if normalizedSummary != "" && len(normalizedSummary) >= MinChunkLength {
		chunks = append(chunks, ChunkData{
			ChunkIndex:  chunkIndex,
			ChunkKind:   ChunkKindSummary,
			Content:     normalizedSummary,
			ContentHash: HashContent(normalizedSummary),
		})
		chunkIndex++
	}

	if len(transcriptSegments) == 0 {
		return chunks
	}

	convertedSegments := make([]TranscriptSegment, 0, len(transcriptSegments))
	for _, segment := range transcriptSegments {
		convertedSegments = append(convertedSegments, convert(segment))
	}

	transcriptChunker := NewTranscriptChunker()
	if affiliations != nil {
		chunks = append(chunks, transcriptChunker.ChunkTranscriptWithAffiliations(convertedSegments, chunkIndex, affiliations)...)
		return chunks
	}

	chunks = append(chunks, transcriptChunker.ChunkTranscript(convertedSegments, chunkIndex)...)
	return chunks
}
