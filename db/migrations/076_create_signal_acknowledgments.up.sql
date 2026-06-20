CREATE TABLE signal_acknowledgments (
    signal_type TEXT NOT NULL CHECK (signal_type IN ('churn_interaction', 'escalation', 'support_ticket')),
    signal_id   TEXT NOT NULL,
    user_id     UUID NOT NULL REFERENCES users(id),
    acked_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (signal_type, signal_id)
);

COMMENT ON TABLE signal_acknowledgments IS 'Team-wide digest acknowledgments: one row hides the signal for everyone; user_id/acked_at provide attribution.';
