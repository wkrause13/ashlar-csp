-- name: UpsertZendeskComment :one
-- Note: Explicitly list columns to exclude search_vector (tsvector type not supported by sqlc)
INSERT INTO zendesk_ticket_comments (
    comment_id,
    ticket_id,
    author_id,
    author_name,
    author_email,
    body,
    html_body,
    is_public,
    zendesk_created_at,
    author_role,
    comment_index
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
)
ON CONFLICT (comment_id) DO UPDATE SET
    -- Webhook ingestion writes author_name/author_email as empty when Zendesk's
    -- webhook payload only carries author.id + author.name + author.is_staff
    -- (email isn't in the payload at all). A plain `= EXCLUDED.author_email`
    -- would wipe values that the polling reconcile / BackfillCommentAuthors had
    -- previously filled in. NULLIF+COALESCE preserves existing non-empty values
    -- when the incoming write is empty, and accepts the new value when it's set.
    author_name = COALESCE(NULLIF(EXCLUDED.author_name, ''), zendesk_ticket_comments.author_name),
    author_email = COALESCE(NULLIF(EXCLUDED.author_email, ''), zendesk_ticket_comments.author_email),
    body = EXCLUDED.body,
    html_body = EXCLUDED.html_body,
    is_public = EXCLUDED.is_public,
    author_role = COALESCE(EXCLUDED.author_role, zendesk_ticket_comments.author_role),
    comment_index = COALESCE(EXCLUDED.comment_index, zendesk_ticket_comments.comment_index)
RETURNING id, comment_id, ticket_id, author_id, author_name, author_email,
    body, html_body, is_public, created_at, zendesk_created_at, author_role, comment_index;

-- name: ListCommentsByTicket :many
-- Note: Explicitly list columns to exclude search_vector (tsvector type not supported by sqlc)
SELECT id, comment_id, ticket_id, author_id, author_name, author_email,
       body, html_body, is_public, created_at, zendesk_created_at,
       author_role, comment_index
FROM zendesk_ticket_comments
WHERE ticket_id = $1
ORDER BY zendesk_created_at ASC;

-- name: GetCommentByID :one
-- Note: Explicitly list columns to exclude search_vector (tsvector type not supported by sqlc)
SELECT id, comment_id, ticket_id, author_id, author_name, author_email,
       body, html_body, is_public, created_at, zendesk_created_at,
       author_role, comment_index
FROM zendesk_ticket_comments
WHERE id = $1;

-- name: CountCommentsByTicket :one
SELECT COUNT(*) FROM zendesk_ticket_comments
WHERE ticket_id = $1;

-- name: DeleteCommentsByTicket :exec
DELETE FROM zendesk_ticket_comments
WHERE ticket_id = $1;

-- name: SearchCommentsByTicket :many
SELECT *,
    ts_rank(search_vector, websearch_to_tsquery('english', $2)) as rank
FROM zendesk_ticket_comments
WHERE ticket_id = $1
  AND search_vector @@ websearch_to_tsquery('english', $2)
ORDER BY rank DESC, zendesk_created_at DESC;

-- name: UpdateCommentAuthor :exec
-- Update author info for a comment (used for backfilling missing data)
UPDATE zendesk_ticket_comments
SET author_name = $2, author_email = $3
WHERE id = $1;

-- name: UpdateCommentRole :exec
-- Update author role for a comment (used for backfilling missing roles)
UPDATE zendesk_ticket_comments
SET author_role = $2
WHERE id = $1;

-- name: ListCommentsWithMissingAuthors :many
-- Find comments that have author_id but missing author_name OR author_email.
-- BackfillCommentAuthors runs UpdateCommentAuthor which fills both fields
-- together from the canonical Zendesk User, so it's correct to gate on
-- either being missing. Webhook ingestion populates author_name from the
-- webhook payload but leaves author_email empty (Zendesk's webhook doesn't
-- carry user emails), so this backfill is the path that closes that gap.
SELECT id, comment_id, ticket_id, author_id
FROM zendesk_ticket_comments
WHERE author_id IS NOT NULL
  AND (author_name IS NULL OR author_name = ''
    OR author_email IS NULL OR author_email = '')
LIMIT $1;

-- name: GetThreadContextForComment :many
-- Get comments in a ticket thread for building analysis context.
-- Returns comments with their role and any existing sentiment for context.
-- Used by the thread context builder at analysis time.
SELECT
    ztc.id,
    ztc.comment_id,
    ztc.ticket_id,
    ztc.author_id,
    ztc.author_name,
    ztc.author_role,
    ztc.body,
    ztc.zendesk_created_at,
    ztc.comment_index,
    ic.sentiment,
    ic.sentiment_label
FROM zendesk_ticket_comments ztc
LEFT JOIN interactions i ON i.source_type = 'zendesk_comment' AND i.source_record_id = ztc.id
LEFT JOIN interaction_chunks ic ON i.id = ic.interaction_id AND ic.chunk_index = 0
WHERE ztc.ticket_id = $1
ORDER BY ztc.zendesk_created_at ASC;

-- name: GetTicketMetadataForContext :one
-- Get ticket metadata needed for sentiment analysis context
SELECT
    t.id,
    t.ticket_id,
    t.subject,
    t.status,
    t.priority,
    t.tags,
    t.zendesk_created_at,
    (SELECT COUNT(*) FROM zendesk_ticket_comments WHERE ticket_id = t.id) as comment_count
FROM zendesk_tickets t
WHERE t.id = $1;

-- name: ListCommentsWithMissingRoles :many
-- Find comments that have author_id but missing author_role (for backfill)
SELECT id, comment_id, ticket_id, author_id
FROM zendesk_ticket_comments
WHERE author_id IS NOT NULL
  AND author_role IS NULL
LIMIT $1;

-- name: AggregateTicketSentiment :one
-- Aggregate sentiment, severity, and affect across all comments in a ticket.
-- Used for ticket-level "bad moment" detection and severity tracking.
-- Returns aggregations for customer (external) sentiment only.
WITH comment_sentiment AS (
    SELECT
        ic.external_sentiment,
        ic.severity_score,
        ic.severity_label,
        ic.affect_strength,
        ic.affect_label,
        ztc.author_role
    FROM zendesk_ticket_comments ztc
    JOIN interactions i ON i.source_type = 'zendesk_comment' AND i.source_record_id = ztc.id
    JOIN interaction_chunks ic ON ic.interaction_id = i.id AND ic.chunk_index = 0
    WHERE ztc.ticket_id = $1
      AND ic.schema_version = 'sentiment_v4'
)
SELECT
    -- Customer sentiment aggregation (for end-user comments)
    COUNT(*) FILTER (WHERE author_role = 'end-user') AS customer_comment_count,
    COALESCE(AVG(external_sentiment) FILTER (WHERE author_role = 'end-user'), 0)::real AS customer_sentiment_avg,
    COALESCE(MIN(external_sentiment) FILTER (WHERE author_role = 'end-user'), 0)::real AS customer_sentiment_min,
    COALESCE(PERCENTILE_CONT(0.1) WITHIN GROUP (ORDER BY external_sentiment)
        FILTER (WHERE author_role = 'end-user'), 0)::real AS customer_sentiment_p10,
    -- Severity aggregation (max severity in ticket)
    COALESCE(MAX(severity_score) FILTER (WHERE author_role = 'end-user'), 0)::real AS max_severity_score,
    (SELECT severity_label FROM comment_sentiment
     WHERE author_role = 'end-user' AND severity_score IS NOT NULL
     ORDER BY severity_score DESC LIMIT 1) AS max_severity_label,
    -- Affect aggregation (max affect intensity)
    COALESCE(MAX(affect_strength) FILTER (WHERE author_role = 'end-user'), 0)::real AS max_affect_strength,
    (SELECT affect_label FROM comment_sentiment
     WHERE author_role = 'end-user' AND affect_strength IS NOT NULL
     ORDER BY affect_strength DESC LIMIT 1) AS max_affect_label,
    -- Count of negative customer comments (bad moments)
    COUNT(*) FILTER (WHERE author_role = 'end-user' AND external_sentiment < -0.2)::int AS negative_comment_count,
    -- Count of high/critical severity issues
    COUNT(*) FILTER (WHERE author_role = 'end-user' AND severity_score >= 0.5)::int AS high_severity_count
FROM comment_sentiment;

-- name: GetTicketsWithBadMoments :many
-- Find tickets with negative customer sentiment (bad moments).
-- Useful for proactive customer success intervention.
-- Filters by company_id if provided, otherwise returns all.
SELECT
    ztc.ticket_id,
    zt.ticket_id AS zendesk_ticket_id,
    zt.subject,
    zt.status,
    zt.priority,
    zt.company_id,
    c.name AS company_name,
    MIN(ic.external_sentiment)::real AS min_customer_sentiment,
    MAX(ic.severity_score)::real AS max_severity,
    COUNT(*) FILTER (WHERE ic.external_sentiment < -0.2)::int AS negative_count,
    COUNT(*)::int AS customer_count,
    MAX(ztc.zendesk_created_at) AS last_comment_at
FROM zendesk_ticket_comments ztc
JOIN zendesk_tickets zt ON zt.id = ztc.ticket_id
LEFT JOIN companies c ON c.id = zt.company_id
JOIN interactions i ON i.source_type = 'zendesk_comment' AND i.source_record_id = ztc.id
JOIN interaction_chunks ic ON ic.interaction_id = i.id AND ic.chunk_index = 0
WHERE ztc.author_role = 'end-user'
  AND ic.schema_version = 'sentiment_v4'
  AND ic.external_sentiment IS NOT NULL
  AND zt.status NOT IN ('closed', 'solved')
  AND (zt.company_id = $1 OR $1 IS NULL)
GROUP BY ztc.ticket_id, zt.ticket_id, zt.subject, zt.status, zt.priority, zt.company_id, c.name
HAVING MIN(ic.external_sentiment) < -0.3  -- Threshold for "bad moment"
    OR MAX(ic.severity_score) >= 0.75      -- Critical severity
ORDER BY MIN(ic.external_sentiment) ASC, MAX(ic.severity_score) DESC
LIMIT $2;

-- name: GetTicketIDByCommentID :one
-- Resolve a zendesk_ticket_comments.id (the value stored in
-- interactions.source_record_id when source_type='zendesk_comment') to its
-- parent zendesk_tickets.id, used by attribute_goal_activity to translate
-- comment-granularity discovery results into ticket-granularity attributions.
SELECT ticket_id FROM zendesk_ticket_comments WHERE id = $1;
