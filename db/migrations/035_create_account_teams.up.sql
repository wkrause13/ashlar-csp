-- Account teams
CREATE TABLE account_teams (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    function TEXT,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by_user_id UUID REFERENCES users(id)
);

CREATE INDEX idx_account_teams_company ON account_teams(company_id);

-- Team members junction
CREATE TABLE account_team_members (
    team_id UUID NOT NULL REFERENCES account_teams(id) ON DELETE CASCADE,
    contact_id UUID NOT NULL REFERENCES end_users(id) ON DELETE CASCADE,
    role TEXT,
    PRIMARY KEY (team_id, contact_id)
);

CREATE INDEX idx_account_team_members_contact ON account_team_members(contact_id);

-- Team-environment junction
CREATE TABLE account_team_environments (
    team_id UUID NOT NULL REFERENCES account_teams(id) ON DELETE CASCADE,
    environment_id UUID NOT NULL REFERENCES account_environments(id) ON DELETE CASCADE,
    relationship TEXT NOT NULL DEFAULT 'manages',
    PRIMARY KEY (team_id, environment_id)
);
