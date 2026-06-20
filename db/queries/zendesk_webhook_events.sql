-- name: InsertZendeskWebhookEvent :one
-- Inserts a webhook event. ON CONFLICT DO NOTHING handles Zendesk's
-- delivery retries. On a duplicate, the query returns no rows and sqlc/pgx
-- surfaces this as pgx.ErrNoRows — callers should treat that as a successful
-- idempotent no-op, not an error.
INSERT INTO zendesk_webhook_events (
    event_id, event_type, zendesk_ticket_id, payload, signature
) VALUES (
    $1, $2, $3, $4, $5
)
ON CONFLICT (event_id) DO NOTHING
RETURNING id, event_id, event_type, zendesk_ticket_id, payload, signature,
    received_at, processed_at, status, error, attempts;

-- name: MarkZendeskWebhookEventProcessed :exec
UPDATE zendesk_webhook_events
SET status = 'processed',
    processed_at = NOW(),
    attempts = attempts + 1,
    error = NULL
WHERE id = $1;

-- name: MarkZendeskWebhookEventFailed :exec
UPDATE zendesk_webhook_events
SET status = 'failed',
    attempts = attempts + 1,
    error = $2
WHERE id = $1;

-- name: MarkZendeskWebhookEventIgnored :exec
UPDATE zendesk_webhook_events
SET status = 'ignored',
    processed_at = NOW(),
    attempts = attempts + 1
WHERE id = $1;

-- name: GetLatestWebhookEventReceivedAt :one
SELECT MAX(received_at)::timestamptz FROM zendesk_webhook_events;

-- name: ListFailedZendeskWebhookEvents :many
SELECT id, event_id, event_type, zendesk_ticket_id, payload, signature,
       received_at, processed_at, status, error, attempts
FROM zendesk_webhook_events
WHERE status = 'failed'
ORDER BY received_at DESC
LIMIT $1 OFFSET $2;
