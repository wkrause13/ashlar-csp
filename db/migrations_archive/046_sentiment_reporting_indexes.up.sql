-- Create indexes to support sentiment reporting queries
-- These indexes improve performance for the sentiment reporting feature

-- Index for filtering interactions by occurred_at and source_type
-- Used by: GetPortfolioSentimentTrend, GetSentimentDistribution, GetTopRiskAccounts
CREATE INDEX IF NOT EXISTS idx_interaction_chunks_occurred_at_source_sentiment
ON interaction_chunks(interaction_id)
INCLUDE (source_type, sentiment);

-- Index for joining interactions to interaction_chunks
CREATE INDEX IF NOT EXISTS idx_interactions_occurred_at
ON interactions(occurred_at DESC);

-- Index for company lookups in sentiment queries
-- Used by: ListAccountsWithSentiment, GetTopRiskAccounts
CREATE INDEX IF NOT EXISTS idx_companies_rating_region_csm
ON companies(account_rating, territory_region, csm_owner);

-- Composite index for interaction_chunks sentiment queries
-- Used by: GetTopNegativeInteractions, sparkline data generation
CREATE INDEX IF NOT EXISTS idx_interaction_chunks_company_sentiment
ON interaction_chunks(company_id, sentiment DESC)
INCLUDE (interaction_id, source_type);

-- Index for occurred_at filtering with company_id
CREATE INDEX IF NOT EXISTS idx_interaction_chunks_company_occurred
ON interaction_chunks(company_id, occurred_at DESC)
INCLUDE (sentiment, source_type);
