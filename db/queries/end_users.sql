-- name: GetEndUserBySourceID :one
SELECT * FROM end_users
WHERE source = $1 AND source_id = $2
LIMIT 1;

-- name: GetEndUserByID :one
SELECT * FROM end_users
WHERE id = $1
LIMIT 1;

-- name: ListEndUsers :many
SELECT * FROM end_users
ORDER BY last_name, first_name
LIMIT $1 OFFSET $2;

-- name: ListEndUsersByCompany :many
SELECT * FROM end_users
WHERE company_id = $1
ORDER BY last_name, first_name;

-- name: UpsertEndUser :one
INSERT INTO end_users (
    source, source_id, sf_last_modified, raw, sf_is_deleted,
    company_id, company_source_id,
    first_name, last_name, email, phone, title,
    mailing_country, lead_status, disposition,
    gloo_edge_support_contact, gloo_mesh_support_contact, fips_support_contact,
    not_in_sfdc, custom_fields
)
VALUES (
    $1, $2, $3, $4, $5,
    $6, $7,
    $8, $9, $10, $11, $12,
    $13, $14, $15,
    $16, $17, $18,
    $19, $20
)
ON CONFLICT (source, source_id)
DO UPDATE SET
    sf_last_modified = EXCLUDED.sf_last_modified,
    raw = EXCLUDED.raw,
    sf_is_deleted = EXCLUDED.sf_is_deleted,
    company_id = EXCLUDED.company_id,
    company_source_id = EXCLUDED.company_source_id,
    first_name = EXCLUDED.first_name,
    last_name = EXCLUDED.last_name,
    email = EXCLUDED.email,
    phone = EXCLUDED.phone,
    title = EXCLUDED.title,
    mailing_country = EXCLUDED.mailing_country,
    lead_status = EXCLUDED.lead_status,
    disposition = EXCLUDED.disposition,
    gloo_edge_support_contact = EXCLUDED.gloo_edge_support_contact,
    gloo_mesh_support_contact = EXCLUDED.gloo_mesh_support_contact,
    fips_support_contact = EXCLUDED.fips_support_contact,
    not_in_sfdc = EXCLUDED.not_in_sfdc,
    custom_fields = EXCLUDED.custom_fields,
    updated_at = NOW()
RETURNING *;

-- name: UpdateEndUserCustomFields :one
-- Update custom_fields for an end user using deep merge
UPDATE end_users
SET custom_fields = custom_fields || $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateEndUserBaseFields :one
-- Update editable base fields on an end_user. NULL parameters leave the existing
-- value unchanged so callers can perform partial patches.
UPDATE end_users
SET
    first_name = COALESCE(sqlc.narg('first_name')::text, first_name),
    last_name  = COALESCE(sqlc.narg('last_name')::text,  last_name),
    email      = COALESCE(sqlc.narg('email')::text,      email),
    title      = COALESCE(sqlc.narg('title')::text,      title),
    phone      = COALESCE(sqlc.narg('phone')::text,      phone),
    updated_at = NOW()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateEndUserSupportContacts :one
-- Update support-contact flags for an end user. NULL parameters leave the existing
-- value unchanged. The custom_fields JSONB is deep-merged with the supplied JSON
-- so callers can also keep the JSONB-only flags (agentgateway/kagent/agentregistry)
-- in sync with the dedicated columns.
UPDATE end_users
SET
    gloo_edge_support_contact = COALESCE(sqlc.narg('gloo_edge_support_contact')::boolean, gloo_edge_support_contact),
    gloo_mesh_support_contact = COALESCE(sqlc.narg('gloo_mesh_support_contact')::boolean, gloo_mesh_support_contact),
    fips_support_contact      = COALESCE(sqlc.narg('fips_support_contact')::boolean, fips_support_contact),
    custom_fields             = custom_fields || sqlc.arg('custom_fields_patch')::jsonb,
    updated_at                = NOW()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: LinkEndUserToCompany :exec
UPDATE end_users
SET company_id = $1
WHERE company_source_id = $2 AND company_id IS NULL;

-- name: CountEndUsers :one
SELECT COUNT(*) FROM end_users;

-- name: ListEndUsersByCompanyWithActivityCounts :many
WITH company_contacts AS (
    SELECT *
    FROM end_users
    WHERE company_id = $1
),
zendesk_ticket_counts AS (
    SELECT LOWER(z.author_email) AS author_email, COUNT(DISTINCT z.ticket_id) AS ticket_count
    FROM zendesk_ticket_comments z
    JOIN company_contacts cc ON LOWER(cc.email) = LOWER(z.author_email)
    WHERE z.author_email IS NOT NULL
    GROUP BY LOWER(z.author_email)
)
SELECT
    e.*,
    COALESCE(gong.call_count, 0)::bigint AS gong_call_count,
    COALESCE(email.email_count, 0)::bigint AS email_count,
    COALESCE(cal.event_count, 0)::bigint AS calendar_event_count,
    COALESCE(zendesk.ticket_count, 0)::bigint AS zendesk_ticket_count,
    (COALESCE(gong.call_count, 0) + COALESCE(email.email_count, 0) + COALESCE(cal.event_count, 0) + COALESCE(zendesk.ticket_count, 0))::bigint AS total_activity_count
