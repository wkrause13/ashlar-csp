DROP INDEX IF EXISTS idx_activity_logs_created_by_agent;
DROP INDEX IF EXISTS idx_goal_activity_links_created_by_agent;
DROP INDEX IF EXISTS idx_account_goals_created_by_agent;

ALTER TABLE activity_logs
    DROP CONSTRAINT IF EXISTS activity_logs_last_edited_by_agent_len,
    DROP CONSTRAINT IF EXISTS activity_logs_created_by_agent_len,
    DROP COLUMN IF EXISTS last_edited_by_agent,
    DROP COLUMN IF EXISTS created_by_agent;

ALTER TABLE goal_activity_links
    DROP CONSTRAINT IF EXISTS goal_activity_links_last_edited_by_agent_len,
    DROP CONSTRAINT IF EXISTS goal_activity_links_created_by_agent_len,
    DROP COLUMN IF EXISTS last_edited_by_agent,
    DROP COLUMN IF EXISTS created_by_agent;

ALTER TABLE account_goals
    DROP CONSTRAINT IF EXISTS account_goals_last_edited_by_agent_len,
    DROP CONSTRAINT IF EXISTS account_goals_created_by_agent_len,
    DROP COLUMN IF EXISTS last_edited_by_agent,
    DROP COLUMN IF EXISTS created_by_agent;
