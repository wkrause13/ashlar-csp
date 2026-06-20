-- name: GetCompanyBySourceID :one
SELECT * FROM companies
WHERE source = $1 AND source_id = $2
LIMIT 1;

-- name: GetCompanyBySourceIDPrefix :one
-- Matches by exact source_id or by 15-char prefix (Salesforce 15 vs 18 char IDs).
SELECT * FROM companies
WHERE source = $1 AND (source_id = $2 OR (length($2) >= 15 AND source_id LIKE $2 || '%'))
ORDER BY (source_id = $2) DESC
LIMIT 1;

-- name: GetCompanyByID :one
SELECT * FROM companies
WHERE id = $1
LIMIT 1;

-- name: ListCompanies :many
SELECT * FROM companies
ORDER BY name
LIMIT $1 OFFSET $2;

-- name: SearchCompanies :many
-- Includes both Customer and Ex-Customer accounts; Customers sort first so
-- Ex-Customer matches appear at the bottom of the global search dropdown.
SELECT * FROM companies
WHERE LOWER(TRIM(COALESCE(raw->>'Type', ''))) IN ('customer', 'ex-customer')
  AND (name ILIKE '%' || $1 || '%' OR source_id ILIKE '%' || $1 || '%')
ORDER BY
  CASE WHEN LOWER(TRIM(COALESCE(raw->>'Type', ''))) = 'customer' THEN 0 ELSE 1 END,
  name
LIMIT $2 OFFSET $3;

-- name: CountCompaniesSearch :one
SELECT COUNT(*) FROM companies
WHERE LOWER(TRIM(COALESCE(raw->>'Type', ''))) IN ('customer', 'ex-customer')
  AND (name ILIKE '%' || $1 || '%' OR source_id ILIKE '%' || $1 || '%');

-- name: UpsertCompany :one
INSERT INTO companies (
    source, source_id, sf_last_modified, raw, sf_is_deleted,
    name, website, description,
    icp_fire_label, icp_intent_label, icp_recency, icp_engagement_label, propensity_type, churn,
    business_use_cases, api_services_count, avg_throughput_rps, peak_throughput_rps,
    cluster_pool_size_cores, cloud_providers, observability_solutions,
    prod_licenses_purchased, prod_licenses_utilized,
    architecture_notes_profile_link, cs_comments, cs_top_30, next_cs_meeting_date, sync_cadence,
    cse_owner, region, billing_state, implementation_owner_role,
    corp_slack_channels, public_slack_channels,
    products_in_production, csa_owner, csm_owner, csm_owner_external_id, owner_email, features_utilized, success_plan_url,
    logo_usage, reference_assets_status, asset_notes,
    spiff_pt1_status_date, spiff_pt2_status_date, last_reference_status_change,
    production_status_notes, production_status, lifecycle_phase,
    territory_name, owner_business_area, account_rating,
    legal_notes, legal_notes_last_updated, csm_renewal_notes,
    company_domains, territory_region, geo_area_puddle,
    owner_name, owner_user_id,
    custom_fields
)
VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8,
    $9, $10, $11, $12, $13, $14,
    $15, $16, $17, $18,
    $19, $20, $21,
    $22, $23,
    $24, $25, $26, $27, $28,
    $29, $30, $31, $32,
    $33, $34,
    $35, $36, $37, $38, $39, $40, $41,
    $42, $43, $44,
    $45, $46, $47,
    $48, $49, $50,
    $51, $52, $53,
    $54, $55,
    $56, $57, $58,
    $59, $60, $61,
    $62
)
ON CONFLICT (source, source_id)
DO UPDATE SET
    sf_last_modified = EXCLUDED.sf_last_modified,
    raw = EXCLUDED.raw,
    sf_is_deleted = EXCLUDED.sf_is_deleted,
    -- Explicitly clear local_last_modified during sync to prevent trigger from setting it
    local_last_modified = NULL,
    name = EXCLUDED.name,
    website = EXCLUDED.website,
    description = EXCLUDED.description,
    icp_fire_label = EXCLUDED.icp_fire_label,
    icp_intent_label = EXCLUDED.icp_intent_label,
    icp_recency = EXCLUDED.icp_recency,
    icp_engagement_label = EXCLUDED.icp_engagement_label,
    propensity_type = EXCLUDED.propensity_type,
    churn = EXCLUDED.churn,
    business_use_cases = EXCLUDED.business_use_cases,
    api_services_count = EXCLUDED.api_services_count,
    avg_throughput_rps = EXCLUDED.avg_throughput_rps,
    peak_throughput_rps = EXCLUDED.peak_throughput_rps,
    cluster_pool_size_cores = EXCLUDED.cluster_pool_size_cores,
    cloud_providers = EXCLUDED.cloud_providers,
    observability_solutions = EXCLUDED.observability_solutions,
    prod_licenses_purchased = EXCLUDED.prod_licenses_purchased,
    prod_licenses_utilized = EXCLUDED.prod_licenses_utilized,
    architecture_notes_profile_link = EXCLUDED.architecture_notes_profile_link,
    cs_comments = EXCLUDED.cs_comments,
    cs_top_30 = EXCLUDED.cs_top_30,
    next_cs_meeting_date = EXCLUDED.next_cs_meeting_date,
    sync_cadence = EXCLUDED.sync_cadence,
    cse_owner = EXCLUDED.cse_owner,
    region = EXCLUDED.region,
    billing_state = EXCLUDED.billing_state,
    implementation_owner_role = EXCLUDED.implementation_owner_role,
    corp_slack_channels = EXCLUDED.corp_slack_channels,
    public_slack_channels = EXCLUDED.public_slack_channels,
    products_in_production = EXCLUDED.products_in_production,
    csa_owner = EXCLUDED.csa_owner,
    csm_owner = EXCLUDED.csm_owner,
    csm_owner_external_id = EXCLUDED.csm_owner_external_id,
    owner_email = EXCLUDED.owner_email,
    features_utilized = EXCLUDED.features_utilized,
    success_plan_url = EXCLUDED.success_plan_url,
    logo_usage = EXCLUDED.logo_usage,
    reference_assets_status = EXCLUDED.reference_assets_status,
    asset_notes = EXCLUDED.asset_notes,
    spiff_pt1_status_date = EXCLUDED.spiff_pt1_status_date,
    spiff_pt2_status_date = EXCLUDED.spiff_pt2_status_date,
    last_reference_status_change = EXCLUDED.last_reference_status_change,
    production_status_notes = EXCLUDED.production_status_notes,
    production_status = EXCLUDED.production_status,
    lifecycle_phase = EXCLUDED.lifecycle_phase,
    territory_name = EXCLUDED.territory_name,
    owner_business_area = EXCLUDED.owner_business_area,
    account_rating = EXCLUDED.account_rating,
    legal_notes = EXCLUDED.legal_notes,
    legal_notes_last_updated = EXCLUDED.legal_notes_last_updated,
    csm_renewal_notes = COALESCE(EXCLUDED.csm_renewal_notes, companies.csm_renewal_notes),
    company_domains = EXCLUDED.company_domains,
    territory_region = EXCLUDED.territory_region,
    geo_area_puddle = EXCLUDED.geo_area_puddle,
    owner_name = EXCLUDED.owner_name,
    owner_user_id = EXCLUDED.owner_user_id,
    custom_fields = EXCLUDED.custom_fields
