ALTER TABLE account_teams
    ADD COLUMN last_reviewed_at TIMESTAMPTZ,
    ADD COLUMN archived_at      TIMESTAMPTZ;

CREATE INDEX idx_account_teams_company_active
    ON account_teams(company_id) WHERE archived_at IS NULL;
