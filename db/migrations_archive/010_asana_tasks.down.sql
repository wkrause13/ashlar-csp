-- Remove Asana-specific columns from tasks table
DROP TRIGGER IF EXISTS trigger_task_local_last_modified ON tasks;
DROP FUNCTION IF EXISTS update_task_local_last_modified();

DROP INDEX IF EXISTS idx_tasks_local_last_modified;
DROP INDEX IF EXISTS idx_tasks_asana_gid;

ALTER TABLE tasks DROP COLUMN IF EXISTS tags;
ALTER TABLE tasks DROP COLUMN IF EXISTS priority;
ALTER TABLE tasks DROP COLUMN IF EXISTS local_last_modified;
ALTER TABLE tasks DROP COLUMN IF EXISTS asana_gid;

-- Remove Asana sync cursor
DELETE FROM sync_cursors WHERE object_name = 'AsanaTask';
