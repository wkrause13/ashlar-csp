-- Add expression index on companies customer type
-- Supports filtering sentiment reporting and other queries by account type
-- Uses the same expression pattern as existing queries: LOWER(TRIM(COALESCE(raw->>'Type', '')))
CREATE INDEX IF NOT EXISTS idx_companies_customer_type
ON companies (( LOWER(TRIM(COALESCE(raw->>'Type', ''))) ));