RETURNING *;

-- name: UpdateCompanyCustomFields :one
-- Update custom_fields for a company using deep merge
-- Also sets local_last_modified to enable push to Salesforce
UPDATE companies
SET custom_fields = custom_fields || $2, updated_at = NOW(), local_last_modified = NOW()
WHERE id = $1
RETURNING *;

-- name: BatchUpdateCompanyCustomFields :exec
-- Batch update custom_fields for multiple companies
-- Also sets local_last_modified to enable push to Salesforce
-- $1: array of company IDs, $2: array of custom_fields JSONB
UPDATE companies AS c
SET
    custom_fields = c.custom_fields || v.custom_fields,
    updated_at = NOW(),
    local_last_modified = NOW()
FROM (
    SELECT unnest($1::uuid[]) AS id, unnest($2::jsonb[]) AS custom_fields
) AS v
WHERE c.id = v.id;

-- name: CountCompanies :one
SELECT COUNT(*) FROM companies;

-- name: GetCompaniesWithLocalChanges :many
-- Get companies where local_last_modified is set (meaning local changes were made)
SELECT * FROM companies
WHERE local_last_modified IS NOT NULL
ORDER BY local_last_modified ASC;

-- name: ClearLocalLastModified :exec
-- Clear local_last_modified after successfully pushing to Salesforce
UPDATE companies
SET local_last_modified = NULL
WHERE id = $1;

-- name: UpdateCompanyField :exec
-- Update a specific company field (used for local edits that should trigger local_last_modified)
-- This is a generic update that triggers the local_last_modified trigger
UPDATE companies
SET updated_at = NOW()
WHERE id = $1;

-- name: SetCompanyCSMRenewalNotesCache :exec
-- Update derived cache field without marking the company as locally modified (avoid SF push noise)
UPDATE companies
SET csm_renewal_notes = $2,
    csm_renewal_notes_updated_at = $3,
    updated_at = NOW()
