-- Zendesk ticket comments table
CREATE TABLE zendesk_ticket_comments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    comment_id TEXT NOT NULL UNIQUE,
    ticket_id UUID NOT NULL REFERENCES zendesk_tickets(id) ON DELETE CASCADE,
    author_id TEXT,
    author_name TEXT,
    author_email TEXT,
    body TEXT,
    html_body TEXT,
    is_public BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    zendesk_created_at TIMESTAMPTZ
);

-- Index for fetching comments by ticket
CREATE INDEX idx_zendesk_ticket_comments_ticket_id ON zendesk_ticket_comments(ticket_id);

-- Index for ordering by creation time
CREATE INDEX idx_zendesk_ticket_comments_created ON zendesk_ticket_comments(zendesk_created_at);
