package ai

import (
	"testing"
)

func TestBackfillStats(t *testing.T) {
	stats := &BackfillStats{
		TotalInteractions:   1000,
		TotalChunks:         5000,
		ChunksWithEmbedding: 3000,
		PendingJobs:         50,
	}

	if stats.TotalInteractions != 1000 {
		t.Errorf("TotalInteractions = %d, want 1000", stats.TotalInteractions)
	}
	if stats.TotalChunks != 5000 {
		t.Errorf("TotalChunks = %d, want 5000", stats.TotalChunks)
	}
	if stats.ChunksWithEmbedding != 3000 {
		t.Errorf("ChunksWithEmbedding = %d, want 3000", stats.ChunksWithEmbedding)
	}
	if stats.PendingJobs != 50 {
		t.Errorf("PendingJobs = %d, want 50", stats.PendingJobs)
	}
}

func TestBackfillStats_ZeroValues(t *testing.T) {
	stats := &BackfillStats{}

	if stats.TotalInteractions != 0 {
		t.Errorf("TotalInteractions should be 0, got %d", stats.TotalInteractions)
	}
	if stats.TotalChunks != 0 {
		t.Errorf("TotalChunks should be 0, got %d", stats.TotalChunks)
	}
	if stats.ChunksWithEmbedding != 0 {
		t.Errorf("ChunksWithEmbedding should be 0, got %d", stats.ChunksWithEmbedding)
	}
	if stats.PendingJobs != 0 {
		t.Errorf("PendingJobs should be 0, got %d", stats.PendingJobs)
	}
}

func TestBackfillStats_EmbeddingCoverage(t *testing.T) {
	stats := &BackfillStats{
		TotalChunks:         5000,
		ChunksWithEmbedding: 3000,
	}

	// Calculate embedding coverage percentage
	coverage := float64(stats.ChunksWithEmbedding) / float64(stats.TotalChunks) * 100
	expectedCoverage := 60.0 // 3000/5000 = 60%

	if coverage != expectedCoverage {
		t.Errorf("Coverage = %f%%, want %f%%", coverage, expectedCoverage)
	}
}
