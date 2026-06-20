-- name: UpsertGithubIssueComment :one
INSERT INTO github_issue_comments (
    github_issue_id, asana_gid, author_gid, author_name, text, html_text, created_at_asana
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

-- name: ListGithubIssueComments :many
SELECT * FROM github_issue_comments
WHERE github_issue_id = $1
ORDER BY created_at_asana ASC;

-- name: GetGithubIssueCommentByAsanaGID :one
SELECT * FROM github_issue_comments
WHERE asana_gid = $1
LIMIT 1;

-- name: DeleteGithubIssueComments :exec
DELETE FROM github_issue_comments
WHERE github_issue_id = $1;
