-- Field sync direction enum
CREATE TYPE sync_direction AS ENUM (
    'receive',      -- Receive from Salesforce (SF -> Local)
    'send',         -- Send to Salesforce (Local -> SF)
    'bidirectional', -- Both directions (conflict resolution needed)
    'none'          -- Not syncing
);

-- Field mappings table for per-field sync direction configuration
CREATE TABLE field_mappings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    -- Object identification
    object_name TEXT NOT NULL,           -- e.g., 'Account', 'Contact', 'Opportunity'

    -- Field mapping
    sf_field_name TEXT NOT NULL,         -- Salesforce API field name, e.g., 'Name', 'ICP_Fire_Label__c'
    local_field_name TEXT NOT NULL,      -- Local database column name, e.g., 'name', 'icp_fire_label'

    -- Sync configuration
    direction sync_direction NOT NULL DEFAULT 'receive',

    -- Field metadata
    sf_field_type TEXT,                  -- Salesforce field type (string, boolean, double, etc.)
    local_field_type TEXT,               -- PostgreSQL column type
    is_required BOOLEAN DEFAULT FALSE,   -- Whether field is required in SF
    is_updateable BOOLEAN DEFAULT TRUE,  -- Whether field can be updated in SF

    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Each field can only appear once per object
    CONSTRAINT field_mappings_unique UNIQUE (object_name, sf_field_name)
);

CREATE INDEX idx_field_mappings_object ON field_mappings(object_name);
CREATE INDEX idx_field_mappings_direction ON field_mappings(direction);

-- Trigger for updated_at
CREATE TRIGGER update_field_mappings_updated_at
    BEFORE UPDATE ON field_mappings
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Insert default field mappings for Account (companies)
-- All set to 'receive' initially since we only have receive logic implemented
INSERT INTO field_mappings (object_name, sf_field_name, local_field_name, direction) VALUES
    -- Core fields
    ('Account', 'Id', 'source_id', 'receive'),
    ('Account', 'Name', 'name', 'receive'),
    ('Account', 'Website', 'website', 'receive'),
    ('Account', 'Description', 'description', 'receive'),
    ('Account', 'LastModifiedDate', 'sf_last_modified', 'receive'),

    -- ICP fields
    ('Account', 'ICP_Fire_Label__c', 'icp_fire_label', 'receive'),
    ('Account', 'ICP_Intent_Label__c', 'icp_intent_label', 'receive'),
    ('Account', 'ICP_Recency__c', 'icp_recency', 'receive'),
    ('Account', 'ICP_Engagement_Label__c', 'icp_engagement_label', 'receive'),
    ('Account', 'Propensity_Type__c', 'propensity_type', 'receive'),
    ('Account', 'solocs_churn__c', 'churn', 'receive'),

    -- Business fields
    ('Account', 'solocs_Business_Use_Case__c', 'business_use_cases', 'receive'),
    ('Account', 'solocs_APIs_Services__c', 'api_services_count', 'receive'),
    ('Account', 'solocs_Avg_Throughput_RPS__c', 'avg_throughput_rps', 'receive'),
    ('Account', 'solocs_Peak_Throughput_RPS__c', 'peak_throughput_rps', 'receive'),
    ('Account', 'solocs_Size_of_Cluster_Pool__c', 'cluster_pool_size_cores', 'receive'),
    ('Account', 'solocs_Cloud_Provider__c', 'cloud_providers', 'receive'),
    ('Account', 'solocs_Observability_Solutions__c', 'observability_solutions', 'receive'),
    ('Account', 'Prod_Licenses_Purchased__c', 'prod_licenses_purchased', 'receive'),
    ('Account', 'Prod_Licenses_Utilized__c', 'prod_licenses_utilized', 'receive'),

    -- Architecture & CS
    ('Account', 'Architecture_Notes_Profile_Link__c', 'architecture_notes_profile_link', 'receive'),
    ('Account', 'solocs_CS_Comments__c', 'cs_comments', 'receive'),
    ('Account', 'CS_Top_30__c', 'cs_top_30', 'receive'),
    ('Account', 'Next_CS_Meeting_Date__c', 'next_cs_meeting_date', 'receive'),
    ('Account', 'Sync_Cadence__c', 'sync_cadence', 'receive'),
    ('Account', 'CSE_Owner__c', 'cse_owner', 'receive'),
    ('Account', 'Region__c', 'region', 'receive'),
    ('Account', 'BillingState', 'billing_state', 'receive'),
    ('Account', 'Implementation_Owner_Role__c', 'implementation_owner_role', 'receive'),

    -- Communication
    ('Account', 'Corp_Slack_Channels__c', 'corp_slack_channels', 'receive'),
    ('Account', 'Public_Slack_Channels__c', 'public_slack_channels', 'receive'),

    -- Product
    ('Account', 'Products_in_Production__c', 'products_in_production', 'receive'),
    ('Account', 'CSA_Owner__c', 'csa_owner', 'receive'),
    ('Account', 'CSM_Owner_External_ID__c', 'csm_owner_external_id', 'receive'),
    ('Account', 'Owner_Email__c', 'owner_email', 'receive'),
    ('Account', 'Features_Utilized__c', 'features_utilized', 'receive'),
    ('Account', 'Success_Plan_URL__c', 'success_plan_url', 'receive'),

    -- Reference & Asset
    ('Account', 'Logo_Usage__c', 'logo_usage', 'receive'),
    ('Account', 'Reference_Assets_Status__c', 'reference_assets_status', 'receive'),
    ('Account', 'Asset_Notes__c', 'asset_notes', 'receive'),
    ('Account', 'Spiff_Pt1_Status_Date__c', 'spiff_pt1_status_date', 'receive'),
    ('Account', 'Spiff_Pt2_Status_Date__c', 'spiff_pt2_status_date', 'receive'),
    ('Account', 'Last_Reference_Status_Change__c', 'last_reference_status_change', 'receive'),

    -- Status
    ('Account', 'Production_Status_Notes__c', 'production_status_notes', 'receive'),
    ('Account', 'Production_Status__c', 'production_status', 'receive'),
    ('Account', 'Lifecycle_Phase__c', 'lifecycle_phase', 'receive'),

    -- Territory
    ('Account', 'Territory_Name__c', 'territory_name', 'receive'),
    ('Account', 'Owner_Business_Area__c', 'owner_business_area', 'receive'),
    ('Account', 'Rating', 'account_rating', 'receive'),

    -- Legal
    ('Account', 'Legal_Notes__c', 'legal_notes', 'receive'),
    ('Account', 'Legal_Notes_Last_Updated__c', 'legal_notes_last_updated', 'receive'),

    -- Other
    ('Account', 'Company_Domains__c', 'company_domains', 'receive'),
    ('Account', 'Territory_Region__c', 'territory_region', 'receive'),
    ('Account', 'Geo_Area_Puddle__c', 'geo_area_puddle', 'receive');

