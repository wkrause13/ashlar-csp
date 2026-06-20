-- Add entity_type to view_categories to scope categories by entity type
ALTER TABLE view_categories ADD COLUMN entity_type TEXT;

-- Update existing categories to be for all entity types (create a copy for each)
-- First, keep existing categories as 'companies' by default
UPDATE view_categories SET entity_type = 'companies' WHERE entity_type IS NULL;

-- Make entity_type required
ALTER TABLE view_categories ALTER COLUMN entity_type SET NOT NULL;

-- Add a unique constraint on name + entity_type
ALTER TABLE view_categories ADD CONSTRAINT view_categories_name_entity_type_unique UNIQUE (name, entity_type);




