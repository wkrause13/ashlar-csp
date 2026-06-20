-- Create dedicated github_issues table for Asana project 1206681874205238
-- Uses JSONB for custom_fields to allow flexible schema for future field additions

CREATE TABLE IF NOT EXISTS github_issues (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    -- Asana identifiers
    asana_gid TEXT NOT NULL UNIQUE,
    asana_project_id TEXT,

    -- Core Asana task fields
    name TEXT NOT NULL,
    notes TEXT,
    completed BOOLEAN DEFAULT FALSE,
    completed_at TIMESTAMPTZ,
    due_on DATE,

    -- Timestamps from Asana
    asana_created_at TIMESTAMPTZ,
    asana_modified_at TIMESTAMPTZ,

    -- Assignee info
    assignee_gid TEXT,
    assignee_name TEXT,

    -- Company linkage (from Customers custom field)
    company_id UUID REFERENCES companies(id),
    company_name TEXT,

    -- Tags stored as array
    tags TEXT[],

    -- Custom fields stored as JSONB for flexibility
    -- Structure: {"field_name": {"gid": "...", "type": "...", "value": ...}, ...}
    custom_fields JSONB DEFAULT '{}',

    -- Full raw Asana response for debugging/audit
    raw JSONB,

    -- Local timestamps
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- Indexes for common queries
CREATE INDEX IF NOT EXISTS idx_github_issues_company_id ON github_issues(company_id);
CREATE INDEX IF NOT EXISTS idx_github_issues_completed ON github_issues(completed);
CREATE INDEX IF NOT EXISTS idx_github_issues_asana_modified_at ON github_issues(asana_modified_at);
CREATE INDEX IF NOT EXISTS idx_github_issues_due_on ON github_issues(due_on);

-- GIN index for efficient JSONB custom_fields queries
CREATE INDEX IF NOT EXISTS idx_github_issues_custom_fields ON github_issues USING GIN (custom_fields);

-- Trigger to auto-update updated_at
CREATE TRIGGER update_github_issues_updated_at
    BEFORE UPDATE ON github_issues
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Migrate existing github issues from tasks table
INSERT INTO github_issues (
    asana_gid,
    name,
    notes,
    completed,
    completed_at,
    due_on,
    asana_created_at,
    asana_modified_at,
    assignee_name,
    company_id,
    tags,
    raw,
    created_at,
    updated_at
)
SELECT
    asana_gid,
    COALESCE(action, ''),
    description,
    COALESCE(status = 'completed', false),
    date_done,
    due_date::date,
    asana_created_date,
    asana_last_modified,
    owner_source_id,
    company_id,
    tags,
    raw,
    created_at,
    updated_at
FROM tasks
WHERE github_issue = TRUE AND asana_gid IS NOT NULL
ON CONFLICT (asana_gid) DO NOTHING;

-- Remove github issues from tasks table after migration
DELETE FROM tasks WHERE github_issue = TRUE;

-- Drop the github_issue column from tasks table (no longer needed)
ALTER TABLE tasks DROP COLUMN IF EXISTS github_issue;
