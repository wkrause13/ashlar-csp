-- Remove external_assignee column from tasks table
DROP INDEX IF EXISTS idx_tasks_external_assignee;
ALTER TABLE tasks DROP COLUMN IF EXISTS external_assignee;
