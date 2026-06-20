-- Optimized covering index for sentiment reporting queries
-- After removing the JOIN to interactions table, queries scan interaction_chunks directly
-- This partial index covers the common sentiment reporting access pattern:
--   - Filter by occurred_at range (leading column for range scans)
--   - Filter by sentiment IS NOT NULL (partial index predicate)
--   - INCLUDE columns cover GROUP BY and aggregate needs
CREATE INDEX IF NOT EXISTS idx_ic_sentiment_reporting
ON interaction_chunks(occurred_at DESC)
INCLUDE (interaction_id, company_id, source_type, sentiment, severity_score, affect_strength)
WHERE sentiment IS NOT NULL;
