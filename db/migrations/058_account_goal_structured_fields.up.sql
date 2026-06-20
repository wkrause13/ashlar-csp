ALTER TABLE account_goals
    ADD COLUMN IF NOT EXISTS goal_statement TEXT,
    ADD COLUMN IF NOT EXISTS why_this_matters TEXT,
    ADD COLUMN IF NOT EXISTS evidence_summary TEXT,
    ADD COLUMN IF NOT EXISTS success_indicators JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS evidence_strength TEXT NOT NULL DEFAULT 'medium';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'account_goals_success_indicators_array_check'
          AND conrelid = 'account_goals'::regclass
    ) THEN
        ALTER TABLE account_goals
            ADD CONSTRAINT account_goals_success_indicators_array_check
            CHECK (jsonb_typeof(success_indicators) = 'array');
    END IF;

    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'account_goals_evidence_strength_check'
          AND conrelid = 'account_goals'::regclass
    ) THEN
        ALTER TABLE account_goals
            ADD CONSTRAINT account_goals_evidence_strength_check
            CHECK (evidence_strength IN ('low', 'medium', 'high'));
    END IF;
END $$;
