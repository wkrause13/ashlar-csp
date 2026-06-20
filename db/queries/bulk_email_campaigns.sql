-- db/queries/bulk_email_campaigns.sql

-- name: CreateBulkEmailCampaign :one
INSERT INTO bulk_email_campaigns (user_id, subject_template, body_template, view_id, status, total_recipients, service_account_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetBulkEmailCampaign :one
SELECT * FROM bulk_email_campaigns WHERE id = $1;

-- name: ListBulkEmailCampaigns :many
-- List campaigns ordered by most recent, with pagination
SELECT * FROM bulk_email_campaigns
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountBulkEmailCampaigns :one
SELECT COUNT(*) FROM bulk_email_campaigns;

-- name: UpdateBulkEmailCampaignCounts :exec
UPDATE bulk_email_campaigns
SET success_count = $2, failure_count = $3, status = $4, updated_at = NOW()
WHERE id = $1;

-- name: ListStaleSendingCampaigns :many
SELECT * FROM bulk_email_campaigns
WHERE status = 'sending' AND updated_at < $1
ORDER BY created_at;

-- name: ClaimStaleSendingCampaign :one
-- Atomically claim a stale 'sending' campaign by bumping its heartbeat.
-- Only one replica's UPDATE will match; others get no row (pgx.ErrNoRows).
-- Each claim increments resume_attempts so the reconciler can give up on an
-- unrecoverable sender instead of re-claiming forever.
UPDATE bulk_email_campaigns
SET updated_at = NOW(), resume_attempts = resume_attempts + 1
WHERE id = $1 AND status = 'sending' AND updated_at < $2
RETURNING *;

-- name: ResetBulkEmailResumeAttempts :exec
UPDATE bulk_email_campaigns SET resume_attempts = 0 WHERE id = $1;

-- name: FinalizeBulkEmailCampaign :one
-- Atomically transition a campaign from 'sending' to a terminal status.
-- The status guard makes the transition (and the quota refund the caller
-- performs on it) exactly-once even if two runs race to finalize.
UPDATE bulk_email_campaigns
SET status = $2, success_count = $3, failure_count = $4, updated_at = NOW()
WHERE id = $1 AND status = 'sending'
RETURNING id;

-- name: TouchBulkEmailCampaign :exec
-- Heartbeat-only bump for the reconciler's staleness check, used when no
-- progress happened since the last flush (avoids recounting recipient rows).
UPDATE bulk_email_campaigns
SET updated_at = NOW()
WHERE id = $1 AND status = 'sending';
