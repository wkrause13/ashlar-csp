-- Migration 010: Create trigger tables
-- Feature: 005-event-triggers

-- Slack webhooks: Organization-level Slack webhook configuration
CREATE TABLE slack_webhooks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL UNIQUE,
    description TEXT,

    -- Webhook configuration
    webhook_url TEXT NOT NULL,  -- Should be encrypted at rest in production
    default_channel VARCHAR(255),

    -- Status
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    last_used_at TIMESTAMPTZ,
    last_error_at TIMESTAMPTZ,
    last_error_message TEXT,

    -- Audit
    created_by_user_id UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for webhook lookups
CREATE INDEX idx_slack_webhooks_name ON slack_webhooks (name) WHERE is_active = TRUE;

-- Triggers: Core trigger definition table
CREATE TABLE triggers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    description TEXT,

    -- Ownership and scope
    created_by_user_id UUID NOT NULL REFERENCES users(id),
    scope VARCHAR(20) NOT NULL DEFAULT 'personal',  -- 'personal', 'team', 'organization'

    -- Target entity type
    entity_type VARCHAR(50) NOT NULL DEFAULT 'company',  -- 'company', 'opportunity', 'interaction'

    -- Company filter (optional)
    company_filter JSONB,  -- {"csm_id": "...", "territory": "...", "rating": ["At Risk", "Critical"]}

    -- Evaluation settings
    evaluation_type VARCHAR(20) NOT NULL,  -- 'scheduled', 'event_driven'
    cooldown_hours INT NOT NULL DEFAULT 24,

    -- Status
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    status VARCHAR(20) NOT NULL DEFAULT 'active',  -- 'active', 'error', 'disabled'
    status_message TEXT,  -- Error details if status = 'error'

    -- Audit
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_evaluated_at TIMESTAMPTZ,
    last_fired_at TIMESTAMPTZ,

    -- Constraints
    CONSTRAINT valid_scope CHECK (scope IN ('personal', 'team', 'organization')),
    CONSTRAINT valid_entity_type CHECK (entity_type IN ('company', 'opportunity', 'interaction')),
    CONSTRAINT valid_evaluation_type CHECK (evaluation_type IN ('scheduled', 'event_driven')),
    CONSTRAINT valid_status CHECK (status IN ('active', 'error', 'disabled')),
    CONSTRAINT valid_cooldown CHECK (cooldown_hours >= 0 AND cooldown_hours <= 720)  -- Max 30 days
);

-- Indexes for trigger lookups
CREATE INDEX idx_triggers_enabled ON triggers (is_enabled) WHERE is_enabled = TRUE;
CREATE INDEX idx_triggers_evaluation_type ON triggers (evaluation_type, is_enabled);
CREATE INDEX idx_triggers_created_by ON triggers (created_by_user_id);
CREATE INDEX idx_triggers_scope ON triggers (scope);

-- Trigger conditions: Condition definitions for triggers (tree structure for AND/OR logic)
CREATE TABLE trigger_conditions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    trigger_id UUID NOT NULL REFERENCES triggers(id) ON DELETE CASCADE,

    -- Tree structure for AND/OR logic
    parent_condition_id UUID REFERENCES trigger_conditions(id) ON DELETE CASCADE,
    position INT NOT NULL DEFAULT 0,  -- Order within parent

    -- Condition type
    condition_type VARCHAR(50) NOT NULL,
    -- 'and', 'or' (group types)
    -- 'time_before_date', 'time_after_date', 'time_in_stage'
    -- 'sentiment_threshold', 'severity_threshold', 'affect_threshold'
    -- 'field_equals', 'field_changed_to', 'field_changed_from'

    -- Type-specific configuration
    config JSONB NOT NULL DEFAULT '{}',

    -- Audit
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Constraints
    CONSTRAINT valid_condition_type CHECK (condition_type IN (
        'and', 'or',
        'time_before_date', 'time_after_date', 'time_in_stage',
        'sentiment_threshold', 'severity_threshold', 'affect_threshold',
        'field_equals', 'field_changed_to', 'field_changed_from'
    ))
);

-- Indexes for condition lookups
CREATE INDEX idx_trigger_conditions_trigger ON trigger_conditions (trigger_id);
CREATE INDEX idx_trigger_conditions_parent ON trigger_conditions (parent_condition_id);

-- Trigger actions: Actions to execute when trigger fires
CREATE TABLE trigger_actions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    trigger_id UUID NOT NULL REFERENCES triggers(id) ON DELETE CASCADE,

    -- Execution order
    position INT NOT NULL DEFAULT 0,

    -- Action type
    action_type VARCHAR(50) NOT NULL,
    -- 'slack_message', 'field_mutation', 'agent_invocation'

    -- Type-specific configuration
    config JSONB NOT NULL DEFAULT '{}',

    -- Audit
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Constraints
    CONSTRAINT valid_action_type CHECK (action_type IN (
        'slack_message', 'field_mutation', 'agent_invocation'
    ))
);

-- Index for action lookups
CREATE INDEX idx_trigger_actions_trigger ON trigger_actions (trigger_id);

-- Trigger executions: Execution history for auditing and cooldown tracking
CREATE TABLE trigger_executions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    trigger_id UUID NOT NULL REFERENCES triggers(id) ON DELETE CASCADE,

    -- What entity matched
    entity_type VARCHAR(50) NOT NULL,
    entity_id UUID NOT NULL,
    entity_snapshot JSONB,  -- Key fields at time of execution

    -- Execution details
    executed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    status VARCHAR(20) NOT NULL,  -- 'success', 'partial', 'failed'

    -- Per-action results
    action_results JSONB NOT NULL DEFAULT '[]',
    -- [{"action_id": "...", "status": "success", "response": {...}}, ...]

    -- Error tracking
    error_message TEXT,

    -- Chain tracking (for loop detection)
    chain_depth INT NOT NULL DEFAULT 0,
    parent_execution_id UUID REFERENCES trigger_executions(id),

    -- Constraints
    CONSTRAINT valid_execution_status CHECK (status IN ('success', 'partial', 'failed'))
);

-- Indexes for execution queries
CREATE INDEX idx_trigger_executions_trigger ON trigger_executions (trigger_id, executed_at DESC);
CREATE INDEX idx_trigger_executions_entity ON trigger_executions (entity_type, entity_id, executed_at DESC);
CREATE INDEX idx_trigger_executions_cooldown ON trigger_executions (trigger_id, entity_id, executed_at DESC);
CREATE INDEX idx_trigger_executions_status ON trigger_executions (status) WHERE status != 'success';
