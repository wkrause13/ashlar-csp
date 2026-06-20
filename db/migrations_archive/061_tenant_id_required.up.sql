-- db/migrations/061_tenant_id_required.up.sql
-- Migrate all NULL customer_id values to 'solo-io' and add NOT NULL constraint

UPDATE field_mappings
SET customer_id = 'solo-io'
WHERE customer_id IS NULL;

ALTER TABLE field_mappings
ALTER COLUMN customer_id SET NOT NULL,
ALTER COLUMN customer_id SET DEFAULT 'solo-io';
