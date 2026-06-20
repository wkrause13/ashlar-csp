-- ============================================================================
-- Sentiment Reporting Queries
-- ============================================================================
-- 
-- IMPORTANT: This file contains two distinct threshold systems. Changes here
-- must be synchronized with internal/api/sentiment_reporting_handlers.go
--
-- ============================================================================
-- INTERACTION-LEVEL LABEL THRESHOLDS
-- ============================================================================
-- Applied to individual interactions based purely on sentiment score.
-- Used for: neg_rate calculations, neg_interactions counts
--
--   negative: sentiment < -0.2
--   neutral:  sentiment >= -0.2 AND sentiment <= 0.2
--   positive: sentiment > 0.2
--
-- ============================================================================
-- ACCOUNT-LEVEL RISK THRESHOLDS
-- ============================================================================
-- Applied to account averages considering BOTH sentiment AND trend (slope).
-- Used for: risk distribution, risk scoring, account categorization
--
--   critical: sentiment < -0.3
--             OR (sentiment < -0.1 AND slope < -0.1/week)
--   at_risk:  sentiment >= -0.3 AND sentiment < -0.1
--             OR slope < -0.05/week
--   neutral:  sentiment >= -0.1 AND sentiment <= 0.1 AND slope >= -0.05/week
--   healthy:  sentiment > 0.1 AND slope >= -0.05/week
--
-- Note: An account can be "at_risk" even with neutral average sentiment if
-- the trend is declining. This is intentional: a single negative interaction
-- isn't alarming, but a pattern of declining sentiment indicates relationship risk.
--
-- ============================================================================
-- DUAL SENTIMENT SYSTEM
-- ============================================================================
-- Sentiment is split into two categories:
--   - Support Sentiment: zendesk_comment only (customer support interactions)
--   - Account Sentiment: all other sources (calls, emails, meetings, notes)
--
-- Risk categories are calculated using ONLY Account Sentiment, as support
-- interactions are reactive and lagging indicators, while proactive
-- interactions (calls, emails) better predict relationship health.
--
-- ============================================================================
-- SOURCE TYPE WEIGHTS
-- ============================================================================
-- Different interaction sources have varying signal quality for sentiment.
-- These weights reflect the reliability and richness of sentiment signals:
--   - gong_call: 2.0 (highest - direct customer voice, tone-rich)
--   - zendesk_comment: 1.0 (support interactions - separate category)
--   - gmail_email: 1.0 (medium - may include automated/transactional content)
--   - activity_log: 1.0 (manual notes and summaries)
--   - calendar_event: 0.5 (lowest - mostly metadata, little sentiment content)
--
-- ============================================================================
-- RECENCY WEIGHTING
-- ============================================================================
-- Recent interactions are weighted more heavily using exponential decay:
--   recency_weight = exp(-0.02 * days_ago)
--
-- This gives approximately:
--   - Today: 1.00
--   - 7 days ago: 0.87
--   - 30 days ago: 0.55
--   - 60 days ago: 0.30
--   - 90 days ago: 0.17
--
-- The final combined weight is: source_weight * recency_weight
-- This ensures both source quality AND recency contribute to the aggregation.
--
-- These values must stay in sync with:
--   - internal/api/sentiment_reporting_handlers.go (RecencyDecayRate)
--
-- ============================================================================

-- name: GetPortfolioSentimentTrend :many
-- Aggregate sentiment time series across all companies for portfolio trend
-- Parameters: $1=days, $2=source_types[], $3=date_trunc, $4=segment_filter
-- Returns both Account Sentiment (non-zendesk) and Support Sentiment (zendesk only)
-- Uses combined source-type and recency weighted averages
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
company_arr AS (
    -- Calculate total active ARR per company from opportunities
    SELECT company_id, COALESCE(SUM(arr), 0)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
),
interaction_medians AS (
    SELECT
        ic.interaction_id,
        ic.occurred_at::date as date,
        ic.source_type,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) as median_sentiment,
        -- Recency weight: exp(-0.02 * days_ago)
        EXP(-0.02 * EXTRACT(EPOCH FROM (NOW() - ic.occurred_at)) / 86400.0)::real as recency_weight
    FROM interaction_chunks ic
    JOIN companies c ON ic.company_id = c.id
    LEFT JOIN company_arr carr ON c.id = carr.company_id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= NOW() - ($1::int || ' days')::interval
      AND ic.occurred_at <= NOW()  -- Exclude future dates (e.g., recurring calendar events)
      AND ($2::text[] IS NULL OR array_length($2::text[], 1) IS NULL OR ic.source_type = ANY($2))
      AND ($4::text IS NULL OR $4 = '' OR c.territory_region = $4 OR c.csm_owner = $4
           OR ($4 = 'Small' AND COALESCE(carr.total_arr, 0) < 100000)
           OR ($4 = 'Medium' AND COALESCE(carr.total_arr, 0) >= 100000 AND COALESCE(carr.total_arr, 0) < 500000)
           OR ($4 = 'Large' AND COALESCE(carr.total_arr, 0) >= 500000 AND COALESCE(carr.total_arr, 0) < 1000000)
           OR ($4 = 'Extra Large' AND COALESCE(carr.total_arr, 0) >= 1000000))
    GROUP BY ic.interaction_id, ic.source_type, ic.occurred_at
),
bucketed AS (
    SELECT
        DATE_TRUNC($3, im.date)::date as bucket,
        -- Account sentiment: non-zendesk sources (COALESCE to 0 when no account interactions)
        COALESCE(SUM(im.median_sentiment * COALESCE(asw.weight, 0) * im.recency_weight) /
         NULLIF(SUM(COALESCE(asw.weight, 0) * im.recency_weight), 0), 0)::real as avg_account_sentiment,
        -- Support sentiment: zendesk only (COALESCE to 0 when no support interactions)
        COALESCE(SUM(im.median_sentiment * COALESCE(ssw.weight, 0) * im.recency_weight) /
         NULLIF(SUM(COALESCE(ssw.weight, 0) * im.recency_weight), 0), 0)::real as avg_support_sentiment,
        COUNT(*) FILTER (WHERE im.source_type != 'zendesk_comment') as account_interaction_count,
        COUNT(*) FILTER (WHERE im.source_type = 'zendesk_comment') as support_interaction_count
    FROM interaction_medians im
    LEFT JOIN account_source_weights asw ON im.source_type = asw.source_type
    LEFT JOIN support_source_weights ssw ON im.source_type = ssw.source_type
    GROUP BY bucket
)
SELECT
    bucket,
    avg_account_sentiment,
    avg_support_sentiment,
    account_interaction_count,
    support_interaction_count
