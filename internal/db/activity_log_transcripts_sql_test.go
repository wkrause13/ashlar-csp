package db

import (
	"strings"
	"testing"
)

func TestUpdateActivityLogTranscriptProcessingStatusSQL_RefreshesLeaseAndClearsProcessedAtOnFailure(t *testing.T) {
	if !strings.Contains(updateActivityLogTranscriptProcessingStatus, "WHEN $2 = 'processing' THEN NOW()") {
		t.Fatalf("updateActivityLogTranscriptProcessingStatus should refresh processing_started_at when reclaiming a lease")
	}
	if !strings.Contains(updateActivityLogTranscriptProcessingStatus, "WHEN $2 = 'failed' THEN NULL") {
		t.Fatalf("updateActivityLogTranscriptProcessingStatus should clear processed_at when a transcript ends failed")
	}
}
