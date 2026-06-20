ALTER TABLE account_goals
    RENAME CONSTRAINT account_goals_priority_check TO account_goals_evidence_strength_check;

ALTER TABLE account_goals
    RENAME COLUMN priority TO evidence_strength;
