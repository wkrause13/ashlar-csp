-- Remove AI summary columns from gong_calls

DROP INDEX IF EXISTS idx_gong_calls_needs_ai_summary;
ALTER TABLE gong_calls DROP COLUMN IF EXISTS ai_summary_generated_at;
ALTER TABLE gong_calls DROP COLUMN IF EXISTS ai_summary;
