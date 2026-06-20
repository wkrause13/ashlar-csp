-- Dashboard queries for CSM home page

-- name: ListCSMOwners :many
-- Get distinct CSM owners with account counts
SELECT
    c.csm_owner as name,
    COUNT(*)::int as account_count
FROM companies c
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND c.csm_owner IS NOT NULL
AND c.csm_owner != ''
GROUP BY c.csm_owner
ORDER BY c.csm_owner;

-- name: ListCSEOwners :many
-- Get distinct CSE owners with account counts
SELECT
    c.cse_owner as name,
    COUNT(*)::int as account_count
FROM companies c
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND c.cse_owner IS NOT NULL
AND c.cse_owner != ''
GROUP BY c.cse_owner
ORDER BY c.cse_owner;

-- name: ListCSAOwners :many
-- Get distinct CSA owners with account counts
SELECT
    c.csa_owner as name,
    COUNT(*)::int as account_count
FROM companies c
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND c.csa_owner IS NOT NULL
AND c.csa_owner != ''
GROUP BY c.csa_owner
ORDER BY c.csa_owner;

-- name: ListAccountOwners :many
-- Get distinct account owners (owner_name) with account counts
SELECT
    c.owner_name as name,
    COUNT(*)::int as account_count
FROM companies c
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND c.owner_name IS NOT NULL
AND c.owner_name != ''
GROUP BY c.owner_name
ORDER BY c.owner_name;

-- name: ListProductFamilyNames :many
-- Get distinct asset family names for the Products filter dropdown
SELECT DISTINCT family_name AS name
FROM assets
WHERE family_name IS NOT NULL
AND family_name != ''
ORDER BY family_name;

-- name: GetPortfolioSummaryFiltered :one
-- Get portfolio-level summary with optional CSM owner filter
SELECT
    COUNT(*)::int as total_accounts,
    COALESCE(SUM(arr.total_arr), 0)::numeric as total_arr,
    COUNT(*) FILTER (WHERE h.health_status = 'at_risk')::int as at_risk_count,
    COALESCE(SUM(arr.total_arr) FILTER (WHERE h.health_status = 'at_risk'), 0)::numeric as at_risk_arr,
    COUNT(*) FILTER (WHERE h.health_status = 'needs_attention')::int as needs_attention_count,
    COALESCE(SUM(arr.total_arr) FILTER (WHERE h.health_status = 'needs_attention'), 0)::numeric as needs_attention_arr,
    COUNT(*) FILTER (WHERE h.health_status = 'healthy')::int as healthy_count,
    COALESCE(SUM(arr.total_arr) FILTER (WHERE h.health_status = 'healthy'), 0)::numeric as healthy_arr
