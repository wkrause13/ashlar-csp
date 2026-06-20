CREATE TABLE gmail_attachments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email_id UUID NOT NULL REFERENCES gmail_emails(id) ON DELETE CASCADE,
    content_id TEXT, -- For inline images (cid:...)
    filename TEXT,
    content_type TEXT,
    size INTEGER,
    data BYTEA, -- Storing content directly in DB for simplicity given small scale
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_gmail_attachments_email_id ON gmail_attachments(email_id);
CREATE INDEX idx_gmail_attachments_content_id ON gmail_attachments(email_id, content_id);
