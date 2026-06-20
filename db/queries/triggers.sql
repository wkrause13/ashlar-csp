-- db/queries/triggers.sql
-- Trigger CRUD operations (redesigned for SQL-first evaluation)

-- name: GetTriggerByID :one
SELECT * FROM triggers WHERE id = $1;

-- name: ListTriggers :many
SELECT * FROM triggers ORDER BY created_at DESC LIMIT $1 OFFSET $2;

-- name: ListTriggersByUser :many
SELECT * FROM triggers
WHERE created_by_user_id = $1 OR scope IN ('team', 'organization')
ORDER BY created_at DESC LIMIT $2 OFFSET $3;

-- name: ListTriggersReadyForEvaluation :many
SELECT * FROM triggers
WHERE is_enabled = TRUE
  AND status = 'active'
  AND (last_evaluated_at IS NULL
       OR last_evaluated_at <= NOW() - (schedule_interval_minutes || ' minutes')::INTERVAL)
ORDER BY last_evaluated_at ASC NULLS FIRST
LIMIT 100;

-- name: CountTriggers :one
SELECT COUNT(*) FROM triggers;

-- name: CountTriggersByUser :one
SELECT COUNT(*) FROM triggers
WHERE created_by_user_id = $1 OR scope IN ('team', 'organization');

-- name: CountRecentExecutions :one
SELECT COUNT(*) FROM trigger_executions
WHERE trigger_id = $1 AND executed_at > NOW() - INTERVAL '1 hour';

-- name: CreateTrigger :one
INSERT INTO triggers (
    name, description, created_by_user_id, scope, entity_type,
    cooldown_hours, schedule_interval_minutes, max_fires_per_hour,
    is_enabled, status
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: UpdateTrigger :one
UPDATE triggers
SET name = $2, description = $3, scope = $4, entity_type = $5,
    cooldown_hours = $6, schedule_interval_minutes = $7,
    max_fires_per_hour = $8, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateTriggerStatus :one
UPDATE triggers
SET status = $2, status_message = $3, updated_at = NOW()
WHERE id = $1 RETURNING *;

-- name: EnableTrigger :one
UPDATE triggers
SET is_enabled = TRUE, status = 'active', status_message = NULL, updated_at = NOW()
WHERE id = $1 RETURNING *;

-- name: DisableTrigger :one
UPDATE triggers
SET is_enabled = FALSE, status = 'disabled', updated_at = NOW()
WHERE id = $1 RETURNING *;

-- name: UpdateTriggerLastEvaluated :exec
UPDATE triggers SET last_evaluated_at = NOW() WHERE id = $1;

-- name: UpdateTriggerLastFired :exec
UPDATE triggers SET last_fired_at = NOW() WHERE id = $1;

-- name: DeleteTrigger :exec
DELETE FROM triggers WHERE id = $1;

-- Trigger condition operations

-- name: GetConditionsByTriggerID :many
SELECT * FROM trigger_conditions
WHERE trigger_id = $1
ORDER BY parent_condition_id NULLS FIRST, position;

-- name: GetRootConditionByTriggerID :one
SELECT * FROM trigger_conditions
WHERE trigger_id = $1 AND parent_condition_id IS NULL LIMIT 1;

-- name: CreateTriggerCondition :one
INSERT INTO trigger_conditions (
    trigger_id, parent_condition_id, position, condition_type, config, sql_fragment, sql_params
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: UpdateConditionSQLFragment :exec
UPDATE trigger_conditions
SET sql_fragment = $2, sql_params = $3, updated_at = NOW()
WHERE id = $1;

-- name: DeleteConditionsByTriggerID :exec
DELETE FROM trigger_conditions WHERE trigger_id = $1;

-- Trigger action operations

-- name: GetActionsByTriggerID :many
SELECT * FROM trigger_actions WHERE trigger_id = $1 ORDER BY position;

-- name: GetActionByID :one
SELECT * FROM trigger_actions WHERE id = $1;

-- name: CreateTriggerAction :one
INSERT INTO trigger_actions (
    trigger_id, position, action_type, config, slack_webhook_id
)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: DeleteActionsByTriggerID :exec
DELETE FROM trigger_actions WHERE trigger_id = $1;

-- Trigger entity state operations

-- name: GetEntityState :one
SELECT * FROM trigger_entity_state
WHERE trigger_id = $1 AND entity_id = $2;

-- name: UpsertEntityState :exec
INSERT INTO trigger_entity_state (trigger_id, entity_id, conditions_matched, state_changed_at, last_evaluated_at)
VALUES ($1, $2, $3, NOW(), NOW())
ON CONFLICT (trigger_id, entity_id) DO UPDATE
SET conditions_matched = $3,
    state_changed_at = CASE WHEN trigger_entity_state.conditions_matched != $3 THEN NOW() ELSE trigger_entity_state.state_changed_at END,
    last_evaluated_at = NOW();

-- name: ListMatchedEntityIDs :many
SELECT entity_id FROM trigger_entity_state
WHERE trigger_id = $1 AND conditions_matched = TRUE;

-- name: ResetUnmatchedEntities :exec
UPDATE trigger_entity_state
SET conditions_matched = FALSE, state_changed_at = NOW(), last_evaluated_at = NOW()
WHERE trigger_id = $1
  AND entity_id NOT IN (SELECT unnest($2::uuid[]));

-- name: DeleteEntityStateByTrigger :exec
DELETE FROM trigger_entity_state WHERE trigger_id = $1;

-- Action retry operations

-- name: CreateActionRetry :one
INSERT INTO action_retries (
    trigger_id, action_id, entity_type, entity_id, entity_snapshot,
    attempt_count, max_attempts, next_retry_at, last_error, original_execution_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: ListPendingRetries :many
SELECT * FROM action_retries
WHERE next_retry_at <= $1 AND attempt_count < max_attempts
ORDER BY next_retry_at ASC LIMIT 50;

-- name: UpdateRetryForNextAttempt :exec
UPDATE action_retries
SET attempt_count = $2, next_retry_at = $3, last_error = $4
WHERE id = $1;

-- name: MarkRetryFailed :exec
UPDATE action_retries
SET attempt_count = max_attempts, last_error = 'max attempts exceeded'
WHERE id = $1;

-- name: DeleteRetry :exec
DELETE FROM action_retries WHERE id = $1;

-- name: DeleteRetriesByTrigger :exec
DELETE FROM action_retries WHERE trigger_id = $1;

-- Trigger execution operations

-- name: GetExecutionByID :one
SELECT * FROM trigger_executions WHERE id = $1;

-- name: ListExecutionsByTriggerID :many
SELECT * FROM trigger_executions
WHERE trigger_id = $1 ORDER BY executed_at DESC LIMIT $2 OFFSET $3;

-- name: ListAllExecutions :many
SELECT * FROM trigger_executions ORDER BY executed_at DESC LIMIT $1 OFFSET $2;

-- name: CountExecutionsByTriggerID :one
SELECT COUNT(*) FROM trigger_executions WHERE trigger_id = $1;

-- name: CountAllExecutions :one
SELECT COUNT(*) FROM trigger_executions;

-- name: CreateTriggerExecution :one
INSERT INTO trigger_executions (
    trigger_id, entity_type, entity_id, entity_snapshot,
    status, action_results, error_message, chain_depth, parent_execution_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;
