-- name: CreateActivityLog :one
INSERT INTO activity_logs (
    company_id,
    activity_type_id,
    subject,
    content,
    activity_date,
    custom_field_values,
    created_by_user_id,
    created_by_agent
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING id, company_id, activity_type_id, subject, content, activity_date,
          custom_field_values, created_by_user_id, created_by_agent, last_edited_by_agent,
          created_at, updated_at;

-- name: GetActivityLog :one
SELECT
    al.id,
    al.company_id,
    al.activity_type_id,
    al.subject,
    al.content,
    al.activity_date,
    al.custom_field_values,
    al.created_by_user_id,
    al.created_at,
    al.updated_at,
    at.system_type as activity_type_system_type
FROM activity_logs al
LEFT JOIN activity_types at ON al.activity_type_id = at.id
WHERE al.id = $1;

-- name: GetActivityLogByID :one
SELECT
    al.id,
    al.company_id,
    al.activity_type_id,
    al.subject,
    al.content,
    al.activity_date,
    al.custom_field_values,
    al.created_by_user_id,
    al.created_at,
    al.updated_at,
    at.name as activity_type_name,
    at.icon as activity_type_icon,
    at.color as activity_type_color,
    at.system_type as activity_type_system_type,
    u.name as created_by_name,
    u.email as created_by_email
FROM activity_logs al
LEFT JOIN activity_types at ON al.activity_type_id = at.id
LEFT JOIN users u ON al.created_by_user_id = u.id
WHERE al.id = $1;

-- name: ListActivityLogsByCompany :many
SELECT
    al.id,
    al.company_id,
    al.activity_type_id,
    al.subject,
    al.content,
    al.activity_date,
    al.custom_field_values,
    al.created_by_user_id,
    al.created_at,
    al.updated_at,
    at.name as activity_type_name,
    at.custom_fields as activity_type_custom_fields,
    at.icon as activity_type_icon,
    at.color as activity_type_color,
    at.system_type as activity_type_system_type,
    u.name as created_by_name,
    u.email as created_by_email
FROM activity_logs al
LEFT JOIN activity_types at ON al.activity_type_id = at.id
LEFT JOIN users u ON al.created_by_user_id = u.id
WHERE al.company_id = $1
ORDER BY al.activity_date DESC
LIMIT $2 OFFSET $3;

-- name: CountActivityLogsByCompany :one
SELECT COUNT(*) FROM activity_logs WHERE company_id = $1;

-- name: ListRenewalUpdatesByCompany :many
SELECT
    al.id,
    al.company_id,
    al.activity_type_id,
    al.subject,
    al.content,
    al.activity_date,
    al.custom_field_values,
    al.created_by_user_id,
    al.created_at,
    al.updated_at,
    at.name as activity_type_name,
    at.custom_fields as activity_type_custom_fields,
    at.icon as activity_type_icon,
    at.color as activity_type_color,
    at.system_type as activity_type_system_type,
    u.name as created_by_name,
    u.email as created_by_email
FROM activity_logs al
LEFT JOIN activity_types at ON al.activity_type_id = at.id
LEFT JOIN users u ON al.created_by_user_id = u.id
WHERE al.company_id = $1
  AND al.custom_field_values->>'system_type' = 'renewal_update'
ORDER BY al.activity_date DESC, al.id DESC
LIMIT $2 OFFSET $3;

-- name: CountRenewalUpdatesByCompany :one
SELECT COUNT(*)
FROM activity_logs
WHERE company_id = $1
  AND custom_field_values->>'system_type' = 'renewal_update';

-- name: ListTranscriptActivityLogsByCompany :many
SELECT
    al.id,
    al.company_id,
    al.activity_type_id,
    al.subject,
    al.content,
    al.activity_date,
    al.custom_field_values,
    al.created_by_user_id,
    al.created_at,
    al.updated_at,
    at.name as activity_type_name,
    at.custom_fields as activity_type_custom_fields,
    at.icon as activity_type_icon,
    at.color as activity_type_color,
    at.system_type as activity_type_system_type,
    u.name as created_by_name,
    u.email as created_by_email
FROM activity_logs al
LEFT JOIN activity_types at ON al.activity_type_id = at.id
LEFT JOIN users u ON al.created_by_user_id = u.id
WHERE al.company_id = $1
  AND al.custom_field_values->>'system_type' = 'transcript'
ORDER BY al.activity_date DESC, al.id DESC
LIMIT $2 OFFSET $3;

-- name: CountTranscriptActivityLogsByCompany :one
SELECT COUNT(*)
FROM activity_logs
WHERE company_id = $1
  AND custom_field_values->>'system_type' = 'transcript';

-- name: GetLatestRenewalUpdateByCompany :one
SELECT
    id,
    content,
    activity_date,
    updated_at
FROM activity_logs
WHERE company_id = $1
  AND custom_field_values->>'system_type' = 'renewal_update'
ORDER BY activity_date DESC, id DESC
LIMIT 1;

-- name: AddInternalAttendee :exec
INSERT INTO activity_log_internal_attendees (activity_log_id, user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: AddExternalAttendee :exec
INSERT INTO activity_log_external_attendees (activity_log_id, end_user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: RemoveInternalAttendee :exec
DELETE FROM activity_log_internal_attendees
WHERE activity_log_id = $1 AND user_id = $2;

-- name: RemoveExternalAttendee :exec
DELETE FROM activity_log_external_attendees
WHERE activity_log_id = $1 AND end_user_id = $2;

-- name: GetInternalAttendees :many
SELECT u.*
FROM users u
JOIN activity_log_internal_attendees alia ON u.id = alia.user_id
WHERE alia.activity_log_id = $1;

-- name: GetExternalAttendees :many
SELECT eu.*
FROM end_users eu
JOIN activity_log_external_attendees alea ON eu.id = alea.end_user_id
WHERE alea.activity_log_id = $1;

-- name: DeleteActivityLog :exec
DELETE FROM activity_logs WHERE id = $1;

-- name: UpdateActivityLog :one
UPDATE activity_logs
SET
    subject = $2,
    content = $3,
    activity_date = $4,
    custom_field_values = $5,
    last_edited_by_agent = $6,
    updated_at = NOW()
WHERE id = $1
RETURNING id, company_id, activity_type_id, subject, content, activity_date,
          custom_field_values, created_by_user_id, created_by_agent, last_edited_by_agent,
          created_at, updated_at;

-- name: ClearInternalAttendees :exec
DELETE FROM activity_log_internal_attendees WHERE activity_log_id = $1;

-- name: ClearExternalAttendees :exec
DELETE FROM activity_log_external_attendees WHERE activity_log_id = $1;

-- name: AddActivityLogGoal :exec
INSERT INTO goal_activity_links (
    goal_id,
    company_id,
    source_type,
    source_record_id,
    created_by_agent
)
SELECT
    $2,
    ag.company_id,
    'activity_log',
    $1,
    $3
FROM account_goals ag
WHERE ag.id = $2
ON CONFLICT DO NOTHING;

-- name: ClearActivityLogGoals :exec
DELETE FROM goal_activity_links
WHERE source_type = 'activity_log'
  AND source_record_id = $1;

-- name: ListActivityLogGoalsByActivityLogIDs :many
SELECT
    gal.source_record_id AS activity_log_id,
    ag.id AS goal_id,
    ag.title AS goal_title,
    ag.status AS goal_status,
    gal.created_by_agent AS link_created_by_agent,
    gal.last_edited_by_agent AS link_last_edited_by_agent
FROM goal_activity_links gal
JOIN account_goals ag ON ag.id = gal.goal_id
WHERE gal.source_type = 'activity_log'
  AND gal.source_record_id = ANY($1::uuid[])
ORDER BY gal.source_record_id, ag.created_at, ag.id;

-- name: SearchActivityLogsByCompany :many
-- Full-text search across subject and content fields
-- Returns results ranked by relevance (subject matches weighted higher than content)
-- Uses websearch_to_tsquery for user-friendly search syntax (supports phrases, exclusions)
SELECT
    al.id,
    al.company_id,
    al.activity_type_id,
    al.subject,
    al.content,
    al.activity_date,
    al.custom_field_values,
    al.created_by_user_id,
    al.created_at,
    al.updated_at,
    at.name as activity_type_name,
    at.custom_fields as activity_type_custom_fields,
    at.icon as activity_type_icon,
    at.color as activity_type_color,
    at.system_type as activity_type_system_type,
    u.name as created_by_name,
    u.email as created_by_email,
    ts_rank(al.search_vector, websearch_to_tsquery('english', $2)) as rank
FROM activity_logs al
LEFT JOIN activity_types at ON al.activity_type_id = at.id
LEFT JOIN users u ON al.created_by_user_id = u.id
WHERE
    al.company_id = $1
    AND al.search_vector @@ websearch_to_tsquery('english', $2)
ORDER BY rank DESC, al.activity_date DESC
LIMIT $3 OFFSET $4;

-- name: CountSearchActivityLogsByCompany :one
-- Count total matching results for a search query
SELECT COUNT(*)
FROM activity_logs
WHERE company_id = $1
  AND search_vector @@ websearch_to_tsquery('english', $2);

-- name: SearchRenewalUpdatesByCompany :many
-- Full-text search across renewal updates (activity_logs with system_type=renewal_update)
SELECT
    al.id,
    al.company_id,
    al.activity_type_id,
    al.subject,
    al.content,
    al.activity_date,
    al.custom_field_values,
    al.created_by_user_id,
    al.created_at,
    al.updated_at,
    at.name as activity_type_name,
    at.custom_fields as activity_type_custom_fields,
    at.icon as activity_type_icon,
    at.color as activity_type_color,
    at.system_type as activity_type_system_type,
    u.name as created_by_name,
    u.email as created_by_email,
    ts_rank(al.search_vector, websearch_to_tsquery('english', $2)) as rank
FROM activity_logs al
LEFT JOIN activity_types at ON al.activity_type_id = at.id
LEFT JOIN users u ON al.created_by_user_id = u.id
WHERE
    al.company_id = $1
    AND al.custom_field_values->>'system_type' = 'renewal_update'
    AND al.search_vector @@ websearch_to_tsquery('english', $2)
ORDER BY rank DESC, al.activity_date DESC
LIMIT $3 OFFSET $4;

-- name: CountSearchRenewalUpdatesByCompany :one
SELECT COUNT(*)
FROM activity_logs
WHERE company_id = $1
  AND custom_field_values->>'system_type' = 'renewal_update'
  AND search_vector @@ websearch_to_tsquery('english', $2);

-- name: SearchTranscriptActivityLogsByCompany :many
SELECT
    al.id,
    al.company_id,
    al.activity_type_id,
    al.subject,
    al.content,
    al.activity_date,
    al.custom_field_values,
    al.created_by_user_id,
    al.created_at,
    al.updated_at,
    at.name as activity_type_name,
    at.custom_fields as activity_type_custom_fields,
    at.icon as activity_type_icon,
    at.color as activity_type_color,
    at.system_type as activity_type_system_type,
    u.name as created_by_name,
    u.email as created_by_email,
    ts_rank(al.search_vector, websearch_to_tsquery('english', $2)) as rank
FROM activity_logs al
LEFT JOIN activity_types at ON al.activity_type_id = at.id
LEFT JOIN users u ON al.created_by_user_id = u.id
WHERE
    al.company_id = $1
    AND al.custom_field_values->>'system_type' = 'transcript'
    AND al.search_vector @@ websearch_to_tsquery('english', $2)
ORDER BY rank DESC, al.activity_date DESC
LIMIT $3 OFFSET $4;

-- name: CountSearchTranscriptActivityLogsByCompany :one
SELECT COUNT(*)
FROM activity_logs
WHERE company_id = $1
  AND custom_field_values->>'system_type' = 'transcript'
  AND search_vector @@ websearch_to_tsquery('english', $2);
