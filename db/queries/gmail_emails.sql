-- name: GetGmailEmailByID :one
SELECT id, integration_id, message_id, thread_id, from_address, to_addresses,
       cc_addresses, bcc_addresses, subject, snippet, body_text, body_html, body_clean,
       label_ids, received_at, internal_date, company_id, created_at, updated_at
FROM gmail_emails
WHERE id = $1
LIMIT 1;

-- name: GetGmailEmailByMessageID :one
SELECT id, integration_id, message_id, thread_id, from_address, to_addresses,
       cc_addresses, bcc_addresses, subject, snippet, body_text, body_html, body_clean,
       label_ids, received_at, internal_date, company_id, created_at, updated_at
FROM gmail_emails
WHERE integration_id = $1 AND message_id = $2
LIMIT 1;

-- name: ListGmailEmailsByIntegration :many
SELECT id, integration_id, message_id, thread_id, from_address, to_addresses,
       cc_addresses, bcc_addresses, subject, snippet, body_text, body_html, body_clean,
       label_ids, received_at, internal_date, company_id, created_at, updated_at
FROM gmail_emails
WHERE integration_id = $1
ORDER BY received_at DESC
LIMIT $2 OFFSET $3;

-- name: ListGmailEmailsByThread :many
SELECT id, integration_id, message_id, thread_id, from_address, to_addresses,
       cc_addresses, bcc_addresses, subject, snippet, body_text, body_html, body_clean,
       label_ids, received_at, internal_date, company_id, created_at, updated_at
FROM gmail_emails
WHERE integration_id = $1 AND thread_id = $2
ORDER BY received_at ASC;

-- name: ListGmailEmailsByCompany :many
-- Group by thread_id to show only the most recent email in each thread
-- This prevents showing every reply in an email thread as a separate activity
SELECT id, integration_id, message_id, thread_id, from_address, to_addresses,
       cc_addresses, bcc_addresses, subject, snippet, body_text, body_html, body_clean,
       label_ids, received_at, internal_date, company_id, created_at, updated_at
FROM (
    SELECT DISTINCT ON (thread_id)
           id, integration_id, message_id, thread_id, from_address, to_addresses,
           cc_addresses, bcc_addresses, subject, snippet, body_text, body_html, body_clean,
           label_ids, received_at, internal_date, company_id, created_at, updated_at
    FROM gmail_emails
    WHERE company_id = $1
    ORDER BY thread_id, received_at DESC
) deduped
ORDER BY received_at DESC
LIMIT $2 OFFSET $3;

-- name: SearchGmailEmailsByFromAddress :many
SELECT id, integration_id, message_id, thread_id, from_address, to_addresses,
       cc_addresses, bcc_addresses, subject, snippet, body_text, body_html, body_clean,
       label_ids, received_at, internal_date, company_id, created_at, updated_at
FROM gmail_emails
WHERE integration_id = $1 AND from_address ILIKE $2
ORDER BY received_at DESC
LIMIT $3 OFFSET $4;

-- name: SearchGmailEmailsByCompany :many
-- Full-text search across subject, snippet, and body_text fields
-- Returns results ranked by relevance, grouped by thread_id
SELECT
    id, integration_id, message_id, thread_id, from_address, to_addresses,
    cc_addresses, bcc_addresses, subject, snippet, body_text, body_html, body_clean,
    label_ids, received_at, internal_date, company_id, created_at, updated_at,
    ts_rank(search_vector, websearch_to_tsquery('english', $2)) as rank
FROM (
    SELECT DISTINCT ON (thread_id)
           id, integration_id, message_id, thread_id, from_address, to_addresses,
           cc_addresses, bcc_addresses, subject, snippet, body_text, body_html, body_clean,
           label_ids, received_at, internal_date, company_id, created_at, updated_at, search_vector
    FROM gmail_emails
    WHERE company_id = $1
      AND search_vector @@ websearch_to_tsquery('english', $2)
    ORDER BY thread_id, received_at DESC
) deduped
ORDER BY rank DESC, received_at DESC
LIMIT $3 OFFSET $4;

-- name: CountSearchGmailEmailsByCompany :one
-- Count total matching results for a search query (by thread)
SELECT COUNT(DISTINCT thread_id)
FROM gmail_emails
WHERE company_id = $1
  AND search_vector @@ websearch_to_tsquery('english', $2);

-- name: UpsertGmailEmail :one
INSERT INTO gmail_emails (
    integration_id,
    message_id,
    thread_id,
    from_address,
    to_addresses,
    cc_addresses,
    bcc_addresses,
    subject,
    snippet,
    body_text,
    body_html,
    body_clean,
    label_ids,
    received_at,
    internal_date
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
ON CONFLICT (integration_id, message_id)
DO UPDATE SET
    thread_id = EXCLUDED.thread_id,
    from_address = EXCLUDED.from_address,
    to_addresses = EXCLUDED.to_addresses,
    cc_addresses = EXCLUDED.cc_addresses,
    bcc_addresses = EXCLUDED.bcc_addresses,
    subject = EXCLUDED.subject,
    snippet = EXCLUDED.snippet,
    body_text = EXCLUDED.body_text,
    body_html = EXCLUDED.body_html,
    body_clean = EXCLUDED.body_clean,
    label_ids = EXCLUDED.label_ids,
    received_at = EXCLUDED.received_at,
    internal_date = EXCLUDED.internal_date
RETURNING id, integration_id, message_id, thread_id, from_address, to_addresses,
          cc_addresses, bcc_addresses, subject, snippet, body_text, body_html, body_clean,
          label_ids, received_at, internal_date, company_id, created_at, updated_at;

-- name: LinkGmailEmailToCompany :exec
UPDATE gmail_emails
SET company_id = $2
WHERE id = $1;

-- name: BulkLinkGmailEmailsToCompanyByDomain :exec
UPDATE gmail_emails
SET company_id = $1
WHERE company_id IS NULL
AND (
    from_address ILIKE '%@' || $2
    OR EXISTS (
        SELECT 1 FROM unnest(to_addresses) AS addr
        WHERE addr ILIKE '%@' || $2
    )
);

-- name: DeleteGmailEmail :exec
DELETE FROM gmail_emails
WHERE id = $1;

-- name: DeleteGmailEmailsByIntegration :exec
DELETE FROM gmail_emails
WHERE integration_id = $1;

-- name: CountGmailEmailsByIntegration :one
SELECT COUNT(*) FROM gmail_emails
WHERE integration_id = $1;

-- name: GetLatestGmailEmailByIntegration :one
SELECT id, integration_id, message_id, thread_id, from_address, to_addresses,
       cc_addresses, bcc_addresses, subject, snippet, body_text, body_html, body_clean,
       label_ids, received_at, internal_date, company_id, created_at, updated_at
FROM gmail_emails
WHERE integration_id = $1
ORDER BY received_at DESC
LIMIT 1;

-- name: ListGmailEmailsByThreadID :many
SELECT id, integration_id, message_id, thread_id, from_address, to_addresses,
       cc_addresses, bcc_addresses, subject, snippet, body_text, body_html, body_clean,
       label_ids, received_at, internal_date, company_id, created_at, updated_at
FROM gmail_emails
WHERE thread_id = $1
ORDER BY received_at ASC;

-- name: UpdateGmailBodyClean :exec
UPDATE gmail_emails
SET body_clean = $2,
    updated_at = NOW()
WHERE id = $1;

-- name: ListGmailEmailsForCleanBackfill :many
SELECT id, body_text
FROM gmail_emails
WHERE (body_clean IS NULL OR body_clean = '')
  AND received_at >= $1
ORDER BY received_at DESC;
