-- name: CreateAccountGoal :one
WITH new_goal AS (
    INSERT INTO account_goals (
        company_id,
        title,
        description,
        goal_statement,
        why_this_matters,
        evidence_summary,
        success_indicators,
        priority,
        status,
        owner_user_id,
        start_date,
        target_date,
        sort_order,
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
        $9,
        $10,
        $11,
        $12,
        $13,
        $14
    )
    RETURNING *
)
SELECT
    ng.*,
    COALESCE(u.name, u.first_name || ' ' || u.last_name) AS owner_name
FROM new_goal ng
LEFT JOIN users u ON u.id = ng.owner_user_id;

-- name: GetAccountGoal :one
SELECT
    ag.*,
    COALESCE(u.name, u.first_name || ' ' || u.last_name) AS owner_name
FROM account_goals ag
LEFT JOIN users u ON u.id = ag.owner_user_id
WHERE ag.id = $1
LIMIT 1;

-- name: ListCompanyGoals :many
SELECT
    ag.*,
    COALESCE(u.name, u.first_name || ' ' || u.last_name) AS owner_name
FROM account_goals ag
LEFT JOIN users u ON u.id = ag.owner_user_id
WHERE ag.company_id = $1
ORDER BY
    CASE WHEN ag.status = 'complete' THEN 1 ELSE 0 END,
    ag.sort_order,
    ag.created_at;

-- name: ListGoalSummariesByCompanyAndIDs :many
SELECT
    ag.id,
    ag.company_id,
    ag.title,
    ag.status
FROM account_goals ag
WHERE ag.company_id = $1
  AND ag.id = ANY($2::uuid[])
ORDER BY ag.created_at, ag.id;

-- name: ListGoalLinkedActivityLogsByCompany :many
SELECT
    gal.goal_id,
    al.id AS activity_log_id,
    al.company_id,
    al.activity_type_id,
    al.subject,
    al.content,
    al.activity_date,
    al.custom_field_values,
    al.created_by_user_id,
    al.created_at,
    al.updated_at,
    at.name AS activity_type_name,
    at.icon AS activity_type_icon,
    at.color AS activity_type_color,
    u.name AS created_by_name,
    u.email AS created_by_email
FROM goal_activity_links gal
JOIN activity_logs al ON al.id = gal.source_record_id
LEFT JOIN activity_types at ON at.id = al.activity_type_id
LEFT JOIN users u ON u.id = al.created_by_user_id
WHERE gal.source_type = 'activity_log'
  AND al.company_id = $1
ORDER BY gal.goal_id, al.activity_date DESC, al.created_at DESC, al.id;

-- name: UpdateAccountGoal :one
WITH updated_goal AS (
    UPDATE account_goals AS ag
    SET
        title = CASE
            WHEN sqlc.arg('title_set')::bool THEN sqlc.arg('title')::text
            ELSE title
        END,
        description = CASE
            WHEN sqlc.arg('clear_description')::bool THEN NULL
            WHEN sqlc.arg('description_set')::bool THEN sqlc.narg('description')::text
            ELSE description
        END,
        goal_statement = CASE
            WHEN sqlc.arg('clear_goal_statement')::bool THEN NULL
            WHEN sqlc.arg('goal_statement_set')::bool THEN sqlc.narg('goal_statement')::text
            ELSE goal_statement
        END,
        why_this_matters = CASE
            WHEN sqlc.arg('clear_why_this_matters')::bool THEN NULL
            WHEN sqlc.arg('why_this_matters_set')::bool THEN sqlc.narg('why_this_matters')::text
            ELSE why_this_matters
        END,
        evidence_summary = CASE
            WHEN sqlc.arg('clear_evidence_summary')::bool THEN NULL
            WHEN sqlc.arg('evidence_summary_set')::bool THEN sqlc.narg('evidence_summary')::text
            ELSE evidence_summary
        END,
        success_indicators = CASE
            WHEN sqlc.arg('success_indicators_set')::bool THEN sqlc.arg('success_indicators')::jsonb
            ELSE success_indicators
        END,
        priority = CASE
            WHEN sqlc.arg('priority_set')::bool THEN sqlc.arg('priority')::text
            ELSE priority
        END,
        status = CASE
            WHEN sqlc.arg('status_set')::bool THEN sqlc.arg('status')::text
            ELSE status
        END,
        owner_user_id = CASE
            WHEN sqlc.arg('owner_user_id_set')::bool THEN sqlc.arg('owner_user_id')::uuid
            ELSE owner_user_id
        END,
        start_date = CASE
            WHEN sqlc.arg('clear_start_date')::bool THEN NULL
            WHEN sqlc.arg('start_date_set')::bool THEN sqlc.narg('start_date')::date
            ELSE start_date
        END,
        target_date = CASE
            WHEN sqlc.arg('clear_target_date')::bool THEN NULL
            WHEN sqlc.arg('target_date_set')::bool THEN sqlc.narg('target_date')::date
            ELSE target_date
        END,
        sort_order = CASE
            WHEN sqlc.arg('sort_order_set')::bool THEN sqlc.arg('sort_order')::int
            ELSE sort_order
        END,
        last_edited_by_agent = sqlc.narg('last_edited_by_agent'),
        updated_at = NOW()
    WHERE ag.id = sqlc.arg('id')::uuid
    RETURNING *
)
SELECT
    ug.*,
    COALESCE(u.name, u.first_name || ' ' || u.last_name) AS owner_name
FROM updated_goal ug
LEFT JOIN users u ON u.id = ug.owner_user_id;

-- name: DeleteAccountGoal :exec
DELETE FROM account_goals
WHERE id = $1;
