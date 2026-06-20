-- Add bug report extraction fields to environment_clusters
ALTER TABLE environment_clusters
    ADD COLUMN cni TEXT,
    ADD COLUMN cni_version TEXT,
    ADD COLUMN container_runtime TEXT,
    ADD COLUMN architecture TEXT,
    ADD COLUMN instance_types TEXT[],
    ADD COLUMN proxy_count INT,
    ADD COLUMN sidecar_count INT,
    ADD COLUMN gateway_count INT,
    ADD COLUMN ztunnel_count INT,
    ADD COLUMN api_server_url TEXT,
    ADD COLUMN snapshot_date DATE,
    ADD COLUMN source_ticket_id TEXT;

-- Add bug report extraction fields to environment_products
ALTER TABLE environment_products
    ADD COLUMN dataplane_mode TEXT,
    ADD COLUMN mtls_mode TEXT,
    ADD COLUMN outbound_policy TEXT,
    ADD COLUMN dns_capture BOOLEAN,
    ADD COLUMN ambient_enabled BOOLEAN,
    ADD COLUMN tracing_provider TEXT,
    ADD COLUMN source_ticket_id TEXT;

-- Feature usage tracking from CRD inventories
CREATE TABLE environment_feature_usage (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id   UUID NOT NULL REFERENCES account_environments(id) ON DELETE CASCADE,
    category         TEXT NOT NULL,
    feature_name     TEXT NOT NULL,
    resource_count   INT NOT NULL,
    last_seen_at     DATE NOT NULL,
    source_ticket_id TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(environment_id, feature_name)
);

CREATE INDEX idx_environment_feature_usage_env ON environment_feature_usage(environment_id);

-- Add unique constraints for upsert support during ingestion
CREATE UNIQUE INDEX IF NOT EXISTS idx_environment_clusters_env_name ON environment_clusters(environment_id, name);
CREATE UNIQUE INDEX IF NOT EXISTS idx_environment_products_env_name ON environment_products(environment_id, product_name);
