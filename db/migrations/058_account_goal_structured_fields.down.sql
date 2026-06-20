ALTER TABLE account_goals
    DROP CONSTRAINT IF EXISTS account_goals_success_indicators_array_check,
    DROP CONSTRAINT IF EXISTS account_goals_evidence_strength_check,
    DROP COLUMN IF EXISTS goal_statement,
    DROP COLUMN IF EXISTS why_this_matters,
    DROP COLUMN IF EXISTS evidence_summary,
    DROP COLUMN IF EXISTS success_indicators,
    DROP COLUMN IF EXISTS evidence_strength;
