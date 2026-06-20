-- Migration: Clean up orphaned interactions
-- Removes interactions and their chunks where the source record no longer exists

-- First, delete interaction_chunks for orphaned gmail_email interactions
DELETE FROM interaction_chunks 
WHERE interaction_id IN (
    SELECT i.id 
    FROM interactions i
    LEFT JOIN gmail_emails ge ON i.source_record_id = ge.id
    WHERE i.source_type = 'gmail_email' AND ge.id IS NULL
);

-- Delete orphaned gmail_email interactions
DELETE FROM interactions 
WHERE source_type = 'gmail_email' 
AND source_record_id NOT IN (SELECT id FROM gmail_emails);

-- Delete interaction_chunks for orphaned zendesk_comment interactions
DELETE FROM interaction_chunks 
WHERE interaction_id IN (
    SELECT i.id 
    FROM interactions i
    LEFT JOIN zendesk_ticket_comments zc ON i.source_record_id = zc.id
    WHERE i.source_type = 'zendesk_comment' AND zc.id IS NULL
);

-- Delete orphaned zendesk_comment interactions
DELETE FROM interactions 
WHERE source_type = 'zendesk_comment' 
AND source_record_id NOT IN (SELECT id FROM zendesk_ticket_comments);

-- Delete interaction_chunks for orphaned zendesk_ticket interactions
DELETE FROM interaction_chunks 
WHERE interaction_id IN (
    SELECT i.id 
    FROM interactions i
    LEFT JOIN zendesk_tickets zt ON i.source_record_id = zt.id
    WHERE i.source_type = 'zendesk_ticket' AND zt.id IS NULL
);

-- Delete orphaned zendesk_ticket interactions
DELETE FROM interactions 
WHERE source_type = 'zendesk_ticket' 
AND source_record_id NOT IN (SELECT id FROM zendesk_tickets);

-- Delete interaction_chunks for orphaned gong_call interactions
DELETE FROM interaction_chunks 
WHERE interaction_id IN (
    SELECT i.id 
    FROM interactions i
    LEFT JOIN gong_calls gc ON i.source_record_id = gc.id
    WHERE i.source_type = 'gong_call' AND gc.id IS NULL
);

-- Delete orphaned gong_call interactions
DELETE FROM interactions 
WHERE source_type = 'gong_call' 
AND source_record_id NOT IN (SELECT id FROM gong_calls);

-- Delete interaction_chunks for orphaned calendar_event interactions
DELETE FROM interaction_chunks 
WHERE interaction_id IN (
    SELECT i.id 
    FROM interactions i
    LEFT JOIN google_calendar_events gce ON i.source_record_id = gce.id
    WHERE i.source_type = 'calendar_event' AND gce.id IS NULL
);

-- Delete orphaned calendar_event interactions
DELETE FROM interactions 
WHERE source_type = 'calendar_event' 
AND source_record_id NOT IN (SELECT id FROM google_calendar_events);

-- Delete interaction_chunks for orphaned activity_log interactions
DELETE FROM interaction_chunks 
WHERE interaction_id IN (
    SELECT i.id 
    FROM interactions i
    LEFT JOIN activity_logs al ON i.source_record_id = al.id
    WHERE i.source_type = 'activity_log' AND al.id IS NULL
);

-- Delete orphaned activity_log interactions
DELETE FROM interactions 
WHERE source_type = 'activity_log' 
AND source_record_id NOT IN (SELECT id FROM activity_logs);



