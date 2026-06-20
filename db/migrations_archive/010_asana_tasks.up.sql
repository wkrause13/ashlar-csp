-- Add Asana-specific columns to tasks table
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS asana_gid TEXT;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS local_last_modified TIMESTAMPTZ;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS priority TEXT;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS tags TEXT[];

-- Create index for Asana GID lookups
CREATE INDEX IF NOT EXISTS idx_tasks_asana_gid ON tasks(asana_gid);

-- Create index for finding locally modified tasks
CREATE INDEX IF NOT EXISTS idx_tasks_local_last_modified ON tasks(local_last_modified) WHERE local_last_modified IS NOT NULL;

-- Add trigger for local_last_modified (similar to companies table)
-- This trigger sets local_last_modified when a task is updated locally
CREATE OR REPLACE FUNCTION update_task_local_last_modified()
RETURNS TRIGGER AS $$
BEGIN
    -- Only set local_last_modified if sf_last_modified is not being updated
    -- This prevents the trigger from firing during sync from external sources
    IF (TG_OP = 'UPDATE' AND
        (OLD.sf_last_modified IS NOT DISTINCT FROM NEW.sf_last_modified) AND
        (OLD.action IS DISTINCT FROM NEW.action OR
         OLD.description IS DISTINCT FROM NEW.description OR
         OLD.status IS DISTINCT FROM NEW.status OR
         OLD.due_date IS DISTINCT FROM NEW.due_date OR
         OLD.priority IS DISTINCT FROM NEW.priority OR
         OLD.date_done IS DISTINCT FROM NEW.date_done OR
         OLD.company_id IS DISTINCT FROM NEW.company_id)) THEN
        NEW.local_last_modified = NOW();
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trigger_task_local_last_modified ON tasks;
CREATE TRIGGER trigger_task_local_last_modified
    BEFORE UPDATE ON tasks
    FOR EACH ROW
    EXECUTE FUNCTION update_task_local_last_modified();

-- Add sync cursor for Asana tasks
INSERT INTO sync_cursors (object_name, last_modified_cursor, records_synced)
VALUES ('AsanaTask', '1970-01-01T00:00:00Z', 0)
ON CONFLICT (object_name) DO NOTHING;
