-- Agent attribution markers: NULL = direct human action; otherwise a short
-- identifier like 'ai_chat' or 'mcp'. Kept open (no enum) so future agents
-- (e.g. background auto-attribution) can set their own marker.

ALTER TABLE account_goals
    ADD COLUMN IF NOT EXISTS created_by_agent TEXT,
    ADD COLUMN IF NOT EXISTS last_edited_by_agent TEXT;

ALTER TABLE goal_activity_links
    ADD COLUMN IF NOT EXISTS created_by_agent TEXT,
    ADD COLUMN IF NOT EXISTS last_edited_by_agent TEXT;

ALTER TABLE activity_logs
    ADD COLUMN IF NOT EXISTS created_by_agent TEXT,
    ADD COLUMN IF NOT EXISTS last_edited_by_agent TEXT;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'account_goals_created_by_agent_len') THEN
        ALTER TABLE account_goals ADD CONSTRAINT account_goals_created_by_agent_len
            CHECK (created_by_agent IS NULL OR length(created_by_agent) <= 64);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'account_goals_last_edited_by_agent_len') THEN
        ALTER TABLE account_goals ADD CONSTRAINT account_goals_last_edited_by_agent_len
            CHECK (last_edited_by_agent IS NULL OR length(last_edited_by_agent) <= 64);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'goal_activity_links_created_by_agent_len') THEN
        ALTER TABLE goal_activity_links ADD CONSTRAINT goal_activity_links_created_by_agent_len
            CHECK (created_by_agent IS NULL OR length(created_by_agent) <= 64);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'goal_activity_links_last_edited_by_agent_len') THEN
        ALTER TABLE goal_activity_links ADD CONSTRAINT goal_activity_links_last_edited_by_agent_len
            CHECK (last_edited_by_agent IS NULL OR length(last_edited_by_agent) <= 64);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'activity_logs_created_by_agent_len') THEN
        ALTER TABLE activity_logs ADD CONSTRAINT activity_logs_created_by_agent_len
            CHECK (created_by_agent IS NULL OR length(created_by_agent) <= 64);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'activity_logs_last_edited_by_agent_len') THEN
        ALTER TABLE activity_logs ADD CONSTRAINT activity_logs_last_edited_by_agent_len
            CHECK (last_edited_by_agent IS NULL OR length(last_edited_by_agent) <= 64);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_account_goals_created_by_agent
    ON account_goals(created_by_agent) WHERE created_by_agent IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_goal_activity_links_created_by_agent
    ON goal_activity_links(created_by_agent) WHERE created_by_agent IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_activity_logs_created_by_agent
    ON activity_logs(created_by_agent) WHERE created_by_agent IS NOT NULL;
