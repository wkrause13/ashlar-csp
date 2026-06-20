-- Reverse: drop github_issue from the allowed source_types. Will fail if any
-- goal_activity_links rows reference github_issue source_type — those would
-- need to be removed manually before reverting.
ALTER TABLE goal_activity_links
    DROP CONSTRAINT IF EXISTS goal_activity_links_source_type_check;

ALTER TABLE goal_activity_links
    ADD CONSTRAINT goal_activity_links_source_type_check
    CHECK (source_type IN (
        'activity_log',
        'gmail_email',
        'calendar_event',
        'gong_call',
        'zendesk_ticket'
    ));