FROM bucketed
ORDER BY bucket;

-- name: GetSentimentDistribution :one
-- Count accounts by risk category based on Account Sentiment and slope
-- Parameters: $1=days, $2=source_types[], $3=segment_filter
-- Risk categories use ONLY Account Sentiment (excludes zendesk)
-- Uses combined source-type and recency weighted averages
WITH account_source_weights AS (
    -- Account sentiment sources (excludes zendesk for risk calculation)
    SELECT 'gong_call'::text as source_type, 2.0::real as weight
    UNION ALL SELECT 'gmail_email', 1.0
    UNION ALL SELECT 'activity_log', 1.0
    UNION ALL SELECT 'calendar_event', 0.5
),
company_arr AS (
    -- Calculate total active ARR per company from opportunities
    SELECT company_id, COALESCE(SUM(arr), 0)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
),
interaction_sentiments AS (
    -- First aggregate to interaction level with median and recency weight
    -- Filter to account sources only (excludes zendesk_comment)
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        ic.occurred_at,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) as median_sentiment,
        -- Recency weight: exp(-0.02 * days_ago)
        EXP(-0.02 * EXTRACT(EPOCH FROM (NOW() - ic.occurred_at)) / 86400.0)::real as recency_weight
    FROM interaction_chunks ic
    JOIN companies c ON ic.company_id = c.id
    LEFT JOIN company_arr carr ON c.id = carr.company_id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= NOW() - ($1::int || ' days')::interval
      AND ic.occurred_at <= NOW()  -- Exclude future dates (e.g., recurring calendar events)
      AND ic.source_type != 'zendesk_comment'  -- Exclude zendesk for risk calculation
      AND ($2::text[] IS NULL OR array_length($2::text[], 1) IS NULL OR ic.source_type = ANY($2))
      AND ($3::text IS NULL OR $3 = '' OR c.territory_region = $3 OR c.csm_owner = $3
           OR ($3 = 'Small' AND COALESCE(carr.total_arr, 0) < 100000)
           OR ($3 = 'Medium' AND COALESCE(carr.total_arr, 0) >= 100000 AND COALESCE(carr.total_arr, 0) < 500000)
           OR ($3 = 'Large' AND COALESCE(carr.total_arr, 0) >= 500000 AND COALESCE(carr.total_arr, 0) < 1000000)
           OR ($3 = 'Extra Large' AND COALESCE(carr.total_arr, 0) >= 1000000))
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at
),
account_sentiments AS (
    -- Aggregate to account level with combined source + recency weights
    SELECT
        isen.company_id,
        (SUM(isen.median_sentiment * COALESCE(sw.weight, 1.0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(sw.weight, 1.0) * isen.recency_weight), 0))::real as avg_account_sentiment,
        COUNT(DISTINCT isen.interaction_id)::int as interaction_count
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights sw ON isen.source_type = sw.source_type
    GROUP BY isen.company_id
    HAVING COUNT(DISTINCT isen.interaction_id) >= 3  -- minimum interactions for statistical confidence
),
recent_sentiments AS (
    -- Weekly aggregation also uses combined weighting
    SELECT
        isen.company_id,
        DATE_TRUNC('week', isen.occurred_at)::date as week,
        (SUM(isen.median_sentiment * COALESCE(sw.weight, 1.0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(sw.weight, 1.0) * isen.recency_weight), 0))::real as week_avg
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights sw ON isen.source_type = sw.source_type
    GROUP BY isen.company_id, DATE_TRUNC('week', isen.occurred_at)::date
),
slopes AS (
    -- Calculate linear regression slope per company
    -- Formula: slope = (n*Σ(xy) - Σx*Σy) / (n*Σ(x²) - (Σx)²)
    -- This is the least-squares linear regression slope formula
    SELECT
        company_id,
        CASE
            WHEN COUNT(*) < 2 THEN 0
            ELSE (
                (COUNT(*) * SUM(row_num * week_avg) - SUM(row_num) * SUM(week_avg))::float /
                NULLIF((COUNT(*) * SUM(row_num * row_num) - SUM(row_num) * SUM(row_num))::float, 0)
            )::real
        END as account_slope_per_week
    FROM (
        SELECT
            company_id,
            week_avg,
            ROW_NUMBER() OVER (PARTITION BY company_id ORDER BY week ASC) - 1 as row_num
        FROM recent_sentiments
    ) numbered
    GROUP BY company_id
)
SELECT
    COUNT(*) FILTER (
        WHERE avg_account_sentiment < -0.3 OR (avg_account_sentiment < -0.1 AND account_slope_per_week < -0.1)
    )::int as critical_count,
    COUNT(*) FILTER (
        WHERE (avg_account_sentiment >= -0.3 AND avg_account_sentiment < -0.1) OR account_slope_per_week < -0.05
    )::int as at_risk_count,
    COUNT(*) FILTER (
        WHERE avg_account_sentiment > 0 AND account_slope_per_week >= -0.05
    )::int as healthy_count,
    COUNT(*) FILTER (
        WHERE avg_account_sentiment >= -0.1 AND avg_account_sentiment <= 0.1 AND account_slope_per_week >= -0.05
    )::int as neutral_count,
    COUNT(*)::int as total_count
