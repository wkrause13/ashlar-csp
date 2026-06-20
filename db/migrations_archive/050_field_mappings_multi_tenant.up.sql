-- Add multi-tenancy and custom field metadata to field_mappings
ALTER TABLE field_mappings ADD COLUMN customer_id TEXT;
ALTER TABLE field_mappings ADD COLUMN is_custom BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE field_mappings ADD COLUMN is_active BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE field_mappings ADD COLUMN is_searchable BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE field_mappings ADD COLUMN created_by TEXT;
ALTER TABLE field_mappings ADD COLUMN updated_by TEXT;

-- Update unique constraint to allow per-customer overrides
-- PostgreSQL 15+ allows UNIQUE NULLS NOT DISTINCT which is perfect for nullable customer_id
ALTER TABLE field_mappings DROP CONSTRAINT field_mappings_unique;
ALTER TABLE field_mappings ADD CONSTRAINT field_mappings_unique UNIQUE NULLS NOT DISTINCT (customer_id, object_name, sf_field_name);

-- Index for efficient effective mapping resolution (customer + platform defaults)
CREATE INDEX idx_field_mappings_customer_object ON field_mappings(customer_id, object_name) WHERE is_active = TRUE;
