-- name: RecordHermesEscalation :one
-- Inserts a new escalation raised by the Hermes agent. The verdict columns
-- are intentionally left NULL; humans (or a later agent run) fill them via
-- SetHermesEscalationVerdict.
INSERT INTO hermes_escalations (
    id,
    briefing_type,
    briefing_date,
    signal_type,
    signal_payload,
    account_id,
    account_name,
    owning_csm,
    tier1_model,
    tier2_model,
    tier2_summary
) VALUES (
    @id,
    @briefing_type,
    @briefing_date,
    @signal_type,
    @signal_payload,
    @account_id,
    @account_name,
    @owning_csm,
    @tier1_model,
    @tier2_model,
    @tier2_summary
)
RETURNING id, briefing_type, briefing_date, signal_type, signal_payload,
    account_id, account_name, owning_csm, tier1_model, tier2_model,
    tier2_summary, escalated_at, verdict, verdict_comment, verdict_at;

-- name: SetHermesEscalationVerdict :one
-- Stamps a human / agent verdict onto an existing escalation. Returns the
-- updated row; if no row matches @id the handler should surface a not-found
-- error to the caller.
UPDATE hermes_escalations
SET verdict = @verdict,
    verdict_comment = @verdict_comment,
    verdict_at = NOW()
WHERE id = @id
RETURNING id, briefing_type, briefing_date, signal_type, signal_payload,
    account_id, account_name, owning_csm, tier1_model, tier2_model,
    tier2_summary, escalated_at, verdict, verdict_comment, verdict_at;

-- name: FindRecentDuplicateEscalation :one
-- Server-side dedup probe for record_escalation. Returns the most recent
-- hermes_escalations row matching (account_id, signal_type) that either:
--   (a) has no verdict yet AND was escalated within @dedup_within_seconds, OR
--   (b) was already marked false_positive within the last 14 days
-- so the caller can suppress the duplicate insert and return the prior row.
-- Callers MUST skip this probe when account_id could not be resolved
-- (NULL account_id never participates in dedup).
SELECT id, briefing_type, briefing_date, signal_type, signal_payload,
       account_id, account_name, owning_csm, tier1_model, tier2_model,
       tier2_summary, escalated_at, verdict, verdict_comment, verdict_at
FROM hermes_escalations
WHERE account_id = @account_id
  AND account_id IS NOT NULL
  AND signal_type = @signal_type
  AND (
        (verdict IS NULL AND escalated_at >= NOW() - (interval '1 second' * @dedup_within_seconds::int))
     OR (verdict = 'false_positive' AND verdict_at >= NOW() - interval '14 days')
      )
ORDER BY escalated_at DESC
LIMIT 1;

-- name: ListRecentHermesEscalations :many
-- Returns escalations from the trailing @days window, newest first. When
-- @with_verdict_only is true only rows with a non-null verdict are returned,
-- which is the calibration view Hermes uses to learn from past calls.
SELECT id, briefing_type, briefing_date, signal_type, signal_payload,
       account_id, account_name, owning_csm, tier1_model, tier2_model,
       tier2_summary, escalated_at, verdict, verdict_comment, verdict_at
FROM hermes_escalations
WHERE escalated_at >= NOW() - (interval '1 day' * @days::int)
  AND (NOT @with_verdict_only::bool OR verdict IS NOT NULL)
ORDER BY escalated_at DESC
LIMIT @lim::int;
