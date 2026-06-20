-- Add churn risk detection columns to interaction_chunks
ALTER TABLE interaction_chunks
ADD COLUMN churn_risk_score FLOAT4,
ADD COLUMN churn_risk_label TEXT,
ADD COLUMN churn_risk_confidence FLOAT4,
ADD COLUMN churn_signals TEXT[],
ADD COLUMN competitors_mentioned TEXT[],
ADD COLUMN churn_evidence_quote TEXT;

-- Index for filtering high churn risk interactions
CREATE INDEX idx_chunks_churn_risk
ON interaction_chunks (churn_risk_score DESC)
WHERE churn_risk_score IS NOT NULL AND churn_risk_score >= 0.3;

-- Comment for documentation
COMMENT ON COLUMN interaction_chunks.churn_risk_score IS
'Churn risk score 0-1 based on competitive threat signals, independent of sentiment';

COMMENT ON COLUMN interaction_chunks.churn_signals IS
'Array of detected signal types: competitor_preference, formal_evaluation, transition_planning, short_renewal, pricing_complaint';

COMMENT ON COLUMN interaction_chunks.competitors_mentioned IS
'Array of specific competitor names mentioned in the interaction';