FROM account_sentiments acct_sent
LEFT JOIN slopes s ON acct_sent.company_id = s.company_id;

-- name: GetTopRiskAccounts :many
-- Get top N accounts by composite risk score
-- Parameters: $1=days, $2=source_types[], $3=limit, $4=risk_category, $5=segment_filter
-- Risk scoring uses ONLY Account Sentiment (excludes zendesk)
-- Returns both Account and Support sentiment for display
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
company_arr AS (
    -- Calculate total active ARR per company from opportunities
    SELECT company_id, COALESCE(SUM(arr), 0)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
),
all_interaction_sentiments AS (
    -- First aggregate ALL interactions to interaction level with median and recency weight
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        ic.occurred_at,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) as median_sentiment,
        EXP(-0.02 * EXTRACT(EPOCH FROM (NOW() - ic.occurred_at)) / 86400.0)::real as recency_weight
    FROM interaction_chunks ic
    JOIN companies c ON ic.company_id = c.id
    LEFT JOIN company_arr carr ON c.id = carr.company_id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= NOW() - ($1::int || ' days')::interval
      AND ic.occurred_at <= NOW()  -- Exclude future dates (e.g., recurring calendar events)
      AND ($2::text[] IS NULL OR array_length($2::text[], 1) IS NULL OR ic.source_type = ANY($2))
      AND ($5::text IS NULL OR $5 = '' OR c.territory_region = $5 OR c.csm_owner = $5
           OR ($5 = 'Small' AND COALESCE(carr.total_arr, 0) < 100000)
           OR ($5 = 'Medium' AND COALESCE(carr.total_arr, 0) >= 100000 AND COALESCE(carr.total_arr, 0) < 500000)
           OR ($5 = 'Large' AND COALESCE(carr.total_arr, 0) >= 500000 AND COALESCE(carr.total_arr, 0) < 1000000)
           OR ($5 = 'Extra Large' AND COALESCE(carr.total_arr, 0) >= 1000000))
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at
),
account_sentiments AS (
    -- Aggregate to account level with BOTH sentiment types
    SELECT
        isen.company_id,
        c.name as company_name,
        c.account_rating,
        -- Account sentiment (excludes zendesk) - COALESCE to 0 when no account interactions
        COALESCE(SUM(isen.median_sentiment * COALESCE(asw.weight, 0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(asw.weight, 0) * isen.recency_weight), 0), 0)::real as avg_account_sentiment,
        -- Support sentiment (zendesk only) - COALESCE to 0 when no support interactions
        COALESCE(SUM(isen.median_sentiment * COALESCE(ssw.weight, 0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(ssw.weight, 0) * isen.recency_weight), 0), 0)::real as avg_support_sentiment,
        COUNT(DISTINCT isen.interaction_id) FILTER (WHERE isen.source_type != 'zendesk_comment')::int as account_interaction_count
    FROM all_interaction_sentiments isen
    JOIN companies c ON isen.company_id = c.id
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    LEFT JOIN support_source_weights ssw ON isen.source_type = ssw.source_type
    GROUP BY isen.company_id, c.name, c.account_rating
    HAVING COUNT(DISTINCT isen.interaction_id) FILTER (WHERE isen.source_type != 'zendesk_comment') >= 3
),
recent_sentiments AS (
    -- Weekly aggregation for Account Sentiment only (for slope calculation)
    SELECT
        isen.company_id,
        DATE_TRUNC('week', isen.occurred_at)::date as week,
        COALESCE(SUM(isen.median_sentiment * COALESCE(asw.weight, 0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(asw.weight, 0) * isen.recency_weight), 0), 0)::real as week_avg
    FROM all_interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    WHERE isen.source_type != 'zendesk_comment'
    GROUP BY isen.company_id, DATE_TRUNC('week', isen.occurred_at)::date
),
slopes AS (
    -- Calculate linear regression slope per company (Account Sentiment only)
    SELECT
        company_id,
        CASE
            WHEN COUNT(*) < 2 THEN 0
            ELSE (
                (COUNT(*) * SUM(row_num * week_avg) - SUM(row_num) * SUM(week_avg))::float /
                NULLIF((COUNT(*) * SUM(row_num * row_num) - SUM(row_num) * SUM(row_num))::float, 0)
            )::real
        END as account_slope_per_week
    FROM (
        SELECT
            company_id,
            week_avg,
            ROW_NUMBER() OVER (PARTITION BY company_id ORDER BY week ASC) - 1 as row_num
        FROM recent_sentiments
    ) numbered
    GROUP BY company_id
),
risk_scores AS (
    SELECT
        acct_sent.company_id,
        acct_sent.company_name,
        acct_sent.account_rating,
        acct_sent.avg_account_sentiment,
        acct_sent.avg_support_sentiment,
        COALESCE(s.account_slope_per_week, 0)::real as account_slope_per_week,
        -- Composite risk score uses Account Sentiment only
        ((1.0 - (COALESCE(acct_sent.avg_account_sentiment, 0) + 1.0) / 2.0) * 0.67 +
         GREATEST(0.0, -COALESCE(s.account_slope_per_week, 0)) * 10.0 * 0.33)::real as risk_score
    FROM account_sentiments acct_sent
    LEFT JOIN slopes s ON acct_sent.company_id = s.company_id
),
account_risk_categories AS (
    -- Calculate risk category based on Account Sentiment only
    SELECT
        company_id,
        CASE
            WHEN avg_account_sentiment < -0.3 OR (avg_account_sentiment < -0.1 AND account_slope_per_week < -0.1) THEN 'critical'
            WHEN (avg_account_sentiment >= -0.3 AND avg_account_sentiment < -0.1) OR account_slope_per_week < -0.05 THEN 'at_risk'
            WHEN avg_account_sentiment > 0.1 AND account_slope_per_week >= -0.05 THEN 'healthy'
            ELSE 'neutral'
        END as risk_category
    FROM risk_scores
)
SELECT
    rs.company_id,
    rs.company_name,
    rs.account_rating,
    rs.avg_account_sentiment,
    rs.avg_support_sentiment,
    rs.account_slope_per_week,
    rs.risk_score
