package otel

import (
	"context"
	"testing"
	"time"
)

func TestRecordAIJob(t *testing.T) {
	resetForTesting()
	// Initialize
	cleanup, _ := Init("test-service", ":0")
	defer cleanup(context.Background())

	tests := []struct {
		name     string
		jobType  string
		status   string
		duration time.Duration
	}{
		{
			name:     "embedding job success",
			jobType:  "embedding",
			status:   "success",
			duration: 100 * time.Millisecond,
		},
		{
			name:     "summarization job retry",
			jobType:  "summarization",
			status:   "retry",
			duration: 200 * time.Millisecond,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Should not panic
			RecordAIJob(tt.jobType, tt.status, tt.duration)
		})
	}
}

func TestObserveQueueDepth(t *testing.T) {
	resetForTesting()
	cleanup, _ := Init("test-service", ":0")
	defer cleanup(context.Background())

	// Should not panic
	ObserveQueueDepth("embedding", 42)
	ObserveQueueDepth("sentiment", 5)
}
