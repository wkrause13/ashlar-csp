-- Remove transcript column from gong_calls table
DROP INDEX IF EXISTS idx_gong_calls_transcript;
ALTER TABLE gong_calls DROP COLUMN IF EXISTS transcript;
