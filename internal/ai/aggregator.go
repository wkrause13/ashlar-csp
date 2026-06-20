// Package ai provides AI-powered analysis workers.
package ai

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// AggregateInteractionSentiment computes interaction-level sentiment from chunks
func (w *SentimentWorker) AggregateInteractionSentiment(ctx context.Context, interactionID uuid.UUID) error {
	// Convert uuid.UUID to pgtype.UUID
	pgInteractionID := pgtype.UUID{
		Bytes: interactionID,
		Valid: true,
	}

	result, err := w.queries.AggregateInteractionSentiment(ctx, pgInteractionID)
	if err != nil {
		// No rows means no chunks with matching sentiment data exist yet - this is not an error
		if errors.Is(err, pgx.ErrNoRows) {
			w.logger.Debug("no matching chunks for aggregation", "interactionID", interactionID)
			return nil
		}
		return fmt.Errorf("aggregating sentiment: %w", err)
	}

	// Handle case where no chunks exist yet
	if result.SentimentSource == "none" && result.ExternalSentimentSource == "none" {
		w.logger.Debug("no sentiment data to aggregate", "interactionID", interactionID)
		return nil
	}

	// Convert disagreement reason from interface{} to string
	var disagreementReason string
	if result.SentimentDisagreementReason != nil {
		if s, ok := result.SentimentDisagreementReason.(string); ok {
			disagreementReason = s
		}
	}

	// Determine validity based on source fields, not zero values
	// This allows 0.0 (neutral sentiment) to be stored correctly
	hasSentiment := result.SentimentSource != "none"
	hasExternal := result.ExternalSentimentSource != "none"

	err = w.queries.UpdateInteractionSentiment(ctx, db.UpdateInteractionSentimentParams{
		ID:                          pgInteractionID,
		Sentiment:                   pgtype.Float4{Float32: result.Sentiment, Valid: hasSentiment},
		SentimentSource:             pgtype.Text{String: result.SentimentSource, Valid: true},
		SentimentConfidence:         pgtype.Text{String: result.SentimentConfidence, Valid: true},
		ExternalSentiment:           pgtype.Float4{Float32: result.ExternalSentiment, Valid: hasExternal},
		ExternalSentimentSource:     pgtype.Text{String: result.ExternalSentimentSource, Valid: true},
		ExternalCoverage:            toNullableFloat4(result.ExternalCoverage),
		ExternalSentimentP10:        toNullableFloat4(result.ExternalSentimentP10),
		ExternalSentimentMin:        toNullableFloat4(result.ExternalSentimentMin),
		SentimentDisagreement:       pgtype.Bool{Bool: result.SentimentDisagreement, Valid: true},
		SentimentDisagreementReason: pgtype.Text{String: disagreementReason, Valid: disagreementReason != ""},
	})
	if err != nil {
		return fmt.Errorf("updating interaction sentiment for %s: %w", interactionID, err)
	}

	return nil
}

// toNullableFloat4 converts a float32 value to a nullable pgtype.Float4
// Used for optional fields where 0.0 is not a valid/meaningful value.
// NOTE: For sentiment scores where 0.0 is valid (neutral), use explicit Valid flag instead.
func toNullableFloat4(v float32) pgtype.Float4 {
	if v == 0 {
		return pgtype.Float4{Valid: false}
	}
	return pgtype.Float4{Float32: v, Valid: true}
}
