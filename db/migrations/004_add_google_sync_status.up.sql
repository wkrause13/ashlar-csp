-- Add sync status columns to google_integrations for per-user tracking
ALTER TABLE google_integrations
ADD COLUMN gmail_sync_status TEXT NOT NULL DEFAULT 'success',
ADD COLUMN gmail_sync_error TEXT,
ADD COLUMN calendar_sync_status TEXT NOT NULL DEFAULT 'success',
ADD COLUMN calendar_sync_error TEXT;

-- Add comment explaining the columns
COMMENT ON COLUMN google_integrations.gmail_sync_status IS 'Status of last Gmail sync: success, failed, or never';
COMMENT ON COLUMN google_integrations.gmail_sync_error IS 'Error message from last failed Gmail sync';
COMMENT ON COLUMN google_integrations.calendar_sync_status IS 'Status of last Calendar sync: success, failed, or never';
COMMENT ON COLUMN google_integrations.calendar_sync_error IS 'Error message from last failed Calendar sync';

-- Initialize aggregate sync cursors for Gmail and Calendar
INSERT INTO sync_cursors (object_name, last_modified_cursor, records_synced, status)
VALUES
    ('Gmail', '1970-01-01T00:00:00Z', 0, 'success'),
    ('GoogleCalendar', '1970-01-01T00:00:00Z', 0, 'success')
ON CONFLICT (object_name) DO NOTHING;
