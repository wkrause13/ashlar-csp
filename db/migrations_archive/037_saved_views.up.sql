-- Create view_categories table for organizing saved views
CREATE TABLE view_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    icon TEXT DEFAULT 'folder',
    color TEXT,
    display_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_view_categories_order ON view_categories(display_order);

CREATE TRIGGER update_view_categories_updated_at
    BEFORE UPDATE ON view_categories
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Add new columns to views table for saved filters/views
ALTER TABLE views
    ADD COLUMN description TEXT,
    ADD COLUMN category_id UUID REFERENCES view_categories(id) ON DELETE SET NULL,
    ADD COLUMN group_by TEXT,  -- Field name to group by (e.g., "cse_owner")
    ADD COLUMN icon TEXT,
    ADD COLUMN color TEXT,
    ADD COLUMN is_pinned BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN is_private BOOLEAN NOT NULL DEFAULT FALSE,  -- For future private views support
    ADD COLUMN created_by_user_id UUID REFERENCES users(id) ON DELETE SET NULL;

CREATE INDEX idx_views_category ON views(category_id);
CREATE INDEX idx_views_created_by ON views(created_by_user_id);
CREATE INDEX idx_views_is_private ON views(is_private);




