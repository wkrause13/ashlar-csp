-- name: UpsertZendeskAttachment :one
INSERT INTO zendesk_ticket_attachments (comment_id, zendesk_attachment_id, file_name, content_type, size_bytes, gcs_key)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (comment_id, zendesk_attachment_id) DO UPDATE SET
    file_name = EXCLUDED.file_name,
    content_type = EXCLUDED.content_type,
    size_bytes = EXCLUDED.size_bytes,
    gcs_key = EXCLUDED.gcs_key
RETURNING *;

-- name: ListAttachmentsByCommentIDs :many
SELECT * FROM zendesk_ticket_attachments
WHERE comment_id = ANY($1::uuid[])
ORDER BY created_at;

-- name: GetZendeskAttachmentByID :one
SELECT * FROM zendesk_ticket_attachments WHERE id = $1;
