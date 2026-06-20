-- name: UpsertGongCallParticipant :one
INSERT INTO gong_call_participants (
    gong_call_id, gong_party_id, speaker_id, email, name, title, affiliation, end_user_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (gong_call_id, gong_party_id)
DO UPDATE SET
    speaker_id = EXCLUDED.speaker_id,
    email = EXCLUDED.email,
    name = EXCLUDED.name,
    title = EXCLUDED.title,
    affiliation = EXCLUDED.affiliation,
    end_user_id = EXCLUDED.end_user_id
RETURNING *;

-- name: ListParticipantsByGongCall :many
SELECT
    p.*,
    eu.first_name as end_user_first_name,
    eu.last_name as end_user_last_name,
    eu.email as end_user_email,
    eu.title as end_user_title,
    eu.company_id as end_user_company_id
FROM gong_call_participants p
LEFT JOIN end_users eu ON p.end_user_id = eu.id
WHERE p.gong_call_id = $1
ORDER BY p.affiliation, p.name;

-- name: GetEndUserByEmailAndCompany :one
SELECT * FROM end_users
WHERE LOWER(email) = LOWER($1)
  AND company_id = $2
LIMIT 1;

-- name: GetEndUserByEmail :one
SELECT * FROM end_users
WHERE LOWER(email) = LOWER($1)
LIMIT 1;

-- name: ListParticipantsByEndUser :many
SELECT
    p.*,
    gc.title as call_title,
    gc.started_at as call_started_at,
    gc.duration_seconds as call_duration,
    gc.brief as call_brief
FROM gong_call_participants p
JOIN gong_calls gc ON p.gong_call_id = gc.id
WHERE p.end_user_id = $1
ORDER BY gc.started_at DESC
LIMIT $2 OFFSET $3;

-- name: ListInternalParticipantsByGongCall :many
-- Returns internal participants for a call (for assignee matching)
SELECT email, name
FROM gong_call_participants
WHERE gong_call_id = $1
  AND affiliation = 'Internal'
  AND email IS NOT NULL
  AND email != ''
ORDER BY name;
