-- Repair attributions that stored interactions.id instead of the underlying
-- source-table id. Those rows fail every source-table join in
-- ListGoalLinkedActivitiesByCompany and cause the UI to fall back to
-- gal.created_at for the activity date.
--
-- Idempotent: only touches rows whose source_record_id matches an
-- interactions.id for the same source_type. Rows that are already correct
-- will not match (source_record_id = source table id != interactions.id).

UPDATE goal_activity_links gal
SET source_record_id = i.source_record_id
FROM interactions i
WHERE gal.source_record_id = i.id
  AND gal.source_type = i.source_type
  AND gal.source_type <> 'gmail_email'
  AND i.source_record_id IS NOT NULL;

UPDATE goal_activity_links gal
SET conversation_key = i.conversation_key,
    source_record_id = NULL
FROM interactions i
WHERE gal.source_record_id = i.id
  AND gal.source_type = i.source_type
  AND gal.source_type = 'gmail_email'
  AND i.conversation_key IS NOT NULL;
