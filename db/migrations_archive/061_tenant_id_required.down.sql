-- db/migrations/061_tenant_id_required.down.sql
-- Revert: remove NOT NULL constraint and restore NULL values

ALTER TABLE field_mappings
ALTER COLUMN customer_id DROP NOT NULL,
ALTER COLUMN customer_id DROP DEFAULT;

UPDATE field_mappings
SET customer_id = NULL
WHERE customer_id = 'solo-io';
