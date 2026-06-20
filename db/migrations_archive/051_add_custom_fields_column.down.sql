DROP INDEX IF EXISTS idx_opportunity_line_items_custom_fields_gin;
DROP INDEX IF EXISTS idx_assets_custom_fields_gin;
DROP INDEX IF EXISTS idx_opportunities_custom_fields_gin;
DROP INDEX IF EXISTS idx_end_users_custom_fields_gin;
DROP INDEX IF EXISTS idx_companies_custom_fields_gin;

ALTER TABLE opportunity_line_items DROP COLUMN IF EXISTS custom_fields;
ALTER TABLE assets DROP COLUMN IF EXISTS custom_fields;
ALTER TABLE opportunities DROP COLUMN IF EXISTS custom_fields;
ALTER TABLE end_users DROP COLUMN IF EXISTS custom_fields;
ALTER TABLE companies DROP COLUMN IF EXISTS custom_fields;
