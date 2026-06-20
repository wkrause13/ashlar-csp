-- Change gmail_emails foreign key from CASCADE to RESTRICT
-- This prevents accidental deletion of all emails when an integration is deleted
ALTER TABLE gmail_emails
    DROP CONSTRAINT gmail_emails_integration_id_fkey,
    ADD CONSTRAINT gmail_emails_integration_id_fkey
        FOREIGN KEY (integration_id)
        REFERENCES google_integrations(id)
        ON DELETE RESTRICT;

-- Change google_calendar_events foreign key from CASCADE to RESTRICT
ALTER TABLE google_calendar_events
    DROP CONSTRAINT google_calendar_events_integration_id_fkey,
    ADD CONSTRAINT google_calendar_events_integration_id_fkey
        FOREIGN KEY (integration_id)
        REFERENCES google_integrations(id)
        ON DELETE RESTRICT;
