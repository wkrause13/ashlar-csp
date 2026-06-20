-- Add full-text search support for gmail_emails table
-- This enables efficient server-side search on email subject, snippet, and body

-- Add search vector column
ALTER TABLE gmail_emails ADD COLUMN search_vector TSVECTOR;

-- Create GIN index for fast full-text search
CREATE INDEX idx_gmail_emails_search_vector ON gmail_emails USING GIN(search_vector);

-- Create trigger function to automatically update search vector
-- Weights: A = subject (highest), B = snippet, C = body_text (lowest)
CREATE OR REPLACE FUNCTION gmail_emails_search_vector_trigger()
RETURNS TRIGGER AS $$
BEGIN
    NEW.search_vector :=
        setweight(to_tsvector('english', COALESCE(NEW.subject, '')), 'A') ||
        setweight(to_tsvector('english', COALESCE(NEW.snippet, '')), 'B') ||
        setweight(to_tsvector('english', COALESCE(NEW.body_text, '')), 'C');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Create trigger to update search vector on insert or update
CREATE TRIGGER gmail_emails_search_vector_update
    BEFORE INSERT OR UPDATE OF subject, snippet, body_text
    ON gmail_emails
    FOR EACH ROW
    EXECUTE FUNCTION gmail_emails_search_vector_trigger();

-- Backfill existing records
UPDATE gmail_emails SET search_vector =
    setweight(to_tsvector('english', COALESCE(subject, '')), 'A') ||
    setweight(to_tsvector('english', COALESCE(snippet, '')), 'B') ||
    setweight(to_tsvector('english', COALESCE(body_text, '')), 'C');
