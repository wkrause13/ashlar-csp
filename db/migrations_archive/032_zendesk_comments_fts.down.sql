-- Remove full-text search support for zendesk_ticket_comments

DROP TRIGGER IF EXISTS zendesk_ticket_comments_search_vector_update ON zendesk_ticket_comments;
DROP FUNCTION IF EXISTS zendesk_ticket_comments_search_vector_trigger();
DROP INDEX IF EXISTS idx_zendesk_ticket_comments_search_vector;
ALTER TABLE zendesk_ticket_comments DROP COLUMN IF EXISTS search_vector;
