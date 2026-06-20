-- Remove soft delete support from google_integrations

-- Drop the partial unique index
DROP INDEX IF EXISTS google_integrations_connected_email_unique_active;

-- Restore the original unique constraint
ALTER TABLE google_integrations
    ADD CONSTRAINT google_integrations_connected_email_key UNIQUE (connected_email);

-- Drop the soft delete index
DROP INDEX IF EXISTS idx_google_integrations_not_deleted;

-- Remove the deleted_at column
ALTER TABLE google_integrations
    DROP COLUMN deleted_at;
