-- Add custom_fields JSONB column to core tables
ALTER TABLE companies ADD COLUMN custom_fields JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE end_users ADD COLUMN custom_fields JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE opportunities ADD COLUMN custom_fields JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE assets ADD COLUMN custom_fields JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE opportunity_line_items ADD COLUMN custom_fields JSONB NOT NULL DEFAULT '{}'::jsonb;

-- Create GIN indexes for efficient querying of custom fields
CREATE INDEX idx_companies_custom_fields_gin ON companies USING GIN (custom_fields);
CREATE INDEX idx_end_users_custom_fields_gin ON end_users USING GIN (custom_fields);
CREATE INDEX idx_opportunities_custom_fields_gin ON opportunities USING GIN (custom_fields);
CREATE INDEX idx_assets_custom_fields_gin ON assets USING GIN (custom_fields);
CREATE INDEX idx_opportunity_line_items_custom_fields_gin ON opportunity_line_items USING GIN (custom_fields);
