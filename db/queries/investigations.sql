-- name: CreateInvestigation :one
INSERT INTO investigations (
    account_id, initiated_by, source_type, source_id,
    product, product_version, description, mode, status
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetInvestigationByID :one
SELECT * FROM investigations WHERE id = $1;

-- name: GetInvestigationByJobID :one
SELECT * FROM investigations WHERE job_id = $1;

-- name: ListInvestigationsByAccount :many
SELECT * FROM investigations
WHERE account_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: UpdateInvestigationStatus :exec
UPDATE investigations
SET status = $2, updated_at = now()
WHERE id = $1;

-- name: UpdateInvestigationResults :exec
UPDATE investigations
SET status = $2, conclusion = $3, summary = $4, resolution = $5,
    bundle_url = $6, environment_expires_at = $7, job_id = $8, updated_at = now()
WHERE id = $1;

-- name: UpdateInvestigationEnvironmentExpiry :exec
UPDATE investigations
SET environment_expires_at = $2, updated_at = now()
WHERE id = $1;

-- name: CreateInvestigationLog :one
INSERT INTO investigation_logs (investigation_id, step_number, command, output, status)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: ListInvestigationLogs :many
SELECT * FROM investigation_logs
WHERE investigation_id = $1
ORDER BY step_number ASC;