WHERE id = $1;

-- name: ListCompanyDomains :many
-- Get all companies with their domains for email filtering.
-- Returns companies that have company_domains set OR a website.
-- Customer accounts are returned first so domain-collision tiebreaks
-- prefer routing to a Customer over a Prospect/Ex-Customer.
SELECT id, name, company_domains, website,
       LOWER(COALESCE(raw->>'Type', '')) AS account_type
FROM companies
WHERE (company_domains IS NOT NULL AND company_domains != '')
   OR (website IS NOT NULL AND website != '')
ORDER BY
  CASE WHEN LOWER(COALESCE(raw->>'Type', '')) = 'customer' THEN 0 ELSE 1 END,
  name;

-- name: ListCompanyIDsBySentimentAnalytics :many
-- Risk categories use Account Sentiment only (excludes zendesk_comment)
WITH account_source_weights AS (
    -- Account sentiment sources (excludes zendesk)
    SELECT 'gong_call'::text as source_type, 2.0::real as weight
    UNION ALL SELECT 'gmail_email', 1.0
    UNION ALL SELECT 'activity_log', 1.0
    UNION ALL SELECT 'calendar_event', 0.5
),
interaction_sentiments AS (
    SELECT
        ic.company_id,
        ic.source_type,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) as median_sentiment,
        EXP(-0.02 * EXTRACT(EPOCH FROM (NOW() - i.occurred_at)) / 86400.0)::real as recency_weight,
        DATE_TRUNC('week', i.occurred_at)::date as week
    FROM interaction_chunks ic
    JOIN interactions i ON ic.interaction_id = i.id
    WHERE ic.sentiment IS NOT NULL
      AND i.occurred_at >= NOW() - (sqlc.arg(days)::int || ' days')::interval
      AND i.occurred_at <= NOW()  -- Exclude future dates (e.g., recurring calendar events)
      AND ic.source_type != 'zendesk_comment'  -- Exclude zendesk for Account Sentiment
    GROUP BY ic.company_id, ic.source_type, i.occurred_at
),
account_sentiments AS (
    SELECT
        company_id,
        COALESCE(SUM(median_sentiment * COALESCE(asw.weight, 1.0) * recency_weight) /
         NULLIF(SUM(COALESCE(asw.weight, 1.0) * recency_weight), 0), 0)::real as avg_sentiment
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    GROUP BY company_id
    HAVING COUNT(*) >= 3
),
slopes AS (
    SELECT
        company_id,
        CASE
            WHEN COUNT(*) < 2 THEN 0
            ELSE (
                (COUNT(*) * SUM(row_num * bucket_sentiment) - SUM(row_num) * SUM(bucket_sentiment))::float /
                NULLIF((COUNT(*) * SUM(row_num * row_num) - SUM(row_num) * SUM(row_num))::float, 0)
            )::real
        END as slope_per_week
    FROM (
        SELECT
            company_id,
            AVG(median_sentiment) as bucket_sentiment,
            ROW_NUMBER() OVER (PARTITION BY company_id ORDER BY week ASC) - 1 as row_num
        FROM interaction_sentiments
        GROUP BY company_id, week
    ) numbered
    GROUP BY company_id
)
SELECT DISTINCT c.id
FROM companies c
INNER JOIN account_sentiments acct ON c.id = acct.company_id
LEFT JOIN slopes s ON c.id = s.company_id
WHERE
  CASE sqlc.arg(risk_category)::text
    WHEN 'critical' THEN acct.avg_sentiment < -0.3 OR (acct.avg_sentiment < -0.1 AND COALESCE(s.slope_per_week, 0) < -0.1)
    WHEN 'at_risk' THEN (acct.avg_sentiment >= -0.3 AND acct.avg_sentiment < -0.1) OR COALESCE(s.slope_per_week, 0) < -0.05
    WHEN 'healthy' THEN acct.avg_sentiment > 0.1 AND COALESCE(s.slope_per_week, 0) >= -0.05
    WHEN 'neutral' THEN acct.avg_sentiment >= -0.1 AND acct.avg_sentiment <= 0.1 AND COALESCE(s.slope_per_week, 0) >= -0.05
    WHEN 'improving' THEN COALESCE(s.slope_per_week, 0) > 0.05
    WHEN 'declining' THEN COALESCE(s.slope_per_week, 0) < -0.05
    WHEN 'stable' THEN COALESCE(s.slope_per_week, 0) >= -0.05 AND COALESCE(s.slope_per_week, 0) <= 0.05
  END;
