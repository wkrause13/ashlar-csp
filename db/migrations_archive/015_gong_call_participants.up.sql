-- Create table to link Gong call participants to end users
CREATE TABLE IF NOT EXISTS gong_call_participants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    gong_call_id UUID NOT NULL REFERENCES gong_calls(id) ON DELETE CASCADE,

    -- Gong participant data
    gong_party_id TEXT NOT NULL,
    speaker_id TEXT,
    email TEXT,
    name TEXT,
    title TEXT,
    affiliation TEXT, -- Internal, External, Unknown

    -- Link to end user (if matched)
    end_user_id UUID REFERENCES end_users(id) ON DELETE SET NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Unique constraint: one participant per call
    UNIQUE(gong_call_id, gong_party_id)
);

-- Indexes for efficient querying
CREATE INDEX IF NOT EXISTS idx_gong_call_participants_call_id ON gong_call_participants(gong_call_id);
CREATE INDEX IF NOT EXISTS idx_gong_call_participants_end_user_id ON gong_call_participants(end_user_id);
CREATE INDEX IF NOT EXISTS idx_gong_call_participants_email ON gong_call_participants(email);
