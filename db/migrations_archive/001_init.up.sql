-- Enable pgcrypto for UUID generation
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- Sync cursors table for incremental syncing
CREATE TABLE sync_cursors (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    object_name TEXT NOT NULL UNIQUE,
    last_modified_cursor TIMESTAMPTZ NOT NULL DEFAULT '1970-01-01T00:00:00Z',
    last_sync_at TIMESTAMPTZ,
    records_synced BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Companies table (Account in Salesforce)
CREATE TABLE companies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source TEXT NOT NULL DEFAULT 'salesforce',
    source_id TEXT NOT NULL,
    sf_last_modified TIMESTAMPTZ,
    raw JSONB NOT NULL DEFAULT '{}'::jsonb,

    -- Core fields
    name TEXT,
    website TEXT,
    description TEXT,

    -- ICP fields
    icp_fire_label TEXT,
    icp_intent_label TEXT,
    icp_recency NUMERIC,
    icp_engagement_label TEXT,
    propensity_type TEXT,
    churn BOOLEAN DEFAULT FALSE,

    -- Business fields
    business_use_cases TEXT,
    api_services_count NUMERIC,
    avg_throughput_rps NUMERIC,
    peak_throughput_rps NUMERIC,
    cluster_pool_size_cores TEXT,
    cloud_providers TEXT,
    observability_solutions TEXT,
    prod_licenses_purchased NUMERIC,
    prod_licenses_utilized NUMERIC,

    -- Architecture & CS fields
    architecture_notes_profile_link TEXT,
    cs_comments TEXT,
    cs_top_30 BOOLEAN,
    next_cs_meeting_date DATE,
    sync_cadence TEXT,
    cse_owner TEXT,
    region TEXT,
    billing_state TEXT,
    implementation_owner_role TEXT,

    -- Communication fields
    corp_slack_channels TEXT,
    public_slack_channels TEXT,

    -- Product fields
    products_in_production TEXT,
    csa_owner TEXT,
    csm_owner_external_id TEXT,
    owner_email TEXT,
    features_utilized TEXT,
    success_plan_url TEXT,

    -- Reference & asset fields
    logo_usage TEXT,
    reference_assets_status TEXT,
    asset_notes TEXT,
    spiff_pt1_status_date DATE,
    spiff_pt2_status_date DATE,
    last_reference_status_change DATE,

    -- Status fields
    production_status_notes TEXT,
    production_status TEXT,
    lifecycle_phase TEXT,

    -- Territory fields
    territory_name TEXT,
    owner_business_area NUMERIC,
    account_rating TEXT,

    -- Legal fields
    legal_notes TEXT,
    legal_notes_last_updated DATE,

    -- Other
    company_domains TEXT,
    territory_region TEXT,
    geo_area_puddle TEXT,

    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT companies_source_unique UNIQUE (source, source_id)
);

CREATE INDEX idx_companies_source_id ON companies(source, source_id);
CREATE INDEX idx_companies_name ON companies(name);
CREATE INDEX idx_companies_sf_last_modified ON companies(sf_last_modified);

-- End users table (Contact in Salesforce)
CREATE TABLE end_users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source TEXT NOT NULL DEFAULT 'salesforce',
    source_id TEXT NOT NULL,
    sf_last_modified TIMESTAMPTZ,
    raw JSONB NOT NULL DEFAULT '{}'::jsonb,

    -- Parent company link
    company_id UUID REFERENCES companies(id) ON DELETE SET NULL,
    company_source_id TEXT,

    -- Core fields
    first_name TEXT,
    last_name TEXT,
    email TEXT,
    phone TEXT,
    title TEXT,

    -- Location
    mailing_country TEXT,

    -- Status fields
    lead_status TEXT,
    disposition TEXT,

    -- Support contact flags
    gloo_edge_support_contact BOOLEAN DEFAULT FALSE,
    gloo_mesh_support_contact BOOLEAN DEFAULT FALSE,
    fips_support_contact BOOLEAN DEFAULT FALSE,

    -- Other
    not_in_sfdc TEXT,

    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT end_users_source_unique UNIQUE (source, source_id)
);

CREATE INDEX idx_end_users_source_id ON end_users(source, source_id);
CREATE INDEX idx_end_users_company_id ON end_users(company_id);
CREATE INDEX idx_end_users_company_source_id ON end_users(company_source_id);
CREATE INDEX idx_end_users_email ON end_users(email);
CREATE INDEX idx_end_users_sf_last_modified ON end_users(sf_last_modified);

