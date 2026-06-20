-- Revert in-flight rows to 'pending' before restoring the narrower constraint.
UPDATE bulk_email_recipients SET status = 'pending' WHERE status = 'sending';

ALTER TABLE bulk_email_recipients
    DROP CONSTRAINT bulk_email_recipients_status_check;

ALTER TABLE bulk_email_recipients
    ADD CONSTRAINT bulk_email_recipients_status_check
    CHECK (status IN ('pending', 'sent', 'failed', 'bounced'));
