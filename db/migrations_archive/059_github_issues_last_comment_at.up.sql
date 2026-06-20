-- Add last_comment_at column to github_issues to track the timestamp of the last actual comment
-- This is more meaningful for "Updated" display than asana_modified_at which updates on any change

ALTER TABLE github_issues ADD COLUMN IF NOT EXISTS last_comment_at TIMESTAMPTZ;

-- Index for sorting by last comment activity
CREATE INDEX IF NOT EXISTS idx_github_issues_last_comment_at ON github_issues(last_comment_at);

COMMENT ON COLUMN github_issues.last_comment_at IS 'Timestamp of the last comment/story on this issue from Asana, used for activity timeline sorting';
