-- name: ListPendingSuggestionsByCompany :many
SELECT s.*,
    u.name as reviewed_by_name
FROM environment_suggestions s
LEFT JOIN users u ON s.reviewed_by_user_id = u.id
WHERE s.company_id = $1
AND s.status = 'pending'
ORDER BY s.confidence DESC, s.created_at DESC;

-- name: CountPendingSuggestionsByCompany :one
SELECT COUNT(*) FROM environment_suggestions
WHERE company_id = $1 AND status = 'pending';

-- name: GetSuggestion :one
SELECT s.*,
    u.name as reviewed_by_name
FROM environment_suggestions s
LEFT JOIN users u ON s.reviewed_by_user_id = u.id
WHERE s.id = $1;

-- name: CreateSuggestion :one
INSERT INTO environment_suggestions (company_id, suggestion_type, target_id, proposed_data, reasoning, source_type, source_id, confidence)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ApproveSuggestion :one
UPDATE environment_suggestions SET
    status = 'approved',
    reviewed_by_user_id = $2,
    reviewed_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DismissSuggestion :one
UPDATE environment_suggestions SET
    status = 'dismissed',
    dismissed_reason = $3,
    reviewed_by_user_id = $2,
    reviewed_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DismissCompetingSuggestions :exec
UPDATE environment_suggestions SET
    status = 'dismissed',
    dismissed_reason = 'auto-dismissed: competing suggestion approved',
    reviewed_by_user_id = $3,
    reviewed_at = NOW()
WHERE target_id = $1
AND status = 'pending'
AND id != $2;

-- name: CheckDuplicateSuggestion :one
SELECT id, confidence FROM environment_suggestions
WHERE company_id = $1
AND suggestion_type = $2
AND target_id = $3
AND status = 'pending'
AND proposed_data @> $4
LIMIT 1;

-- name: GetSuggestionCompanyID :one
SELECT company_id FROM environment_suggestions WHERE id = $1;

-- name: GetSweepStatus :one
SELECT * FROM environment_sweep_status WHERE company_id = $1;

-- name: UpsertSweepStatus :exec
INSERT INTO environment_sweep_status (company_id, last_sweep_at, status, suggestions_generated, updated_at)
VALUES ($1, $2, $3, $4, NOW())
ON CONFLICT (company_id)
DO UPDATE SET
    last_sweep_at = EXCLUDED.last_sweep_at,
    status = EXCLUDED.status,
    suggestions_generated = EXCLUDED.suggestions_generated,
    error_message = NULL,
    updated_at = NOW();

-- name: UpsertSweepStatusError :exec
INSERT INTO environment_sweep_status (company_id, status, error_message, updated_at)
VALUES ($1, 'failed', $2, NOW())
ON CONFLICT (company_id)
DO UPDATE SET
    status = 'failed',
    error_message = EXCLUDED.error_message,
    updated_at = NOW();

-- name: ListAccountsDueForSweep :many
SELECT c.id as company_id, c.name as company_name
FROM companies c
LEFT JOIN environment_sweep_status ess ON c.id = ess.company_id
WHERE LOWER(TRIM(COALESCE(c.raw->>'Type', ''))) = 'customer'
AND c.lifecycle_phase NOT IN ('churned', 'inactive')
AND (ess.last_sweep_at IS NULL OR ess.last_sweep_at < NOW() - ($1::int || ' days')::interval)
ORDER BY ess.last_sweep_at ASC NULLS FIRST
LIMIT $2;
