-- Migration 010: Drop trigger tables
-- Feature: 005-event-triggers

-- Drop in reverse order of creation due to foreign key constraints
DROP TABLE IF EXISTS trigger_executions;
DROP TABLE IF EXISTS trigger_actions;
DROP TABLE IF EXISTS trigger_conditions;
DROP TABLE IF EXISTS triggers;
DROP TABLE IF EXISTS slack_webhooks;
