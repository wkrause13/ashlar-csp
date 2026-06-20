-- Migration 011: Create field change tracking tables
-- Feature: 005-event-triggers

-- Tracked fields: Admin-configured fields that should have change history tracked
CREATE TABLE tracked_fields (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type VARCHAR(50) NOT NULL,  -- 'company', 'opportunity'
    field_name VARCHAR(255) NOT NULL,
    display_name VARCHAR(255),  -- Human-readable name

    -- Tracking configuration
    is_active BOOLEAN NOT NULL DEFAULT TRUE,

    -- Audit
    created_by_user_id UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (entity_type, field_name)
);

-- Field change history: History of changes for tracked fields
CREATE TABLE field_change_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type VARCHAR(50) NOT NULL,
    entity_id UUID NOT NULL,
    field_name VARCHAR(255) NOT NULL,

    -- Change details
    old_value JSONB,
    new_value JSONB,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Attribution
    changed_by_user_id UUID REFERENCES users(id),
    change_source VARCHAR(50) NOT NULL,  -- 'user', 'sync', 'trigger', 'api'

    -- Constraints
    CONSTRAINT valid_change_source CHECK (change_source IN ('user', 'sync', 'trigger', 'api'))
);

-- Indexes for efficient queries
CREATE INDEX idx_field_change_history_lookup
ON field_change_history (entity_type, entity_id, field_name, changed_at DESC);

CREATE INDEX idx_field_change_history_field
ON field_change_history (entity_type, field_name, changed_at DESC);

-- Insert default tracked fields
INSERT INTO tracked_fields (entity_type, field_name, display_name) VALUES
    ('company', 'lifecycle_phase', 'Lifecycle Phase'),
    ('company', 'account_rating', 'Account Rating'),
    ('company', 'csm_owner', 'CSM Owner'),
    ('opportunity', 'stage_name', 'Stage Name');
