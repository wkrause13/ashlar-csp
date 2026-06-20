-- Renewals Queries
-- These queries support the CSM Renewals Tracking Page feature

-- name: ListRenewals :many
-- Get accounts with renewals, including past-due and upcoming
-- Joins companies with their nearest renewal from opportunities, prioritizing upcoming then most recent past
-- Includes current customers AND churned (Ex-Customer) accounts so the timeline can look backwards
-- Includes: account name, ARR, renewal date, days until renewal, health score, CSM owner, churned flag
SELECT
    c.id,
    c.source_id,
    c.name,
    c.csm_owner,
    c.csm_health_score,
    c.csm_renewal_notes,
    c.csm_renewal_notes_updated_at,
    c.csm_churn_expected,
    c.csm_expansion_expected,
    c.csm_commercial_responsibility,
    o.term_end_date as next_renewal_date,
    (o.term_end_date - CURRENT_DATE)::int as days_until_renewal,
    -- Active ARR for live accounts; for churned/past-only accounts fall back to the ARR of the term that ended
    (CASE WHEN active_arr.total_arr > 0 THEN active_arr.total_arr ELSE renewal_arr.term_arr END)::numeric as closed_won_arr,
    COALESCE(LOWER(TRIM(c.raw->>'Type')) = 'ex-customer', false)::boolean as is_ex_customer
FROM companies c
INNER JOIN LATERAL (
    -- Get the nearest renewal for each company (upcoming first, otherwise most recent past)
    SELECT term_end_date
    FROM opportunities
    WHERE company_id = c.id
      AND stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date IS NOT NULL
    ORDER BY
      CASE WHEN term_end_date >= CURRENT_DATE THEN 0 ELSE 1 END,
      CASE WHEN term_end_date >= CURRENT_DATE THEN term_end_date END ASC,
      CASE WHEN term_end_date < CURRENT_DATE THEN term_end_date END DESC
    LIMIT 1
) o ON true
LEFT JOIN LATERAL (
    -- Total currently-active ARR for each company
    SELECT COALESCE(SUM(arr), 0) as total_arr
    FROM opportunities
    WHERE company_id = c.id
      AND stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
) active_arr ON true
LEFT JOIN LATERAL (
    -- ARR of the term up for renewal at the matched date (co-terminous lines summed)
    SELECT COALESCE(SUM(arr), 0) as term_arr
    FROM opportunities
    WHERE company_id = c.id
      AND stage_name = 'Closed Won'
      AND term_end_date = o.term_end_date
) renewal_arr ON true
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) IN ('customer', 'ex-customer')
ORDER BY
    (CASE WHEN o.term_end_date >= CURRENT_DATE THEN 0 ELSE 1 END),
    CASE WHEN o.term_end_date >= CURRENT_DATE THEN o.term_end_date END ASC,
    CASE WHEN o.term_end_date < CURRENT_DATE THEN o.term_end_date END DESC
LIMIT sqlc.arg(limit_val)::int OFFSET sqlc.arg(offset_val)::int;

-- name: CountRenewals :one
-- Count total accounts with renewals (for pagination)
SELECT COUNT(DISTINCT c.id)
FROM companies c
INNER JOIN opportunities o ON o.company_id = c.id
    AND o.stage_name = 'Closed Won'
    AND o.term_start_date <= CURRENT_DATE
    AND o.term_end_date IS NOT NULL
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) IN ('customer', 'ex-customer');

-- name: ListRenewalsFiltered :many
-- Get accounts with renewals with filtering support
-- Filters: csm_owner, health_score range, date range, search
-- Includes current customers AND churned (Ex-Customer) accounts
SELECT
    c.id,
    c.source_id,
    c.name,
    c.csm_owner,
    c.csm_health_score,
    c.csm_renewal_notes,
    c.csm_renewal_notes_updated_at,
    c.csm_churn_expected,
    c.csm_expansion_expected,
    c.csm_commercial_responsibility,
    o.term_end_date as next_renewal_date,
    (o.term_end_date - CURRENT_DATE)::int as days_until_renewal,
    -- Active ARR for live accounts; for churned/past-only accounts fall back to the ARR of the term that ended
    (CASE WHEN active_arr.total_arr > 0 THEN active_arr.total_arr ELSE renewal_arr.term_arr END)::numeric as closed_won_arr,
    COALESCE(LOWER(TRIM(c.raw->>'Type')) = 'ex-customer', false)::boolean as is_ex_customer
