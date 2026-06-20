-- ============================================================================
-- interaction_jobs: queue for creating interactions from source records
-- ============================================================================
-- This table tracks pending interaction creation jobs. When a source record
-- (gong_call, gmail_email, etc.) is saved, a job is created. Inline creation
-- is attempted immediately, but if it fails, the job remains for retry.

CREATE TABLE interaction_jobs (
    id BIGSERIAL PRIMARY KEY,

    -- Source reference
    source_type TEXT NOT NULL,  -- 'gong_call', 'gmail_email', 'calendar_event', 'zendesk_comment', 'activity_log'
    source_record_id UUID NOT NULL,
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,

    -- Job status
    status TEXT NOT NULL DEFAULT 'pending',  -- 'pending', 'processing', 'completed', 'failed'

    -- Retry tracking
    attempts INT NOT NULL DEFAULT 0,
    max_attempts INT NOT NULL DEFAULT 3,
    last_error TEXT,

    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,

    -- Unique constraint to prevent duplicate jobs for same source record
    CONSTRAINT interaction_jobs_source_unique UNIQUE (source_type, source_record_id)
);

-- Index for job processing - find pending jobs efficiently
CREATE INDEX idx_interaction_jobs_pending ON interaction_jobs(status, created_at)
    WHERE status IN ('pending', 'failed');

-- Index for finding jobs by source
CREATE INDEX idx_interaction_jobs_source ON interaction_jobs(source_type, source_record_id);

-- Auto-update updated_at
CREATE TRIGGER update_interaction_jobs_updated_at
    BEFORE UPDATE ON interaction_jobs
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
