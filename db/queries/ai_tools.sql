-- name: GetRecentActivityByCompany :many
-- Get recent interactions for an account, ordered by most recent first.
-- Used by AI chatbot get_recent_activity tool.
--   $4 (exclude_calendar_noise): when TRUE, excludes gmail rows whose title
--   is a calendar accept/decline/invitation/tentative/cancel notification.
--   These have no substantive content and otherwise dominate gmail enumeration.
SELECT
    i.id,
    i.source_type,
    i.source_record_id,
    i.conversation_key,
    i.occurred_at,
    i.title,
    i.preview,
    c.name as company_name
FROM interactions i
JOIN companies c ON i.company_id = c.id
WHERE i.company_id = $1
  AND ($2::text[] IS NULL OR array_length($2::text[], 1) IS NULL OR i.source_type = ANY($2))
  AND (NOT $4::boolean OR i.title IS NULL OR i.title !~
    '^(Accepted|Declined|Tentative|Tentatively Accepted|Invitation|Updated invitation|Canceled|Cancelled)( with note| event| canceled| \(Away\))*:')
ORDER BY i.occurred_at DESC
LIMIT $3;

-- name: GetOpenIssuesByCompany :many
-- Consolidated view of open issues from Zendesk tickets and GitHub issues.
-- Used by AI chatbot get_open_issues tool.
--   $3 (include_closed): when TRUE, also returns solved/closed zendesk tickets
--   and completed github_issues so agents can review historical incident
--   patterns and the broader engineering-feedback trail for the account.
WITH zendesk_issues AS (
    SELECT
        t.id::text as id,
        t.ticket_id as external_id,
        t.subject as title,
        t.status,
        t.priority,
        'zendesk' as source_system,
        t.requester_name as reporter_name,
        t.assignee_name,
        t.zendesk_created_at as created_at,
        t.zendesk_updated_at as updated_at,
        t.tags
    FROM zendesk_tickets t
    WHERE t.company_id = $1
      AND ($3::boolean OR t.status NOT IN ('solved', 'closed'))
),
github_issues AS (
    SELECT
        gi.id::text as id,
        gi.asana_gid as external_id,
        gi.name as title,
        CASE WHEN gi.completed THEN 'closed' ELSE 'open' END as status,
        NULL as priority,
        'github' as source_system,
        NULL as reporter_name,
        gi.assignee_name,
        gi.asana_created_at as created_at,
        gi.asana_modified_at as updated_at,
        gi.tags
    FROM github_issues gi
    WHERE gi.company_id = $1
      AND ($3::boolean OR gi.completed = FALSE)
)
SELECT * FROM (
    SELECT * FROM zendesk_issues
    UNION ALL
    SELECT * FROM github_issues
) combined
ORDER BY
    CASE priority
        WHEN 'urgent' THEN 1
        WHEN 'high' THEN 2
        WHEN 'normal' THEN 3
        WHEN 'low' THEN 4
        ELSE 5
    END,
    created_at DESC
LIMIT $2;

-- name: GetOpportunitiesWithLineItemsByCompany :many
-- Get opportunities with aggregated line item info for AI chatbot
SELECT
    o.id,
    o.name,
    o.stage_name,
    o.arr,
    o.close_date,
    o.term_start_date,
    o.term_end_date,
    o.owner_source_id,
    (
        SELECT json_agg(json_build_object(
            'product_name', oli.product_name,
            'quantity', oli.quantity,
            'unit_price', oli.unit_price,
            'total_price', oli.total_price,
            'arr_amount', oli.arr_amount
        ))
        FROM opportunity_line_items oli
        WHERE oli.opportunity_id = o.id
    ) as line_items
FROM opportunities o
WHERE o.company_id = $1
  AND ($2::bool = TRUE OR o.stage_name NOT IN ('Closed Lost', 'Closed Won'))
ORDER BY
    CASE o.stage_name
        WHEN 'Closed Won' THEN 1
        WHEN 'Negotiation' THEN 2
        WHEN 'Proposal' THEN 3
        ELSE 4
    END,
    o.close_date ASC
LIMIT $3;

