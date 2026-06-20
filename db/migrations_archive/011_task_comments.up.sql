-- Task comments table for storing Asana task comments
CREATE TABLE task_comments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    asana_gid TEXT NOT NULL,
    author_gid TEXT,
    author_name TEXT,
    text TEXT,
    html_text TEXT,
    created_at_asana TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT task_comments_asana_unique UNIQUE (asana_gid)
);

CREATE INDEX idx_task_comments_task_id ON task_comments(task_id);
CREATE INDEX idx_task_comments_asana_gid ON task_comments(asana_gid);
CREATE INDEX idx_task_comments_created_at ON task_comments(created_at_asana);

-- Trigger for updated_at
CREATE TRIGGER update_task_comments_updated_at
    BEFORE UPDATE ON task_comments
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
