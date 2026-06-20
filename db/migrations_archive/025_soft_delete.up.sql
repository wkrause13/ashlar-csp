-- Add soft delete support to main tables
-- This allows tracking records that have been deleted in Salesforce or other sources

-- Add deleted_at column to companies table
ALTER TABLE companies ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
ALTER TABLE companies ADD COLUMN IF NOT EXISTS sf_is_deleted BOOLEAN DEFAULT FALSE;

-- Add deleted_at column to end_users table
ALTER TABLE end_users ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
ALTER TABLE end_users ADD COLUMN IF NOT EXISTS sf_is_deleted BOOLEAN DEFAULT FALSE;

-- Add deleted_at column to opportunities table
ALTER TABLE opportunities ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
ALTER TABLE opportunities ADD COLUMN IF NOT EXISTS sf_is_deleted BOOLEAN DEFAULT FALSE;

-- Add deleted_at column to assets table
ALTER TABLE assets ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
ALTER TABLE assets ADD COLUMN IF NOT EXISTS sf_is_deleted BOOLEAN DEFAULT FALSE;

-- Add index for efficient filtering of non-deleted records
CREATE INDEX IF NOT EXISTS idx_companies_deleted_at ON companies(deleted_at) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_end_users_deleted_at ON end_users(deleted_at) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_opportunities_deleted_at ON opportunities(deleted_at) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_assets_deleted_at ON assets(deleted_at) WHERE deleted_at IS NULL;

-- Add trigger to update deleted_at when sf_is_deleted changes to true
CREATE OR REPLACE FUNCTION set_deleted_at_on_sf_delete()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.sf_is_deleted = TRUE AND (OLD.sf_is_deleted IS NULL OR OLD.sf_is_deleted = FALSE) THEN
        NEW.deleted_at = NOW();
    ELSIF NEW.sf_is_deleted = FALSE AND OLD.sf_is_deleted = TRUE THEN
        -- Handle undelete
        NEW.deleted_at = NULL;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER companies_set_deleted_at
    BEFORE UPDATE ON companies
    FOR EACH ROW
    EXECUTE FUNCTION set_deleted_at_on_sf_delete();

CREATE TRIGGER end_users_set_deleted_at
    BEFORE UPDATE ON end_users
    FOR EACH ROW
    EXECUTE FUNCTION set_deleted_at_on_sf_delete();

CREATE TRIGGER opportunities_set_deleted_at
    BEFORE UPDATE ON opportunities
    FOR EACH ROW
    EXECUTE FUNCTION set_deleted_at_on_sf_delete();

CREATE TRIGGER assets_set_deleted_at
    BEFORE UPDATE ON assets
    FOR EACH ROW
    EXECUTE FUNCTION set_deleted_at_on_sf_delete();