-- Insert default field mappings for Contact (end_users)
INSERT INTO field_mappings (object_name, sf_field_name, local_field_name, direction) VALUES
    ('Contact', 'Id', 'source_id', 'receive'),
    ('Contact', 'FirstName', 'first_name', 'receive'),
    ('Contact', 'LastName', 'last_name', 'receive'),
    ('Contact', 'Email', 'email', 'receive'),
    ('Contact', 'Phone', 'phone', 'receive'),
    ('Contact', 'Title', 'title', 'receive'),
    ('Contact', 'AccountId', 'company_source_id', 'receive'),
    ('Contact', 'MailingCountry', 'mailing_country', 'receive'),
    ('Contact', 'Lead_Status__c', 'lead_status', 'receive'),
    ('Contact', 'Disposition__c', 'disposition', 'receive'),
    ('Contact', 'Support_Contact__c', 'gloo_edge_support_contact', 'receive'),
    ('Contact', 'Gloo_Mesh_Support_Contact__c', 'gloo_mesh_support_contact', 'receive'),
    ('Contact', 'FIPS_Support_Contact__c', 'fips_support_contact', 'receive'),
    ('Contact', 'Not_in_SFDC__c', 'not_in_sfdc', 'receive'),
    ('Contact', 'LastModifiedDate', 'sf_last_modified', 'receive');

