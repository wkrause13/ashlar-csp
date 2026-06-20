-- name: GetGoogleIntegrationByID :one
SELECT * FROM google_integrations
WHERE id = $1 AND deleted_at IS NULL
LIMIT 1;

-- name: GetGoogleIntegrationByEmail :one
SELECT * FROM google_integrations
WHERE connected_email = $1 AND deleted_at IS NULL
LIMIT 1;

-- name: ListActiveGoogleIntegrations :many
SELECT * FROM google_integrations
WHERE is_active = TRUE AND deleted_at IS NULL
ORDER BY created_at;

-- name: CreateGoogleIntegration :one
INSERT INTO google_integrations (
    connected_email,
    access_token,
    refresh_token,
    token_expiry
)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateGoogleIntegrationTokens :one
UPDATE google_integrations
SET
    access_token = $2,
    refresh_token = COALESCE(NULLIF(@refresh_token::text, ''), refresh_token),
    token_expiry = $3
WHERE id = $1
RETURNING *;

-- name: UpdateGmailSyncCursor :exec
UPDATE google_integrations
SET
    gmail_history_id = $2,
    last_gmail_sync_at = NOW(),
    gmail_sync_status = 'success',
    gmail_sync_error = NULL
WHERE id = $1;

-- name: UpdateCalendarSyncCursor :exec
UPDATE google_integrations
SET
    calendar_sync_token = $2,
    last_calendar_sync_at = NOW(),
    calendar_sync_status = 'success',
    calendar_sync_error = NULL
WHERE id = $1;

-- name: UpdateCalendarLastSyncAt :exec
UPDATE google_integrations
SET
    last_calendar_sync_at = NOW(),
    calendar_sync_status = 'success',
    calendar_sync_error = NULL
WHERE id = $1;

-- name: UpdateGmailLastSyncAt :exec
UPDATE google_integrations
SET
    last_gmail_sync_at = NOW(),
    gmail_sync_status = 'success',
    gmail_sync_error = NULL
WHERE id = $1;

-- name: UpdateGmailSyncError :exec
UPDATE google_integrations
SET
    last_gmail_sync_at = NOW(),
    gmail_sync_status = 'failed',
    gmail_sync_error = $2
WHERE id = $1;

-- name: UpdateCalendarSyncError :exec
UPDATE google_integrations
SET
    last_calendar_sync_at = NOW(),
    calendar_sync_status = 'failed',
    calendar_sync_error = $2
WHERE id = $1;

-- name: ListGoogleIntegrationSyncStatus :many
-- Returns all integrations with their sync status for admin monitoring
SELECT
    id,
    connected_email,
    is_active,
    last_gmail_sync_at,
    gmail_sync_status,
    gmail_sync_error,
    last_calendar_sync_at,
    calendar_sync_status,
    calendar_sync_error
FROM google_integrations
WHERE deleted_at IS NULL
ORDER BY connected_email;

-- name: CountGoogleIntegrationsByStatus :one
-- Counts integrations by sync status for aggregate reporting
SELECT
    COUNT(*) FILTER (WHERE gmail_sync_status = 'success') AS gmail_success,
    COUNT(*) FILTER (WHERE gmail_sync_status = 'failed') AS gmail_failed,
    COUNT(*) FILTER (WHERE calendar_sync_status = 'success') AS calendar_success,
    COUNT(*) FILTER (WHERE calendar_sync_status = 'failed') AS calendar_failed,
    COUNT(*) AS total
FROM google_integrations
WHERE is_active = TRUE AND deleted_at IS NULL;

-- name: DeactivateGoogleIntegration :exec
UPDATE google_integrations
SET is_active = FALSE
WHERE id = $1;

-- name: SoftDeleteGoogleIntegration :exec
-- Soft delete: marks the integration as deleted without removing data
UPDATE google_integrations
SET deleted_at = NOW(), is_active = FALSE
WHERE id = $1 AND deleted_at IS NULL;

-- name: RestoreGoogleIntegration :exec
-- Restore a soft-deleted integration
UPDATE google_integrations
SET deleted_at = NULL
WHERE id = $1 AND deleted_at IS NOT NULL;

-- name: ListDeletedGoogleIntegrations :many
-- List all soft-deleted integrations for admin recovery
SELECT * FROM google_integrations
WHERE deleted_at IS NOT NULL
ORDER BY deleted_at DESC;

-- name: HardDeleteGoogleIntegration :exec
-- Permanently delete an integration (use with caution - blocked by RESTRICT if emails exist)
DELETE FROM google_integrations
WHERE id = $1;
