DROP INDEX IF EXISTS idx_environment_products_env_name;
DROP INDEX IF EXISTS idx_environment_clusters_env_name;

DROP TABLE IF EXISTS environment_feature_usage;

ALTER TABLE environment_products
    DROP COLUMN IF EXISTS dataplane_mode,
    DROP COLUMN IF EXISTS mtls_mode,
    DROP COLUMN IF EXISTS outbound_policy,
    DROP COLUMN IF EXISTS dns_capture,
    DROP COLUMN IF EXISTS ambient_enabled,
    DROP COLUMN IF EXISTS tracing_provider,
    DROP COLUMN IF EXISTS source_ticket_id;

ALTER TABLE environment_clusters
    DROP COLUMN IF EXISTS cni,
    DROP COLUMN IF EXISTS cni_version,
    DROP COLUMN IF EXISTS container_runtime,
    DROP COLUMN IF EXISTS architecture,
    DROP COLUMN IF EXISTS instance_types,
    DROP COLUMN IF EXISTS proxy_count,
    DROP COLUMN IF EXISTS sidecar_count,
    DROP COLUMN IF EXISTS gateway_count,
    DROP COLUMN IF EXISTS ztunnel_count,
    DROP COLUMN IF EXISTS api_server_url,
    DROP COLUMN IF EXISTS snapshot_date,
    DROP COLUMN IF EXISTS source_ticket_id;
