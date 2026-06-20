-- ============================================================================
-- Migration: Add sentiment analysis provenance columns and job lease fields
-- ============================================================================

-- Add sentiment provenance columns to interaction_chunks
-- Note: sentiment REAL column already exists from 033_interactions.up.sql
ALTER TABLE interaction_chunks ADD COLUMN sentiment_label TEXT;           -- negative|neutral|positive
ALTER TABLE interaction_chunks ADD COLUMN sentiment_quote TEXT;           -- verbatim snippet from content
ALTER TABLE interaction_chunks ADD COLUMN sentiment_quote_start INT;      -- 0-based char offset into content
ALTER TABLE interaction_chunks ADD COLUMN sentiment_quote_end INT;        -- exclusive char offset
ALTER TABLE interaction_chunks ADD COLUMN sentiment_computed_at TIMESTAMPTZ;
ALTER TABLE interaction_chunks ADD COLUMN sentiment_model TEXT;
ALTER TABLE interaction_chunks ADD COLUMN sentiment_model_version TEXT;
ALTER TABLE interaction_chunks ADD COLUMN sentiment_prompt_version TEXT;
ALTER TABLE interaction_chunks ADD COLUMN sentiment_language TEXT;        -- BCP-47 language tag (e.g., 'en')

-- Add lease fields to interaction_chunk_jobs for safe concurrent processing
ALTER TABLE interaction_chunk_jobs ADD COLUMN locked_at TIMESTAMPTZ;
ALTER TABLE interaction_chunk_jobs ADD COLUMN locked_by TEXT;
ALTER TABLE interaction_chunk_jobs ADD COLUMN lock_expires_at TIMESTAMPTZ;

-- Index for efficient sentiment job queue processing
CREATE INDEX idx_chunk_jobs_sentiment_queue 
ON interaction_chunk_jobs(status, job_type, lock_expires_at) 
WHERE job_type = 'sentiment';

-- Index for sentiment coverage queries
CREATE INDEX idx_chunks_sentiment_coverage 
ON interaction_chunks(company_id, sentiment, sentiment_computed_at) 
WHERE sentiment IS NOT NULL;
