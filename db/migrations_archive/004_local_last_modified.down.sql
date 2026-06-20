DROP TRIGGER IF EXISTS set_local_last_modified ON companies;
DROP FUNCTION IF EXISTS update_local_last_modified();
DROP INDEX IF EXISTS idx_companies_local_last_modified;
ALTER TABLE companies DROP COLUMN IF EXISTS local_last_modified;