FROM risk_scores rs
INNER JOIN account_risk_categories arc ON rs.company_id = arc.company_id
WHERE $4::text IS NULL OR $4 = '' OR arc.risk_category = $4
ORDER BY rs.risk_score DESC
LIMIT $3;

-- name: GetSentimentBySegment :many
-- Group sentiment stats by segment field
-- $3 is the segment field: 'territory_region', 'csm_owner', or 'account_size'
-- account_size segments by ARR: Small (<$100k), Medium ($100k-$500k), Large ($500k-$1M), Extra Large (>=$1M)
-- Returns both Account and Support sentiment per segment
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
company_arr AS (
    -- Calculate total active ARR per company from opportunities
    -- Active means: Closed Won, term has started, term hasn't ended
    SELECT company_id, COALESCE(SUM(arr), 0)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
),
interaction_sentiments AS (
    -- First aggregate to interaction level with median and recency weight
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) as median_sentiment,
        -- Recency weight: exp(-0.02 * days_ago)
        EXP(-0.02 * EXTRACT(EPOCH FROM (NOW() - ic.occurred_at)) / 86400.0)::real as recency_weight
    FROM interaction_chunks ic
    JOIN companies c ON ic.company_id = c.id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= NOW() - ($1::int || ' days')::interval
      AND ic.occurred_at <= NOW()  -- Exclude future dates (e.g., recurring calendar events)
      AND ($2::text[] IS NULL OR array_length($2::text[], 1) IS NULL OR ic.source_type = ANY($2))
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at
),
account_sentiments AS (
    -- Aggregate to account level with both sentiment types
    SELECT
        isen.company_id,
        c.territory_region,
        c.csm_owner,
        COALESCE(carr.total_arr, 0) as total_arr,
        -- ARR-based account size segment
        CASE
            WHEN COALESCE(carr.total_arr, 0) < 100000 THEN 'Small'
            WHEN COALESCE(carr.total_arr, 0) < 500000 THEN 'Medium'
            WHEN COALESCE(carr.total_arr, 0) < 1000000 THEN 'Large'
            ELSE 'Extra Large'
        END as account_size,
        -- Account sentiment (excludes zendesk) - COALESCE to 0 when no account interactions
        COALESCE(SUM(isen.median_sentiment * COALESCE(asw.weight, 0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(asw.weight, 0) * isen.recency_weight), 0), 0)::real as avg_account_sentiment,
        -- Support sentiment (zendesk only) - COALESCE to 0 when no support interactions
        COALESCE(SUM(isen.median_sentiment * COALESCE(ssw.weight, 0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(ssw.weight, 0) * isen.recency_weight), 0), 0)::real as avg_support_sentiment,
        COUNT(DISTINCT isen.interaction_id)::int as interaction_count
    FROM interaction_sentiments isen
    JOIN companies c ON isen.company_id = c.id
    LEFT JOIN company_arr carr ON c.id = carr.company_id
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    LEFT JOIN support_source_weights ssw ON isen.source_type = ssw.source_type
    GROUP BY isen.company_id, c.territory_region, c.csm_owner, carr.total_arr
    HAVING COUNT(DISTINCT isen.interaction_id) >= 3
)
SELECT
    $3::text as segment_type,
    CASE $3
        WHEN 'territory_region' THEN territory_region::text
        WHEN 'csm_owner' THEN csm_owner::text
        WHEN 'account_size' THEN account_size::text
        ELSE NULL::text
    END as segment_value,
    AVG(avg_account_sentiment)::real as avg_account_sentiment,
    AVG(avg_support_sentiment)::real as avg_support_sentiment,
    COALESCE(STDDEV(avg_account_sentiment), 0)::real as volatility,
    COUNT(*)::int as account_count
