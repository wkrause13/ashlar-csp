-- Remove soft delete support

-- Drop triggers
DROP TRIGGER IF EXISTS companies_set_deleted_at ON companies;
DROP TRIGGER IF EXISTS end_users_set_deleted_at ON end_users;
DROP TRIGGER IF EXISTS opportunities_set_deleted_at ON opportunities;
DROP TRIGGER IF EXISTS assets_set_deleted_at ON assets;

-- Drop function
DROP FUNCTION IF EXISTS set_deleted_at_on_sf_delete();

-- Drop indexes
DROP INDEX IF EXISTS idx_companies_deleted_at;
DROP INDEX IF EXISTS idx_end_users_deleted_at;
DROP INDEX IF EXISTS idx_opportunities_deleted_at;
DROP INDEX IF EXISTS idx_assets_deleted_at;

-- Drop columns
ALTER TABLE companies DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE companies DROP COLUMN IF EXISTS sf_is_deleted;

ALTER TABLE end_users DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE end_users DROP COLUMN IF EXISTS sf_is_deleted;

ALTER TABLE opportunities DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE opportunities DROP COLUMN IF EXISTS sf_is_deleted;

ALTER TABLE assets DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE assets DROP COLUMN IF EXISTS sf_is_deleted;
