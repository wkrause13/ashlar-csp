-- Delete emails sent FROM support@solo.io (Zendesk duplication)
-- This supplements 057 which deleted emails sent TO support@solo.io
-- Matches formats like:
-- "Support" <support@solo.io>
-- support@solo.io

DELETE FROM gmail_emails
WHERE from_address ILIKE '%support@solo.io%';
