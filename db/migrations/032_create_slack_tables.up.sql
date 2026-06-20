-- Channel-to-company mappings (admin-maintained)
CREATE TABLE slack_channel_mappings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    channel_id VARCHAR(20) NOT NULL UNIQUE,
    channel_name VARCHAR(255),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_slack_channel_mappings_company ON slack_channel_mappings(company_id);
CREATE INDEX idx_slack_channel_mappings_active ON slack_channel_mappings(is_active) WHERE is_active = true;

-- Synced messages
CREATE TABLE slack_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    channel_id VARCHAR(20) NOT NULL,
    message_ts VARCHAR(50) NOT NULL,
    thread_ts VARCHAR(50),
    company_id UUID REFERENCES companies(id) ON DELETE SET NULL,
    author_slack_id VARCHAR(20),
    author_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    author_name VARCHAR(255),
    author_email VARCHAR(255),
    content TEXT,
    attachments JSONB,
    is_ticketed BOOLEAN NOT NULL DEFAULT false,
    occurred_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(channel_id, message_ts)
);

CREATE INDEX idx_slack_messages_company ON slack_messages(company_id);
CREATE INDEX idx_slack_messages_channel ON slack_messages(channel_id);
CREATE INDEX idx_slack_messages_thread ON slack_messages(channel_id, thread_ts) WHERE thread_ts IS NOT NULL;
CREATE INDEX idx_slack_messages_occurred ON slack_messages(occurred_at);
CREATE INDEX idx_slack_messages_ticketed ON slack_messages(is_ticketed) WHERE is_ticketed = true;

-- Event cursor for catch-up sync
CREATE TABLE slack_event_cursors (
    id INTEGER PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    last_event_ts TIMESTAMPTZ,
    last_catch_up_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Initialize singleton row
INSERT INTO slack_event_cursors (id) VALUES (1);

-- Trigger to auto-delete interactions when slack_message is deleted
CREATE OR REPLACE FUNCTION delete_slack_message_interactions()
RETURNS TRIGGER AS $$
BEGIN
    DELETE FROM interactions
    WHERE source_type = 'slack_message'
    AND source_record_id = OLD.id;
    RETURN OLD;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_delete_slack_message_interactions
BEFORE DELETE ON slack_messages
FOR EACH ROW
EXECUTE FUNCTION delete_slack_message_interactions();
