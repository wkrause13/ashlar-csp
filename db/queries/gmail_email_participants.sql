-- name: UpsertGmailEmailParticipant :one
INSERT INTO gmail_email_participants (
    email_id, email, name, participant_type, end_user_id
)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (email_id, email, participant_type)
DO UPDATE SET
    name = EXCLUDED.name,
    end_user_id = EXCLUDED.end_user_id
RETURNING *;

-- name: ListParticipantsByEmail :many
SELECT
    p.*,
    eu.first_name as end_user_first_name,
    eu.last_name as end_user_last_name,
    eu.email as end_user_email,
    eu.title as end_user_title,
    eu.company_id as end_user_company_id
FROM gmail_email_participants p
LEFT JOIN end_users eu ON p.end_user_id = eu.id
WHERE p.email_id = $1
ORDER BY
    CASE p.participant_type
        WHEN 'from' THEN 1
        WHEN 'to' THEN 2
        WHEN 'cc' THEN 3
        WHEN 'bcc' THEN 4
    END,
    p.email;

-- name: ListParticipantsByEndUserForEmails :many
SELECT
    p.*,
    e.subject as email_subject,
    e.received_at as email_received_at,
    e.snippet as email_snippet
FROM gmail_email_participants p
JOIN gmail_emails e ON p.email_id = e.id
WHERE p.end_user_id = $1
ORDER BY e.received_at DESC
LIMIT $2 OFFSET $3;
