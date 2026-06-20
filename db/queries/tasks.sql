-- name: GetTaskBySourceID :one
SELECT * FROM tasks
WHERE source = $1 AND source_id = $2
LIMIT 1;

-- name: GetTaskByID :one
SELECT * FROM tasks
WHERE id = $1
LIMIT 1;

-- name: ListTasks :many
SELECT * FROM tasks
ORDER BY due_date DESC NULLS LAST
LIMIT $1 OFFSET $2;

-- name: ListTasksByCompany :many
SELECT * FROM tasks
WHERE company_id = $1
ORDER BY due_date DESC NULLS LAST;

-- name: UpsertTask :one
INSERT INTO tasks (
    source, source_id, asana_last_modified, raw,
    company_id, company_source_id,
    asana_created_date, description, owner_source_id, action,
    status, type, archived, due_date, task_or_event, date_done
)
VALUES (
    $1, $2, $3, $4,
    $5, $6,
    $7, $8, $9, $10,
    $11, $12, $13, $14, $15, $16
)
ON CONFLICT (source, source_id)
DO UPDATE SET
    asana_last_modified = EXCLUDED.asana_last_modified,
    raw = EXCLUDED.raw,
    company_id = EXCLUDED.company_id,
    company_source_id = EXCLUDED.company_source_id,
    asana_created_date = EXCLUDED.asana_created_date,
    description = EXCLUDED.description,
    owner_source_id = EXCLUDED.owner_source_id,
    action = EXCLUDED.action,
    status = EXCLUDED.status,
    type = EXCLUDED.type,
    archived = EXCLUDED.archived,
    due_date = EXCLUDED.due_date,
    task_or_event = EXCLUDED.task_or_event,
    date_done = EXCLUDED.date_done
RETURNING *;

-- name: LinkTaskToCompany :exec
UPDATE tasks
SET company_id = $1
WHERE company_source_id = $2 AND company_id IS NULL;

-- name: CountTasks :one
SELECT COUNT(*) FROM tasks;

-- name: GetTaskByAsanaGID :one
SELECT * FROM tasks
WHERE asana_gid = $1
LIMIT 1;

-- name: GetTasksWithLocalChanges :many
SELECT * FROM tasks
WHERE local_last_modified IS NOT NULL
ORDER BY local_last_modified ASC;

-- name: ClearTaskLocalLastModified :exec
UPDATE tasks
SET local_last_modified = NULL
WHERE id = $1;

-- name: UpsertTaskFromAsana :one
INSERT INTO tasks (
    source, source_id, asana_gid, asana_last_modified, raw,
    company_id, company_source_id,
    asana_created_date, description, owner_source_id, action,
    status, type, archived, due_date, task_or_event, date_done,
    priority, tags, external_assignee
)
VALUES (
    'asana', $1, $1, $2, $3,
    $4, $5,
    $6, $7, $8, $9,
    $10, $11, $12, $13, $14, $15,
    $16, $17, $18
)
ON CONFLICT (source, source_id)
DO UPDATE SET
    asana_gid = EXCLUDED.asana_gid,
    asana_last_modified = EXCLUDED.asana_last_modified,
    raw = EXCLUDED.raw,
    company_id = EXCLUDED.company_id,
    company_source_id = EXCLUDED.company_source_id,
    asana_created_date = EXCLUDED.asana_created_date,
    type = EXCLUDED.type,
    archived = EXCLUDED.archived,
    task_or_event = EXCLUDED.task_or_event,
    -- Preserve local tags (like 'gong-ai') if Asana doesn't provide any
    tags = COALESCE(EXCLUDED.tags, tasks.tags),
    -- Preserve locally-modified fields if there are pending local changes (local_last_modified IS NOT NULL).
    -- This prevents the pull phase from overwriting changes the user made before they get pushed to Asana.
    status = CASE WHEN tasks.local_last_modified IS NOT NULL THEN tasks.status ELSE EXCLUDED.status END,
    date_done = CASE WHEN tasks.local_last_modified IS NOT NULL THEN tasks.date_done ELSE EXCLUDED.date_done END,
    priority = CASE WHEN tasks.local_last_modified IS NOT NULL THEN tasks.priority ELSE EXCLUDED.priority END,
    description = CASE WHEN tasks.local_last_modified IS NOT NULL THEN tasks.description ELSE EXCLUDED.description END,
    action = CASE WHEN tasks.local_last_modified IS NOT NULL THEN tasks.action ELSE EXCLUDED.action END,
    due_date = CASE WHEN tasks.local_last_modified IS NOT NULL THEN tasks.due_date ELSE EXCLUDED.due_date END,
    owner_source_id = CASE WHEN tasks.local_last_modified IS NOT NULL THEN tasks.owner_source_id ELSE EXCLUDED.owner_source_id END,
    external_assignee = CASE WHEN tasks.local_last_modified IS NOT NULL THEN tasks.external_assignee ELSE EXCLUDED.external_assignee END
