-- name: ListDigestCriticalTickets :many
-- Only 'urgent' tickets reach the digest. 'high' was dropped because it
-- generated too much priority-driven noise in the homepage inbox.
SELECT zt.id, zt.ticket_id, zt.subject, zt.priority, zt.status,
       zt.zendesk_created_at, zt.zendesk_updated_at, zt.url,
       zt.company_id, c.name AS company_name
FROM zendesk_tickets zt
LEFT JOIN companies c ON c.id = zt.company_id
WHERE zt.priority = 'urgent'
  AND zt.status IN ('new', 'open', 'pending', 'hold')
  AND zt.zendesk_updated_at >= @window_start::timestamptz
ORDER BY zt.zendesk_updated_at DESC
LIMIT @lim::int;

-- name: ListDigestEscalations :many
SELECT id, signal_type, account_id, account_name, tier2_summary,
       escalated_at, verdict
FROM hermes_escalations
WHERE escalated_at >= @window_start::timestamptz
  AND (verdict IS NULL OR verdict <> 'false_positive')
  -- negative_sentiment escalations are low-signal and intentionally excluded
  -- from the homepage digest (other surfaces still see them).
  AND signal_type <> 'negative_sentiment'
ORDER BY escalated_at DESC
LIMIT @lim::int;
