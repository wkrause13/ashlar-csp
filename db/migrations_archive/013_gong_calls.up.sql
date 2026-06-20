-- Create table for Gong calls
CREATE TABLE IF NOT EXISTS gong_calls (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    gong_call_id TEXT NOT NULL UNIQUE,
    title TEXT,
    started_at TIMESTAMPTZ,
    duration_seconds INTEGER,
    direction TEXT,
    scope TEXT,
    media TEXT,
    language TEXT,
    url TEXT,

    -- AI Summary fields
    brief TEXT,
    highlights TEXT[],
    outline JSONB,
    action_items JSONB,

    -- Participants
    primary_user_id TEXT,
    primary_user_email TEXT,
    primary_user_name TEXT,
    parties JSONB,

    -- Company linking
    company_id UUID REFERENCES companies(id),

    -- Metadata
    raw JSONB,
    synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Create indexes for efficient querying
CREATE INDEX IF NOT EXISTS idx_gong_calls_gong_call_id ON gong_calls(gong_call_id);
CREATE INDEX IF NOT EXISTS idx_gong_calls_started_at ON gong_calls(started_at);
CREATE INDEX IF NOT EXISTS idx_gong_calls_company_id ON gong_calls(company_id);
CREATE INDEX IF NOT EXISTS idx_gong_calls_primary_user_email ON gong_calls(primary_user_email);
CREATE INDEX IF NOT EXISTS idx_gong_calls_synced_at ON gong_calls(synced_at);

-- Add trigger for updated_at
CREATE OR REPLACE FUNCTION update_gong_calls_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trigger_gong_calls_updated_at ON gong_calls;
CREATE TRIGGER trigger_gong_calls_updated_at
    BEFORE UPDATE ON gong_calls
    FOR EACH ROW
    EXECUTE FUNCTION update_gong_calls_updated_at();

-- Add sync cursor for Gong calls
INSERT INTO sync_cursors (object_name, last_modified_cursor, records_synced)
VALUES ('GongCall', '1970-01-01T00:00:00Z', 0)
ON CONFLICT (object_name) DO NOTHING;
