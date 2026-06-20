-- Create enum for index status
CREATE TYPE index_status AS ENUM (
    'pending',
    'creating',
    'ready',
    'error',
    'dropping'
);

-- Add index tracking columns to field_mappings
ALTER TABLE field_mappings ADD COLUMN IF NOT EXISTS index_status index_status NOT NULL DEFAULT 'pending';
ALTER TABLE field_mappings ADD COLUMN IF NOT EXISTS last_index_error TEXT;
ALTER TABLE field_mappings ADD COLUMN IF NOT EXISTS index_name TEXT;

-- Initialize status for existing platform fields (which aren't indexed this way yet)
-- For now, set all to ready if they were already searchable (though none were yet)
UPDATE field_mappings SET index_status = 'ready' WHERE is_searchable = TRUE;
UPDATE field_mappings SET index_status = 'pending' WHERE is_searchable = FALSE;
