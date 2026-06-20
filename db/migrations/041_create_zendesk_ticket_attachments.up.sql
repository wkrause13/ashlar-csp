CREATE TABLE zendesk_ticket_attachments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    comment_id UUID NOT NULL REFERENCES zendesk_ticket_comments(id) ON DELETE CASCADE,
    zendesk_attachment_id TEXT NOT NULL,
    file_name TEXT NOT NULL,
    content_type TEXT NOT NULL DEFAULT 'application/octet-stream',
    size_bytes BIGINT NOT NULL DEFAULT 0,
    gcs_key TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(comment_id, zendesk_attachment_id)
);
CREATE INDEX idx_zendesk_attachments_comment ON zendesk_ticket_attachments(comment_id);
