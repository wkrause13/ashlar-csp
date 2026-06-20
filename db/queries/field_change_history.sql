-- Field change history queries

-- Tracked fields operations

-- name: ListTrackedFields :many
SELECT * FROM tracked_fields
WHERE is_active = TRUE
ORDER BY entity_type, field_name;

-- name: GetTrackedField :one
SELECT * FROM tracked_fields
WHERE entity_type = $1 AND field_name = $2;

-- name: CreateTrackedField :one
INSERT INTO tracked_fields (
    entity_type, field_name, display_name, is_active, created_by_user_id
)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateTrackedField :one
UPDATE tracked_fields
SET display_name = $2,
    is_active = $3
WHERE id = $1
RETURNING *;

-- name: DeleteTrackedField :exec
DELETE FROM tracked_fields
WHERE id = $1;

-- name: IsFieldTracked :one
SELECT EXISTS(
    SELECT 1 FROM tracked_fields
    WHERE entity_type = $1 AND field_name = $2 AND is_active = TRUE
) AS is_tracked;

-- Field change history operations

-- name: GetFieldChangeHistory :many
SELECT * FROM field_change_history
WHERE entity_type = $1 AND entity_id = $2
ORDER BY changed_at DESC
LIMIT $3 OFFSET $4;

-- name: GetFieldChangeHistoryByField :many
SELECT * FROM field_change_history
WHERE entity_type = $1 AND entity_id = $2 AND field_name = $3
ORDER BY changed_at DESC
LIMIT $4 OFFSET $5;

-- name: GetLastFieldChange :one
SELECT * FROM field_change_history
WHERE entity_type = $1 AND entity_id = $2 AND field_name = $3
ORDER BY changed_at DESC
LIMIT 1;

-- name: RecordFieldChange :one
INSERT INTO field_change_history (
    entity_type, entity_id, field_name,
    old_value, new_value, changed_by_user_id, change_source
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetFieldValueDuration :one
-- Get how long a field has had its current value (in days)
SELECT EXTRACT(DAY FROM (NOW() - changed_at)) AS days_since_change
FROM field_change_history
WHERE entity_type = $1 AND entity_id = $2 AND field_name = $3
ORDER BY changed_at DESC
LIMIT 1;

-- name: GetRecentFieldChanges :many
-- Get recent changes across all entities for a specific field
SELECT * FROM field_change_history
WHERE entity_type = $1 AND field_name = $2
  AND changed_at > NOW() - ($3::text || ' hours')::interval
ORDER BY changed_at DESC;

-- name: GetFieldChangesToValue :many
-- Get entities where field changed to a specific value recently
SELECT DISTINCT ON (entity_id) * FROM field_change_history
WHERE entity_type = $1
  AND field_name = $2
  AND new_value = $3::jsonb
  AND changed_at > NOW() - ($4::text || ' hours')::interval
ORDER BY entity_id, changed_at DESC;

-- name: CountFieldChanges :one
SELECT COUNT(*) FROM field_change_history
WHERE entity_type = $1 AND entity_id = $2;

-- name: DeleteOldFieldChanges :exec
DELETE FROM field_change_history
WHERE changed_at < NOW() - ($1::text || ' days')::interval;
