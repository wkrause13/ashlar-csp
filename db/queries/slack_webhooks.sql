-- Slack webhook CRUD operations

-- name: GetSlackWebhookByID :one
SELECT * FROM slack_webhooks
WHERE id = $1;

-- name: GetSlackWebhookByName :one
SELECT * FROM slack_webhooks
WHERE name = $1 AND is_active = TRUE;

-- name: ListSlackWebhooks :many
SELECT * FROM slack_webhooks
ORDER BY name;

-- name: ListActiveSlackWebhooks :many
SELECT * FROM slack_webhooks
WHERE is_active = TRUE
ORDER BY name;

-- name: CountSlackWebhooks :one
SELECT COUNT(*) FROM slack_webhooks;

-- name: CreateSlackWebhook :one
INSERT INTO slack_webhooks (
    name, description, webhook_url, default_channel,
    is_active, created_by_user_id
)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateSlackWebhook :one
UPDATE slack_webhooks
SET name = $2,
    description = $3,
    webhook_url = $4,
    default_channel = $5,
    is_active = $6,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateSlackWebhookLastUsed :exec
UPDATE slack_webhooks
SET last_used_at = NOW()
WHERE id = $1;

-- name: UpdateSlackWebhookError :exec
UPDATE slack_webhooks
SET last_error_at = NOW(),
    last_error_message = $2
WHERE id = $1;

-- name: ClearSlackWebhookError :exec
UPDATE slack_webhooks
SET last_error_at = NULL,
    last_error_message = NULL
WHERE id = $1;

-- name: DeleteSlackWebhook :exec
DELETE FROM slack_webhooks
WHERE id = $1;

-- name: DeactivateSlackWebhook :one
UPDATE slack_webhooks
SET is_active = FALSE,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: ActivateSlackWebhook :one
UPDATE slack_webhooks
SET is_active = TRUE,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: GetTriggersUsingSlackWebhook :many
-- Find all triggers that have a Slack action referencing a specific webhook by ID
SELECT DISTINCT t.id, t.name
FROM triggers t
JOIN trigger_actions ta ON ta.trigger_id = t.id
WHERE ta.action_type = 'slack_message'
  AND ta.slack_webhook_id = $1
ORDER BY t.name;

-- name: DeleteSlackActionsForWebhook :exec
-- Remove Slack actions that reference a specific webhook by ID
DELETE FROM trigger_actions
WHERE action_type = 'slack_message'
  AND slack_webhook_id = $1;
