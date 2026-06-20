CREATE TABLE IF NOT EXISTS account_goals (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    title text NOT NULL,
    description text,
    status text NOT NULL DEFAULT 'on_track'
        CHECK (status IN ('on_track', 'at_risk', 'off_track', 'complete')),
    owner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    start_date date,
    target_date date,
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_account_goals_company_id ON account_goals(company_id);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_trigger
        WHERE tgname = 'update_account_goals_updated_at'
          AND tgrelid = 'account_goals'::regclass
    ) THEN
        CREATE TRIGGER update_account_goals_updated_at
            BEFORE UPDATE ON account_goals
            FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
    END IF;
END $$;

ALTER TABLE tasks
    ADD COLUMN IF NOT EXISTS goal_id uuid REFERENCES account_goals(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_tasks_goal_id ON tasks(goal_id);
