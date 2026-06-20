ALTER TABLE field_mappings DROP COLUMN IF EXISTS index_name;
ALTER TABLE field_mappings DROP COLUMN IF EXISTS last_index_error;
ALTER TABLE field_mappings DROP COLUMN IF EXISTS index_status;

DROP TYPE IF EXISTS index_status;
