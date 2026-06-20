-- Add AI exclusion fields to companies table for local-only management
-- These fields do not sync to Salesforce

ALTER TABLE companies
  ADD COLUMN ai_excluded BOOLEAN DEFAULT FALSE,
  ADD COLUMN ai_exclusion_restrictions TEXT;

-- Add comments for documentation
COMMENT ON COLUMN companies.ai_excluded IS 'Whether the account is on the AI exclusion list - local only, does not sync to Salesforce';
COMMENT ON COLUMN companies.ai_exclusion_restrictions IS 'Free text description of AI restrictions for this account - local only, does not sync to Salesforce';