FROM account_sentiments
WHERE CASE $3
        WHEN 'territory_region' THEN territory_region IS NOT NULL
        WHEN 'csm_owner' THEN csm_owner IS NOT NULL
        WHEN 'account_size' THEN true  -- Always true since we default to 'Small' for 0 ARR
        ELSE false
    END
GROUP BY segment_type, segment_value
ORDER BY avg_account_sentiment ASC;

-- name: ListAccountsWithSentiment :many
-- Main query for accounts table with pagination and sorting
-- Parameters: $1=days, $2=source_types[], $3=segment_filter, $4=bucket_unit, $5=sort_by, $6=limit, $7=offset, $8=risk_category, $9=sort_dir (ASC or DESC)
-- Returns both Account and Support sentiment; risk categories use Account Sentiment only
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
company_arr AS (
    -- Calculate total active ARR per company from opportunities
    -- Active means: Closed Won, term has started, term hasn't ended
    SELECT company_id, COALESCE(SUM(arr), 0)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
),
interaction_sentiments AS (
    -- First aggregate to interaction level with median and recency weight
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        ic.occurred_at,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) as median_sentiment,
        MAX(ic.severity_score) as max_severity_score,
        MAX(ic.affect_strength) as max_affect_strength,
        MIN(ic.sentiment) as min_sentiment,
        -- Recency weight: exp(-0.02 * days_ago)
        EXP(-0.02 * EXTRACT(EPOCH FROM (NOW() - ic.occurred_at)) / 86400.0)::real as recency_weight
    FROM interaction_chunks ic
    JOIN companies c ON ic.company_id = c.id
    LEFT JOIN company_arr carr ON c.id = carr.company_id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= NOW() - ($1::int || ' days')::interval
      AND ic.occurred_at <= NOW()  -- Exclude future dates (e.g., recurring calendar events)
      AND ($2::text[] IS NULL OR array_length($2::text[], 1) IS NULL OR ic.source_type = ANY($2))
      AND ($3::text IS NULL OR $3 = '' OR c.territory_region = $3 OR c.csm_owner = $3
           OR ($3 = 'Small' AND COALESCE(carr.total_arr, 0) < 100000)
           OR ($3 = 'Medium' AND COALESCE(carr.total_arr, 0) >= 100000 AND COALESCE(carr.total_arr, 0) < 500000)
           OR ($3 = 'Large' AND COALESCE(carr.total_arr, 0) >= 500000 AND COALESCE(carr.total_arr, 0) < 1000000)
           OR ($3 = 'Extra Large' AND COALESCE(carr.total_arr, 0) >= 1000000))
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at
),
account_sentiments AS (
    -- Aggregate to account level with both sentiment types
    SELECT
        isen.company_id,
        c.name,
        c.account_rating,
        c.csm_owner,
        COALESCE(carr.total_arr, 0)::numeric as total_arr,
        -- Account sentiment (excludes zendesk) - COALESCE to 0 when no account interactions
        COALESCE(SUM(isen.median_sentiment * COALESCE(asw.weight, 0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(asw.weight, 0) * isen.recency_weight), 0), 0)::real as avg_account_sentiment,
        -- Support sentiment (zendesk only) - COALESCE to 0 when no support interactions
        COALESCE(SUM(isen.median_sentiment * COALESCE(ssw.weight, 0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(ssw.weight, 0) * isen.recency_weight), 0), 0)::real as avg_support_sentiment,
        COALESCE(STDDEV(isen.median_sentiment), 0)::real as volatility,
        COUNT(DISTINCT isen.interaction_id)::int as total_interactions,
        COUNT(DISTINCT isen.interaction_id) FILTER (WHERE isen.median_sentiment <= -0.2)::int as neg_interactions,
        MAX(isen.occurred_at)::timestamptz as last_activity,
        -- Severity and affect aggregations (exclude zendesk to match High Impact card logic)
        COALESCE(MAX(isen.max_severity_score) FILTER (WHERE isen.source_type != 'zendesk_comment'), 0)::real as max_severity_score,
        COALESCE(MAX(isen.max_affect_strength) FILTER (WHERE isen.source_type != 'zendesk_comment'), 0)::real as max_affect_strength,
        COALESCE(MIN(isen.min_sentiment), 0)::real as sentiment_min,
        COUNT(DISTINCT isen.interaction_id) FILTER (WHERE isen.max_severity_score >= 0.5 AND isen.source_type != 'zendesk_comment')::int as high_severity_count
    FROM interaction_sentiments isen
    JOIN companies c ON isen.company_id = c.id
    LEFT JOIN company_arr carr ON c.id = carr.company_id
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    LEFT JOIN support_source_weights ssw ON isen.source_type = ssw.source_type
    GROUP BY isen.company_id, c.name, c.account_rating, c.csm_owner, carr.total_arr
),
sparkline_data AS (
    -- Sparkline uses Account Sentiment only (excludes zendesk)
    SELECT
        isen.company_id,
        DATE_TRUNC($4, isen.occurred_at)::date as bucket,
        COALESCE(SUM(isen.median_sentiment * COALESCE(asw.weight, 0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(asw.weight, 0) * isen.recency_weight), 0), 0)::real as bucket_sentiment
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    WHERE isen.source_type != 'zendesk_comment'
    GROUP BY isen.company_id, DATE_TRUNC($4, isen.occurred_at)::date
),
sparkline_json AS (
    SELECT
        company_id,
        COALESCE(JSON_AGG(bucket_sentiment ORDER BY bucket), '[]'::json) as sparkline_data
    FROM sparkline_data
    GROUP BY company_id
),
slopes AS (
    -- Slope calculated from Account Sentiment only
    SELECT
        company_id,
        CASE
            WHEN COUNT(*) < 2 THEN 0
            ELSE (
                (COUNT(*) * SUM(row_num * bucket_sentiment) - SUM(row_num) * SUM(bucket_sentiment))::float /
                NULLIF((COUNT(*) * SUM(row_num * row_num) - SUM(row_num) * SUM(row_num))::float, 0)
            )::real
        END as account_slope_per_week
    FROM (
        SELECT
            company_id,
            bucket_sentiment,
            ROW_NUMBER() OVER (PARTITION BY company_id ORDER BY bucket ASC) - 1 as row_num
        FROM sparkline_data
    ) numbered
    GROUP BY company_id
),
primary_negative_source AS (
    -- Primary negative source from Account Sentiment sources only
    SELECT
        isen.company_id,
        isen.source_type,
        (SUM(isen.median_sentiment * COALESCE(asw.weight, 0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(asw.weight, 0) * isen.recency_weight), 0))::real as source_sentiment,
        ROW_NUMBER() OVER (PARTITION BY isen.company_id ORDER BY
            (SUM(isen.median_sentiment * COALESCE(asw.weight, 0) * isen.recency_weight) /
             NULLIF(SUM(COALESCE(asw.weight, 0) * isen.recency_weight), 0)) ASC
        ) as rn
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    WHERE isen.source_type != 'zendesk_comment'
    GROUP BY isen.company_id, isen.source_type
),
account_risk_categories AS (
    -- Calculate risk category based on Account Sentiment only
    SELECT
        acct.company_id,
        CASE
            WHEN acct.avg_account_sentiment < -0.3 OR (acct.avg_account_sentiment < -0.1 AND COALESCE(s.account_slope_per_week, 0) < -0.1) THEN 'critical'
            WHEN (acct.avg_account_sentiment >= -0.3 AND acct.avg_account_sentiment < -0.1) OR COALESCE(s.account_slope_per_week, 0) < -0.05 THEN 'at_risk'
            WHEN acct.avg_account_sentiment > 0.1 AND COALESCE(s.account_slope_per_week, 0) >= -0.05 THEN 'healthy'
            ELSE 'neutral'
        END as risk_category
    FROM account_sentiments acct
    LEFT JOIN slopes s ON acct.company_id = s.company_id
)
SELECT
    acct.company_id,
    acct.name,
    acct.account_rating,
    acct.csm_owner,
    acct.total_arr,
    acct.avg_account_sentiment,
    acct.avg_support_sentiment,
    COALESCE(s.account_slope_per_week, 0)::real as account_slope_per_week,
    acct.volatility,
    acct.neg_interactions,
    acct.last_activity,
    pns.source_type as primary_negative_source,
    sj.sparkline_data,
    acct.max_severity_score,
    acct.max_affect_strength,
    acct.sentiment_min,
    acct.high_severity_count
