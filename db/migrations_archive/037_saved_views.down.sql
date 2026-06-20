-- Drop new indexes
DROP INDEX IF EXISTS idx_views_is_private;
DROP INDEX IF EXISTS idx_views_created_by;
DROP INDEX IF EXISTS idx_views_category;

-- Remove new columns from views table
ALTER TABLE views
    DROP COLUMN IF EXISTS description,
    DROP COLUMN IF EXISTS category_id,
    DROP COLUMN IF EXISTS group_by,
    DROP COLUMN IF EXISTS icon,
    DROP COLUMN IF EXISTS color,
    DROP COLUMN IF EXISTS is_pinned,
    DROP COLUMN IF EXISTS is_private,
    DROP COLUMN IF EXISTS created_by_user_id;

-- Drop view_categories table
DROP TABLE IF EXISTS view_categories;




