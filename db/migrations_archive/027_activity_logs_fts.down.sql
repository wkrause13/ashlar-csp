-- Remove full-text search support from activity_logs

-- Drop trigger first
DROP TRIGGER IF EXISTS activity_logs_search_vector_update ON activity_logs;

-- Drop trigger function
DROP FUNCTION IF EXISTS activity_logs_search_vector_trigger();

-- Drop index
DROP INDEX IF EXISTS idx_activity_logs_search_vector;

-- Drop column
ALTER TABLE activity_logs DROP COLUMN IF EXISTS search_vector;
