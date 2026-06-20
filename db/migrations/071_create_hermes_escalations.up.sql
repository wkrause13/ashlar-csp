-- Durable log of escalations raised by the Hermes CSM-VP agent during daily
-- ticket triage and weekly cadence briefings. Each row records the triggering
-- signal, the Tier-1 / Tier-2 models that produced the escalation, and an
-- optional human verdict captured after-the-fact for calibration. Used by the
-- Hermes agent to learn from its own past escalations (recall accuracy /
-- timing) over time.
CREATE TABLE hermes_escalations (
    id              text PRIMARY KEY,           -- short tag, e.g. "250518a"
    briefing_type   text NOT NULL,              -- daily-ticket-triage | weekly-cadence-brief
    briefing_date   date NOT NULL,
    signal_type     text NOT NULL,              -- churn_risk | negative_sentiment | dormant | renewal_at_risk
    signal_payload  jsonb NOT NULL,
    account_id      uuid REFERENCES companies(id),
    account_name    text NOT NULL,
    owning_csm      text,
    tier1_model     text NOT NULL,
    tier2_model     text,
    tier2_summary   text,
    escalated_at    timestamptz NOT NULL DEFAULT now(),
    verdict         text,                       -- valid | false_positive | useful | mistimed | (null=pending)
    verdict_comment text,
    verdict_at      timestamptz,
    CONSTRAINT hermes_escalations_verdict_chk
      CHECK (verdict IS NULL OR verdict IN ('valid','false_positive','useful','mistimed'))
);

CREATE INDEX hermes_escalations_escalated_at_idx
    ON hermes_escalations(escalated_at DESC);

CREATE INDEX hermes_escalations_signal_type_verdict_idx
    ON hermes_escalations(signal_type, verdict);
