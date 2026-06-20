-- Saved views table for storing entity list configurations
CREATE TABLE views (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type TEXT NOT NULL,  -- 'companies', 'end_users', 'opportunities', 'assets', 'tasks'
    name TEXT NOT NULL,
    is_default BOOLEAN DEFAULT FALSE,

    -- View configuration stored as JSONB
    -- Structure:
    -- {
    --   "columns": [
    --     {"field": "name", "width": 200, "visible": true},
    --     {"field": "arr", "width": 120, "visible": true}
    --   ],
    --   "filters": {
    --     "logic": "AND",
    --     "conditions": [
    --       {"field": "stage_name", "operator": "eq", "value": "Closed Won"},
    --       {
    --         "logic": "OR",
    --         "conditions": [
    --           {"field": "arr", "operator": "gte", "value": 10000},
    --           {"field": "arr", "operator": "lte", "value": 1000}
    --         ]
    --       }
    --     ]
    --   },
    --   "sort": [{"field": "name", "direction": "asc"}],
    --   "pageSize": 25
    -- }
    config JSONB NOT NULL DEFAULT '{}'::jsonb,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT views_name_unique UNIQUE (entity_type, name)
);

CREATE INDEX idx_views_entity_type ON views(entity_type);
CREATE INDEX idx_views_is_default ON views(is_default) WHERE is_default = TRUE;

CREATE TRIGGER update_views_updated_at
    BEFORE UPDATE ON views
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Insert default views for each entity type
INSERT INTO views (entity_type, name, is_default, config) VALUES
    ('companies', 'All Companies', TRUE, '{
        "columns": [
            {"field": "name", "width": 250, "visible": true},
            {"field": "production_status", "width": 150, "visible": true},
            {"field": "lifecycle_phase", "width": 150, "visible": true},
            {"field": "cse_owner", "width": 150, "visible": true},
            {"field": "region", "width": 120, "visible": true}
        ],
        "filters": {"logic": "AND", "conditions": []},
        "sort": [{"field": "name", "direction": "asc"}],
        "pageSize": 25
    }'::jsonb),
    ('end_users', 'All Contacts', TRUE, '{
        "columns": [
            {"field": "first_name", "width": 150, "visible": true},
            {"field": "last_name", "width": 150, "visible": true},
            {"field": "email", "width": 250, "visible": true},
            {"field": "title", "width": 200, "visible": true}
        ],
        "filters": {"logic": "AND", "conditions": []},
        "sort": [{"field": "last_name", "direction": "asc"}],
        "pageSize": 25
    }'::jsonb),
    ('opportunities', 'All Opportunities', TRUE, '{
        "columns": [
            {"field": "name", "width": 250, "visible": true},
            {"field": "stage_name", "width": 150, "visible": true},
            {"field": "arr", "width": 120, "visible": true},
            {"field": "close_date", "width": 120, "visible": true}
        ],
        "filters": {"logic": "AND", "conditions": []},
        "sort": [{"field": "close_date", "direction": "desc"}],
        "pageSize": 25
    }'::jsonb),
    ('assets', 'All Assets', TRUE, '{
        "columns": [
            {"field": "family_name", "width": 200, "visible": true},
            {"field": "production_status", "width": 150, "visible": true},
            {"field": "overall_utilization", "width": 150, "visible": true}
        ],
        "filters": {"logic": "AND", "conditions": []},
        "sort": [{"field": "family_name", "direction": "asc"}],
        "pageSize": 25
    }'::jsonb),
    ('tasks', 'All Tasks', TRUE, '{
        "columns": [
            {"field": "description", "width": 300, "visible": true},
            {"field": "status", "width": 120, "visible": true},
            {"field": "due_date", "width": 150, "visible": true},
            {"field": "type", "width": 120, "visible": true}
        ],
        "filters": {"logic": "AND", "conditions": []},
        "sort": [{"field": "due_date", "direction": "asc"}],
        "pageSize": 25
    }'::jsonb);
