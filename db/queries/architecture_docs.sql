-- name: GetArchitectureDoc :one
SELECT
    ad.*,
    u.name as updated_by_name
FROM architecture_docs ad
LEFT JOIN users u ON ad.updated_by_user_id = u.id
WHERE ad.company_id = $1;

-- name: UpsertArchitectureDoc :one
INSERT INTO architecture_docs (company_id, content, updated_by_user_id, updated_at)
VALUES ($1, $2, $3, NOW())
ON CONFLICT (company_id)
DO UPDATE SET
    content = EXCLUDED.content,
    updated_by_user_id = EXCLUDED.updated_by_user_id,
    updated_at = NOW()
RETURNING *;

-- name: DeleteArchitectureDocChunks :exec
DELETE FROM interaction_chunks
WHERE source_type = 'architecture_doc'
AND company_id = $1;
