CREATE UNIQUE INDEX IF NOT EXISTS idx_account_goals_company_id_id
    ON account_goals(company_id, id);

CREATE TABLE IF NOT EXISTS goal_activity_links (
    goal_id uuid NOT NULL,
    company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    source_type text NOT NULL CHECK (source_type IN (
        'activity_log',
        'gmail_email',
        'calendar_event',
        'gong_call',
        'zendesk_ticket'
    )),
    source_record_id uuid,
    conversation_key text,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT goal_activity_links_target_check CHECK (
        (source_record_id IS NOT NULL AND conversation_key IS NULL)
        OR (source_record_id IS NULL AND conversation_key IS NOT NULL)
    ),
    CONSTRAINT goal_activity_links_goal_company_fk
        FOREIGN KEY (company_id, goal_id)
        REFERENCES account_goals(company_id, id)
        ON DELETE CASCADE
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_goal_activity_links_goal_source_record
    ON goal_activity_links(goal_id, source_type, source_record_id)
    WHERE source_record_id IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_goal_activity_links_goal_conversation
    ON goal_activity_links(goal_id, source_type, conversation_key)
    WHERE conversation_key IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_goal_activity_links_goal_id
    ON goal_activity_links(goal_id);

CREATE INDEX IF NOT EXISTS idx_goal_activity_links_source_record
    ON goal_activity_links(company_id, source_type, source_record_id)
    WHERE source_record_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_goal_activity_links_conversation
    ON goal_activity_links(company_id, source_type, conversation_key)
    WHERE conversation_key IS NOT NULL;
