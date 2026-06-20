-- ============================================================================
-- Rollback: Remove speaker-aware sentiment columns from interaction_chunks
-- ============================================================================

-- Drop indexes first
DROP INDEX IF EXISTS idx_chunks_external_sentiment;
DROP INDEX IF EXISTS idx_chunks_schema_version;

-- Drop interaction-level sentiment columns
ALTER TABLE interactions
DROP COLUMN IF EXISTS sentiment,
DROP COLUMN IF EXISTS sentiment_source,
DROP COLUMN IF EXISTS sentiment_confidence,
DROP COLUMN IF EXISTS external_sentiment,
DROP COLUMN IF EXISTS external_sentiment_source,
DROP COLUMN IF EXISTS external_coverage,
DROP COLUMN IF EXISTS external_sentiment_p10,
DROP COLUMN IF EXISTS external_sentiment_min,
DROP COLUMN IF EXISTS sentiment_disagreement,
DROP COLUMN IF EXISTS sentiment_disagreement_reason;

-- Drop all added columns from interaction_chunks
ALTER TABLE interaction_chunks
DROP COLUMN IF EXISTS segments,
DROP COLUMN IF EXISTS external_sentiment,
DROP COLUMN IF EXISTS external_sentiment_label,
DROP COLUMN IF EXISTS external_sentiment_quote,
DROP COLUMN IF EXISTS external_sentiment_quote_start,
DROP COLUMN IF EXISTS external_sentiment_quote_end,
DROP COLUMN IF EXISTS external_sentiment_confidence,
DROP COLUMN IF EXISTS sentiment_evidence,
DROP COLUMN IF EXISTS external_sentiment_evidence,
DROP COLUMN IF EXISTS external_token_count,
DROP COLUMN IF EXISTS total_token_count,
DROP COLUMN IF EXISTS schema_version,
DROP COLUMN IF EXISTS sentiment_confidence;
