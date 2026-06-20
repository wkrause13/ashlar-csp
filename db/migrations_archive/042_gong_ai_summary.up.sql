-- Add ai_summary column to store Claude-generated summaries of Gong call transcripts
-- This supplements Gong's native 'brief' field with a more detailed, structured analysis

ALTER TABLE gong_calls ADD COLUMN ai_summary TEXT;
ALTER TABLE gong_calls ADD COLUMN ai_summary_generated_at TIMESTAMPTZ;

-- Index for filtering calls that need summarization (ai_summary IS NULL)
CREATE INDEX idx_gong_calls_needs_ai_summary
ON gong_calls(started_at DESC)
WHERE ai_summary IS NULL AND transcript IS NOT NULL;

COMMENT ON COLUMN gong_calls.ai_summary IS 'Claude Opus 4.5 generated structured summary of the call transcript';
COMMENT ON COLUMN gong_calls.ai_summary_generated_at IS 'Timestamp when the AI summary was generated';

-- Update the search vector trigger to include ai_summary (prefer over brief)
CREATE OR REPLACE FUNCTION gong_calls_search_vector_trigger()
RETURNS TRIGGER AS $$
BEGIN
    NEW.search_vector :=
        setweight(to_tsvector('english', COALESCE(NEW.title, '')), 'A') ||
        setweight(to_tsvector('english', COALESCE(NEW.ai_summary, NEW.brief, '')), 'B') ||
        setweight(to_tsvector('english', extract_gong_transcript_text(NEW.transcript)), 'C');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Update trigger to fire on ai_summary changes
DROP TRIGGER IF EXISTS gong_calls_search_vector_update ON gong_calls;
CREATE TRIGGER gong_calls_search_vector_update
    BEFORE INSERT OR UPDATE OF title, brief, transcript, ai_summary
    ON gong_calls
    FOR EACH ROW
    EXECUTE FUNCTION gong_calls_search_vector_trigger();
