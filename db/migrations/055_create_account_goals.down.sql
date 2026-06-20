DROP TRIGGER IF EXISTS update_account_goals_updated_at ON account_goals;
DROP INDEX IF EXISTS idx_tasks_goal_id;
ALTER TABLE tasks DROP COLUMN IF EXISTS goal_id;
DROP INDEX IF EXISTS idx_account_goals_company_id;
DROP TABLE IF EXISTS account_goals;
