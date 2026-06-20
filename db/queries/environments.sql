-- name: ListEnvironmentsByCompany :many
SELECT e.*,
    u.name as updated_by_name
FROM account_environments e
LEFT JOIN users u ON e.updated_by_user_id = u.id
WHERE e.company_id = $1
ORDER BY
    e.is_production DESC,
    e.name;

-- name: GetEnvironment :one
SELECT e.*,
    u.name as updated_by_name
FROM account_environments e
LEFT JOIN users u ON e.updated_by_user_id = u.id
WHERE e.id = $1;

-- name: CreateEnvironment :one
INSERT INTO account_environments (company_id, name, cloud_provider, platform, kubernetes_version, node_count, mesh_size, call_volume_estimate, notes, updated_by_user_id, is_production, openshift_version)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: UpdateEnvironment :one
UPDATE account_environments SET
    name = COALESCE(sqlc.narg('name'), name),
    cloud_provider = COALESCE(sqlc.narg('cloud_provider'), cloud_provider),
    platform = COALESCE(sqlc.narg('platform'), platform),
    kubernetes_version = COALESCE(sqlc.narg('kubernetes_version'), kubernetes_version),
    node_count = COALESCE(sqlc.narg('node_count'), node_count),
    mesh_size = COALESCE(sqlc.narg('mesh_size'), mesh_size),
    call_volume_estimate = COALESCE(sqlc.narg('call_volume_estimate'), call_volume_estimate),
    notes = COALESCE(sqlc.narg('notes'), notes),
    is_production = COALESCE(sqlc.narg('is_production'), is_production),
    openshift_version = COALESCE(sqlc.narg('openshift_version'), openshift_version),
    updated_by_user_id = $2,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteEnvironment :exec
DELETE FROM account_environments WHERE id = $1;

-- name: ListProductsByEnvironment :many
SELECT p.*,
    u.name as updated_by_name
FROM environment_products p
LEFT JOIN users u ON p.updated_by_user_id = u.id
WHERE p.environment_id = $1
ORDER BY p.is_solo_product DESC, p.product_name;

