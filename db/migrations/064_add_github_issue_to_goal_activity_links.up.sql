-- Allow goal_activity_links to reference github_issues so feature-request and
-- bug evidence (mirrored from Asana into github_issues) can be attributed to
-- account goals. github_issues.id is a UUID and goes into source_record_id
-- directly; no conversation_key translation is needed.
--
-- Idempotent: DROP IF EXISTS protects against the case where the constraint
-- was already updated out-of-band (e.g. via a manual psql session) before
-- the migrate tool ran.
ALTER TABLE goal_activity_links
    DROP CONSTRAINT IF EXISTS goal_activity_links_source_type_check;

ALTER TABLE goal_activity_links
    ADD CONSTRAINT goal_activity_links_source_type_check
    CHECK (source_type IN (
        'activity_log',
        'gmail_email',
        'calendar_event',
        'gong_call',
        'zendesk_ticket',
        'github_issue'
    ));
