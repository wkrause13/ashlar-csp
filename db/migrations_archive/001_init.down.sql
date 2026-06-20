-- Drop triggers
DROP TRIGGER IF EXISTS update_tasks_updated_at ON tasks;
DROP TRIGGER IF EXISTS update_assets_updated_at ON assets;
DROP TRIGGER IF EXISTS update_opportunities_updated_at ON opportunities;
DROP TRIGGER IF EXISTS update_end_users_updated_at ON end_users;
DROP TRIGGER IF EXISTS update_companies_updated_at ON companies;
DROP TRIGGER IF EXISTS update_sync_cursors_updated_at ON sync_cursors;

-- Drop function
DROP FUNCTION IF EXISTS update_updated_at_column();

-- Drop tables in reverse order (respecting foreign keys)
DROP TABLE IF EXISTS tasks;
DROP TABLE IF EXISTS assets;
DROP TABLE IF EXISTS opportunities;
DROP TABLE IF EXISTS end_users;
DROP TABLE IF EXISTS companies;
DROP TABLE IF EXISTS sync_cursors;

-- Drop extension
DROP EXTENSION IF EXISTS pgcrypto;
