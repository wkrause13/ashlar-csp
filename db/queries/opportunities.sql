-- name: GetOpportunityBySourceID :one
SELECT * FROM opportunities
WHERE source = $1 AND source_id = $2
LIMIT 1;

-- name: GetOpportunityByID :one
SELECT * FROM opportunities
WHERE id = $1
LIMIT 1;

-- name: ListOpportunities :many
SELECT * FROM opportunities
ORDER BY close_date DESC
LIMIT $1 OFFSET $2;

-- name: ListOpportunitiesByCompany :many
SELECT * FROM opportunities
WHERE company_id = $1
ORDER BY close_date DESC;

-- name: UpsertOpportunity :one
INSERT INTO opportunities (
    source, source_id, sf_last_modified, raw, sf_is_deleted,
    company_id, company_source_id,
    name, stage_name, arr, term_start_date, term_end_date, close_date,
    term_months, owner_source_id, incremental_value, custom_fields
)
VALUES (
    $1, $2, $3, $4, $5,
    $6, $7,
    $8, $9, $10, $11, $12, $13,
    $14, $15, $16, $17
)
ON CONFLICT (source, source_id)
DO UPDATE SET
    sf_last_modified = EXCLUDED.sf_last_modified,
    raw = EXCLUDED.raw,
    sf_is_deleted = EXCLUDED.sf_is_deleted,
    company_id = EXCLUDED.company_id,
    company_source_id = EXCLUDED.company_source_id,
    name = EXCLUDED.name,
    stage_name = EXCLUDED.stage_name,
    arr = EXCLUDED.arr,
    term_start_date = EXCLUDED.term_start_date,
    term_end_date = EXCLUDED.term_end_date,
    close_date = EXCLUDED.close_date,
    term_months = EXCLUDED.term_months,
    owner_source_id = EXCLUDED.owner_source_id,
    incremental_value = EXCLUDED.incremental_value,
    custom_fields = EXCLUDED.custom_fields,
    updated_at = NOW()
RETURNING *;

-- name: UpdateOpportunityCustomFields :one
-- Update custom_fields for an opportunity using deep merge
UPDATE opportunities
SET custom_fields = custom_fields || $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: LinkOpportunityToCompany :exec
UPDATE opportunities
SET company_id = $1
WHERE company_source_id = $2 AND company_id IS NULL;

-- name: CountOpportunities :one
SELECT COUNT(*) FROM opportunities;

-- name: GetActiveARRByCompany :one
-- Get the sum of ARR for all active Closed Won opportunities for a specific company
-- Active means: stage is Closed Won, term_start_date <= today, term_end_date >= today
SELECT COALESCE(SUM(arr), 0)::numeric as total_arr
FROM opportunities
WHERE company_id = $1
  AND stage_name = 'Closed Won'
  AND term_start_date <= CURRENT_DATE
  AND term_end_date >= CURRENT_DATE;

-- name: GetAllCompaniesActiveARR :many
-- Get the sum of ARR for all active Closed Won opportunities grouped by company
-- Active means: stage is Closed Won, term_start_date <= today, term_end_date >= today
SELECT company_id, COALESCE(SUM(arr), 0)::numeric as total_arr
FROM opportunities
WHERE stage_name = 'Closed Won'
  AND company_id IS NOT NULL
  AND term_start_date <= CURRENT_DATE
  AND term_end_date >= CURRENT_DATE
GROUP BY company_id;

-- name: SearchOpportunities :many
SELECT o.id, o.name, o.stage_name, o.arr, o.company_id
FROM opportunities o
JOIN companies c ON c.id = o.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
  AND o.name ILIKE '%' || $1 || '%'
ORDER BY o.close_date DESC
LIMIT $2;

-- name: GetUpcomingRenewalsByCompany :many
-- Get upcoming renewals: Closed Won opportunities where term_end_date >= today
-- Ordered by term_end_date ascending (soonest first)
SELECT id, name, arr, term_start_date, term_end_date
FROM opportunities
WHERE company_id = $1
  AND stage_name = 'Closed Won'
  AND term_start_date <= CURRENT_DATE
  AND term_end_date >= CURRENT_DATE
ORDER BY term_end_date ASC;

-- name: GetActiveProductsByCompany :many
-- Get distinct product names from active Closed Won opportunities
-- Active means: term_start_date <= today, term_end_date >= today
SELECT DISTINCT name
FROM opportunities
WHERE company_id = $1
  AND stage_name = 'Closed Won'
  AND term_start_date <= CURRENT_DATE
  AND term_end_date >= CURRENT_DATE
ORDER BY name;
