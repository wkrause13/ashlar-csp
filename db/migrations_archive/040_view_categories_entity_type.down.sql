-- Remove entity_type from view_categories
ALTER TABLE view_categories DROP CONSTRAINT IF EXISTS view_categories_name_entity_type_unique;
ALTER TABLE view_categories DROP COLUMN IF EXISTS entity_type;




