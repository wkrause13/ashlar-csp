-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (
    user_id,
    token_hash,
    expires_at,
    last_used_at,
    user_agent,
    ip_address
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING *;

-- name: CreateRefreshTokenWithCreatedAt :one
-- Used for token rotation to preserve the original session start time
INSERT INTO refresh_tokens (
    user_id,
    token_hash,
    expires_at,
    last_used_at,
    user_agent,
    ip_address,
    created_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING *;

-- name: GetRefreshTokenByHash :one
SELECT rt.*, u.email, u.name, u.picture_url, u.role, u.tenant_id
FROM refresh_tokens rt
JOIN users u ON u.id = rt.user_id
WHERE rt.token_hash = $1
  AND rt.revoked_at IS NULL
  AND rt.expires_at > NOW()
  AND u.is_active = TRUE;

-- name: RevokeRefreshToken :exec
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE id = $1;

-- name: RevokeRefreshTokenByHash :exec
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE token_hash = $1;

-- name: UpdateRefreshTokenLastUsed :exec
UPDATE refresh_tokens
SET last_used_at = NOW()
WHERE id = $1;

-- name: RevokeUserRefreshTokens :exec
-- Revoke all refresh tokens for a user (for logout everywhere, future use)
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE user_id = $1 AND revoked_at IS NULL;

-- name: CleanupExpiredRefreshTokens :exec
-- Delete tokens that have been expired for more than 30 days
DELETE FROM refresh_tokens
WHERE expires_at < NOW() - INTERVAL '30 days';
