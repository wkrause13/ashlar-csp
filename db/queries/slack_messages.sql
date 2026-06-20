-- name: UpsertSlackChannelMapping :one
INSERT INTO slack_channel_mappings (channel_id, channel_name, company_id, is_active)
VALUES ($1, $2, $3, $4)
ON CONFLICT (channel_id) DO UPDATE SET
    channel_name = EXCLUDED.channel_name,
    company_id = EXCLUDED.company_id,
    is_active = EXCLUDED.is_active,
    updated_at = now()
RETURNING *;

-- name: GetSlackChannelMapping :one
SELECT * FROM slack_channel_mappings WHERE channel_id = $1;

-- name: ListActiveSlackChannelMappings :many
SELECT * FROM slack_channel_mappings WHERE is_active = true ORDER BY channel_name;

-- name: ListSlackChannelMappings :many
SELECT * FROM slack_channel_mappings ORDER BY channel_name;

-- name: DisableSlackChannel :exec
UPDATE slack_channel_mappings SET is_active = false, updated_at = now() WHERE channel_id = $1;

-- name: EnableSlackChannel :exec
UPDATE slack_channel_mappings SET is_active = true, updated_at = now() WHERE channel_id = $1;

-- name: UpsertSlackMessage :one
INSERT INTO slack_messages (
    channel_id, message_ts, thread_ts, company_id,
    author_slack_id, author_user_id, author_name, author_email,
    content, attachments, is_ticketed, occurred_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
ON CONFLICT (channel_id, message_ts) DO UPDATE SET
    content = EXCLUDED.content,
    attachments = EXCLUDED.attachments,
    is_ticketed = EXCLUDED.is_ticketed,
    updated_at = now()
RETURNING *;

-- name: GetSlackMessage :one
SELECT * FROM slack_messages WHERE channel_id = $1 AND message_ts = $2;

-- name: GetSlackMessageByID :one
SELECT * FROM slack_messages WHERE id = $1;

-- name: ListSlackMessagesInThread :many
SELECT * FROM slack_messages
WHERE channel_id = $1 AND (thread_ts = $2 OR message_ts = $2)
ORDER BY occurred_at;

-- name: MarkSlackThreadTicketed :exec
UPDATE slack_messages
SET is_ticketed = true, updated_at = now()
WHERE channel_id = $1 AND (thread_ts = $2 OR message_ts = $2);

-- name: IsSlackThreadTicketed :one
SELECT EXISTS(
    SELECT 1 FROM slack_messages
    WHERE channel_id = $1 AND message_ts = $2 AND is_ticketed = true
) AS is_ticketed;

-- name: ListSlackMessagesForCatchup :many
SELECT * FROM slack_messages
WHERE channel_id = $1 AND occurred_at > $2
ORDER BY occurred_at;

-- name: GetSlackEventCursor :one
SELECT * FROM slack_event_cursors WHERE id = 1;

-- name: UpdateSlackEventCursor :exec
UPDATE slack_event_cursors
SET last_event_ts = $1, last_catch_up_at = $2, updated_at = now()
WHERE id = 1;

-- name: DeleteSlackInteractionsByConversationKey :exec
DELETE FROM interactions
WHERE source_type = 'slack_message'
AND conversation_key = $1;
