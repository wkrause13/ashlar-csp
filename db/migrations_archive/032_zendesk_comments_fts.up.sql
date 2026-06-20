-- Add full-text search support for zendesk_ticket_comments
-- Uses a stored tsvector column with automatic trigger updates for best performance

-- Add tsvector column for full-text search
ALTER TABLE zendesk_ticket_comments
ADD COLUMN search_vector TSVECTOR;

-- Create GIN index for fast full-text search
CREATE INDEX idx_zendesk_ticket_comments_search_vector
ON zendesk_ticket_comments
USING GIN(search_vector);

-- Create trigger function to automatically update search_vector
-- Weight A for body (we only have body and html_body, let's index body)
CREATE OR REPLACE FUNCTION zendesk_ticket_comments_search_vector_trigger()
RETURNS TRIGGER AS $$
BEGIN
    NEW.search_vector :=
        setweight(to_tsvector('english', COALESCE(NEW.body, '')), 'A');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Attach trigger to INSERT and UPDATE of body
CREATE TRIGGER zendesk_ticket_comments_search_vector_update
    BEFORE INSERT OR UPDATE OF body
    ON zendesk_ticket_comments
    FOR EACH ROW
    EXECUTE FUNCTION zendesk_ticket_comments_search_vector_trigger();

-- Backfill existing records with search vectors
UPDATE zendesk_ticket_comments
SET search_vector =
    setweight(to_tsvector('english', COALESCE(body, '')), 'A');
