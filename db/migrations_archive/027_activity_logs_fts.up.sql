-- Add full-text search support for activity_logs
-- Uses a stored tsvector column with automatic trigger updates for best performance

-- Add tsvector column for full-text search
ALTER TABLE activity_logs
ADD COLUMN search_vector TSVECTOR;

-- Create GIN index for fast full-text search
CREATE INDEX idx_activity_logs_search_vector
ON activity_logs
USING GIN(search_vector);

-- Create trigger function to automatically update search_vector
-- Weight A for subject (higher priority), Weight B for content (lower priority)
CREATE OR REPLACE FUNCTION activity_logs_search_vector_trigger()
RETURNS TRIGGER AS $$
BEGIN
    NEW.search_vector :=
        setweight(to_tsvector('english', COALESCE(NEW.subject, '')), 'A') ||
        setweight(to_tsvector('english', COALESCE(NEW.content, '')), 'B');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Attach trigger to INSERT and UPDATE of subject/content
CREATE TRIGGER activity_logs_search_vector_update
    BEFORE INSERT OR UPDATE OF subject, content
    ON activity_logs
    FOR EACH ROW
    EXECUTE FUNCTION activity_logs_search_vector_trigger();

-- Backfill existing records with search vectors
UPDATE activity_logs
SET search_vector =
    setweight(to_tsvector('english', COALESCE(subject, '')), 'A') ||
    setweight(to_tsvector('english', COALESCE(content, '')), 'B');
