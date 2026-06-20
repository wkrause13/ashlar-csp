-- name: GetNegativeInteractionsForInsights :many
-- Find interactions with negative sentiment across accounts for the Insights AI chatbot
SELECT
    i.id as interaction_id,
    i.source_record_id,
    i.conversation_key,
    i.company_id,
    c.name as company_name,
    h.health_status,
    COALESCE(arr.total_arr, 0)::numeric as arr,
    i.source_type,
    i.title,
    i.preview,
    i.occurred_at,
    i.sentiment,
    i.sentiment_source
FROM interactions i
JOIN companies c ON i.company_id = c.id
LEFT JOIN account_health_status h ON c.id = h.company_id
LEFT JOIN (
    SELECT company_id, COALESCE(SUM(arr), 0)::numeric as total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date >= CURRENT_DATE
    GROUP BY company_id
) arr ON c.id = arr.company_id
WHERE i.sentiment IS NOT NULL
  AND i.sentiment < -0.2
  AND c.deleted_at IS NULL
  AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
  AND (@account_ids::uuid[] IS NULL OR array_length(@account_ids::uuid[], 1) IS NULL OR i.company_id = ANY(@account_ids))
  AND (@csm_owner::text = '' OR c.csm_owner ILIKE '%' || @csm_owner || '%')
  AND (sqlc.narg('days_ago')::int IS NULL OR i.occurred_at >= NOW() - (sqlc.narg('days_ago')::int || ' days')::interval)
ORDER BY i.sentiment ASC, i.occurred_at DESC
LIMIT @lim;
