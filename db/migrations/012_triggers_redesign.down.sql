-- Migration 012: Revert triggers redesign - restore original schema
-- Feature: 005-event-triggers

-- Drop new tables
DROP TABLE IF EXISTS action_retries;
DROP TABLE IF EXISTS trigger_entity_state;

-- Restore original trigger_actions without webhook FK
ALTER TABLE trigger_actions DROP CONSTRAINT IF EXISTS webhook_required_for_slack;
ALTER TABLE trigger_actions DROP COLUMN IF EXISTS slack_webhook_id;

-- Restore original trigger_conditions without sql_fragment
ALTER TABLE trigger_conditions DROP COLUMN IF EXISTS sql_fragment;
ALTER TABLE trigger_conditions DROP COLUMN IF EXISTS sql_params;

-- Restore original condition type constraint
ALTER TABLE trigger_conditions DROP CONSTRAINT IF EXISTS valid_condition_type;
ALTER TABLE trigger_conditions ADD CONSTRAINT valid_condition_type CHECK (condition_type IN (
    'and', 'or',
    'time_before_date', 'time_after_date', 'time_in_stage',
    'sentiment_threshold', 'severity_threshold', 'affect_threshold',
    'field_equals', 'field_changed_to', 'field_changed_from'
));

-- Restore original triggers table with evaluation_type
ALTER TABLE triggers DROP CONSTRAINT IF EXISTS valid_interval;
ALTER TABLE triggers DROP CONSTRAINT IF EXISTS valid_rate_limit;
ALTER TABLE triggers DROP COLUMN IF EXISTS schedule_interval_minutes;
ALTER TABLE triggers DROP COLUMN IF EXISTS max_fires_per_hour;
ALTER TABLE triggers ADD COLUMN IF NOT EXISTS evaluation_type VARCHAR(20) NOT NULL DEFAULT 'scheduled';
ALTER TABLE triggers ADD COLUMN IF NOT EXISTS company_filter JSONB;
ALTER TABLE triggers ADD CONSTRAINT valid_evaluation_type CHECK (evaluation_type IN ('scheduled', 'event_driven'));
