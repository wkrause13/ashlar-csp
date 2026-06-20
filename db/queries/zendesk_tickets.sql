-- Zendesk Tickets queries

-- name: UpsertZendeskTicket :one
-- Note: Explicitly list columns to exclude search_vector (tsvector type not supported by sqlc)
INSERT INTO zendesk_tickets (
    ticket_id,
    subject,
    description,
    status,
    priority,
    requester_email,
    requester_name,
    assignee_name,
    organization_id,
    organization_name,
    company_id,
    zendesk_created_at,
    zendesk_updated_at,
    url,
    tags,
    is_migration_related
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16
)
ON CONFLICT (ticket_id) DO UPDATE SET
    subject = EXCLUDED.subject,
    description = EXCLUDED.description,
    status = EXCLUDED.status,
    priority = EXCLUDED.priority,
    requester_email = EXCLUDED.requester_email,
    requester_name = EXCLUDED.requester_name,
    assignee_name = EXCLUDED.assignee_name,
    organization_id = EXCLUDED.organization_id,
    organization_name = EXCLUDED.organization_name,
    company_id = COALESCE(EXCLUDED.company_id, zendesk_tickets.company_id),
    zendesk_created_at = EXCLUDED.zendesk_created_at,
    zendesk_updated_at = EXCLUDED.zendesk_updated_at,
    url = EXCLUDED.url,
    tags = EXCLUDED.tags,
    is_migration_related = COALESCE(EXCLUDED.is_migration_related, zendesk_tickets.is_migration_related)
RETURNING id, ticket_id, subject, description, status, priority,
    requester_email, requester_name, assignee_name,
    organization_id, organization_name, company_id,
    zendesk_created_at, zendesk_updated_at, url, tags,
    is_migration_related,
    created_at, updated_at;

-- name: UpdateZendeskTicketMigrationFlag :exec
-- Used by the backfill command to set is_migration_related without touching
-- any other column or triggering comment/interaction side effects.
UPDATE zendesk_tickets
SET is_migration_related = $2,
    updated_at = NOW()
WHERE ticket_id = $1;

-- name: ListTicketsByCompany :many
-- Order by last comment timestamp (internal or external) for accurate activity ordering
SELECT
    t.id, t.ticket_id, t.subject, t.description, t.status, t.priority,
    t.requester_email, t.requester_name, t.assignee_name,
    t.organization_id, t.organization_name, t.company_id,
    t.zendesk_created_at, t.zendesk_updated_at, t.url, t.tags,
    t.created_at, t.updated_at,
    COALESCE(c.last_comment_at, t.zendesk_created_at)::timestamptz AS last_comment_at
FROM zendesk_tickets t
LEFT JOIN (
    SELECT ticket_id, MAX(zendesk_created_at) AS last_comment_at
    FROM zendesk_ticket_comments
    GROUP BY ticket_id
) c ON c.ticket_id = t.id
WHERE t.company_id = $1
ORDER BY last_comment_at DESC
LIMIT $2 OFFSET $3;

-- name: ListOpenTicketsByCompany :many
SELECT
    id, ticket_id, subject, description, status, priority,
    requester_email, requester_name, assignee_name,
    organization_id, organization_name, company_id,
    zendesk_created_at, zendesk_updated_at, url, tags,
    created_at, updated_at
FROM zendesk_tickets
WHERE company_id = $1
  AND status IN ('new', 'open', 'pending', 'hold')
ORDER BY
    CASE priority
        WHEN 'urgent' THEN 1
        WHEN 'high' THEN 2
        WHEN 'normal' THEN 3
        WHEN 'low' THEN 4
        ELSE 5
    END,
    zendesk_created_at DESC
LIMIT $2 OFFSET $3;

-- name: ListClosedTicketsByCompany :many
SELECT
    id, ticket_id, subject, description, status, priority,
    requester_email, requester_name, assignee_name,
    organization_id, organization_name, company_id,
    zendesk_created_at, zendesk_updated_at, url, tags,
    created_at, updated_at
FROM zendesk_tickets
WHERE company_id = $1
  AND status IN ('solved', 'closed')
