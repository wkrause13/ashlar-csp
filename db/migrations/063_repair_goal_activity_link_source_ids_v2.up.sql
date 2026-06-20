-- Re-run of migration 062's repair to catch goal_activity_links rows written
-- between 062 and the v0.3.60 mcp-server deploy. Those rows were created by
-- agents using search_portfolio_interactions / get_negative_interactions /
-- get_account_interactions, which prior to v0.3.60 only exposed the
-- interactions wrapper id (not the underlying source_record_id). Storing the
-- wrapper id breaks every source-table join in
-- ListGoalLinkedActivitiesByCompany and the activity_date COALESCE falls
-- through to gal.created_at.
--
-- Idempotent: only touches rows whose source_record_id matches an
-- interactions.id for the same source_type. Rows already corrected by 062
-- (where source_record_id = the source-table id, which is not in
-- interactions.id) won't match.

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
