-- Add field to mark interactions as false positives for negative sentiment detection
ALTER TABLE interactions
ADD COLUMN sentiment_false_positive BOOLEAN NOT NULL DEFAULT FALSE;

-- Index for efficient filtering in queries
CREATE INDEX idx_interactions_sentiment_false_positive
ON interactions (sentiment_false_positive)
WHERE sentiment_false_positive = TRUE;

COMMENT ON COLUMN interactions.sentiment_false_positive IS 'When true, this interaction is excluded from negative sentiment reporting (marked as false positive by user)';
