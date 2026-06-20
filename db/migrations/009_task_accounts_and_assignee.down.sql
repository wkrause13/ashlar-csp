-- Rollback: Remove multi-account support and assignee_id

-- Remove assignee_id column from tasks
ALTER TABLE tasks DROP COLUMN IF EXISTS assignee_id;

-- Drop the junction table
DROP TABLE IF EXISTS task_accounts;