FROM account_sentiments acct
LEFT JOIN slopes s ON acct.company_id = s.company_id
LEFT JOIN primary_negative_source pns ON acct.company_id = pns.company_id AND pns.rn = 1
LEFT JOIN sparkline_json sj ON acct.company_id = sj.company_id
INNER JOIN account_risk_categories arc ON acct.company_id = arc.company_id
WHERE $8::text IS NULL OR $8 = '' OR arc.risk_category = $8
ORDER BY
    -- Numeric sorts DESC
    CASE WHEN $9 = 'DESC' THEN
        CASE $5
            WHEN 'sentiment' THEN acct.avg_account_sentiment
            WHEN 'slope' THEN COALESCE(s.account_slope_per_week, 0)
            WHEN 'neg_interactions' THEN acct.neg_interactions::real
            ELSE NULL::real
        END
    END DESC NULLS LAST,
    -- Numeric sorts ASC
    CASE WHEN $9 = 'ASC' THEN
        CASE $5
            WHEN 'sentiment' THEN acct.avg_account_sentiment
            WHEN 'slope' THEN COALESCE(s.account_slope_per_week, 0)
            WHEN 'neg_interactions' THEN acct.neg_interactions::real
            ELSE NULL::real
        END
    END ASC NULLS LAST,
    -- Text sort DESC (name)
    CASE WHEN $9 = 'DESC' AND $5 = 'name' THEN acct.name ELSE NULL::text END DESC NULLS LAST,
    -- Text sort ASC (name)
    CASE WHEN $9 = 'ASC' AND $5 = 'name' THEN acct.name ELSE NULL::text END ASC NULLS LAST
