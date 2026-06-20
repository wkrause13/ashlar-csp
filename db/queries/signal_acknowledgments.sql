-- name: AcknowledgeSignal :execrows
-- Re-acknowledging advances acked_at to NOW(). This matters for tickets: a
-- ticket re-surfaces once its zendesk_updated_at passes its acked_at, and the
-- only way to clear it again is to move acked_at past that new activity. With
-- DO NOTHING a re-surfaced ticket could never be dismissed (acked_at stayed
-- stale, so it bounced straight back). The latest acknowledger wins attribution.
INSERT INTO signal_acknowledgments (signal_type, signal_id, user_id, disposition)
VALUES ($1, $2, $3, 'acknowledged')
ON CONFLICT (signal_type, signal_id)
DO UPDATE SET acked_at = NOW(),
              user_id = EXCLUDED.user_id,
              disposition = 'acknowledged';

-- name: DismissSignal :exec
-- Permanent dismissal ("not applicable"). Unlike AcknowledgeSignal this upserts,
-- so a ticket that was merely acknowledged can be escalated to a dismissal; the
-- dismisser becomes the attributed user.
INSERT INTO signal_acknowledgments (signal_type, signal_id, user_id, disposition)
VALUES ($1, $2, $3, 'not_applicable')
ON CONFLICT (signal_type, signal_id)
DO UPDATE SET disposition = 'not_applicable',
              user_id = EXCLUDED.user_id,
              acked_at = NOW();

-- name: UnacknowledgeSignal :exec
DELETE FROM signal_acknowledgments
WHERE signal_type = $1 AND signal_id = $2;

-- name: ListSignalAcknowledgments :many
SELECT sa.signal_type, sa.signal_id, sa.acked_at, sa.disposition,
       COALESCE(u.name, u.email) AS user_name
FROM signal_acknowledgments sa
JOIN users u ON u.id = sa.user_id;
