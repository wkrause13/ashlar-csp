-- Add CSM renewal tracking fields to companies table
-- These are local-only fields that do not sync to Salesforce

ALTER TABLE companies ADD COLUMN csm_churn_expected TEXT;
ALTER TABLE companies ADD COLUMN csm_expansion_expected BOOLEAN;
ALTER TABLE companies ADD COLUMN csm_commercial_responsibility TEXT;

-- Add constraints for valid enum values
ALTER TABLE companies ADD CONSTRAINT chk_csm_churn_expected
  CHECK (csm_churn_expected IS NULL OR csm_churn_expected IN ('full', 'partial'));

ALTER TABLE companies ADD CONSTRAINT chk_csm_commercial_responsibility
  CHECK (csm_commercial_responsibility IS NULL OR csm_commercial_responsibility IN ('cs', 'sales'));

-- Add comments for documentation
COMMENT ON COLUMN companies.csm_churn_expected IS 'Expected churn type: full (account-level) or partial. NULL means no churn expected.';
COMMENT ON COLUMN companies.csm_expansion_expected IS 'Whether expansion/upsell is expected during renewal. NULL means not assessed.';
COMMENT ON COLUMN companies.csm_commercial_responsibility IS 'Who owns the commercial motion: cs or sales. NULL means not yet determined.';
