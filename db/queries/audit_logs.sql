-- name: CreateAuditLog :one
-- Create a new audit log entry
INSERT INTO audit_logs (
    user_email,
    user_name,
    action,
    resource_type,
    resource_id,
    resource_name,
    details,
    ip_address,
    user_agent
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: ListAuditLogs :many
-- List audit logs with pagination, ordered by most recent first
SELECT * FROM audit_logs
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: ListAuditLogsByUser :many
-- List audit logs for a specific user with pagination
SELECT * FROM audit_logs
WHERE user_email = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: ListAuditLogsByResourceType :many
-- List audit logs for a specific resource type with pagination
SELECT * FROM audit_logs
WHERE resource_type = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: ListAuditLogsByResource :many
-- List audit logs for a specific resource with pagination
SELECT * FROM audit_logs
WHERE resource_type = $1 AND resource_id = $2
ORDER BY created_at DESC
LIMIT $3 OFFSET $4;

-- name: ListAuditLogsByAction :many
-- List audit logs for a specific action with pagination
SELECT * FROM audit_logs
WHERE action = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountAuditLogs :one
-- Count total audit logs
SELECT COUNT(*) FROM audit_logs;

-- name: CountAuditLogsByUser :one
-- Count audit logs for a specific user
SELECT COUNT(*) FROM audit_logs
WHERE user_email = $1;

-- name: ListAuditLogsFiltered :many
-- List audit logs with flexible filtering (all filters optional via COALESCE)
SELECT * FROM audit_logs
WHERE (sqlc.narg('user_email')::text IS NULL OR user_email ILIKE '%' || sqlc.narg('user_email')::text || '%')
  AND (sqlc.narg('action')::text IS NULL OR action = sqlc.narg('action')::text)
  AND (sqlc.narg('resource_type')::text IS NULL OR resource_type = sqlc.narg('resource_type')::text)
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR created_at >= sqlc.narg('start_date')::timestamptz)
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR created_at <= sqlc.narg('end_date')::timestamptz)
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountAuditLogsFiltered :one
-- Count audit logs with flexible filtering
SELECT COUNT(*) FROM audit_logs
WHERE (sqlc.narg('user_email')::text IS NULL OR user_email ILIKE '%' || sqlc.narg('user_email')::text || '%')
  AND (sqlc.narg('action')::text IS NULL OR action = sqlc.narg('action')::text)
  AND (sqlc.narg('resource_type')::text IS NULL OR resource_type = sqlc.narg('resource_type')::text)
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR created_at >= sqlc.narg('start_date')::timestamptz)
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR created_at <= sqlc.narg('end_date')::timestamptz);
