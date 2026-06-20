-- Drop sentiment reporting indexes

DROP INDEX IF EXISTS idx_interaction_chunks_occurred_at_source_sentiment;
DROP INDEX IF EXISTS idx_interactions_occurred_at;
DROP INDEX IF EXISTS idx_companies_rating_region_csm;
DROP INDEX IF EXISTS idx_interaction_chunks_company_sentiment;
DROP INDEX IF EXISTS idx_interaction_chunks_company_occurred;
