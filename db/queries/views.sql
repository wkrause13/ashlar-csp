-- name: ListViews :many
-- List all views for an entity type (only shared views by default)
SELECT * FROM views
WHERE entity_type = $1 AND is_private = FALSE
ORDER BY is_pinned DESC, name;

-- name: ListViewsForUser :many
-- List all views for an entity type including user's private views
SELECT * FROM views
WHERE entity_type = $1 AND (is_private = FALSE OR created_by_user_id = $2)
ORDER BY is_pinned DESC, name;

-- name: GetView :one
-- Get a view by ID
SELECT * FROM views
WHERE id = $1;

-- name: GetDefaultView :one
-- Get the default view for an entity type
SELECT * FROM views
WHERE entity_type = $1 AND is_default = TRUE
LIMIT 1;

-- name: CreateView :one
-- Create a new view with all fields
INSERT INTO views (
    entity_type, name, is_default, config, description, category_id,
    group_by, icon, color, is_pinned, is_private, created_by_user_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: UpdateView :one
-- Update a view's name and config
UPDATE views
SET name = $2, config = $3, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateViewFull :one
-- Update all view fields including privacy
UPDATE views
SET
    name = $2,
    config = $3,
    description = $4,
    category_id = $5,
    group_by = $6,
    icon = $7,
    color = $8,
    is_pinned = $9,
    is_private = $10,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateViewPrivacy :one
-- Update only the privacy status of a view
UPDATE views
SET is_private = $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteView :exec
-- Delete a view
DELETE FROM views
WHERE id = $1;

-- name: ClearDefaultView :exec
-- Clear the default flag for all views of an entity type
UPDATE views
SET is_default = FALSE
WHERE entity_type = $1 AND is_default = TRUE;

-- name: SetViewAsDefault :exec
-- Set a specific view as default
UPDATE views
SET is_default = TRUE
WHERE id = $1;

-- name: CountViews :one
-- Count views for an entity type
SELECT COUNT(*) FROM views
WHERE entity_type = $1;

-- name: MoveViewToCategory :exec
-- Update the category of a view
UPDATE views
SET category_id = $2, updated_at = NOW()
WHERE id = $1;

-- name: SetViewPinned :exec
-- Set or unset a view as pinned
UPDATE views
SET is_pinned = $2, updated_at = NOW()
WHERE id = $1;

-- ============================================
-- View Categories
-- ============================================

-- name: ListViewCategories :many
-- List all view categories for an entity type ordered by display_order
SELECT * FROM view_categories
WHERE entity_type = $1
ORDER BY display_order, name;

-- name: GetViewCategory :one
-- Get a view category by ID
SELECT * FROM view_categories
WHERE id = $1;

-- name: CreateViewCategory :one
-- Create a new view category
INSERT INTO view_categories (name, icon, color, display_order, entity_type)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateViewCategory :one
-- Update a view category
UPDATE view_categories
SET name = $2, icon = $3, color = $4, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateViewCategoryOrder :exec
-- Update the display order of a category
UPDATE view_categories
SET display_order = $2, updated_at = NOW()
WHERE id = $1;

-- name: BatchUpdateViewCategoryOrders :exec
-- Update the display order of multiple categories (called in a transaction)
UPDATE view_categories
SET display_order = $2, updated_at = NOW()
WHERE id = $1;

-- name: DeleteViewCategory :exec
-- Delete a view category
DELETE FROM view_categories
WHERE id = $1;

-- name: CountViewsInCategory :one
-- Count views in a category
SELECT COUNT(*) FROM views
WHERE category_id = $1;
