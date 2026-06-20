-- Durable inbox for Zendesk webhook deliveries. Every payload is persisted
-- before processing so we can replay, audit, and dedupe across delivery
-- retries. Processing is async; status transitions from 'received' to
-- 'processed' or 'failed' with the error captured.
CREATE TABLE zendesk_webhook_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id text NOT NULL UNIQUE,           -- Zendesk's top-level event id
    event_type text NOT NULL,                -- e.g. "zen:event-type:ticket.comment_added"
    zendesk_ticket_id text,                  -- denormalized for fast lookup (nullable: some events have no ticket id)
    payload jsonb NOT NULL,                  -- full raw payload (post-signature-verify)
    signature text NOT NULL,                 -- the X-Zendesk-Webhook-Signature we received
    received_at timestamptz NOT NULL DEFAULT now(),
    processed_at timestamptz,                -- NULL = not yet processed
    status text NOT NULL DEFAULT 'received', -- received | processed | failed | ignored
    error text,                              -- set when status = 'failed'
    attempts int NOT NULL DEFAULT 0
);

CREATE INDEX idx_zendesk_webhook_events_status_received
    ON zendesk_webhook_events (status, received_at)
    WHERE status IN ('received', 'failed');

CREATE INDEX idx_zendesk_webhook_events_ticket
    ON zendesk_webhook_events (zendesk_ticket_id)
    WHERE zendesk_ticket_id IS NOT NULL;

CREATE INDEX idx_zendesk_webhook_events_received_at
    ON zendesk_webhook_events (received_at DESC);
