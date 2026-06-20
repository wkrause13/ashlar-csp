DROP TRIGGER IF EXISTS trg_delete_slack_message_interactions ON slack_messages;
DROP FUNCTION IF EXISTS delete_slack_message_interactions();
DROP TABLE IF EXISTS slack_event_cursors;
DROP TABLE IF EXISTS slack_messages;
DROP TABLE IF EXISTS slack_channel_mappings;
