-- db/queries/bulk_email_settings.sql

-- name: GetBulkEmailSettings :one
-- Get the singleton settings row (creates default if none exists)
SELECT * FROM bulk_email_settings LIMIT 1;

-- name: UpdateBulkEmailSettings :one
-- Admin updates the daily send limit
UPDATE bulk_email_settings
SET daily_send_limit = $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: IncrementBulkEmailDailySendCount :exec
-- Increment the daily send count by N
UPDATE bulk_email_settings
SET daily_send_count = daily_send_count + $1, updated_at = NOW();

-- name: ResetBulkEmailDailyCount :exec
-- Reset daily count (called when count_reset_at is stale)
UPDATE bulk_email_settings
SET daily_send_count = 0, count_reset_at = NOW(), updated_at = NOW();

-- name: ReserveBulkEmailQuota :one
-- Atomically reserve quota for N sends; returns the new count, or no row if it
-- would exceed the daily limit (caller treats pgx.ErrNoRows as "quota exceeded").
UPDATE bulk_email_settings
SET daily_send_count = daily_send_count + $1
WHERE daily_send_count + $1 <= daily_send_limit
RETURNING daily_send_count;

-- name: RefundBulkEmailQuota :exec
-- Return previously-reserved quota for sends that didn't happen (floored at 0).
UPDATE bulk_email_settings
SET daily_send_count = GREATEST(0, daily_send_count - $1);
