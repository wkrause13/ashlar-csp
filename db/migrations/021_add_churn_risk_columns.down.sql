-- Remove churn risk detection columns
DROP INDEX IF EXISTS idx_chunks_churn_risk;

ALTER TABLE interaction_chunks
DROP COLUMN IF EXISTS churn_risk_score,
DROP COLUMN IF EXISTS churn_risk_label,
DROP COLUMN IF EXISTS churn_risk_confidence,
DROP COLUMN IF EXISTS churn_signals,
DROP COLUMN IF EXISTS competitors_mentioned,
DROP COLUMN IF EXISTS churn_evidence_quote;
