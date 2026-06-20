DROP INDEX IF EXISTS idx_interactions_sentiment_false_positive;
ALTER TABLE interactions DROP COLUMN IF EXISTS sentiment_false_positive;
