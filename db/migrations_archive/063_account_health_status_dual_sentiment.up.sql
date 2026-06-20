-- Update account_health_status to use dual sentiment system
-- Account Sentiment: excludes zendesk (used for health status)
-- Support Sentiment: zendesk only (stored for reference)

DROP MATERIALIZED VIEW IF EXISTS account_health_status;

CREATE MATERIALIZED VIEW account_health_status AS
WITH account_source_weights AS (
    -- Account sentiment sources (excludes zendesk)
    SELECT 'gong_call'::text as source_type, 2.0::real as weight
    UNION ALL SELECT 'gmail_email', 1.0
    UNION ALL SELECT 'activity_log', 1.0
    UNION ALL SELECT 'calendar_event', 0.5
),
support_source_weights AS (
    -- Support sentiment sources (zendesk only)
    SELECT 'zendesk_comment'::text as source_type, 1.0::real as weight
),
interaction_sentiments AS (
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        i.occurred_at,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) as median_sentiment,
        EXP(-0.02 * EXTRACT(EPOCH FROM (NOW() - i.occurred_at)) / 86400.0)::real as recency_weight
    FROM interaction_chunks ic
    JOIN interactions i ON ic.interaction_id = i.id
    WHERE ic.sentiment IS NOT NULL
      AND i.occurred_at >= NOW() - INTERVAL '90 days'
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, i.occurred_at
),
account_sentiments AS (
    -- Account sentiment (excludes zendesk)
    SELECT
        isen.company_id,
        COALESCE(SUM(isen.median_sentiment * COALESCE(asw.weight, 0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(asw.weight, 0) * isen.recency_weight), 0), 0)::real as avg_account_sentiment,
        -- Support sentiment (zendesk only)
        COALESCE(SUM(isen.median_sentiment * COALESCE(ssw.weight, 0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(ssw.weight, 0) * isen.recency_weight), 0), 0)::real as avg_support_sentiment
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    LEFT JOIN support_source_weights ssw ON isen.source_type = ssw.source_type
    GROUP BY isen.company_id
),
recent_account_sentiments AS (
    -- Weekly aggregation for Account Sentiment only (for slope calculation)
    SELECT
        isen.company_id,
        DATE_TRUNC('week', isen.occurred_at)::date as week,
        COALESCE(SUM(isen.median_sentiment * COALESCE(asw.weight, 0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(asw.weight, 0) * isen.recency_weight), 0), 0)::real as week_avg
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    WHERE isen.source_type != 'zendesk_comment'
    GROUP BY isen.company_id, DATE_TRUNC('week', isen.occurred_at)::date
),
slopes AS (
    -- Slope based on Account Sentiment only
    SELECT
        company_id,
        CASE
            WHEN COUNT(*) < 2 THEN 0
            ELSE (
                (COUNT(*) * SUM(row_num * week_avg) - SUM(row_num) * SUM(week_avg))::float /
                NULLIF((COUNT(*) * SUM(row_num * row_num) - SUM(row_num) * SUM(row_num))::float, 0)
            )::real
        END as slope_per_week
    FROM (
        SELECT
            company_id,
            week_avg,
            ROW_NUMBER() OVER (PARTITION BY company_id ORDER BY week ASC) - 1 as row_num
        FROM recent_account_sentiments
    ) numbered
    GROUP BY company_id
)
SELECT
    c.id as company_id,
    c.csm_health_score,
    COALESCE(acct.avg_account_sentiment, 0)::real as avg_sentiment,
    COALESCE(acct.avg_support_sentiment, 0)::real as avg_support_sentiment,
    COALESCE(s.slope_per_week, 0)::real as slope_per_week,
    CASE
        -- CSM Health Score takes precedence if present
        WHEN c.csm_health_score IN (1, 2) THEN 'at_risk'
        WHEN c.csm_health_score = 3 THEN 'needs_attention'
        WHEN c.csm_health_score IN (4, 5) THEN 'healthy'

        -- Fallback to Account Sentiment (excludes zendesk)
        WHEN acct.avg_account_sentiment < -0.3 OR (acct.avg_account_sentiment < -0.1 AND COALESCE(s.slope_per_week, 0) < -0.1) THEN 'at_risk'
        WHEN (acct.avg_account_sentiment >= -0.3 AND acct.avg_account_sentiment < -0.1) OR COALESCE(s.slope_per_week, 0) < -0.05 THEN 'needs_attention'

        -- Default
        ELSE 'healthy'
    END as health_status
FROM companies c
LEFT JOIN account_sentiments acct ON c.id = acct.company_id
LEFT JOIN slopes s ON c.id = s.company_id;

-- Create unique index on company_id for efficient lookups and REFRESH CONCURRENTLY
CREATE UNIQUE INDEX account_health_status_company_id_idx ON account_health_status (company_id);

-- Create index on health_status for filtering
CREATE INDEX account_health_status_health_status_idx ON account_health_status (health_status);
