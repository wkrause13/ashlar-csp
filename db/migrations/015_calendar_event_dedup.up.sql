-- Change unique constraint from (integration_id, calendar_id, event_id) to just (event_id)
-- This prevents duplicate calendar events when the same meeting is synced from multiple users' calendars

-- Drop the old unique constraint
ALTER TABLE google_calendar_events DROP CONSTRAINT IF EXISTS calendar_events_unique;

-- Add new unique constraint on just event_id
-- This ensures each Google Calendar event only appears once, regardless of which user synced it
ALTER TABLE google_calendar_events ADD CONSTRAINT calendar_events_event_id_unique UNIQUE (event_id);
