-- Add full-text search support for google_calendar_events table
-- This enables efficient server-side search on event title and description

-- Add search vector column
ALTER TABLE google_calendar_events ADD COLUMN search_vector TSVECTOR;

-- Create GIN index for fast full-text search
CREATE INDEX idx_calendar_events_search_vector ON google_calendar_events USING GIN(search_vector);

-- Create trigger function to automatically update search vector
-- Weights: A = title (highest), B = description
CREATE OR REPLACE FUNCTION calendar_events_search_vector_trigger()
RETURNS TRIGGER AS $$
BEGIN
    NEW.search_vector :=
        setweight(to_tsvector('english', COALESCE(NEW.title, '')), 'A') ||
        setweight(to_tsvector('english', COALESCE(NEW.description, '')), 'B');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Create trigger to update search vector on insert or update
CREATE TRIGGER calendar_events_search_vector_update
    BEFORE INSERT OR UPDATE OF title, description
    ON google_calendar_events
    FOR EACH ROW
    EXECUTE FUNCTION calendar_events_search_vector_trigger();

-- Backfill existing records
UPDATE google_calendar_events SET search_vector =
    setweight(to_tsvector('english', COALESCE(title, '')), 'A') ||
    setweight(to_tsvector('english', COALESCE(description, '')), 'B');
