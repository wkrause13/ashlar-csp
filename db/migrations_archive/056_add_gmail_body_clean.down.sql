-- Restore original trigger function
CREATE OR REPLACE FUNCTION gmail_emails_search_vector_trigger()
RETURNS TRIGGER AS $$
BEGIN
    NEW.search_vector :=
        setweight(to_tsvector('english', COALESCE(NEW.subject, '')), 'A') ||
        setweight(to_tsvector('english', COALESCE(NEW.body_text, '')), 'B') ||
        setweight(to_tsvector('english', COALESCE(NEW.snippet, '')), 'C');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Restore original trigger
DROP TRIGGER IF EXISTS gmail_emails_search_vector_update ON gmail_emails;

CREATE TRIGGER gmail_emails_search_vector_update
    BEFORE INSERT OR UPDATE OF subject, snippet, body_text
    ON gmail_emails
    FOR EACH ROW
    EXECUTE FUNCTION gmail_emails_search_vector_trigger();

-- Remove column
ALTER TABLE gmail_emails DROP COLUMN IF EXISTS body_clean;
