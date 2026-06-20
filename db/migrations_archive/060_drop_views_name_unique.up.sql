-- Drop the unique constraint on views (entity_type, name)
-- This allows multiple views with the same name for the same entity type
ALTER TABLE views DROP CONSTRAINT IF EXISTS views_name_unique;
