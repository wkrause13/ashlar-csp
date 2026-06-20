-- Zendesk Integration Tables
-- Stores synced Zendesk tickets linked to companies

-- Zendesk tickets table
CREATE TABLE zendesk_tickets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    -- Zendesk identifiers
    ticket_id TEXT NOT NULL UNIQUE,  -- Zendesk ticket ID

    -- Ticket content
    subject TEXT,
    description TEXT,

    -- Status and priority (Zendesk values)
    status TEXT NOT NULL DEFAULT 'new',  -- new, open, pending, hold, solved, closed
    priority TEXT,  -- low, normal, high, urgent (can be null)

    -- People
    requester_email TEXT,
    requester_name TEXT,
    assignee_name TEXT,

    -- Organization (for company linking)
    organization_id TEXT,
    organization_name TEXT,

    -- Link to company (for association with accounts)
    company_id UUID REFERENCES companies(id) ON DELETE SET NULL,

    -- Zendesk timestamps
    zendesk_created_at TIMESTAMPTZ,
    zendesk_updated_at TIMESTAMPTZ,

    -- URL to view ticket in Zendesk
    url TEXT,

    -- Tags (stored as array)
    tags TEXT[] DEFAULT '{}',

    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Indexes for efficient querying
CREATE INDEX idx_zendesk_tickets_company ON zendesk_tickets(company_id) WHERE company_id IS NOT NULL;
CREATE INDEX idx_zendesk_tickets_status ON zendesk_tickets(status);
CREATE INDEX idx_zendesk_tickets_priority ON zendesk_tickets(priority) WHERE priority IS NOT NULL;
CREATE INDEX idx_zendesk_tickets_org ON zendesk_tickets(organization_id) WHERE organization_id IS NOT NULL;
CREATE INDEX idx_zendesk_tickets_requester ON zendesk_tickets(requester_email) WHERE requester_email IS NOT NULL;
CREATE INDEX idx_zendesk_tickets_created ON zendesk_tickets(zendesk_created_at DESC);
CREATE INDEX idx_zendesk_tickets_updated ON zendesk_tickets(zendesk_updated_at DESC);

-- Trigger for updated_at
CREATE TRIGGER update_zendesk_tickets_updated_at
    BEFORE UPDATE ON zendesk_tickets
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Sync cursor table for tracking last sync
CREATE TABLE zendesk_sync_cursors (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    cursor_type TEXT NOT NULL UNIQUE,  -- 'tickets', 'organizations', etc.
    last_sync_at TIMESTAMPTZ,
    last_cursor TEXT,  -- For pagination or incremental sync
    records_synced BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER update_zendesk_sync_cursors_updated_at
    BEFORE UPDATE ON zendesk_sync_cursors
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Initialize sync cursor
INSERT INTO zendesk_sync_cursors (cursor_type, records_synced) VALUES ('tickets', 0);
