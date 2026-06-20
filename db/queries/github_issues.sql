-- name: UpsertGithubIssue :one
INSERT INTO github_issues (
    asana_gid,
    asana_project_id,
    name,
    notes,
    completed,
    completed_at,
    due_on,
    asana_created_at,
    asana_modified_at,
    last_comment_at,
    assignee_gid,
    assignee_name,
    company_id,
    company_name,
    tags,
    custom_fields,
    raw
)
VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17
)
ON CONFLICT (asana_gid)
DO UPDATE SET
    asana_project_id = EXCLUDED.asana_project_id,
    name = EXCLUDED.name,
    notes = EXCLUDED.notes,
    completed = EXCLUDED.completed,
    completed_at = EXCLUDED.completed_at,
    due_on = EXCLUDED.due_on,
    asana_created_at = EXCLUDED.asana_created_at,
    asana_modified_at = EXCLUDED.asana_modified_at,
    last_comment_at = EXCLUDED.last_comment_at,
    assignee_gid = EXCLUDED.assignee_gid,
    assignee_name = EXCLUDED.assignee_name,
    company_id = EXCLUDED.company_id,
    company_name = EXCLUDED.company_name,
    tags = EXCLUDED.tags,
    custom_fields = EXCLUDED.custom_fields,
    raw = EXCLUDED.raw
RETURNING *;

-- name: GetGithubIssueByAsanaGID :one
SELECT * FROM github_issues
WHERE asana_gid = $1
LIMIT 1;

-- name: GetGithubIssueByID :one
SELECT * FROM github_issues
WHERE id = $1
LIMIT 1;

-- name: ListGithubIssuesByCompanyID :many
SELECT * FROM github_issues
WHERE company_id = $1
ORDER BY
    CASE WHEN completed THEN 1 ELSE 0 END,
    due_on ASC NULLS LAST,
    asana_created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountGithubIssuesByCompanyID :one
SELECT COUNT(*) FROM github_issues
WHERE company_id = $1;

-- name: CountGithubIssues :one
SELECT COUNT(*) FROM github_issues;

-- name: ListOpenGithubIssuesByCompanyID :many
SELECT * FROM github_issues
WHERE company_id = $1 AND completed = FALSE
ORDER BY
    due_on ASC NULLS LAST,
    asana_created_at DESC
LIMIT $2 OFFSET $3;

-- name: DeleteGithubIssue :exec
DELETE FROM github_issues
WHERE asana_gid = $1;
