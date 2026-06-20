-- db/queries/bulk_email_recipients.sql

-- name: CreateBulkEmailRecipient :one
INSERT INTO bulk_email_recipients (campaign_id, end_user_id, email_address, status)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: ListBulkEmailRecipientsByCampaign :many
SELECT * FROM bulk_email_recipients
WHERE campaign_id = $1
ORDER BY email_address;

-- name: UpdateBulkEmailRecipientStatus :exec
UPDATE bulk_email_recipients
SET status = $2, error_message = $3, gmail_message_id = $4, sent_at = $5
WHERE id = $1;

-- name: ListFailedBulkEmailRecipients :many
-- List failed recipients for a campaign (for retry)
SELECT * FROM bulk_email_recipients
WHERE campaign_id = $1 AND status = 'failed'
ORDER BY email_address;

-- name: ListBouncedBulkEmailRecipients :many
-- List all bounced recipients across campaigns for cleanup
SELECT
    r.id, r.campaign_id, r.end_user_id, r.email_address,
    r.status, r.error_message, r.gmail_message_id, r.sent_at,
    c.subject_template AS campaign_subject,
    c.created_at AS campaign_created_at
FROM bulk_email_recipients r
JOIN bulk_email_campaigns c ON c.id = r.campaign_id
WHERE r.status = 'bounced'
ORDER BY r.sent_at DESC
LIMIT $1 OFFSET $2;

-- name: CountBouncedBulkEmailRecipients :one
SELECT COUNT(*) FROM bulk_email_recipients WHERE status = 'bounced';

-- name: UpdateBulkEmailRecipientBounced :exec
-- Mark a recipient as bounced with reason
UPDATE bulk_email_recipients
SET status = 'bounced', error_message = $2
WHERE id = $1;

-- name: DismissBulkEmailBounce :exec
-- Dismiss a bounce by setting status back to sent
UPDATE bulk_email_recipients
SET status = 'sent', error_message = NULL
WHERE id = $1 AND status = 'bounced';

-- name: ResetFailedRecipientsToRetry :exec
-- Reset failed recipients to pending for retry
UPDATE bulk_email_recipients
SET status = 'pending', error_message = NULL, gmail_message_id = NULL, sent_at = NULL
WHERE campaign_id = $1 AND status = 'failed';

-- name: ListPendingBulkEmailRecipients :many
-- List pending recipients (for sending or retry)
SELECT r.*, eu.first_name, eu.last_name, eu.title, eu.company_id
FROM bulk_email_recipients r
LEFT JOIN end_users eu ON eu.id = r.end_user_id
WHERE r.campaign_id = $1 AND r.status = 'pending'
ORDER BY r.email_address;

-- name: FailPendingBulkEmailRecipients :exec
-- Mark all still-pending recipients of a campaign as failed (give-up path).
UPDATE bulk_email_recipients
SET status = 'failed', error_message = $2
WHERE campaign_id = $1 AND status = 'pending';

-- name: CountBulkEmailRecipientStatuses :one
SELECT
    COUNT(*) FILTER (WHERE status = 'sent')    AS sent,
    COUNT(*) FILTER (WHERE status = 'failed')  AS failed,
    COUNT(*) FILTER (WHERE status = 'pending') AS pending,
    COUNT(*) FILTER (WHERE status = 'sending') AS sending
FROM bulk_email_recipients
WHERE campaign_id = $1;

-- name: ClaimBulkEmailRecipient :one
-- Atomically claim a pending recipient before sending. Only one concurrent run
-- wins each recipient, so a reconciler-resumed run racing the original cannot
-- double-send, and a crash mid-send leaves a detectable 'sending' row.
UPDATE bulk_email_recipients
SET status = 'sending'
WHERE id = $1 AND status = 'pending'
RETURNING id;

-- name: FailInFlightBulkEmailRecipients :exec
-- Fail recipients stuck in 'sending' from an interrupted run. They may or may
-- not have been delivered; failing them (instead of re-sending) keeps delivery
-- at-most-once, and an admin retry can re-send them deliberately.
UPDATE bulk_email_recipients
SET status = 'failed', error_message = $2
WHERE campaign_id = $1 AND status = 'sending';
