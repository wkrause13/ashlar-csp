-- Re-add the unique constraint on views (entity_type, name)
-- Note: This may fail if duplicate names already exist
ALTER TABLE views ADD CONSTRAINT views_name_unique UNIQUE (entity_type, name);
