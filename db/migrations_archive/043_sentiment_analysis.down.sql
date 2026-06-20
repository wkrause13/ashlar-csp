-- ============================================================================
-- Rollback: Remove sentiment analysis provenance columns and job lease fields
-- ============================================================================

-- Drop indexes first
DROP INDEX IF EXISTS idx_chunks_sentiment_coverage;
DROP INDEX IF EXISTS idx_chunk_jobs_sentiment_queue;

-- Remove lease fields from interaction_chunk_jobs
ALTER TABLE interaction_chunk_jobs DROP COLUMN IF EXISTS lock_expires_at;
ALTER TABLE interaction_chunk_jobs DROP COLUMN IF EXISTS locked_by;
ALTER TABLE interaction_chunk_jobs DROP COLUMN IF EXISTS locked_at;

-- Remove sentiment provenance columns from interaction_chunks
-- Note: Do NOT drop the original sentiment REAL column (from 033_interactions.up.sql)
ALTER TABLE interaction_chunks DROP COLUMN IF EXISTS sentiment_language;
ALTER TABLE interaction_chunks DROP COLUMN IF EXISTS sentiment_prompt_version;
ALTER TABLE interaction_chunks DROP COLUMN IF EXISTS sentiment_model_version;
ALTER TABLE interaction_chunks DROP COLUMN IF EXISTS sentiment_model;
ALTER TABLE interaction_chunks DROP COLUMN IF EXISTS sentiment_computed_at;
ALTER TABLE interaction_chunks DROP COLUMN IF EXISTS sentiment_quote_end;
ALTER TABLE interaction_chunks DROP COLUMN IF EXISTS sentiment_quote_start;
ALTER TABLE interaction_chunks DROP COLUMN IF EXISTS sentiment_quote;
ALTER TABLE interaction_chunks DROP COLUMN IF EXISTS sentiment_label;
