-- Remove CSM renewal tracking fields from companies table
ALTER TABLE companies DROP CONSTRAINT IF EXISTS chk_csm_churn_expected;
ALTER TABLE companies DROP CONSTRAINT IF EXISTS chk_csm_commercial_responsibility;
ALTER TABLE companies DROP COLUMN IF EXISTS csm_churn_expected;
ALTER TABLE companies DROP COLUMN IF EXISTS csm_expansion_expected;
ALTER TABLE companies DROP COLUMN IF EXISTS csm_commercial_responsibility;
