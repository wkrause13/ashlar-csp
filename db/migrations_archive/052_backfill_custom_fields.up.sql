-- Function to build custom_fields from raw JSONB and current mappings
CREATE OR REPLACE FUNCTION build_custom_fields(object_name_text TEXT, raw_data JSONB)
RETURNS JSONB AS $$
DECLARE
    result JSONB := '{}'::jsonb;
    mapping RECORD;
BEGIN
    FOR mapping IN 
        SELECT sf_field_name, local_field_name 
        FROM field_mappings 
        WHERE object_name = object_name_text 
          AND is_custom = TRUE 
          AND is_active = TRUE
          AND customer_id IS NULL -- Platform defaults for backfill
    LOOP
        IF raw_data ? mapping.sf_field_name THEN
            result := result || jsonb_build_object(mapping.local_field_name, raw_data->mapping.sf_field_name);
        END IF;
    END LOOP;
    RETURN result;
END;
$$ LANGUAGE plpgsql;

-- Backfill custom_fields for core tables
UPDATE companies SET custom_fields = build_custom_fields('Account', raw) WHERE custom_fields = '{}'::jsonb AND raw IS NOT NULL AND raw != '{}'::jsonb;
UPDATE end_users SET custom_fields = build_custom_fields('Contact', raw) WHERE custom_fields = '{}'::jsonb AND raw IS NOT NULL AND raw != '{}'::jsonb;
UPDATE opportunities SET custom_fields = build_custom_fields('Opportunity', raw) WHERE custom_fields = '{}'::jsonb AND raw IS NOT NULL AND raw != '{}'::jsonb;
UPDATE assets SET custom_fields = build_custom_fields('Asset', raw) WHERE custom_fields = '{}'::jsonb AND raw IS NOT NULL AND raw != '{}'::jsonb;
UPDATE opportunity_line_items SET custom_fields = build_custom_fields('OpportunityLineItem', raw) WHERE custom_fields = '{}'::jsonb AND raw IS NOT NULL AND raw != '{}'::jsonb;

-- We don't drop the function because it might be useful for future custom mappings
