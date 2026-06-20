-- name: CreateGmailAttachment :one
INSERT INTO gmail_attachments (
    email_id,
    content_id,
    filename,
    content_type,
    size,
    data
) VALUES (
    $1, $2, $3, $4, $5, $6
) RETURNING *;

-- name: GetGmailAttachments :many
SELECT * FROM gmail_attachments WHERE email_id = $1;

-- name: GetGmailAttachment :one
SELECT * FROM gmail_attachments WHERE id = $1;

-- name: GetGmailAttachmentByContentID :one
SELECT * FROM gmail_attachments 
WHERE email_id = $1 AND content_id = $2;
