-- Allow the transient 'sending' recipient status: a recipient is atomically
-- claimed (pending -> sending) before the Gmail call so concurrent campaign
-- runs cannot double-send it, and interrupted in-flight sends are detectable
-- on resume.
ALTER TABLE bulk_email_recipients
    DROP CONSTRAINT bulk_email_recipients_status_check;

ALTER TABLE bulk_email_recipients
    ADD CONSTRAINT bulk_email_recipients_status_check
    CHECK (status IN ('pending', 'sending', 'sent', 'failed', 'bounced'));
