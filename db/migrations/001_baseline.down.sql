-- Baseline down migration: Drop all schema objects
-- WARNING: This will delete all data!

-- Drop views first (they depend on tables)
DROP VIEW IF EXISTS public.company_overview CASCADE;
DROP VIEW IF EXISTS public.account_activity_feed CASCADE;
DROP VIEW IF EXISTS public.field_types_view CASCADE;
DROP VIEW IF EXISTS public.team_accounts CASCADE;

-- Drop tables (CASCADE handles foreign keys)
DROP TABLE IF EXISTS public.interaction_chunk_jobs CASCADE;
DROP TABLE IF EXISTS public.interaction_chunks CASCADE;
DROP TABLE IF EXISTS public.interaction_jobs CASCADE;
DROP TABLE IF EXISTS public.interactions CASCADE;
DROP TABLE IF EXISTS public.gong_call_participants CASCADE;
DROP TABLE IF EXISTS public.gong_calls CASCADE;
DROP TABLE IF EXISTS public.gmail_attachments CASCADE;
DROP TABLE IF EXISTS public.gmail_email_participants CASCADE;
DROP TABLE IF EXISTS public.gmail_emails CASCADE;
DROP TABLE IF EXISTS public.calendar_event_attendees CASCADE;
DROP TABLE IF EXISTS public.google_calendar_events CASCADE;
DROP TABLE IF EXISTS public.google_integrations CASCADE;
DROP TABLE IF EXISTS public.zendesk_ticket_comments CASCADE;
DROP TABLE IF EXISTS public.zendesk_tickets CASCADE;
DROP TABLE IF EXISTS public.zendesk_sync_cursors CASCADE;
DROP TABLE IF EXISTS public.task_comments CASCADE;
DROP TABLE IF EXISTS public.tasks CASCADE;
DROP TABLE IF EXISTS public.github_issues CASCADE;
DROP TABLE IF EXISTS public.opportunity_line_items CASCADE;
DROP TABLE IF EXISTS public.opportunities CASCADE;
DROP TABLE IF EXISTS public.activity_log_external_attendees CASCADE;
DROP TABLE IF EXISTS public.activity_log_internal_attendees CASCADE;
DROP TABLE IF EXISTS public.activity_logs CASCADE;
DROP TABLE IF EXISTS public.activity_types CASCADE;
DROP TABLE IF EXISTS public.assets CASCADE;
DROP TABLE IF EXISTS public.end_users CASCADE;
DROP TABLE IF EXISTS public.companies CASCADE;
DROP TABLE IF EXISTS public.users CASCADE;
DROP TABLE IF EXISTS public.audit_logs CASCADE;
DROP TABLE IF EXISTS public.field_mappings CASCADE;
DROP TABLE IF EXISTS public.sync_cursors CASCADE;
DROP TABLE IF EXISTS public.views CASCADE;
DROP TABLE IF EXISTS public.view_categories CASCADE;

-- Drop our custom functions
DROP FUNCTION IF EXISTS public.update_updated_at_column() CASCADE;
DROP FUNCTION IF EXISTS public.update_local_last_modified() CASCADE;
DROP FUNCTION IF EXISTS public.set_deleted_at_on_sf_delete() CASCADE;
DROP FUNCTION IF EXISTS public.build_custom_fields(text, jsonb) CASCADE;
DROP FUNCTION IF EXISTS public.activity_logs_search_vector_trigger() CASCADE;
DROP FUNCTION IF EXISTS public.zendesk_tickets_search_vector_trigger() CASCADE;
DROP FUNCTION IF EXISTS public.zendesk_ticket_comments_search_vector_trigger() CASCADE;
DROP FUNCTION IF EXISTS public.calendar_events_search_vector_trigger() CASCADE;
DROP FUNCTION IF EXISTS public.gmail_emails_search_vector_trigger() CASCADE;
DROP FUNCTION IF EXISTS public.gong_calls_search_vector_trigger() CASCADE;
DROP FUNCTION IF EXISTS public.interaction_chunks_search_vector_trigger() CASCADE;
DROP FUNCTION IF EXISTS public.update_gong_calls_updated_at() CASCADE;
DROP FUNCTION IF EXISTS public.update_task_local_last_modified() CASCADE;
DROP FUNCTION IF EXISTS public.extract_gong_transcript_text(jsonb) CASCADE;
DROP FUNCTION IF EXISTS public.delete_interactions_for_source() CASCADE;
DROP FUNCTION IF EXISTS public.update_interactions_company_id() CASCADE;

-- Drop custom types
DROP TYPE IF EXISTS public.sync_direction CASCADE;
DROP TYPE IF EXISTS public.index_status CASCADE;

-- Extensions (only drop if you want to completely clean the database)
-- DROP EXTENSION IF EXISTS vector;
-- DROP EXTENSION IF EXISTS pgcrypto;
