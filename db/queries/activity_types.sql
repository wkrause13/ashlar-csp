-- name: ListActivityTypes :many
SELECT id, name, description, default_content, custom_fields, is_active,
       created_at, updated_at, icon, color, system_type
FROM activity_types
WHERE is_active = TRUE
ORDER BY name ASC;

-- name: GetActivityType :one
SELECT id, name, description, default_content, custom_fields, is_active,
       created_at, updated_at, icon, color, system_type
FROM activity_types
WHERE id = $1;

-- name: CreateActivityType :one
INSERT INTO activity_types (
    name,
    description,
    default_content,
    custom_fields,
    icon,
    color,
    system_type
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING *;

-- name: UpdateActivityType :one
UPDATE activity_types SET
    name = $2,
    description = $3,
    default_content = $4,
    custom_fields = $5,
    icon = $6,
    color = $7,
    updated_at = NOW()
WHERE id = $1
  AND system_type IS NULL
RETURNING *;

-- name: DeleteActivityType :exec
UPDATE activity_types SET
    is_active = FALSE,
    updated_at = NOW()
WHERE id = $1
  AND system_type IS NULL;
