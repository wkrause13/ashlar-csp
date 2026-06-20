-- Time window filtering support for dashboard

-- name: GetRenewalsPipelineTimeFiltered :many
-- Get renewals grouped into 30/60/90/120 day buckets filtered by time window
-- $1 = window_start, $2 = window_end
SELECT
    CASE
        WHEN o.term_end_date <= $1::timestamp + INTERVAL '30 days' THEN '30_days'
        WHEN o.term_end_date <= $1::timestamp + INTERVAL '60 days' THEN '60_days'
        WHEN o.term_end_date <= $1::timestamp + INTERVAL '90 days' THEN '90_days'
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
WHERE o.stage_name = 'Closed Won'
AND o.term_end_date >= $1::timestamp
AND o.term_end_date <= $2::timestamp
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
GROUP BY bucket, health_status
ORDER BY bucket, health_status;

-- name: GetRenewalsPipelineTimeFilteredWithCompanies :many
-- Get renewals grouped into 30/60/90/120 day buckets filtered by company IDs and time window
-- $1 = company_ids, $2 = window_start, $3 = window_end
SELECT
    CASE
        WHEN o.term_end_date <= $2::timestamp + INTERVAL '30 days' THEN '30_days'
        WHEN o.term_end_date <= $2::timestamp + INTERVAL '60 days' THEN '60_days'
        WHEN o.term_end_date <= $2::timestamp + INTERVAL '90 days' THEN '90_days'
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
WHERE o.stage_name = 'Closed Won'
AND o.term_end_date >= $2::timestamp
AND o.term_end_date <= $3::timestamp
AND ($1::uuid[] IS NULL OR o.company_id = ANY($1))
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
GROUP BY bucket, health_status
ORDER BY bucket, health_status;

-- name: GetOverdueTasksTimeFiltered :many
-- Get overdue tasks within the time window
-- $1 = limit, $2 = window_start, $3 = window_end
SELECT
    t.id,
    t.action as title,
    t.due_date,
    t.priority,
    t.company_id,
    c.name as company_name
FROM tasks t
JOIN companies c ON c.id = t.company_id
WHERE t.status NOT IN ('completed', 'cancelled')
AND t.due_date < $3::timestamp
AND t.due_date >= $2::timestamp
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
ORDER BY t.due_date ASC
LIMIT $1;

-- name: GetOverdueTasksTimeFilteredWithCompanies :many
-- Get overdue tasks within the time window filtered by company IDs
-- $1 = company_ids, $2 = limit, $3 = window_start, $4 = window_end
SELECT
    t.id,
    t.action as title,
    t.due_date,
    t.priority,
    t.company_id,
    c.name as company_name
FROM tasks t
JOIN companies c ON c.id = t.company_id
WHERE t.status NOT IN ('completed', 'cancelled')
AND t.due_date < $4::timestamp
AND t.due_date >= $3::timestamp
AND ($1::uuid[] IS NULL OR t.company_id = ANY($1))
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
ORDER BY t.due_date ASC
LIMIT $2;

-- name: GetTasksDueThisWeekTimeFiltered :many
-- Get tasks due in the week after the window end
-- $1 = limit, $2 = window_end
SELECT
    t.id,
    t.action as title,
    t.due_date,
    t.priority,
    t.company_id,
    c.name as company_name
FROM tasks t
JOIN companies c ON c.id = t.company_id
WHERE t.status NOT IN ('completed', 'cancelled')
AND t.due_date >= $2::timestamp
AND t.due_date <= $2::timestamp + INTERVAL '7 days'
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
ORDER BY t.due_date ASC
LIMIT $1;

-- name: GetTasksDueThisWeekTimeFilteredWithCompanies :many
-- Get tasks due in the week after the window end filtered by company IDs
-- $1 = company_ids, $2 = limit, $3 = window_end
SELECT
    t.id,
    t.action as title,
    t.due_date,
    t.priority,
    t.company_id,
    c.name as company_name
FROM tasks t
JOIN companies c ON c.id = t.company_id
WHERE t.status NOT IN ('completed', 'cancelled')
AND t.due_date >= $3::timestamp
AND t.due_date <= $3::timestamp + INTERVAL '7 days'
AND ($1::uuid[] IS NULL OR t.company_id = ANY($1))
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
ORDER BY t.due_date ASC
LIMIT $2;

-- name: GetCriticalTicketsTimeFiltered :many
-- Get critical/high priority open tickets within the time window
-- $1 = limit, $2 = window_start, $3 = window_end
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
WHERE t.status IN ('new', 'open', 'pending', 'hold')
AND t.priority IN ('urgent', 'high')
AND t.zendesk_created_at >= $2::timestamp
AND t.zendesk_created_at <= $3::timestamp
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
ORDER BY
    CASE t.priority WHEN 'urgent' THEN 1 ELSE 2 END,
    t.zendesk_created_at ASC
LIMIT $1;

-- name: GetCriticalTicketsTimeFilteredWithCompanies :many
-- Get critical/high priority open tickets within the time window filtered by company IDs
-- $1 = company_ids, $2 = limit, $3 = window_start, $4 = window_end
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
WHERE t.status IN ('new', 'open', 'pending', 'hold')
AND t.priority IN ('urgent', 'high')
AND t.zendesk_created_at >= $3::timestamp
AND t.zendesk_created_at <= $4::timestamp
AND ($1::uuid[] IS NULL OR t.company_id = ANY($1))
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
ORDER BY
    CASE t.priority WHEN 'urgent' THEN 1 ELSE 2 END,
    t.zendesk_created_at ASC
LIMIT $2;

-- name: GetUpcomingMeetingsTimeFiltered :many
-- Get upcoming meetings in the week after the window end
-- $1 = limit, $2 = window_end
SELECT DISTINCT ON (e.event_id)
    e.id,
    e.title,
    e.start_time,
    e.end_time,
    e.company_id,
    c.name as company_name
FROM google_calendar_events e
JOIN companies c ON c.id = e.company_id
WHERE e.status != 'cancelled'
AND e.start_time >= $2::timestamp
AND e.start_time <= $2::timestamp + INTERVAL '7 days'
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
ORDER BY e.event_id, e.start_time ASC
LIMIT $1;

