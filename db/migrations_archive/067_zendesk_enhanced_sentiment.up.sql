-- ============================================================================
-- Migration: Enhanced Zendesk Sentiment Analysis
-- ============================================================================
-- This migration adds support for:
-- 1. Author role tracking on Zendesk comments (agent/customer distinction)
-- 2. Severity scoring (separate from sentiment - issue impact vs customer tone)
-- 3. Affect strength (emotional intensity independent of sentiment polarity)
-- 4. Thread context metadata for runtime context building
-- ============================================================================

-- ============================================================================
-- 1. Author Role on Zendesk Comments
-- ============================================================================
-- Stores the Zendesk author role for customer vs agent distinction.
-- Values: 'end_user' (customer), 'agent', 'admin', or NULL if unknown.
-- Captured from Zendesk API user.role field during sync.

ALTER TABLE zendesk_ticket_comments
ADD COLUMN IF NOT EXISTS author_role TEXT;

-- Index for filtering by role (e.g., customer-only sentiment queries)
CREATE INDEX IF NOT EXISTS idx_zendesk_comments_author_role
ON zendesk_ticket_comments(author_role)
WHERE author_role IS NOT NULL;

-- ============================================================================
-- 2. Severity Scoring on Interaction Chunks
-- ============================================================================
-- Severity measures issue IMPACT (business criticality, urgency), separate
-- from sentiment which measures customer TONE (frustrated, calm, happy).
--
-- A customer can report a critical outage calmly (high severity, neutral sentiment)
-- or complain angrily about a typo (low severity, negative sentiment).
--
-- Labels: 'low', 'medium', 'high', 'critical'
-- Score: 0.0 (low) to 1.0 (critical)

ALTER TABLE interaction_chunks
ADD COLUMN IF NOT EXISTS severity_score REAL,
ADD COLUMN IF NOT EXISTS severity_label TEXT,
ADD COLUMN IF NOT EXISTS severity_confidence REAL,
ADD COLUMN IF NOT EXISTS severity_evidence JSONB;

-- Index for severity-based queries and triage
CREATE INDEX IF NOT EXISTS idx_chunks_severity
ON interaction_chunks(company_id, severity_score DESC)
WHERE severity_score IS NOT NULL AND source_type = 'zendesk_comment';

-- ============================================================================
-- 3. Affect Strength on Interaction Chunks
-- ============================================================================
-- Affect strength measures EMOTIONAL INTENSITY independent of polarity.
-- A calm complaint has low affect; an enthusiastic complaint has high affect.
--
-- This enables filtering for "genuine emotional reactions" vs "factual reports"
-- and weighting sentiment aggregations by emotional intensity.
--
-- Labels: 'calm', 'moderate', 'intense'
-- Strength: 0.0 (flat/neutral) to 1.0 (highly emotional)

ALTER TABLE interaction_chunks
ADD COLUMN IF NOT EXISTS affect_strength REAL,
ADD COLUMN IF NOT EXISTS affect_label TEXT;

-- Index for affect-based queries
CREATE INDEX IF NOT EXISTS idx_chunks_affect
ON interaction_chunks(company_id, affect_strength DESC)
WHERE affect_strength IS NOT NULL AND source_type = 'zendesk_comment';

-- ============================================================================
-- 4. Thread Context Metadata
-- ============================================================================
-- Stores metadata about thread context used during analysis.
-- This allows runtime reconstruction of context without modifying raw content.
--
-- Structure: {
--   "comment_index": 3,           -- Position in thread (0-indexed)
--   "thread_length": 7,           -- Total comments in thread at analysis time
--   "context_strategy": "full",   -- "full" | "rolling_summary" | "local_window"
--   "context_token_count": 1500,  -- Tokens used for context
--   "has_summary_context": false  -- Whether rolling summary was used
-- }

ALTER TABLE interaction_chunks
ADD COLUMN IF NOT EXISTS thread_context_meta JSONB;

-- ============================================================================
-- 5. Ticket-Level Aggregated Sentiment on Interactions
-- ============================================================================
-- For Zendesk tickets, store aggregated stats at the interaction level.
-- This enables efficient queries for "bad moments" without re-aggregating chunks.

ALTER TABLE interactions
ADD COLUMN IF NOT EXISTS ticket_severity_max REAL,
ADD COLUMN IF NOT EXISTS ticket_affect_max REAL;

-- ============================================================================
-- 6. Comment-level metadata for context building
-- ============================================================================
-- Add comment_index to track position in thread for context building.
-- This is populated during sync based on comment order in ticket.

ALTER TABLE zendesk_ticket_comments
ADD COLUMN IF NOT EXISTS comment_index INT;

-- Index for efficient thread context queries
CREATE INDEX IF NOT EXISTS idx_zendesk_comments_ticket_order
ON zendesk_ticket_comments(ticket_id, zendesk_created_at ASC);
