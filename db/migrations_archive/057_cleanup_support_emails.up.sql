-- Delete emails sent to support@solo.io (Zendesk duplication)
-- This will cascade delete:
--   - interactions (via trigger cascade_delete_gmail_email_interactions)
--   - interaction_chunks (via interactions cascade or trigger)
--   - gmail_email_participants (via FK cascade)
--   - gmail_attachments (via FK cascade)

DELETE FROM gmail_emails
WHERE 'support@solo.io' = ANY(to_addresses)
   OR 'support@solo.io' = ANY(cc_addresses)
   OR 'support@solo.io' = ANY(bcc_addresses);
