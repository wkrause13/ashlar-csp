-- Remove pinning support from interactions table
DROP INDEX IF EXISTS idx_interactions_company_pinned;
ALTER TABLE interactions DROP COLUMN IF EXISTS is_pinned;
