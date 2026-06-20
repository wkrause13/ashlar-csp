DROP INDEX IF EXISTS idx_interactions_churn_false_positive;
ALTER TABLE interactions DROP COLUMN IF EXISTS churn_risk_false_positive;
