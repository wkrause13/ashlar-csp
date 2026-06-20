-- Rollback migration 067: Enhanced Zendesk Sentiment Analysis

-- Drop indexes first
DROP INDEX IF EXISTS idx_zendesk_comments_ticket_order;
DROP INDEX IF EXISTS idx_chunks_affect;
DROP INDEX IF EXISTS idx_chunks_severity;
DROP INDEX IF EXISTS idx_zendesk_comments_author_role;

-- Remove columns from zendesk_ticket_comments
ALTER TABLE zendesk_ticket_comments
DROP COLUMN IF EXISTS author_role,
DROP COLUMN IF EXISTS comment_index;

-- Remove severity columns from interaction_chunks
ALTER TABLE interaction_chunks
DROP COLUMN IF EXISTS severity_score,
DROP COLUMN IF EXISTS severity_label,
DROP COLUMN IF EXISTS severity_confidence,
DROP COLUMN IF EXISTS severity_evidence;

-- Remove affect columns from interaction_chunks
ALTER TABLE interaction_chunks
DROP COLUMN IF EXISTS affect_strength,
DROP COLUMN IF EXISTS affect_label;

-- Remove thread context metadata
ALTER TABLE interaction_chunks
DROP COLUMN IF EXISTS thread_context_meta;

-- Remove ticket-level aggregations from interactions
ALTER TABLE interactions
DROP COLUMN IF EXISTS ticket_severity_max,
DROP COLUMN IF EXISTS ticket_affect_max;
