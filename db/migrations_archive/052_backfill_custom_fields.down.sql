-- Revert backfill by clearing custom_fields
UPDATE companies SET custom_fields = '{}'::jsonb;
UPDATE end_users SET custom_fields = '{}'::jsonb;
UPDATE opportunities SET custom_fields = '{}'::jsonb;
UPDATE assets SET custom_fields = '{}'::jsonb;
UPDATE opportunity_line_items SET custom_fields = '{}'::jsonb;

DROP FUNCTION IF EXISTS build_custom_fields(TEXT, JSONB);