FROM companies c
JOIN account_health_status h ON c.id = h.company_id
LEFT JOIN (
    SELECT company_id, SUM(arr)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
    AND term_start_date <= CURRENT_DATE
    AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND ($1::text IS NULL OR c.csm_owner = $1);

-- name: GetOverdueTasksFiltered :many
-- Get overdue tasks with optional CSM owner filter
SELECT
    t.id,
    t.action as title,
    t.due_date,
    t.priority,
    t.company_id,
    c.name as company_name
FROM tasks t
JOIN companies c ON c.id = t.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND t.status NOT IN ('completed', 'cancelled')
AND t.due_date < NOW()
AND ($2::text IS NULL OR c.csm_owner = $2)
ORDER BY t.due_date ASC
LIMIT $1;

-- name: GetTasksDueThisWeekFiltered :many
-- Get tasks due within the next 7 days with optional CSM owner filter
SELECT
    t.id,
    t.action as title,
    t.due_date,
    t.priority,
    t.company_id,
    c.name as company_name
FROM tasks t
JOIN companies c ON c.id = t.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND t.status NOT IN ('completed', 'cancelled')
AND t.due_date >= NOW()
AND t.due_date <= NOW() + INTERVAL '7 days'
AND ($2::text IS NULL OR c.csm_owner = $2)
ORDER BY t.due_date ASC
LIMIT $1;

-- name: GetCriticalTicketsFiltered :many
-- Get critical/high priority open tickets with optional CSM owner filter
SELECT
    t.id,
    t.ticket_id,
    t.subject,
    t.priority,
    t.status,
    t.zendesk_created_at,
    t.company_id,
    c.name as company_name
FROM zendesk_tickets t
JOIN companies c ON c.id = t.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND t.status IN ('new', 'open', 'pending', 'hold')
AND t.priority IN ('urgent', 'high')
AND ($2::text IS NULL OR c.csm_owner = $2)
ORDER BY
    CASE t.priority WHEN 'urgent' THEN 1 ELSE 2 END,
    t.zendesk_created_at ASC
LIMIT $1;

-- name: GetChurnFlaggedAccountsFiltered :many
-- Get accounts with churn flag set to true with optional CSM owner filter
SELECT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr
FROM companies c
LEFT JOIN (
    SELECT company_id, SUM(arr)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
    AND term_start_date <= CURRENT_DATE
    AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND c.churn = true
AND ($2::text IS NULL OR c.csm_owner = $2)
ORDER BY arr.total_arr DESC NULLS LAST
LIMIT $1;

-- name: GetUpcomingMeetingsFiltered :many
-- Get upcoming meetings within the next 7 days with optional CSM owner filter
SELECT DISTINCT ON (e.event_id)
    e.id,
    e.title,
    e.start_time,
    e.end_time,
    e.company_id,
    c.name as company_name
FROM google_calendar_events e
JOIN companies c ON c.id = e.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND e.status != 'cancelled'
AND e.start_time >= NOW()
AND e.start_time <= NOW() + INTERVAL '7 days'
AND ($2::text IS NULL OR c.csm_owner = $2)
ORDER BY e.event_id, e.start_time ASC
LIMIT $1;

-- name: GetRenewalsPipelineFiltered :many
-- Get renewals grouped into 30/60/90/120 day buckets and health status with optional CSM owner filter
SELECT
    CASE
        WHEN o.term_end_date <= CURRENT_DATE + INTERVAL '30 days' THEN '30_days'
        WHEN o.term_end_date <= CURRENT_DATE + INTERVAL '60 days' THEN '60_days'
        WHEN o.term_end_date <= CURRENT_DATE + INTERVAL '90 days' THEN '90_days'
        ELSE '120_days'
    END as bucket,
    h.health_status,
    COUNT(DISTINCT o.company_id)::int as account_count,
    COALESCE(SUM(o.arr), 0)::numeric as total_arr
FROM opportunities o
JOIN companies c ON c.id = o.company_id
JOIN account_health_status h ON c.id = h.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND o.stage_name = 'Closed Won'
AND o.term_start_date <= CURRENT_DATE
AND o.term_end_date >= CURRENT_DATE
AND o.term_end_date <= CURRENT_DATE + INTERVAL '120 days'
AND ($1::text IS NULL OR c.csm_owner = $1)
GROUP BY bucket, h.health_status
ORDER BY bucket, h.health_status;

-- name: GetAtRiskAccountsFiltered :many
-- Get at-risk accounts with details and optional CSM owner filter
SELECT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    -- Last touch date (excludes future dates)
    (
        SELECT MAX(activity_date) FROM (
            SELECT received_at as activity_date FROM gmail_emails WHERE company_id = c.id AND received_at <= NOW()
            UNION ALL
            SELECT start_time FROM google_calendar_events WHERE company_id = c.id AND status != 'cancelled' AND start_time <= NOW()
            UNION ALL
            SELECT started_at FROM gong_calls WHERE company_id = c.id AND started_at <= NOW()
            UNION ALL
            SELECT l.activity_date
            FROM activity_logs l
            WHERE l.company_id = c.id
            AND l.activity_date <= NOW()
            AND EXISTS (
                SELECT 1
                FROM activity_log_external_attendees a
                WHERE a.activity_log_id = l.id
            )
        ) activities
    ) as last_touch,
    -- Next renewal
    (
        SELECT MIN(term_end_date)
        FROM opportunities
        WHERE company_id = c.id
        AND stage_name = 'Closed Won'
        AND term_start_date <= CURRENT_DATE
        AND term_end_date >= CURRENT_DATE
    ) as next_renewal,
    -- Critical ticket count
    (
        SELECT COUNT(*)
        FROM zendesk_tickets t
        WHERE t.company_id = c.id
        AND t.priority IN ('urgent', 'high')
        AND t.status IN ('new', 'open', 'pending', 'hold')
    )::int as critical_ticket_count,
    -- Overdue task count
    (
        SELECT COUNT(*)
        FROM tasks t
        WHERE t.company_id = c.id
        AND t.status NOT IN ('completed', 'cancelled')
        AND t.due_date < NOW()
    )::int as overdue_task_count,
    c.production_status,
    c.churn,
    h.health_status,
    h.csm_health_score,
    h.avg_sentiment,
    h.slope_per_week
FROM companies c
JOIN account_health_status h ON c.id = h.company_id
LEFT JOIN (
    SELECT company_id, SUM(arr)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
    AND term_start_date <= CURRENT_DATE
    AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND ($2::text IS NULL OR c.csm_owner = $2)
AND h.health_status IN ('at_risk', 'needs_attention')
ORDER BY
    CASE h.health_status WHEN 'at_risk' THEN 1 ELSE 2 END,
    arr.total_arr DESC NULLS LAST
LIMIT $1;

-- name: GetUpcomingRenewalsWithHealthFiltered :many
-- Get upcoming renewals with account health info and optional CSM owner filter
SELECT
    o.id,
    o.name as opportunity_name,
    o.arr,
    o.term_end_date,
    c.id as company_id,
    c.name as company_name,
    c.churn,
    c.production_status,
    h.health_status
FROM opportunities o
JOIN companies c ON c.id = o.company_id
JOIN account_health_status h ON c.id = h.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND o.stage_name = 'Closed Won'
AND o.term_start_date <= CURRENT_DATE
AND o.term_end_date >= CURRENT_DATE
AND o.term_end_date <= CURRENT_DATE + INTERVAL '90 days'
AND ($2::text IS NULL OR c.csm_owner = $2)
ORDER BY o.term_end_date ASC
LIMIT $1;

-- ============================================
-- Legacy queries without CSM filter (kept for backwards compatibility)
-- ============================================

-- name: GetPortfolioSummary :one
-- Get portfolio-level summary: total accounts, total ARR, and counts by health status
SELECT
    COUNT(*)::int as total_accounts,
    COALESCE(SUM(arr.total_arr), 0)::numeric as total_arr,
    COUNT(*) FILTER (WHERE h.health_status = 'at_risk')::int as at_risk_count,
    COALESCE(SUM(arr.total_arr) FILTER (WHERE h.health_status = 'at_risk'), 0)::numeric as at_risk_arr,
    COUNT(*) FILTER (WHERE h.health_status = 'needs_attention')::int as needs_attention_count,
    COALESCE(SUM(arr.total_arr) FILTER (WHERE h.health_status = 'needs_attention'), 0)::numeric as needs_attention_arr,
    COUNT(*) FILTER (WHERE h.health_status = 'healthy')::int as healthy_count,
    COALESCE(SUM(arr.total_arr) FILTER (WHERE h.health_status = 'healthy'), 0)::numeric as healthy_arr
FROM companies c
JOIN account_health_status h ON c.id = h.company_id
LEFT JOIN (
    SELECT company_id, SUM(arr)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
    AND term_start_date <= CURRENT_DATE
    AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer';

-- name: GetOverdueTasks :many
-- Get overdue tasks across all accounts
SELECT
    t.id,
    t.action as title,
    t.due_date,
    t.priority,
    t.company_id,
    c.name as company_name
FROM tasks t
JOIN companies c ON c.id = t.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND t.status NOT IN ('completed', 'cancelled')
AND t.due_date < NOW()
ORDER BY t.due_date ASC
LIMIT $1;

-- name: GetTasksDueThisWeek :many
-- Get tasks due within the next 7 days
SELECT
    t.id,
    t.action as title,
    t.due_date,
    t.priority,
    t.company_id,
    c.name as company_name
FROM tasks t
JOIN companies c ON c.id = t.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND t.status NOT IN ('completed', 'cancelled')
AND t.due_date >= NOW()
AND t.due_date <= NOW() + INTERVAL '7 days'
ORDER BY t.due_date ASC
LIMIT $1;

-- name: GetCriticalTickets :many
-- Get critical/high priority open tickets across all accounts
SELECT
    t.id,
    t.ticket_id,
    t.subject,
    t.priority,
    t.status,
    t.zendesk_created_at,
    t.company_id,
    c.name as company_name
FROM zendesk_tickets t
JOIN companies c ON c.id = t.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND t.status IN ('new', 'open', 'pending', 'hold')
AND t.priority IN ('urgent', 'high')
ORDER BY
    CASE t.priority WHEN 'urgent' THEN 1 ELSE 2 END,
    t.zendesk_created_at ASC
LIMIT $1;

-- name: GetChurnFlaggedAccounts :many
-- Get accounts with churn flag set to true
SELECT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr
FROM companies c
LEFT JOIN (
    SELECT company_id, SUM(arr)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
    AND term_start_date <= CURRENT_DATE
    AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND c.churn = true
ORDER BY arr.total_arr DESC NULLS LAST
LIMIT $1;

-- name: GetUpcomingMeetings :many
-- Get upcoming meetings within the next 7 days across all accounts
SELECT DISTINCT ON (e.event_id)
    e.id,
    e.title,
    e.start_time,
    e.end_time,
    e.company_id,
    c.name as company_name
FROM google_calendar_events e
JOIN companies c ON c.id = e.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND e.status != 'cancelled'
AND e.start_time >= NOW()
AND e.start_time <= NOW() + INTERVAL '7 days'
ORDER BY e.event_id, e.start_time ASC
LIMIT $1;

-- name: GetRenewalsPipeline :many
-- Get renewals grouped into 30/60/90/120 day buckets and CSM health score
SELECT
    CASE
        WHEN o.term_end_date <= CURRENT_DATE + INTERVAL '30 days' THEN '30_days'
        WHEN o.term_end_date <= CURRENT_DATE + INTERVAL '60 days' THEN '60_days'
        WHEN o.term_end_date <= CURRENT_DATE + INTERVAL '90 days' THEN '90_days'
        ELSE '120_days'
    END as bucket,
    CASE
        WHEN c.csm_health_score IN (1, 2) THEN 'at_risk'
        WHEN c.csm_health_score = 3 THEN 'needs_attention'
        ELSE 'healthy'
    END as health_status,
    COUNT(DISTINCT o.company_id)::int as account_count,
    COALESCE(SUM(o.arr), 0)::numeric as total_arr
FROM opportunities o
JOIN companies c ON c.id = o.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND o.stage_name = 'Closed Won'
AND o.term_start_date <= CURRENT_DATE
AND o.term_end_date >= CURRENT_DATE
AND o.term_end_date <= CURRENT_DATE + INTERVAL '120 days'
GROUP BY bucket, health_status
ORDER BY bucket, health_status;

-- name: GetRenewalsPipelineBySentiment :many
-- Get renewals grouped into 30/60/90/120 day buckets and sentiment-based health status
WITH company_sentiment_status AS (
    SELECT
        o.company_id,
        o.term_end_date,
        o.arr,
        CASE
            WHEN o.term_end_date <= CURRENT_DATE + INTERVAL '30 days' THEN '30_days'
            WHEN o.term_end_date <= CURRENT_DATE + INTERVAL '60 days' THEN '60_days'
            WHEN o.term_end_date <= CURRENT_DATE + INTERVAL '90 days' THEN '90_days'
            ELSE '120_days'
        END as bucket,
        CASE
            -- Sentiment-based classification
            WHEN h.avg_sentiment < -0.3 OR (h.avg_sentiment < -0.1 AND h.slope_per_week < -0.1) THEN 'at_risk'
            WHEN (h.avg_sentiment >= -0.3 AND h.avg_sentiment < -0.1) OR h.slope_per_week < -0.05 THEN 'needs_attention'
            ELSE 'healthy'
        END as health_status
    FROM opportunities o
    JOIN companies c ON c.id = o.company_id
    JOIN account_health_status h ON c.id = h.company_id
    WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
    AND o.stage_name = 'Closed Won'
    AND o.term_end_date >= CURRENT_DATE
    AND o.term_end_date <= CURRENT_DATE + INTERVAL '120 days'
)
SELECT
    bucket,
    health_status,
    COUNT(DISTINCT company_id)::int as account_count,
    COALESCE(SUM(arr), 0)::numeric as total_arr
FROM company_sentiment_status
GROUP BY bucket, health_status
ORDER BY bucket, health_status;

-- name: GetHealthStatusMismatches :many
-- Get accounts where CSM health score and sentiment analysis disagree on classification
-- Only includes accounts with renewals in the next 120 days
SELECT DISTINCT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    CASE
        WHEN c.csm_health_score IN (1, 2) THEN 'at_risk'
        WHEN c.csm_health_score = 3 THEN 'needs_attention'
        ELSE 'healthy'
    END as csm_status,
    CASE
        WHEN h.avg_sentiment < -0.3 OR (h.avg_sentiment < -0.1 AND h.slope_per_week < -0.1) THEN 'at_risk'
        WHEN (h.avg_sentiment >= -0.3 AND h.avg_sentiment < -0.1) OR h.slope_per_week < -0.05 THEN 'needs_attention'
        ELSE 'healthy'
    END as sentiment_status,
    c.csm_health_score,
    h.avg_sentiment,
    (
        SELECT MIN(term_end_date)
        FROM opportunities
        WHERE company_id = c.id
        AND stage_name = 'Closed Won'
        AND term_start_date <= CURRENT_DATE
        AND term_end_date >= CURRENT_DATE
    ) as next_renewal
FROM companies c
JOIN account_health_status h ON c.id = h.company_id
JOIN opportunities o ON o.company_id = c.id
LEFT JOIN (
    SELECT company_id, SUM(arr) as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND o.stage_name = 'Closed Won'
AND o.term_start_date <= CURRENT_DATE
AND o.term_end_date >= CURRENT_DATE
AND o.term_end_date <= CURRENT_DATE + INTERVAL '120 days'
AND c.csm_health_score IS NOT NULL
AND (
    -- CSM says at_risk but sentiment doesn't
    (c.csm_health_score IN (1, 2) AND NOT (h.avg_sentiment < -0.3 OR (h.avg_sentiment < -0.1 AND h.slope_per_week < -0.1)))
    OR
    -- Sentiment says at_risk but CSM doesn't
    ((h.avg_sentiment < -0.3 OR (h.avg_sentiment < -0.1 AND h.slope_per_week < -0.1)) AND c.csm_health_score NOT IN (1, 2))
    OR
    -- CSM says healthy but sentiment says needs_attention or at_risk
    (c.csm_health_score IN (4, 5) AND (h.avg_sentiment < -0.1 OR h.slope_per_week < -0.05))
    OR
    -- Sentiment says healthy but CSM says needs_attention or at_risk
    (NOT (h.avg_sentiment < -0.1 OR h.slope_per_week < -0.05) AND c.csm_health_score IN (1, 2, 3))
)
ORDER BY arr DESC NULLS LAST
LIMIT $1;

-- name: GetHealthStatusMismatchesAll :many
-- Get ALL accounts where CSM health score and sentiment analysis disagree
-- No renewal date filter - includes all accounts with mismatches
SELECT DISTINCT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    CASE
        WHEN c.csm_health_score IN (1, 2) THEN 'at_risk'
        WHEN c.csm_health_score = 3 THEN 'needs_attention'
        ELSE 'healthy'
    END as csm_status,
    CASE
        WHEN h.avg_sentiment < -0.3 OR (h.avg_sentiment < -0.1 AND h.slope_per_week < -0.1) THEN 'at_risk'
        WHEN (h.avg_sentiment >= -0.3 AND h.avg_sentiment < -0.1) OR h.slope_per_week < -0.05 THEN 'needs_attention'
        ELSE 'healthy'
    END as sentiment_status,
    c.csm_health_score,
    h.avg_sentiment,
    (
        SELECT MIN(term_end_date)
        FROM opportunities
        WHERE company_id = c.id
        AND stage_name = 'Closed Won'
        AND term_start_date <= CURRENT_DATE
        AND term_end_date >= CURRENT_DATE
    ) as next_renewal
FROM companies c
JOIN account_health_status h ON c.id = h.company_id
LEFT JOIN (
    SELECT company_id, SUM(arr) as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND c.csm_health_score IS NOT NULL
AND (
    -- CSM says at_risk but sentiment doesn't
    (c.csm_health_score IN (1, 2) AND NOT (h.avg_sentiment < -0.3 OR (h.avg_sentiment < -0.1 AND h.slope_per_week < -0.1)))
    OR
    -- Sentiment says at_risk but CSM doesn't
    ((h.avg_sentiment < -0.3 OR (h.avg_sentiment < -0.1 AND h.slope_per_week < -0.1)) AND c.csm_health_score NOT IN (1, 2))
    OR
    -- CSM says healthy but sentiment says needs_attention or at_risk
    (c.csm_health_score IN (4, 5) AND (h.avg_sentiment < -0.1 OR h.slope_per_week < -0.05))
    OR
    -- Sentiment says healthy but CSM says needs_attention or at_risk
    (NOT (h.avg_sentiment < -0.1 OR h.slope_per_week < -0.05) AND c.csm_health_score IN (1, 2, 3))
)
ORDER BY arr DESC NULLS LAST
LIMIT $1;

-- name: GetAtRiskAccounts :many
-- Get at-risk accounts with details including severity/affect from recent interactions
SELECT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    -- Last touch date (excludes future dates)
    (
        SELECT MAX(activity_date) FROM (
            SELECT received_at as activity_date FROM gmail_emails WHERE company_id = c.id AND received_at <= NOW()
            UNION ALL
            SELECT start_time FROM google_calendar_events WHERE company_id = c.id AND status != 'cancelled' AND start_time <= NOW()
            UNION ALL
            SELECT started_at FROM gong_calls WHERE company_id = c.id AND started_at <= NOW()
            UNION ALL
            SELECT l.activity_date
            FROM activity_logs l
            WHERE l.company_id = c.id
            AND l.activity_date <= NOW()
            AND EXISTS (
                SELECT 1
                FROM activity_log_external_attendees a
                WHERE a.activity_log_id = l.id
            )
        ) activities
    ) as last_touch,
    -- Next renewal
    (
        SELECT MIN(term_end_date)
        FROM opportunities
        WHERE company_id = c.id
        AND stage_name = 'Closed Won'
        AND term_start_date <= CURRENT_DATE
        AND term_end_date >= CURRENT_DATE
    ) as next_renewal,
    -- Critical ticket count
    (
        SELECT COUNT(*)
        FROM zendesk_tickets t
        WHERE t.company_id = c.id
        AND t.priority IN ('urgent', 'high')
        AND t.status IN ('new', 'open', 'pending', 'hold')
    )::int as critical_ticket_count,
    -- Overdue task count
    (
        SELECT COUNT(*)
        FROM tasks t
        WHERE t.company_id = c.id
        AND t.status NOT IN ('completed', 'cancelled')
        AND t.due_date < NOW()
    )::int as overdue_task_count,
    c.production_status,
    c.churn,
    h.health_status,
    h.csm_health_score,
    h.avg_sentiment,
    h.slope_per_week,
    -- Max severity from recent interactions (last 90 days)
    COALESCE(sev.max_severity_score, 0)::real as max_severity_score,
    sev.max_severity_label,
    -- Max affect from recent interactions (last 90 days)
    COALESCE(aff.max_affect_strength, 0)::real as max_affect_strength,
    aff.max_affect_label
FROM companies c
JOIN account_health_status h ON c.id = h.company_id
LEFT JOIN (
    SELECT company_id, SUM(arr)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
    AND term_start_date <= CURRENT_DATE
    AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
-- Get max severity from recent interaction chunks
LEFT JOIN LATERAL (
    SELECT
        MAX(ic.severity_score) as max_severity_score,
        (SELECT severity_label FROM interaction_chunks ic2
         WHERE ic2.company_id = c.id
         AND ic2.severity_score IS NOT NULL
         ORDER BY ic2.severity_score DESC LIMIT 1) as max_severity_label
    FROM interaction_chunks ic
    JOIN interactions i ON ic.interaction_id = i.id
    WHERE ic.company_id = c.id
    AND ic.severity_score IS NOT NULL
    AND i.occurred_at >= NOW() - INTERVAL '90 days'
) sev ON true
-- Get max affect from recent interaction chunks
LEFT JOIN LATERAL (
    SELECT
        MAX(ic.affect_strength) as max_affect_strength,
        (SELECT affect_label FROM interaction_chunks ic2
         WHERE ic2.company_id = c.id
         AND ic2.affect_strength IS NOT NULL
         ORDER BY ic2.affect_strength DESC LIMIT 1) as max_affect_label
    FROM interaction_chunks ic
    JOIN interactions i ON ic.interaction_id = i.id
    WHERE ic.company_id = c.id
    AND ic.affect_strength IS NOT NULL
    AND i.occurred_at >= NOW() - INTERVAL '90 days'
) aff ON true
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND h.health_status IN ('at_risk', 'needs_attention')
ORDER BY
    CASE h.health_status WHEN 'at_risk' THEN 1 ELSE 2 END,
    arr.total_arr DESC NULLS LAST
LIMIT $1;

-- name: GetUpcomingRenewalsWithHealth :many
-- Get upcoming renewals with account health info
SELECT
    o.id,
    o.name as opportunity_name,
    o.arr,
    o.term_end_date,
    c.id as company_id,
    c.name as company_name,
    c.churn,
    c.production_status,
    h.health_status
FROM opportunities o
JOIN companies c ON c.id = o.company_id
JOIN account_health_status h ON c.id = h.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND o.stage_name = 'Closed Won'
AND o.term_start_date <= CURRENT_DATE
AND o.term_end_date >= CURRENT_DATE
AND o.term_end_date <= CURRENT_DATE + INTERVAL '90 days'
ORDER BY o.term_end_date ASC
LIMIT $1;

-- name: GetPortfolioSummaryByCompanies :one
-- Get portfolio-level summary filtered by company IDs
SELECT
    COUNT(*)::int as total_accounts,
    COALESCE(SUM(arr.total_arr), 0)::numeric as total_arr,
    COUNT(*) FILTER (WHERE h.health_status = 'at_risk')::int as at_risk_count,
    COALESCE(SUM(arr.total_arr) FILTER (WHERE h.health_status = 'at_risk'), 0)::numeric as at_risk_arr,
    COUNT(*) FILTER (WHERE h.health_status = 'needs_attention')::int as needs_attention_count,
    COALESCE(SUM(arr.total_arr) FILTER (WHERE h.health_status = 'needs_attention'), 0)::numeric as needs_attention_arr,
    COUNT(*) FILTER (WHERE h.health_status = 'healthy')::int as healthy_count,
    COALESCE(SUM(arr.total_arr) FILTER (WHERE h.health_status = 'healthy'), 0)::numeric as healthy_arr
FROM companies c
JOIN account_health_status h ON c.id = h.company_id
LEFT JOIN (
    SELECT company_id, SUM(arr)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
    AND term_start_date <= CURRENT_DATE
    AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND ($1::uuid[] IS NULL OR c.id = ANY($1));

-- name: GetOverdueTasksByCompanies :many
-- Get overdue tasks filtered by company IDs
SELECT
    t.id,
    t.action as title,
    t.due_date,
    t.priority,
    t.company_id,
    c.name as company_name
FROM tasks t
JOIN companies c ON c.id = t.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND t.status NOT IN ('completed', 'cancelled')
AND t.due_date < NOW()
AND (@company_ids::uuid[] IS NULL OR t.company_id = ANY(@company_ids))
ORDER BY t.due_date ASC
LIMIT @lim;

-- name: GetCriticalTicketsByCompanies :many
-- Get critical/high priority open tickets filtered by company IDs
SELECT
    t.id,
    t.ticket_id,
    t.subject,
    t.priority,
    t.status,
    t.zendesk_created_at,
    t.company_id,
    c.name as company_name
FROM zendesk_tickets t
JOIN companies c ON c.id = t.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND t.status IN ('new', 'open', 'pending', 'hold')
AND t.priority IN ('urgent', 'high')
AND (@company_ids::uuid[] IS NULL OR t.company_id = ANY(@company_ids))
ORDER BY
    CASE t.priority WHEN 'urgent' THEN 1 ELSE 2 END,
    t.zendesk_created_at ASC
LIMIT @lim;

-- name: GetChurnFlaggedAccountsByCompanies :many
-- Get accounts with churn flag set to true filtered by company IDs
SELECT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr
FROM companies c
LEFT JOIN (
    SELECT company_id, SUM(arr)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
    AND term_start_date <= CURRENT_DATE
    AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND c.churn = true
AND (@company_ids::uuid[] IS NULL OR c.id = ANY(@company_ids))
ORDER BY arr.total_arr DESC NULLS LAST
LIMIT @lim;

-- name: GetTasksDueThisWeekByCompanies :many
-- Get tasks due within the next 7 days filtered by company IDs
SELECT
    t.id,
    t.action as title,
    t.due_date,
    t.priority,
    t.company_id,
    c.name as company_name
FROM tasks t
JOIN companies c ON c.id = t.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND t.status NOT IN ('completed', 'cancelled')
AND t.due_date >= NOW()
AND t.due_date <= NOW() + INTERVAL '7 days'
AND (@company_ids::uuid[] IS NULL OR t.company_id = ANY(@company_ids))
ORDER BY t.due_date ASC
LIMIT @lim;

-- name: GetUpcomingMeetingsByCompanies :many
-- Get upcoming meetings within the next 7 days filtered by company IDs
SELECT DISTINCT ON (e.event_id)
    e.id,
    e.title,
    e.start_time,
    e.end_time,
    e.company_id,
    c.name as company_name
FROM google_calendar_events e
JOIN companies c ON c.id = e.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND e.status != 'cancelled'
AND e.start_time >= NOW()
AND e.start_time <= NOW() + INTERVAL '7 days'
AND (@company_ids::uuid[] IS NULL OR e.company_id = ANY(@company_ids))
ORDER BY e.event_id, e.start_time ASC
LIMIT @lim;

-- name: GetRenewalsPipelineByCompanies :many
-- Get renewals grouped into 30/60/90/120 day buckets filtered by company IDs
SELECT
    CASE
        WHEN o.term_end_date <= CURRENT_DATE + INTERVAL '30 days' THEN '30_days'
        WHEN o.term_end_date <= CURRENT_DATE + INTERVAL '60 days' THEN '60_days'
        WHEN o.term_end_date <= CURRENT_DATE + INTERVAL '90 days' THEN '90_days'
        ELSE '120_days'
    END as bucket,
    CASE
        WHEN c.csm_health_score IN (1, 2) THEN 'at_risk'
        WHEN c.csm_health_score = 3 THEN 'needs_attention'
        ELSE 'healthy'
    END as health_status,
    COUNT(DISTINCT o.company_id)::int as account_count,
    COALESCE(SUM(o.arr), 0)::numeric as total_arr
FROM opportunities o
JOIN companies c ON c.id = o.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND o.stage_name = 'Closed Won'
AND o.term_start_date <= CURRENT_DATE
AND o.term_end_date >= CURRENT_DATE
AND o.term_end_date <= CURRENT_DATE + INTERVAL '120 days'
AND ($1::uuid[] IS NULL OR o.company_id = ANY($1))
GROUP BY bucket, health_status
ORDER BY bucket, health_status;

-- name: GetRenewalsPipelineBySentimentByCompanies :many
-- Get renewals grouped into 30/60/90/120 day buckets and sentiment-based health filtered by company IDs
WITH company_sentiment_status AS (
    SELECT
        o.company_id,
        o.term_end_date,
        o.arr,
        CASE
            WHEN o.term_end_date <= CURRENT_DATE + INTERVAL '30 days' THEN '30_days'
            WHEN o.term_end_date <= CURRENT_DATE + INTERVAL '60 days' THEN '60_days'
            WHEN o.term_end_date <= CURRENT_DATE + INTERVAL '90 days' THEN '90_days'
            ELSE '120_days'
        END as bucket,
        CASE
            -- Sentiment-based classification
            WHEN h.avg_sentiment < -0.3 OR (h.avg_sentiment < -0.1 AND h.slope_per_week < -0.1) THEN 'at_risk'
            WHEN (h.avg_sentiment >= -0.3 AND h.avg_sentiment < -0.1) OR h.slope_per_week < -0.05 THEN 'needs_attention'
            ELSE 'healthy'
        END as health_status
    FROM opportunities o
    JOIN companies c ON c.id = o.company_id
    JOIN account_health_status h ON c.id = h.company_id
    WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
    AND o.stage_name = 'Closed Won'
    AND o.term_end_date >= CURRENT_DATE
    AND o.term_end_date <= CURRENT_DATE + INTERVAL '120 days'
    AND ($1::uuid[] IS NULL OR o.company_id = ANY($1))
)
SELECT
    bucket,
    health_status,
    COUNT(DISTINCT company_id)::int as account_count,
    COALESCE(SUM(arr), 0)::numeric as total_arr
FROM company_sentiment_status
GROUP BY bucket, health_status
ORDER BY bucket, health_status;

-- name: GetHealthStatusMismatchesByCompanies :many
-- Get accounts where CSM health score and sentiment analysis disagree filtered by company IDs
-- Only includes accounts with renewals in the next 120 days
SELECT DISTINCT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    CASE
        WHEN c.csm_health_score IN (1, 2) THEN 'at_risk'
        WHEN c.csm_health_score = 3 THEN 'needs_attention'
        ELSE 'healthy'
    END as csm_status,
    CASE
        WHEN h.avg_sentiment < -0.3 OR (h.avg_sentiment < -0.1 AND h.slope_per_week < -0.1) THEN 'at_risk'
        WHEN (h.avg_sentiment >= -0.3 AND h.avg_sentiment < -0.1) OR h.slope_per_week < -0.05 THEN 'needs_attention'
        ELSE 'healthy'
    END as sentiment_status,
    c.csm_health_score,
    h.avg_sentiment,
    (
        SELECT MIN(term_end_date)
        FROM opportunities
        WHERE company_id = c.id
        AND stage_name = 'Closed Won'
        AND term_start_date <= CURRENT_DATE
        AND term_end_date >= CURRENT_DATE
    ) as next_renewal
FROM companies c
JOIN account_health_status h ON c.id = h.company_id
JOIN opportunities o ON o.company_id = c.id
LEFT JOIN (
    SELECT company_id, SUM(arr) as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND o.stage_name = 'Closed Won'
AND o.term_start_date <= CURRENT_DATE
AND o.term_end_date >= CURRENT_DATE
AND o.term_end_date <= CURRENT_DATE + INTERVAL '120 days'
AND c.csm_health_score IS NOT NULL
AND (@company_ids::uuid[] IS NULL OR c.id = ANY(@company_ids))
AND (
    -- CSM says at_risk but sentiment doesn't
    (c.csm_health_score IN (1, 2) AND NOT (h.avg_sentiment < -0.3 OR (h.avg_sentiment < -0.1 AND h.slope_per_week < -0.1)))
    OR
    -- Sentiment says at_risk but CSM doesn't
    ((h.avg_sentiment < -0.3 OR (h.avg_sentiment < -0.1 AND h.slope_per_week < -0.1)) AND c.csm_health_score NOT IN (1, 2))
    OR
    -- CSM says healthy but sentiment says needs_attention or at_risk
    (c.csm_health_score IN (4, 5) AND (h.avg_sentiment < -0.1 OR h.slope_per_week < -0.05))
    OR
    -- Sentiment says healthy but CSM says needs_attention or at_risk
    (NOT (h.avg_sentiment < -0.1 OR h.slope_per_week < -0.05) AND c.csm_health_score IN (1, 2, 3))
)
ORDER BY arr DESC NULLS LAST
LIMIT @lim;

-- name: GetHealthStatusMismatchesAllByCompanies :many
-- Get ALL accounts where CSM health score and sentiment analysis disagree filtered by company IDs
-- No renewal date filter
SELECT DISTINCT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    CASE
        WHEN c.csm_health_score IN (1, 2) THEN 'at_risk'
        WHEN c.csm_health_score = 3 THEN 'needs_attention'
        ELSE 'healthy'
    END as csm_status,
    CASE
        WHEN h.avg_sentiment < -0.3 OR (h.avg_sentiment < -0.1 AND h.slope_per_week < -0.1) THEN 'at_risk'
        WHEN (h.avg_sentiment >= -0.3 AND h.avg_sentiment < -0.1) OR h.slope_per_week < -0.05 THEN 'needs_attention'
        ELSE 'healthy'
    END as sentiment_status,
    c.csm_health_score,
    h.avg_sentiment,
    (
        SELECT MIN(term_end_date)
        FROM opportunities
        WHERE company_id = c.id
        AND stage_name = 'Closed Won'
        AND term_start_date <= CURRENT_DATE
        AND term_end_date >= CURRENT_DATE
    ) as next_renewal
FROM companies c
JOIN account_health_status h ON c.id = h.company_id
LEFT JOIN (
    SELECT company_id, SUM(arr) as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND c.csm_health_score IS NOT NULL
AND (@company_ids::uuid[] IS NULL OR c.id = ANY(@company_ids))
AND (
    -- CSM says at_risk but sentiment doesn't
    (c.csm_health_score IN (1, 2) AND NOT (h.avg_sentiment < -0.3 OR (h.avg_sentiment < -0.1 AND h.slope_per_week < -0.1)))
    OR
    -- Sentiment says at_risk but CSM doesn't
    ((h.avg_sentiment < -0.3 OR (h.avg_sentiment < -0.1 AND h.slope_per_week < -0.1)) AND c.csm_health_score NOT IN (1, 2))
    OR
    -- CSM says healthy but sentiment says needs_attention or at_risk
    (c.csm_health_score IN (4, 5) AND (h.avg_sentiment < -0.1 OR h.slope_per_week < -0.05))
    OR
    -- Sentiment says healthy but CSM says needs_attention or at_risk
    (NOT (h.avg_sentiment < -0.1 OR h.slope_per_week < -0.05) AND c.csm_health_score IN (1, 2, 3))
)
ORDER BY arr DESC NULLS LAST
LIMIT @lim;

-- name: GetAtRiskAccountsByCompanies :many
-- Get at-risk accounts with details filtered by company IDs
SELECT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    -- Last touch date (excludes future dates)
    (
        SELECT MAX(activity_date) FROM (
            SELECT received_at as activity_date FROM gmail_emails WHERE company_id = c.id AND received_at <= NOW()
            UNION ALL
            SELECT start_time FROM google_calendar_events WHERE company_id = c.id AND status != 'cancelled' AND start_time <= NOW()
            UNION ALL
            SELECT started_at FROM gong_calls WHERE company_id = c.id AND started_at <= NOW()
            UNION ALL
            SELECT l.activity_date
            FROM activity_logs l
            WHERE l.company_id = c.id
            AND l.activity_date <= NOW()
            AND EXISTS (
                SELECT 1
                FROM activity_log_external_attendees a
                WHERE a.activity_log_id = l.id
            )
        ) activities
    ) as last_touch,
    -- Next renewal
    (
        SELECT MIN(term_end_date)
        FROM opportunities
        WHERE company_id = c.id
        AND stage_name = 'Closed Won'
        AND term_start_date <= CURRENT_DATE
        AND term_end_date >= CURRENT_DATE
    ) as next_renewal,
    -- Critical ticket count
    (
        SELECT COUNT(*)
        FROM zendesk_tickets t
        WHERE t.company_id = c.id
        AND t.priority IN ('urgent', 'high')
        AND t.status IN ('new', 'open', 'pending', 'hold')
    )::int as critical_ticket_count,
    -- Overdue task count
    (
        SELECT COUNT(*)
        FROM tasks t
        WHERE t.company_id = c.id
        AND t.status NOT IN ('completed', 'cancelled')
        AND t.due_date < NOW()
    )::int as overdue_task_count,
    c.production_status,
    c.churn,
    h.health_status,
    h.csm_health_score,
    h.avg_sentiment,
    h.slope_per_week,
    -- Max severity from recent interactions (last 90 days)
    COALESCE(sev.max_severity_score, 0)::real as max_severity_score,
    sev.max_severity_label,
    -- Max affect from recent interactions (last 90 days)
    COALESCE(aff.max_affect_strength, 0)::real as max_affect_strength,
    aff.max_affect_label
FROM companies c
JOIN account_health_status h ON c.id = h.company_id
LEFT JOIN (
    SELECT company_id, SUM(arr)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
    AND term_start_date <= CURRENT_DATE
    AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
-- Get max severity from recent interaction chunks
LEFT JOIN LATERAL (
    SELECT
        MAX(ic.severity_score) as max_severity_score,
        (SELECT severity_label FROM interaction_chunks ic2
         WHERE ic2.company_id = c.id
         AND ic2.severity_score IS NOT NULL
         ORDER BY ic2.severity_score DESC LIMIT 1) as max_severity_label
    FROM interaction_chunks ic
    JOIN interactions i ON ic.interaction_id = i.id
    WHERE ic.company_id = c.id
    AND ic.severity_score IS NOT NULL
    AND i.occurred_at >= NOW() - INTERVAL '90 days'
) sev ON true
-- Get max affect from recent interaction chunks
LEFT JOIN LATERAL (
    SELECT
        MAX(ic.affect_strength) as max_affect_strength,
        (SELECT affect_label FROM interaction_chunks ic2
         WHERE ic2.company_id = c.id
         AND ic2.affect_strength IS NOT NULL
         ORDER BY ic2.affect_strength DESC LIMIT 1) as max_affect_label
    FROM interaction_chunks ic
    JOIN interactions i ON ic.interaction_id = i.id
    WHERE ic.company_id = c.id
    AND ic.affect_strength IS NOT NULL
    AND i.occurred_at >= NOW() - INTERVAL '90 days'
) aff ON true
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND h.health_status IN ('at_risk', 'needs_attention')
AND (@company_ids::uuid[] IS NULL OR c.id = ANY(@company_ids))
ORDER BY
    CASE h.health_status WHEN 'at_risk' THEN 1 ELSE 2 END,
    arr.total_arr DESC NULLS LAST
LIMIT @lim;

-- name: GetLastTouchBySourceIDs :many
-- Returns last_touch (most recent activity date) per company for the given Salesforce account IDs (source_id).
-- Used by Account360 to enrich account list with days_since_last_activity (customer360 app-wide definition).
SELECT
    c.source_id,
    (
        SELECT MAX(activity_date) FROM (
            SELECT received_at::timestamptz AS activity_date FROM gmail_emails WHERE company_id = c.id AND received_at <= NOW()
            UNION ALL
            SELECT start_time FROM google_calendar_events WHERE company_id = c.id AND status != 'cancelled' AND start_time <= NOW()
            UNION ALL
            SELECT started_at FROM gong_calls WHERE company_id = c.id AND started_at <= NOW()
            UNION ALL
            SELECT l.activity_date
            FROM activity_logs l
            WHERE l.company_id = c.id
            AND l.activity_date <= NOW()
            AND EXISTS (
                SELECT 1
                FROM activity_log_external_attendees a
                WHERE a.activity_log_id = l.id
            )
        ) activities
    ) AS last_touch
FROM companies c
WHERE c.source = 'salesforce'
AND (@source_ids::text[] IS NULL OR c.source_id = ANY(@source_ids));
