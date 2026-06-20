-- name: ListTeamsByCompany :many
SELECT t.*,
    u.name as updated_by_name
FROM account_teams t
LEFT JOIN users u ON t.updated_by_user_id = u.id
WHERE t.company_id = $1 AND t.archived_at IS NULL
ORDER BY t.name;

-- name: GetTeam :one
SELECT t.*,
    u.name as updated_by_name
FROM account_teams t
LEFT JOIN users u ON t.updated_by_user_id = u.id
WHERE t.id = $1;

-- name: ArchiveTeam :exec
UPDATE account_teams
SET archived_at = NOW(),
    updated_by_user_id = $2,
    updated_at = NOW()
WHERE id = $1 AND archived_at IS NULL;

-- name: MarkTeamReviewed :exec
UPDATE account_teams
SET last_reviewed_at = NOW(),
    updated_by_user_id = $2,
    updated_at = NOW()
WHERE id = $1 AND archived_at IS NULL;

-- name: CreateTeam :one
INSERT INTO account_teams (company_id, name, function, description, updated_by_user_id)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateTeam :one
UPDATE account_teams SET
    name = COALESCE(sqlc.narg('name'), name),
    function = COALESCE(sqlc.narg('function'), function),
    description = COALESCE(sqlc.narg('description'), description),
    updated_by_user_id = $2,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteTeam :exec
DELETE FROM account_teams WHERE id = $1;

-- name: ListTeamMembers :many
SELECT atm.role,
    c.id as contact_id,
    c.first_name,
    c.last_name,
    c.email,
    c.title
FROM account_team_members atm
JOIN end_users c ON atm.contact_id = c.id
WHERE atm.team_id = $1
ORDER BY
    CASE WHEN atm.role = 'lead' THEN 0 ELSE 1 END,
    c.first_name, c.last_name;

-- name: AddTeamMember :exec
INSERT INTO account_team_members (team_id, contact_id, role)
VALUES ($1, $2, $3)
ON CONFLICT (team_id, contact_id) DO UPDATE SET role = EXCLUDED.role;

-- name: RemoveTeamMember :exec
DELETE FROM account_team_members WHERE team_id = $1 AND contact_id = $2;

-- name: ListTeamEnvironments :many
SELECT ate.relationship,
    ae.id as environment_id,
    ae.name as environment_name
FROM account_team_environments ate
JOIN account_environments ae ON ate.environment_id = ae.id
WHERE ate.team_id = $1
ORDER BY ae.name;

-- name: LinkTeamEnvironment :exec
INSERT INTO account_team_environments (team_id, environment_id, relationship)
VALUES ($1, $2, $3)
ON CONFLICT (team_id, environment_id) DO UPDATE SET relationship = EXCLUDED.relationship;

-- name: UnlinkTeamEnvironment :exec
DELETE FROM account_team_environments WHERE team_id = $1 AND environment_id = $2;

-- name: GetTeamCompanyID :one
SELECT company_id FROM account_teams WHERE id = $1;

-- name: ListTeamsByEnvironment :many
SELECT t.id, t.name, t.function, ate.relationship
FROM account_teams t
JOIN account_team_environments ate ON t.id = ate.team_id
WHERE ate.environment_id = $1
ORDER BY t.name;

-- name: MarkTeamReviewedByCompany :exec
-- Sets last_reviewed_at = NOW() on all (non-archived) teams for a company.
UPDATE account_teams
SET last_reviewed_at = NOW(),
    updated_by_user_id = $2,
    updated_at = NOW()
WHERE company_id = $1 AND archived_at IS NULL;

-- name: SelectMineableAccounts :many
-- Returns customer accounts in mining scope. Either:
--   - explicitly named via @ids, OR
--   - paying customers (active Closed Won opportunity) whose ARR meets @min_arr
--     and whose teams' newest last_reviewed_at is older than @stale_days
--     (or null, i.e. never reviewed).
-- Returns at most one row per company. last_reviewed_at is the MAX across the
-- company's teams.
SELECT c.id, c.name,
       MAX(t.last_reviewed_at)::timestamptz AS last_reviewed_at,
       COALESCE(o.total_arr, 0)::numeric AS arr
FROM companies c
LEFT JOIN account_teams t
    ON t.company_id = c.id AND t.archived_at IS NULL
LEFT JOIN (
    SELECT company_id, SUM(arr)::numeric AS total_arr
    FROM opportunities
    WHERE stage_name = 'Closed Won'
      AND term_start_date <= CURRENT_DATE
      AND term_end_date   >= CURRENT_DATE
    GROUP BY company_id
) o ON o.company_id = c.id
WHERE c.deleted_at IS NULL
  AND (
      -- explicit id list takes precedence over scope filters
      (cardinality(coalesce(@ids::uuid[], '{}'::uuid[])) > 0
        AND c.id = ANY(@ids::uuid[]))
      OR
      (cardinality(coalesce(@ids::uuid[], '{}'::uuid[])) = 0
        AND LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
        AND COALESCE(o.total_arr, 0) >= COALESCE(sqlc.narg('min_arr')::numeric, 0))
  )
GROUP BY c.id, c.name, o.total_arr
HAVING (
    cardinality(coalesce(@ids::uuid[], '{}'::uuid[])) > 0
    OR MAX(t.last_reviewed_at) IS NULL
    OR MAX(t.last_reviewed_at) < (NOW() - (COALESCE(sqlc.narg('stale_days')::int, 90) || ' days')::interval)
)
ORDER BY arr DESC;
