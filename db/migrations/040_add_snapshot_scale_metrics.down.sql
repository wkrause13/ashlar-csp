ALTER TABLE account_environments
    DROP COLUMN IF EXISTS service_count,
    DROP COLUMN IF EXISTS deployment_count,
    DROP COLUMN IF EXISTS namespace_count,
    DROP COLUMN IF EXISTS workspace_count;
