ALTER TABLE account_goals
    RENAME COLUMN evidence_strength TO priority;

ALTER TABLE account_goals
    RENAME CONSTRAINT account_goals_evidence_strength_check TO account_goals_priority_check;
