-- name: GetFieldMappings :many
-- Get all field mappings for an object
SELECT * FROM field_mappings
WHERE object_name = $1
ORDER BY sf_field_name;

-- name: GetFieldMappingsByDirection :many
-- Get field mappings for an object filtered by sync direction
SELECT * FROM field_mappings
WHERE object_name = $1 AND direction = $2
ORDER BY sf_field_name;

-- name: GetReceiveFields :many
-- Get fields that should be received from Salesforce (receive or bidirectional)
SELECT * FROM field_mappings
WHERE object_name = $1 AND direction IN ('receive', 'bidirectional')
ORDER BY sf_field_name;

-- name: GetSendFields :many
-- Get fields that should be sent to Salesforce (send or bidirectional)
SELECT * FROM field_mappings
WHERE object_name = $1 AND direction IN ('send', 'bidirectional')
ORDER BY sf_field_name;

-- name: GetFieldMapping :one
-- Get a specific field mapping
-- NULLS NOT DISTINCT handles the case where customer_id is NULL
SELECT * FROM field_mappings
WHERE (customer_id = $1 OR (customer_id IS NULL AND $1 IS NULL))
  AND object_name = $2 
  AND sf_field_name = $3;

-- name: GetFieldMappingByID :one
-- Get a field mapping by its ID
SELECT * FROM field_mappings
WHERE id = $1;

-- name: GetFieldMappingByLocalName :one
-- Get a specific field mapping by its local name
SELECT * FROM field_mappings
WHERE (customer_id = $1 OR (customer_id IS NULL AND $1 IS NULL))
  AND object_name = $2 
  AND local_field_name = $3;

-- name: GetEffectiveFieldMappings :many
-- Get field mappings for an object and customer
SELECT *
FROM field_mappings
WHERE customer_id = $1
  AND object_name = $2
  AND is_active = TRUE
ORDER BY sf_field_name;

-- name: UpsertFieldMapping :one
-- Create or update a field mapping
INSERT INTO field_mappings (
    customer_id,
    object_name,
    sf_field_name,
    local_field_name,
    direction,
    sf_field_type,
    local_field_type,
    is_required,
    is_updateable,
    is_custom,
    is_active,
    is_searchable,
    created_by,
    updated_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
ON CONFLICT (customer_id, object_name, sf_field_name)
DO UPDATE SET
    local_field_name = EXCLUDED.local_field_name,
    direction = EXCLUDED.direction,
    sf_field_type = EXCLUDED.sf_field_type,
    local_field_type = EXCLUDED.local_field_type,
    is_required = EXCLUDED.is_required,
    is_updateable = EXCLUDED.is_updateable,
    is_custom = EXCLUDED.is_custom,
    is_active = EXCLUDED.is_active,
    is_searchable = EXCLUDED.is_searchable,
    updated_by = EXCLUDED.updated_by,
    updated_at = NOW()
RETURNING *;

-- name: UpdateFieldDirection :one
-- Update sync direction for a specific field
UPDATE field_mappings
SET direction = $3, updated_at = NOW()
WHERE object_name = $1 AND sf_field_name = $2
RETURNING *;

-- name: UpdateFieldDescription :one
-- Update description for a specific field
UPDATE field_mappings
SET description = $3, updated_at = NOW()
WHERE object_name = $1 AND sf_field_name = $2
RETURNING *;

-- name: DeleteFieldMapping :exec
-- Delete a field mapping
DELETE FROM field_mappings
WHERE id = $1;

-- name: ListObjectsWithMappings :many
-- List all objects that have field mappings configured
SELECT DISTINCT object_name FROM field_mappings
ORDER BY object_name;

-- name: CountFieldsByDirection :many
-- Count fields by direction for an object
SELECT direction, COUNT(*) as count
FROM field_mappings
WHERE object_name = $1
GROUP BY direction
ORDER BY direction;

-- name: CountCustomFieldMappings :one
-- Count user-defined field mappings for a specific customer and object
SELECT COUNT(*) FROM field_mappings
WHERE customer_id = $1
  AND object_name = $2
  AND is_custom = TRUE
  AND is_active = TRUE;

-- name: GetMappingsPendingIndexAction :many
-- Get mappings that need an index action (creation or deletion)
SELECT * FROM field_mappings
WHERE (is_searchable = TRUE AND index_status IN ('pending', 'error'))
   OR (is_searchable = FALSE AND index_status = 'ready');

-- name: UpdateIndexStatus :one
-- Update the index status for a mapping
UPDATE field_mappings
SET index_status = $2,
    index_name = $3,
    last_index_error = $4,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: GetLatestMappingUpdateForObject :one
-- Get the most recent update time for receive/bidirectional mappings for an object
-- Used by sync engine to detect when new mappings are added and force a full re-sync
SELECT MAX(GREATEST(updated_at, created_at))::timestamptz as latest_update
FROM field_mappings
WHERE object_name = $1
  AND direction IN ('receive', 'bidirectional')
  AND is_active = TRUE;
