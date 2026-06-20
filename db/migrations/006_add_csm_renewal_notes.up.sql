-- Add csm_renewal_notes column to companies table
-- This is a local-only field for CSM renewal notes that does not sync to Salesforce
ALTER TABLE companies ADD COLUMN csm_renewal_notes TEXT;

-- Add comment for documentation
COMMENT ON COLUMN companies.csm_renewal_notes IS 'CSM renewal notes - local only, does not sync to Salesforce. Supports markdown formatting.';
