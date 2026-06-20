-- Add soft delete support to google_integrations
ALTER TABLE google_integrations
    ADD COLUMN deleted_at TIMESTAMPTZ DEFAULT NULL;

-- Index for efficient filtering of non-deleted records
CREATE INDEX idx_google_integrations_not_deleted
    ON google_integrations (id)
    WHERE deleted_at IS NULL;

-- Partial unique constraint: only enforce email uniqueness for non-deleted records
-- First drop the existing unique constraint
ALTER TABLE google_integrations
    DROP CONSTRAINT google_integrations_connected_email_key;

-- Add partial unique index that only applies to non-deleted records
CREATE UNIQUE INDEX google_integrations_connected_email_unique_active
    ON google_integrations (connected_email)
    WHERE deleted_at IS NULL;
