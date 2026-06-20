-- Remove full-text search support from zendesk_tickets

-- Drop trigger first
DROP TRIGGER IF EXISTS zendesk_tickets_search_vector_update ON zendesk_tickets;

-- Drop trigger function
DROP FUNCTION IF EXISTS zendesk_tickets_search_vector_trigger();

-- Drop index
DROP INDEX IF EXISTS idx_zendesk_tickets_search_vector;

-- Drop column
ALTER TABLE zendesk_tickets DROP COLUMN IF EXISTS search_vector;
