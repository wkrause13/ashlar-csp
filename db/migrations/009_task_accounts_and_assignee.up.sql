-- Migration: Add multi-account support and assignee_id to tasks
-- This creates a junction table for task-account associations
-- and adds a proper foreign key for internal user assignees

-- Junction table for multi-account support (tasks can have 0, 1, or many accounts)
CREATE TABLE task_accounts (
    task_id uuid NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    created_at timestamptz DEFAULT now(),
    PRIMARY KEY (task_id, company_id)
);

-- Index for efficient lookups by company
CREATE INDEX idx_task_accounts_company ON task_accounts(company_id);

-- Add assignee_id foreign key to tasks (nullable, references internal users)
ALTER TABLE tasks ADD COLUMN assignee_id uuid REFERENCES users(id) ON DELETE SET NULL;

-- Migrate existing company_id data to junction table
-- This preserves existing single-account associations
INSERT INTO task_accounts (task_id, company_id)
SELECT id, company_id FROM tasks WHERE company_id IS NOT NULL;

-- Note: We keep the original company_id column for backward compatibility
-- It can be deprecated in a future migration once all code uses task_accounts
