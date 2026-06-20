CREATE TABLE investigations (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id             UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    initiated_by           UUID REFERENCES users(id) ON DELETE SET NULL,
    source_type            TEXT,
    source_id              TEXT,
    product                TEXT NOT NULL,
    product_version        TEXT,
    description            TEXT NOT NULL,
    mode                   TEXT NOT NULL CHECK (mode IN ('direct_answer', 'reproduction', 'implementation_plan', 'clarification')),
    status                 TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'completed', 'failed')),
    playbook_id            TEXT,
    job_id                 TEXT,
    conclusion             TEXT CHECK (conclusion IS NULL OR conclusion IN ('reproduced', 'not_reproduced', 'answered', 'needs_info', 'error')),
    summary                TEXT,
    resolution             TEXT,
    bundle_url             TEXT,
    environment_expires_at TIMESTAMPTZ,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_investigations_account ON investigations(account_id);
CREATE INDEX idx_investigations_status ON investigations(status) WHERE status IN ('pending', 'running');
CREATE INDEX idx_investigations_job ON investigations(job_id) WHERE job_id IS NOT NULL;

CREATE TABLE investigation_logs (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    investigation_id UUID NOT NULL REFERENCES investigations(id) ON DELETE CASCADE,
    step_number      INT NOT NULL,
    command          TEXT NOT NULL,
    output           TEXT,
    status           TEXT NOT NULL CHECK (status IN ('success', 'error', 'skipped')),
    executed_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_investigation_logs_investigation ON investigation_logs(investigation_id);
