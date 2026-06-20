-- ============================================================================
-- Migration: Add speaker-aware sentiment columns to interaction_chunks
-- ============================================================================
-- This migration adds support for:
-- 1. Speaker segments (JSONB) - structured speaker turns with affiliation
-- 2. External sentiment columns - parallel to existing sentiment but for external/customer only
-- 3. Sentiment evidence columns - segment references instead of char offsets
-- 4. Token counts for coverage calculation
-- 5. Schema version for migration safety
-- ============================================================================

-- Add segments JSONB for speaker-turn storage
-- Structure: [{"speaker": "John", "affiliation": "external", "start_ms": 0, "end_ms": 5000, "text": "..."}]
ALTER TABLE interaction_chunks
ADD COLUMN IF NOT EXISTS segments JSONB;

-- Add external sentiment columns (parallel to existing sentiment_*)
-- These track sentiment from external/customer speakers only
ALTER TABLE interaction_chunks
ADD COLUMN IF NOT EXISTS external_sentiment REAL,
ADD COLUMN IF NOT EXISTS external_sentiment_label TEXT,
ADD COLUMN IF NOT EXISTS external_sentiment_quote TEXT,
ADD COLUMN IF NOT EXISTS external_sentiment_quote_start INT,
ADD COLUMN IF NOT EXISTS external_sentiment_quote_end INT,
ADD COLUMN IF NOT EXISTS external_sentiment_confidence REAL;

-- Add evidence columns (segment references instead of char offsets)
-- Structure: {"segment_indices": [0, 2], "quotes": [...]}
ALTER TABLE interaction_chunks
ADD COLUMN IF NOT EXISTS sentiment_evidence JSONB,
ADD COLUMN IF NOT EXISTS external_sentiment_evidence JSONB;

-- Add token counts for coverage calculation
ALTER TABLE interaction_chunks
ADD COLUMN IF NOT EXISTS external_token_count INT,
ADD COLUMN IF NOT EXISTS total_token_count INT;

-- Add schema version for migration safety
ALTER TABLE interaction_chunks
ADD COLUMN IF NOT EXISTS schema_version TEXT;

-- Add confidence to existing sentiment (if not present)
ALTER TABLE interaction_chunks
ADD COLUMN IF NOT EXISTS sentiment_confidence REAL;

-- Index for efficient querying of chunks with external sentiment
CREATE INDEX IF NOT EXISTS idx_chunks_external_sentiment
ON interaction_chunks(company_id, external_sentiment)
WHERE external_sentiment IS NOT NULL;

-- Index for efficient querying by schema version
CREATE INDEX IF NOT EXISTS idx_chunks_schema_version
ON interaction_chunks(schema_version)
WHERE schema_version IS NOT NULL;

-- ============================================================================
-- Interaction-level aggregated sentiment columns
-- ============================================================================
-- These columns store aggregated sentiment computed from chunk-level data.
-- They are populated by the aggregation query that runs after chunk-level
-- sentiment is computed.
-- ============================================================================

-- Interaction-level aggregated sentiment
ALTER TABLE interactions
ADD COLUMN IF NOT EXISTS sentiment REAL,
ADD COLUMN IF NOT EXISTS sentiment_source TEXT,
ADD COLUMN IF NOT EXISTS sentiment_confidence TEXT;

-- External/customer sentiment (transcript-preferred)
ALTER TABLE interactions
ADD COLUMN IF NOT EXISTS external_sentiment REAL,
ADD COLUMN IF NOT EXISTS external_sentiment_source TEXT,
ADD COLUMN IF NOT EXISTS external_coverage REAL;

-- Bad-moment statistics
ALTER TABLE interactions
ADD COLUMN IF NOT EXISTS external_sentiment_p10 REAL,
ADD COLUMN IF NOT EXISTS external_sentiment_min REAL;

-- Disagreement detection
ALTER TABLE interactions
ADD COLUMN IF NOT EXISTS sentiment_disagreement BOOLEAN DEFAULT FALSE,
ADD COLUMN IF NOT EXISTS sentiment_disagreement_reason TEXT;
