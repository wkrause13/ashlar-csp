-- name: CreateEnvironmentVersion :one
INSERT INTO account_environment_versions (
    environment_id, version_number, snapshot, description, created_by_user_id
) VALUES (
    $1,
    COALESCE((SELECT MAX(version_number) FROM account_environment_versions WHERE environment_id = $1), 0) + 1,
    $2, $3, $4
)
RETURNING *;

-- name: ListEnvironmentVersions :many
SELECT
    v.id,
    v.environment_id,
    v.version_number,
    v.description,
    v.created_at,
    v.created_by_user_id,
    u.name AS created_by_name
FROM account_environment_versions v
LEFT JOIN users u ON v.created_by_user_id = u.id
WHERE v.environment_id = $1
ORDER BY v.version_number DESC
LIMIT 200;

-- name: GetEnvironmentVersion :one
SELECT
    v.*,
    u.name AS created_by_name
FROM account_environment_versions v
LEFT JOIN users u ON v.created_by_user_id = u.id
WHERE v.environment_id = $1 AND v.version_number = $2;

-- name: LockEnvironmentForSnapshot :exec
SELECT id FROM account_environments WHERE id = $1 FOR UPDATE;
