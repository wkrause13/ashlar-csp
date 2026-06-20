-- Remove full-text search support for gong_calls table

DROP TRIGGER IF EXISTS gong_calls_search_vector_update ON gong_calls;
DROP FUNCTION IF EXISTS gong_calls_search_vector_trigger();
DROP INDEX IF EXISTS idx_gong_calls_search_vector;
ALTER TABLE gong_calls DROP COLUMN IF EXISTS search_vector;
DROP FUNCTION IF EXISTS extract_gong_transcript_text(JSONB);
