-- Add github_issue column to tasks table to distinguish GitHub issues from regular Asana tasks
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS github_issue BOOLEAN DEFAULT FALSE;

-- Create index for efficient filtering of GitHub issues
CREATE INDEX IF NOT EXISTS idx_tasks_github_issue ON tasks(github_issue) WHERE github_issue = TRUE;

-- Create index for looking up GitHub issues by company
CREATE INDEX IF NOT EXISTS idx_tasks_github_issue_company ON tasks(company_id, github_issue) WHERE github_issue = TRUE;
