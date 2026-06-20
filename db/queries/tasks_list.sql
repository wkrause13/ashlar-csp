-- db/queries/tasks_list.sql

-- name: ListTasksFiltered :many
-- Lists tasks with filtering by scope, status, priority, accounts, and search
-- Joins with companies to get company name and health status
-- Joins with users to get assignee name
-- Aggregates accounts from task_accounts table
SELECT
    t.id,
    t.source,
    t.source_id,
    t.asana_gid,
    t.action AS title,
    t.description,
    t.status,
    t.priority,
    t.due_date,
    t.owner_source_id,
    t.assignee_id,
    COALESCE(u.name, u.first_name || ' ' || u.last_name) AS assignee_name,
    t.external_assignee,
    -- Get owner name from users table by matching email
    COALESCE(owner.name, owner.first_name || ' ' || owner.last_name) AS owner_name,
    t.tags,
    t.created_at,
    t.updated_at,
    t.company_id,
    t.goal_id,
    c.name AS company_name,
    c.csm_owner AS company_csm_owner,
    c.csm_owner_external_id AS company_csm_owner_external_id,
    ahs.health_status AS company_health_status,
    -- Aggregate accounts from task_accounts as JSON array, falling back to company_id
    COALESCE(
        (SELECT json_agg(json_build_object('id', tc.id::text, 'name', tc.name))
         FROM (
             SELECT comp.id, comp.name
             FROM task_accounts ta
             JOIN companies comp ON ta.company_id = comp.id
             WHERE ta.task_id = t.id
             ORDER BY comp.name
         ) tc),
        -- Fallback: use the task's company_id if no task_accounts entries exist
        CASE WHEN t.company_id IS NOT NULL AND c.name IS NOT NULL
             THEN json_build_array(json_build_object('id', t.company_id::text, 'name', c.name))
             ELSE '[]'::json
        END
    ) AS accounts
FROM tasks t
LEFT JOIN companies c ON t.company_id = c.id
LEFT JOIN account_health_status ahs ON c.id = ahs.company_id
LEFT JOIN users u ON t.assignee_id = u.id
LEFT JOIN users owner ON t.owner_source_id = owner.email
WHERE t.archived = false
    -- Status filter
    AND (
        CASE
            WHEN @status_filter::text = 'open' THEN t.status IS DISTINCT FROM 'complete'
            WHEN @status_filter::text = 'in_progress' THEN t.status = 'in_progress'
            WHEN @status_filter::text = 'blocked' THEN t.status = 'blocked'
            WHEN @status_filter::text = 'complete' THEN t.status = 'complete'
            WHEN @status_filter::text = 'overdue' THEN t.status IS DISTINCT FROM 'complete' AND t.due_date < NOW()
            ELSE true
        END
    )
    -- Priority filter
    AND (
        @priority_filter::text = 'all' OR @priority_filter::text = '' OR t.priority = @priority_filter::text
    )
    -- Account filter (comma-separated UUIDs) - checks both legacy company_id and task_accounts
    AND (
        @account_ids::text = ''
        OR t.company_id = ANY(string_to_array(@account_ids::text, ',')::uuid[])
        OR EXISTS (
            SELECT 1 FROM task_accounts ta
            WHERE ta.task_id = t.id
            AND ta.company_id = ANY(string_to_array(@account_ids::text, ',')::uuid[])
        )
    )
    -- Search filter (title and description)
    AND (
        @search_query::text = ''
        OR t.action ILIKE '%' || @search_query::text || '%'
        OR t.description ILIKE '%' || @search_query::text || '%'
    )
    -- Assignee filter (special values: '__unassigned__', user UUID)
    AND (
        @assignee_filter::text = ''
        OR (@assignee_filter::text = '__unassigned__' AND t.assignee_id IS NULL AND (t.external_assignee IS NULL OR t.external_assignee = ''))
        OR t.assignee_id::text = @assignee_filter::text
    )
    -- Company filter (special values: '__no_account__', '__my_accounts__', company UUID)
    AND (
        @company_filter::text = ''
        OR (@company_filter::text = '__no_account__' AND t.company_id IS NULL AND NOT EXISTS (SELECT 1 FROM task_accounts ta WHERE ta.task_id = t.id))
        OR (@company_filter::text = '__my_accounts__' AND c.csm_owner_external_id = @user_id::text)
        OR t.company_id::text = @company_filter::text
        OR EXISTS (
            SELECT 1 FROM task_accounts ta
            WHERE ta.task_id = t.id
            AND ta.company_id::text = @company_filter::text
        )
    )
ORDER BY
    CASE WHEN t.status = 'complete' THEN 1 ELSE 0 END,
    CASE WHEN t.due_date IS NULL THEN 1 ELSE 0 END,
    t.due_date ASC,
    t.created_at DESC
LIMIT @row_limit OFFSET @row_offset;

