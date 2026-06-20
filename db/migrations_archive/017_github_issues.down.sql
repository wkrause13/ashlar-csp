-- Remove GitHub issues indexes and column
DROP INDEX IF EXISTS idx_tasks_github_issue_company;
DROP INDEX IF EXISTS idx_tasks_github_issue;
ALTER TABLE tasks DROP COLUMN IF EXISTS github_issue;
