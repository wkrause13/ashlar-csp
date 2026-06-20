-- name: AddGoalActivityLink :exec
INSERT INTO goal_activity_links (
    goal_id,
    company_id,
    source_type,
    source_record_id,
    conversation_key,
    rationale,
    evidence_strength,
    created_by_user_id,
    created_by_agent
)
VALUES (
    $1,
    $2,
    $3,
    $4,
    $5,
    $6,
    $7,
    $8,
    $9
)
ON CONFLICT DO NOTHING;

-- name: ClearGoalLinksBySourceRecord :exec
DELETE FROM goal_activity_links
WHERE company_id = $1
  AND source_type = $2
  AND source_record_id = $3;

-- name: ClearGoalLinksByConversationKey :exec
DELETE FROM goal_activity_links
WHERE company_id = $1
  AND source_type = $2
  AND conversation_key = $3;

-- name: ListGoalLinksBySourceRecord :many
SELECT
    ag.id,
    ag.company_id,
    ag.title,
    ag.status,
    gal.rationale,
    gal.evidence_strength,
    gal.created_by_agent,
    gal.last_edited_by_agent
FROM goal_activity_links gal
JOIN account_goals ag ON ag.id = gal.goal_id
WHERE gal.company_id = $1
  AND gal.source_type = $2
  AND gal.source_record_id = $3
ORDER BY ag.created_at, ag.id;

-- name: ListGoalLinksByConversationKey :many
SELECT
    ag.id,
    ag.company_id,
    ag.title,
    ag.status,
    gal.rationale,
    gal.evidence_strength,
    gal.created_by_agent,
    gal.last_edited_by_agent
FROM goal_activity_links gal
JOIN account_goals ag ON ag.id = gal.goal_id
WHERE gal.company_id = $1
  AND gal.source_type = $2
  AND gal.conversation_key = $3
ORDER BY ag.created_at, ag.id;

-- name: ListGoalLinkedActivitiesByCompany :many
SELECT
    gal.goal_id,
    gal.source_type,
    COALESCE(gal.source_record_id, email_thread.id) AS source_record_id,
    gal.conversation_key,
    gal.rationale,
    gal.evidence_strength,
    gal.created_by_agent,
    gal.last_edited_by_agent,
    COALESCE(
        NULLIF(al.subject, ''),
        NULLIF(gc.title, ''),
        NULLIF(gce.title, ''),
        NULLIF(zt.subject, ''),
        NULLIF(email_thread.subject, ''),
        NULLIF(gh.name, ''),
        at.name,
        'Activity'
    ) AS title,
    CAST(COALESCE(
        NULLIF(al.content, ''),
        NULLIF(gc.brief, ''),
        NULLIF(gce.description, ''),
        NULLIF(zt.description, ''),
        NULLIF(email_thread.snippet, ''),
        NULLIF(gh.notes, ''),
        ''
    ) AS text) AS preview,
    COALESCE(
        al.activity_date,
        gc.started_at,
        gce.start_time,
        COALESCE(ticket_activity.last_comment_at, zt.zendesk_created_at),
        email_thread.received_at,
        COALESCE(gh.last_comment_at, gh.asana_modified_at, gh.asana_created_at),
        gal.created_at
    ) AS activity_date,
    at.name AS activity_type_name,
    at.icon AS activity_type_icon,
    at.color AS activity_type_color
FROM goal_activity_links gal
LEFT JOIN activity_logs al
    ON gal.source_type = 'activity_log'
   AND gal.source_record_id = al.id
LEFT JOIN activity_types at
    ON at.id = al.activity_type_id
LEFT JOIN gong_calls gc
    ON gal.source_type = 'gong_call'
   AND gal.source_record_id = gc.id
LEFT JOIN google_calendar_events gce
    ON gal.source_type = 'calendar_event'
   AND gal.source_record_id = gce.id
LEFT JOIN zendesk_tickets zt
    ON gal.source_type = 'zendesk_ticket'
   AND gal.source_record_id = zt.id
LEFT JOIN github_issues gh
    ON gal.source_type = 'github_issue'
   AND gal.source_record_id = gh.id
LEFT JOIN LATERAL (
    SELECT MAX(c.zendesk_created_at) AS last_comment_at
    FROM zendesk_ticket_comments c
    WHERE gal.source_type = 'zendesk_ticket'
      AND c.ticket_id = zt.id
) ticket_activity ON true
LEFT JOIN LATERAL (
    SELECT
        e.id,
        e.subject,
        e.snippet,
        e.received_at
    FROM gmail_emails e
    WHERE gal.source_type = 'gmail_email'
      AND e.company_id = gal.company_id
      AND e.thread_id = gal.conversation_key
    ORDER BY e.received_at DESC
    LIMIT 1
) email_thread ON true
WHERE gal.company_id = $1
ORDER BY
    gal.goal_id,
    COALESCE(
        al.activity_date,
        gc.started_at,
        gce.start_time,
        COALESCE(ticket_activity.last_comment_at, zt.zendesk_created_at),
        email_thread.received_at,
        COALESCE(gh.last_comment_at, gh.asana_modified_at, gh.asana_created_at)
    ) DESC,
    gal.created_at DESC;
