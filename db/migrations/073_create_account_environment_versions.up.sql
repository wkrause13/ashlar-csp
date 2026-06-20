-- 073_create_account_environment_versions.up.sql
CREATE TABLE account_environment_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id UUID NOT NULL REFERENCES account_environments(id) ON DELETE CASCADE,
    version_number INT NOT NULL,
    snapshot JSONB NOT NULL,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by_user_id UUID REFERENCES users(id),
    UNIQUE (environment_id, version_number)
);

CREATE INDEX idx_env_versions_env
    ON account_environment_versions(environment_id, version_number DESC);

COMMENT ON TABLE account_environment_versions IS 'Per-save JSONB snapshots of an environment plus its products and clusters.';
COMMENT ON COLUMN account_environment_versions.snapshot IS 'Shape: {"environment": {...}, "products": [...], "clusters": [...]}';