-- Insert default field mappings for Opportunity
INSERT INTO field_mappings (object_name, sf_field_name, local_field_name, direction) VALUES
    ('Opportunity', 'Id', 'source_id', 'receive'),
    ('Opportunity', 'Name', 'name', 'receive'),
    ('Opportunity', 'StageName', 'stage_name', 'receive'),
    ('Opportunity', 'AccountId', 'company_source_id', 'receive'),
    ('Opportunity', 'Average_ARR__c', 'arr', 'receive'),
    ('Opportunity', 'Term_Start_Date__c', 'term_start_date', 'receive'),
    ('Opportunity', 'Term_End_Date__c', 'term_end_date', 'receive'),
    ('Opportunity', 'CloseDate', 'close_date', 'receive'),
    ('Opportunity', 'Term_Months__c', 'term_months', 'receive'),
    ('Opportunity', 'OwnerId', 'owner_source_id', 'receive'),
    ('Opportunity', 'Incremental_Value__c', 'incremental_value', 'receive'),
    ('Opportunity', 'LastModifiedDate', 'sf_last_modified', 'receive');

-- Insert default field mappings for Asset
INSERT INTO field_mappings (object_name, sf_field_name, local_field_name, direction) VALUES
    ('Asset', 'Id', 'source_id', 'receive'),
    ('Asset', 'AccountId', 'company_source_id', 'receive'),
    ('Asset', 'Family_Name__c', 'family_name', 'receive'),
    ('Asset', 'Contracted_Date__c', 'contracted_date', 'receive'),
    ('Asset', 'Production_Status__c', 'production_status', 'receive'),
    ('Asset', 'Production_MVP_Date__c', 'production_mvp_date', 'receive'),
    ('Asset', 'Production_Full_Scale_Date__c', 'production_full_scale_date', 'receive'),
    ('Asset', 'Not_for_Production__c', 'not_for_production', 'receive'),
    ('Asset', 'Non_Production_Days__c', 'non_production_days', 'receive'),
    ('Asset', 'API_Call_Utilization__c', 'api_call_utilization', 'receive'),
    ('Asset', 'API_Calls_Entitled_Millions__c', 'api_calls_entitled_millions', 'receive'),
    ('Asset', 'API_Calls_Utilized_Millions__c', 'api_calls_utilized_millions', 'receive'),
    ('Asset', 'Cluster_Utilization__c', 'cluster_utilization', 'receive'),
    ('Asset', 'Clusters_Entitled__c', 'clusters_entitled', 'receive'),
    ('Asset', 'Clusters_Utilized__c', 'clusters_utilized', 'receive'),
    ('Asset', 'Small_Cluster_Utilization__c', 'small_cluster_utilization', 'receive'),
    ('Asset', 'Small_Clusters_Entitled__c', 'small_clusters_entitled', 'receive'),
    ('Asset', 'Small_Clusters_Utilized__c', 'small_clusters_utilized', 'receive'),
    ('Asset', 'Core_Utilization__c', 'core_utilization', 'receive'),
    ('Asset', 'Cores_Entitled__c', 'cores_entitled', 'receive'),
    ('Asset', 'Cores_Utilized__c', 'cores_utilized', 'receive'),
    ('Asset', 'Hours_Entitled__c', 'hours_entitled', 'receive'),
    ('Asset', 'Hours_Utilization__c', 'hours_utilization', 'receive'),
    ('Asset', 'Hours_Utilized__c', 'hours_utilized', 'receive'),
    ('Asset', 'License_Utilization__c', 'license_utilization', 'receive'),
    ('Asset', 'Licenses_Entitled__c', 'licenses_entitled', 'receive'),
    ('Asset', 'Licenses_Utilized__c', 'licenses_utilized', 'receive'),
    ('Asset', 'Overall_Utilization__c', 'overall_utilization', 'receive'),
    ('Asset', 'LastModifiedDate', 'sf_last_modified', 'receive');

-- Insert default field mappings for Task
INSERT INTO field_mappings (object_name, sf_field_name, local_field_name, direction) VALUES
    ('Task', 'Id', 'source_id', 'receive'),
    ('Task', 'AccountId', 'company_source_id', 'receive'),
    ('Task', 'CreatedDate', 'sf_created_date', 'receive'),
    ('Task', 'Description', 'description', 'receive'),
    ('Task', 'OwnerId', 'owner_source_id', 'receive'),
    ('Task', 'Action__c', 'action', 'receive'),
    ('Task', 'Status', 'status', 'receive'),
    ('Task', 'Type', 'type', 'receive'),
    ('Task', 'Archived__c', 'archived', 'receive'),
    ('Task', 'ActivityDate', 'due_date', 'receive'),
    ('Task', 'Task_or_Event__c', 'task_or_event', 'receive'),
    ('Task', 'Date_Done__c', 'date_done', 'receive'),
    ('Task', 'LastModifiedDate', 'sf_last_modified', 'receive');
