-- Add full-text search support for zendesk_tickets
-- Uses a stored tsvector column with automatic trigger updates for best performance

-- Add tsvector column for full-text search
ALTER TABLE zendesk_tickets
ADD COLUMN search_vector TSVECTOR;

-- Create GIN index for fast full-text search
CREATE INDEX idx_zendesk_tickets_search_vector
ON zendesk_tickets
USING GIN(search_vector);

-- Create trigger function to automatically update search_vector
-- Weight A for subject (higher priority), Weight B for description (lower priority)
CREATE OR REPLACE FUNCTION zendesk_tickets_search_vector_trigger()
RETURNS TRIGGER AS $$
BEGIN
    NEW.search_vector :=
        setweight(to_tsvector('english', COALESCE(NEW.subject, '')), 'A') ||
        setweight(to_tsvector('english', COALESCE(NEW.description, '')), 'B');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Attach trigger to INSERT and UPDATE of subject/description
CREATE TRIGGER zendesk_tickets_search_vector_update
    BEFORE INSERT OR UPDATE OF subject, description
    ON zendesk_tickets
    FOR EACH ROW
    EXECUTE FUNCTION zendesk_tickets_search_vector_trigger();

-- Backfill existing records with search vectors
UPDATE zendesk_tickets
SET search_vector =
    setweight(to_tsvector('english', COALESCE(subject, '')), 'A') ||
    setweight(to_tsvector('english', COALESCE(description, '')), 'B');
