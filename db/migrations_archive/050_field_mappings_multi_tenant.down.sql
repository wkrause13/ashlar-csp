DROP INDEX IF EXISTS idx_field_mappings_customer_object;

ALTER TABLE field_mappings DROP CONSTRAINT field_mappings_unique;
ALTER TABLE field_mappings ADD CONSTRAINT field_mappings_unique UNIQUE (object_name, sf_field_name);

ALTER TABLE field_mappings DROP COLUMN updated_by;
ALTER TABLE field_mappings DROP COLUMN created_by;
ALTER TABLE field_mappings DROP COLUMN is_searchable;
ALTER TABLE field_mappings DROP COLUMN is_active;
ALTER TABLE field_mappings DROP COLUMN is_custom;
ALTER TABLE field_mappings DROP COLUMN customer_id;
