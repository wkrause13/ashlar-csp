-- Remove task comments table
DROP TRIGGER IF EXISTS update_task_comments_updated_at ON task_comments;
DROP INDEX IF EXISTS idx_task_comments_created_at;
DROP INDEX IF EXISTS idx_task_comments_asana_gid;
DROP INDEX IF EXISTS idx_task_comments_task_id;
DROP TABLE IF EXISTS task_comments;