-- name: GetUpcomingMeetingsTimeFilteredWithCompanies :many
-- Get upcoming meetings in the week after the window end filtered by company IDs
-- $1 = company_ids, $2 = limit, $3 = window_end
SELECT DISTINCT ON (e.event_id)
    e.id,
    e.title,
    e.start_time,
    e.end_time,
    e.company_id,
    c.name as company_name
FROM google_calendar_events e
JOIN companies c ON c.id = e.company_id
WHERE e.status != 'cancelled'
AND e.start_time >= $3::timestamp
AND e.start_time <= $3::timestamp + INTERVAL '7 days'
AND ($1::uuid[] IS NULL OR e.company_id = ANY($1))
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
ORDER BY e.event_id, e.start_time ASC
LIMIT $2;

-- name: GetTimeWindowSentiment :many
-- Get time-window sentiment metrics for customer companies
-- $1 = window_start, $2 = window_end
WITH account_source_weights AS (
    SELECT 'gong_call'::text AS source_type, (2.0)::real AS weight
    UNION ALL SELECT 'gmail_email'::text, 1.0
    UNION ALL SELECT 'activity_log'::text, 1.0
    UNION ALL SELECT 'calendar_event'::text, 0.5
),
interaction_sentiments AS (
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        ic.occurred_at,
        percentile_cont((0.5)::double precision) WITHIN GROUP (ORDER BY (ic.sentiment)::double precision) AS median_sentiment,
        LEAST(1.0, exp((('-0.02'::numeric * EXTRACT(epoch FROM ($2::timestamp - ic.occurred_at))) / 86400.0)))::real AS recency_weight
    FROM interaction_chunks ic
    JOIN companies cf ON cf.id = ic.company_id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(cf.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= $1::timestamp
      AND ic.occurred_at <= $2::timestamp
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at
),
account_sentiments AS (
    SELECT
        isen.company_id,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS avg_sentiment
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    GROUP BY isen.company_id
),
recent_account_sentiments AS (
    SELECT
        isen.company_id,
        date_trunc('week', isen.occurred_at)::date AS week,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS week_avg
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    WHERE isen.source_type <> 'zendesk_comment'
    GROUP BY isen.company_id, date_trunc('week', isen.occurred_at)::date
),
slopes AS (
    SELECT
        numbered.company_id,
        CASE
            WHEN COUNT(*) < 2 THEN 0::real
            ELSE (((COUNT(*)::double precision * SUM((numbered.row_num)::double precision * numbered.week_avg))
                - (SUM(numbered.row_num)::double precision * SUM(numbered.week_avg)))
                / NULLIF(((COUNT(*)::numeric * SUM(numbered.row_num * numbered.row_num))
                - (SUM(numbered.row_num) * SUM(numbered.row_num)))::double precision, 0))::real
        END AS slope_per_week
    FROM (
        SELECT
            recent_account_sentiments.company_id,
            recent_account_sentiments.week_avg,
            (row_number() OVER (PARTITION BY recent_account_sentiments.company_id ORDER BY recent_account_sentiments.week) - 1) AS row_num
        FROM recent_account_sentiments
    ) numbered
    GROUP BY numbered.company_id
)
SELECT
    acct.company_id,
    acct.avg_sentiment,
    COALESCE(s.slope_per_week, 0)::real AS slope_per_week
FROM account_sentiments acct
LEFT JOIN slopes s ON acct.company_id = s.company_id;

-- name: GetTimeWindowSentimentWithCompanies :many
-- Get time-window sentiment metrics filtered by company IDs
-- $1 = company_ids, $2 = window_start, $3 = window_end
WITH account_source_weights AS (
    SELECT 'gong_call'::text AS source_type, (2.0)::real AS weight
    UNION ALL SELECT 'gmail_email'::text, 1.0
    UNION ALL SELECT 'activity_log'::text, 1.0
    UNION ALL SELECT 'calendar_event'::text, 0.5
),
interaction_sentiments AS (
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        ic.occurred_at,
        percentile_cont((0.5)::double precision) WITHIN GROUP (ORDER BY (ic.sentiment)::double precision) AS median_sentiment,
        LEAST(1.0, exp((('-0.02'::numeric * EXTRACT(epoch FROM ($3::timestamp - ic.occurred_at))) / 86400.0)))::real AS recency_weight
    FROM interaction_chunks ic
    JOIN companies cf ON cf.id = ic.company_id
    WHERE ic.sentiment IS NOT NULL
      AND ic.company_id = ANY($1::uuid[])
      AND LOWER(TRIM(COALESCE(cf.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= $2::timestamp
      AND ic.occurred_at <= $3::timestamp
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at
),
account_sentiments AS (
    SELECT
        isen.company_id,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS avg_sentiment
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    GROUP BY isen.company_id
),
recent_account_sentiments AS (
    SELECT
        isen.company_id,
        date_trunc('week', isen.occurred_at)::date AS week,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS week_avg
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    WHERE isen.source_type <> 'zendesk_comment'
    GROUP BY isen.company_id, date_trunc('week', isen.occurred_at)::date
),
slopes AS (
    SELECT
        numbered.company_id,
        CASE
            WHEN COUNT(*) < 2 THEN 0::real
            ELSE (((COUNT(*)::double precision * SUM((numbered.row_num)::double precision * numbered.week_avg))
                - (SUM(numbered.row_num)::double precision * SUM(numbered.week_avg)))
                / NULLIF(((COUNT(*)::numeric * SUM(numbered.row_num * numbered.row_num))
                - (SUM(numbered.row_num) * SUM(numbered.row_num)))::double precision, 0))::real
        END AS slope_per_week
    FROM (
        SELECT
            recent_account_sentiments.company_id,
            recent_account_sentiments.week_avg,
            (row_number() OVER (PARTITION BY recent_account_sentiments.company_id ORDER BY recent_account_sentiments.week) - 1) AS row_num
        FROM recent_account_sentiments
    ) numbered
    GROUP BY numbered.company_id
)
SELECT
    acct.company_id,
    acct.avg_sentiment,
    COALESCE(s.slope_per_week, 0)::real AS slope_per_week
FROM account_sentiments acct
LEFT JOIN slopes s ON acct.company_id = s.company_id;

-- name: GetMismatchCandidatesTimeFiltered :many
-- Get candidate accounts for mismatch evaluation filtered by time window
-- $1 = window_start, $2 = window_end
SELECT DISTINCT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    CASE
        WHEN c.csm_health_score IN (1, 2) THEN 'at_risk'
        WHEN c.csm_health_score = 3 THEN 'needs_attention'
        ELSE 'healthy'
    END as csm_status,
    c.csm_health_score,
    (
        -- Get next renewal from CURRENTLY ACTIVE contracts
        SELECT MIN(opp.term_end_date)
        FROM opportunities opp
        WHERE opp.company_id = c.id
        AND opp.stage_name = 'Closed Won'
        AND opp.term_start_date <= CURRENT_DATE
        AND opp.term_end_date >= CURRENT_DATE
    ) as next_renewal
FROM companies c
JOIN opportunities o ON o.company_id = c.id
LEFT JOIN (
    SELECT company_id, SUM(arr) as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE o.stage_name = 'Closed Won'
AND o.term_end_date >= $1::timestamp
AND o.term_end_date <= $2::timestamp
AND c.csm_health_score IS NOT NULL
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
ORDER BY arr DESC NULLS LAST;

-- name: GetMismatchCandidatesTimeFilteredWithCompanies :many
-- Get candidate accounts for mismatch evaluation filtered by company IDs and time window
-- $1 = company_ids, $2 = window_start, $3 = window_end
SELECT DISTINCT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    CASE
        WHEN c.csm_health_score IN (1, 2) THEN 'at_risk'
        WHEN c.csm_health_score = 3 THEN 'needs_attention'
        ELSE 'healthy'
    END as csm_status,
    c.csm_health_score,
    (
        -- Get next renewal from CURRENTLY ACTIVE contracts
        SELECT MIN(opp.term_end_date)
        FROM opportunities opp
        WHERE opp.company_id = c.id
        AND opp.stage_name = 'Closed Won'
        AND opp.term_start_date <= CURRENT_DATE
        AND opp.term_end_date >= CURRENT_DATE
    ) as next_renewal
FROM companies c
JOIN opportunities o ON o.company_id = c.id
LEFT JOIN (
    SELECT company_id, SUM(arr) as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE o.stage_name = 'Closed Won'
AND o.term_end_date >= $2::timestamp
AND o.term_end_date <= $3::timestamp
AND c.csm_health_score IS NOT NULL
AND c.id = ANY($1::uuid[])
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
ORDER BY arr DESC NULLS LAST;

-- name: GetAtRiskTimeFilteredBase :many
-- Get at-risk account base data filtered by time window
-- $1 = limit, $2 = window_start
SELECT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    (
        SELECT MAX(activity_date) FROM (
            SELECT received_at as activity_date FROM gmail_emails WHERE company_id = c.id AND received_at <= NOW() AND received_at >= $2::timestamp
            UNION ALL
            SELECT start_time FROM google_calendar_events WHERE company_id = c.id AND status != 'cancelled' AND start_time <= NOW() AND start_time >= $2::timestamp
            UNION ALL
            SELECT started_at FROM gong_calls WHERE company_id = c.id AND started_at <= NOW() AND started_at >= $2::timestamp
            UNION ALL
            SELECT l.activity_date
            FROM activity_logs l
            WHERE l.company_id = c.id
            AND l.activity_date <= NOW()
            AND l.activity_date >= $2::timestamp
            AND EXISTS (
                SELECT 1
                FROM activity_log_external_attendees a
                WHERE a.activity_log_id = l.id
            )
        ) activities
    ) as last_touch,
    (
        -- Get next renewal from CURRENTLY ACTIVE contracts (not expired ones in time window)
        SELECT MIN(opp.term_end_date)
        FROM opportunities opp
        WHERE opp.company_id = c.id
        AND opp.stage_name = 'Closed Won'
        AND opp.term_start_date <= CURRENT_DATE
        AND opp.term_end_date >= CURRENT_DATE
    ) as next_renewal,
    (
        SELECT COUNT(*)
        FROM zendesk_tickets t
        WHERE t.company_id = c.id
        AND t.priority IN ('urgent', 'high')
        AND t.status IN ('new', 'open', 'pending', 'hold')
    )::int as critical_ticket_count,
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
    h.csm_health_score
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
WHERE h.health_status IN ('at_risk', 'needs_attention')
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
ORDER BY
    CASE h.health_status WHEN 'at_risk' THEN 1 ELSE 2 END,
    arr.total_arr DESC NULLS LAST
LIMIT $1;

-- name: GetAtRiskTimeFilteredBaseWithCompanies :many
-- Get at-risk account base data filtered by company IDs and time window
-- $1 = company_ids, $2 = limit, $3 = window_start
SELECT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    (
        SELECT MAX(activity_date) FROM (
            SELECT received_at as activity_date FROM gmail_emails WHERE company_id = c.id AND received_at <= NOW() AND received_at >= $3::timestamp
            UNION ALL
            SELECT start_time FROM google_calendar_events WHERE company_id = c.id AND status != 'cancelled' AND start_time <= NOW() AND start_time >= $3::timestamp
            UNION ALL
            SELECT started_at FROM gong_calls WHERE company_id = c.id AND started_at <= NOW() AND started_at >= $3::timestamp
            UNION ALL
            SELECT l.activity_date
            FROM activity_logs l
            WHERE l.company_id = c.id
            AND l.activity_date <= NOW()
            AND l.activity_date >= $3::timestamp
            AND EXISTS (
                SELECT 1
                FROM activity_log_external_attendees a
                WHERE a.activity_log_id = l.id
            )
        ) activities
    ) as last_touch,
    (
        -- Get next renewal from CURRENTLY ACTIVE contracts (not expired ones in time window)
        SELECT MIN(opp.term_end_date)
        FROM opportunities opp
        WHERE opp.company_id = c.id
        AND opp.stage_name = 'Closed Won'
        AND opp.term_start_date <= CURRENT_DATE
        AND opp.term_end_date >= CURRENT_DATE
    ) as next_renewal,
    (
        SELECT COUNT(*)
        FROM zendesk_tickets t
        WHERE t.company_id = c.id
        AND t.priority IN ('urgent', 'high')
        AND t.status IN ('new', 'open', 'pending', 'hold')
    )::int as critical_ticket_count,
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
    h.csm_health_score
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
WHERE h.health_status IN ('at_risk', 'needs_attention')
AND c.id = ANY($1::uuid[])
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
ORDER BY
    CASE h.health_status WHEN 'at_risk' THEN 1 ELSE 2 END,
    arr.total_arr DESC NULLS LAST
LIMIT $2;

-- name: GetSentimentRenewalsTimeFiltered :many
-- Get renewals grouped by sentiment health filtered by time window
-- $1 = window_start, $2 = window_end
WITH account_source_weights AS (
    SELECT 'gong_call'::text AS source_type, (2.0)::real AS weight
    UNION ALL SELECT 'gmail_email'::text, 1.0
    UNION ALL SELECT 'activity_log'::text, 1.0
    UNION ALL SELECT 'calendar_event'::text, 0.5
),
support_source_weights AS (
    SELECT 'zendesk_comment'::text AS source_type, (1.0)::real AS weight
),
interaction_sentiments AS (
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        ic.occurred_at,
        percentile_cont((0.5)::double precision) WITHIN GROUP (ORDER BY (ic.sentiment)::double precision) AS median_sentiment,
        LEAST(1.0, exp((('-0.02'::numeric * EXTRACT(epoch FROM ($2::timestamp - ic.occurred_at))) / 86400.0)))::real AS recency_weight
    FROM interaction_chunks ic
    JOIN companies cf ON cf.id = ic.company_id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(cf.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= $1::timestamp
      AND ic.occurred_at <= $2::timestamp
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at
),
account_sentiments AS (
    SELECT
        isen.company_id,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS avg_account_sentiment,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(ssw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(ssw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS avg_support_sentiment
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    LEFT JOIN support_source_weights ssw ON isen.source_type = ssw.source_type
    GROUP BY isen.company_id
),
recent_account_sentiments AS (
    SELECT
        isen.company_id,
        date_trunc('week', isen.occurred_at)::date AS week,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS week_avg
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    WHERE isen.source_type <> 'zendesk_comment'
    GROUP BY isen.company_id, date_trunc('week', isen.occurred_at)::date
),
slopes AS (
    SELECT
        numbered.company_id,
        CASE
            WHEN COUNT(*) < 2 THEN 0::real
            ELSE (((COUNT(*)::double precision * SUM((numbered.row_num)::double precision * numbered.week_avg))
                - (SUM(numbered.row_num)::double precision * SUM(numbered.week_avg)))
                / NULLIF(((COUNT(*)::numeric * SUM(numbered.row_num * numbered.row_num))
                - (SUM(numbered.row_num) * SUM(numbered.row_num)))::double precision, 0))::real
        END AS slope_per_week
    FROM (
        SELECT
            recent_account_sentiments.company_id,
            recent_account_sentiments.week_avg,
            (row_number() OVER (PARTITION BY recent_account_sentiments.company_id ORDER BY recent_account_sentiments.week) - 1) AS row_num
        FROM recent_account_sentiments
    ) numbered
    GROUP BY numbered.company_id
),
time_window_sentiment AS (
    SELECT
        c.id AS company_id,
        COALESCE(acct.avg_account_sentiment, 0)::real AS avg_sentiment,
        COALESCE(s.slope_per_week, 0)::real AS slope_per_week
    FROM companies c
    LEFT JOIN account_sentiments acct ON c.id = acct.company_id
    LEFT JOIN slopes s ON c.id = s.company_id
),
company_sentiment_status AS (
    SELECT
        o.company_id,
        o.term_end_date,
        o.arr,
        CASE
            WHEN o.term_end_date <= $1::timestamp + INTERVAL '30 days' THEN '30_days'
            WHEN o.term_end_date <= $1::timestamp + INTERVAL '60 days' THEN '60_days'
            WHEN o.term_end_date <= $1::timestamp + INTERVAL '90 days' THEN '90_days'
            ELSE '120_days'
        END as bucket,
        CASE
            WHEN t.avg_sentiment < -0.3 OR (t.avg_sentiment < -0.1 AND t.slope_per_week < -0.1) THEN 'at_risk'
            WHEN (t.avg_sentiment >= -0.3 AND t.avg_sentiment < -0.1) OR t.slope_per_week < -0.05 THEN 'needs_attention'
            ELSE 'healthy'
        END as health_status
    FROM opportunities o
    JOIN companies c ON c.id = o.company_id
    LEFT JOIN time_window_sentiment t ON c.id = t.company_id
    WHERE o.stage_name = 'Closed Won'
    AND o.term_end_date >= $1::timestamp
    AND o.term_end_date <= $2::timestamp
    AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
)
SELECT
    bucket,
    health_status,
    COUNT(DISTINCT company_id)::int as account_count,
    COALESCE(SUM(arr), 0)::numeric as total_arr
FROM company_sentiment_status
GROUP BY bucket, health_status
ORDER BY bucket, health_status;

-- name: GetSentimentRenewalsTimeFilteredWithCompanies :many
-- Get renewals grouped by sentiment health filtered by company IDs and time window
-- $1 = company_ids, $2 = window_start, $3 = window_end
WITH account_source_weights AS (
    SELECT 'gong_call'::text AS source_type, (2.0)::real AS weight
    UNION ALL SELECT 'gmail_email'::text, 1.0
    UNION ALL SELECT 'activity_log'::text, 1.0
    UNION ALL SELECT 'calendar_event'::text, 0.5
),
support_source_weights AS (
    SELECT 'zendesk_comment'::text AS source_type, (1.0)::real AS weight
),
interaction_sentiments AS (
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        ic.occurred_at,
        percentile_cont((0.5)::double precision) WITHIN GROUP (ORDER BY (ic.sentiment)::double precision) AS median_sentiment,
        LEAST(1.0, exp((('-0.02'::numeric * EXTRACT(epoch FROM ($3::timestamp - ic.occurred_at))) / 86400.0)))::real AS recency_weight
    FROM interaction_chunks ic
    JOIN companies cf ON cf.id = ic.company_id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(cf.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= $2::timestamp
      AND ic.occurred_at <= $3::timestamp
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at
),
account_sentiments AS (
    SELECT
        isen.company_id,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS avg_account_sentiment,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(ssw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(ssw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS avg_support_sentiment
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    LEFT JOIN support_source_weights ssw ON isen.source_type = ssw.source_type
    GROUP BY isen.company_id
),
recent_account_sentiments AS (
    SELECT
        isen.company_id,
        date_trunc('week', isen.occurred_at)::date AS week,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS week_avg
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    WHERE isen.source_type <> 'zendesk_comment'
    GROUP BY isen.company_id, date_trunc('week', isen.occurred_at)::date
),
slopes AS (
    SELECT
        numbered.company_id,
        CASE
            WHEN COUNT(*) < 2 THEN 0::real
            ELSE (((COUNT(*)::double precision * SUM((numbered.row_num)::double precision * numbered.week_avg))
                - (SUM(numbered.row_num)::double precision * SUM(numbered.week_avg)))
                / NULLIF(((COUNT(*)::numeric * SUM(numbered.row_num * numbered.row_num))
                - (SUM(numbered.row_num) * SUM(numbered.row_num)))::double precision, 0))::real
        END AS slope_per_week
    FROM (
        SELECT
            recent_account_sentiments.company_id,
            recent_account_sentiments.week_avg,
            (row_number() OVER (PARTITION BY recent_account_sentiments.company_id ORDER BY recent_account_sentiments.week) - 1) AS row_num
        FROM recent_account_sentiments
    ) numbered
    GROUP BY numbered.company_id
),
time_window_sentiment AS (
    SELECT
        c.id AS company_id,
        COALESCE(acct.avg_account_sentiment, 0)::real AS avg_sentiment,
        COALESCE(s.slope_per_week, 0)::real AS slope_per_week
    FROM companies c
    LEFT JOIN account_sentiments acct ON c.id = acct.company_id
    LEFT JOIN slopes s ON c.id = s.company_id
),
company_sentiment_status AS (
    SELECT
        o.company_id,
        o.term_end_date,
        o.arr,
        CASE
            WHEN o.term_end_date <= $2::timestamp + INTERVAL '30 days' THEN '30_days'
            WHEN o.term_end_date <= $2::timestamp + INTERVAL '60 days' THEN '60_days'
            WHEN o.term_end_date <= $2::timestamp + INTERVAL '90 days' THEN '90_days'
            ELSE '120_days'
        END as bucket,
        CASE
            WHEN t.avg_sentiment < -0.3 OR (t.avg_sentiment < -0.1 AND t.slope_per_week < -0.1) THEN 'at_risk'
            WHEN (t.avg_sentiment >= -0.3 AND t.avg_sentiment < -0.1) OR t.slope_per_week < -0.05 THEN 'needs_attention'
            ELSE 'healthy'
        END as health_status
    FROM opportunities o
    JOIN companies c ON c.id = o.company_id
    LEFT JOIN time_window_sentiment t ON c.id = t.company_id
    WHERE o.stage_name = 'Closed Won'
    AND o.term_end_date >= $2::timestamp
    AND o.term_end_date <= $3::timestamp
    AND ($1::uuid[] IS NULL OR o.company_id = ANY($1))
    AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
)
SELECT
    bucket,
    health_status,
    COUNT(DISTINCT company_id)::int as account_count,
    COALESCE(SUM(arr), 0)::numeric as total_arr
FROM company_sentiment_status
GROUP BY bucket, health_status
ORDER BY bucket, health_status;

-- name: GetMismatchesTimeFiltered :many
-- Get accounts where CSM health score and sentiment analysis disagree filtered by time window
-- $1 = limit, $2 = window_start, $3 = window_end
WITH account_source_weights AS (
    SELECT 'gong_call'::text AS source_type, (2.0)::real AS weight
    UNION ALL SELECT 'gmail_email'::text, 1.0
    UNION ALL SELECT 'activity_log'::text, 1.0
    UNION ALL SELECT 'calendar_event'::text, 0.5
),
support_source_weights AS (
    SELECT 'zendesk_comment'::text AS source_type, (1.0)::real AS weight
),
interaction_sentiments AS (
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        ic.occurred_at,
        percentile_cont((0.5)::double precision) WITHIN GROUP (ORDER BY (ic.sentiment)::double precision) AS median_sentiment,
        LEAST(1.0, exp((('-0.02'::numeric * EXTRACT(epoch FROM ($3::timestamp - ic.occurred_at))) / 86400.0)))::real AS recency_weight
    FROM interaction_chunks ic
    JOIN companies cf ON cf.id = ic.company_id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(cf.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= $2::timestamp
      AND ic.occurred_at <= $3::timestamp
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at
),
account_sentiments AS (
    SELECT
        isen.company_id,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS avg_account_sentiment,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(ssw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(ssw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS avg_support_sentiment
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    LEFT JOIN support_source_weights ssw ON isen.source_type = ssw.source_type
    GROUP BY isen.company_id
),
recent_account_sentiments AS (
    SELECT
        isen.company_id,
        date_trunc('week', isen.occurred_at)::date AS week,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS week_avg
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    WHERE isen.source_type <> 'zendesk_comment'
    GROUP BY isen.company_id, date_trunc('week', isen.occurred_at)::date
),
slopes AS (
    SELECT
        numbered.company_id,
        CASE
            WHEN COUNT(*) < 2 THEN 0::real
            ELSE (((COUNT(*)::double precision * SUM((numbered.row_num)::double precision * numbered.week_avg))
                - (SUM(numbered.row_num)::double precision * SUM(numbered.week_avg)))
                / NULLIF(((COUNT(*)::numeric * SUM(numbered.row_num * numbered.row_num))
                - (SUM(numbered.row_num) * SUM(numbered.row_num)))::double precision, 0))::real
        END AS slope_per_week
    FROM (
        SELECT
            recent_account_sentiments.company_id,
            recent_account_sentiments.week_avg,
            (row_number() OVER (PARTITION BY recent_account_sentiments.company_id ORDER BY recent_account_sentiments.week) - 1) AS row_num
        FROM recent_account_sentiments
    ) numbered
    GROUP BY numbered.company_id
),
time_window_sentiment AS (
    SELECT
        c.id AS company_id,
        COALESCE(acct.avg_account_sentiment, 0)::real AS avg_sentiment,
        COALESCE(s.slope_per_week, 0)::real AS slope_per_week
    FROM companies c
    LEFT JOIN account_sentiments acct ON c.id = acct.company_id
    LEFT JOIN slopes s ON c.id = s.company_id
)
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
        WHEN t.avg_sentiment < -0.3 OR (t.avg_sentiment < -0.1 AND t.slope_per_week < -0.1) THEN 'at_risk'
        WHEN (t.avg_sentiment >= -0.3 AND t.avg_sentiment < -0.1) OR t.slope_per_week < -0.05 THEN 'needs_attention'
        ELSE 'healthy'
    END as sentiment_status,
    c.csm_health_score,
    t.avg_sentiment,
    (
        -- Get next renewal from CURRENTLY ACTIVE contracts
        SELECT MIN(opp.term_end_date)
        FROM opportunities opp
        WHERE opp.company_id = c.id
        AND opp.stage_name = 'Closed Won'
        AND opp.term_start_date <= CURRENT_DATE
        AND opp.term_end_date >= CURRENT_DATE
    ) as next_renewal
FROM companies c
LEFT JOIN time_window_sentiment t ON c.id = t.company_id
JOIN opportunities o ON o.company_id = c.id
LEFT JOIN (
    SELECT company_id, SUM(arr) as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE o.stage_name = 'Closed Won'
AND o.term_end_date >= $2::timestamp
AND o.term_end_date <= $3::timestamp
AND c.csm_health_score IS NOT NULL
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND (
    (c.csm_health_score IN (1, 2) AND NOT (t.avg_sentiment < -0.3 OR (t.avg_sentiment < -0.1 AND t.slope_per_week < -0.1)))
    OR
    ((t.avg_sentiment < -0.3 OR (t.avg_sentiment < -0.1 AND t.slope_per_week < -0.1)) AND c.csm_health_score NOT IN (1, 2))
    OR
    (c.csm_health_score IN (4, 5) AND (t.avg_sentiment < -0.1 OR t.slope_per_week < -0.05))
    OR
    (NOT (t.avg_sentiment < -0.1 OR t.slope_per_week < -0.05) AND c.csm_health_score IN (1, 2, 3))
)
ORDER BY arr DESC NULLS LAST
LIMIT $1;

-- name: GetMismatchesTimeFilteredWithCompanies :many
-- Get accounts where CSM/sentiment disagree filtered by company IDs and time window
-- $1 = company_ids, $2 = limit, $3 = window_start, $4 = window_end
WITH account_source_weights AS (
    SELECT 'gong_call'::text AS source_type, (2.0)::real AS weight
    UNION ALL SELECT 'gmail_email'::text, 1.0
    UNION ALL SELECT 'activity_log'::text, 1.0
    UNION ALL SELECT 'calendar_event'::text, 0.5
),
support_source_weights AS (
    SELECT 'zendesk_comment'::text AS source_type, (1.0)::real AS weight
),
interaction_sentiments AS (
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        ic.occurred_at,
        percentile_cont((0.5)::double precision) WITHIN GROUP (ORDER BY (ic.sentiment)::double precision) AS median_sentiment,
        LEAST(1.0, exp((('-0.02'::numeric * EXTRACT(epoch FROM ($4::timestamp - ic.occurred_at))) / 86400.0)))::real AS recency_weight
    FROM interaction_chunks ic
    JOIN companies cf ON cf.id = ic.company_id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(cf.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= $3::timestamp
      AND ic.occurred_at <= $4::timestamp
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at
),
account_sentiments AS (
    SELECT
        isen.company_id,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS avg_account_sentiment,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(ssw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(ssw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS avg_support_sentiment
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    LEFT JOIN support_source_weights ssw ON isen.source_type = ssw.source_type
    GROUP BY isen.company_id
),
recent_account_sentiments AS (
    SELECT
        isen.company_id,
        date_trunc('week', isen.occurred_at)::date AS week,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS week_avg
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    WHERE isen.source_type <> 'zendesk_comment'
    GROUP BY isen.company_id, date_trunc('week', isen.occurred_at)::date
),
slopes AS (
    SELECT
        numbered.company_id,
        CASE
            WHEN COUNT(*) < 2 THEN 0::real
            ELSE (((COUNT(*)::double precision * SUM((numbered.row_num)::double precision * numbered.week_avg))
                - (SUM(numbered.row_num)::double precision * SUM(numbered.week_avg)))
                / NULLIF(((COUNT(*)::numeric * SUM(numbered.row_num * numbered.row_num))
                - (SUM(numbered.row_num) * SUM(numbered.row_num)))::double precision, 0))::real
        END AS slope_per_week
    FROM (
        SELECT
            recent_account_sentiments.company_id,
            recent_account_sentiments.week_avg,
            (row_number() OVER (PARTITION BY recent_account_sentiments.company_id ORDER BY recent_account_sentiments.week) - 1) AS row_num
        FROM recent_account_sentiments
    ) numbered
    GROUP BY numbered.company_id
),
time_window_sentiment AS (
    SELECT
        c.id AS company_id,
        COALESCE(acct.avg_account_sentiment, 0)::real AS avg_sentiment,
        COALESCE(s.slope_per_week, 0)::real AS slope_per_week
    FROM companies c
    LEFT JOIN account_sentiments acct ON c.id = acct.company_id
    LEFT JOIN slopes s ON c.id = s.company_id
)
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
        WHEN t.avg_sentiment < -0.3 OR (t.avg_sentiment < -0.1 AND t.slope_per_week < -0.1) THEN 'at_risk'
        WHEN (t.avg_sentiment >= -0.3 AND t.avg_sentiment < -0.1) OR t.slope_per_week < -0.05 THEN 'needs_attention'
        ELSE 'healthy'
    END as sentiment_status,
    c.csm_health_score,
    t.avg_sentiment,
    (
        -- Get next renewal from CURRENTLY ACTIVE contracts
        SELECT MIN(opp.term_end_date)
        FROM opportunities opp
        WHERE opp.company_id = c.id
        AND opp.stage_name = 'Closed Won'
        AND opp.term_start_date <= CURRENT_DATE
        AND opp.term_end_date >= CURRENT_DATE
    ) as next_renewal
FROM companies c
LEFT JOIN time_window_sentiment t ON c.id = t.company_id
JOIN opportunities o ON o.company_id = c.id
LEFT JOIN (
    SELECT company_id, SUM(arr) as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE o.stage_name = 'Closed Won'
AND o.term_end_date >= $3::timestamp
AND o.term_end_date <= $4::timestamp
AND c.csm_health_score IS NOT NULL
AND ($1::uuid[] IS NULL OR c.id = ANY($1))
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND (
    (c.csm_health_score IN (1, 2) AND NOT (t.avg_sentiment < -0.3 OR (t.avg_sentiment < -0.1 AND t.slope_per_week < -0.1)))
    OR
    ((t.avg_sentiment < -0.3 OR (t.avg_sentiment < -0.1 AND t.slope_per_week < -0.1)) AND c.csm_health_score NOT IN (1, 2))
    OR
    (c.csm_health_score IN (4, 5) AND (t.avg_sentiment < -0.1 OR t.slope_per_week < -0.05))
    OR
    (NOT (t.avg_sentiment < -0.1 OR t.slope_per_week < -0.05) AND c.csm_health_score IN (1, 2, 3))
)
ORDER BY arr DESC NULLS LAST
LIMIT $2;

-- name: GetAtRiskTimeFiltered :many
-- Get at-risk accounts with details filtered by time window
-- $1 = limit, $2 = window_start, $3 = window_end
WITH account_source_weights AS (
    SELECT 'gong_call'::text AS source_type, (2.0)::real AS weight
    UNION ALL SELECT 'gmail_email'::text, 1.0
    UNION ALL SELECT 'activity_log'::text, 1.0
    UNION ALL SELECT 'calendar_event'::text, 0.5
),
support_source_weights AS (
    SELECT 'zendesk_comment'::text AS source_type, (1.0)::real AS weight
),
interaction_sentiments AS (
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        ic.occurred_at,
        percentile_cont((0.5)::double precision) WITHIN GROUP (ORDER BY (ic.sentiment)::double precision) AS median_sentiment,
        LEAST(1.0, exp((('-0.02'::numeric * EXTRACT(epoch FROM ($3::timestamp - ic.occurred_at))) / 86400.0)))::real AS recency_weight
    FROM interaction_chunks ic
    JOIN companies cf ON cf.id = ic.company_id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(cf.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= $2::timestamp
      AND ic.occurred_at <= $3::timestamp
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at
),
account_sentiments AS (
    SELECT
        isen.company_id,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS avg_account_sentiment,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(ssw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(ssw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS avg_support_sentiment
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    LEFT JOIN support_source_weights ssw ON isen.source_type = ssw.source_type
    GROUP BY isen.company_id
),
recent_account_sentiments AS (
    SELECT
        isen.company_id,
        date_trunc('week', isen.occurred_at)::date AS week,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS week_avg
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    WHERE isen.source_type <> 'zendesk_comment'
    GROUP BY isen.company_id, date_trunc('week', isen.occurred_at)::date
),
slopes AS (
    SELECT
        numbered.company_id,
        CASE
            WHEN COUNT(*) < 2 THEN 0::real
            ELSE (((COUNT(*)::double precision * SUM((numbered.row_num)::double precision * numbered.week_avg))
                - (SUM(numbered.row_num)::double precision * SUM(numbered.week_avg)))
                / NULLIF(((COUNT(*)::numeric * SUM(numbered.row_num * numbered.row_num))
                - (SUM(numbered.row_num) * SUM(numbered.row_num)))::double precision, 0))::real
        END AS slope_per_week
    FROM (
        SELECT
            recent_account_sentiments.company_id,
            recent_account_sentiments.week_avg,
            (row_number() OVER (PARTITION BY recent_account_sentiments.company_id ORDER BY recent_account_sentiments.week) - 1) AS row_num
        FROM recent_account_sentiments
    ) numbered
    GROUP BY numbered.company_id
),
time_window_sentiment AS (
    SELECT
        c.id AS company_id,
        COALESCE(acct.avg_account_sentiment, 0)::real AS avg_sentiment,
        COALESCE(s.slope_per_week, 0)::real AS slope_per_week
    FROM companies c
    LEFT JOIN account_sentiments acct ON c.id = acct.company_id
    LEFT JOIN slopes s ON c.id = s.company_id
)
SELECT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    (
        SELECT MAX(activity_date) FROM (
            SELECT received_at as activity_date FROM gmail_emails WHERE company_id = c.id AND received_at <= NOW() AND received_at >= $2::timestamp
            UNION ALL
            SELECT start_time FROM google_calendar_events WHERE company_id = c.id AND status != 'cancelled' AND start_time <= NOW() AND start_time >= $2::timestamp
            UNION ALL
            SELECT started_at FROM gong_calls WHERE company_id = c.id AND started_at <= NOW() AND started_at >= $2::timestamp
            UNION ALL
            SELECT l.activity_date
            FROM activity_logs l
            WHERE l.company_id = c.id
            AND l.activity_date <= NOW()
            AND l.activity_date >= $2::timestamp
            AND EXISTS (
                SELECT 1
                FROM activity_log_external_attendees a
                WHERE a.activity_log_id = l.id
            )
        ) activities
    ) as last_touch,
    (
        -- Get next renewal from CURRENTLY ACTIVE contracts (not expired ones in time window)
        SELECT MIN(opp.term_end_date)
        FROM opportunities opp
        WHERE opp.company_id = c.id
        AND opp.stage_name = 'Closed Won'
        AND opp.term_start_date <= CURRENT_DATE
        AND opp.term_end_date >= CURRENT_DATE
    ) as next_renewal,
    (
        SELECT COUNT(*)
        FROM zendesk_tickets t
        WHERE t.company_id = c.id
        AND t.priority IN ('urgent', 'high')
        AND t.status IN ('new', 'open', 'pending', 'hold')
    )::int as critical_ticket_count,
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
    COALESCE(t.avg_sentiment, 0)::real as avg_sentiment,
    COALESCE(t.slope_per_week, 0)::real as slope_per_week
FROM companies c
JOIN account_health_status h ON c.id = h.company_id
LEFT JOIN time_window_sentiment t ON c.id = t.company_id
LEFT JOIN (
    SELECT company_id, SUM(arr)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
    AND term_start_date <= CURRENT_DATE
    AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE h.health_status IN ('at_risk', 'needs_attention')
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
ORDER BY
    CASE h.health_status WHEN 'at_risk' THEN 1 ELSE 2 END,
    arr.total_arr DESC NULLS LAST
LIMIT $1;

-- name: GetAtRiskTimeFilteredWithCompanies :many
-- Get at-risk accounts with details filtered by company IDs and time window
-- $1 = company_ids, $2 = limit, $3 = window_start, $4 = window_end
WITH account_source_weights AS (
    SELECT 'gong_call'::text AS source_type, (2.0)::real AS weight
    UNION ALL SELECT 'gmail_email'::text, 1.0
    UNION ALL SELECT 'activity_log'::text, 1.0
    UNION ALL SELECT 'calendar_event'::text, 0.5
),
support_source_weights AS (
    SELECT 'zendesk_comment'::text AS source_type, (1.0)::real AS weight
),
interaction_sentiments AS (
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        ic.occurred_at,
        percentile_cont((0.5)::double precision) WITHIN GROUP (ORDER BY (ic.sentiment)::double precision) AS median_sentiment,
        LEAST(1.0, exp((('-0.02'::numeric * EXTRACT(epoch FROM ($4::timestamp - ic.occurred_at))) / 86400.0)))::real AS recency_weight
    FROM interaction_chunks ic
    JOIN companies cf ON cf.id = ic.company_id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(cf.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= $3::timestamp
      AND ic.occurred_at <= $4::timestamp
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at
),
account_sentiments AS (
    SELECT
        isen.company_id,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS avg_account_sentiment,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(ssw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(ssw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS avg_support_sentiment
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    LEFT JOIN support_source_weights ssw ON isen.source_type = ssw.source_type
    GROUP BY isen.company_id
),
recent_account_sentiments AS (
    SELECT
        isen.company_id,
        date_trunc('week', isen.occurred_at)::date AS week,
        (COALESCE((SUM(((isen.median_sentiment * COALESCE(asw.weight, 0::real)) * isen.recency_weight))
            / NULLIF(SUM((COALESCE(asw.weight, 0::real) * isen.recency_weight)), 0)), 0))::real AS week_avg
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    WHERE isen.source_type <> 'zendesk_comment'
    GROUP BY isen.company_id, date_trunc('week', isen.occurred_at)::date
),
slopes AS (
    SELECT
        numbered.company_id,
        CASE
            WHEN COUNT(*) < 2 THEN 0::real
            ELSE (((COUNT(*)::double precision * SUM((numbered.row_num)::double precision * numbered.week_avg))
                - (SUM(numbered.row_num)::double precision * SUM(numbered.week_avg)))
                / NULLIF(((COUNT(*)::numeric * SUM(numbered.row_num * numbered.row_num))
                - (SUM(numbered.row_num) * SUM(numbered.row_num)))::double precision, 0))::real
        END AS slope_per_week
    FROM (
        SELECT
            recent_account_sentiments.company_id,
            recent_account_sentiments.week_avg,
            (row_number() OVER (PARTITION BY recent_account_sentiments.company_id ORDER BY recent_account_sentiments.week) - 1) AS row_num
        FROM recent_account_sentiments
    ) numbered
    GROUP BY numbered.company_id
),
time_window_sentiment AS (
    SELECT
        c.id AS company_id,
        COALESCE(acct.avg_account_sentiment, 0)::real AS avg_sentiment,
        COALESCE(s.slope_per_week, 0)::real AS slope_per_week
    FROM companies c
    LEFT JOIN account_sentiments acct ON c.id = acct.company_id
    LEFT JOIN slopes s ON c.id = s.company_id
)
SELECT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    (
        SELECT MAX(activity_date) FROM (
            SELECT received_at as activity_date FROM gmail_emails WHERE company_id = c.id AND received_at <= NOW() AND received_at >= $3::timestamp
            UNION ALL
            SELECT start_time FROM google_calendar_events WHERE company_id = c.id AND status != 'cancelled' AND start_time <= NOW() AND start_time >= $3::timestamp
            UNION ALL
            SELECT started_at FROM gong_calls WHERE company_id = c.id AND started_at <= NOW() AND started_at >= $3::timestamp
            UNION ALL
            SELECT l.activity_date
            FROM activity_logs l
            WHERE l.company_id = c.id
            AND l.activity_date <= NOW()
            AND l.activity_date >= $3::timestamp
            AND EXISTS (
                SELECT 1
                FROM activity_log_external_attendees a
                WHERE a.activity_log_id = l.id
            )
        ) activities
    ) as last_touch,
    (
        -- Get next renewal from CURRENTLY ACTIVE contracts (not expired ones in time window)
        SELECT MIN(opp.term_end_date)
        FROM opportunities opp
        WHERE opp.company_id = c.id
        AND opp.stage_name = 'Closed Won'
        AND opp.term_start_date <= CURRENT_DATE
        AND opp.term_end_date >= CURRENT_DATE
    ) as next_renewal,
    (
        SELECT COUNT(*)
        FROM zendesk_tickets t
        WHERE t.company_id = c.id
        AND t.priority IN ('urgent', 'high')
        AND t.status IN ('new', 'open', 'pending', 'hold')
    )::int as critical_ticket_count,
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
    COALESCE(t.avg_sentiment, 0)::real as avg_sentiment,
    COALESCE(t.slope_per_week, 0)::real as slope_per_week
FROM companies c
JOIN account_health_status h ON c.id = h.company_id
LEFT JOIN time_window_sentiment t ON c.id = t.company_id
LEFT JOIN (
    SELECT company_id, SUM(arr)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
    AND term_start_date <= CURRENT_DATE
    AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON arr.company_id = c.id
WHERE h.health_status IN ('at_risk', 'needs_attention')
AND ($1::uuid[] IS NULL OR c.id = ANY($1))
AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
ORDER BY
    CASE h.health_status WHEN 'at_risk' THEN 1 ELSE 2 END,
    arr.total_arr DESC NULLS LAST
LIMIT $2;
