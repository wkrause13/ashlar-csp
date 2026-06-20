-- ============================================================================
-- Add Severity/Affect Fields to Interaction Chunks
-- ============================================================================
-- This migration adds sentiment v4 severity/affect fields for existing DBs
-- that were created before the baseline was updated.
-- ============================================================================

ALTER TABLE interaction_chunks
    ADD COLUMN IF NOT EXISTS severity_score real,
    ADD COLUMN IF NOT EXISTS severity_label text,
    ADD COLUMN IF NOT EXISTS severity_confidence real,
    ADD COLUMN IF NOT EXISTS severity_evidence jsonb,
    ADD COLUMN IF NOT EXISTS affect_strength real,
    ADD COLUMN IF NOT EXISTS affect_label text,
    ADD COLUMN IF NOT EXISTS thread_context_meta jsonb;

-- Indexes to support severity/affect reporting
CREATE INDEX IF NOT EXISTS idx_chunks_severity
    ON public.interaction_chunks USING btree (company_id, severity_score DESC)
    WHERE ((severity_score IS NOT NULL) AND (source_type = 'zendesk_comment'::text));

CREATE INDEX IF NOT EXISTS idx_chunks_affect
    ON public.interaction_chunks USING btree (company_id, affect_strength DESC)
    WHERE ((affect_strength IS NOT NULL) AND (source_type = 'zendesk_comment'::text));
