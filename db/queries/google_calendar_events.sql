-- name: GetCalendarEventByID :one
SELECT id, integration_id, event_id, calendar_id, title, description, location,
       start_time, end_time, is_all_day, timezone, recurrence, recurring_event_id,
       attendees, organizer_email, organizer_display_name, status, html_link,
       hangout_link, visibility, transparency, company_id, google_created_at,
       google_updated_at, created_at, updated_at
FROM google_calendar_events
WHERE id = $1
LIMIT 1;

-- name: GetCalendarEventByEventID :one
SELECT id, integration_id, event_id, calendar_id, title, description, location,
       start_time, end_time, is_all_day, timezone, recurrence, recurring_event_id,
       attendees, organizer_email, organizer_display_name, status, html_link,
       hangout_link, visibility, transparency, company_id, google_created_at,
       google_updated_at, created_at, updated_at
FROM google_calendar_events
WHERE integration_id = $1 AND calendar_id = $2 AND event_id = $3
LIMIT 1;

-- name: ListCalendarEventsByIntegration :many
SELECT id, integration_id, event_id, calendar_id, title, description, location,
       start_time, end_time, is_all_day, timezone, recurrence, recurring_event_id,
       attendees, organizer_email, organizer_display_name, status, html_link,
       hangout_link, visibility, transparency, company_id, google_created_at,
       google_updated_at, created_at, updated_at
FROM google_calendar_events
WHERE integration_id = $1 AND status != 'cancelled'
ORDER BY start_time DESC
LIMIT $2 OFFSET $3;

-- name: ListUpcomingCalendarEvents :many
SELECT id, integration_id, event_id, calendar_id, title, description, location,
       start_time, end_time, is_all_day, timezone, recurrence, recurring_event_id,
       attendees, organizer_email, organizer_display_name, status, html_link,
       hangout_link, visibility, transparency, company_id, google_created_at,
       google_updated_at, created_at, updated_at
FROM google_calendar_events
WHERE integration_id = $1
AND status != 'cancelled'
AND start_time >= NOW()
ORDER BY start_time ASC
LIMIT $2;

-- name: ListCalendarEventsInRange :many
SELECT id, integration_id, event_id, calendar_id, title, description, location,
       start_time, end_time, is_all_day, timezone, recurrence, recurring_event_id,
       attendees, organizer_email, organizer_display_name, status, html_link,
       hangout_link, visibility, transparency, company_id, google_created_at,
       google_updated_at, created_at, updated_at
FROM google_calendar_events
WHERE integration_id = $1
AND status != 'cancelled'
AND start_time >= $2
AND end_time <= $3
ORDER BY start_time ASC;

-- name: ListCalendarEventsByCompany :many
-- Deduplicate by event_id to handle cases where multiple users synced the same event
SELECT id, integration_id, event_id, calendar_id, title, description, location,
       start_time, end_time, is_all_day, timezone, recurrence, recurring_event_id,
       attendees, organizer_email, organizer_display_name, status, html_link,
       hangout_link, visibility, transparency, company_id, google_created_at,
       google_updated_at, created_at, updated_at
FROM (
    SELECT DISTINCT ON (event_id)
           id, integration_id, event_id, calendar_id, title, description, location,
           start_time, end_time, is_all_day, timezone, recurrence, recurring_event_id,
           attendees, organizer_email, organizer_display_name, status, html_link,
           hangout_link, visibility, transparency, company_id, google_created_at,
           google_updated_at, created_at, updated_at
    FROM google_calendar_events
    WHERE company_id = $1 AND status != 'cancelled'
    ORDER BY event_id, created_at ASC
) deduped
ORDER BY start_time DESC
LIMIT $2 OFFSET $3;

-- name: SearchCalendarEventsByCompany :many
-- Full-text search across title and description fields
-- Returns results ranked by relevance
SELECT
    id, integration_id, event_id, calendar_id, title, description, location,
    start_time, end_time, is_all_day, timezone, recurrence, recurring_event_id,
    attendees, organizer_email, organizer_display_name, status, html_link,
    hangout_link, visibility, transparency, company_id, google_created_at,
    google_updated_at, created_at, updated_at,
    ts_rank(search_vector, websearch_to_tsquery('english', $2)) as rank
FROM (
    SELECT DISTINCT ON (event_id)
           id, integration_id, event_id, calendar_id, title, description, location,
           start_time, end_time, is_all_day, timezone, recurrence, recurring_event_id,
           attendees, organizer_email, organizer_display_name, status, html_link,
           hangout_link, visibility, transparency, company_id, google_created_at,
           google_updated_at, created_at, updated_at, search_vector
    FROM google_calendar_events
    WHERE company_id = $1
      AND status != 'cancelled'
      AND search_vector @@ websearch_to_tsquery('english', $2)
    ORDER BY event_id, created_at ASC
) deduped
ORDER BY rank DESC, start_time DESC
LIMIT $3 OFFSET $4;

