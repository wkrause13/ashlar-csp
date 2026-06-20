ALTER TABLE goal_activity_links
    ADD COLUMN IF NOT EXISTS rationale TEXT,
    ADD COLUMN IF NOT EXISTS evidence_strength TEXT NOT NULL DEFAULT 'medium',
    ADD COLUMN IF NOT EXISTS created_by_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'goal_activity_links_evidence_strength_check'
          AND conrelid = 'goal_activity_links'::regclass
    ) THEN
        ALTER TABLE goal_activity_links
            ADD CONSTRAINT goal_activity_links_evidence_strength_check
            CHECK (evidence_strength IN ('low', 'medium', 'high'));
    END IF;

    IF NOT EXISTS (
        SELECT 1
        FROM pg_trigger
        WHERE tgname = 'update_goal_activity_links_updated_at'
          AND tgrelid = 'goal_activity_links'::regclass
    ) THEN
        CREATE TRIGGER update_goal_activity_links_updated_at
            BEFORE UPDATE ON goal_activity_links
            FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
    END IF;
END $$;
