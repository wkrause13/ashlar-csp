-- Add external_assignee column to tasks table
-- This stores the name of the external (customer) assignee for a task
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS external_assignee TEXT;

-- Add index for filtering by external assignee
CREATE INDEX IF NOT EXISTS idx_tasks_external_assignee ON tasks(external_assignee) WHERE external_assignee IS NOT NULL;
