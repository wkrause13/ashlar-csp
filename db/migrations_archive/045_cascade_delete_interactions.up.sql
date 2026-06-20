-- Migration: Add cascade delete triggers for interactions
-- When a source record is deleted, automatically delete related interactions and chunks

-- Function to delete interactions and their chunks by source record
CREATE OR REPLACE FUNCTION delete_interactions_for_source()
RETURNS TRIGGER AS $$
BEGIN
    -- Delete interaction chunks first (child records)
    DELETE FROM interaction_chunks 
    WHERE interaction_id IN (
        SELECT id FROM interactions 
        WHERE source_record_id = OLD.id
    );
    
    -- Delete interactions
    DELETE FROM interactions WHERE source_record_id = OLD.id;
    
    RETURN OLD;
END;
$$ LANGUAGE plpgsql;

-- Trigger for gmail_emails
DROP TRIGGER IF EXISTS cascade_delete_gmail_email_interactions ON gmail_emails;
CREATE TRIGGER cascade_delete_gmail_email_interactions
    BEFORE DELETE ON gmail_emails
    FOR EACH ROW
    EXECUTE FUNCTION delete_interactions_for_source();

-- Trigger for zendesk_tickets
DROP TRIGGER IF EXISTS cascade_delete_zendesk_ticket_interactions ON zendesk_tickets;
CREATE TRIGGER cascade_delete_zendesk_ticket_interactions
    BEFORE DELETE ON zendesk_tickets
    FOR EACH ROW
    EXECUTE FUNCTION delete_interactions_for_source();

-- Trigger for zendesk_ticket_comments
DROP TRIGGER IF EXISTS cascade_delete_zendesk_comment_interactions ON zendesk_ticket_comments;
CREATE TRIGGER cascade_delete_zendesk_comment_interactions
    BEFORE DELETE ON zendesk_ticket_comments
    FOR EACH ROW
    EXECUTE FUNCTION delete_interactions_for_source();

-- Trigger for gong_calls
DROP TRIGGER IF EXISTS cascade_delete_gong_call_interactions ON gong_calls;
CREATE TRIGGER cascade_delete_gong_call_interactions
    BEFORE DELETE ON gong_calls
    FOR EACH ROW
    EXECUTE FUNCTION delete_interactions_for_source();

-- Trigger for google_calendar_events
DROP TRIGGER IF EXISTS cascade_delete_calendar_event_interactions ON google_calendar_events;
CREATE TRIGGER cascade_delete_calendar_event_interactions
    BEFORE DELETE ON google_calendar_events
    FOR EACH ROW
    EXECUTE FUNCTION delete_interactions_for_source();

-- Trigger for activity_logs
DROP TRIGGER IF EXISTS cascade_delete_activity_log_interactions ON activity_logs;
CREATE TRIGGER cascade_delete_activity_log_interactions
    BEFORE DELETE ON activity_logs
    FOR EACH ROW
    EXECUTE FUNCTION delete_interactions_for_source();

-- Also add trigger to update interactions when source record's company_id changes
CREATE OR REPLACE FUNCTION update_interactions_company_id()
RETURNS TRIGGER AS $$
BEGIN
    -- Only run if company_id actually changed
    IF OLD.company_id IS DISTINCT FROM NEW.company_id THEN
        -- Update interaction chunks
        UPDATE interaction_chunks 
        SET company_id = NEW.company_id
        WHERE interaction_id IN (
            SELECT id FROM interactions 
            WHERE source_record_id = NEW.id
        );
        
        -- Update interactions
        UPDATE interactions 
        SET company_id = NEW.company_id
        WHERE source_record_id = NEW.id;
    END IF;
    
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Trigger for gmail_emails company_id changes
DROP TRIGGER IF EXISTS sync_gmail_email_company_id ON gmail_emails;
CREATE TRIGGER sync_gmail_email_company_id
    AFTER UPDATE ON gmail_emails
    FOR EACH ROW
    EXECUTE FUNCTION update_interactions_company_id();

-- Trigger for zendesk_tickets company_id changes
DROP TRIGGER IF EXISTS sync_zendesk_ticket_company_id ON zendesk_tickets;
CREATE TRIGGER sync_zendesk_ticket_company_id
    AFTER UPDATE ON zendesk_tickets
    FOR EACH ROW
    EXECUTE FUNCTION update_interactions_company_id();

-- Trigger for gong_calls company_id changes
DROP TRIGGER IF EXISTS sync_gong_call_company_id ON gong_calls;
CREATE TRIGGER sync_gong_call_company_id
    AFTER UPDATE ON gong_calls
    FOR EACH ROW
    EXECUTE FUNCTION update_interactions_company_id();

-- Trigger for google_calendar_events company_id changes
DROP TRIGGER IF EXISTS sync_calendar_event_company_id ON google_calendar_events;
CREATE TRIGGER sync_calendar_event_company_id
    AFTER UPDATE ON google_calendar_events
    FOR EACH ROW
    EXECUTE FUNCTION update_interactions_company_id();

-- Trigger for activity_logs company_id changes
DROP TRIGGER IF EXISTS sync_activity_log_company_id ON activity_logs;
CREATE TRIGGER sync_activity_log_company_id
    AFTER UPDATE ON activity_logs
    FOR EACH ROW
    EXECUTE FUNCTION update_interactions_company_id();