RETURNING *;

-- name: ListCompanyNameToID :many
SELECT id, name FROM companies
WHERE name IS NOT NULL AND name != ''
ORDER BY name;

-- name: GetCompanyByName :one
SELECT * FROM companies
WHERE name = $1
LIMIT 1;

-- name: UpdateTaskStatus :one
UPDATE tasks
SET
    status = $2,
    date_done = CASE WHEN $2 = 'complete' THEN NOW() ELSE NULL END,
    local_last_modified = NOW()
WHERE id = $1
RETURNING *;

-- name: ListTasksByCompanyWithDetails :many
SELECT
    t.id, t.source, t.source_id, t.asana_gid, t.asana_last_modified,
    t.company_id, t.goal_id, t.asana_created_date, t.description, t.owner_source_id, t.action,
    t.status, t.type, t.archived, t.due_date, t.task_or_event, t.date_done,
    t.priority, t.tags, t.external_assignee, t.assignee_id, t.created_at, t.updated_at
FROM tasks t
WHERE t.archived = false
  AND (
      t.company_id = $1
      OR EXISTS (
          SELECT 1
          FROM task_accounts ta
          WHERE ta.task_id = t.id
            AND ta.company_id = $1
      )
  )
ORDER BY
    CASE WHEN t.status = 'complete' THEN 1 ELSE 0 END,
    t.due_date ASC NULLS LAST,
    t.created_at DESC
LIMIT $2 OFFSET $3;

-- name: CreateTask :one
INSERT INTO tasks (
    source, source_id,
    company_id, action, description,
    status, priority, due_date,
    owner_source_id, type, task_or_event,
    archived, local_last_modified
)
VALUES (
    'local', gen_random_uuid()::text,
    $1, $2, $3,
    $4, $5, $6,
    $7, 'task', 'Task',
    false, NOW()
)
RETURNING *;

-- name: UpdateTaskAsanaGID :exec
UPDATE tasks
SET asana_gid = $2, source = 'asana', source_id = $2
WHERE id = $1;

-- name: UpdateTaskPriority :one
UPDATE tasks
SET priority = $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateTaskFields :one
-- Updates multiple task fields at once
-- For assignee_id: empty string = no change, '__clear__' = set to null, uuid string = set to that user
-- For external_assignee: empty string = no change, '__clear__' = set to null, other = set to that value
-- For goal_id: empty string = no change, '__clear__' = set to null, uuid string = set to that goal
UPDATE tasks
SET
    action = COALESCE(NULLIF(sqlc.arg(action)::text, ''), action),
    description = CASE WHEN sqlc.arg(description)::text = '' THEN NULL ELSE COALESCE(NULLIF(sqlc.arg(description)::text, ''), description) END,
    status = COALESCE(NULLIF(sqlc.arg(status)::text, ''), status),
    priority = COALESCE(NULLIF(sqlc.arg(priority)::text, ''), priority),
    due_date = CASE WHEN sqlc.arg(due_date)::text = '' THEN NULL WHEN sqlc.arg(due_date)::text = '__clear__' THEN NULL ELSE COALESCE(sqlc.arg(due_date)::timestamptz, due_date) END,
    date_done = CASE WHEN sqlc.arg(status)::text = 'complete' THEN NOW() ELSE CASE WHEN sqlc.arg(status)::text != '' AND sqlc.arg(status)::text != 'complete' THEN NULL ELSE date_done END END,
    assignee_id = CASE
        WHEN sqlc.arg(assignee_id)::text = '' THEN assignee_id
        WHEN sqlc.arg(assignee_id)::text = '__clear__' THEN NULL
        ELSE sqlc.arg(assignee_id)::uuid
    END,
    external_assignee = CASE
        WHEN sqlc.arg(external_assignee)::text = '' THEN external_assignee
        WHEN sqlc.arg(external_assignee)::text = '__clear__' THEN NULL
        ELSE sqlc.arg(external_assignee)::text
    END,
    goal_id = CASE
        WHEN sqlc.arg(goal_id)::text = '' THEN goal_id
        WHEN sqlc.arg(goal_id)::text = '__clear__' THEN NULL
        ELSE sqlc.arg(goal_id)::uuid
    END,
    local_last_modified = NOW(),
    updated_at = NOW()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteTask :exec
DELETE FROM tasks
WHERE id = $1;

