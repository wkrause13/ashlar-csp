-- name: UpsertTaskComment :one
INSERT INTO task_comments (
    task_id, asana_gid, author_gid, author_name, text, html_text, created_at_asana
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (asana_gid)
DO UPDATE SET
    author_gid = EXCLUDED.author_gid,
    author_name = EXCLUDED.author_name,
    text = EXCLUDED.text,
    html_text = EXCLUDED.html_text,
    created_at_asana = EXCLUDED.created_at_asana
RETURNING *;

-- name: ListTaskComments :many
SELECT * FROM task_comments
WHERE task_id = $1
ORDER BY created_at_asana ASC;

-- name: GetTaskCommentByAsanaGID :one
SELECT * FROM task_comments
WHERE asana_gid = $1
LIMIT 1;

-- name: DeleteTaskComments :exec
DELETE FROM task_comments
WHERE task_id = $1;

-- name: CreateTaskComment :one
-- Creates a new task comment (used for locally-created comments)
-- asana_gid can be 'local-{uuid}' for comments pending sync, then updated after Asana sync
INSERT INTO task_comments (
    task_id, asana_gid, author_gid, author_name, text, html_text, created_at_asana
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: UpdateTaskCommentAsanaGID :exec
-- Updates a local comment with its Asana GID after sync
UPDATE task_comments
SET asana_gid = $2
WHERE id = $1;
