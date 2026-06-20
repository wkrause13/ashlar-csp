-- Drop Zendesk integration tables
DROP TRIGGER IF EXISTS update_zendesk_sync_cursors_updated_at ON zendesk_sync_cursors;
DROP TRIGGER IF EXISTS update_zendesk_tickets_updated_at ON zendesk_tickets;
DROP TABLE IF EXISTS zendesk_sync_cursors;
DROP TABLE IF EXISTS zendesk_tickets;
