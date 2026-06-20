-- Drop Gong calls table and related objects
DROP TRIGGER IF EXISTS trigger_gong_calls_updated_at ON gong_calls;
DROP FUNCTION IF EXISTS update_gong_calls_updated_at();
DROP TABLE IF EXISTS gong_calls;

-- Remove sync cursor
DELETE FROM sync_cursors WHERE object_name = 'GongCall';
