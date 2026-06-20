-- Revert to the original unique constraint
ALTER TABLE google_calendar_events DROP CONSTRAINT IF EXISTS calendar_events_event_id_unique;
ALTER TABLE google_calendar_events ADD CONSTRAINT calendar_events_unique UNIQUE (integration_id, calendar_id, event_id);
