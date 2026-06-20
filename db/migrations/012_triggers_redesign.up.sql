-- Migration 012: Triggers redesign - SQL-first evaluation, state tracking, retry queue
-- Feature: 005-event-triggers

-- 1. Modify triggers table
ALTER TABLE triggers DROP COLUMN IF EXISTS evaluation_type;
ALTER TABLE triggers DROP COLUMN IF EXISTS company_filter;
ALTER TABLE triggers ADD COLUMN IF NOT EXISTS schedule_interval_minutes INT NOT NULL DEFAULT 5;
ALTER TABLE triggers ADD COLUMN IF NOT EXISTS max_fires_per_hour INT NOT NULL DEFAULT 100;

ALTER TABLE triggers DROP CONSTRAINT IF EXISTS valid_evaluation_type;
ALTER TABLE triggers ADD CONSTRAINT valid_interval
    CHECK (schedule_interval_minutes >= 1 AND schedule_interval_minutes <= 1440);
ALTER TABLE triggers ADD CONSTRAINT valid_rate_limit
    CHECK (max_fires_per_hour >= 1 AND max_fires_per_hour <= 10000);

-- 2. Modify trigger_conditions table
ALTER TABLE trigger_conditions ADD COLUMN IF NOT EXISTS sql_fragment TEXT;
ALTER TABLE trigger_conditions ADD COLUMN IF NOT EXISTS sql_params JSONB;

-- Migrate existing field_changed_* conditions to field_not_equals
-- field_changed_to: "field changed to X" becomes "field equals X"
UPDATE trigger_conditions
SET condition_type = 'field_equals'
WHERE condition_type = 'field_changed_to';

-- field_changed_from: "field changed from X" becomes "field not equals X"
UPDATE trigger_conditions
SET condition_type = 'field_not_equals'
WHERE condition_type = 'field_changed_from';

-- Update constraint to remove field_changed_* types
ALTER TABLE trigger_conditions DROP CONSTRAINT IF EXISTS valid_condition_type;
ALTER TABLE trigger_conditions ADD CONSTRAINT valid_condition_type CHECK (condition_type IN (
    'and', 'or',
    'field_equals', 'field_not_equals', 'field_comparison',
    'time_before_date', 'time_after_date', 'time_in_stage',
    'sentiment_threshold', 'severity_threshold', 'affect_threshold'
));

-- 3. Modify trigger_actions table - add webhook FK
ALTER TABLE trigger_actions ADD COLUMN IF NOT EXISTS slack_webhook_id UUID REFERENCES slack_webhooks(id) ON DELETE RESTRICT;

-- Migrate existing slack_message actions: populate slack_webhook_id from config->>'webhook_name'
UPDATE trigger_actions ta
SET slack_webhook_id = sw.id
FROM slack_webhooks sw
WHERE ta.action_type = 'slack_message'
  AND ta.slack_webhook_id IS NULL
  AND ta.config->>'webhook_name' = sw.name;

-- Now add the constraint after data is migrated
ALTER TABLE trigger_actions ADD CONSTRAINT webhook_required_for_slack CHECK (
    action_type != 'slack_message' OR slack_webhook_id IS NOT NULL
);

-- 4. Create trigger_entity_state table
CREATE TABLE IF NOT EXISTS trigger_entity_state (
    trigger_id UUID NOT NULL REFERENCES triggers(id) ON DELETE CASCADE,
    entity_id UUID NOT NULL,
    conditions_matched BOOLEAN NOT NULL DEFAULT FALSE,
    state_changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_evaluated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (trigger_id, entity_id)
);

CREATE INDEX IF NOT EXISTS idx_trigger_entity_state_matched
    ON trigger_entity_state (trigger_id)
    WHERE conditions_matched = TRUE;

-- 5. Create action_retries table
CREATE TABLE IF NOT EXISTS action_retries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    trigger_id UUID NOT NULL REFERENCES triggers(id) ON DELETE CASCADE,
    action_id UUID NOT NULL REFERENCES trigger_actions(id) ON DELETE CASCADE,
    entity_type VARCHAR(50) NOT NULL,
    entity_id UUID NOT NULL,
    entity_snapshot JSONB,
    attempt_count INT NOT NULL DEFAULT 0,
    max_attempts INT NOT NULL DEFAULT 5,
    next_retry_at TIMESTAMPTZ NOT NULL,
    last_error TEXT,
    original_execution_id UUID REFERENCES trigger_executions(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT valid_attempts CHECK (attempt_count <= max_attempts)
);

CREATE INDEX IF NOT EXISTS idx_action_retries_pending
    ON action_retries (next_retry_at)
    WHERE attempt_count < max_attempts;
