-- Add field to mark interactions as false positives for churn risk detection
ALTER TABLE interactions
ADD COLUMN churn_risk_false_positive BOOLEAN NOT NULL DEFAULT FALSE;

-- Index for efficient filtering in queries
CREATE INDEX idx_interactions_churn_false_positive
ON interactions (churn_risk_false_positive)
WHERE churn_risk_false_positive = TRUE;

COMMENT ON COLUMN interactions.churn_risk_false_positive IS 'When true, this interaction is excluded from churn risk reporting (marked as false positive by user)';
