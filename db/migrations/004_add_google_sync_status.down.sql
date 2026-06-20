-- Remove sync status columns from google_integrations
ALTER TABLE google_integrations
DROP COLUMN IF EXISTS gmail_sync_status,
DROP COLUMN IF EXISTS gmail_sync_error,
DROP COLUMN IF EXISTS calendar_sync_status,
DROP COLUMN IF EXISTS calendar_sync_error;

-- Remove aggregate sync cursors
DELETE FROM sync_cursors WHERE object_name IN ('Gmail', 'GoogleCalendar');
