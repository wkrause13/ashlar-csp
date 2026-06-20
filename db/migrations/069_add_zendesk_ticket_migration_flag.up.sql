-- Adds a column for the "migration related" checkbox custom field maintained
-- in Zendesk (custom field id 49219970297108). The value is tri-state:
--   NULL  -> the checkbox has never been touched on this ticket
--   TRUE  -> support agent marked the ticket as migration related
--   FALSE -> support agent explicitly unchecked the box
-- Populated by the regular sync and a one-shot backfill command.
ALTER TABLE zendesk_tickets
    ADD COLUMN IF NOT EXISTS is_migration_related boolean;
