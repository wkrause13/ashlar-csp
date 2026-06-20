-- Add transcript column to gong_calls table
ALTER TABLE gong_calls ADD COLUMN IF NOT EXISTS transcript JSONB;

-- Add index for searching transcripts (optional, for full-text search later)
CREATE INDEX IF NOT EXISTS idx_gong_calls_transcript ON gong_calls USING gin (transcript);