-- name: CreateTaskFromGong :one
-- Creates a task from a Gong call action item
-- Uses 'gong' as source and gong_call_id + index as source_id for deduplication
-- Sets local_last_modified so the task will be synced to Asana
-- Priority and due_date are inferred by the AI during action item extraction
INSERT INTO tasks (
    source, source_id,
    company_id, action, description,
    status, priority, due_date,
    owner_source_id, external_assignee, type, task_or_event,
    archived, tags, local_last_modified
)
VALUES (
    'gong', $1,
    $2, $3, $4,
    'pending', $5, $6,
    $7, $8, 'task', 'Task',
    false, $9, NOW()
)
ON CONFLICT (source, source_id) DO UPDATE SET
    action = EXCLUDED.action,
    description = EXCLUDED.description,
    priority = EXCLUDED.priority,
    due_date = EXCLUDED.due_date,
    owner_source_id = EXCLUDED.owner_source_id,
    external_assignee = EXCLUDED.external_assignee,
    tags = EXCLUDED.tags,
    updated_at = NOW(),
    -- Only set local_last_modified if the task hasn't been synced yet (no asana_gid)
    local_last_modified = CASE WHEN tasks.asana_gid IS NULL THEN NOW() ELSE tasks.local_last_modified END
RETURNING *;

-- name: GetUserByName :one
-- Finds a user by matching their name (case-insensitive)
SELECT * FROM users
WHERE LOWER(name) = LOWER($1)
   OR LOWER(first_name || ' ' || last_name) = LOWER($1)
LIMIT 1;

-- name: ListInternalUserNames :many
-- Lists all active internal users with their names for fuzzy matching
SELECT id, email, name, first_name, last_name
FROM users
WHERE is_active = TRUE
ORDER BY name;

-- name: ListAllTasks :many
-- Lists all tasks (for bulk operations like deletion)
SELECT id, asana_gid
FROM tasks
ORDER BY created_at;

-- name: AddTaskAccount :exec
-- Links a task to an account (company)
INSERT INTO task_accounts (task_id, company_id)
VALUES ($1, $2)
ON CONFLICT (task_id, company_id) DO NOTHING;

-- name: RemoveTaskAccounts :exec
-- Removes all account associations for a task
DELETE FROM task_accounts
WHERE task_id = $1;

-- name: GetTaskAccounts :many
-- Gets all accounts associated with a task
SELECT
    c.id,
    c.name,
    ahs.health_status
FROM task_accounts ta
JOIN companies c ON ta.company_id = c.id
LEFT JOIN account_health_status ahs ON c.id = ahs.company_id
WHERE ta.task_id = $1
ORDER BY c.name;

-- name: ListActiveUsersForAssignment :many
-- Lists all active users for the assignee dropdown
SELECT
    id,
    email,
    COALESCE(name, first_name || ' ' || last_name) AS name,
    first_name,
    last_name
FROM users
WHERE is_active = TRUE
ORDER BY COALESCE(name, first_name || ' ' || last_name);

-- name: CreateTaskWithAssignee :one
-- Creates a new local task with optional assignee_id
INSERT INTO tasks (
    source, source_id,
    company_id, goal_id, action, description,
    status, priority, due_date,
    owner_source_id, assignee_id, external_assignee,
    type, task_or_event,
    archived, local_last_modified
)
VALUES (
    'local', gen_random_uuid()::text,
    $1, $2, $3, $4,
    $5, $6, $7,
    $8, $9, $10,
    'task', 'Task',
    false, NOW()
)
RETURNING *;

-- name: UpdateTaskAssignee :one
-- Updates the assignee for a task
UPDATE tasks
SET
    assignee_id = $2,
    external_assignee = $3,
    local_last_modified = NOW()
WHERE id = $1
RETURNING *;

-- name: ListTasksNeedingAssigneeBackfill :many
-- Lists tasks that have a Gong call link in description but no owner_source_id
SELECT id, action, description
FROM tasks
WHERE description ILIKE '%gong.io/call%'
  AND (owner_source_id IS NULL OR owner_source_id = '')
  AND (assignee_id IS NULL)
  AND archived = false
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountTasksNeedingAssigneeBackfill :one
-- Counts tasks that need assignee backfill
SELECT COUNT(*)::bigint
FROM tasks
WHERE description ILIKE '%gong.io/call%'
  AND (owner_source_id IS NULL OR owner_source_id = '')
  AND (assignee_id IS NULL)
  AND archived = false;

-- name: UpdateTaskOwnerSourceID :exec
-- Updates the owner_source_id for a task
UPDATE tasks
SET
    owner_source_id = $2,
    updated_at = NOW()
WHERE id = $1;

-- name: UpdateTaskAssigneeFromBackfill :exec
-- Updates both owner_source_id and assignee_id for a task during backfill
UPDATE tasks
SET
    owner_source_id = $2,
    assignee_id = $3,
    updated_at = NOW()
WHERE id = $1;

-- name: FindUserByName :one
-- Finds a user by name (case-insensitive match)
SELECT id, name, email
FROM users
WHERE LOWER(name) = LOWER($1)
  AND is_active = true
LIMIT 1;