-- name: CountSearchCalendarEventsByCompany :one
-- Count total matching results for a search query
SELECT COUNT(DISTINCT event_id)
FROM google_calendar_events
WHERE company_id = $1
  AND status != 'cancelled'
  AND search_vector @@ websearch_to_tsquery('english', $2);

-- name: UpsertCalendarEvent :one
INSERT INTO google_calendar_events (
    integration_id,
    event_id,
    calendar_id,
    title,
    description,
    location,
    start_time,
    end_time,
    is_all_day,
    timezone,
    recurrence,
    recurring_event_id,
    attendees,
    organizer_email,
    organizer_display_name,
    status,
    html_link,
    hangout_link,
    visibility,
    transparency,
    google_created_at,
    google_updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22)
ON CONFLICT (event_id)
DO UPDATE SET
    integration_id = EXCLUDED.integration_id,
    calendar_id = EXCLUDED.calendar_id,
    title = EXCLUDED.title,
    description = EXCLUDED.description,
    location = EXCLUDED.location,
    start_time = EXCLUDED.start_time,
    end_time = EXCLUDED.end_time,
    is_all_day = EXCLUDED.is_all_day,
    timezone = EXCLUDED.timezone,
    recurrence = EXCLUDED.recurrence,
    recurring_event_id = EXCLUDED.recurring_event_id,
    attendees = EXCLUDED.attendees,
    organizer_email = EXCLUDED.organizer_email,
    organizer_display_name = EXCLUDED.organizer_display_name,
    status = EXCLUDED.status,
    html_link = EXCLUDED.html_link,
    hangout_link = EXCLUDED.hangout_link,
    visibility = EXCLUDED.visibility,
    transparency = EXCLUDED.transparency,
    google_created_at = EXCLUDED.google_created_at,
    google_updated_at = EXCLUDED.google_updated_at
RETURNING id, integration_id, event_id, calendar_id, title, description, location,
          start_time, end_time, is_all_day, timezone, recurrence, recurring_event_id,
          attendees, organizer_email, organizer_display_name, status, html_link,
          hangout_link, visibility, transparency, company_id, google_created_at,
          google_updated_at, created_at, updated_at;

-- name: MarkCalendarEventCancelled :exec
UPDATE google_calendar_events
SET status = 'cancelled'
WHERE event_id = $1
   OR (recurring_event_id = $1 AND start_time >= NOW());

-- name: MarkCalendarEventCancelledReturningIDs :many
UPDATE google_calendar_events
SET status = 'cancelled'
WHERE integration_id = @integration_id
  AND (
      event_id = @event_id
      OR (recurring_event_id = @event_id AND start_time >= NOW())
  )
RETURNING id;

-- name: MarkMissingCalendarEventsCancelled :many
UPDATE google_calendar_events
SET status = 'cancelled'
WHERE integration_id = @integration_id
  AND calendar_id = @calendar_id
  AND status != 'cancelled'
  AND start_time >= NOW()
  AND start_time >= @window_start
  AND start_time < @window_end
  AND NOT (event_id = ANY(@active_event_ids::text[]))
RETURNING id;

-- name: DeleteInteractionsForCalendarEvents :exec
DELETE FROM interactions
WHERE source_type = 'calendar_event'
  AND source_record_id = ANY(@event_ids::uuid[]);

-- name: DeleteInteractionJobsForCalendarEvents :exec
DELETE FROM interaction_jobs
WHERE source_type = 'calendar_event'
  AND source_record_id = ANY(@event_ids::uuid[]);

-- name: LinkCalendarEventToCompany :exec
UPDATE google_calendar_events
SET company_id = $2
WHERE id = $1;

-- name: BulkLinkCalendarEventsToCompanyByAttendee :exec
UPDATE google_calendar_events
SET company_id = $1
WHERE company_id IS NULL
AND attendees @> $2::jsonb;

-- name: DeleteCalendarEvent :exec
DELETE FROM google_calendar_events
WHERE id = $1;

-- name: DeleteCalendarEventsByIntegration :exec
DELETE FROM google_calendar_events
WHERE integration_id = $1;

-- name: DeleteCancelledCalendarEvents :exec
DELETE FROM google_calendar_events
WHERE integration_id = $1 AND status = 'cancelled';

-- name: CountCalendarEventsByIntegration :one
SELECT COUNT(*) FROM google_calendar_events
WHERE integration_id = $1 AND status != 'cancelled';

-- name: SearchCalendarEventsByAttendeeEmail :many
SELECT id, integration_id, event_id, calendar_id, title, description, location,
       start_time, end_time, is_all_day, timezone, recurrence, recurring_event_id,
       attendees, organizer_email, organizer_display_name, status, html_link,
       hangout_link, visibility, transparency, company_id, google_created_at,
       google_updated_at, created_at, updated_at
FROM google_calendar_events
WHERE integration_id = $1
AND status != 'cancelled'
AND attendees @> jsonb_build_array(jsonb_build_object('email', $2))
ORDER BY start_time DESC
LIMIT $3 OFFSET $4;
