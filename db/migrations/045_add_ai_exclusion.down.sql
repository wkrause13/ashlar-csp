-- Remove AI exclusion fields from companies table
ALTER TABLE companies
  DROP COLUMN IF EXISTS ai_excluded,
  DROP COLUMN IF EXISTS ai_exclusion_restrictions;