-- name: CountTasksFiltered :one
-- Counts tasks matching the filter criteria
SELECT COUNT(*) AS total
FROM tasks t
LEFT JOIN companies c ON t.company_id = c.id
WHERE t.archived = false
    AND (
        CASE
            WHEN @status_filter::text = 'open' THEN t.status IS DISTINCT FROM 'complete'
            WHEN @status_filter::text = 'in_progress' THEN t.status = 'in_progress'
            WHEN @status_filter::text = 'blocked' THEN t.status = 'blocked'
            WHEN @status_filter::text = 'complete' THEN t.status = 'complete'
            WHEN @status_filter::text = 'overdue' THEN t.status IS DISTINCT FROM 'complete' AND t.due_date < NOW()
            ELSE true
        END
    )
    AND (
        @priority_filter::text = 'all' OR @priority_filter::text = '' OR t.priority = @priority_filter::text
    )
    AND (
        @account_ids::text = ''
        OR t.company_id = ANY(string_to_array(@account_ids::text, ',')::uuid[])
        OR EXISTS (
            SELECT 1 FROM task_accounts ta
            WHERE ta.task_id = t.id
            AND ta.company_id = ANY(string_to_array(@account_ids::text, ',')::uuid[])
        )
    )
    AND (
        @search_query::text = ''
        OR t.action ILIKE '%' || @search_query::text || '%'
        OR t.description ILIKE '%' || @search_query::text || '%'
    )
    -- Assignee filter (special values: '__unassigned__', user UUID)
    AND (
        @assignee_filter::text = ''
        OR (@assignee_filter::text = '__unassigned__' AND t.assignee_id IS NULL AND (t.external_assignee IS NULL OR t.external_assignee = ''))
        OR t.assignee_id::text = @assignee_filter::text
    )
    -- Company filter (special values: '__no_account__', '__my_accounts__', company UUID)
    AND (
        @company_filter::text = ''
        OR (@company_filter::text = '__no_account__' AND t.company_id IS NULL AND NOT EXISTS (SELECT 1 FROM task_accounts ta WHERE ta.task_id = t.id))
        OR (@company_filter::text = '__my_accounts__' AND c.csm_owner_external_id = @user_id::text)
        OR t.company_id::text = @company_filter::text
        OR EXISTS (
            SELECT 1 FROM task_accounts ta
            WHERE ta.task_id = t.id
            AND ta.company_id::text = @company_filter::text
        )
    );

-- name: GetTaskStats :one
-- Gets task stats (overdue, due today, open) for the stats bar
-- Filters by assignee and company to match the main list view
SELECT
    COUNT(*) FILTER (WHERE t.status IS DISTINCT FROM 'complete' AND t.due_date < NOW()) AS overdue,
    COUNT(*) FILTER (WHERE t.status IS DISTINCT FROM 'complete' AND t.due_date::date = CURRENT_DATE) AS due_today,
    COUNT(*) FILTER (WHERE t.status IS DISTINCT FROM 'complete') AS open
FROM tasks t
LEFT JOIN companies c ON t.company_id = c.id
WHERE t.archived = false
    -- Assignee filter (special values: '__unassigned__', user UUID)
    AND (
        @assignee_filter::text = ''
        OR (@assignee_filter::text = '__unassigned__' AND t.assignee_id IS NULL AND (t.external_assignee IS NULL OR t.external_assignee = ''))
        OR t.assignee_id::text = @assignee_filter::text
    )
    -- Company filter (special values: '__no_account__', '__my_accounts__', company UUID)
    AND (
        @company_filter::text = ''
        OR (@company_filter::text = '__no_account__' AND t.company_id IS NULL AND NOT EXISTS (SELECT 1 FROM task_accounts ta WHERE ta.task_id = t.id))
        OR (@company_filter::text = '__my_accounts__' AND c.csm_owner_external_id = @user_id::text)
        OR t.company_id::text = @company_filter::text
        OR EXISTS (
            SELECT 1 FROM task_accounts ta
            WHERE ta.task_id = t.id
            AND ta.company_id::text = @company_filter::text
        )
    );

-- name: GetTasksFilterOptions :one
-- Gets distinct assignees and companies for task filter dropdowns
-- Returns all users who have tasks assigned + all companies that have tasks
SELECT
    -- Assignees: users who have tasks assigned to them
    COALESCE(
        (SELECT json_agg(assignee_row ORDER BY assignee_row->>'name')
         FROM (
             SELECT DISTINCT ON (u.id)
                 jsonb_build_object(
                     'id', u.id::text,
                     'name', COALESCE(u.name, u.first_name || ' ' || u.last_name),
                     'email', u.email
                 ) as assignee_row
             FROM tasks t
             INNER JOIN users u ON t.assignee_id = u.id
             WHERE t.archived = false
                 AND u.is_active = true
         ) sub),
        '[]'::json
    ) AS assignees,
    -- Companies: accounts that have tasks
    COALESCE(
        (SELECT json_agg(company_row ORDER BY company_row->>'name')
         FROM (
             SELECT DISTINCT ON (comp.id)
                 jsonb_build_object(
                     'id', comp.id::text,
                     'name', comp.name
                 ) as company_row
             FROM tasks t
             LEFT JOIN task_accounts ta ON ta.task_id = t.id
             LEFT JOIN companies comp ON comp.id = t.company_id OR comp.id = ta.company_id
             WHERE t.archived = false
                 AND comp.id IS NOT NULL
         ) sub),
        '[]'::json
    ) AS companies;
