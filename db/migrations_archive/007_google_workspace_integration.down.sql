-- Rollback Google Workspace Integration Tables

-- Drop triggers first
DROP TRIGGER IF EXISTS update_calendar_events_updated_at ON google_calendar_events;
DROP TRIGGER IF EXISTS update_gmail_emails_updated_at ON gmail_emails;
DROP TRIGGER IF EXISTS update_google_integrations_updated_at ON google_integrations;

-- Drop tables (order matters due to foreign keys)
DROP TABLE IF EXISTS google_calendar_events;
DROP TABLE IF EXISTS gmail_emails;
DROP TABLE IF EXISTS google_integrations;