-- name: GetCompanyWithNextRenewal :one
-- Get company info with next renewal date for AI chatbot
SELECT
    c.*,
    (
        SELECT MIN(o.term_end_date)
        FROM opportunities o
        WHERE o.company_id = c.id
          AND o.stage_name = 'Closed Won'
          AND o.term_start_date <= CURRENT_DATE
          AND o.term_end_date >= CURRENT_DATE
    ) as next_renewal_date
FROM companies c
WHERE c.id = $1;

-- name: FilterAccountsForInsights :many
-- Filter accounts by various criteria for the Insights filter_accounts tool
SELECT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    h.health_status,
    COALESCE(assets.family_names, ARRAY[]::text[]) as family_names,
    c.csm_owner,
    c.territory_region,
    (
        SELECT MIN(o.term_end_date)
        FROM opportunities o
        WHERE o.company_id = c.id
        AND o.stage_name = 'Closed Won'
        AND o.term_start_date <= CURRENT_DATE
        AND o.term_end_date >= CURRENT_DATE
    ) as renewal_date,
    (
        SELECT MAX(i.occurred_at)
        FROM interactions i
        WHERE i.company_id = c.id
    ) as last_interaction_date
FROM companies c
JOIN account_health_status h ON c.id = h.company_id
LEFT JOIN (
    SELECT company_id, array_agg(DISTINCT family_name ORDER BY family_name) as family_names
    FROM assets
    WHERE deleted_at IS NULL
      AND family_name IS NOT NULL
      AND family_name <> ''
    GROUP BY company_id
) assets ON c.id = assets.company_id
LEFT JOIN (
    SELECT company_id, COALESCE(SUM(arr), 0)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON c.id = arr.company_id
WHERE c.deleted_at IS NULL
    AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
    AND (cardinality(coalesce(@health_statuses::text[], '{}')) = 0 OR h.health_status = ANY(coalesce(@health_statuses::text[], '{}')))
    AND (@arr_min::numeric IS NULL OR COALESCE(arr.total_arr, 0) >= @arr_min)
    AND (@arr_max::numeric IS NULL OR COALESCE(arr.total_arr, 0) <= @arr_max)
    AND (sqlc.narg('renewal_days')::int IS NULL OR (
        SELECT MIN(o.term_end_date)
        FROM opportunities o
        WHERE o.company_id = c.id
        AND o.stage_name = 'Closed Won'
        AND o.term_start_date <= CURRENT_DATE
        AND o.term_end_date >= CURRENT_DATE
    ) <= CURRENT_DATE + (sqlc.narg('renewal_days')::int || ' days')::interval)
    AND (@renewal_start::date IS NULL OR (
        SELECT MIN(o.term_end_date)
        FROM opportunities o
        WHERE o.company_id = c.id
        AND o.stage_name = 'Closed Won'
        AND o.term_start_date <= CURRENT_DATE
        AND o.term_end_date >= CURRENT_DATE
    ) >= @renewal_start)
    AND (@renewal_end::date IS NULL OR (
        SELECT MIN(o.term_end_date)
        FROM opportunities o
        WHERE o.company_id = c.id
        AND o.stage_name = 'Closed Won'
        AND o.term_start_date <= CURRENT_DATE
        AND o.term_end_date >= CURRENT_DATE
    ) <= @renewal_end)
    AND (sqlc.narg('inactive_days')::int IS NULL OR (
        SELECT MAX(i.occurred_at)
        FROM interactions i
        WHERE i.company_id = c.id
    ) < NOW() - (sqlc.narg('inactive_days')::int || ' days')::interval
    OR (
        sqlc.narg('inactive_days')::int IS NOT NULL AND NOT EXISTS (
            SELECT 1 FROM interactions i WHERE i.company_id = c.id
        )
    ))
    AND (@csm_owner::text IS NULL OR @csm_owner = '' OR c.csm_owner ILIKE '%' || @csm_owner || '%')
    AND (@region::text IS NULL OR @region = '' OR c.territory_region ILIKE @region)
    AND (@territory::text IS NULL OR @territory = '' OR c.territory_name ILIKE '%' || @territory || '%'
         OR c.territory_region ILIKE '%' || @territory || '%')
    AND (@unassigned_only::boolean IS NULL OR @unassigned_only = false
         OR c.csm_owner IS NULL OR c.csm_owner = '')
    AND (
        @products::text[] IS NULL
        OR array_length(@products::text[], 1) IS NULL
        OR EXISTS (
            SELECT 1 FROM assets a2
            WHERE a2.company_id = c.id
              AND a2.deleted_at IS NULL
              AND EXISTS (
                  SELECT 1 FROM unnest(@products::text[]) p
                  WHERE a2.family_name ILIKE '%' || p || '%'
              )
        )
    )
    AND (
        -- No opportunity filters active: skip
        (
            (@opp_stages::text[] IS NULL OR array_length(@opp_stages::text[], 1) IS NULL)
            AND @opp_close_start::date IS NULL
            AND @opp_close_end::date IS NULL
            AND @opp_arr_min::numeric IS NULL
            AND @opp_arr_max::numeric IS NULL
            AND @opp_term_start::date IS NULL
            AND @opp_term_end::date IS NULL
            AND (@opp_name::text IS NULL OR @opp_name = '')
        )
        OR EXISTS (
            SELECT 1 FROM opportunities o2
            WHERE o2.company_id = c.id
              AND (@opp_stages::text[] IS NULL OR array_length(@opp_stages::text[], 1) IS NULL OR o2.stage_name = ANY(@opp_stages))
              AND (@opp_close_start::date IS NULL OR o2.close_date >= @opp_close_start)
              AND (@opp_close_end::date IS NULL OR o2.close_date <= @opp_close_end)
              AND (@opp_arr_min::numeric IS NULL OR o2.arr >= @opp_arr_min)
              AND (@opp_arr_max::numeric IS NULL OR o2.arr <= @opp_arr_max)
              AND (@opp_term_start::date IS NULL OR o2.term_end_date >= @opp_term_start)
              AND (@opp_term_end::date IS NULL OR o2.term_start_date <= @opp_term_end)
              AND (@opp_name::text IS NULL OR @opp_name = '' OR o2.name ILIKE '%' || @opp_name || '%')
        )
    )
ORDER BY arr.total_arr DESC NULLS LAST
LIMIT COALESCE(@lim::int, 100);

-- name: SearchPortfolioInteractions :many
-- Semantic search across interaction chunks, aggregated by account
-- Optimized: Uses ORDER BY ... LIMIT first to leverage HNSW index, then aggregates
WITH top_similar_chunks AS (
    -- Step 1: Use HNSW index efficiently with KNN search
    SELECT
        ic.company_id,
        ic.interaction_id,
        ic.source_type,
        ic.title,
        ic.content,
        ic.occurred_at,
        ic.start_ms,
        (1 - (ic.embedding <=> @query_embedding::vector))::real as score
    FROM interaction_chunks ic
    WHERE ic.embedding IS NOT NULL
      AND (@source_types::text[] IS NULL OR array_length(@source_types::text[], 1) IS NULL OR ic.source_type = ANY(@source_types))
    ORDER BY ic.embedding <=> @query_embedding::vector
    LIMIT 2000  -- Pre-filter to top 2000 most similar chunks
),
ranked_chunks AS (
    -- Step 2: Rank within each company (overall) and within each (company, source_type)
    SELECT
        tsc.*,
        ROW_NUMBER() OVER (PARTITION BY tsc.company_id ORDER BY tsc.score DESC) as rn,
        ROW_NUMBER() OVER (PARTITION BY tsc.company_id, tsc.source_type ORDER BY tsc.score DESC) as rn_per_source
    FROM top_similar_chunks tsc
    WHERE tsc.score > 0.3
),
account_scores AS (
    SELECT
        rc.company_id,
        MAX(rc.score) as best_score,
        COUNT(*) as match_count
    FROM ranked_chunks rc
    GROUP BY rc.company_id
)
SELECT
    c.id,
    c.name,
    ahs.health_status,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    COALESCE(assets.family_names, ARRAY[]::text[]) as family_names,
    (
        SELECT MIN(o.term_end_date)
        FROM opportunities o
        WHERE o.company_id = c.id
          AND o.stage_name = 'Closed Won'
          AND o.term_start_date <= CURRENT_DATE
          AND o.term_end_date >= CURRENT_DATE
    ) as renewal_date,
    ascore.best_score as score,
    ascore.match_count,
    rc.interaction_id as best_match_interaction_id,
    i.source_record_id as best_match_source_record_id,
    i.conversation_key as best_match_conversation_key,
    rc.source_type as best_match_source,
    rc.start_ms as best_match_start_ms,
    rc.title as best_match_title,
    LEFT(rc.content, 200) as snippet,
    rc.occurred_at as best_match_date,
    -- Up to 2 additional matches from DIFFERENT source types so agents see
    -- non-dominant evidence (e.g. an email or zendesk_comment alongside the
    -- top gong_call). Already filtered to top-per-source so each source_type
    -- appears at most once.
    COALESCE(
        (
            SELECT jsonb_agg(jsonb_build_object(
                'sourceType',      m.source_type,
                'interactionId',   m.interaction_id,
                'sourceRecordId',  mi.source_record_id,
                'conversationKey', mi.conversation_key,
                'snippet',         LEFT(m.content, 200),
                'title',           m.title,
                'score',           m.score,
                'occurredAt',      m.occurred_at
            ) ORDER BY m.score DESC)
            FROM (
                SELECT rc2.*
                FROM ranked_chunks rc2
                WHERE rc2.company_id = c.id
                  AND rc2.source_type <> rc.source_type
                  AND rc2.rn_per_source = 1
                ORDER BY rc2.score DESC
                LIMIT 2
            ) m
            JOIN interactions mi ON m.interaction_id = mi.id
        ),
        '[]'::jsonb
    )::jsonb as additional_matches
FROM account_scores ascore
JOIN companies c ON ascore.company_id = c.id
LEFT JOIN account_health_status ahs ON c.id = ahs.company_id
LEFT JOIN (
    SELECT company_id, array_agg(DISTINCT family_name ORDER BY family_name) as family_names
    FROM assets
    WHERE deleted_at IS NULL
      AND family_name IS NOT NULL
      AND family_name <> ''
    GROUP BY company_id
) assets ON c.id = assets.company_id
LEFT JOIN (
    SELECT company_id, COALESCE(SUM(arr), 0)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON c.id = arr.company_id
JOIN ranked_chunks rc ON ascore.company_id = rc.company_id AND rc.rn = 1
JOIN interactions i ON rc.interaction_id = i.id
WHERE c.deleted_at IS NULL
  AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
  AND c.source = 'salesforce'
  AND COALESCE(c.sf_is_deleted, false) = false
ORDER BY ascore.best_score DESC, ascore.match_count DESC
LIMIT @lim;

-- name: FilterAccountsForInsightsWithScope :many
-- Filter accounts with optional account ID scope from saved view
SELECT
    c.id,
    c.name,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    h.health_status,
    COALESCE(assets.family_names, ARRAY[]::text[]) as family_names,
    c.csm_owner,
    c.territory_region,
    (
        SELECT MIN(o.term_end_date)
        FROM opportunities o
        WHERE o.company_id = c.id
        AND o.stage_name = 'Closed Won'
        AND o.term_start_date <= CURRENT_DATE
        AND o.term_end_date >= CURRENT_DATE
    ) as renewal_date,
    (
        SELECT MAX(i.occurred_at)
        FROM interactions i
        WHERE i.company_id = c.id
    ) as last_interaction_date
FROM companies c
JOIN account_health_status h ON c.id = h.company_id
LEFT JOIN (
    SELECT company_id, array_agg(DISTINCT family_name ORDER BY family_name) as family_names
    FROM assets
    WHERE deleted_at IS NULL
      AND family_name IS NOT NULL
      AND family_name <> ''
    GROUP BY company_id
) assets ON c.id = assets.company_id
LEFT JOIN (
    SELECT company_id, COALESCE(SUM(arr), 0)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON c.id = arr.company_id
WHERE c.deleted_at IS NULL
    AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
    AND (@account_ids::uuid[] IS NULL OR c.id = ANY(@account_ids))
    AND (cardinality(coalesce(@health_statuses::text[], '{}')) = 0 OR h.health_status = ANY(coalesce(@health_statuses::text[], '{}')))
    AND (@arr_min::numeric IS NULL OR COALESCE(arr.total_arr, 0) >= @arr_min)
    AND (@arr_max::numeric IS NULL OR COALESCE(arr.total_arr, 0) <= @arr_max)
    AND (sqlc.narg('renewal_days')::int IS NULL OR (
        SELECT MIN(o.term_end_date)
        FROM opportunities o
        WHERE o.company_id = c.id
        AND o.stage_name = 'Closed Won'
        AND o.term_start_date <= CURRENT_DATE
        AND o.term_end_date >= CURRENT_DATE
    ) <= CURRENT_DATE + (sqlc.narg('renewal_days')::int || ' days')::interval)
    AND (@renewal_start::date IS NULL OR (
        SELECT MIN(o.term_end_date)
        FROM opportunities o
        WHERE o.company_id = c.id
        AND o.stage_name = 'Closed Won'
        AND o.term_start_date <= CURRENT_DATE
        AND o.term_end_date >= CURRENT_DATE
    ) >= @renewal_start)
    AND (@renewal_end::date IS NULL OR (
        SELECT MIN(o.term_end_date)
        FROM opportunities o
        WHERE o.company_id = c.id
        AND o.stage_name = 'Closed Won'
        AND o.term_start_date <= CURRENT_DATE
        AND o.term_end_date >= CURRENT_DATE
    ) <= @renewal_end)
    AND (sqlc.narg('inactive_days')::int IS NULL OR (
        SELECT MAX(i.occurred_at)
        FROM interactions i
        WHERE i.company_id = c.id
    ) < NOW() - (sqlc.narg('inactive_days')::int || ' days')::interval
    OR (
        sqlc.narg('inactive_days')::int IS NOT NULL AND NOT EXISTS (
            SELECT 1 FROM interactions i WHERE i.company_id = c.id
        )
    ))
    AND (@csm_owner::text IS NULL OR @csm_owner = '' OR c.csm_owner ILIKE '%' || @csm_owner || '%')
    AND (@region::text IS NULL OR @region = '' OR c.territory_region ILIKE @region)
    AND (@territory::text IS NULL OR @territory = '' OR c.territory_name ILIKE '%' || @territory || '%'
         OR c.territory_region ILIKE '%' || @territory || '%')
    AND (@unassigned_only::boolean IS NULL OR @unassigned_only = false
         OR c.csm_owner IS NULL OR c.csm_owner = '')
    AND (
        @products::text[] IS NULL
        OR array_length(@products::text[], 1) IS NULL
        OR EXISTS (
            SELECT 1 FROM assets a2
            WHERE a2.company_id = c.id
              AND a2.deleted_at IS NULL
              AND EXISTS (
                  SELECT 1 FROM unnest(@products::text[]) p
                  WHERE a2.family_name ILIKE '%' || p || '%'
              )
        )
    )
    AND (
        -- No opportunity filters active: skip
        (
            (@opp_stages::text[] IS NULL OR array_length(@opp_stages::text[], 1) IS NULL)
            AND @opp_close_start::date IS NULL
            AND @opp_close_end::date IS NULL
            AND @opp_arr_min::numeric IS NULL
            AND @opp_arr_max::numeric IS NULL
            AND @opp_term_start::date IS NULL
            AND @opp_term_end::date IS NULL
            AND (@opp_name::text IS NULL OR @opp_name = '')
        )
        OR EXISTS (
            SELECT 1 FROM opportunities o2
            WHERE o2.company_id = c.id
              AND (@opp_stages::text[] IS NULL OR array_length(@opp_stages::text[], 1) IS NULL OR o2.stage_name = ANY(@opp_stages))
              AND (@opp_close_start::date IS NULL OR o2.close_date >= @opp_close_start)
              AND (@opp_close_end::date IS NULL OR o2.close_date <= @opp_close_end)
              AND (@opp_arr_min::numeric IS NULL OR o2.arr >= @opp_arr_min)
              AND (@opp_arr_max::numeric IS NULL OR o2.arr <= @opp_arr_max)
              AND (@opp_term_start::date IS NULL OR o2.term_end_date >= @opp_term_start)
              AND (@opp_term_end::date IS NULL OR o2.term_start_date <= @opp_term_end)
              AND (@opp_name::text IS NULL OR @opp_name = '' OR o2.name ILIKE '%' || @opp_name || '%')
        )
    )
ORDER BY arr.total_arr DESC NULLS LAST
LIMIT COALESCE(@lim::int, 100);

-- name: SearchPortfolioInteractionsWithScope :many
-- Semantic search with account ID scope and time range filter
-- Optimized: Uses ORDER BY ... LIMIT first to leverage HNSW index, then aggregates
WITH top_similar_chunks AS (
    -- Step 1: Use HNSW index efficiently with KNN search, applying scope filters
    SELECT
        ic.company_id,
        ic.interaction_id,
        ic.source_type,
        ic.title,
        ic.content,
        ic.occurred_at,
        ic.start_ms,
        (1 - (ic.embedding <=> @query_embedding::vector))::real as score
    FROM interaction_chunks ic
    WHERE ic.embedding IS NOT NULL
      AND (@source_types::text[] IS NULL OR array_length(@source_types::text[], 1) IS NULL OR ic.source_type = ANY(@source_types))
      AND (@account_ids::uuid[] IS NULL OR ic.company_id = ANY(@account_ids))
      AND (sqlc.narg('start_time')::date IS NULL OR ic.occurred_at >= sqlc.narg('start_time')::date)
      AND (sqlc.narg('end_time')::date IS NULL OR ic.occurred_at <= sqlc.narg('end_time')::date + interval '1 day')
    ORDER BY ic.embedding <=> @query_embedding::vector
    LIMIT 2000  -- Pre-filter to top 2000 most similar chunks
),
ranked_chunks AS (
    -- Step 2: Rank within each company (overall) and within each (company, source_type)
    SELECT
        tsc.*,
        ROW_NUMBER() OVER (PARTITION BY tsc.company_id ORDER BY tsc.score DESC) as rn,
        ROW_NUMBER() OVER (PARTITION BY tsc.company_id, tsc.source_type ORDER BY tsc.score DESC) as rn_per_source
    FROM top_similar_chunks tsc
    WHERE tsc.score > 0.3
),
account_scores AS (
    SELECT
        rc.company_id,
        MAX(rc.score) as best_score,
        COUNT(*) as match_count
    FROM ranked_chunks rc
    GROUP BY rc.company_id
)
SELECT
    c.id,
    c.name,
    ahs.health_status,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    COALESCE(assets.family_names, ARRAY[]::text[]) as family_names,
    (
        SELECT MIN(o.term_end_date)
        FROM opportunities o
        WHERE o.company_id = c.id
          AND o.stage_name = 'Closed Won'
          AND o.term_start_date <= CURRENT_DATE
          AND o.term_end_date >= CURRENT_DATE
    ) as renewal_date,
    ascore.best_score as score,
    ascore.match_count,
    rc.interaction_id as best_match_interaction_id,
    i.source_record_id as best_match_source_record_id,
    i.conversation_key as best_match_conversation_key,
    rc.source_type as best_match_source,
    rc.start_ms as best_match_start_ms,
    rc.title as best_match_title,
    LEFT(rc.content, 200) as snippet,
    rc.occurred_at as best_match_date,
    -- Up to 2 additional matches from DIFFERENT source types so agents see
    -- non-dominant evidence (e.g. an email or zendesk_comment alongside the
    -- top gong_call). Already filtered to top-per-source so each source_type
    -- appears at most once.
    COALESCE(
        (
            SELECT jsonb_agg(jsonb_build_object(
                'sourceType',      m.source_type,
                'interactionId',   m.interaction_id,
                'sourceRecordId',  mi.source_record_id,
                'conversationKey', mi.conversation_key,
                'snippet',         LEFT(m.content, 200),
                'title',           m.title,
                'score',           m.score,
                'occurredAt',      m.occurred_at
            ) ORDER BY m.score DESC)
            FROM (
                SELECT rc2.*
                FROM ranked_chunks rc2
                WHERE rc2.company_id = c.id
                  AND rc2.source_type <> rc.source_type
                  AND rc2.rn_per_source = 1
                ORDER BY rc2.score DESC
                LIMIT 2
            ) m
            JOIN interactions mi ON m.interaction_id = mi.id
        ),
        '[]'::jsonb
    )::jsonb as additional_matches
FROM account_scores ascore
JOIN companies c ON ascore.company_id = c.id
LEFT JOIN account_health_status ahs ON c.id = ahs.company_id
LEFT JOIN (
    SELECT company_id, array_agg(DISTINCT family_name ORDER BY family_name) as family_names
    FROM assets
    WHERE deleted_at IS NULL
      AND family_name IS NOT NULL
      AND family_name <> ''
    GROUP BY company_id
) assets ON c.id = assets.company_id
LEFT JOIN (
    SELECT company_id, COALESCE(SUM(arr), 0)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON c.id = arr.company_id
JOIN ranked_chunks rc ON ascore.company_id = rc.company_id AND rc.rn = 1
JOIN interactions i ON rc.interaction_id = i.id
WHERE c.deleted_at IS NULL
  AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
  AND c.source = 'salesforce'
  AND COALESCE(c.sf_is_deleted, false) = false
ORDER BY ascore.best_score DESC, ascore.match_count DESC
LIMIT @lim;

-- name: ResolveCompanyNameToID :one
-- Resolve a company name to its ID using tiered matching:
-- 1. Exact match (case-insensitive)
-- 2. Prefix match (name starts with input)
-- 3. Contains match (input appears anywhere in name)
-- Used by get_account_details when the AI passes a name instead of UUID
SELECT id FROM companies
WHERE deleted_at IS NULL
  AND (
    LOWER(name) = LOWER(@name)
    OR name ILIKE @name || '%'
    OR name ILIKE '%' || @name || '%'
  )
ORDER BY
  CASE
    WHEN LOWER(name) = LOWER(@name) THEN 0
    WHEN name ILIKE @name || '%' THEN 1
    ELSE 2
  END
LIMIT 1;

-- name: GetAccountDetailsForInsights :many
-- Get detailed account information for the Insights get_account_details tool
-- Returns company profile, open issues summary, and activity metrics
-- Used when AI needs deeper context about specific accounts (max 5)
SELECT
    c.id,
    c.name,
    c.website,
    c.description,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    h.health_status,
    c.csm_owner,
    c.cse_owner,
    c.owner_name,
    c.owner_email,
    c.production_status,
    c.lifecycle_phase,
    c.products_in_production,
    c.features_utilized,
    c.cloud_providers,
    c.business_use_cases,
    c.region,
    c.territory_region,
    c.csm_health_score,
    c.churn,
    COALESCE(assets.family_names, ARRAY[]::text[]) as family_names,
    (
        SELECT MIN(o.term_end_date)
        FROM opportunities o
        WHERE o.company_id = c.id
          AND o.stage_name = 'Closed Won'
          AND o.term_start_date <= CURRENT_DATE
          AND o.term_end_date >= CURRENT_DATE
    ) as next_renewal_date,
    -- Open issues counts (scalar subqueries)
    (
        SELECT COUNT(*)
        FROM zendesk_tickets t
        WHERE t.company_id = c.id AND t.status NOT IN ('solved', 'closed')
    )::int as zendesk_open_count,
    (
        SELECT COUNT(*)
        FROM github_issues gi
        WHERE gi.company_id = c.id AND gi.completed = FALSE
    )::int as github_open_count,
    -- Activity metrics (scalar subqueries)
    (
        SELECT COUNT(*)
        FROM interactions i
        WHERE i.company_id = c.id AND i.occurred_at >= NOW() - INTERVAL '30 days'
    )::int as interaction_count_30d,
    (
        SELECT MAX(i.occurred_at)
        FROM interactions i
        WHERE i.company_id = c.id
    ) as last_interaction_date,
    COALESCE((
        SELECT i.source_type
        FROM interactions i
        WHERE i.company_id = c.id
        ORDER BY i.occurred_at DESC
        LIMIT 1
    ), '') as last_interaction_type,
    -- Recent interactions (last 5)
    (
        SELECT COALESCE(jsonb_agg(
            jsonb_build_object(
                'id', i.id,
                'sourceType', i.source_type,
                'title', i.title,
                'occurredAt', i.occurred_at,
                'preview', LEFT(i.preview, 100)
            ) ORDER BY i.occurred_at DESC
        ), '[]'::jsonb)
        FROM (
            SELECT id, source_type, title, occurred_at, preview
            FROM interactions
            WHERE company_id = c.id
            ORDER BY occurred_at DESC
            LIMIT 5
        ) i
    ) as recent_interactions,
    -- Top 3 contacts by engagement
    (
        SELECT COALESCE(jsonb_agg(
            jsonb_build_object(
                'email', e.email,
                'firstName', e.first_name,
                'lastName', e.last_name,
                'title', e.title,
                'activityCount', COALESCE(gong.cnt, 0) + COALESCE(email.cnt, 0) + COALESCE(cal.cnt, 0)
            ) ORDER BY (COALESCE(gong.cnt, 0) + COALESCE(email.cnt, 0) + COALESCE(cal.cnt, 0)) DESC
        ), '[]'::jsonb)
        FROM (
            SELECT eu.id, eu.email, eu.first_name, eu.last_name, eu.title
            FROM end_users eu
            WHERE eu.company_id = c.id AND eu.deleted_at IS NULL
        ) e
        LEFT JOIN (SELECT end_user_id, COUNT(*)::int as cnt FROM gong_call_participants GROUP BY end_user_id) gong ON gong.end_user_id = e.id
        LEFT JOIN (SELECT end_user_id, COUNT(*)::int as cnt FROM gmail_email_participants GROUP BY end_user_id) email ON email.end_user_id = e.id
        LEFT JOIN (SELECT end_user_id, COUNT(*)::int as cnt FROM calendar_event_attendees GROUP BY end_user_id) cal ON cal.end_user_id = e.id
        WHERE (COALESCE(gong.cnt, 0) + COALESCE(email.cnt, 0) + COALESCE(cal.cnt, 0)) > 0
        LIMIT 3
    ) as top_contacts,
    -- Sentiment summary (30-day average)
    COALESCE((
        SELECT AVG(ic.sentiment)::real
        FROM interaction_chunks ic
        JOIN interactions i ON ic.interaction_id = i.id
        WHERE ic.company_id = c.id
          AND ic.sentiment IS NOT NULL
          AND i.occurred_at >= NOW() - INTERVAL '30 days'
    ), 0) as sentiment_avg_30d,
    -- Sentiment trend (compare last 30 days to previous 30 days)
    COALESCE((
        SELECT
            CASE
                WHEN recent.avg IS NULL OR previous.avg IS NULL THEN NULL
                WHEN recent.avg > previous.avg + 0.1 THEN 'improving'
                WHEN recent.avg < previous.avg - 0.1 THEN 'declining'
                ELSE 'stable'
            END
        FROM (
            SELECT AVG(ic.sentiment) as avg
            FROM interaction_chunks ic
            JOIN interactions i ON ic.interaction_id = i.id
            WHERE ic.company_id = c.id
              AND ic.sentiment IS NOT NULL
              AND i.occurred_at >= NOW() - INTERVAL '30 days'
        ) recent,
        (
            SELECT AVG(ic.sentiment) as avg
            FROM interaction_chunks ic
            JOIN interactions i ON ic.interaction_id = i.id
            WHERE ic.company_id = c.id
              AND ic.sentiment IS NOT NULL
              AND i.occurred_at >= NOW() - INTERVAL '60 days'
              AND i.occurred_at < NOW() - INTERVAL '30 days'
        ) previous
    ), '') as sentiment_trend
FROM companies c
JOIN account_health_status h ON c.id = h.company_id
LEFT JOIN (
    SELECT company_id, array_agg(DISTINCT family_name ORDER BY family_name) as family_names
    FROM assets
    WHERE deleted_at IS NULL
      AND family_name IS NOT NULL
      AND family_name <> ''
    GROUP BY company_id
) assets ON c.id = assets.company_id
LEFT JOIN (
    SELECT company_id, COALESCE(SUM(arr), 0)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON c.id = arr.company_id
WHERE c.deleted_at IS NULL
  AND c.id = ANY(@account_ids::uuid[])
ORDER BY arr.total_arr DESC NULLS LAST;
