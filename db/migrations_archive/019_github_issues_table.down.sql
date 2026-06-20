-- Re-add github_issue column to tasks
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS github_issue BOOLEAN DEFAULT FALSE;

-- Migrate data back to tasks table
INSERT INTO tasks (
    source,
    source_id,
    asana_gid,
    action,
    description,
    status,
    due_date,
    date_done,
    asana_created_date,
    asana_last_modified,
    owner_source_id,
    company_id,
    tags,
    raw,
    github_issue,
    created_at,
    updated_at
)
SELECT
    'asana',
    asana_gid,
    asana_gid,
    name,
    notes,
    CASE WHEN completed THEN 'completed' ELSE 'pending' END,
    due_on,
    completed_at,
    asana_created_at,
    asana_modified_at,
    assignee_name,
    company_id,
    tags,
    raw,
    TRUE,
    created_at,
    updated_at
FROM github_issues
ON CONFLICT (source, source_id) DO NOTHING;

-- Drop github_issues table
DROP TABLE IF EXISTS github_issues;
