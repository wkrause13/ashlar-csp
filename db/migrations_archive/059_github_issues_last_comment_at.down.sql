-- Revert last_comment_at column addition

DROP INDEX IF EXISTS idx_github_issues_last_comment_at;
ALTER TABLE github_issues DROP COLUMN IF EXISTS last_comment_at;
