-- Users table for company employees (Solo.io staff)
-- Separate from auth - represents all employees, not just those who log in
-- Can be synced from Salesforce and/or created via SSO login

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    -- Source tracking (for Salesforce sync)
    source TEXT NOT NULL DEFAULT 'salesforce',
    source_id TEXT,  -- Salesforce User ID

    -- Core fields
    email TEXT NOT NULL UNIQUE,
    name TEXT,
    first_name TEXT,
    last_name TEXT,
    title TEXT,
    department TEXT,

    -- Profile picture (from SSO provider)
    picture_url TEXT,

    -- Status
    is_active BOOLEAN DEFAULT TRUE,

    -- Timestamps
    sf_last_modified TIMESTAMPTZ,
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Ensure unique Salesforce source_id when present
    CONSTRAINT users_source_unique UNIQUE NULLS NOT DISTINCT (source, source_id)
);

CREATE INDEX idx_users_email ON users(email);
CREATE INDEX idx_users_source_id ON users(source, source_id) WHERE source_id IS NOT NULL;
CREATE INDEX idx_users_is_active ON users(is_active) WHERE is_active = TRUE;

-- Trigger for updated_at
CREATE TRIGGER update_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Add owner columns to companies table
ALTER TABLE companies ADD COLUMN owner_name TEXT;
ALTER TABLE companies ADD COLUMN owner_user_id UUID REFERENCES users(id) ON DELETE SET NULL;

CREATE INDEX idx_companies_owner_user_id ON companies(owner_user_id) WHERE owner_user_id IS NOT NULL;
