-- name: UpsertUser :one
-- Upsert user by email (for SSO login)
-- Email is normalized to lowercase for case-insensitive matching
INSERT INTO users (
    email,
    name,
    first_name,
    last_name,
    picture_url,
    last_login_at,
    source,
    source_id
) VALUES (
    LOWER(sqlc.arg(email)), sqlc.arg(name), sqlc.arg(first_name), sqlc.arg(last_name), sqlc.arg(picture_url), sqlc.arg(last_login_at), 'sso', LOWER(sqlc.arg(email))
)
ON CONFLICT (email) DO UPDATE SET
    name = COALESCE(EXCLUDED.name, users.name),
    first_name = COALESCE(EXCLUDED.first_name, users.first_name),
    last_name = COALESCE(EXCLUDED.last_name, users.last_name),
    picture_url = COALESCE(EXCLUDED.picture_url, users.picture_url),
    last_login_at = EXCLUDED.last_login_at,
    updated_at = NOW()
RETURNING *;

-- name: UpsertUserFromSalesforce :one
-- Upsert user from Salesforce sync
-- Email is normalized to lowercase for case-insensitive matching
INSERT INTO users (
    source,
    source_id,
    email,
    name,
    first_name,
    last_name,
    title,
    department,
    is_active,
    sf_last_modified
) VALUES (
    'salesforce', sqlc.arg(source_id), LOWER(sqlc.arg(email)), sqlc.arg(name), sqlc.arg(first_name), sqlc.arg(last_name), sqlc.arg(title), sqlc.arg(department), sqlc.arg(is_active), sqlc.arg(sf_last_modified)
)
ON CONFLICT (email) DO UPDATE SET
    source = CASE WHEN users.source_id IS NULL THEN 'salesforce' ELSE users.source END,
    source_id = COALESCE(EXCLUDED.source_id, users.source_id),
    name = COALESCE(EXCLUDED.name, users.name),
    first_name = COALESCE(EXCLUDED.first_name, users.first_name),
    last_name = COALESCE(EXCLUDED.last_name, users.last_name),
    title = COALESCE(EXCLUDED.title, users.title),
    department = COALESCE(EXCLUDED.department, users.department),
    is_active = EXCLUDED.is_active,
    sf_last_modified = EXCLUDED.sf_last_modified,
    updated_at = NOW()
RETURNING *;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1;

-- name: GetUserIDByEmail :one
SELECT id FROM users WHERE email = $1 LIMIT 1;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: GetUserBySourceID :one
SELECT * FROM users WHERE source = $1 AND source_id = $2;

-- name: ListUsers :many
SELECT * FROM users
WHERE is_active = TRUE
ORDER BY name ASC
LIMIT $1 OFFSET $2;

-- name: CountUsers :one
SELECT COUNT(*) FROM users WHERE is_active = TRUE;

-- name: UpdateUserLastLogin :exec
UPDATE users
SET last_login_at = $2, updated_at = NOW()
WHERE email = $1;

-- name: UpdateUserRole :one
UPDATE users
SET role = $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: CountAdmins :one
SELECT COUNT(*) FROM users WHERE role = 'admin' AND is_active = TRUE;

-- name: ListAllUsers :many
SELECT * FROM users
WHERE is_active = TRUE
ORDER BY
    CASE WHEN role = 'admin' THEN 0 ELSE 1 END,
    name ASC;

-- name: DeleteUser :exec
-- Soft-delete a user by setting is_active to FALSE
UPDATE users
SET is_active = FALSE, updated_at = NOW()
WHERE id = $1;
