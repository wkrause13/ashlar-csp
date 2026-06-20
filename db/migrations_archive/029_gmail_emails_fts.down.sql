-- Remove full-text search support for gmail_emails table

DROP TRIGGER IF EXISTS gmail_emails_search_vector_update ON gmail_emails;
DROP FUNCTION IF EXISTS gmail_emails_search_vector_trigger();
DROP INDEX IF EXISTS idx_gmail_emails_search_vector;
ALTER TABLE gmail_emails DROP COLUMN IF EXISTS search_vector;
