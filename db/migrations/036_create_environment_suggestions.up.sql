CREATE TABLE environment_suggestions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    suggestion_type TEXT NOT NULL,
    target_id UUID,
    proposed_data JSONB NOT NULL,
    reasoning TEXT NOT NULL,
    source_type TEXT,
    source_id UUID,
    confidence REAL NOT NULL DEFAULT 0.5,
    status TEXT NOT NULL DEFAULT 'pending',
    dismissed_reason TEXT,
    reviewed_by_user_id UUID REFERENCES users(id),
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_env_suggestions_company_status ON environment_suggestions(company_id, status);
CREATE INDEX idx_env_suggestions_target ON environment_suggestions(target_id) WHERE target_id IS NOT NULL;

-- Sweep tracking: when was each company last swept
CREATE TABLE environment_sweep_status (
    company_id UUID PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
    last_sweep_at TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'idle',
    suggestions_generated INT NOT NULL DEFAULT 0,
    error_message TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
