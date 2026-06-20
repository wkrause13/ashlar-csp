// internal/ai/aggregator_test.go
package ai

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestAggregator_Interface(t *testing.T) {
	// This is a smoke test to verify the aggregator compiles
	// Full integration tests require database
	var _ interface {
		AggregateInteractionSentiment(ctx context.Context, interactionID uuid.UUID) error
	} = (*SentimentWorker)(nil)
}