-- Opportunities table
CREATE TABLE opportunities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source TEXT NOT NULL DEFAULT 'salesforce',
    source_id TEXT NOT NULL,
    sf_last_modified TIMESTAMPTZ,
    raw JSONB NOT NULL DEFAULT '{}'::jsonb,

    -- Parent company link
    company_id UUID REFERENCES companies(id) ON DELETE SET NULL,
    company_source_id TEXT,

    -- Core fields
    name TEXT,
    stage_name TEXT,
    arr NUMERIC,
    term_start_date DATE,
    term_end_date DATE,
    close_date DATE,
    term_months NUMERIC,
    owner_source_id TEXT,
    incremental_value NUMERIC,

    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT opportunities_source_unique UNIQUE (source, source_id)
);

CREATE INDEX idx_opportunities_source_id ON opportunities(source, source_id);
CREATE INDEX idx_opportunities_company_id ON opportunities(company_id);
CREATE INDEX idx_opportunities_company_source_id ON opportunities(company_source_id);
CREATE INDEX idx_opportunities_sf_last_modified ON opportunities(sf_last_modified);
CREATE INDEX idx_opportunities_stage_name ON opportunities(stage_name);

-- Assets table
CREATE TABLE assets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source TEXT NOT NULL DEFAULT 'salesforce',
    source_id TEXT NOT NULL,
    sf_last_modified TIMESTAMPTZ,
    raw JSONB NOT NULL DEFAULT '{}'::jsonb,

    -- Parent company link
    company_id UUID REFERENCES companies(id) ON DELETE SET NULL,
    company_source_id TEXT,

    -- Core fields
    family_name TEXT,
    contracted_date DATE,
    production_status TEXT,
    production_mvp_date DATE,
    production_full_scale_date DATE,
    not_for_production BOOLEAN DEFAULT FALSE,
    non_production_days NUMERIC,

    -- API call metrics
    api_call_utilization NUMERIC,
    api_calls_entitled_millions NUMERIC,
    api_calls_utilized_millions NUMERIC,

    -- Cluster metrics
    cluster_utilization NUMERIC,
    clusters_entitled NUMERIC,
    clusters_utilized NUMERIC,
    small_cluster_utilization NUMERIC,
    small_clusters_entitled NUMERIC,
    small_clusters_utilized NUMERIC,

    -- Core metrics
    core_utilization NUMERIC,
    cores_entitled NUMERIC,
    cores_utilized NUMERIC,

    -- Hours metrics
    hours_entitled NUMERIC,
    hours_utilization NUMERIC,
    hours_utilized NUMERIC,

    -- License metrics
    license_utilization NUMERIC,
    licenses_entitled NUMERIC,
    licenses_utilized NUMERIC,

    -- Overall
    overall_utilization NUMERIC,

    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT assets_source_unique UNIQUE (source, source_id)
);

CREATE INDEX idx_assets_source_id ON assets(source, source_id);
CREATE INDEX idx_assets_company_id ON assets(company_id);
CREATE INDEX idx_assets_company_source_id ON assets(company_source_id);
CREATE INDEX idx_assets_sf_last_modified ON assets(sf_last_modified);
CREATE INDEX idx_assets_production_status ON assets(production_status);

-- Tasks table (Next_Step_History__c or Task in Salesforce)
CREATE TABLE tasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source TEXT NOT NULL DEFAULT 'salesforce',
    source_id TEXT NOT NULL,
    sf_last_modified TIMESTAMPTZ,
    raw JSONB NOT NULL DEFAULT '{}'::jsonb,

    -- Parent company link (optional)
    company_id UUID REFERENCES companies(id) ON DELETE SET NULL,
    company_source_id TEXT,

    -- Core fields
    sf_created_date TIMESTAMPTZ,
    description TEXT,
    owner_source_id TEXT,
    action TEXT,
    status TEXT,
    type TEXT,
    archived BOOLEAN DEFAULT FALSE,
    due_date TIMESTAMPTZ,
    task_or_event TEXT,
    date_done TIMESTAMPTZ,

    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT tasks_source_unique UNIQUE (source, source_id)
);

CREATE INDEX idx_tasks_source_id ON tasks(source, source_id);
CREATE INDEX idx_tasks_company_id ON tasks(company_id);
CREATE INDEX idx_tasks_company_source_id ON tasks(company_source_id);
CREATE INDEX idx_tasks_sf_last_modified ON tasks(sf_last_modified);
CREATE INDEX idx_tasks_status ON tasks(status);
CREATE INDEX idx_tasks_due_date ON tasks(due_date);

-- Function to automatically update updated_at timestamp
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ language 'plpgsql';

-- Create triggers for all tables
CREATE TRIGGER update_sync_cursors_updated_at
    BEFORE UPDATE ON sync_cursors
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_companies_updated_at
    BEFORE UPDATE ON companies
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_end_users_updated_at
    BEFORE UPDATE ON end_users
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_opportunities_updated_at
    BEFORE UPDATE ON opportunities
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_assets_updated_at
    BEFORE UPDATE ON assets
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_tasks_updated_at
    BEFORE UPDATE ON tasks
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
