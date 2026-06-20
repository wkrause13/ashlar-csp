-- name: CreateArchitectureDocVersion :one
INSERT INTO architecture_doc_versions (
    architecture_doc_id, version_number, content, description, created_by_user_id
) VALUES (
    $1,
    COALESCE((SELECT MAX(version_number) FROM architecture_doc_versions WHERE architecture_doc_id = $1), 0) + 1,
    $2, $3, $4
)
RETURNING *;

-- name: ListArchitectureDocVersions :many
SELECT
    v.id,
    v.architecture_doc_id,
    v.version_number,
    v.description,
    v.created_at,
    v.created_by_user_id,
    u.name AS created_by_name
FROM architecture_doc_versions v
LEFT JOIN users u ON v.created_by_user_id = u.id
WHERE v.architecture_doc_id = $1
ORDER BY v.version_number DESC
LIMIT 200;

-- name: GetArchitectureDocVersion :one
SELECT
    v.*,
    u.name AS created_by_name
FROM architecture_doc_versions v
LEFT JOIN users u ON v.created_by_user_id = u.id
WHERE v.architecture_doc_id = $1 AND v.version_number = $2;

-- name: GetArchitectureDocIDByCompany :one
SELECT id FROM architecture_docs WHERE company_id = $1;

-- name: LockArchitectureDocForSnapshot :exec
SELECT id FROM architecture_docs WHERE id = $1 FOR UPDATE;
