-- Audit Log Table
-- Tracks all write operations performed by authenticated users

CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    -- User who performed the action
    user_email TEXT NOT NULL,
    user_name TEXT,

    -- Action details
    action TEXT NOT NULL,           -- e.g., "create", "update", "delete", "login", "logout"
    resource_type TEXT NOT NULL,    -- e.g., "task", "company", "view", "auth"
    resource_id TEXT,               -- ID of the affected resource (nullable for auth events)
    resource_name TEXT,             -- Human-readable name for context

    -- Additional context
    details JSONB,                  -- Additional context (changes, old/new values, etc.)

    -- Request metadata
    ip_address TEXT,
    user_agent TEXT,

    -- Timestamp
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Indexes for efficient querying
CREATE INDEX idx_audit_logs_user ON audit_logs(user_email);
CREATE INDEX idx_audit_logs_action ON audit_logs(action);
CREATE INDEX idx_audit_logs_resource_type ON audit_logs(resource_type);
CREATE INDEX idx_audit_logs_resource ON audit_logs(resource_type, resource_id);
CREATE INDEX idx_audit_logs_created ON audit_logs(created_at DESC);

-- Composite index for common query patterns
CREATE INDEX idx_audit_logs_user_created ON audit_logs(user_email, created_at DESC);
