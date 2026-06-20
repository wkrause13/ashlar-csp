-- Migration 011: Drop field change tracking tables
-- Feature: 005-event-triggers

DROP TABLE IF EXISTS field_change_history;
DROP TABLE IF EXISTS tracked_fields;