-- name: CreateProduct :one
INSERT INTO environment_products (environment_id, product_name, product_version, distribution, is_solo_product, features, updated_by_user_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: UpdateProduct :one
UPDATE environment_products SET
    product_name = COALESCE(sqlc.narg('product_name'), product_name),
    product_version = COALESCE(sqlc.narg('product_version'), product_version),
    distribution = COALESCE(sqlc.narg('distribution'), distribution),
    is_solo_product = COALESCE(sqlc.narg('is_solo_product'), is_solo_product),
    features = COALESCE(sqlc.narg('features'), features),
    updated_by_user_id = $2,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteProduct :exec
DELETE FROM environment_products WHERE id = $1;

-- name: ListClustersByEnvironment :many
SELECT * FROM environment_clusters
WHERE environment_id = $1
ORDER BY name;

-- name: CreateCluster :one
INSERT INTO environment_clusters (
    environment_id, name, region, kubernetes_version, node_count, notes,
    cpu_cores, memory_gib, pod_count, namespace_count, call_volume_estimate
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: UpdateCluster :one
UPDATE environment_clusters SET
    name = COALESCE(sqlc.narg('name'), name),
    region = COALESCE(sqlc.narg('region'), region),
    kubernetes_version = COALESCE(sqlc.narg('kubernetes_version'), kubernetes_version),
    node_count = COALESCE(sqlc.narg('node_count'), node_count),
    notes = COALESCE(sqlc.narg('notes'), notes),
    cpu_cores = COALESCE(sqlc.narg('cpu_cores'), cpu_cores),
    memory_gib = COALESCE(sqlc.narg('memory_gib'), memory_gib),
    pod_count = COALESCE(sqlc.narg('pod_count'), pod_count),
    namespace_count = COALESCE(sqlc.narg('namespace_count'), namespace_count),
    call_volume_estimate = COALESCE(sqlc.narg('call_volume_estimate'), call_volume_estimate),
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteCluster :exec
DELETE FROM environment_clusters WHERE id = $1;

-- name: GetEnvironmentCompanyID :one
SELECT company_id FROM account_environments WHERE id = $1;

-- name: GetProductCompanyID :one
SELECT ae.company_id
FROM environment_products ep
JOIN account_environments ae ON ep.environment_id = ae.id
WHERE ep.id = $1;

-- name: GetClusterCompanyID :one
SELECT ae.company_id
FROM environment_clusters ec
JOIN account_environments ae ON ec.environment_id = ae.id
WHERE ec.id = $1;

-- name: GetEnvironmentIDForProduct :one
SELECT environment_id FROM environment_products WHERE id = $1;

-- name: GetEnvironmentIDForCluster :one
SELECT environment_id FROM environment_clusters WHERE id = $1;

-- name: ListProductsByCompanyEnvironments :many
SELECT p.*,
    u.name as updated_by_name
FROM environment_products p
LEFT JOIN users u ON p.updated_by_user_id = u.id
WHERE p.environment_id = ANY(@environment_ids::uuid[])
ORDER BY p.environment_id, p.is_solo_product DESC, p.product_name;

-- name: ListClustersByCompanyEnvironments :many
SELECT * FROM environment_clusters
WHERE environment_id = ANY(@environment_ids::uuid[])
ORDER BY environment_id, name;

-- name: ListTeamsByCompanyEnvironments :many
SELECT t.id, t.name, t.function, ate.relationship, ate.environment_id
FROM account_teams t
JOIN account_team_environments ate ON t.id = ate.team_id
WHERE ate.environment_id = ANY(@environment_ids::uuid[])
ORDER BY ate.environment_id, t.name;

-- ---------------------------------------------------------------------------
-- Bug report ingestion queries
-- ---------------------------------------------------------------------------

-- name: FindCompanyByName :one
SELECT id, name FROM companies WHERE LOWER(name) = LOWER($1);

-- name: UpsertClusterByName :one
INSERT INTO environment_clusters (
    environment_id, name, region, kubernetes_version, node_count, notes,
    cni, cni_version, container_runtime, architecture, instance_types,
    proxy_count, sidecar_count, gateway_count, ztunnel_count,
    api_server_url, snapshot_date, source_ticket_id
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10, $11,
    $12, $13, $14, $15,
    $16, $17, $18
)
ON CONFLICT (environment_id, name) DO UPDATE SET
    region = COALESCE(EXCLUDED.region, environment_clusters.region),
    kubernetes_version = COALESCE(EXCLUDED.kubernetes_version, environment_clusters.kubernetes_version),
    node_count = COALESCE(EXCLUDED.node_count, environment_clusters.node_count),
    cni = COALESCE(EXCLUDED.cni, environment_clusters.cni),
    cni_version = COALESCE(EXCLUDED.cni_version, environment_clusters.cni_version),
    container_runtime = COALESCE(EXCLUDED.container_runtime, environment_clusters.container_runtime),
    architecture = COALESCE(EXCLUDED.architecture, environment_clusters.architecture),
    instance_types = COALESCE(EXCLUDED.instance_types, environment_clusters.instance_types),
    proxy_count = COALESCE(EXCLUDED.proxy_count, environment_clusters.proxy_count),
    sidecar_count = COALESCE(EXCLUDED.sidecar_count, environment_clusters.sidecar_count),
    gateway_count = COALESCE(EXCLUDED.gateway_count, environment_clusters.gateway_count),
    ztunnel_count = COALESCE(EXCLUDED.ztunnel_count, environment_clusters.ztunnel_count),
    api_server_url = COALESCE(EXCLUDED.api_server_url, environment_clusters.api_server_url),
    snapshot_date = COALESCE(EXCLUDED.snapshot_date, environment_clusters.snapshot_date),
    source_ticket_id = COALESCE(EXCLUDED.source_ticket_id, environment_clusters.source_ticket_id),
    updated_at = NOW()
RETURNING *;

-- name: UpsertProductByName :one
INSERT INTO environment_products (
    environment_id, product_name, product_version, distribution, is_solo_product, features,
    dataplane_mode, mtls_mode, outbound_policy, dns_capture, ambient_enabled,
    tracing_provider, source_ticket_id
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10, $11,
    $12, $13
)
ON CONFLICT (environment_id, product_name) DO UPDATE SET
    product_version = COALESCE(EXCLUDED.product_version, environment_products.product_version),
    distribution = COALESCE(EXCLUDED.distribution, environment_products.distribution),
    is_solo_product = EXCLUDED.is_solo_product,
    features = COALESCE(EXCLUDED.features, environment_products.features),
    dataplane_mode = COALESCE(EXCLUDED.dataplane_mode, environment_products.dataplane_mode),
    mtls_mode = COALESCE(EXCLUDED.mtls_mode, environment_products.mtls_mode),
    outbound_policy = COALESCE(EXCLUDED.outbound_policy, environment_products.outbound_policy),
    dns_capture = COALESCE(EXCLUDED.dns_capture, environment_products.dns_capture),
    ambient_enabled = COALESCE(EXCLUDED.ambient_enabled, environment_products.ambient_enabled),
    tracing_provider = COALESCE(EXCLUDED.tracing_provider, environment_products.tracing_provider),
    source_ticket_id = COALESCE(EXCLUDED.source_ticket_id, environment_products.source_ticket_id),
    updated_at = NOW()
RETURNING *;

-- name: UpsertFeatureUsage :one
INSERT INTO environment_feature_usage (
    environment_id, category, feature_name, resource_count, last_seen_at, source_ticket_id
) VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (environment_id, feature_name) DO UPDATE SET
    category = EXCLUDED.category,
    resource_count = EXCLUDED.resource_count,
    last_seen_at = GREATEST(EXCLUDED.last_seen_at, environment_feature_usage.last_seen_at),
    source_ticket_id = COALESCE(EXCLUDED.source_ticket_id, environment_feature_usage.source_ticket_id),
    updated_at = NOW()
RETURNING *;

-- name: UpdateEnvironmentScaleMetrics :exec
UPDATE account_environments SET
    service_count = $2,
    deployment_count = $3,
    namespace_count = $4,
    workspace_count = $5,
    updated_at = NOW()
WHERE id = $1;

-- name: ListFeatureUsageByEnvironment :many
SELECT * FROM environment_feature_usage
WHERE environment_id = $1
ORDER BY category, resource_count DESC;

-- name: ListFeatureUsageByCompanyEnvironments :many
SELECT * FROM environment_feature_usage
WHERE environment_id = ANY(@environment_ids::uuid[])
ORDER BY environment_id, category, resource_count DESC;

-- ---------------------------------------------------------------------------
-- Revert support
-- ---------------------------------------------------------------------------

-- name: DeleteProductsByEnvironment :exec
DELETE FROM environment_products WHERE environment_id = $1;

-- name: DeleteClustersByEnvironment :exec
DELETE FROM environment_clusters WHERE environment_id = $1;

-- InsertProductSnapshot writes a product row with every persisted column so a
-- revert can restore the full snapshot, not just the subset CreateProduct
-- accepts. The id/created_at/updated_at are preserved from the snapshot to
-- keep history stable across revert cycles.
-- name: InsertProductSnapshot :one
INSERT INTO environment_products (
    id, environment_id, product_name, product_version, distribution,
    is_solo_product, features, created_at, updated_at, updated_by_user_id,
    dataplane_mode, mtls_mode, outbound_policy, dns_capture, ambient_enabled,
    tracing_provider, source_ticket_id
)
VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8, $9, $10,
    $11, $12, $13, $14, $15,
    $16, $17
)
RETURNING *;

-- InsertClusterSnapshot writes a cluster row with every persisted column so a
-- revert can restore the full snapshot losslessly. Mirrors
-- InsertProductSnapshot.
-- name: InsertClusterSnapshot :one
INSERT INTO environment_clusters (
    id, environment_id, name, region, kubernetes_version, node_count, notes,
    created_at, updated_at, cni, cni_version, container_runtime, architecture,
    instance_types, proxy_count, sidecar_count, gateway_count, ztunnel_count,
    api_server_url, snapshot_date, source_ticket_id,
    cpu_cores, memory_gib, pod_count, namespace_count, call_volume_estimate
)
VALUES (
    $1, $2, $3, $4, $5, $6, $7,
    $8, $9, $10, $11, $12, $13,
    $14, $15, $16, $17, $18,
    $19, $20, $21,
    $22, $23, $24, $25, $26
)
RETURNING *;
