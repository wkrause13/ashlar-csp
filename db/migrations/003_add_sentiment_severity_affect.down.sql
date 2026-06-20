-- ============================================================================
-- Down Migration: Remove Severity/Affect Fields
-- ============================================================================

DROP INDEX IF EXISTS idx_chunks_affect;
DROP INDEX IF EXISTS idx_chunks_severity;

ALTER TABLE interaction_chunks
    DROP COLUMN IF EXISTS thread_context_meta,
    DROP COLUMN IF EXISTS affect_label,
    DROP COLUMN IF EXISTS affect_strength,
    DROP COLUMN IF EXISTS severity_evidence,
    DROP COLUMN IF EXISTS severity_confidence,
    DROP COLUMN IF EXISTS severity_label,
    DROP COLUMN IF EXISTS severity_score;