FROM company_contacts e
LEFT JOIN LATERAL (
    SELECT COUNT(*) AS call_count
    FROM gong_call_participants gcp
    WHERE gcp.end_user_id = e.id
) gong ON TRUE
LEFT JOIN LATERAL (
    SELECT COUNT(*) AS email_count
    FROM gmail_email_participants gep
    WHERE gep.end_user_id = e.id
) email ON TRUE
LEFT JOIN LATERAL (
    SELECT COUNT(*) AS event_count
    FROM calendar_event_attendees cea
    WHERE cea.end_user_id = e.id
) cal ON TRUE
LEFT JOIN zendesk_ticket_counts zendesk ON zendesk.author_email = LOWER(e.email)
ORDER BY total_activity_count DESC, e.last_name, e.first_name
LIMIT $2 OFFSET $3;

-- name: CountEndUsersByCompany :one
SELECT COUNT(*) FROM end_users WHERE company_id = $1;

-- name: SearchEndUsers :many
SELECT eu.id, eu.first_name, eu.last_name, eu.email, eu.title, eu.company_id
FROM end_users eu
JOIN companies c ON c.id = eu.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
  AND (eu.first_name ILIKE '%' || $1 || '%'
   OR eu.last_name ILIKE '%' || $1 || '%'
   OR eu.email ILIKE '%' || $1 || '%'
   OR (COALESCE(eu.first_name, '') || ' ' || COALESCE(eu.last_name, '')) ILIKE '%' || $1 || '%')
ORDER BY eu.last_name, eu.first_name
LIMIT $2;

-- name: CreateEndUser :one
INSERT INTO end_users (
    source, source_id, company_id, company_source_id,
    first_name, last_name, email, phone, title,
    lead_status, disposition,
    gloo_edge_support_contact, gloo_mesh_support_contact, fips_support_contact,
    custom_fields, raw
)
VALUES (
    $1, $2, $3, $4,
    $5, $6, $7, $8, $9,
    $10, $11,
    $12, $13, $14,
    $15, '{}'::jsonb
)
RETURNING *;

-- name: ArchiveEndUser :exec
UPDATE end_users
SET lead_status = 'Invalid',
    disposition = 'No longer at company',
    updated_at = NOW()
WHERE id = $1;

-- name: FindUnlinkedAttendees :many
-- Returns Gong call participants and calendar event attendees whose email is
-- NOT in end_users. Scoped to active customers (any active Closed Won
-- opportunity) with optional ARR floor and minimum mention count.
WITH paying AS (
    SELECT c.id, c.name, COALESCE(o.total_arr, 0)::numeric AS arr
    FROM companies c
    LEFT JOIN (
        SELECT company_id, SUM(arr)::numeric AS total_arr
        FROM opportunities
        WHERE stage_name = 'Closed Won'
          AND term_start_date <= CURRENT_DATE
          AND term_end_date   >= CURRENT_DATE
        GROUP BY company_id
    ) o ON o.company_id = c.id
    WHERE c.deleted_at IS NULL
      AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
      AND COALESCE(o.total_arr, 0) >= COALESCE(sqlc.narg('min_arr')::numeric, 0)
),
gong_u AS (
    SELECT c.company_id, LOWER(p.email) AS email,
           MAX(p.name) AS name, MAX(NULLIF(p.title, '')) AS title, COUNT(*) AS n
    FROM gong_call_participants p
    JOIN gong_calls c ON c.id = p.gong_call_id
    WHERE c.company_id IN (SELECT id FROM paying)
      AND p.email IS NOT NULL
      AND COALESCE(p.affiliation, '') <> 'internal'
    GROUP BY c.company_id, LOWER(p.email)
),
cal_u AS (
    SELECT e.company_id, LOWER(a.email) AS email,
           MAX(a.display_name) AS name, NULL::text AS title, COUNT(*) AS n
    FROM calendar_event_attendees a
    JOIN google_calendar_events e ON e.id = a.event_id
    WHERE e.company_id IN (SELECT id FROM paying)
      AND a.email IS NOT NULL
      AND NOT a.is_self
    GROUP BY e.company_id, LOWER(a.email)
),
combined AS (SELECT * FROM gong_u UNION ALL SELECT * FROM cal_u),
gaps AS (
    SELECT c.company_id, c.email,
           MAX(c.name) AS name,
           MAX(NULLIF(c.title, '')) AS title,
           SUM(c.n)::bigint AS mentions
    FROM combined c
    LEFT JOIN end_users u ON LOWER(u.email) = c.email
    WHERE u.id IS NULL
      AND c.email NOT LIKE '%@solo.io'
      AND c.email NOT LIKE '%noreply%'
      AND c.email NOT LIKE '%@resource.calendar.google.com'
      AND c.email NOT LIKE '%calendar-notification%'
      AND c.email NOT LIKE '%docusign%'
      AND c.email NOT LIKE '%@zoom.us'
      AND c.email NOT LIKE '%@assistant.gong.io'
      AND c.email NOT LIKE '%@google.com'
      AND c.email NOT LIKE '%bot%'
      AND c.email NOT LIKE 'invoice%'
      AND c.email NOT LIKE 'accountspayable%'
      AND c.email NOT LIKE 'ap@%'
      AND c.email NOT LIKE 'no-reply%'
      AND c.email NOT LIKE 'notifications@%'
      AND c.email NOT LIKE 'support@%'
      AND c.email NOT LIKE '%billing%'
      AND c.email NOT LIKE '%accounting%'
      AND c.email NOT LIKE '%.onmicrosoft.com'
      AND POSITION('+' IN c.email) = 0
    GROUP BY c.company_id, c.email
    HAVING SUM(c.n) >= COALESCE(sqlc.narg('min_mentions')::int, 2)
)
SELECT p.name AS account_name, g.company_id, g.email, g.name, g.title, g.mentions
FROM gaps g JOIN paying p ON p.id = g.company_id
ORDER BY g.mentions DESC;
