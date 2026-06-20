-- Remove github_issue_comments table

DROP TRIGGER IF EXISTS update_github_issue_comments_updated_at ON github_issue_comments;
DROP TABLE IF EXISTS github_issue_comments;