ORDER BY zendesk_updated_at DESC
LIMIT $2 OFFSET $3;

-- name: CountTicketsByCompany :one
SELECT COUNT(*) FROM zendesk_tickets
WHERE company_id = $1;

-- name: CountOpenTicketsByCompany :one
SELECT COUNT(*) FROM zendesk_tickets
WHERE company_id = $1
  AND status IN ('new', 'open', 'pending', 'hold');

-- name: GetTicketByID :one
SELECT
    id, ticket_id, subject, description, status, priority,
    requester_email, requester_name, assignee_name,
    organization_id, organization_name, company_id,
    zendesk_created_at, zendesk_updated_at, url, tags,
    created_at, updated_at
FROM zendesk_tickets
WHERE id = $1;

-- name: GetTicketByZendeskID :one
SELECT
    id, ticket_id, subject, description, status, priority,
    requester_email, requester_name, assignee_name,
    organization_id, organization_name, company_id,
    zendesk_created_at, zendesk_updated_at, url, tags,
    created_at, updated_at
FROM zendesk_tickets
WHERE ticket_id = $1;

-- name: LinkTicketToCompany :exec
UPDATE zendesk_tickets
SET company_id = $2
WHERE id = $1;

-- name: LinkTicketToCompanyByZendeskID :exec
UPDATE zendesk_tickets
SET company_id = $2
WHERE ticket_id = $1;

-- name: GetZendeskSyncCursor :one
SELECT * FROM zendesk_sync_cursors
WHERE cursor_type = $1;

-- name: UpdateZendeskSyncCursor :exec
UPDATE zendesk_sync_cursors
SET last_sync_at = NOW(),
    last_cursor = $2,
    records_synced = records_synced + $3
WHERE cursor_type = $1;

-- name: ResetZendeskSyncCursor :exec
UPDATE zendesk_sync_cursors
SET last_sync_at = NULL,
    last_cursor = NULL,
    records_synced = 0
WHERE cursor_type = $1;

-- name: ListAllZendeskTickets :many
SELECT
    id, ticket_id, subject, description, status, priority,
    requester_email, requester_name, assignee_name,
    organization_id, organization_name, company_id,
    zendesk_created_at, zendesk_updated_at, url, tags,
    created_at, updated_at
FROM zendesk_tickets
ORDER BY zendesk_updated_at DESC
LIMIT $1 OFFSET $2;

-- name: CountAllZendeskTickets :one
SELECT COUNT(*) FROM zendesk_tickets;

-- name: CountTicketsByStatus :many
SELECT status, COUNT(*) as count
FROM zendesk_tickets
WHERE company_id = $1
GROUP BY status;

-- name: SearchTicketsByCompany :many
-- Full-text search across subject and description fields
-- Returns results ranked by relevance, ordered by last comment timestamp
SELECT
    t.id,
    t.ticket_id,
    t.subject,
    t.description,
    t.status,
    t.priority,
    t.requester_email,
    t.requester_name,
    t.assignee_name,
    t.organization_id,
    t.organization_name,
    t.company_id,
    t.zendesk_created_at,
    t.zendesk_updated_at,
    t.url,
    t.tags,
    t.created_at,
    t.updated_at,
    ts_rank(t.search_vector, websearch_to_tsquery('english', $2)) as rank,
    COALESCE(c.last_comment_at, t.zendesk_created_at)::timestamptz AS last_comment_at
FROM zendesk_tickets t
LEFT JOIN (
    SELECT ticket_id, MAX(zendesk_created_at) AS last_comment_at
    FROM zendesk_ticket_comments
    GROUP BY ticket_id
) c ON c.ticket_id = t.id
WHERE
    t.company_id = $1
    AND t.search_vector @@ websearch_to_tsquery('english', $2)
ORDER BY rank DESC, last_comment_at DESC
LIMIT $3 OFFSET $4;

-- name: CountSearchTicketsByCompany :one
-- Count total matching results for a search query
SELECT COUNT(*)
FROM zendesk_tickets
WHERE company_id = $1
  AND search_vector @@ websearch_to_tsquery('english', $2);
