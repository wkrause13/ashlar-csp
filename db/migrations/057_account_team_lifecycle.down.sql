DROP INDEX IF EXISTS idx_account_teams_company_active;

ALTER TABLE account_teams
    DROP COLUMN IF EXISTS archived_at,
    DROP COLUMN IF EXISTS last_reviewed_at;
