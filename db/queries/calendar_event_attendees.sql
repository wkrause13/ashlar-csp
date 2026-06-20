-- name: UpsertCalendarEventAttendee :one
INSERT INTO calendar_event_attendees (
    event_id, email, display_name, response_status, is_organizer, is_self, end_user_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (event_id, email)
DO UPDATE SET
    display_name = EXCLUDED.display_name,
    response_status = EXCLUDED.response_status,
    is_organizer = EXCLUDED.is_organizer,
    is_self = EXCLUDED.is_self,
    end_user_id = EXCLUDED.end_user_id
RETURNING *;

-- name: ListAttendeesByEvent :many
SELECT
    a.*,
    eu.first_name as end_user_first_name,
    eu.last_name as end_user_last_name,
    eu.email as end_user_email,
    eu.title as end_user_title,
    eu.company_id as end_user_company_id
FROM calendar_event_attendees a
LEFT JOIN end_users eu ON a.end_user_id = eu.id
WHERE a.event_id = $1
ORDER BY a.is_organizer DESC, a.display_name, a.email;

-- name: ListEventsByEndUser :many
SELECT
    a.*,
    e.title as event_title,
    e.start_time as event_start_time,
    e.end_time as event_end_time,
    e.location as event_location
FROM calendar_event_attendees a
JOIN google_calendar_events e ON a.event_id = e.id
WHERE a.end_user_id = $1
ORDER BY e.start_time DESC
LIMIT $2 OFFSET $3;