LIMIT $6 OFFSET $7;

-- name: CountAccountsWithSentiment :one
-- Count total accounts for pagination
-- Parameters: $1=days, $2=source_types[], $3=segment_filter, $4=risk_category
-- Risk categories use Account Sentiment only (excludes zendesk)
WITH account_source_weights AS (
    -- Account sentiment sources (excludes zendesk)
    SELECT 'gong_call'::text as source_type, 2.0::real as weight
    UNION ALL SELECT 'gmail_email', 1.0
    UNION ALL SELECT 'activity_log', 1.0
    UNION ALL SELECT 'calendar_event', 0.5
),
company_arr AS (
    -- Calculate total active ARR per company from opportunities
    -- Active means: Closed Won, term has started, term hasn't ended
    SELECT company_id, COALESCE(SUM(arr), 0)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
),
interaction_sentiments AS (
    -- First aggregate to interaction level with median and recency weight
    -- Filter to account sources only for risk calculation
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        ic.occurred_at,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) as median_sentiment,
        -- Recency weight: exp(-0.02 * days_ago)
        EXP(-0.02 * EXTRACT(EPOCH FROM (NOW() - ic.occurred_at)) / 86400.0)::real as recency_weight
    FROM interaction_chunks ic
    JOIN companies c ON ic.company_id = c.id
    LEFT JOIN company_arr carr ON c.id = carr.company_id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= NOW() - ($1::int || ' days')::interval
      AND ic.occurred_at <= NOW()  -- Exclude future dates (e.g., recurring calendar events)
      AND ic.source_type != 'zendesk_comment'  -- Exclude zendesk for risk calculation
      AND ($2::text[] IS NULL OR array_length($2::text[], 1) IS NULL OR ic.source_type = ANY($2))
      AND ($3::text IS NULL OR $3 = '' OR c.territory_region = $3 OR c.csm_owner = $3
           OR ($3 = 'Small' AND COALESCE(carr.total_arr, 0) < 100000)
           OR ($3 = 'Medium' AND COALESCE(carr.total_arr, 0) >= 100000 AND COALESCE(carr.total_arr, 0) < 500000)
           OR ($3 = 'Large' AND COALESCE(carr.total_arr, 0) >= 500000 AND COALESCE(carr.total_arr, 0) < 1000000)
           OR ($3 = 'Extra Large' AND COALESCE(carr.total_arr, 0) >= 1000000))
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at
),
account_sentiments AS (
    -- Aggregate to account level with Account Sentiment only
    SELECT
        isen.company_id,
        (SUM(isen.median_sentiment * COALESCE(sw.weight, 1.0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(sw.weight, 1.0) * isen.recency_weight), 0))::real as avg_account_sentiment,
        COUNT(DISTINCT isen.interaction_id)::int as total_interactions
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights sw ON isen.source_type = sw.source_type
    GROUP BY isen.company_id
    HAVING COUNT(DISTINCT isen.interaction_id) >= 3
),
sparkline_data AS (
    -- Weekly aggregation for slope calculation (Account Sentiment only)
    SELECT
        isen.company_id,
        DATE_TRUNC('week', isen.occurred_at)::date as bucket,
        (SUM(isen.median_sentiment * COALESCE(sw.weight, 1.0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(sw.weight, 1.0) * isen.recency_weight), 0))::real as bucket_sentiment
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights sw ON isen.source_type = sw.source_type
    GROUP BY isen.company_id, DATE_TRUNC('week', isen.occurred_at)::date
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
        END as account_slope_per_week
    FROM (
        SELECT
            company_id,
            bucket_sentiment,
            ROW_NUMBER() OVER (PARTITION BY company_id ORDER BY bucket ASC) - 1 as row_num
        FROM sparkline_data
    ) numbered
    GROUP BY company_id
),
account_risk_categories AS (
    -- Calculate risk category based on Account Sentiment only
    SELECT
        acct.company_id,
        CASE
            WHEN acct.avg_account_sentiment < -0.3 OR (acct.avg_account_sentiment < -0.1 AND COALESCE(s.account_slope_per_week, 0) < -0.1) THEN 'critical'
            WHEN (acct.avg_account_sentiment >= -0.3 AND acct.avg_account_sentiment < -0.1) OR COALESCE(s.account_slope_per_week, 0) < -0.05 THEN 'at_risk'
            WHEN acct.avg_account_sentiment > 0.1 AND COALESCE(s.account_slope_per_week, 0) >= -0.05 THEN 'healthy'
            ELSE 'neutral'
        END as risk_category
    FROM account_sentiments acct
    LEFT JOIN slopes s ON acct.company_id = s.company_id
)
SELECT COUNT(*)::int FROM account_risk_categories
WHERE $4::text IS NULL OR $4 = '' OR risk_category = $4;