FROM companies c
INNER JOIN LATERAL (
    -- Get the nearest renewal for each company (upcoming first, otherwise most recent past)
    SELECT term_end_date
    FROM opportunities
    WHERE company_id = c.id
      AND stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date IS NOT NULL
      -- Date range filters on renewal date
      AND (sqlc.narg(date_from)::date IS NULL OR term_end_date >= sqlc.narg(date_from)::date)
      AND (sqlc.narg(date_to)::date IS NULL OR term_end_date <= sqlc.narg(date_to)::date)
    ORDER BY
      CASE WHEN term_end_date >= CURRENT_DATE THEN 0 ELSE 1 END,
      CASE WHEN term_end_date >= CURRENT_DATE THEN term_end_date END ASC,
      CASE WHEN term_end_date < CURRENT_DATE THEN term_end_date END DESC
    LIMIT 1
) o ON true
LEFT JOIN LATERAL (
    -- Total currently-active ARR for each company
    SELECT COALESCE(SUM(arr), 0) as total_arr
    FROM opportunities
    WHERE company_id = c.id
      AND stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
) active_arr ON true
LEFT JOIN LATERAL (
    -- ARR of the term up for renewal at the matched date (co-terminous lines summed)
    SELECT COALESCE(SUM(arr), 0) as term_arr
    FROM opportunities
    WHERE company_id = c.id
      AND stage_name = 'Closed Won'
      AND term_end_date = o.term_end_date
) renewal_arr ON true
WHERE
    LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) IN ('customer', 'ex-customer')
    -- CSM owner filter
    AND (sqlc.narg(csm_owner)::text IS NULL OR c.csm_owner = sqlc.narg(csm_owner)::text)
    -- Health score filter (single value or range)
    AND (sqlc.narg(health_score_min)::int IS NULL OR c.csm_health_score >= sqlc.narg(health_score_min)::int)
    AND (sqlc.narg(health_score_max)::int IS NULL OR c.csm_health_score <= sqlc.narg(health_score_max)::int)
    -- Search filter on company name
    AND (sqlc.narg(search)::text IS NULL OR c.name ILIKE '%' || sqlc.narg(search)::text || '%')
ORDER BY
    (CASE WHEN o.term_end_date >= CURRENT_DATE THEN 0 ELSE 1 END),
    CASE WHEN o.term_end_date >= CURRENT_DATE THEN o.term_end_date END ASC,
    CASE WHEN o.term_end_date < CURRENT_DATE THEN o.term_end_date END DESC
LIMIT sqlc.arg(limit_val)::int OFFSET sqlc.arg(offset_val)::int;

-- name: CountRenewalsFiltered :one
-- Count total accounts with renewals matching filters (for pagination)
SELECT COUNT(DISTINCT c.id)
FROM companies c
INNER JOIN opportunities o ON o.company_id = c.id
    AND o.stage_name = 'Closed Won'
    AND o.term_start_date <= CURRENT_DATE
    AND o.term_end_date IS NOT NULL
    AND (sqlc.narg(date_from)::date IS NULL OR o.term_end_date >= sqlc.narg(date_from)::date)
    AND (sqlc.narg(date_to)::date IS NULL OR o.term_end_date <= sqlc.narg(date_to)::date)
WHERE
    LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) IN ('customer', 'ex-customer')
    -- CSM owner filter
    AND (sqlc.narg(csm_owner)::text IS NULL OR c.csm_owner = sqlc.narg(csm_owner)::text)
    AND (sqlc.narg(health_score_min)::int IS NULL OR c.csm_health_score >= sqlc.narg(health_score_min)::int)
    AND (sqlc.narg(health_score_max)::int IS NULL OR c.csm_health_score <= sqlc.narg(health_score_max)::int)
    AND (sqlc.narg(search)::text IS NULL OR c.name ILIKE '%' || sqlc.narg(search)::text || '%');

-- name: GetRenewalsFilterOptions :one
-- Get distinct values for filter dropdowns
-- Returns CSM owners who have accounts with renewals (current customers and churned accounts)
SELECT
    COALESCE(
        json_agg(DISTINCT c.csm_owner ORDER BY c.csm_owner)
        FILTER (WHERE c.csm_owner IS NOT NULL AND c.csm_owner != ''),
        '[]'::json
    ) as csm_owners
FROM companies c
INNER JOIN opportunities o ON o.company_id = c.id
    AND o.stage_name = 'Closed Won'
    AND o.term_start_date <= CURRENT_DATE
    AND o.term_end_date IS NOT NULL
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) IN ('customer', 'ex-customer');
