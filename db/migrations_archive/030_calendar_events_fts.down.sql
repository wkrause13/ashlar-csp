-- Remove full-text search support for google_calendar_events table

DROP TRIGGER IF EXISTS calendar_events_search_vector_update ON google_calendar_events;
DROP FUNCTION IF EXISTS calendar_events_search_vector_trigger();
DROP INDEX IF EXISTS idx_calendar_events_search_vector;
ALTER TABLE google_calendar_events DROP COLUMN IF EXISTS search_vector;
