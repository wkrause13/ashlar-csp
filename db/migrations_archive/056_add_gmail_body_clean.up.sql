-- Add body_clean column to gmail_emails table
ALTER TABLE gmail_emails ADD COLUMN body_clean TEXT;

-- Update full-text search trigger to include body_clean (giving it slightly higher weight than raw body)
-- We'll replace the existing function
CREATE OR REPLACE FUNCTION gmail_emails_search_vector_trigger()
RETURNS TRIGGER AS $$
BEGIN
    NEW.search_vector :=
        setweight(to_tsvector('english', COALESCE(NEW.subject, '')), 'A') ||
        setweight(to_tsvector('english', COALESCE(NEW.body_clean, NEW.body_text, '')), 'B') ||
        setweight(to_tsvector('english', COALESCE(NEW.snippet, '')), 'C');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Trigger update to re-calculate search vectors for rows where we add body_clean later (backfill)
-- The existing trigger is:
-- CREATE TRIGGER gmail_emails_search_vector_update
--     BEFORE INSERT OR UPDATE OF subject, snippet, body_text
--     ON gmail_emails
--     FOR EACH ROW
--     EXECUTE FUNCTION gmail_emails_search_vector_trigger();

-- We need to drop and recreate it to include body_clean in the update condition
DROP TRIGGER IF EXISTS gmail_emails_search_vector_update ON gmail_emails;

CREATE TRIGGER gmail_emails_search_vector_update
    BEFORE INSERT OR UPDATE OF subject, snippet, body_text, body_clean
    ON gmail_emails
    FOR EACH ROW
    EXECUTE FUNCTION gmail_emails_search_vector_trigger();
