-- Down migration: Remove cascade delete and sync triggers

-- Drop delete triggers
DROP TRIGGER IF EXISTS cascade_delete_gmail_email_interactions ON gmail_emails;
DROP TRIGGER IF EXISTS cascade_delete_zendesk_ticket_interactions ON zendesk_tickets;
DROP TRIGGER IF EXISTS cascade_delete_zendesk_comment_interactions ON zendesk_ticket_comments;
DROP TRIGGER IF EXISTS cascade_delete_gong_call_interactions ON gong_calls;
DROP TRIGGER IF EXISTS cascade_delete_calendar_event_interactions ON google_calendar_events;
DROP TRIGGER IF EXISTS cascade_delete_activity_log_interactions ON activity_logs;

-- Drop company_id sync triggers
DROP TRIGGER IF EXISTS sync_gmail_email_company_id ON gmail_emails;
DROP TRIGGER IF EXISTS sync_zendesk_ticket_company_id ON zendesk_tickets;
DROP TRIGGER IF EXISTS sync_gong_call_company_id ON gong_calls;
DROP TRIGGER IF EXISTS sync_calendar_event_company_id ON google_calendar_events;
DROP TRIGGER IF EXISTS sync_activity_log_company_id ON activity_logs;

-- Drop functions
DROP FUNCTION IF EXISTS delete_interactions_for_source();
DROP FUNCTION IF EXISTS update_interactions_company_id();



