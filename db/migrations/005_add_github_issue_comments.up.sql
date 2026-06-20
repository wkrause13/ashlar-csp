-- Add github_issue_comments table for storing Asana comments on GitHub issues
-- Mirrors task_comments pattern

CREATE TABLE github_issue_comments (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    github_issue_id uuid NOT NULL,
    asana_gid text NOT NULL,
    author_gid text,
    author_name text,
    text text,
    html_text text,
    created_at_asana timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

-- Primary key
ALTER TABLE github_issue_comments ADD CONSTRAINT github_issue_comments_pkey PRIMARY KEY (id);

-- Unique constraint on asana_gid
ALTER TABLE github_issue_comments ADD CONSTRAINT github_issue_comments_asana_unique UNIQUE (asana_gid);

-- Foreign key to github_issues
ALTER TABLE github_issue_comments ADD CONSTRAINT github_issue_comments_github_issue_id_fkey
    FOREIGN KEY (github_issue_id) REFERENCES github_issues(id) ON DELETE CASCADE;

-- Indexes
CREATE INDEX idx_github_issue_comments_github_issue_id ON github_issue_comments USING btree (github_issue_id);
CREATE INDEX idx_github_issue_comments_asana_gid ON github_issue_comments USING btree (asana_gid);
CREATE INDEX idx_github_issue_comments_created_at ON github_issue_comments USING btree (created_at_asana);

-- Update trigger for updated_at
CREATE TRIGGER update_github_issue_comments_updated_at
    BEFORE UPDATE ON github_issue_comments
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