-- name: GetSeverityDistribution :one
-- Get distribution of accounts by max severity score
-- Parameters: $1=days, $2=source_types[]
WITH account_source_weights AS (
    SELECT 'gong_call'::text as source_type, 2.0::real as weight
    UNION ALL SELECT 'gmail_email', 1.0
    UNION ALL SELECT 'activity_log', 1.0
    UNION ALL SELECT 'calendar_event', 0.5
),
interaction_sentiments AS (
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        MAX(ic.severity_score) as max_severity_score,
        EXP(-0.02 * EXTRACT(EPOCH FROM (NOW() - ic.occurred_at)) / 86400.0)::real as recency_weight
    FROM interaction_chunks ic
    JOIN companies c ON ic.company_id = c.id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= NOW() - ($1::int || ' days')::interval
      AND ic.occurred_at <= NOW()
      AND ($2::text[] IS NULL OR array_length($2::text[], 1) IS NULL OR ic.source_type = ANY($2))
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at
),
account_severity AS (
    SELECT
        isen.company_id,
        COALESCE(MAX(isen.max_severity_score), 0)::real as max_severity_score,
        COUNT(DISTINCT isen.interaction_id)::int as interaction_count
    FROM interaction_sentiments isen
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    GROUP BY isen.company_id
    HAVING COUNT(DISTINCT isen.interaction_id) >= 3
)
SELECT
    COUNT(*) FILTER (WHERE max_severity_score >= 0.75)::int as critical_count,
    COUNT(*) FILTER (WHERE max_severity_score >= 0.5 AND max_severity_score < 0.75)::int as high_count,
    COUNT(*) FILTER (WHERE max_severity_score >= 0.25 AND max_severity_score < 0.5)::int as medium_count,
    COUNT(*) FILTER (WHERE max_severity_score < 0.25 OR max_severity_score IS NULL)::int as low_count,
    COUNT(*)::int as total_count
FROM account_severity;

-- name: GetHighImpactAccounts :many
-- Get accounts with high severity AND high affect (high impact issues)
-- Parameters: $1=days, $2=source_types[], $3=limit, $4=include_zendesk
WITH account_source_weights AS (
    SELECT 'gong_call'::text as source_type, 2.0::real as weight
    UNION ALL SELECT 'gmail_email', 1.0
    UNION ALL SELECT 'activity_log', 1.0
    UNION ALL SELECT 'calendar_event', 0.5
),
interaction_sentiments AS (
    SELECT
        ic.interaction_id,
        ic.company_id,
        ic.source_type,
        ic.occurred_at,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ic.sentiment) as median_sentiment,
        MAX(ic.severity_score) as max_severity_score,
        MAX(ic.affect_strength) as max_affect_strength,
        EXP(-0.02 * EXTRACT(EPOCH FROM (NOW() - ic.occurred_at)) / 86400.0)::real as recency_weight
    FROM interaction_chunks ic
    JOIN companies c ON ic.company_id = c.id
    WHERE ic.sentiment IS NOT NULL
      AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
      AND ic.occurred_at >= NOW() - ($1::int || ' days')::interval
      AND ic.occurred_at <= NOW()
      AND ($2::text[] IS NULL OR array_length($2::text[], 1) IS NULL OR ic.source_type = ANY($2))
      AND ($4::bool = true OR ic.source_type != 'zendesk_comment')
    GROUP BY ic.interaction_id, ic.company_id, ic.source_type, ic.occurred_at
),
account_sentiments AS (
    SELECT
        isen.company_id,
        c.name as company_name,
        c.account_rating,
        COALESCE(SUM(isen.median_sentiment * COALESCE(asw.weight, 0) * isen.recency_weight) /
         NULLIF(SUM(COALESCE(asw.weight, 0) * isen.recency_weight), 0), 0)::real as avg_account_sentiment,
        COALESCE(MAX(isen.max_severity_score), 0)::real as max_severity_score,
        COALESCE(MAX(isen.max_affect_strength), 0)::real as max_affect_strength
    FROM interaction_sentiments isen
    JOIN companies c ON isen.company_id = c.id
    LEFT JOIN account_source_weights asw ON isen.source_type = asw.source_type
    GROUP BY isen.company_id, c.name, c.account_rating
    HAVING COUNT(DISTINCT isen.interaction_id) >= 3
)
SELECT
    company_id,
    company_name,
    account_rating,
    avg_account_sentiment,
    max_severity_score,
    max_affect_strength
FROM account_sentiments
WHERE max_severity_score >= 0.5
  AND max_affect_strength >= 0.5
ORDER BY (max_severity_score + max_affect_strength) DESC
LIMIT $3;
