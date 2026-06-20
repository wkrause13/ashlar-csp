-- name: CreateAPIKey :one
INSERT INTO api_keys (
    created_by_user_id,
    name,
    role,
    key_hash,
    encrypted_key,
    expires_at,
    user_agent,
    ip_address
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING *;

-- name: GetAPIKeyByHash :one
-- Returns the key's role (not user's role) for authorization
SELECT ak.*, u.email as creator_email, u.name as creator_name, u.picture_url
FROM api_keys ak
JOIN users u ON u.id = ak.created_by_user_id
WHERE ak.key_hash = $1
  AND ak.revoked_at IS NULL
  AND (ak.expires_at IS NULL OR ak.expires_at > NOW())
  AND u.is_active = TRUE;

-- name: GetAPIKeyByID :one
SELECT ak.*, u.email as creator_email, u.name as creator_name
FROM api_keys ak
JOIN users u ON u.id = ak.created_by_user_id
WHERE ak.id = $1;

-- name: ListAPIKeysByUser :many
-- List keys created by a specific user
SELECT ak.*, u.email as creator_email, u.name as creator_name
FROM api_keys ak
JOIN users u ON u.id = ak.created_by_user_id
WHERE ak.created_by_user_id = $1
  AND ak.revoked_at IS NULL
ORDER BY ak.created_at DESC;

-- name: ListAllAPIKeys :many
SELECT ak.*, u.email as creator_email, u.name as creator_name
FROM api_keys ak
JOIN users u ON u.id = ak.created_by_user_id
WHERE ak.revoked_at IS NULL
ORDER BY ak.created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountAPIKeys :one
SELECT COUNT(*) FROM api_keys WHERE revoked_at IS NULL;

-- name: CountAPIKeysByUser :one
SELECT COUNT(*) FROM api_keys WHERE created_by_user_id = $1 AND revoked_at IS NULL;

-- name: RevokeAPIKey :exec
UPDATE api_keys
SET revoked_at = NOW()
WHERE id = $1;

-- name: RevokeAPIKeyByUser :exec
-- Revoke a key only if owned by the specified user (for self-service)
UPDATE api_keys
SET revoked_at = NOW()
WHERE id = $1 AND created_by_user_id = $2;

-- name: UpdateAPIKeyLastUsed :exec
UPDATE api_keys
SET last_used_at = NOW(),
    user_agent = COALESCE($2, user_agent),
    ip_address = COALESCE($3, ip_address)
WHERE id = $1;

-- name: CleanupExpiredAPIKeys :exec
DELETE FROM api_keys
WHERE expires_at IS NOT NULL
  AND expires_at < NOW() - INTERVAL '90 days';
