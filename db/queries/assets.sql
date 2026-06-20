-- name: GetAssetBySourceID :one
SELECT * FROM assets
WHERE source = $1 AND source_id = $2
LIMIT 1;

-- name: GetAssetByID :one
SELECT * FROM assets
WHERE id = $1
LIMIT 1;

-- name: ListAssets :many
SELECT * FROM assets
ORDER BY contracted_date DESC
LIMIT $1 OFFSET $2;

-- name: ListAssetsByCompany :many
SELECT * FROM assets
WHERE company_id = $1
ORDER BY contracted_date DESC;

-- name: UpsertAsset :one
INSERT INTO assets (
    source, source_id, sf_last_modified, raw, sf_is_deleted,
    company_id, company_source_id,
    family_name, contracted_date, production_status, production_mvp_date, production_full_scale_date,
    not_for_production, non_production_days,
    api_call_utilization, api_calls_entitled_millions, api_calls_utilized_millions,
    cluster_utilization, clusters_entitled, clusters_utilized,
    small_cluster_utilization, small_clusters_entitled, small_clusters_utilized,
    core_utilization, cores_entitled, cores_utilized,
    hours_entitled, hours_utilization, hours_utilized,
    license_utilization, licenses_entitled, licenses_utilized,
    overall_utilization, custom_fields
)
VALUES (
    $1, $2, $3, $4, $5,
    $6, $7,
    $8, $9, $10, $11, $12,
    $13, $14,
    $15, $16, $17,
    $18, $19, $20,
    $21, $22, $23,
    $24, $25, $26,
    $27, $28, $29,
    $30, $31, $32,
    $33, $34
)
ON CONFLICT (source, source_id)
DO UPDATE SET
    sf_last_modified = EXCLUDED.sf_last_modified,
    raw = EXCLUDED.raw,
    sf_is_deleted = EXCLUDED.sf_is_deleted,
    company_id = EXCLUDED.company_id,
    company_source_id = EXCLUDED.company_source_id,
    family_name = EXCLUDED.family_name,
    contracted_date = EXCLUDED.contracted_date,
    production_status = EXCLUDED.production_status,
    production_mvp_date = EXCLUDED.production_mvp_date,
    production_full_scale_date = EXCLUDED.production_full_scale_date,
    not_for_production = EXCLUDED.not_for_production,
    non_production_days = EXCLUDED.non_production_days,
    api_call_utilization = EXCLUDED.api_call_utilization,
    api_calls_entitled_millions = EXCLUDED.api_calls_entitled_millions,
    api_calls_utilized_millions = EXCLUDED.api_calls_utilized_millions,
    cluster_utilization = EXCLUDED.cluster_utilization,
    clusters_entitled = EXCLUDED.clusters_entitled,
    clusters_utilized = EXCLUDED.clusters_utilized,
    small_cluster_utilization = EXCLUDED.small_cluster_utilization,
    small_clusters_entitled = EXCLUDED.small_clusters_entitled,
    small_clusters_utilized = EXCLUDED.small_clusters_utilized,
    core_utilization = EXCLUDED.core_utilization,
    cores_entitled = EXCLUDED.cores_entitled,
    cores_utilized = EXCLUDED.cores_utilized,
    hours_entitled = EXCLUDED.hours_entitled,
    hours_utilization = EXCLUDED.hours_utilization,
    hours_utilized = EXCLUDED.hours_utilized,
    license_utilization = EXCLUDED.license_utilization,
    licenses_entitled = EXCLUDED.licenses_entitled,
    licenses_utilized = EXCLUDED.licenses_utilized,
    overall_utilization = EXCLUDED.overall_utilization,
    custom_fields = EXCLUDED.custom_fields,
    updated_at = NOW()
RETURNING *;

-- name: UpdateAssetCustomFields :one
-- Update custom_fields for an asset using deep merge
UPDATE assets
SET custom_fields = custom_fields || $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateAssetFields :one
-- Update production fields for an asset (used for bidirectional sync edits)
UPDATE assets
SET
    production_status = COALESCE(sqlc.narg('production_status'), production_status),
    production_mvp_date = COALESCE(sqlc.narg('production_mvp_date'), production_mvp_date),
    production_full_scale_date = COALESCE(sqlc.narg('production_full_scale_date'), production_full_scale_date),
    updated_at = NOW()
WHERE id = @id
RETURNING *;

-- name: LinkAssetToCompany :exec
UPDATE assets
SET company_id = $1
WHERE company_source_id = $2 AND company_id IS NULL;

-- name: CountAssets :one
SELECT COUNT(*) FROM assets;
